// SPDX-License-Identifier: AGPL-3.0-or-later

package giveaways

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEpicPromotions(t *testing.T) {
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	const active = `"promotionalOffers":[{"promotionalOffers":[{"startDate":"2026-01-01T00:00:00Z","endDate":"2026-01-03T00:00:00Z","discountSetting":{"discountType":"PERCENTAGE","discountPercentage":0}}]}]`
	offer := func(title, kind, promo string, original, final int) string {
		return fmt.Sprintf(`{"id":%q,"title":%q,"offerType":%q,"productSlug":"example-game","namespace":"sandbox","items":[{"id":"catalog-item","namespace":"item-space"}],"price":{"totalPrice":{"originalPrice":%d,"discountPrice":%d}},"promotions":{%s}}`, title, title, kind, original, final, promo)
	}
	fixture := strings.Join([]string{
		offer("Example Game", "BASE_GAME", active, 1000, 0),
		offer("Up Next", "BASE_GAME", strings.Replace(active, "promotionalOffers", "upcomingPromotionalOffers", 1), 1000, 0),
		offer("Future", "BASE_GAME", strings.Replace(active, "2026-01-01T00:00:00Z", "2026-01-02T12:00:00Z", 1), 1000, 0),
		offer("Always Free", "BASE_GAME", active, 0, 0),
		offer("Paid", "BASE_GAME", active, 1000, 1),
		offer("Partial Promo", "BASE_GAME", strings.Replace(active, `"discountPercentage":0`, `"discountPercentage":25`, 1), 1000, 0),
		offer("Example Demo", "DEMO", active, 1000, 0),
		offer("Mystery Game", "OTHERS", active, 1000, 0),
	}, ",")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"data":{"Catalog":{"searchStore":{"elements":[%s]}}}}`, fixture)
	}))
	defer server.Close()
	src := Epic(true)
	src.endpoint, src.http.client, src.now = server.URL, server.Client(), func() time.Time { return at }
	items, err := src.Fetch(t.Context())
	if err != nil || len(items) != 1 || items[0].Title != "Example Game" || items[0].Games[0].IDs["epic"][0] != "item-space:catalog-item" {
		t.Fatalf("unexpected Epic items: %+v, %v", items, err)
	}
}

func TestEpicItemID(t *testing.T) {
	for _, tc := range []struct{ offer, namespace, item, want string }{
		{"sandbox", "item-space", "item", "item-space:item"},
		{"sandbox", "", "item", "sandbox:item"},
		{"sandbox", "item-space", "", ""},
		{"sandbox", "bad:space", "item", ""},
		{"", "", "item", ""},
	} {
		if got := epicItemID(tc.offer, tc.namespace, tc.item); got != tc.want {
			t.Errorf("epicItemID(%q, %q, %q) = %q, want %q", tc.offer, tc.namespace, tc.item, got, tc.want)
		}
	}
}

func TestLunaAnonymousSessionRetry(t *testing.T) {
	for _, reject := range []string{"401", "403", "csrf"} {
		t.Run(reject, func(t *testing.T) {
			var boot, calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("prime-gaming-language") != "en-US" {
					t.Error("missing fixed language")
				}
				switch r.URL.Path {
				case "/claims/home":
					n := boot.Add(1)
					http.SetCookie(w, &http.Cookie{Name: "session-id", Value: fmt.Sprint(n), Path: "/", Secure: true})
					_, _ = fmt.Fprintf(w, "<input value='%d' type='hidden' name='csrf-key'>", n)
				case "/graphql":
					n := calls.Add(1)
					var operation struct{ OperationName, Query string }
					cookie, cookieErr := r.Cookie("session-id")
					if err := json.NewDecoder(r.Body).Decode(&operation); err != nil ||
						operation.OperationName != "OffersContext_Offers_And_Items" || !strings.Contains(operation.Query, "FREE_GAMES") ||
						cookieErr != nil || cookie.Value != fmt.Sprint(n) || r.Header.Get("csrf-token") != fmt.Sprint(n) {
						t.Error("missing anonymous session or query")
					}
					if n == 1 {
						switch reject {
						case "401":
							w.WriteHeader(401)
						case "403":
							w.WriteHeader(403)
						default:
							_, _ = fmt.Fprint(w, `{"errors":[{"message":"Invalid CSRF token"}]}`)
						}
						return
					}
					_, _ = fmt.Fprint(w, `{"data":{"games":{"items":[
						{"id":"example-item","isFGWP":true,"assets":{"title":"Example Game","externalClaimLink":"https://gaming.amazon.com/example-epic/dp/item","cardMedia":{"defaultMedia":{"src1x":"https://m.media-amazon.com/example.jpg","type":"IMAGE"}}},"offers":[{"id":"example-offer","startTime":"2026-01-01T00:00:00Z","endTime":"2026-01-03T00:00:00Z"}]},
						{"id":"expired","isFGWP":true,"assets":{"title":"Expired","externalClaimLink":"https://gaming.amazon.com/example-gog/dp/item"},"offers":[{"startTime":"2025-01-01T00:00:00Z","endTime":"2026-01-01T00:00:00Z"}]},
						{"id":"not-prime","isFGWP":false,"assets":{"title":"Other","externalClaimLink":"https://gaming.amazon.com/example-aga/dp/item"},"offers":[{"startTime":"2026-01-01T00:00:00Z","endTime":"2026-01-03T00:00:00Z"}]}
					]}}}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			src := AmazonLuna(true)
			src.endpoint, src.http.client.Transport = server.URL+"/claims/home", server.Client().Transport
			src.now = func() time.Time { return time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC) }
			items, err := src.Fetch(t.Context())
			if err != nil || boot.Load() != 2 || calls.Load() != 2 || len(items) != 1 ||
				items[0].RedeemStore != "epic" || items[0].Requires != "prime" || items[0].Games[0].Banner == "" {
				t.Fatalf("items=%+v boot=%d calls=%d err=%v", items, boot.Load(), calls.Load(), err)
			}
		})
	}
}

func TestLunaRedirectRestriction(t *testing.T) {
	for _, target := range []string{"https://example.com/", "http://luna.amazon.nl/", "https://luna.amazon.co.uk.example.com/", "https://luna.amazon.nl:8443/", "https://user@luna.amazon.nl/"} {
		check := AmazonLuna(true).http.client.CheckRedirect
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		first, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://luna.amazon.com/claims/home", nil)
		if check(req, []*http.Request{first}) == nil {
			t.Errorf("allowed redirect to %s", target)
		}
	}
}

func TestLunaStore(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/example-epic/dp/id", "epic"},
		{"/claims/example-gog/dp/id", "gog"},
		{"/example-aga/dp/id", "amazon"},
		{"/example-other/dp/id", ""},
		{"/example/dp/id-epic", ""},
	} {
		if got := lunaStore(&url.URL{Path: tc.path}); got != tc.want {
			t.Errorf("lunaStore(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

type testSource struct {
	id    string
	fetch func(context.Context) ([]Item, error)
}

func (s testSource) Name() string                              { return s.id }
func (s testSource) Enabled() bool                             { return true }
func (s testSource) Fetch(ctx context.Context) ([]Item, error) { return s.fetch(ctx) }

func TestCatalogHonorsRetryAfter(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "3600")
		http.Error(w, "untrusted upstream body", http.StatusTooManyRequests)
	}))
	defer server.Close()
	src := Epic(true)
	src.endpoint, src.http.client.Transport = server.URL, server.Client().Transport
	for range 2 {
		_, err := src.Fetch(t.Context())
		if !errors.Is(err, errLimited) || strings.Contains(err.Error(), "untrusted") {
			t.Fatalf("fetch = %v", err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("requests during cooldown = %d", requests.Load())
	}
}

func TestLunaRejectsForeignBootstrapRedirect(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
	}))
	defer target.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer server.Close()
	src := AmazonLuna(true)
	src.endpoint, src.http.client.Transport = server.URL, server.Client().Transport
	if _, err := src.Fetch(t.Context()); !errors.Is(err, errCatalog) || hits.Load() != 0 {
		t.Fatalf("fetch = %v, redirected %d times", err, hits.Load())
	}
}
