// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestHealthURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"[::]:9000":      "http://127.0.0.1:9000/healthz",
		"127.0.0.1:7000": "http://127.0.0.1:7000/healthz",
	}
	for in, want := range cases {
		got, err := healthURL(in)
		if err != nil || got != want {
			t.Errorf("healthURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := healthURL("nonsense"); err == nil {
		t.Error("expected error for invalid address")
	}
}

func TestServeRefusesBadMasterKey(t *testing.T) {
	const secret = "c2VjcmV0LXZhbHVlLXRoYXQtaXMtdG9vLXNob3J0"
	for name, key := range map[string]string{"missing": "", "bad": secret} {
		t.Run(name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			env := func(k string) string {
				if k == "GGL_MASTER_KEY" {
					return key
				}
				return ""
			}
			if code := run(nil, env, &out, &errOut); code == 0 {
				t.Fatal("expected non-zero exit")
			}
			if !strings.Contains(errOut.String(), "GGL_MASTER_KEY") {
				t.Fatalf("message should name the variable: %q", errOut.String())
			}
			if strings.Contains(errOut.String(), secret) {
				t.Fatal("message leaks the key")
			}
		})
	}
}

func TestUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"bogus"}, func(string) string { return "" }, &out, &errOut); code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
}
