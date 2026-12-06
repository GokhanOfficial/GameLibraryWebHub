"""Epic Games platform connector (Legendary).

Uses the Heroic Games Launcher fork of Legendary to fetch a user's Epic library.
Auth is done via `legendary auth --code <authorizationCode>` and the resulting
Legendary XDG config/data directories are stored encrypted in the DB.

During sync we:
- Decrypt + materialize Legendary XDG dirs into a temp directory
- Run `legendary list --json`
- Normalize results into the canonical GameCreate schema

Notes:
- Epic playtime and last played are not currently provided by Legendary list output,
  so they are set to 0/None.
"""

from __future__ import annotations

import json
import logging
from typing import Any, TYPE_CHECKING

from app.connectors.base import (
    BaseConnector,
    ConnectorRegistry,
    ConnectorError,
    CoverUrls,
    GameCreate,
)
from app.legendary.runner import epic_list_games, LegendaryError
from app.services.credentials_service import CredentialsService

if TYPE_CHECKING:
    from sqlalchemy.ext.asyncio import AsyncSession
    from app.models.account import Account

logger = logging.getLogger(__name__)


def _pick_key_image_url(key_images: list[dict[str, Any]] | None, image_type: str) -> str | None:
    if not key_images:
        return None
    for img in key_images:
        if img.get("type") == image_type and img.get("url"):
            return str(img["url"])
    return None


@ConnectorRegistry.register
class EpicConnector(BaseConnector):
    platform = "epic"
    display_name = "Epic Games"
    is_implemented = True

    def __init__(self) -> None:
        self._db: "AsyncSession | None" = None
        self._covers: dict[str, CoverUrls] = {}

    def set_db(self, db: "AsyncSession") -> None:
        """Provide the active DB session (injected by SyncService)."""
        self._db = db

    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        if not self._db:
            raise ConnectorError("Epic connector is not configured with a DB session")

        cred_svc = CredentialsService(self._db)
        blob = await cred_svc.get_decrypted_blob(account_id=account.id, platform="epic")
        if not blob:
            raise ConnectorError(
                "Epic account is not connected. Use the Epic Connect flow to authenticate first."
            )

        try:
            games = await epic_list_games(creds_blob=blob)
        except LegendaryError as e:
            raise ConnectorError(str(e)) from e

        # Build cover map for resolve_cover_urls()
        covers: dict[str, CoverUrls] = {}
        for raw in games:
            app_name = str(raw.get("app_name") or "").strip()
            if not app_name:
                continue

            metadata = raw.get("metadata") or {}
            key_images = metadata.get("keyImages") or []

            portrait = (
                _pick_key_image_url(key_images, "DieselGameBoxTall")
                or _pick_key_image_url(key_images, "Thumbnail")
            )
            landscape = (
                _pick_key_image_url(key_images, "DieselGameBox")
                or _pick_key_image_url(key_images, "WideImage")
            )

            covers[app_name] = CoverUrls(portrait_url=portrait, landscape_url=landscape)

        self._covers = covers

        logger.info("Fetched %d games from Epic (Legendary) for account %s", len(games), account.display_name)
        return games

    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        app_name = str(raw.get("app_name") or "").strip()
        if not app_name:
            raise ValueError("Missing app_name in Legendary list entry")

        title = str(raw.get("app_title") or "").strip()
        if not title:
            metadata = raw.get("metadata") or {}
            title = str(metadata.get("title") or app_name)

        cover_urls = self.resolve_cover_urls(app_name)

        return GameCreate(
            platform_app_id=app_name,
            title=title,
            playtime_minutes=0,
            last_played_at=None,
            cover_portrait_url=cover_urls.portrait_url,
            cover_landscape_url=cover_urls.landscape_url,
            store_url=None,
            raw_payload=json.dumps(raw),
        )

    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        return self._covers.get(platform_app_id) or CoverUrls(portrait_url=None, landscape_url=None)
