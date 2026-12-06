from app.routers.accounts import router as accounts_router
from app.routers.games import router as games_router
from app.routers.stats import router as stats_router
from app.routers.auth import router as auth_router
from app.routers.epic_auth import router as epic_auth_router
from app.routers.gog_auth import router as gog_auth_router
from app.routers.amazon_auth import router as amazon_auth_router

__all__ = [
    "accounts_router",
    "games_router",
    "stats_router",
    "auth_router",
    "epic_auth_router",
    "gog_auth_router",
    "amazon_auth_router",
]
