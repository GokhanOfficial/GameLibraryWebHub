// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"strings"
	"testing"
)

func TestLoadOIDCDisabledByDefault(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{}), Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OIDC.Enabled {
		t.Fatal("OIDC should be disabled by default")
	}
}

func TestLoadOIDCEnabled(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{
		EnvBaseURL:               "https://games.example.com",
		EnvOIDCIssuer:            "https://auth.example.com",
		EnvOIDCClientID:          "client-123",
		EnvOIDCClientSecret:      "secret-xyz",
		EnvOIDCProviderName:      "Casdoor",
		EnvOIDCScopes:            "profile, email",
		EnvOIDCAutoRegister:      "true",
		EnvOIDCDisableLocalLogin: "true",
	}), Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.OIDC.Enabled {
		t.Fatal("OIDC should be enabled")
	}
	if cfg.OIDC.ProviderName != "Casdoor" {
		t.Fatalf("ProviderName = %q", cfg.OIDC.ProviderName)
	}
	if len(cfg.OIDC.Scopes) != 3 || cfg.OIDC.Scopes[0] != "openid" {
		t.Fatalf("Scopes = %v, want openid prepended", cfg.OIDC.Scopes)
	}
	if !cfg.OIDC.AutoRegister || !cfg.OIDC.DisableLocalLogin {
		t.Fatalf("AutoRegister=%t DisableLocalLogin=%t", cfg.OIDC.AutoRegister, cfg.OIDC.DisableLocalLogin)
	}
	if strings.Contains(cfg.String(), "secret-xyz") {
		t.Fatal("Config.String() leaked OIDC client secret")
	}
}

func TestLoadOIDCValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "missing secret",
			env: map[string]string{
				EnvBaseURL:      "https://games.example.com",
				EnvOIDCIssuer:   "https://auth.example.com",
				EnvOIDCClientID: "cid",
			},
		},
		{
			name: "missing base url",
			env: map[string]string{
				EnvOIDCIssuer:       "https://auth.example.com",
				EnvOIDCClientID:     "cid",
				EnvOIDCClientSecret: "sec",
			},
		},
		{
			name: "invalid issuer",
			env: map[string]string{
				EnvBaseURL:          "https://games.example.com",
				EnvOIDCIssuer:       "not-a-url",
				EnvOIDCClientID:     "cid",
				EnvOIDCClientSecret: "sec",
			},
		},
		{
			name: "disable local without oidc",
			env: map[string]string{
				EnvOIDCDisableLocalLogin: "true",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(envMap(tc.env), Options{}); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}
