"""
Games API router.

Endpoints:
  GET /api/games       - List games (with FTS search, filters, pagination)
  GET /api/games/{id}  - Get game detail
"""
from typing import Optional
from fastapi import APIRouter, Depends, HTTPException, Query, status
from sqlalchemy.ext.asyncio import AsyncSession

from app.database import get_db
from app.auth.middleware import require_auth
from app.schemas.game import (
    GameListResponse,
    GameDetailResponse,
    GameListParams,
    SortField,
    SortOrder,
)
from app.services.game_service import GameService

router = APIRouter(
    prefix="/api/games",
    tags=["games"],
    dependencies=[Depends(require_auth)],
)


@router.get("", response_model=GameListResponse)
async def list_games(
    q: Optional[str] = Query(None, description="Full-text search query"),
    account_id: Optional[str] = Query(None, description="Filter by account ID"),
    platform: Optional[str] = Query(None, description="Filter by platform"),
    sort: SortField = Query("title", description="Sort field"),
    order: SortOrder = Query("asc", description="Sort order"),
    deduplicate: bool = Query(True, description="Merge same game across multiple accounts"),
    limit: int = Query(50, ge=1, le=200, description="Page size"),
    offset: int = Query(0, ge=0, description="Page offset"),
    db: AsyncSession = Depends(get_db),
):
    """
    List games with optional full-text search, filtering, and sorting.

    - **q**: Full-text search using FTS5 (searches title, account name, platform)
    - **account_id**: Filter to a specific account
    - **platform**: Filter by platform (steam, epic, gog, amazon)
    - **sort**: Sort by title, playtime, last_played, or recently_added
    - **order**: asc or desc
    - **limit**: Page size (1-200, default 50)
    - **offset**: Page offset for pagination
    """
    params = GameListParams(
        q=q,
        account_id=account_id,
        platform=platform,
        sort=sort,
        order=order,
        deduplicate=deduplicate,
        limit=limit,
        offset=offset,
    )
    svc = GameService(db)
    return await svc.get_list(params)


@router.get("/{game_id}", response_model=GameDetailResponse)
async def get_game(
    game_id: str,
    db: AsyncSession = Depends(get_db),
):
    """Get full details for a single game."""
    svc = GameService(db)
    game = await svc.get_by_id(game_id)
    if not game:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Game not found: {game_id}",
        )
    return game
