// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		cf      string
		trustCF bool
		want    string
	}{
		{"no proxy config ignores XFF", nil, "203.0.113.5:4000", []string{"1.2.3.4"}, "5.6.7.8", false, "203.0.113.5"},
		{"untrusted peer ignores XFF", trusted, "203.0.113.5:4000", []string{"1.2.3.4"}, "", false, "203.0.113.5"},
		{"trusted peer uses XFF", trusted, "10.0.0.2:4000", []string{"198.51.100.9"}, "", false, "198.51.100.9"},
		{"spoofed left entries ignored", trusted, "10.0.0.2:4000", []string{"6.6.6.6, 198.51.100.9"}, "", false, "198.51.100.9"},
		{"skips trusted hops", trusted, "10.0.0.2:4000", []string{"198.51.100.9", "10.1.1.1"}, "", false, "198.51.100.9"},
		{"CF header ignored unless opted in", trusted, "10.0.0.2:4000", []string{"198.51.100.9"}, "192.0.2.44", false, "198.51.100.9"},
		{"CF header ignored without XFF unless opted in", trusted, "10.0.0.2:4000", nil, "192.0.2.44", false, "10.0.0.2"},
		{"trusted peer uses CF header when opted in", trusted, "10.0.0.2:4000", []string{"10.9.9.9"}, "192.0.2.44", true, "192.0.2.44"},
		{"opted-in CF header from untrusted peer ignored", trusted, "203.0.113.5:4000", nil, "192.0.2.44", true, "203.0.113.5"},
		{"opted in without trusted proxies still ignores CF", nil, "203.0.113.5:4000", nil, "192.0.2.44", true, "203.0.113.5"},
		{"invalid CF header falls back", trusted, "10.0.0.2:4000", []string{"198.51.100.9"}, "garbage", true, "198.51.100.9"},
		{"trusted peer without headers", trusted, "10.0.0.2:4000", nil, "", false, "10.0.0.2"},
		{"garbage XFF stops at proxy", trusted, "10.0.0.2:4000", []string{"nonsense"}, "", false, "10.0.0.2"},
		{"ipv6 peer", nil, "[2001:db8::1]:4000", nil, "", false, "2001:db8::1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", nil)
			r.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if tc.cf != "" {
				r.Header.Set("CF-Connecting-IP", tc.cf)
			}
			if got := NewClientIP(tc.trusted, tc.trustCF).Resolve(r); got != tc.want {
				t.Fatalf("Resolve = %q, want %q", got, tc.want)
			}
		})
	}
}
