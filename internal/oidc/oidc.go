// SPDX-License-Identifier: AGPL-3.0-or-later

// Package oidc implements OpenID Connect authorization code login with PKCE
// (S256), state and nonce verification, and short-lived encrypted flow storage
// in SQLite.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/config"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/crypto"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
)

const (
	// CallbackPath is the HTTP path registered for the OIDC redirect URI.
	CallbackPath = "/api/v1/auth/oidc/callback"

	flowKindAuth  = "auth"
	flowKindSetup = "setup"

	flowTTL    = 10 * time.Minute
	tokenBytes = 32
)

var (
	// ErrInvalidFlow means the flow cookie/state is missing, expired, replayed
	// or tampered with.
	ErrInvalidFlow = errors.New("oidc: invalid or expired flow")
	// ErrProviderUnavailable means discovery or token exchange failed.
	ErrProviderUnavailable = errors.New("oidc: provider request failed")
)

// Deps configures Service.
type Deps struct {
	Config     config.OIDCConfig
	BaseURL    string
	DB         *sql.DB
	Sealer     *crypto.Sealer
	HTTPClient *http.Client
	Now        func() time.Time
	Log        *slog.Logger
}

// Service manages OIDC discovery, authorization URLs, callback verification and
// short-lived pending setup flows.
type Service struct {
	cfg         config.OIDCConfig
	redirectURL string
	q           *sqlc.Queries
	sealer      *crypto.Sealer
	httpClient  *http.Client
	now         func() time.Time
	log         *slog.Logger

	mu        sync.Mutex
	provider  *gooidc.Provider
	verifier  *gooidc.IDTokenVerifier
	oauth2Cfg *oauth2.Config
}

// New returns an OIDC Service. Callers only construct it when cfg.Enabled is true.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.HTTPClient == nil {
		d.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Service{
		cfg:         d.Config,
		redirectURL: strings.TrimRight(d.BaseURL, "/") + CallbackPath,
		q:           sqlc.New(d.DB),
		sealer:      d.Sealer,
		httpClient:  d.HTTPClient,
		now:         d.Now,
		log:         d.Log,
	}
}

// ProviderName returns the display label for the OIDC sign-in button.
func (s *Service) ProviderName() string { return s.cfg.ProviderName }

// AutoRegister reports whether unknown OIDC identities automatically create accounts.
func (s *Service) AutoRegister() bool { return s.cfg.AutoRegister }

// DisableLocalLogin reports whether local username/password login is disabled.
func (s *Service) DisableLocalLogin() bool { return s.cfg.DisableLocalLogin }

// ensureProvider lazily runs OIDC discovery so startup does not fail if the
// identity provider is briefly unavailable.
func (s *Service) ensureProvider(ctx context.Context) (*gooidc.Provider, *gooidc.IDTokenVerifier, *oauth2.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		return s.provider, s.verifier, s.oauth2Cfg, nil
	}
	pCtx := gooidc.ClientContext(ctx, s.httpClient)
	p, err := gooidc.NewProvider(pCtx, s.cfg.Issuer)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: discovery: %w", ErrProviderUnavailable, err)
	}
	v := p.Verifier(&gooidc.Config{ClientID: s.cfg.ClientID})
	oc := &oauth2.Config{
		ClientID:     s.cfg.ClientID,
		ClientSecret: s.cfg.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  s.redirectURL,
		Scopes:       s.cfg.Scopes,
	}
	s.provider, s.verifier, s.oauth2Cfg = p, v, oc
	return p, v, oc, nil
}

type authFlowState struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

// BeginAuth starts a new OIDC authorization code flow with PKCE (S256). It
// persists the sealed state in SQLite and returns the provider redirect URL
// plus the opaque flow token to store in an HttpOnly cookie.
func (s *Service) BeginAuth(ctx context.Context) (authURL, flowToken string, err error) {
	_, _, oc, err := s.ensureProvider(ctx)
	if err != nil {
		return "", "", err
	}
	flowToken, err = randomToken()
	if err != nil {
		return "", "", err
	}
	state, err := randomToken()
	if err != nil {
		return "", "", err
	}
	nonce, err := randomToken()
	if err != nil {
		return "", "", err
	}
	verifier := oauth2.GenerateVerifier()

	if err := s.saveFlow(ctx, flowToken, flowKindAuth, authFlowState{
		State:    state,
		Nonce:    nonce,
		Verifier: verifier,
	}); err != nil {
		return "", "", err
	}

	u := oc.AuthCodeURL(
		state,
		gooidc.Nonce(nonce),
		oauth2.S256ChallengeOption(verifier),
	)
	return u, flowToken, nil
}

// CompleteAuth validates the callback state against the one-time DB row bound
// to flowToken, exchanges the authorization code with PKCE, verifies the ID
// token signature and nonce, and extracts the user identity.
func (s *Service) CompleteAuth(ctx context.Context, flowToken, state, code string) (auth.OIDCIdentity, error) {
	if flowToken == "" || state == "" || code == "" {
		return auth.OIDCIdentity{}, ErrInvalidFlow
	}
	var stored authFlowState
	if err := s.consumeFlow(ctx, flowToken, flowKindAuth, &stored); err != nil {
		return auth.OIDCIdentity{}, err
	}
	if subtle.ConstantTimeCompare([]byte(state), []byte(stored.State)) != 1 {
		return auth.OIDCIdentity{}, ErrInvalidFlow
	}

	p, verifier, oc, err := s.ensureProvider(ctx)
	if err != nil {
		return auth.OIDCIdentity{}, err
	}
	pCtx := gooidc.ClientContext(ctx, s.httpClient)
	tok, err := oc.Exchange(pCtx, code, oauth2.VerifierOption(stored.Verifier))
	if err != nil {
		return auth.OIDCIdentity{}, fmt.Errorf("%w: token exchange: %w", ErrProviderUnavailable, err)
	}
	rawIDToken, ok := tok.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return auth.OIDCIdentity{}, fmt.Errorf("%w: missing id_token", ErrProviderUnavailable)
	}
	idToken, err := verifier.Verify(pCtx, rawIDToken)
	if err != nil {
		return auth.OIDCIdentity{}, fmt.Errorf("%w: verify id_token: %w", ErrProviderUnavailable, err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(stored.Nonce)) != 1 {
		return auth.OIDCIdentity{}, ErrInvalidFlow
	}

	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil {
		return auth.OIDCIdentity{}, fmt.Errorf("oidc: decode claims: %w", err)
	}

	// Best-effort UserInfo fallback when the ID token omits profile claims.
	if claims.PreferredUsername == "" && claims.Name == "" && claims.DisplayName == "" {
		if ui, err := p.UserInfo(pCtx, oauth2.StaticTokenSource(tok)); err == nil {
			var uiClaims oidcClaims
			if err := ui.Claims(&uiClaims); err == nil {
				claims.mergeMissing(uiClaims)
			}
		}
	}

	return auth.OIDCIdentity{
		Issuer:      idToken.Issuer,
		Subject:     idToken.Subject,
		Username:    firstNonEmpty(claims.PreferredUsername, claims.Name),
		DisplayName: firstNonEmpty(claims.DisplayName, claims.Name, claims.PreferredUsername),
		Email:       strings.TrimSpace(claims.Email),
	}, nil
}

// SavePendingSetup stores a verified OIDC identity while the first user enters
// GGL_SETUP_TOKEN to claim the admin role.
func (s *Service) SavePendingSetup(ctx context.Context, id auth.OIDCIdentity) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := s.saveFlow(ctx, token, flowKindSetup, id); err != nil {
		return "", err
	}
	return token, nil
}

// PeekPendingSetup reads a pending setup identity without consuming it, so the
// setup page can render the user's info and allow retrying a mistyped token.
func (s *Service) PeekPendingSetup(ctx context.Context, token string) (auth.OIDCIdentity, error) {
	if token == "" {
		return auth.OIDCIdentity{}, ErrInvalidFlow
	}
	var id auth.OIDCIdentity
	if err := s.readFlow(ctx, token, flowKindSetup, false, &id); err != nil {
		return auth.OIDCIdentity{}, err
	}
	return id, nil
}

// DeletePendingSetup removes a pending setup row after setup succeeds.
func (s *Service) DeletePendingSetup(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.q.DeleteOIDCFlow(ctx, hashToken(token))
}

func (s *Service) saveFlow(ctx context.Context, token, kind string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("oidc: marshal flow: %w", err)
	}
	hash := hashToken(token)
	sealed, err := s.sealer.Seal(raw, flowAAD(kind, hash))
	if err != nil {
		return fmt.Errorf("oidc: seal flow: %w", err)
	}
	now := s.now()
	if err := s.q.CreateOIDCFlow(ctx, sqlc.CreateOIDCFlowParams{
		TokenHash:  hash,
		Kind:       kind,
		Ciphertext: sealed,
		ExpiresAt:  now.Add(flowTTL).Unix(),
		CreatedAt:  now.Unix(),
	}); err != nil {
		return fmt.Errorf("oidc: store flow: %w", err)
	}
	return nil
}

func (s *Service) consumeFlow(ctx context.Context, token, kind string, dst any) error {
	return s.readFlow(ctx, token, kind, true, dst)
}

func (s *Service) readFlow(ctx context.Context, token, kind string, consume bool, dst any) error {
	hash := hashToken(token)
	row, err := s.q.GetOIDCFlow(ctx, sqlc.GetOIDCFlowParams{
		TokenHash: hash,
		Kind:      kind,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidFlow
	}
	if err != nil {
		return fmt.Errorf("oidc: read flow: %w", err)
	}
	if consume || row.ExpiresAt <= s.now().Unix() {
		_ = s.q.DeleteOIDCFlow(ctx, hash)
	}
	if row.ExpiresAt <= s.now().Unix() {
		return ErrInvalidFlow
	}
	plain, err := s.sealer.Open(row.Ciphertext, flowAAD(kind, hash))
	if err != nil {
		return ErrInvalidFlow
	}
	if err := json.Unmarshal(plain, dst); err != nil {
		return ErrInvalidFlow
	}
	return nil
}

type oidcClaims struct {
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	DisplayName       string `json:"displayName"` // Casdoor
	Email             string `json:"email"`
}

func (c *oidcClaims) mergeMissing(other oidcClaims) {
	if c.PreferredUsername == "" {
		c.PreferredUsername = other.PreferredUsername
	}
	if c.Name == "" {
		c.Name = other.Name
	}
	if c.DisplayName == "" {
		c.DisplayName = other.DisplayName
	}
	if c.Email == "" {
		c.Email = other.Email
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func randomToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("oidc: random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func flowAAD(kind string, tokenHash []byte) []byte {
	return []byte("oidc_flows:" + kind + ":" + hex.EncodeToString(tokenHash))
}
