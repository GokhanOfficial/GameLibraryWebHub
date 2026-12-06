"""
Accounts API router.

Endpoints:
  GET    /api/accounts           - List all accounts
  POST   /api/accounts           - Create a new account
  PATCH  /api/accounts/{id}      - Update display_name / is_enabled
  DELETE /api/accounts/{id}      - Delete account + its games
  POST   /api/accounts/{id}/sync - Trigger manual sync
"""
import logging
from fastapi import APIRouter, Depends, HTTPException, status
from sqlalchemy.ext.asyncio import AsyncSession

from app.database import get_db
from app.auth.middleware import require_auth
from app.schemas.account import (
    AccountCreate,
    AccountUpdate,
    AccountResponse,
    AccountListResponse,
    SyncResultResponse,
)
from app.services.account_service import AccountService
from app.services.sync_service import SyncService

logger = logging.getLogger(__name__)

router = APIRouter(
    prefix="/api/accounts",
    tags=["accounts"],
    dependencies=[Depends(require_auth)],
)


@router.get("", response_model=AccountListResponse)
async def list_accounts(db: AsyncSession = Depends(get_db)):
    """List all accounts with game counts."""
    svc = AccountService(db)
    accounts = await svc.get_all()
    return AccountListResponse(accounts=accounts, total=len(accounts))


@router.post("", response_model=AccountResponse, status_code=status.HTTP_201_CREATED)
async def create_account(
    data: AccountCreate,
    db: AsyncSession = Depends(get_db),
):
    """Create a new platform account."""
    svc = AccountService(db)
    try:
        account = await svc.create(data)
        await db.commit()
        resp = AccountResponse.model_validate(account)
        resp.game_count = 0
        resp.is_connected = False if account.platform in {"epic", "gog", "amazon"} else True
        return resp
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_409_CONFLICT, detail=str(e))


@router.patch("/{account_id}", response_model=AccountResponse)
async def update_account(
    account_id: str,
    data: AccountUpdate,
    db: AsyncSession = Depends(get_db),
):
    """Update account display_name and/or is_enabled."""
    svc = AccountService(db)
    try:
        account = await svc.update(account_id, data)
        await db.commit()
        return AccountResponse.model_validate(account)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


@router.delete("/{account_id}", status_code=status.HTTP_204_NO_CONTENT)
async def delete_account(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    """Delete an account and all its games."""
    svc = AccountService(db)
    try:
        await svc.delete(account_id)
        await db.commit()
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))


@router.post("/{account_id}/sync", response_model=SyncResultResponse)
async def sync_account(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    """Trigger a manual sync for a specific account."""
    account_svc = AccountService(db)
    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))

    if not account.is_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is disabled. Enable it before syncing.",
        )

    sync_svc = SyncService(db)
    result = await sync_svc.sync_account(account)

    if not result.success:
        # Return 200 with error details (sync ran but failed)
        logger.warning("Sync failed for account %s: %s", account_id, result.error)

    return result
