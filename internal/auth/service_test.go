// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

func TestSetupCreatesAdminOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	needs, err := f.svc.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("NeedsSetup = %v %v", needs, err)
	}
	if _, err := f.svc.Setup(ctx, SetupInput{Username: "x", DisplayName: "Admin", Password: "password-123"}); err == nil {
		t.Fatal("invalid username must fail")
	}
	if _, err := f.svc.Setup(ctx, SetupInput{Username: "admin", DisplayName: "Admin", Password: "short"}); err == nil {
		t.Fatal("weak password must fail")
	}
	u, err := f.svc.Setup(ctx, SetupInput{Username: "admin", DisplayName: " Admin ", Password: "password-123"})
	if err != nil || u.Role != RoleAdmin || u.DisplayName != "Admin" {
		t.Fatalf("Setup = %+v %v", u, err)
	}
	if needs, _ := f.svc.NeedsSetup(ctx); needs {
		t.Fatal("NeedsSetup after setup")
	}
	if _, err := f.svc.Setup(ctx, SetupInput{Username: "admin2", DisplayName: "A", Password: "password-123"}); !errors.Is(err, ErrAlreadySetUp) {
		t.Fatalf("second Setup = %v", err)
	}
}

func TestSetupRace(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = f.svc.Setup(ctx, SetupInput{
				Username: "admin" + string(rune('a'+i)), DisplayName: "Admin", Password: "password-123",
			})
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrAlreadySetUp):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var users, admins int
	_ = f.db.QueryRow(`SELECT COUNT(*), SUM(role = 'admin') FROM users`).Scan(&users, &admins)
	if ok != 1 || users != 1 || admins != 1 {
		t.Fatalf("successes=%d users=%d admins=%d", ok, users, admins)
	}
}

func TestLogin(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "Alice", "password-123", RoleUser)

	u, err := f.svc.Login(ctx, "192.0.2.1", "alice", "password-123")
	if err != nil || u.ID != uid {
		t.Fatalf("case-insensitive login = %+v %v", u, err)
	}
	for _, tc := range []struct{ user, pass string }{
		{"alice", "wrong-password"},
		{"nobody", "password-123"},
		{"bad name!", "password-123"},
		{"alice", ""},
	} {
		if _, err := f.svc.Login(ctx, "192.0.2.1", tc.user, tc.pass); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login(%q,%q) = %v", tc.user, tc.pass, err)
		}
	}
}

func TestLoginDisabledUser(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	if _, err := f.db.Exec(`UPDATE users SET disabled_at = 1 WHERE id = ?`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Login(ctx, "192.0.2.1", "alice", "password-123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login = %v", err)
	}
}

func TestLoginRateLimited(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.addUser(t, "alice", "password-123", RoleUser)
	for range 4 {
		_, _ = f.svc.Login(ctx, "192.0.2.1", "alice", "nope-nope-nope")
	}
	_, err := f.svc.Login(ctx, "192.0.2.1", "alice", "password-123")
	var rl *RateLimitedError
	if !errors.As(err, &rl) || rl.RetryAfter <= 0 {
		t.Fatalf("locked login = %v", err)
	}
	f.clock.Advance(rl.RetryAfter)
	if _, err := f.svc.Login(ctx, "192.0.2.1", "alice", "password-123"); err != nil {
		t.Fatalf("login after lockout: %v", err)
	}
}

func TestLoginRehashesOldParams(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	old, _ := NewHasher(Params{Memory: 32, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32}, 1)
	enc, _ := old.Hash(ctx, "password-123")
	if _, err := f.db.Exec(`INSERT INTO users (id, username, display_name, password_hash, password_changed_at, created_at) VALUES (5, 'old', 'Old', ?, 0, 0)`, enc); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Login(ctx, "192.0.2.1", "old", "password-123"); err != nil {
		t.Fatal(err)
	}
	var now string
	_ = f.db.QueryRow(`SELECT password_hash FROM users WHERE id = 5`).Scan(&now)
	if now == enc {
		t.Fatal("hash was not upgraded")
	}
	if _, err := f.svc.Login(ctx, "192.0.2.1", "old", "password-123"); err != nil {
		t.Fatalf("login after rehash: %v", err)
	}
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	cur, _, c1 := f.login(t, uid)
	other, _, _ := f.login(t, uid)
	p := Principal{UserID: uid, Role: RoleUser, SessionID: c1.ID}

	if err := f.svc.ChangePassword(ctx, p, "wrong-current", "new-password-456"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current = %v", err)
	}
	var ve *ValidationError
	if err := f.svc.ChangePassword(ctx, p, "password-123", "short"); !errors.As(err, &ve) {
		t.Fatalf("weak new password = %v", err)
	}
	f.clock.Advance(time.Minute)
	if err := f.svc.ChangePassword(ctx, p, "password-123", "new-password-456"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sessions.lookup(ctx, nil, cur.Value); err != nil {
		t.Fatal("current session must survive")
	}
	if _, _, err := f.sessions.lookup(ctx, nil, other.Value); !errors.Is(err, ErrNoSession) {
		t.Fatal("other sessions must be revoked")
	}
	if _, err := f.svc.Login(ctx, "192.0.2.1", "alice", "password-123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("old password must stop working")
	}
	if _, err := f.svc.Login(ctx, "192.0.2.1", "alice", "new-password-456"); err != nil {
		t.Fatal(err)
	}
	var changed int64
	_ = f.db.QueryRow(`SELECT password_changed_at FROM users WHERE id = ?`, uid).Scan(&changed)
	if changed != f.clock.Now().Unix() {
		t.Fatal("password_changed_at not updated")
	}
}

func TestChangePasswordRateLimited(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	p := Principal{UserID: uid, Role: RoleUser, SessionID: 1}
	for range 4 {
		_ = f.svc.ChangePassword(ctx, p, "wrong-current", "new-password-456")
	}
	var rl *RateLimitedError
	if err := f.svc.ChangePassword(ctx, p, "password-123", "new-password-456"); !errors.As(err, &rl) {
		t.Fatalf("expected rate limit, got %v", err)
	}
}

func TestPrepareUserAndDuplicate(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.addUser(t, "alice", "password-123", RoleUser)
	p, err := f.svc.PrepareUser(ctx, NewUser{Username: "ALICE", DisplayName: "A", Password: "password-123", Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InsertUser(ctx, f.q, p); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("duplicate username = %v", err)
	}
	if _, err := f.svc.PrepareUser(ctx, NewUser{Username: "bob", DisplayName: "B", Password: "password-123", Role: "root"}); err == nil {
		t.Fatal("unknown role must fail")
	}
}

func TestUpdateProfile(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	tr, dark, hue, name := "tr", "dark", int64(200), "  Alice A. "
	u, err := f.svc.UpdateProfile(ctx, uid, ProfileUpdate{DisplayName: &name, LocaleSet: true, Locale: &tr, Theme: &dark, AvatarHue: &hue})
	if err != nil || u.DisplayName != "Alice A." || u.Locale.String != "tr" || u.Theme != "dark" || u.AvatarHue != 200 {
		t.Fatalf("UpdateProfile = %+v %v", u, err)
	}
	// Partial update keeps other fields; explicit null clears the locale.
	u, err = f.svc.UpdateProfile(ctx, uid, ProfileUpdate{LocaleSet: true})
	if err != nil || u.Locale.Valid || u.Theme != "dark" || u.DisplayName != "Alice A." {
		t.Fatalf("partial update = %+v %v", u, err)
	}
	bad := []ProfileUpdate{
		{LocaleSet: true, Locale: ptr("de")},
		{Theme: ptr("neon")},
		{AvatarHue: ptr(int64(360))},
		{AvatarHue: ptr(int64(-1))},
		{DisplayName: ptr("")},
	}
	for i, b := range bad {
		var ve *ValidationError
		if _, err := f.svc.UpdateProfile(ctx, uid, b); !errors.As(err, &ve) {
			t.Errorf("bad update %d = %v", i, err)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestJanitorDeletesExpired(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	f.login(t, uid)
	f.clock.Advance(31 * 24 * time.Hour)
	keep, _, _ := f.login(t, uid)
	now := f.clock.Now().Unix()
	if _, err := f.db.Exec(`INSERT INTO pending_auth (token_hash, user_id, store, expires_at, created_at) VALUES (x'01', ?, 'gog', ?, 0), (x'02', ?, 'gog', ?, 0)`, uid, now-1, uid, now+600); err != nil {
		t.Fatal(err)
	}
	j := NewJanitor(f.db, f.limiter, f.clock.Now, nil)
	if err := j.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var sessions, pending int
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions)
	_ = f.db.QueryRow(`SELECT COUNT(*) FROM pending_auth`).Scan(&pending)
	if sessions != 1 || pending != 1 {
		t.Fatalf("sessions=%d pending=%d, want 1 and 1", sessions, pending)
	}
	if _, _, err := f.sessions.lookup(ctx, nil, keep.Value); err != nil {
		t.Fatal("live session deleted")
	}

	// Run stops when the context ends.
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { j.Run(runCtx, time.Hour); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestUpdateProfileDefaultGroup(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	uid := f.addUser(t, "alice", "password-123", RoleUser)
	other := f.addUser(t, "bob", "password-123", RoleUser)
	mkGroup := func(owner int64) int64 {
		gid, err := f.q.CreateGroup(ctx, sqlc.CreateGroupParams{Name: "G", CreatedAt: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.q.AddGroupMember(ctx, sqlc.AddGroupMemberParams{GroupID: gid, UserID: owner, Role: "owner", JoinedAt: 1}); err != nil {
			t.Fatal(err)
		}
		return gid
	}
	mine, theirs := mkGroup(uid), mkGroup(other)

	u, err := f.svc.UpdateProfile(ctx, uid, ProfileUpdate{DefaultGroupSet: true, DefaultGroupID: &mine})
	if err != nil || !u.DefaultGroupID.Valid || u.DefaultGroupID.Int64 != mine {
		t.Fatalf("set default = %+v %v", u, err)
	}
	// A group I am not in (or that does not exist) is rejected the same way, and nothing changes.
	name := "Changed"
	for _, gid := range []int64{theirs, theirs + 1000} {
		var ve *ValidationError
		_, err = f.svc.UpdateProfile(ctx, uid, ProfileUpdate{DisplayName: &name, DefaultGroupSet: true, DefaultGroupID: &gid})
		if !errors.As(err, &ve) || ve.Code != "default_group_invalid" {
			t.Fatalf("foreign default = %v", err)
		}
	}
	if u, _ := f.svc.User(ctx, uid); u.DisplayName == "Changed" || u.DefaultGroupID.Int64 != mine {
		t.Fatalf("rejected update leaked changes: %+v", u)
	}
	// Absent leaves it alone; explicit null clears it.
	if u, _ := f.svc.UpdateProfile(ctx, uid, ProfileUpdate{Theme: new("dark")}); !u.DefaultGroupID.Valid {
		t.Fatal("default cleared by unrelated update")
	}
	u, err = f.svc.UpdateProfile(ctx, uid, ProfileUpdate{DefaultGroupSet: true})
	if err != nil || u.DefaultGroupID.Valid {
		t.Fatalf("clear default = %+v %v", u, err)
	}
}
