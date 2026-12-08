// SPDX-License-Identifier: AGPL-3.0-or-later

package imgproxy

import (
	"net/http"
	"testing"
	"time"
)

func TestDefaultConcurrencyAndConnectionReuse(t *testing.T) {
	h := NewHandler(Options{Signer: NewSigner(make([]byte, 32))})
	if got := cap(h.sem); got != 32 {
		t.Errorf("concurrent fetches = %d, want 32", got)
	}
	tr, ok := h.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("default transport is %T", h.client.Transport)
	}
	if tr.MaxIdleConns != 64 || tr.MaxIdleConnsPerHost != 16 || !tr.ForceAttemptHTTP2 {
		t.Errorf("idle %d, per host %d, http2 %v", tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.ForceAttemptHTTP2)
	}
	if tr.Proxy != nil || tr.DialContext == nil || h.client.Timeout != DefaultTimeout || tr.ResponseHeaderTimeout != 30*time.Second {
		t.Error("the guarded dialer and timeouts must stay in place")
	}
}
