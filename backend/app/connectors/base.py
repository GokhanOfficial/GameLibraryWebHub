"""
Base connector interface and registry for platform integrations.

To add a new platform:
1. Create a new file in app/connectors/ (e.g., epic.py)
2. Subclass BaseConnector and set class variables: platform, display_name
3. Implement fetch_library(), normalize(), and resolve_cover_urls()
4. Decorate the class with @ConnectorRegistry.register
5. Import the module in app/connectors/__init__.py
"""
from abc import ABC, abstractmethod
from dataclasses import dataclass
from typing import ClassVar, Any, TYPE_CHECKING

if TYPE_CHECKING:
    from app.models.account import Account


@dataclass
class CoverUrls:
    portrait_url: str | None
    landscape_url: str | None


@dataclass
class GameCreate:
    """Canonical game data ready to be written to the database."""
    platform_app_id: str
    title: str
    playtime_minutes: int
    last_played_at: Any  # datetime | None
    cover_portrait_url: str | None
    cover_landscape_url: str | None
    store_url: str | None
    raw_payload: str | None  # JSON string


class BaseConnector(ABC):
    """
    Abstract base class for platform connectors.

    Each platform (Steam, Epic, GOG, etc.) must implement this interface.
    The connector is responsible for:
    - Fetching the raw game library from the platform API
    - Normalizing raw data into the canonical GameCreate schema
    - Resolving cover image URLs (portrait preferred, landscape fallback)
    """

    platform: ClassVar[str]       # e.g. 'steam'
    display_name: ClassVar[str]   # e.g. 'Steam'
    is_implemented: ClassVar[bool] = True  # False for stubs

    @abstractmethod
    async def fetch_library(self, account: "Account") -> list[dict[str, Any]]:
        """
        Fetch all games from the platform for the given account.

        Returns a list of raw dicts from the platform API.
        Raises ConnectorError on failure.
        """
        ...

    @abstractmethod
    def normalize(self, raw: dict[str, Any], account: "Account") -> GameCreate:
        """
        Convert platform-specific raw game data to canonical GameCreate.

        This is a synchronous method — cover URL resolution is done separately
        via resolve_cover_urls() to allow batching.
        """
        ...

    @abstractmethod
    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        """
        Return the portrait and landscape cover image URLs for a game.

        Note: This returns URL strings only — actual HTTP validation is done
        by the MediaResolver to allow batching with concurrency control.
        """
        ...


class ConnectorNotImplementedError(NotImplementedError):
    """Raised when a stub connector's methods are called."""
    pass


class ConnectorError(Exception):
    """Raised when a connector encounters an API or network error."""
    pass


class ConnectorRegistry:
    """
    Registry for platform connectors.

    Connectors register themselves via the @ConnectorRegistry.register decorator.
    The registry is used by the sync service to look up the correct connector
    for a given platform.
    """

    _connectors: ClassVar[dict[str, type[BaseConnector]]] = {}

    @classmethod
    def register(cls, connector_class: type[BaseConnector]) -> type[BaseConnector]:
        """Decorator to register a connector class."""
        cls._connectors[connector_class.platform] = connector_class
        return connector_class

    @classmethod
    def get(cls, platform: str) -> type[BaseConnector]:
        """Get a connector class by platform name."""
        if platform not in cls._connectors:
            raise ValueError(
                f"No connector registered for platform: {platform!r}. "
                f"Available: {list(cls._connectors.keys())}"
            )
        return cls._connectors[platform]

    @classmethod
    def get_instance(cls, platform: str) -> BaseConnector:
        """Get an instantiated connector for the given platform."""
        return cls.get(platform)()

    @classmethod
    def available_platforms(cls) -> list[str]:
        """Return list of all registered platform names."""
        return list(cls._connectors.keys())

    @classmethod
    def implemented_platforms(cls) -> list[str]:
        """Return list of platforms with full implementations (not stubs)."""
        return [
            p for p, c in cls._connectors.items()
            if getattr(c, "is_implemented", True)
        ]

    @classmethod
    def all_platform_info(cls) -> list[dict[str, Any]]:
        """Return info about all registered platforms."""
        return [
            {
                "platform": c.platform,
                "display_name": c.display_name,
                "is_implemented": getattr(c, "is_implemented", True),
            }
            for c in cls._connectors.values()
        ]
