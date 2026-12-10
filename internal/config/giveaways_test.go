// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGiveawaySourcesConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("giveaway_sources: epic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, env, want string
		source                Source
	}{
		{"default", "", "", "itad,epic,amazon_luna", SourceDefault},
		{"file", file, "", "epic", SourceFile},
		{"env", file, "amazon_luna, itad, itad", "amazon_luna,itad", SourceEnv},
		{"unknown", "", "bogus", "", SourceEnv},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(func(key string) string {
				return map[string]string{EnvConfig: tc.path, "GGL_GIVEAWAY_SOURCES": tc.env}[key]
			}, Options{})
			if tc.name == "unknown" {
				if err == nil || !strings.Contains(err.Error(), "bogus") {
					t.Fatalf("expected unknown source error, got %v", err)
				}
				return
			}
			if err != nil || strings.Join(cfg.GiveawaySources, ",") != tc.want || cfg.Source("giveaway_sources") != tc.source {
				t.Fatalf("sources = %v, source = %s, error = %v", cfg.GiveawaySources, cfg.Source("giveaway_sources"), err)
			}
		})
	}
}
