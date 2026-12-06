"""
Game Library Hub — FastAPI application entry point.
"""
import logging
from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from app.config import settings
from app.database import engine, create_tables
from app.scheduler.jobs import start_scheduler, stop_scheduler
from app.routers import (
    accounts_router,
    games_router,
    stats_router,
    auth_router,
    epic_auth_router,
    gog_auth_router,
    amazon_auth_router,
)

logging.basicConfig(
    level=logging.DEBUG if settings.DEBUG else logging.INFO,
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
)
# Reduce noisy HTTP client logs (e.g. Steam CDN HEAD 404s during cover resolution)
logging.getLogger("httpx").setLevel(logging.WARNING)

logger = logging.getLogger(__name__)


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Application lifespan: startup and shutdown logic."""
    # --- Startup ---
    logger.info("Starting %s v%s", settings.APP_TITLE, settings.APP_VERSION)

    # Create DB tables (idempotent)
    await create_tables()
    logger.info("Database tables ready (FTS5 managed by Alembic migration)")

    # Start background scheduler
    start_scheduler()

    yield

    # --- Shutdown ---
    stop_scheduler()
    await engine.dispose()
    logger.info("Shutdown complete")


def create_app() -> FastAPI:
    app = FastAPI(
        title=settings.APP_TITLE,
        version=settings.APP_VERSION,
        description=(
            "Game Library Hub API — aggregate your game libraries from Steam "
            "and other platforms in one place."
        ),
        docs_url="/api/docs",
        redoc_url="/api/redoc",
        openapi_url="/api/openapi.json",
        lifespan=lifespan,
    )

    # CORS
    app.add_middleware(
        CORSMiddleware,
        allow_origins=settings.cors_origins_list,
        allow_credentials=True,
        allow_methods=["*"],
        allow_headers=["*"],
    )

    # Routers
    app.include_router(auth_router)
    app.include_router(accounts_router)
    app.include_router(games_router)
    app.include_router(stats_router)
    app.include_router(epic_auth_router)
    app.include_router(gog_auth_router)
    app.include_router(amazon_auth_router)

    @app.get("/api/health", tags=["health"])
    async def health_check():
        """Health check endpoint."""
        return {
            "status": "ok",
            "version": settings.APP_VERSION,
            "auth_enabled": settings.auth_enabled,
        }

    @app.get("/api/platforms", tags=["platforms"])
    async def list_platforms():
        """List all registered platform connectors."""
        from app.connectors.base import ConnectorRegistry
        return {"platforms": ConnectorRegistry.all_platform_info()}

    return app


app = create_app()


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(
        "app.main:app",
        host=settings.BACKEND_HOST,
        port=settings.BACKEND_PORT,
        reload=settings.DEBUG,
    )
