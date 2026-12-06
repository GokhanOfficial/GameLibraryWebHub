"""Crypto helpers (encryption-at-rest) for account credentials."""

from __future__ import annotations

from cryptography.fernet import Fernet, InvalidToken

from app.config import settings


def _get_fernet() -> Fernet:
    key = (settings.CREDENTIALS_ENCRYPTION_KEY or "").strip()
    if not key:
        raise RuntimeError(
            "CREDENTIALS_ENCRYPTION_KEY is not configured. "
            "Set it to a Fernet key to enable Epic credential storage."
        )
    return Fernet(key.encode("utf-8"))


def encrypt_bytes(data: bytes) -> bytes:
    """Encrypt bytes using Fernet."""
    return _get_fernet().encrypt(data)


def decrypt_bytes(token: bytes) -> bytes:
    """Decrypt bytes using Fernet."""
    try:
        return _get_fernet().decrypt(token)
    except InvalidToken as e:
        raise RuntimeError("Invalid credentials blob (decryption failed)") from e
