// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP resolves the client address of a request. Forwarding headers are
// honored only when the direct peer is a configured trusted proxy
// (GGL_TRUSTED_PROXIES); otherwise they are ignored because anyone can send
// them. Operators must list only proxies that overwrite these headers.
//
// CF-Connecting-IP is honored only when the operator opted in
// (GGL_TRUST_CF_CONNECTING_IP) and the peer is a trusted proxy: a proxy that
// is not Cloudflare would pass a client-supplied value through untouched.
type ClientIP struct {
	trusted []netip.Prefix
	trustCF bool
}

// NewClientIP returns a resolver trusting the given proxy prefixes. trustCF
// additionally honors CF-Connecting-IP from those proxies.
func NewClientIP(trusted []netip.Prefix, trustCF bool) *ClientIP {
	return &ClientIP{trusted: trusted, trustCF: trustCF}
}

// Resolve returns the client IP as a string. Behind trusted proxies it uses
// CF-Connecting-IP when opted in and valid, otherwise the right-most
// X-Forwarded-For entry that is not itself a trusted proxy.
func (c *ClientIP) Resolve(r *http.Request) string {
	peer, ok := parseHostPort(r.RemoteAddr)
	if !ok {
		return r.RemoteAddr
	}
	if !c.isTrusted(peer) {
		return peer.String()
	}
	if c.trustCF {
		if cf, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); err == nil {
			return cf.Unmap().String()
		}
	}
	var hops []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break // malformed chain: stop at the last address we could trust
		}
		client = a.Unmap()
		if !c.isTrusted(client) {
			break
		}
	}
	return client.String()
}

func (c *ClientIP) isTrusted(a netip.Addr) bool {
	for _, p := range c.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func parseHostPort(s string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(s)
	if err != nil {
		host = s
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}
