// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIGDBCredentials(t *testing.T) {
	cfg, err := Load(env(nil), Options{})
	if err != nil || cfg.IGDBClientID != "" || cfg.IGDBClientSecret != "" {
		t.Fatalf("defaults: %v %q %q", err, cfg.IGDBClientID, cfg.IGDBClientSecret)
	}
	cfg, err = Load(env(map[string]string{EnvIGDBClientID: " id-123 ", EnvIGDBClientSecret: " secret-456\n"}), Options{})
	if err != nil || cfg.IGDBClientID != "id-123" || cfg.IGDBClientSecret != "secret-456" {
		t.Fatalf("env: %v %q %q", err, cfg.IGDBClientID, cfg.IGDBClientSecret)
	}
	if s := cfg.String(); strings.Contains(s, "secret-456") || strings.Contains(s, "id-123") {
		t.Errorf("String leaks IGDB credentials: %s", s)
	}
}

func TestSyncIntervalAndSteamKey(t *testing.T) {
	cfg, err := Load(env(nil), Options{})
	if err != nil || cfg.SyncInterval != 12*time.Hour || cfg.SteamAPIKey != "" {
		t.Fatalf("defaults: %v %v %q", err, cfg.SyncInterval, cfg.SteamAPIKey)
	}
	cfg, err = Load(env(map[string]string{EnvSyncInterval: "90m", EnvSteamAPIKey: " 0123456789ABCDEF0123456789ABCDEF "}), Options{})
	if err != nil || cfg.SyncInterval != 90*time.Minute || cfg.SteamAPIKey != "0123456789ABCDEF0123456789ABCDEF" {
		t.Fatalf("env: %v %v %q", err, cfg.SyncInterval, cfg.SteamAPIKey)
	}
	if cfg.Source(SettingSyncInterval) != SourceEnv {
		t.Error("sync interval source")
	}
	if strings.Contains(cfg.String(), cfg.SteamAPIKey) {
		t.Error("String leaks the Steam API key")
	}
	if raw, src, ok := cfg.SyncIntervalOverride(); !ok || raw != "90m" || src != SourceEnv {
		t.Errorf("override = %q %q %v, want the environment value", raw, src, ok)
	}
	for _, bad := range []string{"soon", "1s", "4m", "10m", "14m", "721h", "9999h", "-1h"} {
		if _, err := Load(env(map[string]string{EnvSyncInterval: bad}), Options{}); err == nil {
			t.Errorf("%s=%q should fail", EnvSyncInterval, bad)
		}
	}
	for _, ok := range []string{"15m", "720h"} {
		if _, err := Load(env(map[string]string{EnvSyncInterval: ok}), Options{}); err != nil {
			t.Errorf("%s=%q should be accepted: %v", EnvSyncInterval, ok, err)
		}
	}

	path := filepath.Join(t.TempDir(), "ggl.yaml")
	if err := os.WriteFile(path, []byte("sync_interval: 6h\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(env(map[string]string{EnvConfig: path}), Options{})
	if err != nil || cfg.SyncInterval != 6*time.Hour || cfg.Source(SettingSyncInterval) != SourceFile {
		t.Fatalf("file: %v %v", err, cfg.SyncInterval)
	}
	if raw, src, ok := cfg.SyncIntervalOverride(); !ok || raw != "6h" || src != SourceFile {
		t.Errorf("override = %q %q %v, want the file value", raw, src, ok)
	}

	// The environment wins over the file.
	cfg, err = Load(env(map[string]string{EnvConfig: path, EnvSyncInterval: "9h"}), Options{})
	if err != nil || cfg.SyncInterval != 9*time.Hour || cfg.Source(SettingSyncInterval) != SourceEnv {
		t.Fatalf("env over file: %v %v %v", err, cfg.SyncInterval, cfg.Source(SettingSyncInterval))
	}

	// Neither set it: the panel value decides, so there is no override.
	cfg, err = Load(env(nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if raw, src, ok := cfg.SyncIntervalOverride(); ok {
		t.Errorf("override = %q %q, want none", raw, src)
	}
}
