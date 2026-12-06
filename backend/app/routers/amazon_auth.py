"""Amazon Games auth router.

Flow:
1) Create account (platform='amazon') via /api/accounts
2) Request a Nile login URL
3) Complete browser login on Amazon
4) Exchange the returned authorization code
5) Trigger immediate sync after successful connect
"""

from __future__ import annotations

import logging

from fastapi import APIRouter, Depends, HTTPException, status
from sqlalchemy import delete
from sqlalchemy.ext.asyncio import AsyncSession

from app.auth.middleware import require_auth
from app.database import get_db
from app.fts.setup import delete_fts_entries_by_account
from app.models.game import Game
from app.schemas.account import (
    AmazonAuthUrlResponse,
    AmazonCodeExchangeRequest,
    AmazonStatusResponse,
    SyncResultResponse,
)
from app.services.account_service import AccountService
from app.services.amazon_auth_service import AmazonAuthService
from app.services.sync_service import SyncService

logger = logging.getLogger(__name__)

router = APIRouter(
    prefix="/api/amazon",
    tags=["amazon"],
    dependencies=[Depends(require_auth)],
)


@router.get("/accounts/{account_id}/auth-url", response_model=AmazonAuthUrlResponse)
async def amazon_auth_url(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    amazon_auth_svc = AmazonAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "amazon":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Amazon account.",
        )

    if not account.is_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is disabled. Enable it before connecting.",
        )

    try:
        pending = await amazon_auth_svc.begin_login(account_id=account.id)
    except Exception as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    return AmazonAuthUrlResponse(auth_url=pending.login_url)


@router.post("/exchange-code", response_model=SyncResultResponse)
async def amazon_exchange_code(
    data: AmazonCodeExchangeRequest,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    amazon_auth_svc = AmazonAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(data.account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "amazon":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Amazon account.",
        )

    if not account.is_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is disabled. Enable it before connecting.",
        )

    try:
        status_payload = await amazon_auth_svc.complete_login(
            account_id=account.id,
            code=data.code,
        )
    except Exception as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    username = str(
        status_payload.get("Username")
        or status_payload.get("username")
        or ""
    ).strip()
    if username:
        account.external_id = username
        if not account.display_name.strip():
            account.display_name = username

    await db.commit()

    sync_svc = SyncService(db)
    return await sync_svc.sync_account(account)


@router.get("/accounts/{account_id}/status", response_model=AmazonStatusResponse)
async def amazon_status(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    amazon_auth_svc = AmazonAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "amazon":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Amazon account.",
        )

    try:
        status_payload = await amazon_auth_svc.get_status(account_id=account.id)
    except Exception as exc:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(exc))

    username = None
    is_connected = False
    if status_payload:
        username = str(
            status_payload.get("Username")
            or status_payload.get("username")
            or ""
        ).strip() or None
        raw_logged_in = status_payload.get("LoggedIn")
        is_connected = bool(raw_logged_in) if raw_logged_in is not None else bool(username)

    return AmazonStatusResponse(
        account_id=account.id,
        is_connected=is_connected,
        username=username,
        external_user_id=account.external_id,
    )


@router.post("/accounts/{account_id}/disconnect", status_code=status.HTTP_204_NO_CONTENT)
async def amazon_disconnect(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    account_svc = AccountService(db)
    amazon_auth_svc = AmazonAuthService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as exc:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(exc))

    if account.platform != "amazon":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Amazon account.",
        )

    await amazon_auth_svc.disconnect(account_id=account_id)

    conn = await db.connection()
    await delete_fts_entries_by_account(conn, account_id)
    await db.execute(delete(Game).where(Game.account_id == account_id))

    account.external_id = None
    await db.commit()

    logger.info("Disconnected Amazon account %s", account_id)
