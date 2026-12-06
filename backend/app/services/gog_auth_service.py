"""GOG OAuth and API helper service.

Handles:
- Building the browser login URL
- Exchanging authorization codes for tokens
- Refreshing expiring tokens
- Persisting encrypted token blobs via CredentialsService
- Fetching lightweight GOG account metadata for account linking
"""

from __future__ import annotations

import json
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from typing import Any
from urllib.parse import urlencode, urlparse, parse_qs

import httpx

from app.config import settings
from app.connectors.base import ConnectorError
from app.services.credentials_service import CredentialsService


@dataclass
class GOGTokenBundle:
    access_token: str
    refresh_token: str
    token_type: str
    expires_in: int
    expires_at: str
    scope: str
    session_id: str | None
    user_id: str | None
    obtained_at: str

    def to_json_bytes(self) -> bytes:
        return json.dumps(
            {
                "access_token": self.access_token,
                "refresh_token": self.refresh_token,
                "token_type": self.token_type,
                "expires_in": self.expires_in,
                "expires_at": self.expires_at,
                "scope": self.scope,
                "session_id": self.session_id,
                "user_id": self.user_id,
                "obtained_at": self.obtained_at,
            }
        ).encode("utf-8")

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> "GOGTokenBundle":
        return cls(
            access_token=str(data.get("access_token") or ""),
            refresh_token=str(data.get("refresh_token") or ""),
            token_type=str(data.get("token_type") or "bearer"),
            expires_in=int(data.get("expires_in") or 0),
            expires_at=str(data.get("expires_at") or ""),
            scope=str(data.get("scope") or ""),
            session_id=str(data["session_id"]) if data.get("session_id") is not None else None,
            user_id=str(data["user_id"]) if data.get("user_id") is not None else None,
            obtained_at=str(data.get("obtained_at") or ""),
        )

    @classmethod
    def from_token_response(cls, payload: dict[str, Any]) -> "GOGTokenBundle":
        now = datetime.now(timezone.utc)
        expires_in = int(payload.get("expires_in") or 0)
        expires_at = now + timedelta(seconds=expires_in)
        return cls(
            access_token=str(payload.get("access_token") or ""),
            refresh_token=str(payload.get("refresh_token") or ""),
            token_type=str(payload.get("token_type") or "bearer"),
            expires_in=expires_in,
            expires_at=expires_at.isoformat(),
            scope=str(payload.get("scope") or ""),
            session_id=str(payload["session_id"]) if payload.get("session_id") is not None else None,
            user_id=str(payload["user_id"]) if payload.get("user_id") is not None else None,
            obtained_at=now.isoformat(),
        )

    def is_expiring_soon(self, *, skew_seconds: int = 120) -> bool:
        if not self.expires_at:
            return True
        try:
            expires_at = datetime.fromisoformat(self.expires_at)
        except ValueError:
            return True
        now = datetime.now(timezone.utc)
        return expires_at <= now + timedelta(seconds=skew_seconds)


def _extract_gog_code(raw_value: str) -> str:
    value = raw_value.strip()
    if not value:
        return value

    if value.startswith("http://") or value.startswith("https://"):
        parsed = urlparse(value)
        query = parse_qs(parsed.query)
        code_values = query.get("code") or []
        code = (code_values[0] if code_values else "").strip()
        return code or value

    return value


class GOGAuthService:
    AUTH_URL = "https://auth.gog.com/auth"
    TOKEN_URL = "https://auth.gog.com/token"
    USER_DATA_URL = "https://embed.gog.com/userData.json"

    def __init__(self, db) -> None:
        self.db = db
        self.cred_svc = CredentialsService(db)

    @property
    def client_id(self) -> str:
        return settings.GOG_CLIENT_ID

    @property
    def client_secret(self) -> str:
        return settings.GOG_CLIENT_SECRET

    @property
    def redirect_uri(self) -> str:
        return settings.GOG_REDIRECT_URI

    def ensure_configured(self) -> None:
        missing = []
        if not self.client_id:
            missing.append("GOG_CLIENT_ID")
        if not self.client_secret:
            missing.append("GOG_CLIENT_SECRET")
        if not self.redirect_uri:
            missing.append("GOG_REDIRECT_URI")
        if missing:
            raise ConnectorError(
                "GOG is not configured. Missing: " + ", ".join(missing)
            )

    def build_auth_url(self) -> str:
        self.ensure_configured()
        query = urlencode(
            {
                "client_id": self.client_id,
                "redirect_uri": self.redirect_uri,
                "response_type": "code",
                "layout": "client2",
            }
        )
        return f"{self.AUTH_URL}?{query}"

    async def exchange_code(self, *, account_id: str, code: str) -> GOGTokenBundle:
        self.ensure_configured()
        normalized_code = _extract_gog_code(code)
        payload = await self._request_token(
            {
                "client_id": self.client_id,
                "client_secret": self.client_secret,
                "grant_type": "authorization_code",
                "code": normalized_code,
                "redirect_uri": self.redirect_uri,
            }
        )
        bundle = GOGTokenBundle.from_token_response(payload)
        await self.cred_svc.upsert_encrypted_blob(
            account_id=account_id,
            platform="gog",
            plaintext_blob=bundle.to_json_bytes(),
        )
        return bundle

    async def get_valid_access_token(self, *, account_id: str) -> str:
        bundle = await self.get_token_bundle(account_id=account_id)
        if not bundle:
            raise ConnectorError(
                "GOG account is not connected. Use the GOG Connect flow to authenticate first."
            )

        if bundle.is_expiring_soon():
            bundle = await self.refresh_token(account_id=account_id, refresh_token=bundle.refresh_token)

        if not bundle.access_token:
            raise ConnectorError("GOG access token is missing.")

        return bundle.access_token

    async def get_token_bundle(self, *, account_id: str) -> GOGTokenBundle | None:
        blob = await self.cred_svc.get_decrypted_blob(account_id=account_id, platform="gog")
        if not blob:
            return None
        try:
            payload = json.loads(blob.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as exc:
            raise ConnectorError("Stored GOG credentials are invalid.") from exc
        return GOGTokenBundle.from_dict(payload)

    async def refresh_token(self, *, account_id: str, refresh_token: str) -> GOGTokenBundle:
        self.ensure_configured()
        if not refresh_token:
            raise ConnectorError("GOG refresh token is missing.")

        payload = await self._request_token(
            {
                "client_id": self.client_id,
                "client_secret": self.client_secret,
                "grant_type": "refresh_token",
                "refresh_token": refresh_token,
            }
        )
        bundle = GOGTokenBundle.from_token_response(payload)
        await self.cred_svc.upsert_encrypted_blob(
            account_id=account_id,
            platform="gog",
            plaintext_blob=bundle.to_json_bytes(),
        )
        return bundle

    async def fetch_user_data(self, *, access_token: str) -> dict[str, Any]:
        headers = {"Authorization": f"Bearer {access_token}"}
        async with httpx.AsyncClient(timeout=20.0) as client:
            try:
                response = await client.get(self.USER_DATA_URL, headers=headers)
                response.raise_for_status()
            except httpx.TimeoutException as exc:
                raise ConnectorError(f"GOG userData request timed out: {exc}") from exc
            except httpx.HTTPStatusError as exc:
                raise ConnectorError(
                    f"GOG userData returned HTTP {exc.response.status_code}"
                ) from exc
            except httpx.RequestError as exc:
                raise ConnectorError(f"GOG userData request failed: {exc}") from exc
        return response.json()

    async def _request_token(self, params: dict[str, str]) -> dict[str, Any]:
        async with httpx.AsyncClient(timeout=20.0) as client:
            try:
                response = await client.get(self.TOKEN_URL, params=params)
                response.raise_for_status()
            except httpx.TimeoutException as exc:
                raise ConnectorError(f"GOG token request timed out: {exc}") from exc
            except httpx.HTTPStatusError as exc:
                detail = exc.response.text[:500]
                raise ConnectorError(
                    f"GOG token endpoint returned HTTP {exc.response.status_code}: {detail}"
                ) from exc
            except httpx.RequestError as exc:
                raise ConnectorError(f"GOG token request failed: {exc}") from exc

        payload = response.json()
        if not payload.get("access_token"):
            raise ConnectorError("GOG token response did not contain an access token.")
        if not payload.get("refresh_token"):
            raise ConnectorError("GOG token response did not contain a refresh token.")
        return payload
