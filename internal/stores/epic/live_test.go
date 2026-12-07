// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package epic

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// Live smoke tests hit the real Epic hosts. Run with:
//
//	go test -tags live -run Live ./internal/stores/epic
//
// GGL_EPIC_LIVE_CREDS (a credentials JSON blob) additionally enables the
// authenticated library check. Nothing is logged.

func TestLiveRejectsBogusCode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := New(Options{}).CompleteLink(ctx, stores.CompleteLinkRequest{Input: "00000000000000000000000000000000"})
	if !errors.Is(err, stores.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestLiveRejectsBogusRefreshToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	blob := []byte(`{"v":1,"refresh_token":"bogus-refresh-token-0000000000"}`)
	res, err := New(Options{}).FetchLibrary(ctx, stores.AccountRef{}, blob)
	if !errors.Is(err, stores.ErrNeedsReauth) || res.Credentials != nil {
		t.Fatalf("err = %v, want ErrNeedsReauth", err)
	}
}

// TestLivePublicCatalog checks the catalog shape and artwork selection with
// an anonymous client_credentials token (no account involved).
func TestLivePublicCatalog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := New(Options{})
	tr, err := c.token(ctx, "anonymous token", url.Values{"grant_type": {"client_credentials"}})
	if err != nil {
		t.Fatal(err)
	}
	const ns, id = "fn", "4fe75bbc5a674f4f9b356b5c90567da5" // Fortnite
	got, err := c.catalogBatch(ctx, tr.AccessToken, catalogJob{ns, []string{id, "00000000000000000000000000000000"}})
	if err != nil {
		t.Fatal(err)
	}
	ci, ok := got[id]
	if !ok || len(got) != 1 || !isGame(ci) {
		t.Fatalf("catalog: %d items, game=%v", len(got), isGame(ci))
	}
	it := buildItem(owned{ns, id, "Fortnite"}, ci)
	if it.Title == "" || it.CoverURL == "" || it.HeroURL == "" {
		t.Fatalf("item incomplete: %q %q %q", it.Title, it.CoverURL, it.HeroURL)
	}
}

func TestLiveLibrary(t *testing.T) {
	blob := os.Getenv("GGL_EPIC_LIVE_CREDS")
	if blob == "" {
		t.Skip("GGL_EPIC_LIVE_CREDS not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := New(Options{}).FetchLibrary(ctx, stores.AccountRef{}, []byte(blob))
	if err != nil {
		t.Fatal(err)
	}
	covers := 0
	for _, it := range res.Items {
		if it.CoverURL != "" {
			covers++
		}
	}
	t.Logf("items: %d, with cover: %d, credentials rotated: %v", len(res.Items), covers, res.Credentials != nil)
}
