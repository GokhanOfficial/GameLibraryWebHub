// SPDX-License-Identifier: AGPL-3.0-or-later

package groups

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

type env struct {
	t   *testing.T
	db  *sql.DB
	q   *sqlc.Queries
	svc *Service
	tm  atomic.Int64
}

// newEnv returns a migrated database and a service whose clock advances one
// second per reading, so join order is deterministic.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, db: conn, q: sqlc.New(conn)}
	e.tm.Store(1_800_000_000)
	e.svc = New(conn, func() time.Time { return time.Unix(e.tm.Add(1), 0) })
	return e
}

func (e *env) user(name string) int64 {
	e.t.Helper()
	id, err := e.q.CreateUser(context.Background(), sqlc.CreateUserParams{
		Username: name, DisplayName: name, PasswordHash: "x", Role: "user", PasswordChangedAt: 1, CreatedAt: 1,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) group(owner int64, name string) int64 {
	e.t.Helper()
	g, err := e.svc.Create(context.Background(), owner, name)
	if err != nil {
		e.t.Fatal(err)
	}
	return g.ID
}

func (e *env) add(owner int64, groupID int64, username string) {
	e.t.Helper()
	if err := e.svc.AddMember(context.Background(), owner, groupID, username); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) defaultGroup(userID int64) *int64 {
	e.t.Helper()
	u, err := e.q.GetUserByID(context.Background(), userID)
	if err != nil {
		e.t.Fatal(err)
	}
	if !u.DefaultGroupID.Valid {
		return nil
	}
	return &u.DefaultGroupID.Int64
}

func wantDefault(t *testing.T, got *int64, want int64) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("default group = %v, want %d", got, want)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if !apierr.Is(err, code) {
		t.Fatalf("error = %v, want code %q", err, code)
	}
}

func TestCreateMakesCreatorOwnerAndDefault(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice := e.user("alice")
	g, err := e.svc.Create(ctx, alice, "  Friday Night  ")
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Friday Night" || g.Role != RoleOwner || g.MemberCount != 1 {
		t.Fatalf("created = %+v", g)
	}
	wantDefault(t, e.defaultGroup(alice), g.ID)

	second := e.group(alice, "Second")
	wantDefault(t, e.defaultGroup(alice), g.ID) // only the first joined group becomes the default
	list, err := e.svc.List(ctx, alice)
	if err != nil || len(list) != 2 || list[0].ID != g.ID || list[1].ID != second {
		t.Fatalf("list = %+v %v", list, err)
	}
}

func TestCreateRejectsBadNames(t *testing.T) {
	e := newEnv(t)
	alice := e.user("alice")
	for _, name := range []string{"", "   ", "tab\tname", string(make([]rune, 65))} {
		if _, err := e.svc.Create(context.Background(), alice, name); err == nil {
			t.Fatalf("name %q accepted", name)
		}
	}
}

func TestGetIsMembersOnly(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, eve := e.user("alice"), e.user("bob"), e.user("eve")
	gid := e.group(alice, "G")
	e.add(alice, gid, "bob")

	d, err := e.svc.Get(ctx, bob, gid)
	if err != nil || d.Role != RoleMember || len(d.Members) != 2 || d.Members[0].UserID != alice || d.Members[0].Role != RoleOwner {
		t.Fatalf("member get = %+v %v", d, err)
	}
	// A non-member sees exactly what a missing group looks like.
	_, errNon := e.svc.Get(ctx, eve, gid)
	_, errMissing := e.svc.Get(ctx, eve, gid+1000)
	wantCode(t, errNon, "not_found")
	wantCode(t, errMissing, "not_found")
}

func TestRenameOwnerOnly(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, eve := e.user("alice"), e.user("bob"), e.user("eve")
	gid := e.group(alice, "Old")
	e.add(alice, gid, "bob")

	wantCode(t, e.svc.Rename(ctx, bob, gid, "Hacked"), "forbidden")
	wantCode(t, e.svc.Rename(ctx, eve, gid, "Hacked"), "not_found")
	if err := e.svc.Rename(ctx, alice, gid, " New "); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Get(ctx, alice, gid)
	if d.Name != "New" {
		t.Fatalf("name = %q", d.Name)
	}
	if err := e.svc.Rename(ctx, alice, gid, ""); err == nil {
		t.Fatal("empty name accepted")
	}
}

func TestDeleteOwnerOnlyAndReassignsMemberDefaults(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, eve := e.user("alice"), e.user("bob"), e.user("eve")
	bobs := e.group(bob, "Bob's")   // bob joined first: his default
	gid := e.group(alice, "Doomed") // alice's default
	e.add(alice, gid, "bob")
	wantDefault(t, e.defaultGroup(bob), bobs)
	// Make the doomed group bob's default, then delete it.
	if err := e.q.SetUserDefaultGroup(ctx, sqlc.SetUserDefaultGroupParams{DefaultGroupID: sql.NullInt64{Int64: gid, Valid: true}, ID: bob}); err != nil {
		t.Fatal(err)
	}

	wantCode(t, e.svc.Delete(ctx, bob, gid), "forbidden")
	wantCode(t, e.svc.Delete(ctx, eve, gid), "not_found")
	if err := e.svc.Delete(ctx, alice, gid); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.Delete(ctx, alice, gid), "not_found")
	wantDefault(t, e.defaultGroup(bob), bobs) // falls back to the earliest remaining group
	if got := e.defaultGroup(alice); got != nil {
		t.Fatalf("alice default = %d, want NULL", *got)
	}
	if n, _ := e.q.CountGroupMembers(ctx, gid); n != 0 {
		t.Fatalf("memberships left = %d", n)
	}
}

func TestAddMemberRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, eve := e.user("alice"), e.user("bob"), e.user("eve")
	e.user("carol")
	dave := e.user("dave")
	if err := e.q.SetUserDisabledAt(ctx, sqlc.SetUserDisabledAtParams{DisabledAt: sql.NullInt64{Int64: 5, Valid: true}, ID: dave}); err != nil {
		t.Fatal(err)
	}
	gid := e.group(alice, "G")

	wantCode(t, e.svc.AddMember(ctx, bob, gid, "carol"), "not_found") // non-member
	e.add(alice, gid, "bob")
	wantCode(t, e.svc.AddMember(ctx, bob, gid, "carol"), "forbidden") // member, not owner
	wantCode(t, e.svc.AddMember(ctx, eve, gid, "carol"), "not_found") // outsider
	wantCode(t, e.svc.AddMember(ctx, alice, gid, "nobody"), "user_not_found")
	wantCode(t, e.svc.AddMember(ctx, alice, gid, "dave"), "user_not_found") // disabled
	wantCode(t, e.svc.AddMember(ctx, alice, gid, "BOB"), "already_member")  // case-insensitive
	e.add(alice, gid, "Carol")
	d, _ := e.svc.Get(ctx, alice, gid)
	if len(d.Members) != 3 {
		t.Fatalf("members = %+v", d.Members)
	}
	wantDefault(t, e.defaultGroup(bob), gid) // first joined group becomes the default
}

func TestRemoveMemberAndLeave(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, carol, eve := e.user("alice"), e.user("bob"), e.user("carol"), e.user("eve")
	gid := e.group(alice, "G")
	e.add(alice, gid, "bob")
	e.add(alice, gid, "carol")

	wantCode(t, e.svc.RemoveMember(ctx, bob, gid, carol), "forbidden") // members cannot remove others
	wantCode(t, e.svc.RemoveMember(ctx, eve, gid, carol), "not_found") // outsiders see nothing
	wantCode(t, e.svc.RemoveMember(ctx, alice, gid, eve), "not_found") // target not a member
	if err := e.svc.RemoveMember(ctx, alice, gid, carol); err != nil { // owner removes
		t.Fatal(err)
	}
	if err := e.svc.RemoveMember(ctx, bob, gid, bob); err != nil { // member leaves
		t.Fatal(err)
	}
	if got := e.defaultGroup(bob); got != nil {
		t.Fatalf("bob default after leaving = %d, want NULL", *got)
	}
	wantCode(t, e.svc.RemoveMember(ctx, bob, gid, bob), "not_found")
	d, _ := e.svc.Get(ctx, alice, gid)
	if len(d.Members) != 1 {
		t.Fatalf("members = %+v", d.Members)
	}
}

func TestOwnerMustTransferBeforeLeaving(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob := e.user("alice"), e.user("bob")
	gid := e.group(alice, "G")
	e.add(alice, gid, "bob")
	wantCode(t, e.svc.RemoveMember(ctx, alice, gid, alice), "owner_must_transfer")
	if err := e.svc.TransferOwnership(ctx, alice, gid, bob); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RemoveMember(ctx, alice, gid, alice); err != nil {
		t.Fatal(err)
	}
}

func TestLastMemberOwnerLeavingDeletesGroup(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice := e.user("alice")
	gid := e.group(alice, "Solo")
	if err := e.svc.RemoveMember(ctx, alice, gid, alice); err != nil {
		t.Fatal(err)
	}
	if _, err := e.q.GetGroup(ctx, gid); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("group still exists: %v", err)
	}
	if got := e.defaultGroup(alice); got != nil {
		t.Fatalf("default = %d, want NULL", *got)
	}
}

func TestLeavingDefaultGroupFallsBackToEarliestRemaining(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob := e.user("alice"), e.user("bob")
	g1 := e.group(alice, "One")
	g2 := e.group(alice, "Two")
	g3 := e.group(alice, "Three")
	e.add(alice, g1, "bob") // bob: default g1 (first joined)
	_ = e.group(bob, "Own") // bob: also owns a later group
	e.add(alice, g2, "bob")
	e.add(alice, g3, "bob")
	wantDefault(t, e.defaultGroup(bob), g1)
	if err := e.svc.RemoveMember(ctx, bob, g1, bob); err != nil {
		t.Fatal(err)
	}
	// Remaining by join order: bob's own group, then g2, g3.
	list, _ := e.svc.List(ctx, bob)
	wantDefault(t, e.defaultGroup(bob), list[0].ID)
	// Leaving a non-default group keeps the default.
	if err := e.svc.RemoveMember(ctx, bob, g3, bob); err != nil {
		t.Fatal(err)
	}
	wantDefault(t, e.defaultGroup(bob), list[0].ID)
}

func TestTransferOwnership(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, eve := e.user("alice"), e.user("bob"), e.user("eve")
	gid := e.group(alice, "G")
	e.add(alice, gid, "bob")

	wantCode(t, e.svc.TransferOwnership(ctx, bob, gid, bob), "forbidden")
	wantCode(t, e.svc.TransferOwnership(ctx, eve, gid, eve), "not_found")
	wantCode(t, e.svc.TransferOwnership(ctx, alice, gid, eve), "member_not_found") // must be an existing member
	wantCode(t, e.svc.TransferOwnership(ctx, alice, gid, alice), "already_owner")
	if err := e.svc.TransferOwnership(ctx, alice, gid, bob); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Get(ctx, alice, gid)
	owners := 0
	for _, m := range d.Members {
		if m.Role == RoleOwner {
			owners++
			if m.UserID != bob {
				t.Fatalf("owner = %d, want bob", m.UserID)
			}
		}
	}
	if owners != 1 || d.Role != RoleMember {
		t.Fatalf("owners = %d, alice role = %s", owners, d.Role)
	}
	wantCode(t, e.svc.TransferOwnership(ctx, alice, gid, alice), "forbidden") // alice is no longer the owner
}

func TestResolveOwnedGroupsOnUserRemoval(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob, carol := e.user("alice"), e.user("bob"), e.user("carol")
	shared := e.group(alice, "Shared")
	e.add(alice, shared, "carol") // carol joins first...
	e.add(alice, shared, "bob")   // ...bob later
	solo := e.group(alice, "Solo")
	e.add(alice, solo, "bob")
	alone := e.group(alice, "Alone")
	carolsOwn := e.group(carol, "Carol's")
	wantDefault(t, e.defaultGroup(carol), shared)

	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ResolveOwnedGroups(ctx, e.q.WithTx(tx), alice, time.Unix(1_800_000_100, 0)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// The longest-standing other member (carol) takes over Shared; Solo goes to bob.
	d, err := e.svc.Get(ctx, carol, shared)
	if err != nil || d.Role != RoleOwner {
		t.Fatalf("shared after transfer = %+v %v", d, err)
	}
	if m, _ := e.svc.Get(ctx, bob, solo); m.Role != RoleOwner {
		t.Fatalf("solo owner role for bob = %s", m.Role)
	}
	if _, err := e.q.GetGroup(ctx, alone); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("group with no other member must be deleted: %v", err)
	}
	wantDefault(t, e.defaultGroup(carol), shared)
	_ = carolsOwn
}

// insertInvite stores a group invite row directly (the invites package sits
// above groups).
func (e *env) insertInvite(groupID, creator int64, token string) {
	e.t.Helper()
	if _, err := e.db.Exec(`INSERT INTO invites (token_hash, kind, group_id, created_by, max_uses, expires_at, created_at)
		VALUES (?, 'group', ?, ?, 5, 9999999999, 1)`, []byte(token), groupID, creator); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) revoked(token string) bool {
	e.t.Helper()
	var at sql.NullInt64
	if err := e.db.QueryRow(`SELECT revoked_at FROM invites WHERE token_hash = ?`, []byte(token)).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at.Valid
}

func TestTransferOwnershipRevokesGroupInvites(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice, bob := e.user("alice"), e.user("bob")
	gid, other := e.group(alice, "G"), e.group(alice, "Other")
	e.add(alice, gid, "bob")
	e.insertInvite(gid, alice, "a")
	e.insertInvite(other, alice, "b")
	if err := e.svc.TransferOwnership(ctx, alice, gid, bob); err != nil {
		t.Fatal(err)
	}
	if !e.revoked("a") {
		t.Fatal("the old owner's group invite must be revoked on transfer")
	}
	if e.revoked("b") {
		t.Fatal("other groups' invites must be untouched")
	}
}

func TestResolveOwnedGroupsRevokesInvitesOfTransferredGroups(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	alice := e.user("alice")
	e.user("carol")
	shared := e.group(alice, "Shared")
	e.add(alice, shared, "carol")
	e.insertInvite(shared, alice, "s")
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ResolveOwnedGroups(ctx, e.q.WithTx(tx), alice, time.Unix(1_800_000_100, 0)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !e.revoked("s") {
		t.Fatal("invites of a group whose ownership moved must be revoked")
	}
}
