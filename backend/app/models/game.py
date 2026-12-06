import uuid
from datetime import datetime
from sqlalchemy import String, Integer, DateTime, Text, ForeignKey, UniqueConstraint, Index
from sqlalchemy.orm import Mapped, mapped_column, relationship
from sqlalchemy.sql import func

from app.database import Base


class Game(Base):
    __tablename__ = "games"
    __table_args__ = (
        UniqueConstraint(
            "account_id", "platform", "platform_app_id",
            name="uq_games_account_platform_app"
        ),
        Index("ix_games_account_platform", "account_id", "platform"),
        Index("ix_games_platform_app", "platform_app_id", "platform"),
        Index("ix_games_last_played", "last_played_at"),
        Index("ix_games_playtime", "playtime_minutes"),
        Index("ix_games_title", "title"),
    )

    id: Mapped[str] = mapped_column(
        String(36), primary_key=True, default=lambda: str(uuid.uuid4())
    )
    account_id: Mapped[str] = mapped_column(
        String(36), ForeignKey("accounts.id", ondelete="CASCADE"), nullable=False
    )
    platform: Mapped[str] = mapped_column(String(32), nullable=False)
    platform_app_id: Mapped[str] = mapped_column(String(255), nullable=False)
    title: Mapped[str] = mapped_column(String(512), nullable=False)
    playtime_minutes: Mapped[int] = mapped_column(Integer, nullable=False, default=0)
    last_played_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    cover_portrait_url: Mapped[str | None] = mapped_column(Text, nullable=True)
    cover_landscape_url: Mapped[str | None] = mapped_column(Text, nullable=True)
    store_url: Mapped[str | None] = mapped_column(Text, nullable=True)
    raw_payload: Mapped[str | None] = mapped_column(Text, nullable=True)  # JSON string
    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now(), onupdate=func.now()
    )

    # Relationships
    account: Mapped["Account"] = relationship(  # noqa: F821
        "Account", back_populates="games"
    )

    def __repr__(self) -> str:
        return f"<Game id={self.id} title={self.title!r} platform={self.platform}>"
