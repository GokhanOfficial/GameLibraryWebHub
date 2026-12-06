"""
Stats service: aggregate statistics across all accounts and games.
"""
import logging
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select, func

from app.models.game import Game
from app.models.account import Account
from app.schemas.stats import (
    StatsResponse,
    AccountGameCount,
    PlatformGameCount,
    RecentGame,
)

logger = logging.getLogger(__name__)


class StatsService:
    def __init__(self, db: AsyncSession):
        self.db = db

    async def get_stats(self) -> StatsResponse:
        """Compute aggregate statistics."""

        # Total games
        total_games_result = await self.db.execute(select(func.count(Game.id)))
        total_games = total_games_result.scalar_one() or 0

        # Total accounts
        total_accounts_result = await self.db.execute(select(func.count(Account.id)))
        total_accounts = total_accounts_result.scalar_one() or 0

        # Total playtime (minutes → hours)
        total_playtime_result = await self.db.execute(
            select(func.sum(Game.playtime_minutes))
        )
        total_playtime_minutes = total_playtime_result.scalar_one() or 0
        total_playtime_hours = round(total_playtime_minutes / 60, 1)

        # Games by platform
        platform_result = await self.db.execute(
            select(Game.platform, func.count(Game.id).label("game_count"))
            .group_by(Game.platform)
            .order_by(func.count(Game.id).desc())
        )
        games_by_platform = [
            PlatformGameCount(platform=row.platform, game_count=row.game_count)
            for row in platform_result.all()
        ]

        # Games by account
        account_result = await self.db.execute(
            select(
                Account.id,
                Account.display_name,
                Account.platform,
                func.count(Game.id).label("game_count"),
            )
            .outerjoin(Game, Account.id == Game.account_id)
            .group_by(Account.id)
            .order_by(func.count(Game.id).desc())
        )
        games_by_account = [
            AccountGameCount(
                account_id=row.id,
                display_name=row.display_name,
                platform=row.platform,
                game_count=row.game_count or 0,
            )
            for row in account_result.all()
        ]

        # Last sync time (most recent across all accounts)
        last_sync_result = await self.db.execute(
            select(func.max(Account.last_sync_at))
        )
        last_sync_at = last_sync_result.scalar_one()

        # Recently played games (last 10)
        recent_result = await self.db.execute(
            select(Game)
            .where(Game.last_played_at.isnot(None))
            .order_by(Game.last_played_at.desc())
            .limit(10)
        )
        recently_played = [
            RecentGame(
                id=game.id,
                title=game.title,
                platform=game.platform,
                cover_portrait_url=game.cover_portrait_url,
                cover_landscape_url=game.cover_landscape_url,
                last_played_at=game.last_played_at,
                playtime_minutes=game.playtime_minutes,
            )
            for game in recent_result.scalars().all()
        ]

        return StatsResponse(
            total_games=total_games,
            total_accounts=total_accounts,
            total_playtime_hours=total_playtime_hours,
            games_by_platform=games_by_platform,
            games_by_account=games_by_account,
            last_sync_at=last_sync_at,
            recently_played=recently_played,
        )
