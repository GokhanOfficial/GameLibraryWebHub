// SPDX-License-Identifier: AGPL-3.0-or-later

package steamgriddb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnconfigured(t *testing.T) {
	c := New(Options{})
	if c.Configured() {
		t.Fatal("expected Configured() == false")
	}
	if _, err := c.BannersBySteamIDs(context.Background(), []string{"400"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("got %v, want ErrNotConfigured", err)
	}
	if _, err := c.BannerByTitle(context.Background(), "Portal"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("got %v, want ErrNotConfigured", err)
	}
}

func TestBannersBySteamIDsSingleAndBatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/grids/steam/400":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"url":"https://evil.example.com/bad.png","width":920,"height":430},{"url":"https://cdn2.steamgriddb.com/grid/portal.png","width":460,"height":215}]}`))
		case "/grids/steam/292030,400":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"success":true,"status":200,"data":[{"url":"https://cdn2.steamgriddb.com/grid/w3.png","width":920,"height":430}]},{"success":false,"status":404,"data":[]}]}`))
		case "/grids/steam/999999":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"status":404}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Options{APIKey: "test-key", APIBase: srv.URL, HTTPClient: srv.Client(), Interval: time.Millisecond})

	// Single Steam ID skips untrusted host and picks cdn2.steamgriddb.com.
	got, err := c.BannersBySteamIDs(context.Background(), []string{"400", "not-a-number", "400"})
	if err != nil {
		t.Fatal(err)
	}
	if got["400"] != "https://cdn2.steamgriddb.com/grid/portal.png" {
		t.Fatalf("single got %q", got["400"])
	}

	// Batch Steam IDs handles partial 404 entries cleanly.
	got, err = c.BannersBySteamIDs(context.Background(), []string{"292030", "400"})
	if err != nil {
		t.Fatal(err)
	}
	if got["292030"] != "https://cdn2.steamgriddb.com/grid/w3.png" {
		t.Fatalf("batch 292030 got %q", got["292030"])
	}
	if _, ok := got["400"]; ok {
		t.Fatalf("expected missing 400 in batch, got %q", got["400"])
	}

	// Unknown single Steam ID returns empty map, no error.
	got, err = c.BannersBySteamIDs(context.Background(), []string{"999999"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty map, got %v", got)
	}
}

func TestBannersBySteamIDsMultiStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/grids/steam/292030,999999":
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`{"success":true,"data":[{"success":true,"status":200,"data":[{"url":"https://cdn2.steamgriddb.com/grid/w3.png","width":920,"height":430}]},{"success":false,"status":404,"errors":["Game not found"]}]}`))
		case "/grids/steam/100,200":
			w.WriteHeader(http.StatusMultiStatus)
		case "/grids/steam/400":
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Options{APIKey: "test-key", APIBase: srv.URL, HTTPClient: srv.Client(), Interval: time.Millisecond})

	got, err := c.BannersBySteamIDs(context.Background(), []string{"292030", "999999"})
	if err != nil {
		t.Fatalf("unexpected error on 207 batch response: %v", err)
	}
	if got["292030"] != "https://cdn2.steamgriddb.com/grid/w3.png" {
		t.Fatalf("292030 got %q, want grid URL", got["292030"])
	}
	if _, ok := got["999999"]; ok {
		t.Fatalf("expected failed id 999999 to be absent, got %q", got["999999"])
	}

	// Empty 207 batch body is rejected as ErrUpstream.
	if _, err := c.BannersBySteamIDs(context.Background(), []string{"100", "200"}); !errors.Is(err, ErrUpstream) {
		t.Fatalf("empty 207 got %v, want ErrUpstream", err)
	}

	// Single-ID endpoints still reject 207 as ErrUpstream.
	if _, err := c.BannersBySteamIDs(context.Background(), []string{"400"}); !errors.Is(err, ErrUpstream) {
		t.Fatalf("single-id 207 got %v, want ErrUpstream", err)
	}
}

func TestBannerByTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/autocomplete/Hades":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":1,"name":"Hades II","verified":true},{"id":2,"name":"Hades","verified":false},{"id":3,"name":"Hades","verified":true}]}`))
		case "/grids/game/3":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"url":"https://cdn2.steamgriddb.com/grid/hades.png","width":920,"height":430}]}`))
		case "/search/autocomplete/Unknown Game":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":9,"name":"Completely Different","verified":true}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(Options{APIKey: "k", APIBase: srv.URL, HTTPClient: srv.Client(), Interval: time.Millisecond})

	u, err := c.BannerByTitle(context.Background(), "Hades")
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://cdn2.steamgriddb.com/grid/hades.png" {
		t.Fatalf("got %q", u)
	}

	u, err = c.BannerByTitle(context.Background(), "Unknown Game")
	if err != nil {
		t.Fatal(err)
	}
	if u != "" {
		t.Fatalf("expected empty url for non-exact match, got %q", u)
	}
}

func TestAuthAndRateLimit(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/grids/steam/1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":[{"url":"https://cdn2.steamgriddb.com/grid/ok.png","width":920,"height":430}]}`))
	}))
	defer srv.Close()

	c := New(Options{APIKey: "k", APIBase: srv.URL, HTTPClient: srv.Client(), Interval: time.Millisecond})

	if _, err := c.BannersBySteamIDs(context.Background(), []string{"1"}); !errors.Is(err, ErrAuth) {
		t.Fatalf("got %v, want ErrAuth", err)
	}

	got, err := c.BannersBySteamIDs(context.Background(), []string{"2"})
	if err != nil {
		t.Fatal(err)
	}
	if got["2"] != "https://cdn2.steamgriddb.com/grid/ok.png" {
		t.Fatalf("got %q after retry", got["2"])
	}
}
