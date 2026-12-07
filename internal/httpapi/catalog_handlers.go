// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/apierr"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/matching"
)

// catalogAPI holds the admin endpoints that search, merge and split canonical
// games. Every route requires the admin role.
type catalogAPI struct {
	svc *matching.Service
	log *slog.Logger
}

func (a *catalogAPI) register(mux *http.ServeMux) {
	admin := func(h http.HandlerFunc) http.Handler { return auth.RequireAdmin(h) }
	mux.Handle("GET /api/v1/admin/games", admin(a.search))
	mux.Handle("POST /api/v1/admin/games/merge", admin(a.merge))
	mux.Handle("POST /api/v1/admin/products/{id}/split", admin(a.split))
	mux.Handle("POST /api/v1/admin/banners/refresh", admin(a.refreshBanners))
}

func (a *catalogAPI) fail(w http.ResponseWriter, r *http.Request, err error) {
	failRequest(a.log, w, r, err)
}

func (a *catalogAPI) search(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > matching.MaxSearchLimit {
			a.fail(w, r, apierr.Invalid("limit_invalid", "The limit must be between 1 and 100."))
			return
		}
		limit = n
	}
	games, err := a.svc.SearchGames(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"games": games})
}

func (a *catalogAPI) merge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetID  int64   `json:"targetId"`
		SourceIDs []int64 `json:"sourceIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	game, err := a.svc.Merge(r.Context(), in.TargetID, in.SourceIDs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"game": game})
}

func (a *catalogAPI) split(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	res, err := a.svc.Split(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (a *catalogAPI) refreshBanners(w http.ResponseWriter, r *http.Request) {
	queued, err := a.svc.ResetBanners(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"queued":             queued,
		"steamgriddbEnabled": a.svc.SteamGridDBEnabled(),
	})
}
