from datetime import datetime
from typing import Optional
from pydantic import BaseModel


class AccountGameCount(BaseModel):
    account_id: str
    display_name: str
    platform: str
    game_count: int


class PlatformGameCount(BaseModel):
    platform: str
    game_count: int


class RecentGame(BaseModel):
    id: str
    title: str
    platform: str
    cover_portrait_url: Optional[str] = None
    cover_landscape_url: Optional[str] = None
    last_played_at: Optional[datetime] = None
    playtime_minutes: int


class StatsResponse(BaseModel):
    total_games: int
    total_accounts: int
    total_playtime_hours: float
    games_by_platform: list[PlatformGameCount]
    games_by_account: list[AccountGameCount]
    last_sync_at: Optional[datetime] = None
    recently_played: list[RecentGame]
