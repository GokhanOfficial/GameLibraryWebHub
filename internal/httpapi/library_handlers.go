// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/library"
)

type libraryAPI struct {
	svc *library.Service
	log *slog.Logger
}

func (a *libraryAPI) register(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /api/v1/libraries", user(a.list))
	mux.Handle("GET /api/v1/libraries/{scope}", user(a.snapshot))
	mux.Handle("GET /api/v1/libraries/{scope}/recent", user(a.recent))
	mux.Handle("GET /api/v1/games/{id}", user(a.game))
	mux.Handle("PUT /api/v1/games/{id}/hidden", user(a.hide))
	mux.Handle("DELETE /api/v1/games/{id}/hidden", user(a.unhide))
}

func (a *libraryAPI) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, library.ErrNotFound) {
		notFound(w)
		return
	}
	internalError(w, r, a.log, err)
}

func (a *libraryAPI) scope(w http.ResponseWriter, r *http.Request, raw string) (library.Scope, bool) {
	sc, ok := library.ParseScope(raw)
	if !ok {
		notFound(w)
	}
	return sc, ok
}

func (a *libraryAPI) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := a.svc.List(r.Context(), p.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

// snapshot serves a whole library with a content ETag. Responses are private
// (they depend on the caller) and must be revalidated, so Cache-Control is
// "private, no-cache" instead of the API default "no-store".
func (a *libraryAPI) snapshot(w http.ResponseWriter, r *http.Request) {
	sc, ok := a.scope(w, r, r.PathValue("scope"))
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	snap, err := a.svc.Snapshot(r.Context(), p.UserID, sc)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	h.Add("Vary", "Cookie")
	h.Add("Vary", "Accept-Encoding")
	tag := `W/"` + snap.ETag + `"`
	h.Set("ETag", tag)
	if etagMatches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	body, err := json.Marshal(snap)
	if err != nil {
		internalError(w, r, a.log, err)
		return
	}
	body = append(body, '\n')
	h.Set("Content-Type", "application/json; charset=utf-8")
	if len(body) > 1024 && acceptsGzip(r) {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
		_, _ = zw.Write(body)
		if err := zw.Close(); err == nil {
			body = buf.Bytes()
			h.Set("Content-Encoding", "gzip")
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// etagMatches implements If-None-Match weak comparison for one validator.
func etagMatches(header, tag string) bool {
	if header == "" {
		return false
	}
	want := strings.TrimPrefix(tag, "W/")
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == want {
			return true
		}
	}
	return false
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(name, "gzip") && !strings.Contains(strings.ReplaceAll(params, " ", ""), "q=0") {
			return true
		}
	}
	return false
}

func (a *libraryAPI) recent(w http.ResponseWriter, r *http.Request) {
	sc, ok := a.scope(w, r, r.PathValue("scope"))
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := a.svc.Recent(r.Context(), p.UserID, sc)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (a *libraryAPI) game(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	raw := r.URL.Query().Get("scope")
	if raw == "" {
		raw = "me"
	}
	sc, ok := a.scope(w, r, raw)
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	d, err := a.svc.Game(r.Context(), p.UserID, sc, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

func (a *libraryAPI) hide(w http.ResponseWriter, r *http.Request)   { a.setHidden(w, r, true) }
func (a *libraryAPI) unhide(w http.ResponseWriter, r *http.Request) { a.setHidden(w, r, false) }

func (a *libraryAPI) setHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	id, ok := parsePathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	var err error
	if hide {
		err = a.svc.Hide(r.Context(), p.UserID, id)
	} else {
		err = a.svc.Unhide(r.Context(), p.UserID, id)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
