// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package amazon

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// Live smoke tests hit the real Amazon hosts. Run with:
//
//	go test -tags live -run Live ./internal/stores/amazon
//
// GGL_AMAZON_LIVE_CREDS (a credentials JSON blob) additionally enables the
// authenticated library check. Nothing is logged.

func TestLiveRejectsBogusCode(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := New(Options{})
	ls, err := c.BeginLink(ctx, stores.BeginLinkRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.CompleteLink(ctx, stores.CompleteLinkRequest{
		PendingState: ls.PendingState,
		Input:        "https://www.amazon.com/?openid.oa2.authorization_code=ANbogusbogusbogusbogus",
	})
	if !errors.Is(err, stores.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestLiveRejectsBogusRefreshToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	blob := []byte(`{"v":1,"refresh_token":"Atnr|bogus","device_serial":"0123456789ABCDEF0123456789ABCDEF"}`)
	_, err := New(Options{}).FetchLibrary(ctx, stores.AccountRef{}, blob)
	if !errors.Is(err, stores.ErrNeedsReauth) {
		t.Fatalf("err = %v, want ErrNeedsReauth", err)
	}
}

func TestLiveRejectsBogusAccessToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cr := credentials{V: 1, AccessToken: "Atna|bogus", DeviceSerial: "0123456789ABCDEF0123456789ABCDEF"}
	if _, err := New(Options{}).listEntitlements(ctx, cr); !errors.Is(err, errUnauthorized) {
		t.Fatalf("err = %v, want errUnauthorized", err)
	}
}

func TestLiveLibrary(t *testing.T) {
	blob := os.Getenv("GGL_AMAZON_LIVE_CREDS")
	if blob == "" {
		t.Skip("GGL_AMAZON_LIVE_CREDS not set")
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
	t.Logf("items: %d, with cover: %d, credentials refreshed: %v", len(res.Items), covers, res.Credentials != nil)
}
