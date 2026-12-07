// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"errors"
	"net/http"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/oidc"
)

const (
	oidcFlowCookie       = "ggl_oidc"
	hostOIDCFlowCookie   = "__Host-" + oidcFlowCookie
	oidcSetupCookie      = "ggl_oidc_setup"
	hostOIDCSetupCookie  = "__Host-" + oidcSetupCookie
	oidcCookieMaxAgeSecs = 600
)

func oidcCookieNames(secure bool) (flow, setup string) {
	if secure {
		return hostOIDCFlowCookie, hostOIDCSetupCookie
	}
	return oidcFlowCookie, oidcSetupCookie
}

func (a *authAPI) setOIDCCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows GGL_BASE_URL
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   oidcCookieMaxAgeSecs,
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *authAPI) clearOIDCCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: expiring cookie; Secure follows GGL_BASE_URL
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *authAPI) oidcLogin(w http.ResponseWriter, r *http.Request) {
	if a.oidc == nil {
		apiNotFound(w, r)
		return
	}
	authURL, flowToken, err := a.oidc.BeginAuth(r.Context())
	if err != nil {
		a.log.WarnContext(r.Context(), "oidc begin auth failed", "err", err)
		a.redirectOIDCError(w, r, "provider_unavailable")
		return
	}
	flowName, _ := oidcCookieNames(a.secure)
	a.setOIDCCookie(w, flowName, flowToken)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (a *authAPI) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if a.oidc == nil {
		apiNotFound(w, r)
		return
	}
	flowName, setupName := oidcCookieNames(a.secure)
	a.clearOIDCCookie(w, flowName)

	q := r.URL.Query()
	if q.Get("error") != "" {
		a.redirectOIDCError(w, r, "provider_error")
		return
	}
	c, err := r.Cookie(flowName)
	if err != nil || c.Value == "" {
		a.redirectOIDCError(w, r, "callback_failed")
		return
	}

	identity, err := a.oidc.CompleteAuth(r.Context(), c.Value, q.Get("state"), q.Get("code"))
	if err != nil {
		a.log.WarnContext(r.Context(), "oidc callback failed", "err", err)
		a.redirectOIDCError(w, r, "callback_failed")
		return
	}

	res, err := a.svc.ResolveOrCreateOIDCUser(r.Context(), identity, a.oidc.AutoRegister())
	switch {
	case errors.Is(err, auth.ErrAccountDisabled):
		a.redirectOIDCError(w, r, "account_disabled")
		return
	case errors.Is(err, auth.ErrOIDCRegistrationDisabled):
		a.redirectOIDCError(w, r, "registration_disabled")
		return
	case err != nil:
		a.log.ErrorContext(r.Context(), "oidc resolve user failed", "err", err)
		a.redirectOIDCError(w, r, "callback_failed")
		return
	}

	if res.NeedsSetupToken {
		setupToken, err := a.oidc.SavePendingSetup(r.Context(), identity)
		if err != nil {
			a.log.ErrorContext(r.Context(), "oidc save pending setup failed", "err", err)
			a.redirectOIDCError(w, r, "callback_failed")
			return
		}
		a.setOIDCCookie(w, setupName, setupToken)
		http.Redirect(w, r, "/setup?oidc=1", http.StatusFound)
		return
	}

	if err := a.sessions.Destroy(r.Context(), w, r); err != nil {
		a.log.ErrorContext(r.Context(), "oidc destroy previous session failed", "err", err)
		a.redirectOIDCError(w, r, "callback_failed")
		return
	}
	if _, err := a.sessions.Create(r.Context(), w, r, res.User.ID); err != nil {
		a.log.ErrorContext(r.Context(), "oidc create session failed", "err", err)
		a.redirectOIDCError(w, r, "callback_failed")
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *authAPI) oidcPendingSetup(w http.ResponseWriter, r *http.Request) {
	if a.oidc == nil {
		apiNotFound(w, r)
		return
	}
	_, setupName := oidcCookieNames(a.secure)
	c, err := r.Cookie(setupName)
	if err != nil || c.Value == "" {
		WriteError(w, http.StatusNotFound, "oidc_setup_expired", "No pending sign-in was found. Start again.")
		return
	}
	id, err := a.oidc.PeekPendingSetup(r.Context(), c.Value)
	if errors.Is(err, oidc.ErrInvalidFlow) {
		a.clearOIDCCookie(w, setupName)
		WriteError(w, http.StatusNotFound, "oidc_setup_expired", "Your sign-in session expired. Start again.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	suggestedUser := auth.SanitizeOIDCUsername(id.Username, id.Email)
	suggestedDisplay := auth.SanitizeOIDCDisplayName(id.DisplayName, suggestedUser)
	WriteJSON(w, http.StatusOK, map[string]any{
		"username":           suggestedUser,
		"displayName":        suggestedDisplay,
		"providerName":       a.oidc.ProviderName(),
		"setupTokenRequired": a.svc.SetupTokenRequired(),
	})
}

func (a *authAPI) oidcCompleteSetup(w http.ResponseWriter, r *http.Request) {
	if a.oidc == nil {
		apiNotFound(w, r)
		return
	}
	var in struct {
		SetupToken  string `json:"setupToken"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
	}
	if !decode(w, r, &in) {
		return
	}
	_, setupName := oidcCookieNames(a.secure)
	c, err := r.Cookie(setupName)
	if err != nil || c.Value == "" {
		WriteError(w, http.StatusBadRequest, "oidc_setup_expired", "Your sign-in session expired. Start again.")
		return
	}
	id, err := a.oidc.PeekPendingSetup(r.Context(), c.Value)
	if errors.Is(err, oidc.ErrInvalidFlow) {
		a.clearOIDCCookie(w, setupName)
		WriteError(w, http.StatusBadRequest, "oidc_setup_expired", "Your sign-in session expired. Start again.")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}

	u, err := a.svc.CompleteOIDCSetup(r.Context(), auth.OIDCSetupInput{
		Identity:    id,
		Username:    in.Username,
		DisplayName: in.DisplayName,
		Token:       in.SetupToken,
		IP:          a.clientIP.Resolve(r),
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}

	_ = a.oidc.DeletePendingSetup(r.Context(), c.Value)
	a.clearOIDCCookie(w, setupName)
	a.startSession(w, r, u, http.StatusCreated)
}

func (a *authAPI) redirectOIDCError(w http.ResponseWriter, r *http.Request, code string) {
	target := "/login"
	if needs, err := a.svc.NeedsSetup(r.Context()); err == nil && needs {
		target = "/setup"
	}
	http.Redirect(w, r, target+"?oidc_error="+code, http.StatusFound)
}
