// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	stdsync "sync"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/accounts"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/config"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/crypto"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/httpapi"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/imgproxy"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/library"
	syncsvc "github.com/GokhanOfficial/GeekGameLibrary/internal/sync"
)

// storeServices is the wiring of the library, store account, sync and image
// proxy services.
type storeServices struct {
	deps httpapi.StoreDeps
	sync *syncsvc.Service
}

func newStoreServices(conn *sql.DB, cfg config.Config, keys crypto.Keys, log *slog.Logger) (storeServices, error) {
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

	syncSvc := syncsvc.New(syncsvc.Options{
		DB: conn, Sealer: sealer, Registry: registry, Log: log, Interval: cfg.SyncInterval,
	})
	signer := imgproxy.NewSigner(keys.ImageSigning)
	return storeServices{
		sync: syncSvc,
		deps: httpapi.StoreDeps{
			Library:  library.New(conn, signer, nil),
			Accounts: accounts.New(accounts.Options{DB: conn, Registry: registry, Sync: syncSvc, Sealer: sealer, BaseURL: cfg.BaseURL, Log: log}),
			Sync:     syncSvc,
			Images:   imgproxy.NewHandler(imgproxy.Options{Signer: signer, Log: log}),
		},
	}, nil
}

// start runs the sync scheduler until ctx is canceled; bg is waited on by the
// caller before the database closes.
func (s storeServices) start(ctx context.Context, bg *stdsync.WaitGroup) {
	bg.Go(func() { s.sync.Run(ctx, time.Minute) })
}
