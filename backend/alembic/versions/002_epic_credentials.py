"""Epic credentials support (Legendary)

Revision ID: 002
Revises: 001
Create Date: 2026-02-27

"""

from typing import Sequence, Union

from alembic import op
import sqlalchemy as sa


# revision identifiers, used by Alembic.
revision: str = "002"
down_revision: Union[str, None] = "001"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    """Add encrypted credential storage and allow Epic accounts without external_id."""

    # Allow Epic accounts to exist before connecting (external_id optional)
    # (If the column is already nullable, batch_alter_table is effectively a no-op.)
    with op.batch_alter_table("accounts") as batch:
        batch.alter_column(
            "external_id",
            existing_type=sa.String(255),
            nullable=True,
        )

    bind = op.get_bind()
    inspector = sa.inspect(bind)

    # When running the app before migrations, startup may have created tables via
    # SQLAlchemy metadata. In that case, avoid failing the migration.
    if not inspector.has_table("account_credentials"):
        op.create_table(
            "account_credentials",
            sa.Column(
                "account_id",
                sa.String(36),
                sa.ForeignKey("accounts.id", ondelete="CASCADE"),
                primary_key=True,
            ),
            sa.Column("platform", sa.String(32), nullable=False),
            sa.Column("credentials_encrypted", sa.LargeBinary(), nullable=False),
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
        )

    # Ensure index exists
    existing_indexes = {ix.get("name") for ix in inspector.get_indexes("account_credentials")}
    if "ix_account_credentials_platform" not in existing_indexes:
        op.create_index(
            "ix_account_credentials_platform",
            "account_credentials",
            ["platform"],
        )


def downgrade() -> None:
    bind = op.get_bind()
    inspector = sa.inspect(bind)

    if inspector.has_table("account_credentials"):
        # Drop index if it exists
        existing_indexes = {ix.get("name") for ix in inspector.get_indexes("account_credentials")}
        if "ix_account_credentials_platform" in existing_indexes:
            op.drop_index("ix_account_credentials_platform", table_name="account_credentials")

        op.drop_table("account_credentials")

    # Restore NOT NULL external_id (best effort). If Epic accounts exist with NULL,
    # this downgrade will fail.
    with op.batch_alter_table("accounts") as batch:
        batch.alter_column(
            "external_id",
            existing_type=sa.String(255),
            nullable=False,
        )
