// SPDX-License-Identifier: AGPL-3.0-or-later

// Package groups implements groups, membership, ownership and each user's
// default group (D3, D4). Services return apierr errors for permission and
// state problems; non-members never learn whether a group exists.
package groups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

// Group roles.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// NameMaxChars is the longest group name.
const NameMaxChars = 64

// Service implements group operations.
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

// Summary is a group as listed for one user.
type Summary struct {
	ID          int64
	Name        string
	Role        string // the caller's role
	MemberCount int64
	CreatedAt   time.Time
	JoinedAt    time.Time
}

// Member is one member of a group.
type Member struct {
	UserID      int64
	DisplayName string
	AvatarHue   int64
	Role        string
	JoinedAt    time.Time
}

// Detail is a group with its members, as seen by one member.
type Detail struct {
	Summary
	Members []Member
}

// ValidateName trims name and checks it is 1 to 64 characters without control
// characters.
func ValidateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > NameMaxChars {
		return "", &auth.ValidationError{Field: "name", Code: "group_name_length", Message: "Group name must be 1 to 64 characters."}
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", &auth.ValidationError{Field: "name", Code: "group_name_chars", Message: "Group name contains invalid characters."}
		}
	}
	return name, nil
}

func errGroupNotFound() error { return apierr.ErrNotFound() }

func errNotOwner() error {
	return apierr.Forbidden("forbidden", "Only the group owner can do this.")
}

// List returns the user's groups in join order.
func (s *Service) List(ctx context.Context, userID int64) ([]Summary, error) {
	rows, err := s.q.ListUserGroups(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("groups: list: %w", err)
	}
	out := make([]Summary, 0, len(rows))
	for _, r := range rows {
		out = append(out, Summary{
			ID: r.ID, Name: r.Name, Role: r.Role, MemberCount: r.MemberCount,
			CreatedAt: time.Unix(r.CreatedAt, 0).UTC(), JoinedAt: time.Unix(r.JoinedAt, 0).UTC(),
		})
	}
	return out, nil
}

// Create makes a group owned by userID. The group becomes the creator's
// default group when they have none.
func (s *Service) Create(ctx context.Context, userID int64, name string) (Summary, error) {
	name, err := ValidateName(name)
	if err != nil {
		return Summary{}, err
	}
	now := s.now()
	var id int64
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		var err error
		id, err = q.CreateGroup(ctx, sqlc.CreateGroupParams{
			Name: name, CreatedBy: sql.NullInt64{Int64: userID, Valid: true}, CreatedAt: now.Unix(),
		})
		if err != nil {
			return fmt.Errorf("groups: create: %w", err)
		}
		return Join(ctx, q, id, userID, RoleOwner, now)
	})
	if err != nil {
		return Summary{}, err
	}
	return Summary{ID: id, Name: name, Role: RoleOwner, MemberCount: 1, CreatedAt: now.UTC().Truncate(time.Second), JoinedAt: now.UTC().Truncate(time.Second)}, nil
}

// Join adds userID to the group with the role and makes it their default group
// when they have none. Use it inside the caller's transaction. A user already
// in the group gives apierr code "already_member".
func Join(ctx context.Context, q *sqlc.Queries, groupID, userID int64, role string, now time.Time) error {
	err := q.AddGroupMember(ctx, sqlc.AddGroupMemberParams{GroupID: groupID, UserID: userID, Role: role, JoinedAt: now.Unix()})
	if err != nil {
		if isUnique(err) {
			return apierr.Conflict("already_member", "That user is already in the group.")
		}
		return fmt.Errorf("groups: add member: %w", err)
	}
	if err := q.SetDefaultGroupIfNull(ctx, sqlc.SetDefaultGroupIfNullParams{
		GroupID: sql.NullInt64{Int64: groupID, Valid: true}, UserID: userID,
	}); err != nil {
		return fmt.Errorf("groups: set default group: %w", err)
	}
	return nil
}

// Get returns a group with its members. Non-members get not_found.
func (s *Service) Get(ctx context.Context, userID, groupID int64) (Detail, error) {
	mem, err := s.q.GetMembership(ctx, sqlc.GetMembershipParams{GroupID: groupID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, errGroupNotFound()
	}
	if err != nil {
		return Detail{}, fmt.Errorf("groups: membership: %w", err)
	}
	g, err := s.q.GetGroup(ctx, groupID)
	if err != nil {
		return Detail{}, fmt.Errorf("groups: get: %w", err)
	}
	rows, err := s.q.ListGroupMembers(ctx, groupID)
	if err != nil {
		return Detail{}, fmt.Errorf("groups: members: %w", err)
	}
	d := Detail{Summary: Summary{
		ID: g.ID, Name: g.Name, Role: mem.Role, MemberCount: int64(len(rows)),
		CreatedAt: time.Unix(g.CreatedAt, 0).UTC(), JoinedAt: time.Unix(mem.JoinedAt, 0).UTC(),
	}}
	for _, r := range rows {
		d.Members = append(d.Members, Member{
			UserID: r.UserID, DisplayName: r.DisplayName, AvatarHue: r.AvatarHue, Role: r.Role,
			JoinedAt: time.Unix(r.JoinedAt, 0).UTC(),
		})
	}
	return d, nil
}

// requireOwner returns the caller's role: not_found for non-members, forbidden
// for members who are not the owner.
func requireOwner(ctx context.Context, q *sqlc.Queries, userID, groupID int64) error {
	mem, err := q.GetMembership(ctx, sqlc.GetMembershipParams{GroupID: groupID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return errGroupNotFound()
	}
	if err != nil {
		return fmt.Errorf("groups: membership: %w", err)
	}
	if mem.Role != RoleOwner {
		return errNotOwner()
	}
	return nil
}

// Rename changes the group name (owner only).
func (s *Service) Rename(ctx context.Context, userID, groupID int64, name string) error {
	name, err := ValidateName(name)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := requireOwner(ctx, q, userID, groupID); err != nil {
			return err
		}
		if err := q.RenameGroup(ctx, sqlc.RenameGroupParams{Name: name, ID: groupID}); err != nil {
			return fmt.Errorf("groups: rename: %w", err)
		}
		return nil
	})
}

// Delete removes the group (owner only). Members whose default it was fall
// back to their earliest-joined remaining group.
func (s *Service) Delete(ctx context.Context, userID, groupID int64) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := requireOwner(ctx, q, userID, groupID); err != nil {
			return err
		}
		return deleteGroup(ctx, q, groupID)
	})
}

func deleteGroup(ctx context.Context, q *sqlc.Queries, groupID int64) error {
	if err := q.ReassignDefaultForDeletedGroup(ctx, groupID); err != nil {
		return fmt.Errorf("groups: reassign defaults: %w", err)
	}
	if err := q.DeleteGroup(ctx, groupID); err != nil {
		return fmt.Errorf("groups: delete: %w", err)
	}
	return nil
}

// AddMember adds an existing, enabled user by username (owner only).
func (s *Service) AddMember(ctx context.Context, userID, groupID int64, username string) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := requireOwner(ctx, q, userID, groupID); err != nil {
			return err
		}
		u, err := q.GetUserByUsername(ctx, username)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && u.DisabledAt.Valid) {
			return apierr.NotFound("user_not_found", "No user with that username.")
		}
		if err != nil {
			return fmt.Errorf("groups: find user: %w", err)
		}
		return Join(ctx, q, groupID, u.ID, RoleMember, s.now())
	})
}

// RemoveMember removes targetID from the group. The owner may remove anyone
// else; any member may remove themselves (leave). The owner cannot leave while
// other members remain (transfer first); the last member leaving deletes the
// group.
func (s *Service) RemoveMember(ctx context.Context, actorID, groupID, targetID int64) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		actor, err := q.GetMembership(ctx, sqlc.GetMembershipParams{GroupID: groupID, UserID: actorID})
		if errors.Is(err, sql.ErrNoRows) {
			return errGroupNotFound()
		}
		if err != nil {
			return fmt.Errorf("groups: membership: %w", err)
		}
		if actorID != targetID {
			if actor.Role != RoleOwner {
				return errNotOwner()
			}
			if _, err := q.GetMembership(ctx, sqlc.GetMembershipParams{GroupID: groupID, UserID: targetID}); errors.Is(err, sql.ErrNoRows) {
				return errGroupNotFound()
			} else if err != nil {
				return fmt.Errorf("groups: membership: %w", err)
			}
		}
		if actorID == targetID && actor.Role == RoleOwner {
			n, err := q.CountGroupMembers(ctx, groupID)
			if err != nil {
				return fmt.Errorf("groups: count members: %w", err)
			}
			if n > 1 {
				return apierr.Conflict("owner_must_transfer", "Transfer ownership before leaving the group.")
			}
			return deleteGroup(ctx, q, groupID)
		}
		return removeMember(ctx, q, groupID, targetID)
	})
}

func removeMember(ctx context.Context, q *sqlc.Queries, groupID, userID int64) error {
	if _, err := q.RemoveGroupMember(ctx, sqlc.RemoveGroupMemberParams{GroupID: groupID, UserID: userID}); err != nil {
		return fmt.Errorf("groups: remove member: %w", err)
	}
	if err := q.ReassignDefaultAfterLeave(ctx, sqlc.ReassignDefaultAfterLeaveParams{
		UserID: userID, GroupID: sql.NullInt64{Int64: groupID, Valid: true},
	}); err != nil {
		return fmt.Errorf("groups: reassign default: %w", err)
	}
	return nil
}

// TransferOwnership hands the group to an existing member (owner only). The
// old owner stays as a member. The one-owner unique index is respected by
// demoting before promoting inside one transaction.
func (s *Service) TransferOwnership(ctx context.Context, actorID, groupID, newOwnerID int64) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := requireOwner(ctx, q, actorID, groupID); err != nil {
			return err
		}
		if newOwnerID == actorID {
			return apierr.Conflict("already_owner", "You already own this group.")
		}
		if _, err := q.GetMembership(ctx, sqlc.GetMembershipParams{GroupID: groupID, UserID: newOwnerID}); errors.Is(err, sql.ErrNoRows) {
			return apierr.NotFound("member_not_found", "That user is not a member of the group.")
		} else if err != nil {
			return fmt.Errorf("groups: membership: %w", err)
		}
		return setOwner(ctx, q, groupID, actorID, newOwnerID, s.now())
	})
}

// setOwner moves ownership and revokes the group's outstanding invites: they
// were minted under the previous owner's authority, so the new owner must
// issue fresh ones.
func setOwner(ctx context.Context, q *sqlc.Queries, groupID, oldOwnerID, newOwnerID int64, now time.Time) error {
	for _, step := range []struct {
		user int64
		role string
	}{{oldOwnerID, RoleMember}, {newOwnerID, RoleOwner}} {
		n, err := q.SetMemberRole(ctx, sqlc.SetMemberRoleParams{Role: step.role, GroupID: groupID, UserID: step.user})
		if err != nil {
			return fmt.Errorf("groups: set role: %w", err)
		}
		if n != 1 {
			return fmt.Errorf("groups: set role for user %d in group %d changed %d rows", step.user, groupID, n)
		}
	}
	if _, err := q.RevokeAllGroupInvites(ctx, sqlc.RevokeAllGroupInvitesParams{
		RevokedAt: sql.NullInt64{Int64: now.Unix(), Valid: true}, GroupID: sql.NullInt64{Int64: groupID, Valid: true},
	}); err != nil {
		return fmt.Errorf("groups: revoke invites: %w", err)
	}
	return nil
}

// ResolveOwnedGroups settles every group the user owns before the user is
// removed: ownership passes to the longest-standing other member (enabled
// members first), and a group with no other member is deleted. Call it inside
// the caller's transaction, before deleting the user.
func ResolveOwnedGroups(ctx context.Context, q *sqlc.Queries, userID int64, now time.Time) error {
	ids, err := q.ListOwnedGroupIDs(ctx, userID)
	if err != nil {
		return fmt.Errorf("groups: list owned: %w", err)
	}
	for _, gid := range ids {
		next, err := q.PickSuccessor(ctx, sqlc.PickSuccessorParams{GroupID: gid, UserID: userID})
		if errors.Is(err, sql.ErrNoRows) {
			if err := deleteGroup(ctx, q, gid); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("groups: pick successor: %w", err)
		}
		if err := setOwner(ctx, q, gid, userID, next, now); err != nil {
			return err
		}
	}
	return nil
}

// inTx runs fn in a write transaction (the driver begins IMMEDIATE).
func (s *Service) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("groups: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("groups: commit: %w", err)
	}
	return nil
}
