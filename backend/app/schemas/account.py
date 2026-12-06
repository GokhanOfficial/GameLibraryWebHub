from datetime import datetime
from typing import Optional, Literal
from pydantic import BaseModel, Field, field_validator


SUPPORTED_PLATFORMS = Literal["steam", "epic", "gog", "amazon"]


class AccountCreate(BaseModel):
    platform: SUPPORTED_PLATFORMS
    # Steam: required (SteamID64). Epic: optional until connected.
    external_id: Optional[str] = Field(
        None,
        min_length=1,
        max_length=255,
        description="SteamID64 for Steam; optional for Epic until connected",
    )
    display_name: str = Field(..., min_length=1, max_length=255)

    @field_validator("display_name", mode="before")
    @classmethod
    def strip_display_name(cls, v: str) -> str:
        return v.strip()

    @field_validator("external_id", mode="before")
    @classmethod
    def strip_external_id(cls, v: Optional[str]) -> Optional[str]:
        if v is None:
            return None
        v = v.strip()
        return v or None

    @field_validator("external_id")
    @classmethod
    def validate_external_id_by_platform(cls, v: Optional[str], info):
        platform = info.data.get("platform")
        if platform == "steam" and not v:
            raise ValueError("external_id is required for Steam (SteamID64)")
        return v


class EpicConnectRequest(BaseModel):
    """User-provided authorization code (or JSON containing authorizationCode)."""

    code: str = Field(..., min_length=1, max_length=10_000)

    @field_validator("code", mode="before")
    @classmethod
    def strip_code(cls, v: str) -> str:
        return v.strip()


class GOGCodeExchangeRequest(BaseModel):
    account_id: str = Field(..., min_length=1, max_length=36)
    code: str = Field(..., min_length=1, max_length=10_000)

    @field_validator("account_id", "code", mode="before")
    @classmethod
    def strip_required_fields(cls, v: str) -> str:
        return v.strip()


class AmazonCodeExchangeRequest(BaseModel):
    account_id: str = Field(..., min_length=1, max_length=36)
    code: str = Field(..., min_length=1, max_length=10_000)

    @field_validator("account_id", "code", mode="before")
    @classmethod
    def strip_required_fields(cls, v: str) -> str:
        return v.strip()


class GOGAuthUrlResponse(BaseModel):
    auth_url: str


class GOGStatusResponse(BaseModel):
    account_id: str
    is_connected: bool
    expires_at: Optional[datetime] = None
    external_user_id: Optional[str] = None


class AmazonAuthUrlResponse(BaseModel):
    auth_url: str


class AmazonStatusResponse(BaseModel):
    account_id: str
    is_connected: bool
    username: Optional[str] = None
    external_user_id: Optional[str] = None


class AccountUpdate(BaseModel):
    display_name: Optional[str] = Field(None, min_length=1, max_length=255)
    is_enabled: Optional[bool] = None

    @field_validator("display_name", mode="before")
    @classmethod
    def strip_whitespace(cls, v: Optional[str]) -> Optional[str]:
        if v is not None:
            return v.strip()
        return v


class AccountResponse(BaseModel):
    model_config = {"from_attributes": True}

    id: str
    platform: str
    display_name: str
    external_id: Optional[str] = None
    is_enabled: bool
    # For platforms that require an explicit connect step (Epic), this is computed
    # by the service layer.
    is_connected: Optional[bool] = None
    last_sync_at: Optional[datetime] = None
    last_error: Optional[str] = None
    created_at: datetime
    updated_at: datetime
    game_count: Optional[int] = None  # populated by service layer


class AccountListResponse(BaseModel):
    accounts: list[AccountResponse]
    total: int


class SyncResultResponse(BaseModel):
    account_id: str
    success: bool
    games_added: int = 0
    games_updated: int = 0
    games_removed: int = 0
    total_games: int = 0
    error: Optional[str] = None
    synced_at: datetime
