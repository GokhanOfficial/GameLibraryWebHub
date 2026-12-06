"""
Game service: query and upsert operations for games.
"""
import logging
from typing import Optional

from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select, func, text, or_, column

from app.models.game import Game
from app.models.account import Account
from app.schemas.game import (
    GameListParams,
    GameResponse,
    GameDetailResponse,
    GameListResponse,
    AccountOwnership,
)

logger = logging.getLogger(__name__)


class GameService:
    def __init__(self, db: AsyncSession):
        self.db = db

    async def get_list(self, params: GameListParams) -> GameListResponse:
        """
        Get a paginated, filtered, sorted list of games.

        If params.deduplicate is True, merges games that share the same
        (platform, platform_app_id) across multiple accounts.

        Uses FTS5 for text search when q is provided.
        """
        if params.q and params.q.strip():
            if params.deduplicate:
                return await self._get_list_fts_grouped(params)
            return await self._get_list_fts(params)

        if params.deduplicate:
            return await self._get_list_regular_grouped(params)
        return await self._get_list_regular(params)

    async def _get_list_regular_grouped(self, params: GameListParams) -> GameListResponse:
        """Deduplicated (grouped) game listing without FTS."""
        filters = []
        if params.account_id:
            filters.append(Game.account_id == params.account_id)
        if params.platform:
            filters.append(Game.platform == params.platform)

        grouped = (
            select(
                Game.platform.label("platform"),
                Game.platform_app_id.label("platform_app_id"),
                func.max(Game.title).label("title"),
                func.sum(Game.playtime_minutes).label("total_playtime_minutes"),
                func.max(Game.last_played_at).label("last_played_at"),
                func.max(Game.cover_portrait_url).label("cover_portrait_url"),
                func.max(Game.cover_landscape_url).label("cover_landscape_url"),
                func.max(Game.store_url).label("store_url"),
                func.max(Game.created_at).label("created_at"),
                func.max(Game.updated_at).label("updated_at"),
                func.min(Game.id).label("id"),
                func.group_concat(Account.display_name, " | ").label("account_display_name"),
            )
            .join(Account, Game.account_id == Account.id)
            .where(*filters)
            .group_by(Game.platform, Game.platform_app_id)
        )

        # Count total groups
        total_result = await self.db.execute(
            select(func.count()).select_from(grouped.subquery())
        )
        total = total_result.scalar_one() or 0

        # Sorting
        grouped = grouped.order_by(self._get_group_sort_clause(params.sort, params.order))

        # Pagination
        grouped = grouped.limit(params.limit).offset(params.offset)

        result = await self.db.execute(grouped)
        group_rows = result.mappings().all()

        games = await self._hydrate_grouped_rows(group_rows, filters=filters)

        return GameListResponse(games=games, total=total, limit=params.limit, offset=params.offset)

    async def _get_list_fts_grouped(self, params: GameListParams) -> GameListResponse:
        """Deduplicated (grouped) game listing with FTS search."""
        fts_query = self._sanitize_fts_query(params.q)

        # Fetch matching game IDs via FTS
        fts_ids_sql = text("""
            SELECT fc.game_id
            FROM games_fts_content fc
            JOIN games_fts ON games_fts.rowid = fc.rowid
            WHERE games_fts MATCH :fts_query
        """)
        fts_result = await self.db.execute(fts_ids_sql, {"fts_query": fts_query})
        matching_ids = [row[0] for row in fts_result.all()]

        if not matching_ids:
            return GameListResponse(games=[], total=0, limit=params.limit, offset=params.offset)

        filters = [Game.id.in_(matching_ids)]
        if params.account_id:
            filters.append(Game.account_id == params.account_id)
        if params.platform:
            filters.append(Game.platform == params.platform)

        grouped = (
            select(
                Game.platform.label("platform"),
                Game.platform_app_id.label("platform_app_id"),
                func.max(Game.title).label("title"),
                func.sum(Game.playtime_minutes).label("total_playtime_minutes"),
                func.max(Game.last_played_at).label("last_played_at"),
                func.max(Game.cover_portrait_url).label("cover_portrait_url"),
                func.max(Game.cover_landscape_url).label("cover_landscape_url"),
                func.max(Game.store_url).label("store_url"),
                func.max(Game.created_at).label("created_at"),
                func.max(Game.updated_at).label("updated_at"),
                func.min(Game.id).label("id"),
                func.group_concat(Account.display_name, " | ").label("account_display_name"),
            )
            .join(Account, Game.account_id == Account.id)
            .where(*filters)
            .group_by(Game.platform, Game.platform_app_id)
        )

        total_result = await self.db.execute(
            select(func.count()).select_from(grouped.subquery())
        )
        total = total_result.scalar_one() or 0

        grouped = grouped.order_by(self._get_group_sort_clause(params.sort, params.order))
        grouped = grouped.limit(params.limit).offset(params.offset)

        result = await self.db.execute(grouped)
        group_rows = result.mappings().all()

        # For owned_by, do NOT restrict by matching_ids — include all owners for the grouped keys.
        owned_by_filters = []
        if params.account_id:
            owned_by_filters.append(Game.account_id == params.account_id)
        if params.platform:
            owned_by_filters.append(Game.platform == params.platform)

        games = await self._hydrate_grouped_rows(group_rows, filters=owned_by_filters)

        return GameListResponse(games=games, total=total, limit=params.limit, offset=params.offset)

    def _get_group_sort_clause(self, sort: str, order: str):
        """ORDER BY for grouped queries (uses labeled columns)."""
        from sqlalchemy import asc, desc

        direction = desc if order == "desc" else asc

        if sort == "playtime":
            return direction(column("total_playtime_minutes"))
        if sort == "last_played":
            col = column("last_played_at")
            return desc(col).nulls_last() if order == "desc" else asc(col).nulls_last()
        if sort == "recently_added":
            return direction(column("created_at"))
        return direction(column("title"))

    async def _hydrate_grouped_rows(self, group_rows, filters: list) -> list[GameResponse]:
        """Attach owned_by list for each grouped row and build GameResponse objects."""
        if not group_rows:
            return []

        keys = [(r["platform"], r["platform_app_id"]) for r in group_rows]

        # Build OR clause for keys
        key_or = or_(
            *[
                (Game.platform == platform) & (Game.platform_app_id == app_id)
                for platform, app_id in keys
            ]
        )

        owned_stmt = (
            select(
                Game.platform,
                Game.platform_app_id,
                Game.account_id,
                Account.display_name,
                Game.playtime_minutes,
                Game.last_played_at,
            )
            .join(Account, Game.account_id == Account.id)
            .where(key_or)
            .where(*filters)
            .order_by(Account.display_name)
        )

        owned_result = await self.db.execute(owned_stmt)
        owned_rows = owned_result.all()

        owned_map: dict[tuple[str, str], list[AccountOwnership]] = {}
        for platform, platform_app_id, account_id, display_name, playtime_minutes, last_played_at in owned_rows:
            key = (platform, platform_app_id)
            owned_map.setdefault(key, []).append(
                AccountOwnership(
                    account_id=account_id,
                    display_name=display_name,
                    platform=platform,
                    playtime_minutes=playtime_minutes,
                    last_played_at=last_played_at,
                )
            )

        games: list[GameResponse] = []
        for r in group_rows:
            key = (r["platform"], r["platform_app_id"])
            owned_by = owned_map.get(key, [])

            account_id = owned_by[0].account_id if owned_by else ""

            games.append(
                GameResponse(
                    id=r["id"],
                    account_id=account_id,
                    platform=r["platform"],
                    platform_app_id=r["platform_app_id"],
                    title=r["title"],
                    playtime_minutes=int(r["total_playtime_minutes"] or 0),
                    last_played_at=r["last_played_at"],
                    cover_portrait_url=r["cover_portrait_url"],
                    cover_landscape_url=r["cover_landscape_url"],
                    store_url=r["store_url"],
                    created_at=r["created_at"],
                    updated_at=r["updated_at"],
                    account_display_name=r.get("account_display_name"),
                    owned_by=owned_by,
                    total_playtime_minutes=int(r["total_playtime_minutes"] or 0),
                )
            )

        return games

    async def _get_list_regular(self, params: GameListParams) -> GameListResponse:
        """Regular (non-FTS) game listing with filters and sorting."""
        base_query = (
            select(Game, Account.display_name.label("account_display_name"))
            .join(Account, Game.account_id == Account.id)
        )

        # Apply filters
        if params.account_id:
            base_query = base_query.where(Game.account_id == params.account_id)
        if params.platform:
            base_query = base_query.where(Game.platform == params.platform)

        # Count total
        count_query = select(func.count()).select_from(base_query.subquery())
        total_result = await self.db.execute(count_query)
        total = total_result.scalar_one()

        # Apply sorting
        sort_col = self._get_sort_column(params.sort, params.order)
        base_query = base_query.order_by(sort_col)

        # Apply pagination
        base_query = base_query.limit(params.limit).offset(params.offset)

        result = await self.db.execute(base_query)
        rows = result.all()

        games = []
        for game, display_name in rows:
            resp = GameResponse.model_validate(game)
            resp.account_display_name = display_name
            games.append(resp)

        return GameListResponse(
            games=games,
            total=total,
            limit=params.limit,
            offset=params.offset,
        )

    async def _get_list_fts(self, params: GameListParams) -> GameListResponse:
        """FTS5-powered game listing."""
        # Sanitize query for FTS5 (escape special chars, add wildcard)
        fts_query = self._sanitize_fts_query(params.q)

        # Build filter conditions for the WHERE clause
        filter_parts = []
        bind_params: dict = {"fts_query": fts_query}

        if params.account_id:
            filter_parts.append("g.account_id = :account_id")
            bind_params["account_id"] = params.account_id
        if params.platform:
            filter_parts.append("g.platform = :platform")
            bind_params["platform"] = params.platform

        filter_clause = ""
        if filter_parts:
            filter_clause = "AND " + " AND ".join(filter_parts)

        # Sort clause
        sort_sql = self._get_sort_sql(params.sort, params.order)

        # Count query
        count_sql = text(f"""
            SELECT COUNT(*)
            FROM games g
            JOIN accounts a ON g.account_id = a.id
            JOIN games_fts_content fc ON fc.game_id = g.id
            WHERE games_fts MATCH :fts_query
              AND fc.rowid IN (
                  SELECT rowid FROM games_fts WHERE games_fts MATCH :fts_query
              )
            {filter_clause}
        """)

        # We use a simpler approach: get matching game_ids from FTS, then query games
        fts_ids_sql = text("""
            SELECT fc.game_id
            FROM games_fts_content fc
            JOIN games_fts ON games_fts.rowid = fc.rowid
            WHERE games_fts MATCH :fts_query
        """)

        fts_result = await self.db.execute(fts_ids_sql, {"fts_query": fts_query})
        matching_ids = [row[0] for row in fts_result.all()]

        if not matching_ids:
            return GameListResponse(games=[], total=0, limit=params.limit, offset=params.offset)

        # Now query games with those IDs + filters
        base_query = (
            select(Game, Account.display_name.label("account_display_name"))
            .join(Account, Game.account_id == Account.id)
            .where(Game.id.in_(matching_ids))
        )

        if params.account_id:
            base_query = base_query.where(Game.account_id == params.account_id)
        if params.platform:
            base_query = base_query.where(Game.platform == params.platform)

        # Count
        count_query = select(func.count()).select_from(base_query.subquery())
        total_result = await self.db.execute(count_query)
        total = total_result.scalar_one()

        # Sort + paginate
        sort_col = self._get_sort_column(params.sort, params.order)
        base_query = base_query.order_by(sort_col).limit(params.limit).offset(params.offset)

        result = await self.db.execute(base_query)
        rows = result.all()

        games = []
        for game, display_name in rows:
            resp = GameResponse.model_validate(game)
            resp.account_display_name = display_name
            games.append(resp)

        return GameListResponse(
            games=games,
            total=total,
            limit=params.limit,
            offset=params.offset,
        )

    async def get_by_id(self, game_id: str) -> Optional[GameDetailResponse]:
        """Get a single game with full details."""
        result = await self.db.execute(
            select(Game, Account.display_name.label("account_display_name"))
            .join(Account, Game.account_id == Account.id)
            .where(Game.id == game_id)
        )
        row = result.one_or_none()
        if not row:
            return None

        game, display_name = row
        resp = GameDetailResponse.model_validate(game)
        resp.account_display_name = display_name
        return resp

    async def upsert_game(
        self,
        account_id: str,
        platform: str,
        platform_app_id: str,
        title: str,
        playtime_minutes: int,
        last_played_at,
        cover_portrait_url: Optional[str],
        cover_landscape_url: Optional[str],
        store_url: Optional[str],
        raw_payload: Optional[str],
    ) -> tuple[Game, bool]:
        """
        Upsert a game record. Returns (game, was_created).

        Uses SQLite's INSERT OR REPLACE with conflict on (account_id, platform, platform_app_id).
        """
        import uuid as _uuid
        from datetime import datetime

        # Check if exists
        existing_result = await self.db.execute(
            select(Game).where(
                Game.account_id == account_id,
                Game.platform == platform,
                Game.platform_app_id == platform_app_id,
            )
        )
        existing = existing_result.scalar_one_or_none()

        if existing:
            # Update
            existing.title = title
            existing.playtime_minutes = playtime_minutes
            existing.last_played_at = last_played_at
            existing.cover_portrait_url = cover_portrait_url
            existing.cover_landscape_url = cover_landscape_url
            existing.store_url = store_url
            existing.raw_payload = raw_payload
            existing.updated_at = datetime.utcnow()
            await self.db.flush()
            return existing, False
        else:
            # Insert
            game = Game(
                id=str(_uuid.uuid4()),
                account_id=account_id,
                platform=platform,
                platform_app_id=platform_app_id,
                title=title,
                playtime_minutes=playtime_minutes,
                last_played_at=last_played_at,
                cover_portrait_url=cover_portrait_url,
                cover_landscape_url=cover_landscape_url,
                store_url=store_url,
                raw_payload=raw_payload,
            )
            self.db.add(game)
            await self.db.flush()
            await self.db.refresh(game)
            return game, True

    async def get_platform_app_ids_for_account(
        self, account_id: str, platform: str
    ) -> set[str]:
        """Get all platform_app_ids currently stored for an account."""
        result = await self.db.execute(
            select(Game.platform_app_id).where(
                Game.account_id == account_id,
                Game.platform == platform,
            )
        )
        return {row[0] for row in result.all()}

    async def delete_games_by_app_ids(
        self, account_id: str, platform: str, app_ids: set[str]
    ) -> int:
        """Delete games by platform_app_id (for orphan cleanup). Returns count deleted."""
        if not app_ids:
            return 0

        result = await self.db.execute(
            select(Game).where(
                Game.account_id == account_id,
                Game.platform == platform,
                Game.platform_app_id.in_(app_ids),
            )
        )
        games = result.scalars().all()
        count = len(games)
        for game in games:
            await self.db.delete(game)
        await self.db.flush()
        return count

    async def get_recently_played(self, limit: int = 10) -> list[Game]:
        """Get recently played games across all accounts."""
        result = await self.db.execute(
            select(Game)
            .where(Game.last_played_at.isnot(None))
            .order_by(Game.last_played_at.desc())
            .limit(limit)
        )
        return list(result.scalars().all())

    def _get_sort_column(self, sort: str, order: str):
        """Get SQLAlchemy sort column expression."""
        from sqlalchemy import asc, desc, nullslast

        direction = desc if order == "desc" else asc

        if sort == "playtime":
            return direction(Game.playtime_minutes)
        elif sort == "last_played":
            # Nulls last for last_played
            col = Game.last_played_at
            return desc(col).nulls_last() if order == "desc" else asc(col).nulls_last()
        elif sort == "recently_added":
            return direction(Game.created_at)
        else:  # title (default)
            return direction(Game.title)

    def _get_sort_sql(self, sort: str, order: str) -> str:
        """Get SQL ORDER BY clause string."""
        direction = "DESC" if order == "desc" else "ASC"
        if sort == "playtime":
            return f"g.playtime_minutes {direction}"
        elif sort == "last_played":
            return f"g.last_played_at {direction} NULLS LAST"
        elif sort == "recently_added":
            return f"g.created_at {direction}"
        else:
            return f"g.title {direction}"

    @staticmethod
    def _sanitize_fts_query(q: str) -> str:
        """
        Sanitize a user query for FTS5 MATCH.
        Adds wildcard suffix for prefix matching.
        """
        # Remove FTS5 special characters that could cause syntax errors
        q = q.strip()
        # Escape double quotes
        q = q.replace('"', '""')
        # Wrap in quotes for phrase search if it contains spaces, else add wildcard
        if " " in q:
            return f'"{q}"'
        return f"{q}*"
