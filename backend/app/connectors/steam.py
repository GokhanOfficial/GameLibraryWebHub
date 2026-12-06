"""
Steam platform connector.

Uses the Steam Web API (IPlayerService/GetOwnedGames) to fetch a user's
game library and normalize it into the canonical GameCreate schema.
"""
import json
import logging
from datetime import datetime, timezone
from typing import Any, TYPE_CHECKING

import httpx

from app.connectors.base import (
    BaseConnector,
    ConnectorRegistry,
    ConnectorError,
    CoverUrls,
    GameCreate,
)
from app.config import settings

if TYPE_CHECKING:
    from app.models.account import Account

logger = logging.getLogger(__name__)


@ConnectorRegistry.register
class SteamConnector(BaseConnector):
    platform = "steam"
    display_name = "Steam"
    is_implemented = True

    # Steam API endpoints
    OWNED_GAMES_URL = "https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/"

    # Steam CDN cover image URL patterns
    PORTRAIT_2X_URL = "https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900_2x.jpg"
    PORTRAIT_URL = "https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900.jpg"
    LANDSCAPE_URL = "https://steamcdn-a.akamaihd.net/steam/apps/{appid}/header.jpg"
    STORE_URL = "https://store.steampowered.com/app/{appid}"

    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        """
        Fetch all owned games for a Steam account via IPlayerService/GetOwnedGames.

        Requires:
        - account.external_id: SteamID64
        - settings.STEAM_API_KEY: Steam Web API key

        Raises ConnectorError if the API call fails or the profile is private.
        """
        if not settings.STEAM_API_KEY:
            raise ConnectorError(
                "STEAM_API_KEY is not configured. "
                "Get your key at https://steamcommunity.com/dev/apikey"
            )

        params = {
            "key": settings.STEAM_API_KEY,
            "steamid": account.external_id,
            "include_appinfo": "1",
            "include_played_free_games": "1",
            "format": "json",
        }

        async with httpx.AsyncClient(timeout=30.0) as client:
            try:
                response = await client.get(self.OWNED_GAMES_URL, params=params)
                response.raise_for_status()
            except httpx.TimeoutException as e:
                raise ConnectorError(f"Steam API request timed out: {e}") from e
            except httpx.HTTPStatusError as e:
                raise ConnectorError(
                    f"Steam API returned HTTP {e.response.status_code}: {e.response.text}"
                ) from e
            except httpx.RequestError as e:
                raise ConnectorError(f"Steam API request failed: {e}") from e

        data = response.json()
        response_body = data.get("response", {})

        # If game_count is 0 or missing, the profile may be private
        game_count = response_body.get("game_count", 0)
        games = response_body.get("games", [])

        if game_count == 0 and not games:
            logger.warning(
                "Steam returned 0 games for account %s (SteamID64: %s). "
                "The profile may be private or the library is empty.",
                account.display_name,
                account.external_id,
            )

        logger.info(
            "Fetched %d games from Steam for account %s",
            len(games),
            account.display_name,
        )
        return games

    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        """
        Normalize a raw Steam game dict into a canonical GameCreate.

        Raw Steam game fields:
        - appid: int
        - name: str (only with include_appinfo=1)
        - playtime_forever: int (minutes)
        - rtime_last_played: int (unix timestamp, 0 if never)
        - img_icon_url: str (icon hash)
        """
        appid = str(raw["appid"])
        title = raw.get("name", f"Unknown Game ({appid})")
        playtime_minutes = raw.get("playtime_forever", 0)

        # Convert unix timestamp to datetime (0 means never played)
        rtime = raw.get("rtime_last_played", 0)
        last_played_at: datetime | None = None
        if rtime and rtime > 0:
            last_played_at = datetime.fromtimestamp(rtime, tz=timezone.utc).replace(tzinfo=None)

        # Cover URLs (portrait preferred, landscape always available)
        cover_urls = self.resolve_cover_urls(appid)

        return GameCreate(
            platform_app_id=appid,
            title=title,
            playtime_minutes=playtime_minutes,
            last_played_at=last_played_at,
            cover_portrait_url=cover_urls.portrait_url,
            cover_landscape_url=cover_urls.landscape_url,
            store_url=self.STORE_URL.format(appid=appid),
            raw_payload=json.dumps(raw),
        )

    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        """
        Return portrait and landscape cover URLs for a Steam game.

        Note: We return the 2x portrait URL as the primary portrait URL.
        The MediaResolver will validate these URLs with HEAD requests during sync.
        The landscape (header.jpg) is always available on Steam CDN.
        """
        return CoverUrls(
            portrait_url=self.PORTRAIT_2X_URL.format(appid=platform_app_id),
            landscape_url=self.LANDSCAPE_URL.format(appid=platform_app_id),
        )
