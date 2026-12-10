// SPDX-License-Identifier: AGPL-3.0-or-later

// Package imgproxy signs image URLs and serves them through a streaming,
// allowlisted proxy (decision D16).
//
// A signed URL is /img/<sig>/<payload>.<ext>. The payload is the base64url
// source URL and sig is a truncated HMAC-SHA256 of the payload, so the
// endpoint can only fetch URLs this server produced. As defense in depth the
// handler also requires https, a host on the CDN allowlist (redirects are
// re-checked), refuses private addresses, caps the response at 15 MB and
// requires an image content type. Nothing is written to disk and no client
// cookies or credentials are forwarded upstream.
package imgproxy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"path"
	"strings"
)

// PathPrefix is the URL prefix the handler is mounted on.
const PathPrefix = "/img/"

// sigBytes is the truncated HMAC length: 128 bits is ample for a MAC that is
// verified online with constant-time comparison.
const sigBytes = 16

var enc = base64.RawURLEncoding

// Signer builds signed proxy URLs.
type Signer struct {
	key []byte
}

// NewSigner returns a Signer using the image signing subkey.
func NewSigner(key []byte) *Signer {
	return &Signer{key: append([]byte(nil), key...)}
}

func (s *Signer) sign(payload string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(payload))
	return enc.EncodeToString(m.Sum(nil)[:sigBytes])
}

func (s *Signer) valid(sig, payload string) bool {
	got, err := enc.DecodeString(sig)
	if err != nil || len(got) != sigBytes {
		return false
	}
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(payload))
	return hmac.Equal(got, m.Sum(nil)[:sigBytes])
}

// URL returns the signed proxy path for src, or "" when src is empty.
func (s *Signer) URL(src string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	payload := enc.EncodeToString([]byte(src))
	return PathPrefix + s.sign(payload) + "/" + payload + "." + extFor(src)
}

// OptionalURL is URL for nullable columns: nil for an empty source.
func (s *Signer) OptionalURL(src string) *string {
	u := s.URL(src)
	if u == "" {
		return nil
	}
	return &u
}

var knownExt = map[string]bool{"jpg": true, "jpeg": true, "png": true, "webp": true, "gif": true, "avif": true}

// extFor takes the extension from the source path; unknown or missing
// extensions fall back to jpg. It is cosmetic (it helps browsers and CDNs)
// and is not part of what is signed.
func extFor(src string) string {
	if u, err := url.Parse(src); err == nil {
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
		if knownExt[ext] {
			return ext
		}
	}
	return "jpg"
}

// DefaultAllowedHosts are the store and metadata CDNs images may come from.
// Entries are exact hosts or glob patterns where "*" matches within a host
// (for example "*.steamstatic.com").
var DefaultAllowedHosts = []string{
	// Steam
	"shared.steamstatic.com",
	"*.steamstatic.com",
	"steamcdn-a.akamaihd.net",
	// GOG (library artwork and GamesDB images)
	"images.gog.com",
	"images-*.gog.com",
	"images.gog-statics.com",
	"images-*.gog-statics.com",
	// Epic Games Store
	"cdn1.epicgames.com",
	"cdn2.unrealengine.com",
	"*.epicgames.com",
	// Amazon Games
	"m.media-amazon.com",
	"images-*.ssl-images-amazon.com", // images-na, images-eu, images-fe
	// IGDB
	"images.igdb.com",
	// SteamGridDB
	"cdn2.steamgriddb.com",
	"cdn.steamgriddb.com",
	// IsThereAnyDeal
	"assets.isthereanydeal.com",
}

// hostAllowed matches host against the allowlist patterns.
func hostAllowed(patterns []string, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	for _, p := range patterns {
		if ok, err := path.Match(strings.ToLower(p), host); err == nil && ok {
			return true
		}
	}
	return false
}
