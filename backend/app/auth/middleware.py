"""
Optional simple authentication middleware.

If ADMIN_PASSWORD is set in environment, all API endpoints require a valid JWT.
If ADMIN_PASSWORD is not set, all endpoints are open (no auth required).

Usage:
  POST /api/auth/login  { "password": "..." }  → { "token": "..." }
  All other requests: Authorization: Bearer <token>
"""
import logging
from datetime import datetime, timedelta, timezone
from typing import Optional

from fastapi import Depends, HTTPException, status
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
from jose import JWTError, jwt
from pydantic import BaseModel

from app.config import settings

logger = logging.getLogger(__name__)

security = HTTPBearer(auto_error=False)


class LoginRequest(BaseModel):
    password: str


class TokenResponse(BaseModel):
    token: str
    token_type: str = "bearer"


class AuthStatus(BaseModel):
    authenticated: bool
    auth_enabled: bool


def create_access_token() -> str:
    """Create a JWT access token."""
    expire = datetime.now(timezone.utc) + timedelta(hours=settings.JWT_EXPIRE_HOURS)
    payload = {
        "sub": "admin",
        "exp": expire,
        "iat": datetime.now(timezone.utc),
    }
    return jwt.encode(payload, settings.JWT_SECRET_KEY, algorithm=settings.JWT_ALGORITHM)


def verify_token(token: str) -> bool:
    """Verify a JWT token. Returns True if valid."""
    try:
        payload = jwt.decode(
            token,
            settings.JWT_SECRET_KEY,
            algorithms=[settings.JWT_ALGORITHM],
        )
        return payload.get("sub") == "admin"
    except JWTError:
        return False


async def require_auth(
    credentials: Optional[HTTPAuthorizationCredentials] = Depends(security),
) -> None:
    """
    FastAPI dependency that enforces authentication if ADMIN_PASSWORD is set.

    If auth is disabled (no ADMIN_PASSWORD), this is a no-op.
    If auth is enabled, validates the Bearer JWT token.
    """
    if not settings.auth_enabled:
        return  # Auth disabled — allow all requests

    if not credentials:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Authentication required. Provide a Bearer token.",
            headers={"WWW-Authenticate": "Bearer"},
        )

    if not verify_token(credentials.credentials):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid or expired token.",
            headers={"WWW-Authenticate": "Bearer"},
        )
