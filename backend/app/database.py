import os
from pathlib import Path
from sqlalchemy.ext.asyncio import create_async_engine, AsyncSession, async_sessionmaker
from sqlalchemy.orm import DeclarativeBase
from sqlalchemy import event, text
from typing import AsyncGenerator

from app.config import settings


# Ensure data directory exists
db_path = settings.DATABASE_URL.replace("sqlite+aiosqlite:///", "")
if not db_path.startswith(":"):
    Path(db_path).parent.mkdir(parents=True, exist_ok=True)


engine = create_async_engine(
    settings.DATABASE_URL,
    echo=settings.DEBUG,
    connect_args={
        "check_same_thread": False,
        "timeout": 30,
    },
)


async_session_factory = async_sessionmaker(
    engine,
    class_=AsyncSession,
    expire_on_commit=False,
    autocommit=False,
    autoflush=False,
)


class Base(DeclarativeBase):
    pass


async def configure_sqlite(connection, _):
    """Apply SQLite performance pragmas on each new connection."""
    await connection.execute(text("PRAGMA journal_mode = WAL"))
    await connection.execute(text("PRAGMA busy_timeout = 5000"))
    await connection.execute(text("PRAGMA synchronous = NORMAL"))
    await connection.execute(text("PRAGMA foreign_keys = ON"))
    await connection.execute(text("PRAGMA cache_size = -64000"))
    await connection.execute(text("PRAGMA temp_store = MEMORY"))


# Register the pragma setup for every new connection
@event.listens_for(engine.sync_engine, "connect")
def set_sqlite_pragma(dbapi_connection, connection_record):
    cursor = dbapi_connection.cursor()
    cursor.execute("PRAGMA journal_mode = WAL")
    cursor.execute("PRAGMA busy_timeout = 5000")
    cursor.execute("PRAGMA synchronous = NORMAL")
    cursor.execute("PRAGMA foreign_keys = ON")
    cursor.execute("PRAGMA cache_size = -64000")
    cursor.execute("PRAGMA temp_store = MEMORY")
    cursor.close()


async def get_db() -> AsyncGenerator[AsyncSession, None]:
    """FastAPI dependency: yields an async database session."""
    async with async_session_factory() as session:
        try:
            yield session
            await session.commit()
        except Exception:
            await session.rollback()
            raise
        finally:
            await session.close()


async def create_tables():
    """Create all tables defined in models."""
    async with engine.begin() as conn:
        await conn.run_sync(Base.metadata.create_all)
