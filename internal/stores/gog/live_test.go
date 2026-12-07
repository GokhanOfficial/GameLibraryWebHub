// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package gog

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// Live smoke tests hit the real GOG hosts. Run with:
//
//	go test -tags live -run Live ./internal/stores/gog
//
// GGL_GOG_LIVE_CREDS (a credentials JSON blob) and GGL_GOG_LIVE_USER_ID
// additionally enable the authenticated library check. Nothing is logged.

func TestLiveRejectsBogusCode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := New(Options{}).CompleteLink(ctx, stores.CompleteLinkRequest{Input: "bogus-code-0000000000"})
	if !errors.Is(err, stores.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestLivePublicArtwork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := New(Options{})
	prods, err := c.fetchProducts(ctx, []string{"1207658924"})
	if err != nil || prods["1207658924"].GameType != "game" {
		t.Fatalf("products: %v %+v", err, prods["1207658924"])
	}
	it := buildItem("1207658924", prods["1207658924"])
	c.enrichOne(ctx, &it)
	if it.CoverURL == "" || it.HeroURL == "" {
		t.Fatalf("artwork missing: %q %q", it.CoverURL, it.HeroURL)
	}
}

func TestLiveLibrary(t *testing.T) {
	blob, user := os.Getenv("GGL_GOG_LIVE_CREDS"), os.Getenv("GGL_GOG_LIVE_USER_ID")
	if blob == "" || user == "" {
		t.Skip("GGL_GOG_LIVE_CREDS / GGL_GOG_LIVE_USER_ID not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := New(Options{}).FetchLibrary(ctx, stores.AccountRef{ExternalID: user}, []byte(blob))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("items: %d, credentials rotated: %v", len(res.Items), res.Credentials != nil)
}
