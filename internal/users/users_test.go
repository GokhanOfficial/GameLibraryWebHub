// SPDX-License-Identifier: AGPL-3.0-or-later

package users

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/groups"
)

type env struct {
	t      *testing.T
	db     *sql.DB
	q      *sqlc.Queries
	svc    *Service
	groups *groups.Service
}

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
	var tick atomic.Int64
	tick.Store(1_800_000_000)
	clock := func() time.Time { return time.Unix(tick.Add(1), 0) }
	return &env{t: t, db: conn, q: sqlc.New(conn), svc: New(conn, clock), groups: groups.New(conn, clock)}
}

func (e *env) user(name, role string) int64 {
	e.t.Helper()
	id, err := e.q.CreateUser(context.Background(), sqlc.CreateUserParams{
		Username: name, DisplayName: name, PasswordHash: "x", Role: role, PasswordChangedAt: 1, CreatedAt: 1,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) session(userID int64) {
	e.t.Helper()
	if _, err := e.db.Exec("INSERT INTO sessions (token_hash, user_id, created_at, expires_at, last_seen_at) VALUES (randomblob(32), ?, 1, 9999999999, 1)", userID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) sessions(userID int64) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow("SELECT COUNT(*) FROM sessions WHERE user_id = ?", userID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if !apierr.Is(err, code) {
		t.Fatalf("error = %v, want code %q", err, code)
	}
}

func ptr[T any](v T) *T { return &v }

func TestListShowsEveryUserWithGroupCount(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin, bob := e.user("admin", "admin"), e.user("bob", "user")
	if _, err := e.groups.Create(ctx, admin, "G"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Patch(ctx, admin, bob, PatchInput{Disabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	list, err := e.svc.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v %v", list, err)
	}
	if list[0].Username != "admin" || list[0].GroupCount != 1 || list[0].Role != "admin" || list[0].DisabledAt != nil {
		t.Fatalf("admin = %+v", list[0])
	}
	if list[1].DisabledAt == nil {
		t.Fatalf("bob = %+v", list[1])
	}
}

func TestPatchRoleAndLastAdminGuard(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a1, a2, bob := e.user("a1", "admin"), e.user("a2", "admin"), e.user("bob", "user")

	if u, err := e.svc.Patch(ctx, a1, bob, PatchInput{Role: ptr("admin")}); err != nil || u.Role != "admin" {
		t.Fatalf("promote = %+v %v", u, err)
	}
	if u, err := e.svc.Patch(ctx, a1, bob, PatchInput{Role: ptr("user")}); err != nil || u.Role != "user" {
		t.Fatalf("demote = %+v %v", u, err)
	}
	if _, err := e.svc.Patch(ctx, a1, a2, PatchInput{Role: ptr("user")}); err != nil { // a1 remains
		t.Fatal(err)
	}
	// a1 is now the only admin: neither demoting nor disabling them is allowed.
	_, err := e.svc.Patch(ctx, a1, a1, PatchInput{Role: ptr("user")})
	wantCode(t, err, "last_admin")
	_, err = e.svc.Patch(ctx, bob, a1, PatchInput{Role: ptr("user")})
	wantCode(t, err, "last_admin")
	_, err = e.svc.Patch(ctx, bob, a1, PatchInput{Disabled: ptr(true)})
	wantCode(t, err, "last_admin")
	var ve *auth.ValidationError
	if _, err = e.svc.Patch(ctx, a1, bob, PatchInput{Role: ptr("root")}); !asValidation(err, &ve) {
		t.Fatalf("bad role = %v", err)
	}
	_, err = e.svc.Patch(ctx, a1, 9999, PatchInput{Role: ptr("user")})
	wantCode(t, err, "not_found")
}

func TestDisabledAdminDoesNotCountAsLastAdmin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a1, a2 := e.user("a1", "admin"), e.user("a2", "admin")
	if _, err := e.svc.Patch(ctx, a1, a2, PatchInput{Disabled: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	// a2 is disabled, so a1 is the only enabled admin.
	_, err := e.svc.Patch(ctx, a2, a1, PatchInput{Role: ptr("user")})
	wantCode(t, err, "last_admin")
	// Re-enabling a2 lifts the guard.
	if _, err := e.svc.Patch(ctx, a1, a2, PatchInput{Disabled: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Patch(ctx, a2, a1, PatchInput{Role: ptr("user")}); err != nil {
		t.Fatal(err)
	}
}

func TestDisableRevokesSessionsAndCannotTargetSelf(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin, bob := e.user("admin", "admin"), e.user("bob", "user")
	e.session(bob)
	e.session(bob)
	e.session(admin)

	_, err := e.svc.Patch(ctx, admin, admin, PatchInput{Disabled: ptr(true)})
	wantCode(t, err, "cannot_disable_self")
	if e.sessions(admin) != 1 {
		t.Fatal("self-disable attempt touched sessions")
	}
	u, err := e.svc.Patch(ctx, admin, bob, PatchInput{Disabled: ptr(true)})
	if err != nil || u.DisabledAt == nil {
		t.Fatalf("disable = %+v %v", u, err)
	}
	if e.sessions(bob) != 0 || e.sessions(admin) != 1 {
		t.Fatalf("sessions: bob=%d admin=%d", e.sessions(bob), e.sessions(admin))
	}
	// Disabling twice keeps the original timestamp and stays quiet.
	again, err := e.svc.Patch(ctx, admin, bob, PatchInput{Disabled: ptr(true)})
	if err != nil || again.DisabledAt == nil || !again.DisabledAt.Equal(*u.DisabledAt) {
		t.Fatalf("second disable = %+v %v", again, err)
	}
	u, err = e.svc.Patch(ctx, admin, bob, PatchInput{Disabled: ptr(false)})
	if err != nil || u.DisabledAt != nil {
		t.Fatalf("enable = %+v %v", u, err)
	}
}

func TestMutualDisableRaceLeavesOneEnabledAdmin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a1, a2 := e.user("a1", "admin"), e.user("a2", "admin")
	var wg sync.WaitGroup
	var ok atomic.Int32
	for _, pair := range [][2]int64{{a1, a2}, {a2, a1}} {
		wg.Go(func() {
			if _, err := e.svc.Patch(ctx, pair[0], pair[1], PatchInput{Disabled: ptr(true)}); err == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if n, _ := e.q.CountEnabledAdmins(ctx); n != 1 || ok.Load() != 1 {
		t.Fatalf("enabled admins = %d, successes = %d", n, ok.Load())
	}
}

func TestDeleteGuards(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a1, a2, bob := e.user("a1", "admin"), e.user("a2", "admin"), e.user("bob", "user")
	wantCode(t, e.svc.Delete(ctx, a1, a1), "cannot_delete_self")
	wantCode(t, e.svc.Delete(ctx, a1, 9999), "not_found")
	if err := e.svc.Delete(ctx, a1, a2); err != nil { // a1 stays
		t.Fatal(err)
	}
	wantCode(t, e.svc.Delete(ctx, bob, a1), "last_admin") // the actor is not the target, but a1 is the last admin
	if err := e.svc.Delete(ctx, a1, bob); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.q.CountUsers(ctx); n != 1 {
		t.Fatalf("users left = %d", n)
	}
}

func TestDeleteRemovesUserDataAndSettlesOwnedGroups(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin, owner, carol, dave := e.user("admin", "admin"), e.user("owner", "user"), e.user("carol", "user"), e.user("dave", "user")
	shared, err := e.groups.Create(ctx, owner, "Shared")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.groups.AddMember(ctx, owner, shared.ID, "carol"); err != nil {
		t.Fatal(err)
	}
	if err := e.groups.AddMember(ctx, owner, shared.ID, "dave"); err != nil {
		t.Fatal(err)
	}
	solo, err := e.groups.Create(ctx, owner, "Solo")
	if err != nil {
		t.Fatal(err)
	}
	// dave's default is Shared; carol also has a second group.
	e.session(owner)
	if _, err := e.db.Exec("INSERT INTO store_accounts (user_id, store, external_id, display_name, next_sync_at, created_at) VALUES (?, 'steam', 'x', 'x', 0, 0)", owner); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.Delete(ctx, admin, owner); err != nil {
		t.Fatal(err)
	}
	d, err := e.groups.Get(ctx, carol, shared.ID) // longest-standing other member
	if err != nil || d.Role != groups.RoleOwner || d.MemberCount != 2 {
		t.Fatalf("shared = %+v %v", d, err)
	}
	if _, err := e.q.GetGroup(ctx, solo.ID); !apierrIsNoRows(err) {
		t.Fatalf("solo group should be deleted: %v", err)
	}
	if e.sessions(owner) != 0 {
		t.Fatal("sessions survived deletion")
	}
	var accounts int
	_ = e.db.QueryRow("SELECT COUNT(*) FROM store_accounts").Scan(&accounts)
	if accounts != 0 {
		t.Fatal("store accounts survived deletion")
	}
	if u, _ := e.q.GetUserByID(ctx, dave); !u.DefaultGroupID.Valid || u.DefaultGroupID.Int64 != shared.ID {
		t.Fatalf("dave default = %+v", u.DefaultGroupID)
	}
}
