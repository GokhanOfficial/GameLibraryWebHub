// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

// catalogFixture builds two games: "Alpha" (steam + gog) and "Beta" (epic).
func (e *storeEnv) catalogFixture(t *testing.T) (alpha, beta, steamP, gogP, epicP int64) {
	t.Helper()
	game := func(title string, igdb any) int64 {
		res, err := e.db.Exec(`INSERT INTO games (title, sort_title, normalized_title, igdb_id, created_at) VALUES (?, lower(?), lower(?), ?, 1)`, title, title, title, igdb)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	product := func(store, pid, title string, game int64, source string) int64 {
		res, err := e.db.Exec(`INSERT INTO store_products (store, store_product_id, title, game_id, match_source, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 1, 1)`,
			store, pid, title, game, source)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	alpha, beta = game("Alpha", 11), game("Beta", nil)
	steamP = product("steam", "1", "Alpha", alpha, "igdb")
	gogP = product("gog", "2", "Alpha (GOG)", alpha, "igdb")
	epicP = product("epic", "ns:3", "Beta", beta, "new")
	return alpha, beta, steamP, gogP, epicP
}

func TestCatalogRoutesAreAdminOnly(t *testing.T) {
	e := newStoreEnv(t)
	anon := newClient(t, e.srv)
	for _, r := range [][2]string{
		{"GET", "/api/v1/admin/games"}, {"POST", "/api/v1/admin/games/merge"}, {"POST", "/api/v1/admin/products/1/split"},
	} {
		if st, body, _ := anon.call(r[0], r[1], nil); st != 401 || errCode(body) != "unauthenticated" {
			t.Errorf("%s %s anonymous: %d %v", r[0], r[1], st, body)
		}
		if st, body, _ := e.bob.call(r[0], r[1], map[string]any{}); st != 403 || errCode(body) != "forbidden" {
			t.Errorf("%s %s as non-admin: %d %v", r[0], r[1], st, body)
		}
	}
}

func TestCatalogRequiresCSRF(t *testing.T) {
	e := newStoreEnv(t)
	alpha, beta, _, _, _ := e.catalogFixture(t)
	st, body, _ := e.admin.call("POST", "/api/v1/admin/games/merge", map[string]any{"targetId": alpha, "sourceIds": []int64{beta}}, "X-CSRF-Token", "")
	if st != 403 || errCode(body) != "csrf_invalid" {
		t.Fatalf("merge without CSRF = %d %v", st, body)
	}
	st, body, _ = e.admin.call("POST", "/api/v1/admin/products/1/split", nil, "X-CSRF-Token", "")
	if st != 403 || errCode(body) != "csrf_invalid" {
		t.Fatalf("split without CSRF = %d %v", st, body)
	}
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM games`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("games = %d, %v", n, err)
	}
}

func TestCatalogSearch(t *testing.T) {
	e := newStoreEnv(t)
	alpha, _, _, _, _ := e.catalogFixture(t)
	st, body, _ := e.admin.call("GET", "/api/v1/admin/games?q=alpha", nil)
	games, _ := body["games"].([]any)
	if st != 200 || len(games) != 1 {
		t.Fatalf("search = %d %v", st, body)
	}
	g := games[0].(map[string]any)
	prods := g["products"].([]any)
	if g["id"] != float64(alpha) || g["igdbId"] != float64(11) || g["metadataSource"] != "store" || len(prods) != 2 {
		t.Fatalf("game = %v", g)
	}
	p := prods[0].(map[string]any)
	if p["store"] != "steam" || p["storeProductId"] != "1" || p["matchSource"] != "igdb" || p["locked"] != false || p["id"] == nil {
		t.Fatalf("product = %v", p)
	}
	if s := toJSON(body); strings.Contains(s, "raw") || strings.Contains(s, "externalIds") {
		t.Fatalf("catalog leaks internals: %s", s)
	}
	for _, bad := range []string{"limit=0", "limit=101", "limit=x"} {
		if st, body, _ := e.admin.call("GET", "/api/v1/admin/games?"+bad, nil); st != 400 || errCode(body) != "limit_invalid" {
			t.Errorf("%s = %d %v", bad, st, body)
		}
	}
	if st, body, _ := e.admin.call("GET", "/api/v1/admin/games?q=nothing-like-this", nil); st != 200 || toJSON(body["games"]) != "[]" {
		t.Fatalf("empty search = %d %v", st, body)
	}
}

func TestCatalogMergeAndSplit(t *testing.T) {
	e := newStoreEnv(t)
	alpha, beta, _, gogP, epicP := e.catalogFixture(t)

	st, body, _ := e.admin.call("POST", "/api/v1/admin/games/merge", map[string]any{"targetId": alpha, "sourceIds": []int64{beta}})
	game, _ := body["game"].(map[string]any)
	if st != 200 || game == nil || game["id"] != float64(alpha) || len(game["products"].([]any)) != 3 {
		t.Fatalf("merge = %d %v", st, body)
	}
	var src string
	var locked int
	if err := e.db.QueryRow(`SELECT match_source, match_locked FROM store_products WHERE id = ?`, epicP).Scan(&src, &locked); err != nil || src != "manual" || locked != 1 {
		t.Fatalf("merged product: %q %d %v", src, locked, err)
	}

	st, body, _ = e.admin.call("POST", fmt.Sprintf("/api/v1/admin/products/%d/split", gogP), nil)
	newGame, _ := body["game"].(map[string]any)
	prev, _ := body["previous"].(map[string]any)
	if st != 200 || newGame == nil || newGame["id"] == float64(alpha) || newGame["title"] != "Alpha (GOG)" || newGame["igdbId"] != nil || prev == nil || prev["id"] != float64(alpha) {
		t.Fatalf("split = %d %v", st, body)
	}

	cases := []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"into itself", map[string]any{"targetId": alpha, "sourceIds": []int64{alpha}}, 400, "merge_invalid"},
		{"no sources", map[string]any{"targetId": alpha, "sourceIds": []int64{}}, 400, "merge_invalid"},
		{"unknown game", map[string]any{"targetId": alpha, "sourceIds": []int64{9999}}, 404, "not_found"},
		{"unknown field", map[string]any{"targetId": alpha, "sourceIds": []int64{1}, "extra": 1}, 400, ""},
	}
	for _, c := range cases {
		st, body, _ := e.admin.call("POST", "/api/v1/admin/games/merge", c.body)
		if st != c.status || (c.code != "" && errCode(body) != c.code) {
			t.Errorf("%s: %d %v", c.name, st, body)
		}
	}
	if st, body, _ := e.admin.call("POST", "/api/v1/admin/products/99999/split", nil); st != 404 || errCode(body) != "not_found" {
		t.Errorf("split unknown = %d %v", st, body)
	}
	if st, _, _ := e.admin.call("POST", "/api/v1/admin/products/abc/split", nil); st != 404 {
		t.Errorf("split bad id = %d", st)
	}
}

func TestAdminRefreshBanners(t *testing.T) {
	e := newStoreEnv(t)
	e.catalogFixture(t)

	if st, _, _ := e.bob.call("POST", "/api/v1/admin/banners/refresh", nil); st != 403 {
		t.Fatalf("member refresh banners = %d, want 403", st)
	}
	st, body, _ := e.admin.call("POST", "/api/v1/admin/banners/refresh", nil)
	if st != 200 || body["queued"] != float64(2) || body["steamgriddbEnabled"] != false {
		t.Fatalf("admin refresh banners = %d %v", st, body)
	}
}
