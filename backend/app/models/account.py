import uuid
from datetime import datetime

from sqlalchemy import String, Boolean, DateTime, Text, UniqueConstraint
from sqlalchemy.orm import Mapped, mapped_column, relationship
from sqlalchemy.sql import func

from app.database import Base


class Account(Base):
    __tablename__ = "accounts"
    __table_args__ = (
        UniqueConstraint("platform", "external_id", name="uq_accounts_platform_external_id"),
    )

    id: Mapped[str] = mapped_column(
        String(36), primary_key=True, default=lambda: str(uuid.uuid4())
    )
    platform: Mapped[str] = mapped_column(String(32), nullable=False)
    display_name: Mapped[str] = mapped_column(String(255), nullable=False)
    # For platforms like Epic, this may be null until the account is connected.
    external_id: Mapped[str | None] = mapped_column(String(255), nullable=True)
    is_enabled: Mapped[bool] = mapped_column(Boolean, nullable=False, default=True)
    last_sync_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    last_error: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now(), onupdate=func.now()
    )

    # Relationships
    games: Mapped[list["Game"]] = relationship(  # noqa: F821
        "Game", back_populates="account", cascade="all, delete-orphan"
    )

    # Keep relationship target as a string to avoid importing AccountCredential here.
    # Typing note: this relationship is effectively optional, but we keep the same
    # forward-ref style as other models in this codebase to avoid type-hints
    # evaluation issues at runtime.
    credential: Mapped["AccountCredential"] = relationship(  # noqa: F821
        "AccountCredential",
        back_populates="account",
        uselist=False,
        cascade="all, delete-orphan",
        passive_deletes=True,
        single_parent=True,
    )

    def __repr__(self) -> str:
        return f"<Account id={self.id} platform={self.platform} display_name={self.display_name!r}>"
