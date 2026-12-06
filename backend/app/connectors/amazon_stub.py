"""Amazon Games platform connector backed by Nile.

Uses the external `nile` CLI to read the authenticated Amazon Games library,
then normalizes entries into the canonical [`GameCreate`](backend/app/connectors/base.py:26)
schema.
"""

from __future__ import annotations

import json
import logging
from typing import Any, TYPE_CHECKING

from app.amazon_nile_runner import NileError, nile_list_games
from app.connectors.base import (
    BaseConnector,
    ConnectorRegistry,
    ConnectorError,
    CoverUrls,
    GameCreate,
)
from app.services.amazon_auth_service import AmazonAuthService

if TYPE_CHECKING:
    from sqlalchemy.ext.asyncio import AsyncSession
    from app.models.account import Account

logger = logging.getLogger(__name__)


@ConnectorRegistry.register
class AmazonConnector(BaseConnector):
    platform = "amazon"
    display_name = "Amazon Games"
    is_implemented = True

    def __init__(self) -> None:
        self._db: "AsyncSession | None" = None
        self._covers: dict[str, CoverUrls] = {}

    def set_db(self, db: "AsyncSession") -> None:
        self._db = db

    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        if not self._db:
            raise ConnectorError("Amazon connector is not configured with a DB session")

        amazon_auth_svc = AmazonAuthService(self._db)
        blob = await amazon_auth_svc.get_session_blob(account_id=account.id)
        if not blob:
            raise ConnectorError(
                "Amazon account is not connected. Use the Amazon connect flow to authenticate first."
            )

        try:
            games = await nile_list_games(creds_blob=blob, force_refresh=True)
        except NileError as exc:
            raise ConnectorError(str(exc)) from exc

        covers: dict[str, CoverUrls] = {}
        raw_games: list[dict[str, Any]] = []

        for raw in games:
            if not isinstance(raw, dict):
                continue

            product = raw.get("product") or {}
            product_id = str(product.get("id") or raw.get("id") or "").strip()
            if not product_id:
                logger.warning("Skipping Amazon game with missing product id")
                continue

            product_detail = product.get("productDetail") or {}
            details = product_detail.get("details") or {}

            portrait = str(
                details.get("backgroundUrl2")
                or product_detail.get("iconUrl")
                or ""
            ).strip() or None
            landscape = str(
                details.get("backgroundUrl1")
                or details.get("backgroundUrl2")
                or product_detail.get("iconUrl")
                or ""
            ).strip() or None

            covers[product_id] = CoverUrls(
                portrait_url=portrait,
                landscape_url=landscape,
            )
            raw_games.append(raw)

        self._covers = covers
        logger.info(
            "Fetched %d games from Amazon Games for account %s",
            len(raw_games),
            account.display_name,
        )
        return raw_games

    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        product = raw.get("product") or {}
        product_id = str(product.get("id") or raw.get("id") or "").strip()
        if not product_id:
            raise ValueError("Missing Amazon product id")

        title = str(product.get("title") or "").strip() or f"Unknown Game ({product_id})"
        cover_urls = self.resolve_cover_urls(product_id)

        return GameCreate(
            platform_app_id=product_id,
            title=title,
            playtime_minutes=0,
            last_played_at=None,
            cover_portrait_url=cover_urls.portrait_url,
            cover_landscape_url=cover_urls.landscape_url,
            store_url=None,
            raw_payload=json.dumps(raw),
        )

    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        return self._covers.get(platform_app_id) or CoverUrls(
            portrait_url=None,
            landscape_url=None,
        )
