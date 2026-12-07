// SPDX-License-Identifier: AGPL-3.0-or-later

package gog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

const (
	maxSmallBody = 1 << 20  // token and profile responses
	maxLargeBody = 16 << 20 // product batches and library pages
)

// errUnauthorized marks a 401 from an authenticated endpoint. The library
// code maps it to ErrNeedsReauth after trying one token refresh.
var errUnauthorized = errors.New("gog: unauthorized")

// errNotFound marks a 404.
var errNotFound = errors.New("gog: not found")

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

// getJSON GETs url (with an optional bearer token) and decodes the JSON body
// into out. Errors never contain the URL, token or body text.
func (c *Connector) getJSON(ctx context.Context, op, rawURL, bearer string, limit int64, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return upstreamf(op, "bad request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return requestError(ctx, op)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errUnauthorized
	case resp.StatusCode == http.StatusNotFound:
		return errNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("%s: %w", op, stores.ErrRateLimited)
	case resp.StatusCode != http.StatusOK:
		return stores.UpstreamError(op, resp.StatusCode)
	}
	body, err := readBody(resp.Body, limit)
	if err != nil {
		return requestError(ctx, op)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return upstreamf(op, "malformed response")
	}
	return nil
}
