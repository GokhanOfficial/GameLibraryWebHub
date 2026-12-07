// SPDX-License-Identifier: AGPL-3.0-or-later

package imgproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Limits and defaults. Tests override them through Options.
const (
	DefaultMaxBytes       = 15 << 20
	DefaultTimeout        = 30 * time.Second
	DefaultMaxRedirects   = 3
	DefaultMaxConcurrent  = 16
	DefaultAcquireTimeout = 5 * time.Second

	cacheControl = "public, max-age=2592000, immutable"
)

// Options configures a Handler. Only Signer is required.
type Options struct {
	Signer *Signer
	Log    *slog.Logger
	// Hosts is the allowlist; DefaultAllowedHosts when empty.
	Hosts []string
	// Client performs upstream requests. The default client refuses private
	// and loopback addresses, has the Timeout and applies the redirect
	// policy. When set, its CheckRedirect is replaced by the same policy.
	Client *http.Client

	MaxBytes       int64
	Timeout        time.Duration
	MaxRedirects   int
	MaxConcurrent  int
	AcquireTimeout time.Duration
}

// Handler is the /img/ endpoint.
type Handler struct {
	signer         *Signer
	log            *slog.Logger
	hosts          []string
	client         *http.Client
	maxBytes       int64
	maxRedirects   int
	acquireTimeout time.Duration
	sem            chan struct{}
}

// NewHandler returns the image proxy handler.
func NewHandler(o Options) *Handler {
	h := &Handler{
		signer:         o.Signer,
		log:            o.Log,
		hosts:          o.Hosts,
		maxBytes:       o.MaxBytes,
		maxRedirects:   o.MaxRedirects,
		acquireTimeout: o.AcquireTimeout,
	}
	if h.log == nil {
		h.log = slog.Default()
	}
	if len(h.hosts) == 0 {
		h.hosts = DefaultAllowedHosts
	}
	if h.maxBytes <= 0 {
		h.maxBytes = DefaultMaxBytes
	}
	if h.maxRedirects <= 0 {
		h.maxRedirects = DefaultMaxRedirects
	}
	if h.acquireTimeout <= 0 {
		h.acquireTimeout = DefaultAcquireTimeout
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	n := o.MaxConcurrent
	if n <= 0 {
		n = DefaultMaxConcurrent
	}
	h.sem = make(chan struct{}, n)

	h.client = o.Client
	if h.client == nil {
		h.client = &http.Client{Transport: safeTransport(timeout)}
	}
	c := *h.client
	if c.Timeout == 0 {
		c.Timeout = timeout
	}
	c.Jar = nil // never carry cookies upstream
	c.CheckRedirect = h.checkRedirect
	h.client = &c
	return h
}

// safeTransport refuses to connect to loopback, private, link-local and other
// non-public addresses, so an allowlisted name that resolves somewhere
// internal cannot be used to reach the local network.
func safeTransport(timeout time.Duration) *http.Transport {
	d := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return err
			}
			ip = ip.Unmap()
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
				ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
				return errors.New("imgproxy: refusing non-public address")
			}
			return nil
		},
	}
	return &http.Transport{
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		DisableCompression:    true, // pass bytes through; sizes are counted as sent
	}
}

func (h *Handler) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > h.maxRedirects {
		return errors.New("too many redirects")
	}
	if err := h.checkURL(req.URL); err != nil {
		return err
	}
	return nil
}

// checkURL enforces https, no credentials, the default port and the allowlist.
func (h *Handler) checkURL(u *url.URL) error {
	if u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return errors.New("source must be a plain https URL")
	}
	if p := u.Port(); p != "" && p != "443" {
		return errors.New("source port not allowed")
	}
	if !hostAllowed(h.hosts, u.Hostname()) {
		return errors.New("source host not allowed")
	}
	return nil
}

// parse extracts and verifies the signature, returning the source URL.
func (h *Handler) parse(urlPath string) (*url.URL, bool) {
	rest, ok := strings.CutPrefix(urlPath, PathPrefix)
	if !ok {
		return nil, false
	}
	sig, file, ok := strings.Cut(rest, "/")
	if !ok || sig == "" || file == "" || strings.Contains(file, "/") {
		return nil, false
	}
	payload := file
	if i := strings.LastIndexByte(file, '.'); i >= 0 {
		payload = file[:i]
		if ext := file[i+1:]; ext == "" || len(ext) > 5 {
			return nil, false
		}
	}
	if len(payload) == 0 || len(payload) > 4096 || !h.signer.valid(sig, payload) {
		return nil, false
	}
	raw, err := enc.DecodeString(payload)
	if err != nil {
		return nil, false
	}
	u, err := url.Parse(string(raw))
	if err != nil {
		return nil, false
	}
	return u, true
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	src, ok := h.parse(r.URL.Path)
	if !ok || h.checkURL(src) != nil {
		http.NotFound(w, r)
		return
	}

	// Bound concurrent upstream fetches; excess requests wait briefly and
	// then get a retryable error instead of piling up.
	timer := time.NewTimer(h.acquireTimeout)
	defer timer.Stop()
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	case <-timer.C:
		w.Header().Set("Retry-After", "2")
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	case <-r.Context().Done():
		return
	}

	h.fetch(w, r, src)
}

func (h *Handler) fetch(w http.ResponseWriter, r *http.Request, src *url.URL) {
	// The URL is signed by this server and passed the host allowlist.
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, src.String(), nil) //nolint:gosec // G704: allowlisted, signed source
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Only fixed headers go upstream: no cookies, no Authorization, no
	// forwarded client data.
	req.Header.Set("User-Agent", "GeekGameLibrary")
	req.Header.Set("Accept", "image/*")

	resp, err := h.client.Do(req) //nolint:gosec // G704: allowlisted, signed source
	if err != nil {
		if r.Context().Err() == nil {
			h.log.Warn("image proxy upstream failed", "host", src.Hostname(), "err", sanitize(err))
		}
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		status := http.StatusBadGateway
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			status = http.StatusNotFound
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	ct := resp.Header.Get("Content-Type")
	if !allowedContentType(ct) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	if resp.ContentLength > h.maxBytes {
		http.Error(w, "image too large", http.StatusBadGateway)
		return
	}

	hd := w.Header()
	hd.Set("Content-Type", ct)
	hd.Set("Cache-Control", cacheControl)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cross-Origin-Resource-Policy", "same-site")
	if resp.ContentLength >= 0 {
		hd.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}

	// Copy at most maxBytes+1: reading the extra byte tells an exactly-at-
	// limit body from an oversized one. Headers are already sent, so a
	// failure mid-stream aborts the connection; the browser then sees a
	// failed (and uncacheable) response instead of a truncated image.
	n, err := io.Copy(w, io.LimitReader(resp.Body, h.maxBytes+1))
	if err == nil && n <= h.maxBytes && (resp.ContentLength < 0 || n == resp.ContentLength) {
		return
	}
	if r.Context().Err() == nil {
		h.log.Warn("image proxy stream aborted", "host", src.Hostname(), "bytes", n)
	}
	panic(http.ErrAbortHandler)
}

// allowedContentType accepts raster image types. SVG is refused: it can carry
// script and the proxy serves from the application's own origin.
func allowedContentType(ct string) bool {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	if !strings.HasPrefix(mt, "image/") || len(mt) == len("image/") {
		return false
	}
	return !strings.Contains(mt, "svg")
}

// sanitize reduces a transport error to a loggable class without URLs.
func sanitize(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return fmt.Sprintf("%T", err)
}
