"""Credential service.

Stores and retrieves encrypted credential blobs for platform connectors.
"""

from __future__ import annotations

from sqlalchemy import select
from sqlalchemy.ext.asyncio import AsyncSession

from app.models.account_credentials import AccountCredential
from app.security.crypto import encrypt_bytes, decrypt_bytes


class CredentialsService:
    def __init__(self, db: AsyncSession):
        self.db = db

    async def get_decrypted_blob(self, *, account_id: str, platform: str) -> bytes | None:
        result = await self.db.execute(
            select(AccountCredential).where(
                AccountCredential.account_id == account_id,
                AccountCredential.platform == platform,
            )
        )
        row = result.scalar_one_or_none()
        if not row:
            return None
        return decrypt_bytes(row.credentials_encrypted)

    async def upsert_encrypted_blob(self, *, account_id: str, platform: str, plaintext_blob: bytes) -> None:
        encrypted = encrypt_bytes(plaintext_blob)

        result = await self.db.execute(
            select(AccountCredential).where(
                AccountCredential.account_id == account_id,
                AccountCredential.platform == platform,
            )
        )
        existing = result.scalar_one_or_none()

        if existing:
            existing.credentials_encrypted = encrypted
        else:
            self.db.add(
                AccountCredential(
                    account_id=account_id,
                    platform=platform,
                    credentials_encrypted=encrypted,
                )
            )

        await self.db.flush()

    async def delete_credentials(self, *, account_id: str, platform: str) -> bool:
        result = await self.db.execute(
            select(AccountCredential).where(
                AccountCredential.account_id == account_id,
                AccountCredential.platform == platform,
            )
        )
        existing = result.scalar_one_or_none()
        if not existing:
            return False
        await self.db.delete(existing)
        await self.db.flush()
        return True
