// SPDX-License-Identifier: AGPL-3.0-or-later

// Package steam implements the Steam store connector.
//
// Accounts are linked with Steam OpenID 2.0, which only reveals the SteamID64.
// Libraries are read with the Steam Web API (IPlayerService/GetOwnedGames),
// using the instance-wide API key or, when the user supplied one, the
// account's own key (decision D11). The connector keeps no state and has no
// database or encryption code; credentials are an opaque JSON blob.
//
// API keys are sent in the x-webapi-key request header so they never appear in
// URLs, and the connector never logs requests or response bodies.
package steam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// Default endpoints. Tests override them through Options.
const (
	DefaultCommunityBaseURL = "https://steamcommunity.com"
	DefaultAPIBaseURL       = "https://api.steampowered.com"
	DefaultStoreBaseURL     = "https://store.steampowered.com"
	// DefaultAssetBaseURL is the Steam store asset CDN. The older
	// shared.cloudflare.steamstatic.com host answers with a redirect to this
	// one, so the final host is used directly.
	DefaultAssetBaseURL = "https://shared.steamstatic.com/store_item_assets"

	defaultTimeout = 30 * time.Second
	maxBodyBytes   = 64 << 20
)

// Errors specific to this connector. Each can be tested with errors.Is.
var (
	// ErrInvalidAPIKey: a Web API key was rejected by Steam or is malformed.
	// Errors of this class also match stores.ErrNeedsReauth.
	ErrInvalidAPIKey = errors.New("the Steam Web API key is invalid or was revoked")
	// ErrKeyCannotReadLibrary: the key works but cannot read the library; it
	// belongs to another Steam account and the profile is not public. Errors
	// of this class also match stores.ErrPrivateProfile.
	ErrKeyCannotReadLibrary = errors.New("the Steam Web API key cannot read this library; it must belong to the same Steam account")
	// ErrNoAPIKey: neither the account nor the instance has a Web API key.
	// Errors of this class also match stores.ErrUpstream (an operator
	// configuration problem).
	ErrNoAPIKey = errors.New("no Steam Web API key is configured")
)

// Options configures a Connector.
type Options struct {
	// HTTPClient is used for every request. Defaults to a client with a 30 s
	// timeout.
	HTTPClient *http.Client
	// APIKey is the instance-wide Steam Web API key. It may be empty when
	// every account supplies its own key.
	APIKey string
	// Realm is the OpenID realm: the public origin of this instance, for
	// example https://ggl.example.com. When empty the origin of the callback
	// URL is used.
	Realm string

	// Overridable endpoints, without trailing slash.
	CommunityBaseURL string
	APIBaseURL       string
	StoreBaseURL     string
	AssetBaseURL     string

	// Now returns the current time. Defaults to time.Now; tests override it.
	Now func() time.Time
}

// Connector is the Steam implementation of stores.Connector.
type Connector struct {
	client    *http.Client
	apiKey    string
	realm     string
	community string
	api       string
	store     string
	assets    string
	now       func() time.Time
}

var _ stores.Connector = (*Connector)(nil)

// New returns a Steam connector.
func New(opts Options) *Connector {
	c := &Connector{
		client:    opts.HTTPClient,
		apiKey:    strings.TrimSpace(opts.APIKey),
		realm:     strings.TrimRight(strings.TrimSpace(opts.Realm), "/"),
		community: trimBase(opts.CommunityBaseURL, DefaultCommunityBaseURL),
		api:       trimBase(opts.APIBaseURL, DefaultAPIBaseURL),
		store:     trimBase(opts.StoreBaseURL, DefaultStoreBaseURL),
		assets:    trimBase(opts.AssetBaseURL, DefaultAssetBaseURL),
		now:       opts.Now,
	}
	if c.client == nil {
		c.client = &http.Client{Timeout: defaultTimeout}
	}
	// Secrets travel in custom headers (x-webapi-key, x-amzn-token) that Go
	// forwards across hosts on redirect, so never follow one off-origin.
	c.client = stores.ProtectClient(c.client)
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

func trimBase(v, def string) string {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	if v == "" {
		return def
	}
	return v
}

// Store implements stores.Connector.
func (c *Connector) Store() stores.Store { return stores.Steam }

var (
	steamIDRe = regexp.MustCompile(`^7656\d{13}$`)
	apiKeyRe  = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
)

// credentials is the opaque blob stored for a linked account. It holds no
// secret unless the user supplied their own Web API key.
type credentials struct {
	V      int    `json:"v"`
	APIKey string `json:"api_key,omitempty"`
}

const credentialsVersion = 1

func parseCredentials(blob []byte) (credentials, error) {
	if len(blob) == 0 {
		return credentials{V: credentialsVersion}, nil
	}
	var cr credentials
	if err := json.Unmarshal(blob, &cr); err != nil || cr.V != credentialsVersion {
		return credentials{}, fmt.Errorf("steam: stored credentials are unreadable: %w", stores.ErrNeedsReauth)
	}
	return cr, nil
}

// WithAPIKey returns a credentials blob carrying the account's own Web API
// key. creds may be nil or the blob returned by CompleteLink. An empty key
// removes a previously stored key. The result contains a secret and must be
// sealed by the caller.
func WithAPIKey(creds []byte, key string) ([]byte, error) {
	cr, err := parseCredentials(creds)
	if err != nil {
		return nil, err
	}
	cr.V = credentialsVersion
	cr.APIKey = strings.TrimSpace(key)
	return json.Marshal(cr) //nolint:gosec // G117: sealed by the caller
}

// invalidKeyError matches both ErrInvalidAPIKey and stores.ErrNeedsReauth.
func invalidKeyError() error {
	return fmt.Errorf("%w: %w", ErrInvalidAPIKey, stores.ErrNeedsReauth)
}

// get performs a GET against the Web API with the key in the x-webapi-key
// header. Transport errors are reduced to a class so URLs never leak into
// messages. The body is returned fully read.
func (c *Connector) get(ctx context.Context, op, rawURL, key string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("steam %s: building request: %w", op, stores.ErrUpstream)
	}
	if key != "" {
		req.Header.Set("x-webapi-key", key)
	}
	return c.do(ctx, op, req)
}

func (c *Connector) do(ctx context.Context, op string, req *http.Request) (int, []byte, error) {
	req.Header.Set("User-Agent", "GeekGameLibrary")
	resp, err := c.client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, nil, ctxErr
		}
		return 0, nil, fmt.Errorf("steam %s: request failed: %w", op, stores.ErrUpstream)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, nil, ctxErr
		}
		return 0, nil, fmt.Errorf("steam %s: reading response: %w", op, stores.ErrUpstream)
	}
	return resp.StatusCode, b, nil
}
