// SPDX-License-Identifier: AGPL-3.0-or-later

package stores

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// redirectPair starts a "store" server that redirects /go to target, and a
// target server that records what reaches it.
func redirectPair(t *testing.T, targetPath string) (store *httptest.Server, hits *atomic.Int32, gotSecret *atomic.Value) {
	t.Helper()
	hits, gotSecret = new(atomic.Int32), new(atomic.Value)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotSecret.Store(r.Header.Get("x-webapi-key") + r.Header.Get("x-amzn-token"))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)
	var storeURL string
	store = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/go":
			http.Redirect(w, r, other.URL+targetPath, http.StatusFound)
		case "/self":
			http.Redirect(w, r, storeURL+"/ok", http.StatusFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	storeURL = store.URL
	t.Cleanup(store.Close)
	return store, hits, gotSecret
}

func TestProtectClientRefusesCrossHostRedirects(t *testing.T) {
	store, hits, _ := redirectPair(t, "/stolen")
	c := ProtectClient(&http.Client{})
	req, _ := http.NewRequest(http.MethodGet, store.URL+"/go", nil)
	req.Header.Set("x-webapi-key", "SECRET")
	resp, err := c.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatalf("cross-host redirect followed: %d", resp.StatusCode)
	}
	if !errors.Is(err, ErrRedirectRefused) {
		t.Fatalf("error = %v, want ErrRedirectRefused", err)
	}
	if hits.Load() != 0 {
		t.Fatal("the redirect target received a request")
	}
}

func TestProtectClientAllowsSameHostRedirects(t *testing.T) {
	store, _, _ := redirectPair(t, "/x")
	c := ProtectClient(&http.Client{})
	resp, err := c.Get(store.URL + "/self")
	if err != nil {
		t.Fatalf("same-host redirect refused: %v", err)
	}
	_ = resp.Body.Close()
}

func TestProtectClientRefusesSchemeChangeOnSameHost(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "http://api.example.com/x", nil)
	via, _ := http.NewRequest(http.MethodGet, "https://api.example.com/x", nil)
	if err := RefuseCrossOriginRedirect(req, []*http.Request{via}); !errors.Is(err, ErrRedirectRefused) {
		t.Fatalf("https -> http downgrade = %v", err)
	}
	req.URL.Scheme, req.URL.Host = "https", "api.example.com:8443"
	if err := RefuseCrossOriginRedirect(req, []*http.Request{via}); !errors.Is(err, ErrRedirectRefused) {
		t.Fatalf("port change = %v", err)
	}
	req.URL.Host = "API.example.com"
	if err := RefuseCrossOriginRedirect(req, []*http.Request{via}); err != nil {
		t.Fatalf("same origin, different case = %v", err)
	}
	req.URL.Host = "api.example.com:443" // explicit default port is the same origin
	if err := RefuseCrossOriginRedirect(req, []*http.Request{via}); err != nil {
		t.Fatalf("explicit default port = %v", err)
	}
}

func TestProtectClientKeepsExistingPolicyAndDoesNotMutateInput(t *testing.T) {
	var called atomic.Int32
	in := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		called.Add(1)
		return http.ErrUseLastResponse
	}}
	out := ProtectClient(in)
	if out == in {
		t.Fatal("ProtectClient must return a copy")
	}
	store, _, _ := redirectPair(t, "/x")
	resp, err := out.Get(store.URL + "/self")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if called.Load() != 1 {
		t.Fatalf("the original CheckRedirect ran %d times, want 1", called.Load())
	}
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("original policy (stop at the 302) lost: %d", resp.StatusCode)
	}
	if ProtectClient(nil) == nil {
		t.Fatal("nil client must yield a protected default client")
	}
}

func TestProtectClientLimitsRedirectChains(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path+"x", http.StatusFound)
	}))
	defer srv.Close()
	if resp, err := ProtectClient(&http.Client{}).Get(srv.URL + "/"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("endless same-host redirects must stop")
	}
}
