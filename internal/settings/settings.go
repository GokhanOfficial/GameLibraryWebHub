// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settings implements the admin-panel runtime settings (D20). A small
// typed registry defines the known keys. The effective value follows the
// precedence environment > admin-panel (database) > default; a value set by the
// environment is locked in the panel. Secrets are environment-only and are
// reported as {"set": bool}, never as values.
//
// The configuration file does not carry these keys yet, so "file" never
// appears as a source; internal/config grows that when the file does.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

// Value sources, highest precedence first.
const (
	SourceEnv     = "env"
	SourceDB      = "db"
	SourceDefault = "default"
)

// Setting keys.
const (
	KeySyncInterval     = "sync.interval"
	KeySteamAPIKey      = "steam.api_key" //nolint:gosec // G101: a key name, not a credential
	KeyIGDBClientID     = "igdb.client_id"
	KeyIGDBClientSecret = "igdb.client_secret" //nolint:gosec // G101: a key name, not a credential
)

type kind int

const (
	kindDuration kind = iota
	kindString
	kindSecret
)

// Sync interval bounds. Manual sync has its own cooldown (D14); the periodic
// interval must stay well above it.
const (
	minSyncInterval = 15 * time.Minute
	maxSyncInterval = 30 * 24 * time.Hour
)

type def struct {
	key      string
	kind     kind
	env      string
	def      string // default for editable keys
	editable bool   // false: environment-only
}

var registry = []def{
	{key: KeySyncInterval, kind: kindDuration, env: "GGL_SYNC_INTERVAL", def: "12h", editable: true},
	{key: KeySteamAPIKey, kind: kindSecret, env: "GGL_STEAM_API_KEY"},
	{key: KeyIGDBClientID, kind: kindString, env: "GGL_IGDB_CLIENT_ID"},
	{key: KeyIGDBClientSecret, kind: kindSecret, env: "GGL_IGDB_CLIENT_SECRET"},
}

func lookup(key string) (def, bool) {
	for _, d := range registry {
		if d.key == key {
			return d, true
		}
	}
	return def{}, false
}

// Entry is one setting as shown to the admin panel. Value is a string, null,
// or {"set": bool} for secrets.
type Entry struct {
	Value  any    `json:"value"`
	Locked bool   `json:"locked"`
	Source string `json:"source"`
}

// Service reads and writes settings.
type Service struct {
	db  *sql.DB
	q   *sqlc.Queries
	env map[string]string // key -> environment value (already validated)
	now func() time.Time
}

// New returns a Service. getenv is os.Getenv in production; an invalid
// environment value is an error so the server fails fast at startup.
func New(db *sql.DB, getenv func(string) string, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	s := &Service{db: db, q: sqlc.New(db), env: map[string]string{}, now: now}
	for _, d := range registry {
		v := strings.TrimSpace(getenv(d.env))
		if v == "" {
			continue
		}
		if d.kind == kindDuration {
			if _, err := parseDuration(v); err != nil {
				return nil, fmt.Errorf("%s: %w", d.env, err)
			}
		}
		s.env[d.key] = v
	}
	return s, nil
}

func parseDuration(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, errors.New("not a duration such as 6h or 90m")
	}
	if d < minSyncInterval || d > maxSyncInterval {
		return 0, fmt.Errorf("must be between %s and %s", minSyncInterval, maxSyncInterval)
	}
	return d, nil
}

// All returns every known setting.
func (s *Service) All(ctx context.Context) (map[string]Entry, error) {
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("settings: list: %w", err)
	}
	stored := make(map[string]string, len(rows))
	for _, r := range rows {
		var v string
		if json.Unmarshal([]byte(r.Value), &v) == nil {
			stored[r.Key] = v
		}
	}
	out := make(map[string]Entry, len(registry))
	for _, d := range registry {
		out[d.key] = s.entry(d, stored[d.key], storedOK(stored, d.key))
	}
	return out, nil
}

func storedOK(m map[string]string, k string) bool { _, ok := m[k]; return ok }

func (s *Service) entry(d def, dbValue string, hasDB bool) Entry {
	value, source := d.def, SourceDefault
	switch {
	case s.env[d.key] != "":
		value, source = s.env[d.key], SourceEnv
	case d.editable && hasDB:
		value, source = dbValue, SourceDB
	}
	e := Entry{Locked: source == SourceEnv || !d.editable, Source: source}
	switch {
	case d.kind == kindSecret:
		e.Value = map[string]bool{"set": source == SourceEnv}
	case value == "":
		e.Value = nil
	default:
		e.Value = value
	}
	return e
}

// Duration returns the effective value of a duration setting.
func (s *Service) Duration(ctx context.Context, key string) (time.Duration, error) {
	d, ok := lookup(key)
	if !ok || d.kind != kindDuration {
		return 0, fmt.Errorf("settings: %q is not a duration setting", key)
	}
	raw := d.def
	if v := s.env[key]; v != "" {
		raw = v
	} else if stored, err := s.q.GetSetting(ctx, key); err == nil {
		var v string
		if json.Unmarshal([]byte(stored), &v) == nil {
			raw = v
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("settings: get %s: %w", key, err)
	}
	dur, err := parseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("settings: %s: %w", key, err)
	}
	return dur, nil
}

type change struct {
	key    string
	value  string
	remove bool
}

// Patch applies changes to editable, unlocked keys. A null value resets the
// key to its default. All changes are validated first and written in one
// transaction. It returns the full, updated settings.
func (s *Service) Patch(ctx context.Context, in map[string]json.RawMessage) (map[string]Entry, error) {
	var changes []change
	for key, raw := range in {
		d, ok := lookup(key)
		if !ok {
			return nil, &auth.ValidationError{Field: key, Code: "unknown_setting", Message: "Unknown setting."}
		}
		if !d.editable || s.env[key] != "" {
			return nil, apierr.Conflict("setting_locked", "This setting is controlled by the server configuration.")
		}
		if string(raw) == "null" {
			changes = append(changes, change{key: key, remove: true})
			continue
		}
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, &auth.ValidationError{Field: key, Code: "setting_invalid", Message: "Value must be a string."}
		}
		v = strings.TrimSpace(v)
		if d.kind == kindDuration {
			if _, err := parseDuration(v); err != nil {
				return nil, &auth.ValidationError{Field: key, Code: "setting_invalid", Message: "Invalid duration: " + err.Error() + "."}
			}
		}
		changes = append(changes, change{key: key, value: v})
	}
	if len(changes) > 0 {
		if err := s.apply(ctx, changes); err != nil {
			return nil, err
		}
	}
	return s.All(ctx)
}

func (s *Service) apply(ctx context.Context, changes []change) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("settings: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := s.q.WithTx(tx)
	for _, c := range changes {
		if c.remove {
			err = q.DeleteSetting(ctx, c.key)
		} else {
			var raw []byte
			if raw, err = json.Marshal(c.value); err == nil {
				err = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: c.key, Value: string(raw), UpdatedAt: s.now().Unix()})
			}
		}
		if err != nil {
			return fmt.Errorf("settings: write %s: %w", c.key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("settings: commit: %w", err)
	}
	return nil
}
