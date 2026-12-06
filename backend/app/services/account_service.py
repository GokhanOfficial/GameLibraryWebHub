"""
Account service: CRUD operations for platform accounts.
"""
import uuid
import logging
from datetime import datetime
from typing import Optional

from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy import select, func, delete

from app.models.account import Account
from app.models.game import Game
from app.schemas.account import AccountCreate, AccountUpdate, AccountResponse

logger = logging.getLogger(__name__)


class AccountService:
    def __init__(self, db: AsyncSession):
        self.db = db

    async def get_all(self) -> list[AccountResponse]:
        """Get all accounts with their game counts and connection status."""
        from app.models.account_credentials import AccountCredential

        # Subquery for game counts
        game_count_sq = (
            select(Game.account_id, func.count(Game.id).label("game_count"))
            .group_by(Game.account_id)
            .subquery()
        )

        # Subquery for credential existence (one row per account_id)
        cred_sq = (
            select(
                AccountCredential.account_id.label("account_id"),
                func.count(AccountCredential.account_id).label("has_creds"),
            )
            .group_by(AccountCredential.account_id)
            .subquery()
        )

        result = await self.db.execute(
            select(Account, game_count_sq.c.game_count, cred_sq.c.has_creds)
            .outerjoin(game_count_sq, Account.id == game_count_sq.c.account_id)
            .outerjoin(cred_sq, Account.id == cred_sq.c.account_id)
            .order_by(Account.created_at)
        )
        rows = result.all()

        accounts: list[AccountResponse] = []
        for account, game_count, has_creds in rows:
            resp = AccountResponse.model_validate(account)
            resp.game_count = game_count or 0

            # Steam is always considered connected (it only needs external_id).
            # Epic/GOG require explicit connect flows and stored credentials.
            # Amazon uses Nile connect flow; we additionally require external_id to
            # avoid treating in-progress login bootstrap blobs as fully connected.
            if account.platform in {"epic", "gog"}:
                resp.is_connected = bool(has_creds)
            elif account.platform == "amazon":
                resp.is_connected = bool(has_creds) and bool(account.external_id)
            else:
                resp.is_connected = True

            accounts.append(resp)

        return accounts

    async def get_by_id(self, account_id: str) -> Optional[Account]:
        """Get a single account by ID."""
        result = await self.db.execute(
            select(Account).where(Account.id == account_id)
        )
        return result.scalar_one_or_none()

    async def get_by_id_or_raise(self, account_id: str) -> Account:
        """Get a single account by ID, raising ValueError if not found."""
        account = await self.get_by_id(account_id)
        if not account:
            raise ValueError(f"Account not found: {account_id}")
        return account

    async def create(self, data: AccountCreate) -> Account:
        """Create a new account."""
        # Check for duplicate (platform, external_id) only when external_id is present.
        # For Epic, accounts can be created before connect, so external_id may be null.
        if data.external_id is not None:
            existing = await self.db.execute(
                select(Account).where(
                    Account.platform == data.platform,
                    Account.external_id == data.external_id,
                )
            )
            if existing.scalar_one_or_none():
                raise ValueError(
                    f"Account with platform={data.platform!r} and "
                    f"external_id={data.external_id!r} already exists."
                )

        account = Account(
            id=str(uuid.uuid4()),
            platform=data.platform,
            display_name=data.display_name,
            external_id=data.external_id,
            is_enabled=True,
        )
        self.db.add(account)
        await self.db.flush()
        await self.db.refresh(account)
        logger.info("Created account %s (%s / %s)", account.id, account.platform, account.display_name)
        return account

    async def update(self, account_id: str, data: AccountUpdate) -> Account:
        """Update display_name and/or is_enabled for an account."""
        account = await self.get_by_id_or_raise(account_id)

        if data.display_name is not None:
            account.display_name = data.display_name
        if data.is_enabled is not None:
            account.is_enabled = data.is_enabled

        account.updated_at = datetime.utcnow()
        await self.db.flush()
        await self.db.refresh(account)
        logger.info("Updated account %s", account_id)
        return account

    async def delete(self, account_id: str) -> None:
        """Delete an account and all its games (cascade).

        Also removes FTS entries for games owned by this account.
        """
        from app.fts.setup import delete_fts_entries_by_account

        # Clean up FTS entries (games will be cascade-deleted)
        conn = await self.db.connection()
        await delete_fts_entries_by_account(conn, account_id)

        account = await self.get_by_id_or_raise(account_id)
        await self.db.delete(account)
        await self.db.flush()
        logger.info("Deleted account %s", account_id)

    async def set_sync_success(self, account_id: str) -> None:
        """Mark account as successfully synced."""
        account = await self.get_by_id_or_raise(account_id)
        account.last_sync_at = datetime.utcnow()
        account.last_error = None
        account.updated_at = datetime.utcnow()
        await self.db.flush()

    async def set_sync_error(self, account_id: str, error: str) -> None:
        """Record a sync error on the account."""
        account = await self.get_by_id_or_raise(account_id)
        account.last_error = error
        account.updated_at = datetime.utcnow()
        await self.db.flush()

    async def get_enabled_accounts(self) -> list[Account]:
        """Get all enabled accounts (for scheduled sync)."""
        result = await self.db.execute(
            select(Account).where(Account.is_enabled == True)  # noqa: E712
        )
        return list(result.scalars().all())
