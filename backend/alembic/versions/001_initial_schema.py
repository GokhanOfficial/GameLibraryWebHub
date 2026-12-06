"""Initial schema: accounts and games tables

Revision ID: 001
Revises:
Create Date: 2026-02-26 00:00:00.000000

"""
from typing import Sequence, Union

from alembic import op
import sqlalchemy as sa


# revision identifiers, used by Alembic.
revision: str = "001"
down_revision: Union[str, None] = None
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    # --- accounts table ---
    op.create_table(
        "accounts",
        sa.Column("id", sa.String(36), primary_key=True),
        sa.Column("platform", sa.String(32), nullable=False),
        sa.Column("display_name", sa.String(255), nullable=False),
        sa.Column("external_id", sa.String(255), nullable=False),
        sa.Column("is_enabled", sa.Boolean(), nullable=False, server_default="1"),
        sa.Column("last_sync_at", sa.DateTime(), nullable=True),
        sa.Column("last_error", sa.Text(), nullable=True),
        sa.Column(
            "created_at",
            sa.DateTime(),
            nullable=False,
            server_default=sa.text("(CURRENT_TIMESTAMP)"),
        ),
        sa.Column(
            "updated_at",
            sa.DateTime(),
            nullable=False,
            server_default=sa.text("(CURRENT_TIMESTAMP)"),
        ),
        sa.UniqueConstraint(
            "platform", "external_id", name="uq_accounts_platform_external_id"
        ),
    )

    # --- games table ---
    op.create_table(
        "games",
        sa.Column("id", sa.String(36), primary_key=True),
        sa.Column(
            "account_id",
            sa.String(36),
            sa.ForeignKey("accounts.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column("platform", sa.String(32), nullable=False),
        sa.Column("platform_app_id", sa.String(255), nullable=False),
        sa.Column("title", sa.String(512), nullable=False),
        sa.Column("playtime_minutes", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("last_played_at", sa.DateTime(), nullable=True),
        sa.Column("cover_portrait_url", sa.Text(), nullable=True),
        sa.Column("cover_landscape_url", sa.Text(), nullable=True),
        sa.Column("store_url", sa.Text(), nullable=True),
        sa.Column("raw_payload", sa.Text(), nullable=True),
        sa.Column(
            "created_at",
            sa.DateTime(),
            nullable=False,
            server_default=sa.text("(CURRENT_TIMESTAMP)"),
        ),
        sa.Column(
            "updated_at",
            sa.DateTime(),
            nullable=False,
            server_default=sa.text("(CURRENT_TIMESTAMP)"),
        ),
        sa.UniqueConstraint(
            "account_id",
            "platform",
            "platform_app_id",
            name="uq_games_account_platform_app",
        ),
    )

    # --- indexes on games ---
    op.create_index("ix_games_account_platform", "games", ["account_id", "platform"])
    op.create_index("ix_games_platform_app", "games", ["platform_app_id", "platform"])
    op.create_index("ix_games_last_played", "games", ["last_played_at"])
    op.create_index("ix_games_playtime", "games", ["playtime_minutes"])
    op.create_index("ix_games_title", "games", ["title"])

    # --- FTS5 virtual table + content table + triggers ---
    # These are created via raw SQL because SQLAlchemy doesn't support FTS5
    op.execute("""
        CREATE TABLE IF NOT EXISTS games_fts_content (
            rowid INTEGER PRIMARY KEY AUTOINCREMENT,
            game_id TEXT NOT NULL UNIQUE,
            title TEXT NOT NULL,
            account_display_name TEXT NOT NULL,
            platform TEXT NOT NULL
        )
    """)

    op.execute("""
        CREATE VIRTUAL TABLE IF NOT EXISTS games_fts USING fts5(
            title,
            account_display_name,
            platform,
            content=games_fts_content,
            content_rowid=rowid,
            tokenize='unicode61 remove_diacritics 2'
        )
    """)

    op.execute("""
        CREATE TRIGGER IF NOT EXISTS games_fts_content_ai
        AFTER INSERT ON games_fts_content BEGIN
            INSERT INTO games_fts(rowid, title, account_display_name, platform)
            VALUES (new.rowid, new.title, new.account_display_name, new.platform);
        END
    """)

    op.execute("""
        CREATE TRIGGER IF NOT EXISTS games_fts_content_ad
        AFTER DELETE ON games_fts_content BEGIN
            INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
            VALUES ('delete', old.rowid, old.title, old.account_display_name, old.platform);
        END
    """)

    op.execute("""
        CREATE TRIGGER IF NOT EXISTS games_fts_content_au
        AFTER UPDATE ON games_fts_content BEGIN
            INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
            VALUES ('delete', old.rowid, old.title, old.account_display_name, old.platform);
            INSERT INTO games_fts(rowid, title, account_display_name, platform)
            VALUES (new.rowid, new.title, new.account_display_name, new.platform);
        END
    """)


def downgrade() -> None:
    op.execute("DROP TRIGGER IF EXISTS games_fts_content_au")
    op.execute("DROP TRIGGER IF EXISTS games_fts_content_ad")
    op.execute("DROP TRIGGER IF EXISTS games_fts_content_ai")
    op.execute("DROP TABLE IF EXISTS games_fts")
    op.execute("DROP TABLE IF EXISTS games_fts_content")

    op.drop_index("ix_games_title", table_name="games")
    op.drop_index("ix_games_playtime", table_name="games")
    op.drop_index("ix_games_last_played", table_name="games")
    op.drop_index("ix_games_platform_app", table_name="games")
    op.drop_index("ix_games_account_platform", table_name="games")

    op.drop_table("games")
    op.drop_table("accounts")
