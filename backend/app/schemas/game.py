from datetime import datetime
from typing import Optional, Literal
from pydantic import BaseModel, Field


SortField = Literal["title", "playtime", "last_played", "recently_added"]
SortOrder = Literal["asc", "desc"]


class AccountOwnership(BaseModel):
    """Represents one account that owns a game."""
    account_id: str
    display_name: str
    platform: str
    playtime_minutes: int
    last_played_at: Optional[datetime] = None


class GameResponse(BaseModel):
    model_config = {"from_attributes": True}

    id: str
    account_id: str
    platform: str
    platform_app_id: str
    title: str
    playtime_minutes: int
    last_played_at: Optional[datetime] = None
    cover_portrait_url: Optional[str] = None
    cover_landscape_url: Optional[str] = None
    store_url: Optional[str] = None
    created_at: datetime
    updated_at: datetime
    # Populated by join — pipe-separated when multiple accounts own the game
    account_display_name: Optional[str] = None
    # Populated for deduplicated view
    owned_by: list[AccountOwnership] = Field(default_factory=list)
    total_playtime_minutes: Optional[int] = None  # sum across all accounts


class GameDetailResponse(GameResponse):
    raw_payload: Optional[str] = None  # JSON string


class GameListResponse(BaseModel):
    games: list[GameResponse]
    total: int
    limit: int
    offset: int


class GameListParams(BaseModel):
    q: Optional[str] = Field(None, description="Full-text search query")
    account_id: Optional[str] = Field(None, description="Filter by account ID")
    platform: Optional[str] = Field(None, description="Filter by platform")
    sort: SortField = Field("title", description="Sort field")
    order: SortOrder = Field("asc", description="Sort order")
    limit: int = Field(50, ge=1, le=200, description="Page size")
    offset: int = Field(0, ge=0, description="Page offset")
    deduplicate: bool = Field(True, description="Merge same game across multiple accounts into one result")
