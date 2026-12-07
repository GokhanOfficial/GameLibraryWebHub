// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/config"
	gglcrypto "github.com/GokhanOfficial/GeekGameLibrary/internal/crypto"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/oidc"
)

// fakeOIDCProvider serves discovery, JWKS, authorize and token endpoints with
// real RS256 ID tokens and PKCE S256 verification.
type fakeOIDCProvider struct {
	t      *testing.T
	srv    *httptest.Server
	key    *rsa.PrivateKey
	kid    string
	mu     sync.Mutex
	next   map[string]any // next ID token custom claims
	codes  map[string]fakeCode
	lastCC string
}

type fakeCode struct {
	nonce         string
	codeChallenge string
	claims        map[string]any
}

func newFakeOIDCProvider(t *testing.T) *fakeOIDCProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOIDCProvider{
		t:     t,
		key:   key,
		kid:   "test-key-1",
		codes: map[string]fakeCode{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", f.handleDiscovery)
	mux.HandleFunc("GET /.well-known/jwks", f.handleJWKS)
	mux.HandleFunc("GET /login/oauth/authorize", f.handleAuthorize)
	mux.HandleFunc("POST /api/login/oauth/access_token", f.handleToken)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOIDCProvider) setNextUser(claims map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next = claims
}

func (f *fakeOIDCProvider) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                f.srv.URL,
		"authorization_endpoint":                f.srv.URL + "/login/oauth/authorize",
		"token_endpoint":                        f.srv.URL + "/api/login/oauth/access_token",
		"jwks_uri":                              f.srv.URL + "/.well-known/jwks",
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (f *fakeOIDCProvider) handleJWKS(w http.ResponseWriter, _ *http.Request) {
	n := base64.RawURLEncoding.EncodeToString(f.key.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA",
			"alg": "RS256",
			"use": "sig",
			"kid": f.kid,
			"n":   n,
			"e":   e,
		}},
	})
}

func (f *fakeOIDCProvider) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "missing PKCE S256", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	code := "code-" + q.Get("state")[:8]
	claimsCopy := map[string]any{}
	for k, v := range f.next {
		claimsCopy[k] = v
	}
	f.codes[code] = fakeCode{
		nonce:         q.Get("nonce"),
		codeChallenge: q.Get("code_challenge"),
		claims:        claimsCopy,
	}
	f.lastCC = q.Get("code_challenge")
	f.mu.Unlock()

	redir, _ := url.Parse(q.Get("redirect_uri"))
	rq := redir.Query()
	rq.Set("code", code)
	rq.Set("state", q.Get("state"))
	redir.RawQuery = rq.Encode()
	http.Redirect(w, r, redir.String(), http.StatusFound)
}

func (f *fakeOIDCProvider) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	code := r.FormValue("code")
	verifier := r.FormValue("code_verifier")
	f.mu.Lock()
	fc, ok := f.codes[code]
	delete(f.codes, code)
	f.mu.Unlock()
	if !ok {
		http.Error(w, "invalid code", http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(verifier))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != fc.codeChallenge {
		http.Error(w, "pkce mismatch", http.StatusBadRequest)
		return
	}

	now := time.Now().Unix()
	payload := map[string]any{
		"iss":   f.srv.URL,
		"aud":   "test-client",
		"iat":   now,
		"exp":   now + 300,
		"nonce": fc.nonce,
	}
	for k, v := range fc.claims {
		payload[k] = v
	}
	idToken := f.signRS256(payload)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "fake-access-token",
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     idToken,
	})
}

func (f *fakeOIDCProvider) signRS256(claims map[string]any) string {
	headerBytes, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": f.kid})
	claimsBytes, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(claimsBytes)
	h := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, h[:])
	if err != nil {
		f.t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func newOIDCTestServer(t *testing.T, idp *fakeOIDCProvider, setupToken string, disableLocal, autoRegister bool) (*httptest.Server, *auth.Service) {
	t.Helper()
	conn, err := db.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := db.Migrate(t.Context(), conn); err != nil {
		t.Fatal(err)
	}

	master := make([]byte, 32)
	_, _ = rand.Read(master)
	keys, err := gglcrypto.DeriveKeys(master)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := gglcrypto.NewSealer(keys.TokenEncryption)
	if err != nil {
		t.Fatal(err)
	}
	hasher, err := auth.NewHasher(auth.DefaultParams, 2)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := auth.NewService(auth.ServiceDeps{
		DB:         conn,
		Hasher:     hasher,
		Limiter:    auth.NewLoginLimiter(auth.DefaultLimiterConfig),
		Log:        log,
		SetupToken: setupToken,
	})
	sessions := auth.NewSessions(conn, keys.CSRF, auth.SessionOptions{Log: log})

	// Two-phase server creation so BaseURL matches the test server URL.
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	oidcSvc := oidc.New(oidc.Deps{
		Config: config.OIDCConfig{
			Enabled:           true,
			Issuer:            idp.srv.URL,
			ClientID:          "test-client",
			ClientSecret:      "test-secret",
			ProviderName:      "Casdoor",
			Scopes:            []string{"openid", "profile", "email"},
			AutoRegister:      autoRegister,
			DisableLocalLogin: disableLocal,
		},
		BaseURL:    srv.URL,
		DB:         conn,
		Sealer:     sealer,
		HTTPClient: idp.srv.Client(),
		Log:        log,
	})
	handler = NewHandler(Deps{
		DB:       conn,
		Log:      log,
		BaseURL:  srv.URL,
		Auth:     authSvc,
		Sessions: sessions,
		ClientIP: auth.NewClientIP(nil, false),
		OIDC:     oidcSvc,
	})
	return srv, authSvc
}

func TestOIDCFirstUserSetupTokenAndAutoRegister(t *testing.T) {
	idp := newFakeOIDCProvider(t)
	srv, _ := newOIDCTestServer(t, idp, "secret-setup-token", false, true)

	// 1. Setup status reports OIDC enabled + setupTokenRequired.
	c1 := newClient(t, srv)
	code, body, _ := c1.call("GET", "/api/v1/setup/status", nil)
	if code != http.StatusOK {
		t.Fatalf("setup/status: got %d", code)
	}
	if body["needsSetup"] != true || body["setupTokenRequired"] != true {
		t.Fatalf("unexpected setup status: %v", body)
	}
	oidcInfo, _ := body["oidc"].(map[string]any)
	if oidcInfo["enabled"] != true || oidcInfo["providerName"] != "Casdoor" {
		t.Fatalf("unexpected oidc info: %v", oidcInfo)
	}

	// 2. First Casdoor user signs in -> redirected to /setup?oidc=1.
	idp.setNextUser(map[string]any{
		"sub":         "casdoor-user-1",
		"name":        "alice",
		"displayName": "Alice Admin",
		"email":       "alice@example.com",
	})
	resp := followRedirects(t, c1.hc, srv.URL+"/api/v1/auth/oidc/login")
	if resp.Request.URL.Path != "/setup" || resp.Request.URL.Query().Get("oidc") != "1" {
		t.Fatalf("expected redirect to /setup?oidc=1, got %s", resp.Request.URL.String())
	}

	// 3. Pending setup returns Casdoor profile info.
	code, body, _ = c1.call("GET", "/api/v1/auth/oidc/pending", nil)
	if code != http.StatusOK || body["username"] != "alice" || body["displayName"] != "Alice Admin" {
		t.Fatalf("pending setup: %d %v", code, body)
	}

	// 4. Wrong setup token is rejected with 403 setup_token_invalid, pending flow remains usable.
	code, body, _ = c1.call("POST", "/api/v1/auth/oidc/complete-setup", map[string]any{
		"setupToken": "wrong-token",
	})
	if code != http.StatusForbidden || errCode(body) != "setup_token_invalid" {
		t.Fatalf("wrong setup token: %d %v", code, body)
	}

	// 5. Correct setup token creates admin user and starts session.
	code, body, _ = c1.call("POST", "/api/v1/auth/oidc/complete-setup", map[string]any{
		"setupToken": "secret-setup-token",
	})
	if code != http.StatusCreated {
		t.Fatalf("complete-setup: %d %v", code, body)
	}
	user, _ := body["user"].(map[string]any)
	if user["role"] != "admin" || user["username"] != "alice" || user["hasPassword"] != false {
		t.Fatalf("unexpected admin user: %v", user)
	}

	// 6. OIDC-only user cannot log in with local password or change password.
	anon := newClient(t, srv)
	code, _, _ = anon.call("POST", "/api/v1/auth/login", map[string]any{
		"username": "alice", "password": "any-password-123",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("local login for oidc-only user should be 401, got %d", code)
	}
	code, body, _ = c1.call("POST", "/api/v1/auth/password", map[string]any{
		"currentPassword": "old-password", "newPassword": "new-password-123",
	})
	if code != http.StatusBadRequest || errCode(body) != "password_not_set" {
		t.Fatalf("password change for oidc-only user: %d %v", code, body)
	}

	// 7. Second Casdoor user signs in -> automatically registered as regular user.
	c2 := newClient(t, srv)
	idp.setNextUser(map[string]any{
		"sub":         "casdoor-user-2",
		"name":        "bob",
		"displayName": "Bob Player",
		"email":       "bob@example.com",
	})
	resp = followRedirects(t, c2.hc, srv.URL+"/api/v1/auth/oidc/login")
	if resp.Request.URL.Path != "/" {
		t.Fatalf("second user expected redirect to /, got %s", resp.Request.URL.String())
	}
	code, body, _ = c2.call("GET", "/api/v1/auth/me", nil)
	if code != http.StatusOK {
		t.Fatalf("second user /me: %d %v", code, body)
	}
	u2, _ := body["user"].(map[string]any)
	if u2["role"] != "user" || u2["username"] != "bob" || u2["displayName"] != "Bob Player" {
		t.Fatalf("unexpected second user: %v", u2)
	}

	// 8. Returning Casdoor user logs into the exact same account (no duplicate).
	c3 := newClient(t, srv)
	resp = followRedirects(t, c3.hc, srv.URL+"/api/v1/auth/oidc/login")
	if resp.Request.URL.Path != "/" {
		t.Fatalf("returning user expected redirect to /, got %s", resp.Request.URL.String())
	}
	code, body, _ = c3.call("GET", "/api/v1/auth/me", nil)
	if code != http.StatusOK {
		t.Fatalf("returning user /me: %d %v", code, body)
	}
	u3, _ := body["user"].(map[string]any)
	if u3["id"] != u2["id"] {
		t.Fatalf("returning user got different id: %v vs %v", u3["id"], u2["id"])
	}
}

func TestOIDCDisableLocalLogin(t *testing.T) {
	idp := newFakeOIDCProvider(t)
	srv, _ := newOIDCTestServer(t, idp, "", true, true)
	c := newClient(t, srv)

	code, body, _ := c.call("POST", "/api/v1/auth/login", map[string]any{"username": "a", "password": "b"})
	if code != http.StatusForbidden || errCode(body) != "local_login_disabled" {
		t.Fatalf("expected 403 local_login_disabled, got %d %v", code, body)
	}
	code, body, _ = c.call("POST", "/api/v1/setup", map[string]any{"username": "admin", "displayName": "Admin", "password": "password1234"})
	if code != http.StatusForbidden || errCode(body) != "local_login_disabled" {
		t.Fatalf("expected 403 local_login_disabled on setup, got %d %v", code, body)
	}

	// Without GGL_SETUP_TOKEN, first OIDC user immediately becomes admin.
	idp.setNextUser(map[string]any{"sub": "sub-first", "name": "founder", "displayName": "Founder"})
	resp := followRedirects(t, c.hc, srv.URL+"/api/v1/auth/oidc/login")
	if resp.Request.URL.Path != "/" {
		t.Fatalf("expected redirect to /, got %s", resp.Request.URL.String())
	}
	code, body, _ = c.call("GET", "/api/v1/auth/me", nil)
	if code != http.StatusOK {
		t.Fatalf("/me: %d", code)
	}
	user, _ := body["user"].(map[string]any)
	if user["role"] != "admin" {
		t.Fatalf("expected admin role, got %v", user["role"])
	}
}

func TestOIDCRejectsMissingStateCookie(t *testing.T) {
	idp := newFakeOIDCProvider(t)
	srv, _ := newOIDCTestServer(t, idp, "", false, true)
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := hc.Get(srv.URL + "/api/v1/auth/oidc/callback?code=abc&state=xyz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound || !strings.Contains(resp.Header.Get("Location"), "oidc_error=callback_failed") {
		t.Fatalf("expected redirect with oidc_error=callback_failed, got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func followRedirects(t *testing.T, hc *http.Client, target string) *http.Response {
	t.Helper()
	resp, err := hc.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp
}
