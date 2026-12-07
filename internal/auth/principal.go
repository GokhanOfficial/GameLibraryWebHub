// SPDX-License-Identifier: AGPL-3.0-or-later

// Package auth implements password hashing, server-side sessions, CSRF
// protection, login rate limiting and the account operations built on them
// (first-run setup, login, password change, profile updates).
//
// Request flow: Sessions.Middleware runs on every API request. It rejects
// cross-origin unsafe requests, resolves the ggl_session cookie to a
// Principal stored in the request context, and requires a valid X-CSRF-Token
// on unsafe methods when a session is present. RequireUser and RequireAdmin
// then gate individual handlers; handlers read the caller with PrincipalFrom.
package auth

import (
	"context"
	"net/http"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/httpjson"
)

// Instance roles.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// Principal is the authenticated caller of a request.
type Principal struct {
	UserID    int64
	Role      string
	SessionID int64
}

// IsAdmin reports whether the caller has the instance admin role.
func (p Principal) IsAdmin() bool { return p.Role == RoleAdmin }

type ctxKey struct{}

type ctxValue struct {
	p    Principal
	csrf string
}

// PrincipalFrom returns the authenticated caller, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	v, ok := ctx.Value(ctxKey{}).(ctxValue)
	return v.p, ok
}

// CSRFTokenFrom returns the CSRF token bound to the request's session, or "".
func CSRFTokenFrom(ctx context.Context) string {
	v, _ := ctx.Value(ctxKey{}).(ctxValue)
	return v.csrf
}

// ContextWithPrincipal returns ctx carrying p. Production code gets the
// principal from Sessions.Middleware; this exists for handler tests.
func ContextWithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, ctxValue{p: p})
}

func withSession(ctx context.Context, p Principal, csrf string) context.Context {
	return context.WithValue(ctx, ctxKey{}, ctxValue{p: p, csrf: csrf})
}

// RequireUser rejects requests without a valid session with 401.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PrincipalFrom(r.Context()); !ok {
			httpjson.Error(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin rejects anonymous requests with 401 and non-admins with 403.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFrom(r.Context())
		if !ok {
			httpjson.Error(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		if !p.IsAdmin() {
			httpjson.Error(w, http.StatusForbidden, "forbidden", "You do not have permission to do this.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
