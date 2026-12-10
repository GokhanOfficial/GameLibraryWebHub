// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	stdsync "sync"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/accounts"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/config"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/crypto"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/giveaways"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/httpapi"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/igdb"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/imgproxy"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/itad"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/library"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/matching"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/settings"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/steamgriddb"
	syncsvc "github.com/GokhanOfficial/GeekGameLibrary/internal/sync"
)

// storeServices is the wiring of the library, store account, sync and image
// proxy services.
type storeServices struct {
	deps httpapi.StoreDeps
	sync *syncsvc.Service
	// matching runs the IGDB backfill and metadata refresh.
	matching *matching.Service
}

func newStoreServices(conn *sql.DB, cfg config.Config, keys crypto.Keys, set *settings.Service, log *slog.Logger) (storeServices, error) {
	sealer, err := crypto.NewSealer(keys.TokenEncryption)
	if err != nil {
		return storeServices{}, fmt.Errorf("token sealer: %w", err)
	}
	registry := syncsvc.NewRegistry(syncsvc.RegistryConfig{BaseURL: cfg.BaseURL, SteamAPIKey: cfg.SteamAPIKey})
	switch {
	case registry.Steam() == nil:
		log.Warn("Steam linking is disabled: set GGL_BASE_URL to the public URL of this instance")
	case cfg.SteamAPIKey == "":
		log.Warn("GGL_STEAM_API_KEY is not set: Steam libraries can only sync with a per-account API key")
	}

	signer := imgproxy.NewSigner(keys.ImageSigning)
	igdbClient := igdb.New(igdb.Options{ClientID: cfg.IGDBClientID, ClientSecret: cfg.IGDBClientSecret})
	sgdbClient := steamgriddb.New(steamgriddb.Options{APIKey: cfg.SteamGridDBAPIKey})
	lib := library.New(conn, signer, nil)
	enabled := cfg.EnabledGiveawaySources()
	var itadClient *itad.Client
	if slices.Contains(enabled, "itad") {
		itadClient = itad.New(itad.Options{APIKey: cfg.ITADAPIKey})
	}
	deals := giveaways.New(giveaways.Options{DB: conn, Client: itadClient, Library: lib, Signer: signer, Log: log,
		Sources: []giveaways.Source{
			giveaways.Epic(slices.Contains(enabled, "epic")),
			giveaways.AmazonLuna(slices.Contains(enabled, "amazon_luna")),
		},
	})
	matcher := matching.NewService(matching.Options{DB: conn, IGDB: igdbClient, SteamGridDB: sgdbClient, Signer: signer, Log: log})

	// The interval is read from the settings service at every scheduling
	// decision, so an admin-panel change applies without a restart (D20).
	syncSvc := syncsvc.New(syncsvc.Options{
		DB: conn, Sealer: sealer, Registry: registry, Log: log, Matcher: matcher,
		IntervalFunc: func(ctx context.Context) time.Duration {
			d, err := set.Duration(ctx, settings.KeySyncInterval)
			if err != nil {
				log.WarnContext(ctx, "sync: reading the sync interval failed, using the default", "err", err)
				return syncsvc.DefaultInterval
			}
			return d
		},
	})
	return storeServices{
		sync:     syncSvc,
		matching: matcher,
		deps: httpapi.StoreDeps{
			Library:   lib,
			Giveaways: deals,
			Accounts:  accounts.New(accounts.Options{DB: conn, Registry: registry, Sync: syncSvc, Sealer: sealer, BaseURL: cfg.BaseURL, Log: log}),
			Sync:      syncSvc,
			Matching:  matcher,
			Images:    imgproxy.NewHandler(imgproxy.Options{Signer: signer, Log: log}),
		},
	}, nil
}

// start runs the sync scheduler until ctx is canceled; bg is waited on by the
// caller before the database closes.
func (s storeServices) start(ctx context.Context, bg *stdsync.WaitGroup) {
	bg.Go(func() { s.sync.Run(ctx, time.Minute) })
	bg.Go(func() { s.matching.Run(ctx) })
	if s.deps.Giveaways.Configured() {
		bg.Go(func() { s.deps.Giveaways.Run(ctx) })
	}
}
