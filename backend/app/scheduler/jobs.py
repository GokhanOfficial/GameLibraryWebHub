"""
APScheduler background jobs for periodic game library sync.
"""
import logging
from apscheduler.schedulers.asyncio import AsyncIOScheduler
from apscheduler.triggers.interval import IntervalTrigger

from app.config import settings

logger = logging.getLogger(__name__)

scheduler = AsyncIOScheduler()


async def sync_all_accounts_job() -> None:
    """Background job: sync all enabled accounts."""
    logger.info("Scheduled sync: starting sync for all enabled accounts...")
    try:
        from app.database import async_session_factory
        from app.services.sync_service import SyncService

        async with async_session_factory() as db:
            sync_svc = SyncService(db)
            results = await sync_svc.sync_all_enabled()

        success_count = sum(1 for r in results if r.success)
        fail_count = len(results) - success_count
        logger.info(
            "Scheduled sync complete: %d succeeded, %d failed",
            success_count,
            fail_count,
        )
    except Exception as e:
        logger.error("Scheduled sync failed with unexpected error: %s", e, exc_info=True)


def start_scheduler() -> None:
    """Start the APScheduler with configured sync interval."""
    if settings.SYNC_INTERVAL_HOURS <= 0:
        logger.info("Scheduler disabled (SYNC_INTERVAL_HOURS=0)")
        return

    scheduler.add_job(
        sync_all_accounts_job,
        trigger=IntervalTrigger(hours=settings.SYNC_INTERVAL_HOURS),
        id="sync_all_accounts",
        name="Sync all enabled accounts",
        replace_existing=True,
        misfire_grace_time=300,  # 5 minutes grace period
    )

    scheduler.start()
    logger.info(
        "Scheduler started: sync every %d hour(s)",
        settings.SYNC_INTERVAL_HOURS,
    )


def stop_scheduler() -> None:
    """Stop the scheduler gracefully."""
    if scheduler.running:
        scheduler.shutdown(wait=False)
        logger.info("Scheduler stopped")
