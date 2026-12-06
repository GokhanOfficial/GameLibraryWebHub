"""
Auth API router.

Endpoints:
  POST /api/auth/login - Login with admin password, get JWT
  GET  /api/auth/me    - Check auth status
"""
from fastapi import APIRouter, HTTPException, status

from app.config import settings
from app.auth.middleware import (
    LoginRequest,
    TokenResponse,
    AuthStatus,
    create_access_token,
)

router = APIRouter(
    prefix="/api/auth",
    tags=["auth"],
)


@router.post("/login", response_model=TokenResponse)
async def login(data: LoginRequest):
    """
    Login with the admin password to get a JWT token.

    Only available when ADMIN_PASSWORD is configured.
    Returns a Bearer token to use in subsequent requests.
    """
    if not settings.auth_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Authentication is not enabled (ADMIN_PASSWORD not set).",
        )

    if data.password != settings.ADMIN_PASSWORD:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Incorrect password.",
        )

    token = create_access_token()
    return TokenResponse(token=token)


@router.get("/me", response_model=AuthStatus)
async def auth_status():
    """Check whether authentication is enabled and the current auth status."""
    return AuthStatus(
        authenticated=True,  # If we got here, auth passed (or is disabled)
        auth_enabled=settings.auth_enabled,
    )
