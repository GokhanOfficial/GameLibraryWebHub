// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

// authAPI holds the account endpoints. Logic lives in auth.Service and
// auth.Sessions; handlers only translate HTTP to calls and errors to the API
// error shape.
type authAPI struct {
	svc      *auth.Service
	sessions *auth.Sessions
	clientIP *auth.ClientIP
	secure   bool
	log      *slog.Logger
}

func (a *authAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/status", a.setupStatus)
	mux.HandleFunc("POST /api/v1/setup", a.setup)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.Handle("GET /api/v1/auth/me", auth.RequireUser(http.HandlerFunc(a.me)))
	mux.Handle("POST /api/v1/auth/password", auth.RequireUser(http.HandlerFunc(a.changePassword)))
	mux.Handle("GET /api/v1/auth/sessions", auth.RequireUser(http.HandlerFunc(a.listSessions)))
	mux.Handle("DELETE /api/v1/auth/sessions/{id}", auth.RequireUser(http.HandlerFunc(a.deleteSession)))
	mux.Handle("PATCH /api/v1/me", auth.RequireUser(http.HandlerFunc(a.patchMe)))
}

// userJSON is the public view of a user (docs/api.md `User`). It never
// includes the password hash.
type userJSON struct {
	ID             int64   `json:"id"`
	Username       string  `json:"username"`
	DisplayName    string  `json:"displayName"`
	Role           string  `json:"role"`
	Locale         *string `json:"locale"`
	Theme          string  `json:"theme"`
	AvatarHue      int64   `json:"avatarHue"`
	DefaultGroupID *int64  `json:"defaultGroupId"`
}

func toUserJSON(u sqlc.User) userJSON {
	out := userJSON{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
		Theme: u.Theme, AvatarHue: u.AvatarHue,
	}
	if u.Locale.Valid {
		out.Locale = &u.Locale.String
	}
	if u.DefaultGroupID.Valid {
		out.DefaultGroupID = &u.DefaultGroupID.Int64
	}
	return out
}

type sessionResponse struct {
	User      userJSON `json:"user"`
	CSRFToken string   `json:"csrfToken"`
}

func (a *authAPI) setupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := a.svc.NeedsSetup(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"needsSetup": needs})
}

func (a *authAPI) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := a.svc.Setup(r.Context(), auth.SetupInput{Username: in.Username, DisplayName: in.DisplayName, Password: in.Password})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.startSession(w, r, u, http.StatusCreated)
}

func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := a.svc.Login(r.Context(), a.clientIP.Resolve(r), in.Username, in.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Replace any session the browser already had.
	if err := a.sessions.Destroy(r.Context(), w, r); err != nil {
		a.fail(w, r, err)
		return
	}
	a.startSession(w, r, u, http.StatusOK)
}

func (a *authAPI) startSession(w http.ResponseWriter, r *http.Request, u sqlc.User, status int) {
	created, err := a.sessions.Create(r.Context(), w, r, u.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, status, sessionResponse{User: toUserJSON(u), CSRFToken: created.CSRFToken})
}

func (a *authAPI) logout(w http.ResponseWriter, r *http.Request) {
	if err := a.sessions.Destroy(r.Context(), w, r); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) me(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	u, err := a.svc.User(r.Context(), p.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, sessionResponse{User: toUserJSON(u), CSRFToken: auth.CSRFTokenFrom(r.Context())})
}

func (a *authAPI) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	err := a.svc.ChangePassword(r.Context(), p, in.CurrentPassword, in.NewPassword)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		// Not 401: the session is fine, only the confirmation was wrong.
		WriteError(w, http.StatusBadRequest, "current_password_invalid", "The current password is incorrect.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) listSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	list, err := a.sessions.List(r.Context(), p.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	type sessionJSON struct {
		ID         int64     `json:"id"`
		CreatedAt  time.Time `json:"createdAt"`
		LastSeenAt time.Time `json:"lastSeenAt"`
		ExpiresAt  time.Time `json:"expiresAt"`
		UserAgent  string    `json:"userAgent"`
		Current    bool      `json:"current"`
	}
	out := make([]sessionJSON, 0, len(list))
	for _, s := range list {
		out = append(out, sessionJSON{
			ID: s.ID, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt,
			UserAgent: s.UserAgent, Current: s.ID == p.SessionID,
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (a *authAPI) deleteSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		WriteError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := a.sessions.RevokeForUser(r.Context(), p.UserID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	if id == p.SessionID {
		auth.ClearCookies(w, a.secure)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) patchMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName *string         `json:"displayName"`
		Locale      json.RawMessage `json:"locale"` // absent, null or a string
		Theme       *string         `json:"theme"`
		AvatarHue   *int64          `json:"avatarHue"`
	}
	if !decode(w, r, &in) {
		return
	}
	up := auth.ProfileUpdate{DisplayName: in.DisplayName, Theme: in.Theme, AvatarHue: in.AvatarHue}
	if in.Locale != nil {
		up.LocaleSet = true
		if string(in.Locale) != "null" {
			var loc string
			if err := json.Unmarshal(in.Locale, &loc); err != nil {
				WriteError(w, http.StatusBadRequest, "locale_invalid", "Locale must be one of: en, tr.")
				return
			}
			up.Locale = &loc
		}
	}
	p, _ := auth.PrincipalFrom(r.Context())
	u, err := a.svc.UpdateProfile(r.Context(), p.UserID, up)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"user": toUserJSON(u)})
}

// fail maps service errors to responses. Unknown errors are logged and
// reported as a generic 500 without detail.
func (a *authAPI) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		ve *auth.ValidationError
		rl *auth.RateLimitedError
	)
	switch {
	case errors.As(err, &ve):
		WriteError(w, http.StatusBadRequest, ve.Code, ve.Message)
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again later.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong username or password.")
	case errors.Is(err, auth.ErrAlreadySetUp):
		WriteError(w, http.StatusConflict, "already_set_up", "This instance is already set up.")
	case errors.Is(err, auth.ErrUsernameTaken):
		WriteError(w, http.StatusConflict, "username_taken", "That username is already taken.")
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "The requested resource was not found.")
	default:
		a.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "err", err)
		WriteError(w, http.StatusInternalServerError, "internal", "Internal server error.")
	}
}
