// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/migrations"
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

func TestMigration00008UpDown(t *testing.T) {
	ctx := context.Background()
	conn := openTemp(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations.FS)
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if _, err := provider.UpTo(ctx, 8); err != nil {
		t.Fatalf("up: %v", err)
	}

	// Default hide_obscure is 0 (opt-in) and rejects values outside {0, 1}.
	if _, err := conn.ExecContext(ctx, `INSERT INTO users (id, username, display_name, password_hash, password_changed_at, created_at) VALUES (1, 'alice', 'Alice', 'x', 0, 0)`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	var hideObscure int
	if err := conn.QueryRowContext(ctx, `SELECT hide_obscure FROM users WHERE id = 1`).Scan(&hideObscure); err != nil || hideObscure != 0 {
		t.Fatalf("hide_obscure = %d, %v; want 0, nil", hideObscure, err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE users SET hide_obscure = 2 WHERE id = 1`); err == nil {
		t.Fatal("hide_obscure must reject values outside 0/1")
	}
	// Recognition columns on games exist and default to NULL.
	if _, err := conn.ExecContext(ctx, `INSERT INTO games (id, title, sort_title, normalized_title, created_at) VALUES (1, 'Test', 'test', 'test', 0)`); err != nil {
		t.Fatalf("insert game: %v", err)
	}
	var rc, cc, hypes, ar sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT igdb_rating_count, igdb_critic_count, igdb_hypes, igdb_age_ratings_count FROM games WHERE id = 1`).Scan(&rc, &cc, &hypes, &ar); err != nil {
		t.Fatalf("select game recognition cols: %v", err)
	}
	if rc.Valid || cc.Valid || hypes.Valid || ar.Valid {
		t.Fatalf("expected NULL defaults, got %v %v %v %v", rc, cc, hypes, ar)
	}

	// Down reverses 00008 cleanly, and Up re-applies cleanly.
	if _, err := provider.Down(ctx); err != nil {
		t.Fatalf("down 00008: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `SELECT hide_obscure FROM users`); err == nil {
		t.Fatal("hide_obscure should be dropped after Down")
	}
	if _, err := conn.ExecContext(ctx, `SELECT igdb_rating_count FROM games`); err == nil {
		t.Fatal("igdb_rating_count should be dropped after Down")
	}
	if _, err := provider.UpTo(ctx, 8); err != nil {
		t.Fatalf("re-up 00008: %v", err)
	}
}

func TestMigration00010UpDown(t *testing.T) {
	ctx := context.Background()
	conn := openTemp(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO games (id, title, sort_title, normalized_title, created_at) VALUES (1, 'Test', 'test', 'test', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil || version != 10 {
		t.Fatalf("version = %d, %v; want 10", version, err)
	}
	var times [5]sql.NullInt64
	const query = `SELECT ttb_hastily_s, ttb_normally_s, ttb_completely_s, ttb_count, ttb_checked_at FROM games WHERE id = 1`
	if err := conn.QueryRowContext(ctx, query).Scan(&times[0], &times[1], &times[2], &times[3], &times[4]); err != nil || times != [5]sql.NullInt64{} {
		t.Fatalf("time to beat defaults = %+v, %v; want all NULL", times, err)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, query).Scan(&times[0], &times[1], &times[2], &times[3], &times[4]); err == nil {
		t.Fatal("time to beat columns still exist after Down")
	}
	if _, err := provider.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, query).Scan(&times[0], &times[1], &times[2], &times[3], &times[4]); err != nil {
		t.Fatalf("game missing after reapplying 00010: %v", err)
	}
}
