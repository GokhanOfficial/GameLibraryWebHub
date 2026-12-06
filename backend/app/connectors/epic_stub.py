"""Epic Games stub connector.

NOTE: Epic is implemented in [`python.EpicConnector`](backend/app/connectors/epic.py:1).
This stub is retained only for historical context.
"""
from typing import Any, TYPE_CHECKING

from app.connectors.base import (
    BaseConnector,
    ConnectorRegistry,
    ConnectorNotImplementedError,
    CoverUrls,
    GameCreate,
)

if TYPE_CHECKING:
    from app.models.account import Account


@ConnectorRegistry.register
class EpicStubConnector(BaseConnector):
    platform = "epic"
    display_name = "Epic Games"
    is_implemented = False

    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        raise ConnectorNotImplementedError(
            "Epic Games connector is not yet implemented. Coming soon!"
        )

    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        raise ConnectorNotImplementedError(
            "Epic Games connector is not yet implemented. Coming soon!"
        )

    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        raise ConnectorNotImplementedError(
            "Epic Games connector is not yet implemented. Coming soon!"
        )
