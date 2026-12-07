// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"

	fallbackMessage = "GeekGameLibrary is running, but the web app is not embedded in this build.\n" +
		"Build it with `make build`, or use `make web-dev` for frontend development.\n"
)

// spaHandler serves the built single-page app from dist. Existing files are
// served as-is; any other path falls back to index.html so client-side routes
// work. Hashed build output under /assets/ is cached forever; everything else
// must be revalidated.
func spaHandler(dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}

		if name != "index.html" && serveFile(w, r, dist, name) {
			return
		}
		// A missing hashed asset must be a real 404, not HTML.
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		if !serveFile(w, r, dist, "index.html") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			if r.Method != http.MethodHead {
				_, _ = w.Write([]byte(fallbackMessage))
			}
		}
	})
}

// serveFile serves name from dist and reports whether it existed as a regular file.
func serveFile(w http.ResponseWriter, r *http.Request, dist fs.FS, name string) bool {
	f, err := dist.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	rs, ok := f.(readSeeker)
	if !ok {
		return false
	}

	switch {
	case strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", cacheImmutable)
	default:
		w.Header().Set("Cache-Control", cacheRevalidate)
	}
	http.ServeContent(w, r, name, time.Time{}, rs)
	return true
}

type readSeeker interface {
	Read(p []byte) (int, error)
	Seek(offset int64, whence int) (int64, error)
}
