"""GOG auth router.

Flow:
1) Create account (platform='gog') via /api/accounts
2) Request auth URL
3) Complete browser login on GOG
4) Exchange returned code
5) Trigger immediate sync after successful connect
"""

from __future__ import annotations

import logging
from datetime import datetime

from fastapi import APIRouter, Depends, HTTPException, status
from sqlalchemy import delete
from sqlalchemy.ext.asyncio import AsyncSession

from app.auth.middleware import require_auth
from app.connectors.base import ConnectorError
from app.database import get_db
from app.fts.setup import delete_fts_entries_by_account
from app.models.game import Game
from app.schemas.account import (
    GOGAuthUrlResponse,
    GOGCodeExchangeRequest,
    GOGStatusResponse,
    SyncResultResponse,
)
from app.services.account_service import AccountService
from app.services.credentials_service import CredentialsService
from app.services.gog_auth_service import GOGAuthService
from app.services.sync_service import SyncService

logger = logging.getLogger(__name__)

router = APIRouter(
    prefix="/api/gog",
    tags=["gog"],
    dependencies=[Depends(require_auth)],
)


@router.get("/accounts/{account_id}/auth-url", response_model=GOGAuthUrlResponse)
async def gog_auth_url(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    gog_auth_svc = GOGAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "gog":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not a GOG account.",
        )

    try:
        auth_url = gog_auth_svc.build_auth_url()
    except ConnectorError as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    return GOGAuthUrlResponse(auth_url=auth_url)


@router.post("/exchange-code", response_model=SyncResultResponse)
async def gog_exchange_code(
    data: GOGCodeExchangeRequest,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    gog_auth_svc = GOGAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(data.account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "gog":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not a GOG account.",
        )

    if not account.is_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is disabled. Enable it before connecting.",
        )

    try:
        bundle = await gog_auth_svc.exchange_code(account_id=account.id, code=data.code)
        user_data = await gog_auth_svc.fetch_user_data(access_token=bundle.access_token)
    except ConnectorError as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    external_user_id = str(user_data.get("userId") or "").strip()
    if external_user_id:
        account.external_id = external_user_id

    if not account.display_name.strip() and user_data.get("username"):
        account.display_name = str(user_data["username"]).strip()

    await db.commit()

    sync_svc = SyncService(db)
    return await sync_svc.sync_account(account)


@router.get("/accounts/{account_id}/status", response_model=GOGStatusResponse)
async def gog_status(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    gog_auth_svc = GOGAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "gog":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not a GOG account.",
        )

    try:
        bundle = await gog_auth_svc.get_token_bundle(account_id=account.id)
    except ConnectorError as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    expires_at = None
    if bundle and bundle.expires_at:
        try:
            expires_at = datetime.fromisoformat(bundle.expires_at)
        except ValueError:
            expires_at = None

    return GOGStatusResponse(
        account_id=account.id,
        is_connected=bundle is not None,
        expires_at=expires_at,
        external_user_id=account.external_id,
    )


@router.post("/accounts/{account_id}/disconnect", status_code=status.HTTP_204_NO_CONTENT)
async def gog_disconnect(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    cred_svc = CredentialsService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "gog":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not a GOG account.",
        )

    await cred_svc.delete_credentials(account_id=account_id, platform="gog")

    conn = await db.connection()
    await delete_fts_entries_by_account(conn, account_id)
    await db.execute(delete(Game).where(Game.account_id == account_id))

    account.external_id = None
    await db.commit()

    logger.info("Disconnected GOG account %s", account_id)
