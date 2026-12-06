"""
Sync service: orchestrates game library sync via platform connectors.
"""
import logging
from datetime import datetime

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from app.models.account import Account
from app.models.game import Game
from app.schemas.account import SyncResultResponse
from app.connectors.base import ConnectorRegistry, ConnectorError
from app.fts.setup import upsert_fts_entry, delete_fts_entry
from app.media.resolver import resolve_covers_batch, build_steam_cover_items

logger = logging.getLogger(__name__)


class SyncService:
    def __init__(self, db: AsyncSession):
        self.db = db

    async def sync_account(self, account: Account) -> SyncResultResponse:
        """
        Sync a single account's game library.

        Flow:
        1. Fetch raw game list from platform connector
        2. Batch-resolve cover URLs via media resolver
        3. Upsert each game into DB + FTS
        4. Delete orphaned games (no longer in library)
        5. Update account.last_sync_at or last_error
        """
        from app.services.game_service import GameService
        from app.services.account_service import AccountService

        game_svc = GameService(self.db)
        account_svc = AccountService(self.db)

        logger.info("Starting sync for account %s (%s)", account.display_name, account.platform)

        try:
            connector = ConnectorRegistry.get_instance(account.platform)
            # Optional injection hook for connectors that need DB access (Epic).
            if hasattr(connector, "set_db"):
                connector.set_db(self.db)  # type: ignore[attr-defined]
        except ValueError as e:
            error_msg = str(e)
            await account_svc.set_sync_error(account.id, error_msg)
            await self.db.commit()
            return SyncResultResponse(
                account_id=account.id,
                success=False,
                error=error_msg,
                synced_at=datetime.utcnow(),
            )

        # Step 1: Fetch raw library
        try:
            raw_games = await connector.fetch_library(account)
        except ConnectorError as e:
            error_msg = str(e)
            logger.error("Sync failed for account %s: %s", account.display_name, error_msg)
            await account_svc.set_sync_error(account.id, error_msg)
            await self.db.commit()
            return SyncResultResponse(
                account_id=account.id,
                success=False,
                error=error_msg,
                synced_at=datetime.utcnow(),
            )

        # Step 2: Normalize all games
        normalized = []
        for raw in raw_games:
            try:
                game_data = connector.normalize(raw, account)
                normalized.append(game_data)
            except Exception as e:
                game_hint = raw.get("appid") or raw.get("id") or raw.get("app_name") or "?"
                logger.warning("Failed to normalize game %s: %s", game_hint, e)
                continue

        # Step 3: Batch-resolve cover URLs
        # - Steam: uses standard CDN patterns.
        # - Epic: validates Legendary-provided keyImage URLs (portrait may be missing).
        if account.platform == "steam":
            appids = [g.platform_app_id for g in normalized]
            cover_items = build_steam_cover_items(appids)
            logger.info("Resolving covers for %d games...", len(appids))
            resolved_covers = await resolve_covers_batch(cover_items)
            cover_map = {appid: cover for appid, cover in zip(appids, resolved_covers)}

        elif account.platform in {"epic", "gog", "amazon"}:
            appids = [g.platform_app_id for g in normalized]
            cover_items = [
                {
                    "portrait_candidate": g.cover_portrait_url,
                    "portrait_fallback": None,
                    "landscape_url": g.cover_landscape_url,
                }
                for g in normalized
            ]
            logger.info("Validating covers for %d %s games...", len(appids), account.platform)
            resolved_covers = await resolve_covers_batch(cover_items)
            cover_map = {appid: cover for appid, cover in zip(appids, resolved_covers)}

        else:
            cover_map = {}

        # Step 4: Get existing app IDs for orphan detection
        existing_app_ids = await game_svc.get_platform_app_ids_for_account(
            account.id, account.platform
        )
        incoming_app_ids = {g.platform_app_id for g in normalized}

        # Step 5: Upsert games
        games_added = 0
        games_updated = 0

        # Get a raw async connection for FTS operations
        conn = await self.db.connection()

        for game_data in normalized:
            # Override cover URLs with resolved ones if available
            if game_data.platform_app_id in cover_map:
                resolved = cover_map[game_data.platform_app_id]
                portrait_url = resolved.portrait_url
                landscape_url = resolved.landscape_url
            else:
                portrait_url = game_data.cover_portrait_url
                landscape_url = game_data.cover_landscape_url

            game, was_created = await game_svc.upsert_game(
                account_id=account.id,
                platform=account.platform,
                platform_app_id=game_data.platform_app_id,
                title=game_data.title,
                playtime_minutes=game_data.playtime_minutes,
                last_played_at=game_data.last_played_at,
                cover_portrait_url=portrait_url,
                cover_landscape_url=landscape_url,
                store_url=game_data.store_url,
                raw_payload=game_data.raw_payload,
            )

            # Update FTS index
            await upsert_fts_entry(
                conn=conn,
                game_id=game.id,
                title=game.title,
                account_display_name=account.display_name,
                platform=account.platform,
            )

            if was_created:
                games_added += 1
            else:
                games_updated += 1

        # Step 6: Delete orphaned games
        orphan_ids = existing_app_ids - incoming_app_ids
        games_removed = 0
        if orphan_ids:
            # Get orphan game IDs for FTS cleanup
            orphan_result = await self.db.execute(
                select(Game).where(
                    Game.account_id == account.id,
                    Game.platform == account.platform,
                    Game.platform_app_id.in_(orphan_ids),
                )
            )
            orphan_games = orphan_result.scalars().all()

            for orphan_game in orphan_games:
                await delete_fts_entry(conn, orphan_game.id)

            games_removed = await game_svc.delete_games_by_app_ids(
                account.id, account.platform, orphan_ids
            )
            logger.info("Removed %d orphaned games for account %s", games_removed, account.display_name)

        # Step 7: Mark sync success
        await account_svc.set_sync_success(account.id)
        await self.db.commit()

        total_games = len(incoming_app_ids)
        logger.info(
            "Sync complete for %s: +%d added, ~%d updated, -%d removed, %d total",
            account.display_name, games_added, games_updated, games_removed, total_games,
        )

        return SyncResultResponse(
            account_id=account.id,
            success=True,
            games_added=games_added,
            games_updated=games_updated,
            games_removed=games_removed,
            total_games=total_games,
            synced_at=datetime.utcnow(),
        )

    async def sync_all_enabled(self) -> list[SyncResultResponse]:
        """Sync all enabled accounts. Used by the scheduler."""
        from app.services.account_service import AccountService
        account_svc = AccountService(self.db)
        accounts = await account_svc.get_enabled_accounts()

        results = []
        for account in accounts:
            result = await self.sync_account(account)
            results.append(result)
        return results
