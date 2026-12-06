"""
Stats API router.

Endpoints:
  GET /api/stats - Get aggregate statistics
"""
from fastapi import APIRouter, Depends
from sqlalchemy.ext.asyncio import AsyncSession

from app.database import get_db
from app.auth.middleware import require_auth
from app.schemas.stats import StatsResponse
from app.services.stats_service import StatsService

router = APIRouter(
    prefix="/api/stats",
    tags=["stats"],
    dependencies=[Depends(require_auth)],
)


@router.get("", response_model=StatsResponse)
async def get_stats(db: AsyncSession = Depends(get_db)):
    """
    Get aggregate statistics across all accounts and games.

    Returns:
    - Total game count
    - Total account count
    - Total playtime in hours
    - Games broken down by platform
    - Games broken down by account
    - Last sync timestamp
    - Recently played games (up to 10)
    """
    svc = StatsService(db)
    return await svc.get_stats()
