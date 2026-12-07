// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

func openTemp(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestPragmas(t *testing.T) {
	conn := openTemp(t)
	// Hold several connections at once to prove the pragmas apply per connection.
	ctx := context.Background()
	var conns []*sql.Conn
	for range 3 {
		c, err := conn.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		defer c.Close()
	}
	want := map[string]string{
		"journal_mode": "wal",
		"busy_timeout": "5000",
		"foreign_keys": "1",
		"synchronous":  "1", // NORMAL
	}
	for _, c := range conns {
		for name, w := range want {
			var got string
			if err := c.QueryRowContext(ctx, "PRAGMA "+name).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != w {
				t.Errorf("PRAGMA %s = %q, want %q", name, got, w)
			}
		}
	}
}

func TestMigrateAndSettings(t *testing.T) {
	ctx := context.Background()
	conn := openTemp(t)
	n, err := Migrate(ctx, conn)
	if err != nil || n < 2 {
		t.Fatalf("Migrate = %d, %v; want >= 2, nil", n, err)
	}
	// Idempotent.
	if n, err := Migrate(ctx, conn); err != nil || n != 0 {
		t.Fatalf("second Migrate = %d, %v; want 0, nil", n, err)
	}

	q := sqlc.New(conn)
	if _, err := q.GetSetting(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetSetting missing: %v", err)
	}
	for _, v := range []string{"one", "two"} {
		if err := q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: "k", Value: v, UpdatedAt: 1}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := q.GetSetting(ctx, "k")
	if err != nil || got != "two" {
		t.Fatalf("GetSetting = %q, %v", got, err)
	}
}

// TestFTS5Available guards the planned full-text search over game titles.
func TestFTS5Available(t *testing.T) {
	conn, err := openPath(context.Background(), filepath.Join(t.TempDir(), "fts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`CREATE VIRTUAL TABLE t USING fts5(title)`); err != nil {
		t.Fatalf("fts5 not available: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO t(title) VALUES ('The Witcher 3: Wild Hunt'), ('Portal 2')`); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := conn.QueryRow(`SELECT title FROM t WHERE t MATCH 'witcher'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "The Witcher 3: Wild Hunt" {
		t.Fatalf("unexpected match %q", title)
	}
}

// TestCoreSchemaInvariants checks constraints the service layer relies on.
func TestCoreSchemaInvariants(t *testing.T) {
	ctx := context.Background()
	conn := openTemp(t)
	if _, err := Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO users (id, username, display_name, password_hash, password_changed_at, created_at) VALUES (1, 'Alice', 'Alice', 'x', 0, 0), (2, 'bob', 'Bob', 'x', 0, 0)`)
	if _, err := conn.ExecContext(ctx, `INSERT INTO users (username, display_name, password_hash, password_changed_at, created_at) VALUES ('alice', 'dup', 'x', 0, 0)`); err == nil {
		t.Fatal("usernames must be unique case-insensitively")
	}
	mustExec(`INSERT INTO groups (id, name, created_by, created_at) VALUES (1, 'G', 1, 0)`)
	mustExec(`INSERT INTO group_members (group_id, user_id, role, joined_at) VALUES (1, 1, 'owner', 0)`)
	if _, err := conn.ExecContext(ctx, `INSERT INTO group_members (group_id, user_id, role, joined_at) VALUES (1, 2, 'owner', 0)`); err == nil {
		t.Fatal("a group must not have two owners")
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO invites (token_hash, kind, expires_at, created_at) VALUES (x'01', 'group', 0, 0)`); err == nil {
		t.Fatal("a group invite needs a group")
	}

	mustExec(`INSERT INTO games (id, title, sort_title, normalized_title, created_at) VALUES (1, 'Pokémon Légendes', 'pokemon legendes', 'pokemon legendes', 0)`)
	var id int64
	if err := conn.QueryRowContext(ctx, `SELECT rowid FROM games_fts WHERE games_fts MATCH '"pokemon"'`).Scan(&id); err != nil || id != 1 {
		t.Fatalf("fts insert trigger / diacritics: id=%d err=%v", id, err)
	}
	mustExec(`UPDATE games SET title = 'Hades' WHERE id = 1`)
	if err := conn.QueryRowContext(ctx, `SELECT rowid FROM games_fts WHERE games_fts MATCH '"hades"'`).Scan(&id); err != nil || id != 1 {
		t.Fatalf("fts update trigger: id=%d err=%v", id, err)
	}
	mustExec(`DELETE FROM games WHERE id = 1`)
	if err := conn.QueryRowContext(ctx, `SELECT rowid FROM games_fts WHERE games_fts MATCH '"hades"'`).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("fts delete trigger: err=%v", err)
	}
}
