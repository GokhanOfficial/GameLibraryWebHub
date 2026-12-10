// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config loads runtime configuration from defaults, an optional YAML
// file and environment variables (highest precedence), and records where each
// value came from so the admin panel can later show environment- and
// file-provided values as locked.
package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Names of the environment variables read by Load.
const (
	EnvMasterKey = "GGL_MASTER_KEY"
	EnvDataDir   = "GGL_DATA_DIR"
	EnvListen    = "GGL_LISTEN"
	EnvBaseURL   = "GGL_BASE_URL"
	EnvLogFormat = "GGL_LOG_FORMAT"
	EnvConfig    = "GGL_CONFIG"
	// EnvTrustedProxies lists reverse-proxy addresses (comma-separated IPs or
	// CIDRs) whose X-Forwarded-For / CF-Connecting-IP headers are honored.
	EnvTrustedProxies = "GGL_TRUSTED_PROXIES"
	// EnvTrustCFConnectingIP opts in to honoring CF-Connecting-IP from the
	// trusted proxies. Enable it only when the proxy is Cloudflare (or
	// overwrites the header itself): any other proxy passes a client-supplied
	// value through, which lets an attacker pick their rate-limit identity.
	EnvTrustCFConnectingIP = "GGL_TRUST_CF_CONNECTING_IP"
	// EnvSetupToken, when set, is required by the first-run setup request
	// (secret: env only), so a freshly exposed instance cannot be claimed by a
	// stranger.
	EnvSetupToken = "GGL_SETUP_TOKEN" //nolint:gosec // G101: variable name, not a credential
	// EnvSteamAPIKey is the instance-wide Steam Web API key (secret: env only).
	EnvSteamAPIKey = "GGL_STEAM_API_KEY" //nolint:gosec // G101: variable name, not a credential
	// EnvIGDBClientID and EnvIGDBClientSecret are the Twitch application
	// credentials for IGDB matching (the secret is env only). Without both,
	// products are matched by title alone.
	EnvIGDBClientID     = "GGL_IGDB_CLIENT_ID"
	EnvIGDBClientSecret = "GGL_IGDB_CLIENT_SECRET" //nolint:gosec // G101: variable name, not a credential
	// EnvSteamGridDBAPIKey is the optional SteamGridDB v2 API key used to
	// fetch horizontal game banners (secret: env only).
	EnvSteamGridDBAPIKey = "GGL_STEAMGRIDDB_API_KEY" //nolint:gosec // G101: variable name, not a credential
	// EnvITADAPIKey enables IsThereAnyDeal giveaways (secret: env only).
	EnvITADAPIKey      = "GGL_ITAD_API_KEY" //nolint:gosec // G101: variable name, not a credential
	EnvGiveawaySources = "GGL_GIVEAWAY_SOURCES"
	// EnvSyncInterval is how often each store account syncs, e.g. "12h".
	EnvSyncInterval = "GGL_SYNC_INTERVAL"
	// OIDC configuration. Setting any of Issuer, ClientID or ClientSecret
	// enables OIDC; all three plus GGL_BASE_URL are then required.
	EnvOIDCIssuer            = "GGL_OIDC_ISSUER"
	EnvOIDCClientID          = "GGL_OIDC_CLIENT_ID"
	EnvOIDCClientSecret      = "GGL_OIDC_CLIENT_SECRET" //nolint:gosec // G101: variable name, not a credential
	EnvOIDCProviderName      = "GGL_OIDC_PROVIDER_NAME"
	EnvOIDCScopes            = "GGL_OIDC_SCOPES"
	EnvOIDCAutoRegister      = "GGL_OIDC_AUTO_REGISTER"
	EnvOIDCDisableLocalLogin = "GGL_OIDC_DISABLE_LOCAL_LOGIN"
)

// Setting identifiers, shared by the YAML file keys and Source lookups.
const (
	SettingMasterKey = "master_key"
	SettingDataDir   = "data_dir"
	SettingListen    = "listen"
	SettingBaseURL   = "base_url"
	SettingLogFormat = "log_format"
	// SettingTrustedProxies is the trusted reverse-proxy list.
	SettingTrustedProxies = "trusted_proxies"
	// SettingTrustCFConnectingIP is the CF-Connecting-IP opt-in.
	SettingTrustCFConnectingIP = "trust_cf_connecting_ip"
	SettingGiveawaySources     = "giveaway_sources"
	// SettingSyncInterval is the per-account sync period.
	SettingSyncInterval = "sync_interval"
	// OIDC settings. ClientSecret is environment-only and has no file key.
	SettingOIDCIssuer            = "oidc_issuer"
	SettingOIDCClientID          = "oidc_client_id"
	SettingOIDCProviderName      = "oidc_provider_name"
	SettingOIDCScopes            = "oidc_scopes"
	SettingOIDCAutoRegister      = "oidc_auto_register"
	SettingOIDCDisableLocalLogin = "oidc_disable_local_login"
)

// Sync interval bounds. The default matches decision D14. internal/settings
// reuses the bounds, so the environment, the config file and the admin panel
// accept exactly the same range.
const (
	DefaultSyncInterval = 12 * time.Hour
	MinSyncInterval     = 15 * time.Minute
	MaxSyncInterval     = 720 * time.Hour
)

// MasterKeyLen is the required decoded length of the master key in bytes.
const MasterKeyLen = 32

const DefaultGiveawaySources = "itad,epic,amazon_luna"

// Source says where a configuration value came from.
type Source string

// Possible value sources, from lowest to highest precedence.
const (
	SourceDefault Source = "default"
	SourceFile    Source = "file"
	SourceEnv     Source = "env"
)

// OIDCConfig configures optional OpenID Connect authentication.
type OIDCConfig struct {
	Enabled           bool
	Issuer            string
	ClientID          string
	ClientSecret      string // secret; never printed or logged
	ProviderName      string
	Scopes            []string
	AutoRegister      bool
	DisableLocalLogin bool
}

// Config is the validated process configuration.
type Config struct {
	// MasterKey is the 32-byte root secret. It is never printed or logged.
	MasterKey []byte
	// DataDir holds the SQLite database and any other persistent state.
	DataDir string
	// Listen is the TCP address the HTTP server binds to.
	Listen string
	// BaseURL is the public URL of the instance (optional until features need it).
	BaseURL string
	// LogFormat is "text" or "json".
	LogFormat string
	// TrustedProxies are the peers allowed to report the client IP through
	// forwarding headers. Empty (the default) trusts no one.
	TrustedProxies []netip.Prefix
	// TrustCFConnectingIP makes the trusted proxies' CF-Connecting-IP header
	// authoritative for the client address. Off by default.
	TrustCFConnectingIP bool
	// SetupToken, when non-empty, must accompany the first-run setup request.
	// It is a secret and is never printed or logged.
	SetupToken string

	// SteamAPIKey is the instance-wide Steam Web API key. It is a secret and
	// is never printed or logged. Empty means only accounts with their own
	// key can sync.
	SteamAPIKey string
	// IGDBClientID and IGDBClientSecret are the Twitch application credentials
	// for IGDB. The secret is never printed or logged. Both empty means
	// title-only matching.
	IGDBClientID     string
	IGDBClientSecret string
	// SteamGridDBAPIKey is the optional SteamGridDB v2 API key for horizontal
	// banners. It is a secret and is never printed or logged.
	SteamGridDBAPIKey string
	// ITADAPIKey is the optional IsThereAnyDeal API key for giveaways.
	ITADAPIKey      string
	GiveawaySources []string
	// SyncInterval is the period between automatic syncs of one account.
	SyncInterval time.Duration
	// OIDC holds optional OpenID Connect settings.
	OIDC OIDCConfig

	giveawaySourcesRaw  string
	trustedProxiesRaw   string
	trustCFRaw          string
	syncIntervalRaw     string
	oidcScopesRaw       string
	oidcAutoRegisterRaw string
	oidcDisableLocalRaw string

	sources map[string]Source
}

// Source reports where the named setting (one of the Setting* constants) came from.
func (c Config) Source(setting string) Source {
	if s, ok := c.sources[setting]; ok {
		return s
	}
	return SourceDefault
}

// SyncIntervalOverride reports the sync interval as written in the environment
// or the config file, together with its source, so internal/settings can show
// it as locked (D20). ok is false when neither set it: the admin-panel value
// or the default then applies.
func (c Config) SyncIntervalOverride() (raw string, src Source, ok bool) {
	if c.syncIntervalRaw == "" {
		return "", SourceDefault, false
	}
	return c.syncIntervalRaw, c.Source(SettingSyncInterval), true
}

// Options tune Load.
type Options struct {
	// RequireMasterKey makes a missing or malformed master key an error.
	// Subcommands that never touch secrets (healthcheck) turn it off.
	RequireMasterKey bool
}

// fileConfig is the on-disk YAML shape. Secrets are deliberately absent: they
// come from the environment only. Pointers distinguish "unset" from "empty".
type fileConfig struct {
	DataDir   *string `yaml:"data_dir"`
	Listen    *string `yaml:"listen"`
	BaseURL   *string `yaml:"base_url"`
	LogFormat *string `yaml:"log_format"`
	// TrustedProxies uses the same comma-separated form as the environment.
	TrustedProxies *string `yaml:"trusted_proxies"`
	// TrustCFConnectingIP is a YAML bool or string; parsed like the environment.
	TrustCFConnectingIP *string `yaml:"trust_cf_connecting_ip"`
	GiveawaySources     *string `yaml:"giveaway_sources"`
	SyncInterval        *string `yaml:"sync_interval"`
	OIDCIssuer          *string `yaml:"oidc_issuer"`
	OIDCClientID        *string `yaml:"oidc_client_id"`
	OIDCProviderName    *string `yaml:"oidc_provider_name"`
	OIDCScopes          *string `yaml:"oidc_scopes"`
	OIDCAutoRegister    *string `yaml:"oidc_auto_register"`
	OIDCDisableLocal    *string `yaml:"oidc_disable_local_login"`
}

// Load builds the configuration. getenv is os.Getenv in production. An empty
// environment variable counts as unset, so a blank line in an .env file does
// not override the config file or the default.
func Load(getenv func(string) string, opts Options) (Config, error) {
	cfg := Config{
		DataDir:            "/data",
		Listen:             ":8080",
		LogFormat:          "text",
		giveawaySourcesRaw: DefaultGiveawaySources,
		sources:            map[string]Source{},
	}

	if path := strings.TrimSpace(getenv(EnvConfig)); path != "" {
		if err := cfg.applyFile(path); err != nil {
			return Config{}, err
		}
	}

	apply := func(env, setting string, dst *string) {
		if v := strings.TrimSpace(getenv(env)); v != "" {
			*dst = v
			cfg.sources[setting] = SourceEnv
		}
	}
	apply(EnvDataDir, SettingDataDir, &cfg.DataDir)
	apply(EnvListen, SettingListen, &cfg.Listen)
	apply(EnvBaseURL, SettingBaseURL, &cfg.BaseURL)
	apply(EnvLogFormat, SettingLogFormat, &cfg.LogFormat)
	apply(EnvTrustedProxies, SettingTrustedProxies, &cfg.trustedProxiesRaw)
	apply(EnvGiveawaySources, SettingGiveawaySources, &cfg.giveawaySourcesRaw)
	apply(EnvSyncInterval, SettingSyncInterval, &cfg.syncIntervalRaw)
	apply(EnvTrustCFConnectingIP, SettingTrustCFConnectingIP, &cfg.trustCFRaw)
	apply(EnvOIDCIssuer, SettingOIDCIssuer, &cfg.OIDC.Issuer)
	apply(EnvOIDCClientID, SettingOIDCClientID, &cfg.OIDC.ClientID)
	apply(EnvOIDCProviderName, SettingOIDCProviderName, &cfg.OIDC.ProviderName)
	apply(EnvOIDCScopes, SettingOIDCScopes, &cfg.oidcScopesRaw)
	apply(EnvOIDCAutoRegister, SettingOIDCAutoRegister, &cfg.oidcAutoRegisterRaw)
	apply(EnvOIDCDisableLocalLogin, SettingOIDCDisableLocalLogin, &cfg.oidcDisableLocalRaw)
	cfg.OIDC.ClientSecret = strings.TrimSpace(getenv(EnvOIDCClientSecret))
	cfg.SetupToken = strings.TrimSpace(getenv(EnvSetupToken))
	cfg.SteamAPIKey = strings.TrimSpace(getenv(EnvSteamAPIKey))
	cfg.IGDBClientID = strings.TrimSpace(getenv(EnvIGDBClientID))
	cfg.IGDBClientSecret = strings.TrimSpace(getenv(EnvIGDBClientSecret))
	cfg.SteamGridDBAPIKey = strings.TrimSpace(getenv(EnvSteamGridDBAPIKey))
	cfg.ITADAPIKey = strings.TrimSpace(getenv(EnvITADAPIKey))

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	proxies, err := parseTrustedProxies(cfg.trustedProxiesRaw)
	if err != nil {
		return Config{}, err
	}
	cfg.TrustedProxies = proxies
	if cfg.TrustCFConnectingIP, err = parseBool(EnvTrustCFConnectingIP, cfg.trustCFRaw); err != nil {
		return Config{}, err
	}
	if cfg.SyncInterval, err = parseSyncInterval(cfg.syncIntervalRaw); err != nil {
		return Config{}, err
	}
	if cfg.GiveawaySources, err = parseGiveawaySources(cfg.giveawaySourcesRaw); err != nil {
		return Config{}, err
	}
	if err := cfg.parseOIDC(); err != nil {
		return Config{}, err
	}

	if raw := strings.TrimSpace(getenv(EnvMasterKey)); raw != "" || opts.RequireMasterKey {
		key, err := parseMasterKey(raw)
		if err != nil {
			return Config{}, err
		}
		cfg.MasterKey = key
		cfg.sources[SettingMasterKey] = SourceEnv
	}

	return cfg, nil
}

func (c *Config) applyFile(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-provided configuration
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	var fc fileConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&fc); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("parse config file %s: %w", path, err)
	}
	set := func(setting string, src *string, dst *string) {
		if src != nil && strings.TrimSpace(*src) != "" {
			*dst = strings.TrimSpace(*src)
			c.sources[setting] = SourceFile
		}
	}
	set(SettingDataDir, fc.DataDir, &c.DataDir)
	set(SettingListen, fc.Listen, &c.Listen)
	set(SettingBaseURL, fc.BaseURL, &c.BaseURL)
	set(SettingLogFormat, fc.LogFormat, &c.LogFormat)
	set(SettingTrustedProxies, fc.TrustedProxies, &c.trustedProxiesRaw)
	set(SettingGiveawaySources, fc.GiveawaySources, &c.giveawaySourcesRaw)
	set(SettingSyncInterval, fc.SyncInterval, &c.syncIntervalRaw)
	set(SettingTrustCFConnectingIP, fc.TrustCFConnectingIP, &c.trustCFRaw)
	set(SettingOIDCIssuer, fc.OIDCIssuer, &c.OIDC.Issuer)
	set(SettingOIDCClientID, fc.OIDCClientID, &c.OIDC.ClientID)
	set(SettingOIDCProviderName, fc.OIDCProviderName, &c.OIDC.ProviderName)
	set(SettingOIDCScopes, fc.OIDCScopes, &c.oidcScopesRaw)
	set(SettingOIDCAutoRegister, fc.OIDCAutoRegister, &c.oidcAutoRegisterRaw)
	set(SettingOIDCDisableLocalLogin, fc.OIDCDisableLocal, &c.oidcDisableLocalRaw)
	return nil
}

func (c Config) validate() error {
	switch c.LogFormat {
	case "text", "json":
	default:
		return fmt.Errorf("%s must be \"text\" or \"json\", got %q", EnvLogFormat, c.LogFormat)
	}
	if c.BaseURL != "" {
		u, err := url.Parse(c.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s must be an absolute http(s) URL", EnvBaseURL)
		}
	}
	return nil
}

func parseBool(name, raw string) (bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", name, raw)
	}
	return b, nil
}

// ProxyWarning returns a startup warning when the instance looks like it sits
// behind a TLS-terminating reverse proxy (https base URL) but no trusted
// proxy is configured: every client then shares the proxy's address, so one
// attacker's failed logins lock everyone out. It is empty when all is well.
func (c Config) ProxyWarning() string {
	if len(c.TrustedProxies) > 0 || c.BaseURL == "" {
		return ""
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Scheme != "https" {
		return ""
	}
	return EnvTrustedProxies + " is empty but " + EnvBaseURL + " is https, so the server is probably behind a reverse proxy: " +
		"all clients will share the proxy's address for rate limiting. Set " + EnvTrustedProxies + " to the proxy's address or network."
}

func parseSyncInterval(raw string) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return DefaultSyncInterval, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d < MinSyncInterval || d > MaxSyncInterval {
		return 0, fmt.Errorf("%s must be a duration between %s and %s, for example 12h", EnvSyncInterval, MinSyncInterval, MaxSyncInterval)
	}
	return d, nil
}

// parseTrustedProxies parses a comma-separated list of IPs and CIDRs. A bare
// IP becomes a single-address prefix.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		var (
			p   netip.Prefix
			err error
		)
		if strings.Contains(item, "/") {
			p, err = netip.ParsePrefix(item)
		} else {
			var a netip.Addr
			if a, err = netip.ParseAddr(item); err == nil {
				p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
			}
		}
		if err != nil || item == "" {
			return nil, fmt.Errorf("%s: %q is not an IP address or CIDR", EnvTrustedProxies, item)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// parseMasterKey decodes the base64 master key. Error messages must never
// include the value.
func parseMasterKey(raw string) ([]byte, error) {
	if raw == "" {
		return nil, fmt.Errorf("%s is required: set it to 32 random bytes, base64 encoded (generate one with: openssl rand -base64 32)", EnvMasterKey)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid standard base64 (generate one with: openssl rand -base64 32)", EnvMasterKey)
	}
	if len(key) != MasterKeyLen {
		return nil, fmt.Errorf("%s must decode to exactly %d bytes, got %d (generate one with: openssl rand -base64 32)", EnvMasterKey, MasterKeyLen, len(key))
	}
	return key, nil
}

// parseOIDC validates and normalizes OIDC settings.
func (c *Config) parseOIDC() error {
	autoReg := true
	if strings.TrimSpace(c.oidcAutoRegisterRaw) != "" {
		b, err := parseBool(EnvOIDCAutoRegister, c.oidcAutoRegisterRaw)
		if err != nil {
			return err
		}
		autoReg = b
	}
	disableLocal, err := parseBool(EnvOIDCDisableLocalLogin, c.oidcDisableLocalRaw)
	if err != nil {
		return err
	}
	c.OIDC.AutoRegister = autoReg
	c.OIDC.DisableLocalLogin = disableLocal

	anySet := c.OIDC.Issuer != "" || c.OIDC.ClientID != "" || c.OIDC.ClientSecret != ""
	if !anySet {
		if c.OIDC.DisableLocalLogin {
			return fmt.Errorf("%s cannot be true when OIDC is not configured", EnvOIDCDisableLocalLogin)
		}
		return nil
	}
	if c.OIDC.Issuer == "" || c.OIDC.ClientID == "" || c.OIDC.ClientSecret == "" {
		return fmt.Errorf("OIDC requires %s, %s and %s to all be set", EnvOIDCIssuer, EnvOIDCClientID, EnvOIDCClientSecret)
	}
	u, err := url.Parse(c.OIDC.Issuer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be an absolute http(s) URL", EnvOIDCIssuer)
	}
	if c.BaseURL == "" {
		return fmt.Errorf("%s is required when OIDC is enabled", EnvBaseURL)
	}
	c.OIDC.Enabled = true
	if c.OIDC.ProviderName == "" {
		c.OIDC.ProviderName = "SSO"
	}
	c.OIDC.Scopes = parseOIDCScopes(c.oidcScopesRaw)
	return nil
}

func parseOIDCScopes(raw string) []string {
	raw = strings.ReplaceAll(raw, ",", " ")
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return []string{"openid", "profile", "email"}
	}
	seen := make(map[string]struct{}, len(fields)+1)
	out := make([]string, 0, len(fields)+1)
	for _, f := range fields {
		if _, ok := seen[f]; !ok {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	if _, ok := seen["openid"]; !ok {
		out = append([]string{"openid"}, out...)
	}
	return out
}

// String redacts secrets so a Config is safe to print.
func (c Config) String() string {
	return fmt.Sprintf("Config{DataDir:%q Listen:%q BaseURL:%q LogFormat:%q TrustedProxies:%v OIDCEnabled:%t MasterKey:[redacted]}",
		c.DataDir, c.Listen, c.BaseURL, c.LogFormat, c.TrustedProxies, c.OIDC.Enabled)
}

// EnabledGiveawaySources omits ITAD when an operator key is unavailable.
func (c Config) EnabledGiveawaySources() []string {
	var enabled []string
	for _, source := range c.GiveawaySources {
		if source != "itad" || c.ITADAPIKey != "" {
			enabled = append(enabled, source)
		}
	}
	return enabled
}

func parseGiveawaySources(raw string) ([]string, error) {
	var sources []string
	for entry := range strings.SplitSeq(raw, ",") {
		name := strings.TrimSpace(entry)
		switch name {
		case "itad", "epic", "amazon_luna":
			if !slices.Contains(sources, name) {
				sources = append(sources, name)
			}
		default:
			return nil, fmt.Errorf("%s: unknown giveaway source %q (allowed: %s)", EnvGiveawaySources, name, DefaultGiveawaySources)
		}
	}
	return sources, nil
}
