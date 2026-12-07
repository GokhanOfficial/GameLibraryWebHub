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
	if err != nil || n != 1 {
		t.Fatalf("Migrate = %d, %v; want 1, nil", n, err)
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
