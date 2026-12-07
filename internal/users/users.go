// SPDX-License-Identifier: AGPL-3.0-or-later

// Package users implements instance-admin user management: listing, role and
// disabled-state changes, and deletion, with the guards that keep the
// instance administrable (D8): the last enabled admin cannot be demoted,
// disabled or deleted, and admins cannot disable or delete themselves. Every
// guard is checked inside the write transaction, so concurrent requests cannot
// race past it.
package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/groups"
)

// Service implements admin user operations.
type Service struct {
	db  *sql.DB
	q   *sqlc.Queries
	now func() time.Time
}

// New returns a Service. now defaults to time.Now.
func New(db *sql.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, q: sqlc.New(db), now: now}
}

// User is the admin view of an account. It never carries the password hash.
type User struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	AvatarHue   int64
	InvitedBy   *int64
	CreatedAt   time.Time
	DisabledAt  *time.Time
	GroupCount  int64
}

func toUser(id int64, username, displayName, role string, hue int64, invitedBy sql.NullInt64, createdAt int64, disabledAt sql.NullInt64, groupCount int64) User {
	u := User{
		ID: id, Username: username, DisplayName: displayName, Role: role, AvatarHue: hue,
		CreatedAt: time.Unix(createdAt, 0).UTC(), GroupCount: groupCount,
	}
	if invitedBy.Valid {
		u.InvitedBy = &invitedBy.Int64
	}
	if disabledAt.Valid {
		t := time.Unix(disabledAt.Int64, 0).UTC()
		u.DisabledAt = &t
	}
	return u
}

// List returns all users, oldest first.
func (s *Service) List(ctx context.Context) ([]User, error) {
	rows, err := s.q.ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("users: list: %w", err)
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, toUser(r.ID, r.Username, r.DisplayName, r.Role, r.AvatarHue, r.InvitedBy, r.CreatedAt, r.DisabledAt, r.GroupCount))
	}
	return out, nil
}

// PatchInput is a partial admin update; nil fields are left unchanged.
type PatchInput struct {
	Role     *string
	Disabled *bool
}

func errLastAdmin() error {
	return apierr.Conflict("last_admin", "At least one enabled admin must remain.")
}

// Patch changes a user's role and/or disabled state. Disabling revokes all of
// the user's sessions in the same transaction.
func (s *Service) Patch(ctx context.Context, actorID, targetID int64, in PatchInput) (User, error) {
	if in.Role != nil && *in.Role != auth.RoleAdmin && *in.Role != auth.RoleUser {
		return User{}, &auth.ValidationError{Field: "role", Code: "role_invalid", Message: "Role must be one of: admin, user."}
	}
	err := s.inTx(ctx, func(q *sqlc.Queries) error {
		t, err := q.GetUserByID(ctx, targetID)
		if errors.Is(err, sql.ErrNoRows) {
			return apierr.ErrNotFound()
		}
		if err != nil {
			return fmt.Errorf("users: get: %w", err)
		}
		enabledAdmin := t.Role == auth.RoleAdmin && !t.DisabledAt.Valid
		demoting := in.Role != nil && *in.Role != auth.RoleAdmin
		disabling := in.Disabled != nil && *in.Disabled

		if disabling && targetID == actorID {
			return apierr.Conflict("cannot_disable_self", "You cannot disable your own account.")
		}
		if enabledAdmin && (demoting || disabling) {
			n, err := q.CountEnabledAdmins(ctx)
			if err != nil {
				return fmt.Errorf("users: count admins: %w", err)
			}
			if n <= 1 {
				return errLastAdmin()
			}
		}
		if in.Role != nil && *in.Role != t.Role {
			if err := q.UpdateUserRole(ctx, sqlc.UpdateUserRoleParams{Role: *in.Role, ID: targetID}); err != nil {
				return fmt.Errorf("users: set role: %w", err)
			}
		}
		if in.Disabled != nil && *in.Disabled != t.DisabledAt.Valid {
			var at sql.NullInt64
			if *in.Disabled {
				at = sql.NullInt64{Int64: s.now().Unix(), Valid: true}
			}
			if err := q.SetUserDisabledAt(ctx, sqlc.SetUserDisabledAtParams{DisabledAt: at, ID: targetID}); err != nil {
				return fmt.Errorf("users: set disabled: %w", err)
			}
		}
		if disabling {
			// Idempotent: also cleans up if a session slipped in earlier.
			if err := q.DeleteUserSessions(ctx, targetID); err != nil {
				return fmt.Errorf("users: revoke sessions: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	r, err := s.q.GetAdminUser(ctx, targetID)
	if err != nil {
		return User{}, fmt.Errorf("users: reload: %w", err)
	}
	return toUser(r.ID, r.Username, r.DisplayName, r.Role, r.AvatarHue, r.InvitedBy, r.CreatedAt, r.DisabledAt, r.GroupCount), nil
}

// Delete removes a user and, through foreign keys, their sessions, store
// accounts, credentials and ownerships. Groups they own pass to the
// longest-standing other member or are deleted when nobody else is in them.
func (s *Service) Delete(ctx context.Context, actorID, targetID int64) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		t, err := q.GetUserByID(ctx, targetID)
		if errors.Is(err, sql.ErrNoRows) {
			return apierr.ErrNotFound()
		}
		if err != nil {
			return fmt.Errorf("users: get: %w", err)
		}
		if targetID == actorID {
			return apierr.Conflict("cannot_delete_self", "You cannot delete your own account.")
		}
		if t.Role == auth.RoleAdmin && !t.DisabledAt.Valid {
			n, err := q.CountEnabledAdmins(ctx)
			if err != nil {
				return fmt.Errorf("users: count admins: %w", err)
			}
			if n <= 1 {
				return errLastAdmin()
			}
		}
		if err := groups.ResolveOwnedGroups(ctx, q, targetID); err != nil {
			return err
		}
		if _, err := q.DeleteUser(ctx, targetID); err != nil {
			return fmt.Errorf("users: delete: %w", err)
		}
		return nil
	})
}

func (s *Service) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("users: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("users: commit: %w", err)
	}
	return nil
}
