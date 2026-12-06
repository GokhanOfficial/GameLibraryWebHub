from app.connectors.base import BaseConnector, ConnectorRegistry, CoverUrls
from app.connectors.steam import SteamConnector
from app.connectors.epic import EpicConnector
from app.connectors import gog_stub, amazon_stub  # noqa: F401 — registers connectors

__all__ = [
    "BaseConnector",
    "ConnectorRegistry",
    "CoverUrls",
    "SteamConnector",
    "EpicConnector",
]
