// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sync runs store account syncs: the connector registry, the
// per-account runner with the sync-safety rules of decision D13, and the
// scheduler that wakes every minute.
package sync

import (
	"net/http"
	"net/url"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores/amazon"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores/epic"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores/gog"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores/steam"
)

// RegistryConfig selects which connectors exist and how they are set up.
type RegistryConfig struct {
	// BaseURL is the public origin of the instance (GGL_BASE_URL). Steam
	// OpenID needs it for the return URL and realm, so Steam is registered
	// only when it is set.
	BaseURL string
	// SteamAPIKey is the instance-wide Web API key. Optional: accounts can
	// bring their own key (decision D11).
	SteamAPIKey string
	// HTTPClient overrides the connectors' client (tests).
	HTTPClient *http.Client
}

// Registry maps stores to their connectors.
type Registry struct {
	byStore map[stores.Store]stores.Connector
	steam   *steam.Connector
}

// NewRegistry builds the registry from configuration.
func NewRegistry(cfg RegistryConfig) *Registry {
	r := &Registry{byStore: map[stores.Store]stores.Connector{}}
	r.Register(gog.New(gog.Options{HTTPClient: cfg.HTTPClient}))
	r.Register(epic.New(epic.Options{HTTPClient: cfg.HTTPClient}))
	r.Register(amazon.New(amazon.Options{HTTPClient: cfg.HTTPClient}))
	if u, err := url.Parse(cfg.BaseURL); err == nil && u.Scheme != "" && u.Host != "" {
		r.Register(steam.New(steam.Options{
			HTTPClient: cfg.HTTPClient,
			APIKey:     cfg.SteamAPIKey,
			Realm:      u.Scheme + "://" + u.Host,
		}))
	}
	return r
}

// Register adds or replaces the connector for c.Store().
func (r *Registry) Register(c stores.Connector) {
	r.byStore[c.Store()] = c
	if sc, ok := c.(*steam.Connector); ok {
		r.steam = sc
	}
}

// Connector returns the connector for s.
func (r *Registry) Connector(s stores.Store) (stores.Connector, bool) {
	c, ok := r.byStore[s]
	return c, ok
}

// Steam returns the Steam connector, or nil when Steam is not available.
func (r *Registry) Steam() *steam.Connector { return r.steam }

// Stores lists the stores that can be linked, in display order.
func (r *Registry) Stores() []stores.Store {
	var out []stores.Store
	for _, s := range stores.All {
		if _, ok := r.byStore[s]; ok {
			out = append(out, s)
		}
	}
	return out
}
