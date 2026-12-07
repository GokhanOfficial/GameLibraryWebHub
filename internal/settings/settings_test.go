// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
)

func newSvc(t *testing.T, env map[string]string) *Service {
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
	s, err := New(conn, func(k string) string { return env[k] }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func patch(t *testing.T, s *Service, body string) (map[string]Entry, error) {
	t.Helper()
	var in map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	return s.Patch(context.Background(), in)
}

func TestDefaultsAndShape(t *testing.T) {
	s := newSvc(t, nil)
	all, err := s.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if e := all["sync.interval"]; e.Value != "12h" || e.Locked || e.Source != SourceDefault {
		t.Fatalf("sync.interval = %+v", e)
	}
	for _, key := range []string{"steam.api_key", "igdb.client_secret"} {
		e := all[key]
		if m, ok := e.Value.(map[string]bool); !ok || m["set"] || !e.Locked {
			t.Fatalf("%s = %+v", key, e)
		}
	}
	if e := all["igdb.client_id"]; e.Value != nil || !e.Locked {
		t.Fatalf("igdb.client_id = %+v", e)
	}
}

func TestSecretsAreNeverReturned(t *testing.T) {
	const secret = "sekrit-value-123"
	s := newSvc(t, map[string]string{"GGL_STEAM_API_KEY": secret, "GGL_IGDB_CLIENT_SECRET": secret, "GGL_IGDB_CLIENT_ID": "public-id"})
	all, _ := s.All(context.Background())
	raw, _ := json.Marshal(all)
	if strings.Contains(string(raw), secret) {
		t.Fatalf("secret leaked: %s", raw)
	}
	if m := all["steam.api_key"].Value.(map[string]bool); !m["set"] || all["steam.api_key"].Source != SourceEnv {
		t.Fatalf("steam.api_key = %+v", all["steam.api_key"])
	}
	if all["igdb.client_id"].Value != "public-id" {
		t.Fatalf("client id = %+v", all["igdb.client_id"])
	}
}

func TestEnvLocksSetting(t *testing.T) {
	s := newSvc(t, map[string]string{"GGL_SYNC_INTERVAL": "6h"})
	all, _ := s.All(context.Background())
	if e := all["sync.interval"]; e.Value != "6h" || !e.Locked || e.Source != SourceEnv {
		t.Fatalf("sync.interval = %+v", e)
	}
	_, err := patch(t, s, `{"sync.interval":"2h"}`)
	if !apierr.Is(err, "setting_locked") {
		t.Fatalf("locked patch = %v", err)
	}
	if d, _ := s.Duration(context.Background(), "sync.interval"); d != 6*time.Hour {
		t.Fatalf("effective = %s", d)
	}
}

func TestPatchStoresAndResets(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t, nil)
	all, err := patch(t, s, `{"sync.interval":" 3h "}`)
	if err != nil {
		t.Fatal(err)
	}
	if e := all["sync.interval"]; e.Value != "3h" || e.Locked || e.Source != SourceDB {
		t.Fatalf("after patch = %+v", e)
	}
	if d, _ := s.Duration(ctx, "sync.interval"); d != 3*time.Hour {
		t.Fatalf("effective = %s", d)
	}
	all, err = patch(t, s, `{"sync.interval":null}`) // null resets to the default
	if err != nil || all["sync.interval"].Source != SourceDefault || all["sync.interval"].Value != "12h" {
		t.Fatalf("after reset = %+v %v", all["sync.interval"], err)
	}
	if all, err = patch(t, s, `{}`); err != nil || len(all) != 4 {
		t.Fatalf("empty patch = %v %v", all, err)
	}
}

func TestPatchValidation(t *testing.T) {
	s := newSvc(t, nil)
	var ve *auth.ValidationError
	for name, body := range map[string]string{
		"unknown key":  `{"nope":"x"}`,
		"not a string": `{"sync.interval":12}`,
		"not duration": `{"sync.interval":"soon"}`,
		"too small":    `{"sync.interval":"1m"}`,
		"too large":    `{"sync.interval":"1000h"}`,
	} {
		_, err := patch(t, s, body)
		if !errorsAs(err, &ve) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if !apierr.Is(func() error { _, err := patch(t, s, `{"steam.api_key":"x"}`); return err }(), "setting_locked") {
		t.Fatal("secrets must not be writable through the panel")
	}
}

func TestPatchIsAtomic(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t, nil)
	if _, err := patch(t, s, `{"sync.interval":"4h","nope":"x"}`); err == nil {
		t.Fatal("bad key accepted")
	}
	if d, _ := s.Duration(ctx, "sync.interval"); d != 12*time.Hour {
		t.Fatalf("partial write: %s", d)
	}
}

func TestInvalidEnvFailsFast(t *testing.T) {
	conn := newSvc(t, nil).db
	for _, v := range []string{"abc", "1s", "9999h"} {
		if _, err := New(conn, func(k string) string {
			if k == "GGL_SYNC_INTERVAL" {
				return v
			}
			return ""
		}, nil); err == nil {
			t.Fatalf("GGL_SYNC_INTERVAL=%q accepted", v)
		}
	}
}
