"""Amazon Games auth service backed by the external Nile CLI.

This service owns the Amazon login lifecycle:
- start non-interactive login and return a browser URL + PKCE/device bootstrap
- complete device registration with the returned authorization code
- persist encrypted Nile config blobs via [`CredentialsService`](backend/app/services/credentials_service.py:1)
- report connection status and revalidate stored sessions
- disconnect and clean up stored credentials

Implementation note:
[`app.models.account_credentials.AccountCredential`](backend/app/models/account_credentials.py:10)
currently stores a single credential row per account. To avoid a schema change,
we temporarily store the pending login bootstrap in the same `amazon` credential
slot until registration completes, then replace it with the real Nile config blob.
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from typing import Any

from app.amazon_nile_runner import NileError, nile_begin_login, nile_complete_login, nile_logout, nile_status
from app.connectors.base import ConnectorError
from app.services.credentials_service import CredentialsService


@dataclass
class AmazonPendingLogin:
    login_url: str
    client_id: str
    code_verifier: str
    serial: str

    def to_json_bytes(self) -> bytes:
        return json.dumps(
            {
                "login_url": self.login_url,
                "client_id": self.client_id,
                "code_verifier": self.code_verifier,
                "serial": self.serial,
            }
        ).encode("utf-8")

    @classmethod
    def try_from_bytes(cls, blob: bytes) -> "AmazonPendingLogin | None":
        try:
            payload = json.loads(blob.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError):
            return None

        if not isinstance(payload, dict):
            return None

        login_url = str(payload.get("login_url") or "").strip()
        client_id = str(payload.get("client_id") or "").strip()
        code_verifier = str(payload.get("code_verifier") or "").strip()
        serial = str(payload.get("serial") or "").strip()

        if not all([login_url, client_id, code_verifier, serial]):
            return None

        return cls(
            login_url=login_url,
            client_id=client_id,
            code_verifier=code_verifier,
            serial=serial,
        )


class AmazonAuthService:
    """Encapsulates Amazon/Nile auth state management."""

    def __init__(self, db) -> None:
        self.db = db
        self.cred_svc = CredentialsService(db)

    async def begin_login(self, *, account_id: str) -> AmazonPendingLogin:
        """Start the browser-based Nile login flow and persist pending bootstrap state."""
        existing_session_blob = await self.get_session_blob(account_id=account_id)
        if existing_session_blob:
            try:
                status_payload = await nile_status(creds_blob=existing_session_blob)
            except NileError:
                status_payload = {}

            if bool(status_payload.get("LoggedIn")):
                raise ConnectorError(
                    "Amazon account is already connected. Disconnect first to start a new login flow."
                )

        try:
            bootstrap = await nile_begin_login(existing_blob=existing_session_blob)
        except NileError as exc:
            raise ConnectorError(str(exc)) from exc

        pending = AmazonPendingLogin(
            login_url=bootstrap.login_url,
            client_id=bootstrap.client_id,
            code_verifier=bootstrap.code_verifier,
            serial=bootstrap.serial,
        )

        await self.cred_svc.upsert_encrypted_blob(
            account_id=account_id,
            platform="amazon",
            plaintext_blob=pending.to_json_bytes(),
        )
        return pending

    async def complete_login(self, *, account_id: str, code: str) -> dict[str, Any]:
        """Finish the Nile login flow, persist the real auth blob, and return status."""
        pending = await self.get_pending_login(account_id=account_id)
        if not pending:
            raise ConnectorError(
                "Amazon login has not been started. Request a login URL before completing connect."
            )

        try:
            auth_blob, status_payload = await nile_complete_login(
                code=code,
                client_id=pending.client_id,
                code_verifier=pending.code_verifier,
                serial=pending.serial,
            )
        except NileError as exc:
            raise ConnectorError(str(exc)) from exc

        await self.cred_svc.upsert_encrypted_blob(
            account_id=account_id,
            platform="amazon",
            plaintext_blob=auth_blob,
        )
        return status_payload

    async def get_pending_login(self, *, account_id: str) -> AmazonPendingLogin | None:
        """Load the pending PKCE/device bootstrap state for an in-progress login."""
        blob = await self.cred_svc.get_decrypted_blob(account_id=account_id, platform="amazon")
        if not blob:
            return None
        return AmazonPendingLogin.try_from_bytes(blob)

    async def get_session_blob(self, *, account_id: str) -> bytes | None:
        """Return the stored Nile config blob, excluding in-progress pending state."""
        blob = await self.cred_svc.get_decrypted_blob(account_id=account_id, platform="amazon")
        if not blob:
            return None
        if AmazonPendingLogin.try_from_bytes(blob):
            return None
        return blob

    async def get_status(self, *, account_id: str) -> dict[str, Any] | None:
        """Return current Amazon auth status from the stored Nile session blob."""
        blob = await self.get_session_blob(account_id=account_id)
        if not blob:
            return None

        try:
            return await nile_status(creds_blob=blob)
        except NileError as exc:
            raise ConnectorError(str(exc)) from exc

    async def get_connected_username(self, *, account_id: str) -> str | None:
        """Return the connected Amazon username if available."""
        status_payload = await self.get_status(account_id=account_id)
        if not status_payload:
            return None

        username = str(
            status_payload.get("Username")
            or status_payload.get("username")
            or ""
        ).strip()
        return username or None

    async def revalidate(self, *, account_id: str) -> dict[str, Any]:
        """Force validation of the stored Nile session and return the current status."""
        status_payload = await self.get_status(account_id=account_id)
        if not status_payload:
            raise ConnectorError(
                "Amazon account is not connected. Use the Amazon connect flow to authenticate first."
            )
        return status_payload

    async def disconnect(self, *, account_id: str) -> None:
        """Best-effort logout followed by credential cleanup."""
        blob = await self.get_session_blob(account_id=account_id)
        if blob:
            try:
                await nile_logout(creds_blob=blob)
            except NileError:
                # Logout is best-effort; stored credentials are still removed below.
                pass

        await self.cred_svc.delete_credentials(account_id=account_id, platform="amazon")
