// SPDX-License-Identifier: AGPL-3.0-or-later

package amazon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

const (
	maxSmallBody = 1 << 20  // token and registration responses
	maxLargeBody = 32 << 20 // entitlement pages
)

var (
	// errUnauthorized marks a 401 or 403 from an authenticated endpoint.
	errUnauthorized = errors.New("amazon: unauthorized")
	// errRejected marks a 400 (bad code, revoked token, invalid value).
	errRejected = errors.New("amazon: request rejected")
)

// upstreamf wraps ErrUpstream with a short, safe description.
func upstreamf(op, msg string) error {
	return fmt.Errorf("%s: %s: %w", op, msg, stores.ErrUpstream)
}

// readBody reads at most limit bytes and fails when the body is larger.
func readBody(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("response too large")
	}
	return b, nil
}

// postJSON POSTs body as JSON and decodes a 200 response into out. Errors
// never contain the URL, tokens or body text.
func (c *Connector) postJSON(ctx context.Context, op, rawURL string, headers http.Header, body any, limit int64, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return upstreamf(op, "bad request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(b))
	if err != nil {
		return upstreamf(op, "bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		req.Header[k] = v
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return requestError(ctx, op)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errUnauthorized
	case resp.StatusCode == http.StatusBadRequest:
		return errRejected
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%s: %w", op, stores.ErrRateLimited)
	case resp.StatusCode != http.StatusOK:
		return stores.UpstreamError(op, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	data, err := readBody(resp.Body, limit)
	if err != nil {
		return requestError(ctx, op)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return upstreamf(op, "malformed response")
	}
	return nil
}
