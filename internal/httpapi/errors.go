// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
)

// failRequest maps a service error to the API error shape. Unknown errors are
// logged and reported as a generic 500 without detail.
func failRequest(log *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	var (
		ve *auth.ValidationError
		rl *auth.RateLimitedError
		ae *apierr.Error
	)
	switch {
	case errors.As(err, &ve):
		WriteError(w, http.StatusBadRequest, ve.Code, ve.Message)
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again later.")
	case errors.As(err, &ae):
		WriteError(w, statusOf(ae.Kind), ae.Code, ae.Message)
	case errors.Is(err, auth.ErrHasherBusy):
		w.Header().Set("Retry-After", "3")
		WriteError(w, http.StatusServiceUnavailable, "server_busy", "The server is busy. Try again in a moment.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong username or password.")
	case errors.Is(err, auth.ErrPasswordNotSet):
		WriteError(w, http.StatusBadRequest, "password_not_set", "This account signs in with SSO and has no local password.")
	case errors.Is(err, auth.ErrSetupTokenInvalid):
		WriteError(w, http.StatusForbidden, "setup_token_invalid", "The setup token is missing or wrong.")
	case errors.Is(err, auth.ErrAlreadySetUp):
		WriteError(w, http.StatusConflict, "already_set_up", "This instance is already set up.")
	case errors.Is(err, auth.ErrUsernameTaken):
		WriteError(w, http.StatusConflict, "username_taken", "That username is already taken.")
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
	default:
		log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "err", err)
		WriteError(w, http.StatusInternalServerError, "internal", "Internal server error.")
	}
}

func statusOf(k apierr.Kind) int {
	switch k {
	case apierr.KindNotFound:
		return http.StatusNotFound
	case apierr.KindForbidden:
		return http.StatusForbidden
	case apierr.KindConflict:
		return http.StatusConflict
	case apierr.KindInvalid:
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// pathID parses a positive numeric path value. A bad id is a 404, the same as
// a missing resource.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		WriteError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return 0, false
	}
	return id, true
}
