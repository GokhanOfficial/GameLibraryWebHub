// SPDX-License-Identifier: AGPL-3.0-or-later

package amazon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// TestRefusesRedirectToAnotherHost: Go drops Authorization on a cross-host
// redirect but forwards custom headers, so the connector's client must not
// follow such a redirect at all.
func TestRefusesRedirectToAnotherHost(t *testing.T) {
	var leaked atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/stolen", http.StatusTemporaryRedirect)
	}))
	defer store.Close()

	c := New(Options{HTTPClient: &http.Client{}})
	err := c.postJSON(context.Background(), "test", store.URL+"/go", http.Header{"X-Amzn-Token": {"SECRET-TOKEN"}}, map[string]any{}, maxSmallBody, nil)
	if err == nil {
		t.Fatal("a cross-host redirect was followed")
	}
	if leaked.Load() != 0 {
		t.Fatalf("the redirect target received %d request(s) carrying the X-Amzn-Token header", leaked.Load())
	}
}

func TestInjectedClientsAreProtectedToo(t *testing.T) {
	// The default client and a caller-supplied one both get the policy.
	for name, hc := range map[string]*http.Client{"default": nil, "supplied": {}} {
		c := New(Options{HTTPClient: hc})
		if c.hc.CheckRedirect == nil {
			t.Errorf("%s client has no CheckRedirect", name)
		}
	}
}
