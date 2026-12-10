// SPDX-License-Identifier: AGPL-3.0-or-later

// Package steamgriddb is a small client for the SteamGridDB v2 API. It fetches
// horizontal banner grids (920x430 or 460x215, static only) by Steam AppID or
// by game title search.
//
// The client paces requests, retries once on 429, caps response sizes, never
// follows redirects to another origin and returns errors that are safe to log
// and never carry response bodies or credentials. The default transport dials
// IPv4 (tcp4) because SteamGridDB's Cloudflare edge currently returns empty
// 200 text/html responses on API v2 over IPv6 from dual-stack hosts.
package steamgriddb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/stores"
)

// Defaults.
const (
	DefaultAPIBase   = "https://www.steamgriddb.com/api/v2"
	DefaultInterval  = 150 * time.Millisecond
	DefaultTimeout   = 20 * time.Second
	maxResponseBytes = 2 << 20
	rateLimitRetry   = 2 * time.Second
	steamBatchSize   = 25
	gridQuery        = "dimensions=920x430,460x215&types=static&nsfw=false&humor=false&epilepsy=false&limit=5"
)

// Errors. Messages are safe to log; wrapped details never hold response bodies
// or credentials.
var (
	ErrNotConfigured = errors.New("steamgriddb: API key is not configured")
	ErrAuth          = errors.New("steamgriddb: API key was rejected")
	ErrRateLimited   = errors.New("steamgriddb: rate limited")
	ErrUpstream      = errors.New("steamgriddb: unexpected response")
)

// Options configures a Client.
type Options struct {
	APIKey string
	// HTTPClient overrides the transport (tests). Redirects to another origin
	// are refused whatever client is given.
	HTTPClient *http.Client
	// APIBase overrides the v2 API base URL (tests).
	APIBase string
	// Interval is the minimum spacing between requests (default DefaultInterval).
	Interval time.Duration
}

// Client talks to SteamGridDB v2. It is safe for concurrent use.
type Client struct {
	apiKey   string
	http     *http.Client
	apiBase  string
	interval time.Duration

	slotMu sync.Mutex
	next   time.Time
}

// New returns a client. With an empty API key it is valid, Configured reports
// false and every call returns ErrNotConfigured.
func New(o Options) *Client {
	c := &Client{
		apiKey:   strings.TrimSpace(o.APIKey),
		apiBase:  strings.TrimRight(o.APIBase, "/"),
		interval: o.Interval,
	}
	if c.apiBase == "" {
		c.apiBase = DefaultAPIBase
	}
	if c.interval <= 0 {
		c.interval = DefaultInterval
	}
	hc := o.HTTPClient
	if hc == nil {
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		}
		hc = &http.Client{Timeout: DefaultTimeout, Transport: tr}
	} else {
		cp := *hc
		hc = &cp
	}
	hc.CheckRedirect = stores.RefuseCrossOriginRedirect
	c.http = hc
	return c
}

// Configured reports whether an API key is set.
func (c *Client) Configured() bool {
	return c != nil && c.apiKey != ""
}

type gridItem struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type gridSingleResp struct {
	Success bool       `json:"success"`
	Data    []gridItem `json:"data"`
}

type gridBatchEntry struct {
	Success bool            `json:"success"`
	Status  int             `json:"status"`
	Data    json.RawMessage `json:"data"`
}

type gridBatchResp struct {
	Success bool             `json:"success"`
	Data    []gridBatchEntry `json:"data"`
}

type searchGame struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Verified bool   `json:"verified"`
}

type searchResp struct {
	Success bool         `json:"success"`
	Data    []searchGame `json:"data"`
}

// BannersBySteamIDs returns the top-ranked static horizontal grid URL (920x430
// or 460x215) for each known Steam AppID. AppIDs SteamGridDB does not know or
// that have no matching grid are omitted from the returned map.
func (c *Client) BannersBySteamIDs(ctx context.Context, appIDs []string) (map[string]string, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	uniq := make([]string, 0, len(appIDs))
	seen := make(map[string]bool, len(appIDs))
	for _, raw := range appIDs {
		id := cleanSteamID(raw)
		if id != "" && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	out := make(map[string]string, len(uniq))
	for start := 0; start < len(uniq); start += steamBatchSize {
		chunk := uniq[start:min(start+steamBatchSize, len(uniq))]
		if err := c.fetchSteamChunk(ctx, chunk, out); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (c *Client) fetchSteamChunk(ctx context.Context, chunk []string, out map[string]string) error {
	endpoint := c.apiBase + "/grids/steam/" + strings.Join(chunk, ",") + "?" + gridQuery
	body, status, err := c.get(ctx, endpoint, len(chunk) > 1)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return nil
	}
	if len(chunk) == 1 {
		var resp gridSingleResp
		if err := json.Unmarshal(body, &resp); err != nil {
			return fmt.Errorf("steamgriddb: grids/steam: malformed response: %w", ErrUpstream)
		}
		if u := pickGrid(resp.Data); u != "" {
			out[chunk[0]] = u
		}
		return nil
	}
	var resp gridBatchResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("steamgriddb: grids/steam batch: malformed response: %w", ErrUpstream)
	}
	for i, entry := range resp.Data {
		if i >= len(chunk) || !entry.Success || len(entry.Data) == 0 {
			continue
		}
		var items []gridItem
		if err := json.Unmarshal(entry.Data, &items); err != nil {
			return fmt.Errorf("steamgriddb: grids/steam batch: malformed response: %w", ErrUpstream)
		}
		if u := pickGrid(items); u != "" {
			out[chunk[i]] = u
		}
	}
	return nil
}

// BannerByTitle searches SteamGridDB by game title and returns the top-ranked
// static horizontal grid URL when an exact normalized-title match exists. It
// returns ("", nil) when no confident match or grid exists.
func (c *Client) BannerByTitle(ctx context.Context, title string) (string, error) {
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	want := normKey(title)
	if want == "" {
		return "", nil
	}
	endpoint := c.apiBase + "/search/autocomplete/" + url.PathEscape(strings.TrimSpace(title))
	body, status, err := c.get(ctx, endpoint, false)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", nil
	}
	var sr searchResp
	if err := json.Unmarshal(body, &sr); err != nil {
		return "", fmt.Errorf("steamgriddb: search: malformed response: %w", ErrUpstream)
	}
	var gameID int64
	for _, g := range sr.Data {
		if g.ID <= 0 || normKey(g.Name) != want {
			continue
		}
		if g.Verified {
			gameID = g.ID
			break
		}
		if gameID == 0 {
			gameID = g.ID
		}
	}
	if gameID == 0 {
		return "", nil
	}
	gEndpoint := c.apiBase + "/grids/game/" + strconv.FormatInt(gameID, 10) + "?" + gridQuery
	gBody, gStatus, err := c.get(ctx, gEndpoint, false)
	if err != nil {
		return "", err
	}
	if gStatus == http.StatusNotFound {
		return "", nil
	}
	var gr gridSingleResp
	if err := json.Unmarshal(gBody, &gr); err != nil {
		return "", fmt.Errorf("steamgriddb: grids/game: malformed response: %w", ErrUpstream)
	}
	return pickGrid(gr.Data), nil
}

func pickGrid(items []gridItem) string {
	for _, it := range items {
		if validCDNURL(it.URL) {
			return it.URL
		}
	}
	return ""
}

func validCDNURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Path == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "cdn2.steamgriddb.com" || host == "cdn.steamgriddb.com"
}

func cleanSteamID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 20 {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (c *Client) waitSlot(ctx context.Context) error {
	c.slotMu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if c.next.After(now) {
		wait = c.next.Sub(now)
		c.next = c.next.Add(c.interval)
	} else {
		c.next = now.Add(c.interval)
	}
	c.slotMu.Unlock()
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) get(ctx context.Context, endpoint string, allowMultiStatus bool) ([]byte, int, error) {
	for attempt := range 2 {
		if err := c.waitSlot(ctx); err != nil {
			return nil, 0, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, 0, fmt.Errorf("steamgriddb: build request: %w", ErrUpstream)
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "GeekGameLibrary/1.0")

		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			return nil, 0, fmt.Errorf("steamgriddb: request failed: %w", ErrUpstream)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, resp.StatusCode, fmt.Errorf("steamgriddb: read response: %w", ErrUpstream)
		}
		if len(body) > maxResponseBytes {
			return nil, resp.StatusCode, fmt.Errorf("steamgriddb: response too large: %w", ErrUpstream)
		}
		switch resp.StatusCode {
		case http.StatusOK:
			if len(body) == 0 {
				return nil, resp.StatusCode, fmt.Errorf("steamgriddb: empty response body: %w", ErrUpstream)
			}
			return body, resp.StatusCode, nil
		case http.StatusMultiStatus:
			if !allowMultiStatus {
				return nil, resp.StatusCode, fmt.Errorf("steamgriddb: status %d: %w", resp.StatusCode, ErrUpstream)
			}
			if len(body) == 0 {
				return nil, resp.StatusCode, fmt.Errorf("steamgriddb: empty response body: %w", ErrUpstream)
			}
			return body, resp.StatusCode, nil
		case http.StatusNotFound:
			return body, resp.StatusCode, nil
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, resp.StatusCode, ErrAuth
		case http.StatusTooManyRequests:
			if attempt == 0 {
				wait := retryAfter(resp.Header.Get("Retry-After"))
				t := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					t.Stop()
					return nil, resp.StatusCode, ctx.Err()
				case <-t.C:
					continue
				}
			}
			return nil, resp.StatusCode, ErrRateLimited
		default:
			return nil, resp.StatusCode, fmt.Errorf("steamgriddb: status %d: %w", resp.StatusCode, ErrUpstream)
		}
	}
	return nil, 0, ErrRateLimited
}

func retryAfter(h string) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && secs > 0 && secs <= 30 {
		return time.Duration(secs) * time.Second
	}
	return rateLimitRetry
}
