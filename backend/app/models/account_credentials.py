from datetime import datetime

from sqlalchemy import String, LargeBinary, DateTime, ForeignKey
from sqlalchemy.orm import Mapped, mapped_column, relationship
from sqlalchemy.sql import func

from app.database import Base


class AccountCredential(Base):
    """Encrypted, platform-specific credential blob for an account.

    For Epic (Legendary), this stores a tar.gz archive of the Legendary config/data
    directories encrypted at rest.
    """

    __tablename__ = "account_credentials"

    # One credential record per account.
    account_id: Mapped[str] = mapped_column(
        String(36), ForeignKey("accounts.id", ondelete="CASCADE"), primary_key=True
    )

    platform: Mapped[str] = mapped_column(String(32), nullable=False)

    # Encrypted bytes (implementation: Fernet over tar.gz bytes)
    credentials_encrypted: Mapped[bytes] = mapped_column(LargeBinary, nullable=False)

    created_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now()
    )
    updated_at: Mapped[datetime] = mapped_column(
        DateTime, nullable=False, server_default=func.now(), onupdate=func.now()
    )

    # Relationships
    account: Mapped["Account"] = relationship(
        "Account",
        back_populates="credential",
        uselist=False,
        passive_deletes=True,
        single_parent=True,
    )
