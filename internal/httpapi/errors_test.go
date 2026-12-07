// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
)

func TestFailRequestMapsBusyHasherTo503WithRetryAfter(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	failRequest(slog.New(slog.NewTextHandler(io.Discard, nil)), rec, req, fmt.Errorf("wrapped: %w", auth.ErrHasherBusy))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	if body := rec.Body.String(); !strings.Contains(body, `"server_busy"`) || strings.Contains(body, "hasher") {
		t.Fatalf("body = %s", body)
	}
}
