"""
FTS5 virtual table setup and management.

Uses external content mode with a shadow content table (games_fts_content)
and triggers to keep the FTS index in sync with the games table.

NOTE: The FTS tables and triggers are created by the Alembic migration
(001_initial_schema.py). This module provides helper functions for
managing FTS entries at runtime (upsert/delete individual entries).
"""
from sqlalchemy.ext.asyncio import AsyncConnection
from sqlalchemy import text


async def setup_fts(conn: AsyncConnection) -> None:
    """
    Ensure FTS5 virtual table, content table, and triggers exist.
    Uses IF NOT EXISTS so it's safe to call on every startup.
    Uses executemany/raw connection to handle multi-statement SQL.
    """
    # Get the raw underlying connection to use executescript
    raw_conn = await conn.get_raw_connection()
    # Access the actual aiosqlite connection
    driver_conn = raw_conn.driver_connection

    statements = [
        """CREATE TABLE IF NOT EXISTS games_fts_content (
            rowid INTEGER PRIMARY KEY AUTOINCREMENT,
            game_id TEXT NOT NULL UNIQUE,
            title TEXT NOT NULL,
            account_display_name TEXT NOT NULL,
            platform TEXT NOT NULL
        )""",
        """CREATE VIRTUAL TABLE IF NOT EXISTS games_fts USING fts5(
            title,
            account_display_name,
            platform,
            content=games_fts_content,
            content_rowid=rowid,
            tokenize='unicode61 remove_diacritics 2'
        )""",
        """CREATE TRIGGER IF NOT EXISTS games_fts_content_ai
        AFTER INSERT ON games_fts_content BEGIN
            INSERT INTO games_fts(rowid, title, account_display_name, platform)
            VALUES (new.rowid, new.title, new.account_display_name, new.platform);
        END""",
        """CREATE TRIGGER IF NOT EXISTS games_fts_content_ad
        AFTER DELETE ON games_fts_content BEGIN
            INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
            VALUES ('delete', old.rowid, old.title, old.account_display_name, old.platform);
        END""",
        """CREATE TRIGGER IF NOT EXISTS games_fts_content_au
        AFTER UPDATE ON games_fts_content BEGIN
            INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
            VALUES ('delete', old.rowid, old.title, old.account_display_name, old.platform);
            INSERT INTO games_fts(rowid, title, account_display_name, platform)
            VALUES (new.rowid, new.title, new.account_display_name, new.platform);
        END""",
    ]

    for stmt in statements:
        await driver_conn.execute(stmt)

    await driver_conn.commit()


async def rebuild_fts(conn: AsyncConnection) -> None:
    """
    Rebuild the FTS index from scratch.
    Use this if the FTS index gets out of sync with the games table.
    """
    await conn.execute(text("DELETE FROM games_fts_content"))
    await conn.execute(text("""
        INSERT INTO games_fts_content (game_id, title, account_display_name, platform)
        SELECT g.id, g.title, a.display_name, g.platform
        FROM games g
        JOIN accounts a ON g.account_id = a.id
    """))
    await conn.execute(text("INSERT INTO games_fts(games_fts) VALUES ('rebuild')"))


async def upsert_fts_entry(
    conn: AsyncConnection,
    game_id: str,
    title: str,
    account_display_name: str,
    platform: str,
) -> None:
    """Insert or update a single game's FTS entry."""
    await conn.execute(text("""
        INSERT INTO games_fts_content (game_id, title, account_display_name, platform)
        VALUES (:game_id, :title, :account_display_name, :platform)
        ON CONFLICT(game_id) DO UPDATE SET
            title = excluded.title,
            account_display_name = excluded.account_display_name,
            platform = excluded.platform
    """), {
        "game_id": game_id,
        "title": title,
        "account_display_name": account_display_name,
        "platform": platform,
    })


async def delete_fts_entry(conn: AsyncConnection, game_id: str) -> None:
    """Remove a game's FTS entry."""
    await conn.execute(
        text("DELETE FROM games_fts_content WHERE game_id = :game_id"),
        {"game_id": game_id},
    )


async def delete_fts_entries_by_account(conn: AsyncConnection, account_id: str) -> None:
    """Remove all FTS entries for a given account (used when deleting an account)."""
    await conn.execute(text("""
        DELETE FROM games_fts_content
        WHERE game_id IN (
            SELECT id FROM games WHERE account_id = :account_id
        )
    """), {"account_id": account_id})
