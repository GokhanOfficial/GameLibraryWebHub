"""GOG platform connector.

Uses GOG OAuth + embed APIs for ownership, and augments cover quality with
catalog metadata from api.gog.com (logo/background). If needed, it can also
parse store page metadata for additional cover hints.
"""

from __future__ import annotations

import json
import logging
import re
from typing import Any, TYPE_CHECKING

import httpx

from app.connectors.base import (
    BaseConnector,
    ConnectorRegistry,
    ConnectorError,
    CoverUrls,
    GameCreate,
)
from app.services.gog_auth_service import GOGAuthService

if TYPE_CHECKING:
    from sqlalchemy.ext.asyncio import AsyncSession
    from app.models.account import Account

logger = logging.getLogger(__name__)


def _normalize_url(value: str | None) -> str | None:
    if not value:
        return None
    normalized = value.strip()
    if normalized.startswith("//"):
        normalized = f"https:{normalized}"
    return normalized


def _normalize_image_base(value: str | None) -> str | None:
    normalized = _normalize_url(value)
    if not normalized:
        return None

    last_segment = normalized.rsplit("/", 1)[-1]
    if "." in last_segment:
        normalized = normalized.rsplit(".", 1)[0]
    return normalized


def _extract_store_cover_hints(store_html: str) -> CoverUrls:
    """Extract portrait/landscape hints from GOG store page HTML.

    Priority:
    - portrait: og:image -> thumbnail -> JSON-LD image
    - landscape: CSS productcard background-image
    """

    def _meta_content(prop: str) -> str | None:
        m = re.search(
            rf'<meta[^>]+property=["\']{re.escape(prop)}["\'][^>]+content=["\']([^"\']+)["\']',
            store_html,
            flags=re.IGNORECASE,
        )
        return _normalize_url(m.group(1)) if m else None

    og_image = _meta_content("og:image")
    thumbnail = _meta_content("thumbnail")

    jsonld_image = None
    m_jsonld = re.search(
        r'<script[^>]+type=["\']application/ld\+json["\'][^>]*>(.*?)</script>',
        store_html,
        flags=re.IGNORECASE | re.DOTALL,
    )
    if m_jsonld:
        try:
            payload = json.loads(m_jsonld.group(1).strip())
            if isinstance(payload, dict):
                jsonld_image = _normalize_url(str(payload.get("image") or "").strip() or None)
        except Exception:
            jsonld_image = None

    css_bg = None
    m_bg = re.search(
        r"\.productcard-image\s*\{[^}]*background-image\s*:\s*url\(([^)]+)\)",
        store_html,
        flags=re.IGNORECASE | re.DOTALL,
    )
    if m_bg:
        css_bg_raw = m_bg.group(1).strip().strip("'\"")
        css_bg = _normalize_url(css_bg_raw)

    portrait = og_image or thumbnail or jsonld_image
    landscape = css_bg
    return CoverUrls(portrait_url=portrait, landscape_url=landscape)


@ConnectorRegistry.register
class GOGStubConnector(BaseConnector):
    platform = "gog"
    display_name = "GOG"
    is_implemented = True

    OWNED_GAMES_URL = "https://embed.gog.com/user/data/games"
    GAME_DETAILS_URL = "https://embed.gog.com/account/gameDetails/{game_id}.json"
    CATALOG_BATCH_URL = "https://api.gog.com/products"
    STORE_URL = "https://www.gog.com/en/game/{game_id}"

    def __init__(self) -> None:
        self._db: "AsyncSession | None" = None
        self._covers: dict[str, CoverUrls] = {}

    def set_db(self, db: "AsyncSession") -> None:
        self._db = db

    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        if not self._db:
            raise ConnectorError("GOG connector is not configured with a DB session")

        gog_auth_svc = GOGAuthService(self._db)
        access_token = await gog_auth_svc.get_valid_access_token(account_id=account.id)
        headers = {"Authorization": f"Bearer {access_token}"}

        async with (
            httpx.AsyncClient(timeout=30.0, headers=headers) as embed_client,
            httpx.AsyncClient(timeout=30.0) as public_client,
        ):
            owned_ids = await self._fetch_owned_ids(client=embed_client, account=account)
            catalog_map = await self._fetch_catalog_products(client=public_client, product_ids=owned_ids)

            raw_games: list[dict[str, Any]] = []
            covers: dict[str, CoverUrls] = {}

            for game_id in owned_ids:
                try:
                    detail = await self._fetch_game_details(client=embed_client, game_id=game_id)
                except ConnectorError as exc:
                    logger.warning(
                        "Failed to fetch GOG game details for %s (%s): %s",
                        game_id,
                        account.display_name,
                        exc,
                    )
                    continue

                app_id = str(game_id)
                catalog = catalog_map.get(app_id) or {}
                links = catalog.get("links") or {}
                images = catalog.get("images") or {}

                store_url = _normalize_url(str(links.get("product_card") or "").strip())
                if not store_url:
                    store_url = self.STORE_URL.format(game_id=game_id)

                # Best-effort store metadata parse for high-quality portrait/logo.
                store_hints = CoverUrls(portrait_url=None, landscape_url=None)
                try:
                    store_hints = await self._fetch_store_cover_hints(client=public_client, store_url=store_url)
                except Exception as exc:
                    logger.debug("Store hint extraction failed for %s: %s", store_url, exc)

                # API-first cover strategy with store-page meta fallbacks.
                portrait_candidates = [
                    store_hints.portrait_url,
                    _normalize_url(images.get("logo2x")),
                    _normalize_url(images.get("logo")),
                    _normalize_url(images.get("background")),
                ]

                bg_base = _normalize_image_base(detail.get("backgroundImage"))
                if bg_base:
                    portrait_candidates.append(f"{bg_base}_392.jpg")

                landscape_candidates = [
                    _normalize_url(images.get("background")),
                    store_hints.landscape_url,
                ]
                if bg_base:
                    landscape_candidates.extend(
                        [
                            f"{bg_base}_product_card_v2_mobile_slider_639.jpg",
                            f"{bg_base}.jpg",
                        ]
                    )

                portrait = next((u for u in portrait_candidates if u), None)
                landscape = next((u for u in landscape_candidates if u), None)

                raw_games.append(
                    {
                        "id": game_id,
                        "slug": detail.get("slug"),
                        "details": detail,
                        "catalog": catalog,
                        "store_url": store_url,
                    }
                )
                covers[app_id] = CoverUrls(portrait_url=portrait, landscape_url=landscape)

        self._covers = covers
        logger.info("Fetched %d games from GOG for account %s", len(raw_games), account.display_name)
        return raw_games

    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        game_id = str(raw.get("id") or "").strip()
        if not game_id:
            raise ValueError("Missing GOG product id")

        details = raw.get("details") or {}
        title = str(details.get("title") or f"Unknown Game ({game_id})").strip()
        cover_urls = self.resolve_cover_urls(game_id)

        store_url = _normalize_url(raw.get("store_url"))
        if not store_url:
            store_url = self.STORE_URL.format(game_id=game_id)

        return GameCreate(
            platform_app_id=game_id,
            title=title,
            playtime_minutes=0,
            last_played_at=None,
            cover_portrait_url=cover_urls.portrait_url,
            cover_landscape_url=cover_urls.landscape_url,
            store_url=store_url,
            raw_payload=json.dumps(raw),
        )

    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        return self._covers.get(platform_app_id) or CoverUrls(
            portrait_url=None,
            landscape_url=None,
        )

    async def _fetch_owned_ids(
        self,
        *,
        client: httpx.AsyncClient,
        account: "Account",
    ) -> list[int]:
        try:
            response = await client.get(self.OWNED_GAMES_URL)
            response.raise_for_status()
        except httpx.TimeoutException as exc:
            raise ConnectorError(f"GOG owned-games request timed out: {exc}") from exc
        except httpx.HTTPStatusError as exc:
            raise ConnectorError(
                f"GOG owned-games returned HTTP {exc.response.status_code}"
            ) from exc
        except httpx.RequestError as exc:
            raise ConnectorError(f"GOG owned-games request failed: {exc}") from exc

        payload = response.json()
        owned = payload.get("owned") or []
        if not isinstance(owned, list):
            raise ConnectorError("GOG owned-games response was invalid.")

        logger.info("Fetched %d owned GOG ids for account %s", len(owned), account.display_name)
        return [int(game_id) for game_id in owned]

    async def _fetch_game_details(
        self,
        *,
        client: httpx.AsyncClient,
        game_id: int,
    ) -> dict[str, Any]:
        try:
            response = await client.get(self.GAME_DETAILS_URL.format(game_id=game_id))
            response.raise_for_status()
        except httpx.TimeoutException as exc:
            raise ConnectorError(f"GOG gameDetails request timed out: {exc}") from exc
        except httpx.HTTPStatusError as exc:
            raise ConnectorError(
                f"GOG gameDetails returned HTTP {exc.response.status_code}"
            ) from exc
        except httpx.RequestError as exc:
            raise ConnectorError(f"GOG gameDetails request failed: {exc}") from exc

        payload = response.json()
        if not isinstance(payload, dict):
            raise ConnectorError("GOG gameDetails response was invalid.")
        return payload

    async def _fetch_catalog_products(
        self,
        *,
        client: httpx.AsyncClient,
        product_ids: list[int],
    ) -> dict[str, dict[str, Any]]:
        """Fetch catalog metadata in batches (up to 50 IDs per request)."""
        if not product_ids:
            return {}

        out: dict[str, dict[str, Any]] = {}
        batch_size = 50

        for i in range(0, len(product_ids), batch_size):
            chunk = product_ids[i : i + batch_size]
            ids_param = ",".join(str(x) for x in chunk)

            try:
                response = await client.get(self.CATALOG_BATCH_URL, params={"ids": ids_param})
                response.raise_for_status()
            except Exception as exc:
                logger.warning("GOG catalog batch fetch failed for ids=%s: %s", ids_param, exc)
                continue

            payload = response.json()
            if not isinstance(payload, list):
                logger.warning("Unexpected GOG catalog payload for ids=%s", ids_param)
                continue

            for item in payload:
                if not isinstance(item, dict):
                    continue
                pid = item.get("id")
                if pid is None:
                    continue
                out[str(pid)] = item

        return out

    async def _fetch_store_cover_hints(
        self,
        *,
        client: httpx.AsyncClient,
        store_url: str,
    ) -> CoverUrls:
        try:
            response = await client.get(store_url, follow_redirects=True)
            response.raise_for_status()
        except Exception as exc:
            logger.debug("Could not fetch GOG store page %s: %s", store_url, exc)
            return CoverUrls(portrait_url=None, landscape_url=None)

        return _extract_store_cover_hints(response.text)
