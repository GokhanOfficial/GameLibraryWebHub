// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/oidc"
)

// authAPI holds the account endpoints. Logic lives in auth.Service and
// auth.Sessions; handlers only translate HTTP to calls and errors to the API
// error shape.
type authAPI struct {
	svc      *auth.Service
	sessions *auth.Sessions
	clientIP *auth.ClientIP
	oidc     *oidc.Service // nil when OIDC is disabled
	secure   bool
	log      *slog.Logger
}

func (a *authAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/status", a.setupStatus)
	mux.HandleFunc("POST /api/v1/setup", a.setup)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/auth/oidc/login", a.oidcLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", a.oidcCallback)
	mux.HandleFunc("GET /api/v1/auth/oidc/pending", a.oidcPendingSetup)
	mux.HandleFunc("POST /api/v1/auth/oidc/complete-setup", a.oidcCompleteSetup)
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
	HasPassword    bool    `json:"hasPassword"`
	HideObscure    bool    `json:"hideObscure"`
}

func toUserJSON(u sqlc.User) userJSON {
	out := userJSON{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
		Theme: u.Theme, AvatarHue: u.AvatarHue, HasPassword: u.PasswordHash != "",
		HideObscure: u.HideObscure != 0,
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

type oidcStatusJSON struct {
	Enabled           bool   `json:"enabled"`
	ProviderName      string `json:"providerName"`
	DisableLocalLogin bool   `json:"disableLocalLogin"`
}

func (a *authAPI) setupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := a.svc.NeedsSetup(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var oidcStatus oidcStatusJSON
	if a.oidc != nil {
		oidcStatus = oidcStatusJSON{
			Enabled:           true,
			ProviderName:      a.oidc.ProviderName(),
			DisableLocalLogin: a.oidc.DisableLocalLogin(),
		}
	}
	// The token is only worth asking for while setup is still open.
	WriteJSON(w, http.StatusOK, map[string]any{
		"needsSetup":         needs,
		"setupTokenRequired": needs && a.svc.SetupTokenRequired(),
		"oidc":               oidcStatus,
	})
}

func (a *authAPI) setup(w http.ResponseWriter, r *http.Request) {
	if a.oidc != nil && a.oidc.DisableLocalLogin() {
		WriteError(w, http.StatusForbidden, "local_login_disabled", "Local sign-in is disabled on this instance.")
		return
	}
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		SetupToken  string `json:"setupToken"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := a.svc.Setup(r.Context(), auth.SetupInput{
		Username: in.Username, DisplayName: in.DisplayName, Password: in.Password,
		Token: in.SetupToken, IP: a.clientIP.Resolve(r),
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.startSession(w, r, u, http.StatusCreated)
}

func (a *authAPI) login(w http.ResponseWriter, r *http.Request) {
	if a.oidc != nil && a.oidc.DisableLocalLogin() {
		WriteError(w, http.StatusForbidden, "local_login_disabled", "Local sign-in is disabled on this instance.")
		return
	}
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
		// DefaultGroupID: absent, null (clear) or a group id I belong to.
		DefaultGroupID json.RawMessage `json:"defaultGroupId"`
		HideObscure    *bool           `json:"hideObscure"`
	}
	if !decode(w, r, &in) {
		return
	}
	up := auth.ProfileUpdate{DisplayName: in.DisplayName, Theme: in.Theme, AvatarHue: in.AvatarHue, HideObscure: in.HideObscure}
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
	if in.DefaultGroupID != nil {
		up.DefaultGroupSet = true
		if string(in.DefaultGroupID) != "null" {
			var gid int64
			if err := json.Unmarshal(in.DefaultGroupID, &gid); err != nil {
				WriteError(w, http.StatusBadRequest, "default_group_invalid", "Choose a group you belong to.")
				return
			}
			up.DefaultGroupID = &gid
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

func (a *authAPI) fail(w http.ResponseWriter, r *http.Request, err error) {
	failRequest(a.log, w, r, err)
}
