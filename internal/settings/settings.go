// SPDX-License-Identifier: AGPL-3.0-or-later

// Package settings implements the admin-panel runtime settings (D20). A small
// typed registry defines the known keys. The effective value follows the
// precedence environment > config file > admin panel (database) > default; a
// value set by the environment or the file is locked in the panel. Secrets are
// environment-only and are reported as {"set": bool}, never as values.
//
// The package is the single runtime source for keys internal/config owns: the
// configuration loader hands its values over through Options.Fixed instead of
// this package reading the environment itself. Readers such as the sync engine
// ask Duration for the effective value on use, so an admin-panel change takes
// effect without a restart.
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
	"github.com/GokhanOfficial/GeekGameLibrary/internal/config"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

// Value sources, highest precedence first.
const (
	SourceEnv     = "env"
	SourceFile    = "file"
	SourceDB      = "db"
	SourceDefault = "default"
)

// Setting keys.
const (
	KeyGiveawaySources   = "giveaway.sources"
	KeySyncInterval      = "sync.interval"
	KeySteamAPIKey       = "steam.api_key" //nolint:gosec // G101: a key name, not a credential
	KeyIGDBClientID      = "igdb.client_id"
	KeyIGDBClientSecret  = "igdb.client_secret"  //nolint:gosec // G101: a key name, not a credential
	KeySteamGridDBAPIKey = "steamgriddb.api_key" //nolint:gosec // G101: a key name, not a credential
	KeyITADAPIKey        = "itad.api_key"        //nolint:gosec // G101: a key name, not a credential
)

type kind int

const (
	kindDuration kind = iota
	kindString
	kindSecret
)

type def struct {
	key      string
	kind     kind
	env      string
	def      string // default for editable keys
	editable bool   // false: environment-only and locked
}

var registry = []def{
	// internal/config owns the sync interval (GGL_SYNC_INTERVAL and the
	// sync_interval file key); its value arrives through Options.Fixed, so
	// this entry has no environment name of its own.
	{key: KeySyncInterval, kind: kindDuration, def: "12h", editable: true},
	{key: KeySteamAPIKey, kind: kindSecret, env: config.EnvSteamAPIKey},
	{key: KeyIGDBClientID, kind: kindString, env: "GGL_IGDB_CLIENT_ID"},
	{key: KeyIGDBClientSecret, kind: kindSecret, env: "GGL_IGDB_CLIENT_SECRET"},
	{key: KeySteamGridDBAPIKey, kind: kindSecret, env: config.EnvSteamGridDBAPIKey},
	{key: KeyITADAPIKey, kind: kindSecret, env: config.EnvITADAPIKey},
	{key: KeyGiveawaySources, kind: kindString, def: "epic,amazon_luna"},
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
	db    *sql.DB
	q     *sqlc.Queries
	fixed map[string]Fixed // key -> value fixed by the environment or the file
	now   func() time.Time
}

// Fixed is a value internal/config took from the environment or the config
// file. It wins over the admin panel and is reported as locked.
type Fixed struct {
	// Value is the value as the operator wrote it.
	Value string
	// Source is SourceEnv, SourceFile or SourceDefault for read-only defaults.
	Source string
}

// Options configures New.
type Options struct {
	// Getenv reads the environment variables of keys internal/config does not
	// own (the IGDB credentials and the Steam API key). It is os.Getenv in
	// production.
	Getenv func(string) string
	// Fixed carries the values internal/config took from the environment or
	// the config file, keyed by setting key. Every key present is locked.
	Fixed map[string]Fixed
	// Now is a test hook; it defaults to time.Now.
	Now func() time.Time
}

// New returns a Service. An invalid value is an error so the server fails fast
// at startup.
func New(db *sql.DB, o Options) (*Service, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	s := &Service{db: db, q: sqlc.New(db), fixed: map[string]Fixed{}, now: o.Now}
	for key, f := range o.Fixed {
		d, ok := lookup(key)
		if !ok {
			return nil, fmt.Errorf("settings: %q is not a known setting", key)
		}
		if f.Source != SourceEnv && f.Source != SourceFile && (f.Source != SourceDefault || d.editable) {
			return nil, fmt.Errorf("settings: %s: unknown source %q", key, f.Source)
		}
		if err := validateValue(d, f.Value); err != nil {
			return nil, fmt.Errorf("settings: %s from %s: %w", key, f.Source, err)
		}
		s.fixed[key] = f
	}
	for _, d := range registry {
		if _, ok := s.fixed[d.key]; ok || d.env == "" {
			continue
		}
		v := strings.TrimSpace(o.Getenv(d.env))
		if v == "" {
			continue
		}
		if err := validateValue(d, v); err != nil {
			return nil, fmt.Errorf("%s: %w", d.env, err)
		}
		s.fixed[d.key] = Fixed{Value: v, Source: SourceEnv}
	}
	return s, nil
}

// validateValue rejects a value that does not fit the setting's kind.
func validateValue(d def, v string) error {
	if d.kind != kindDuration {
		return nil
	}
	_, err := parseDuration(v)
	return err
}

// parseDuration parses a duration within the range shared with internal/config.
func parseDuration(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, errors.New("not a duration such as 6h or 90m")
	}
	if d < config.MinSyncInterval || d > config.MaxSyncInterval {
		return 0, fmt.Errorf("must be between %s and %s", config.MinSyncInterval, config.MaxSyncInterval)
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
	if f, fixed := s.fixed[d.key]; fixed {
		value, source = f.Value, f.Source
	} else if d.editable && hasDB {
		value, source = dbValue, SourceDB
	}
	e := Entry{Locked: source == SourceEnv || source == SourceFile || !d.editable, Source: source}
	switch {
	case d.kind == kindSecret:
		e.Value = map[string]bool{"set": source == SourceEnv}
	case d.key == KeyGiveawaySources:
		e.Value = value
	case value == "":
		e.Value = nil
	default:
		e.Value = value
	}
	return e
}

// Duration returns the effective value of a duration setting. It is meant to
// be called at use, so a panel change applies to the next run without a
// restart.
func (s *Service) Duration(ctx context.Context, key string) (time.Duration, error) {
	d, ok := lookup(key)
	if !ok || d.kind != kindDuration {
		return 0, fmt.Errorf("settings: %q is not a duration setting", key)
	}
	raw := d.def
	if f, fixed := s.fixed[key]; fixed && f.Value != "" {
		raw = f.Value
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
		if _, fixed := s.fixed[key]; fixed || !d.editable {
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
