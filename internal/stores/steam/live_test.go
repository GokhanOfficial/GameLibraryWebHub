// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package steam

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// TestLiveFetchLibrary talks to the real Steam API. Run it manually:
//
//	GGL_STEAM_API_KEY=... STEAM_TEST_ID=7656119... go test -tags live -run Live -v ./internal/stores/steam
func TestLiveFetchLibrary(t *testing.T) {
	key, id := os.Getenv("GGL_STEAM_API_KEY"), os.Getenv("STEAM_TEST_ID")
	if key == "" || id == "" {
		t.Skip("GGL_STEAM_API_KEY and STEAM_TEST_ID not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := New(Options{APIKey: key})
	res, err := c.FetchLibrary(ctx, stores.AccountRef{ExternalID: id}, nil)
	if err != nil {
		t.Fatalf("FetchLibrary: %v", err)
	}
	t.Logf("items: %d", len(res.Items))
	for i, it := range res.Items {
		if i >= 3 {
			break
		}
		t.Logf("%s %q cover=%s hero=%s", it.ProductID, it.Title, it.CoverURL, it.HeroURL)
	}
}
