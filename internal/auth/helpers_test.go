// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

var testCSRFKey = bytes.Repeat([]byte{7}, 32)

func openDB(t *testing.T) *sql.DB {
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
	return conn
}

type fixture struct {
	db       *sql.DB
	q        *sqlc.Queries
	clock    *fakeClock
	hasher   *Hasher
	sessions *Sessions
	limiter  *LoginLimiter
	svc      *Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{db: openDB(t), clock: newClock()}
	f.q = sqlc.New(f.db)
	f.hasher = newTestHasher(t)
	f.sessions = NewSessions(f.db, testCSRFKey, SessionOptions{Secure: true, Now: f.clock.Now})
	f.limiter = testLimiter(f.clock)
	f.svc = NewService(ServiceDeps{DB: f.db, Hasher: f.hasher, Limiter: f.limiter, Now: f.clock.Now})
	return f
}

// addUser inserts a user directly and returns its id.
func (f *fixture) addUser(t *testing.T, username, password, role string) int64 {
	t.Helper()
	p, err := f.svc.PrepareUser(context.Background(), NewUser{Username: username, DisplayName: username, Password: password, Role: role})
	if err != nil {
		t.Fatal(err)
	}
	id, err := InsertUser(context.Background(), f.q, p)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// login creates a session for userID and returns its cookies.
func (f *fixture) login(t *testing.T, userID int64) (session, csrf *http.Cookie, created CreatedSession) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	req.Header.Set("User-Agent", "test-agent")
	created, err := f.sessions.Create(context.Background(), rec, req, userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		switch c.Name {
		case SessionCookie, HostSessionCookie:
			session = c
		case CSRFCookie, HostCSRFCookie:
			csrf = c
		}
	}
	if session == nil || csrf == nil {
		t.Fatal("cookies not set")
	}
	return session, csrf, created
}
