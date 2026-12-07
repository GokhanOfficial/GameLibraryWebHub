// SPDX-License-Identifier: AGPL-3.0-or-later

package stores

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// ErrRedirectRefused is returned when an upstream redirect would leave the
// origin (scheme, host, port) of the request that was just made.
var ErrRedirectRefused = errors.New("stores: redirect to another origin refused")

// maxRedirects bounds a redirect chain, like net/http's default.
const maxRedirects = 10

// RefuseCrossOriginRedirect is an http.Client CheckRedirect policy. Go strips
// the Authorization header when a redirect crosses hosts but forwards custom
// headers (x-webapi-key, x-amzn-token) untouched, so a connector that sends
// a secret in a custom header must never follow a redirect to another origin.
// A scheme downgrade or a port change counts as another origin.
func RefuseCrossOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stores: too many redirects")
	}
	if len(via) > 0 && !sameOrigin(via[len(via)-1].URL, req.URL) {
		return ErrRedirectRefused
	}
	return nil
}

func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		port(a) == port(b)
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// ProtectClient returns a copy of c (a fresh client when c is nil) whose
// redirect policy additionally refuses cross-origin redirects. A CheckRedirect
// already set on c still runs first. Every connector passes its HTTP client
// through this, including clients injected by tests.
func ProtectClient(c *http.Client) *http.Client {
	var out http.Client
	if c != nil {
		out = *c
	}
	inner := out.CheckRedirect
	out.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if inner != nil {
			if err := inner(req, via); err != nil {
				return err
			}
		}
		return RefuseCrossOriginRedirect(req, via)
	}
	return &out
}
