// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
	for _, bad := range []string{"soon", "1s", "4m", "9999h", "-1h"} {
		if _, err := Load(env(map[string]string{EnvSyncInterval: bad}), Options{}); err == nil {
			t.Errorf("%s=%q should fail", EnvSyncInterval, bad)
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
}
