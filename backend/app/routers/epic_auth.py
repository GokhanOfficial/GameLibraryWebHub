"""Epic (Legendary) auth router.

Two-step flow:
1) Create account (platform='epic') via /api/accounts
2) Connect via authorizationCode (or JSON containing authorizationCode)

Behavior:
- Connect triggers immediate sync.
- Disconnect logs out (best-effort), deletes credentials, deletes account games.

Important:
- When deleting games directly, also delete FTS entries (FTS is maintained via
  the games_fts_content table).
"""

from __future__ import annotations

import logging

from fastapi import APIRouter, Depends, HTTPException, status
from sqlalchemy import delete
from sqlalchemy.ext.asyncio import AsyncSession

from app.auth.middleware import require_auth
from app.database import get_db
from app.schemas.account import EpicConnectRequest, SyncResultResponse
from app.services.account_service import AccountService
from app.services.credentials_service import CredentialsService
from app.services.sync_service import SyncService
from app.legendary.runner import epic_auth_with_code, epic_logout, LegendaryError
from app.models.game import Game
from app.fts.setup import delete_fts_entries_by_account

logger = logging.getLogger(__name__)

router = APIRouter(
    prefix="/api/epic",
    tags=["epic"],
    dependencies=[Depends(require_auth)],
)


@router.post("/accounts/{account_id}/connect", response_model=SyncResultResponse)
async def epic_connect(
    account_id: str,
    data: EpicConnectRequest,
    db: AsyncSession = Depends(get_db),
):
    """Connect an Epic account by completing Legendary auth with an authorizationCode.

    Returns a SyncResult (sync is triggered automatically after successful connect).
    """

    account_svc = AccountService(db)
    cred_svc = CredentialsService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))

    if account.platform != "epic":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Epic account.",
        )

    if not account.is_enabled:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is disabled. Enable it before connecting.",
        )

    existing_blob = await cred_svc.get_decrypted_blob(account_id=account_id, platform="epic")

    try:
        plaintext_blob, status_obj = await epic_auth_with_code(
            code_or_json=data.code,
            existing_blob=existing_blob,
        )
    except LegendaryError as e:
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=str(e))

    # Persist credentials
    await cred_svc.upsert_encrypted_blob(
        account_id=account_id,
        platform="epic",
        plaintext_blob=plaintext_blob,
    )

    # Update external_id with Epic account name from status
    epic_account_name = (status_obj.get("account") or "").strip()
    if epic_account_name:
        account.external_id = epic_account_name

    await db.commit()

    # Trigger immediate sync
    sync_svc = SyncService(db)
    result = await sync_svc.sync_account(account)
    return result


@router.post("/accounts/{account_id}/disconnect", status_code=status.HTTP_204_NO_CONTENT)
async def epic_disconnect(
    account_id: str,
    db: AsyncSession = Depends(get_db),
):
    """Disconnect an Epic account.

    - Best-effort `legendary auth --delete`
    - Delete stored credentials
    - Delete games for the account
    """

    account_svc = AccountService(db)
    cred_svc = CredentialsService(db)

    try:
        account = await account_svc.get_by_id_or_raise(account_id)
    except ValueError as e:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=str(e))

    if account.platform != "epic":
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Account is not an Epic account.",
        )

    blob = await cred_svc.get_decrypted_blob(account_id=account_id, platform="epic")
    if blob:
        try:
            await epic_logout(creds_blob=blob)
        except Exception as e:
            logger.warning("Epic logout failed (ignored): %s", e)

    await cred_svc.delete_credentials(account_id=account_id, platform="epic")

    # Delete FTS entries first, then games for the account
    conn = await db.connection()
    await delete_fts_entries_by_account(conn, account_id)

    await db.execute(delete(Game).where(Game.account_id == account_id))

    # Clear external_id
    account.external_id = None

    await db.commit()
