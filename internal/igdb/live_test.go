// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package igdb

import (
	"context"
	"os"
	"testing"
	"time"
)

// Live checks against the real IGDB API. They need GGL_IGDB_CLIENT_ID and
// GGL_IGDB_CLIENT_SECRET in the environment and are skipped without them.
// Run: go test -tags live ./internal/igdb
func liveClient(t *testing.T) *Client {
	t.Helper()
	id, secret := os.Getenv("GGL_IGDB_CLIENT_ID"), os.Getenv("GGL_IGDB_CLIENT_SECRET")
	if id == "" || secret == "" {
		t.Skip("GGL_IGDB_CLIENT_ID / GGL_IGDB_CLIENT_SECRET not set")
	}
	return New(Options{ClientID: id, ClientSecret: secret})
}

func TestLiveLookupSteamAndGOG(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	steam := map[string]string{ // appid -> expected game name
		"620":     "Portal 2",
		"1145360": "Hades",
		"292030":  "The Witcher 3: Wild Hunt",
		"1091500": "Cyberpunk 2077",
	}
	var refs []ExternalRef
	for appid := range steam {
		refs = append(refs, ExternalRef{SourceSteam, appid})
	}
	refs = append(refs,
		ExternalRef{SourceGOG, "1207664643"},  // The Witcher 3: Wild Hunt
		ExternalRef{SourceSteam, "999999999"}, // unknown
	)
	got, err := c.LookupExternal(ctx, refs)
	if err != nil {
		t.Fatal(err)
	}
	for appid := range steam {
		if got[ExternalRef{SourceSteam, appid}] == 0 {
			t.Errorf("steam %s was not resolved", appid)
		}
	}
	if _, ok := got[ExternalRef{SourceSteam, "999999999"}]; ok {
		t.Error("an unknown Steam app must not resolve")
	}
	gog := got[ExternalRef{SourceGOG, "1207664643"}]
	if gog == 0 {
		t.Fatal("GOG 1207664643 was not resolved")
	}
	if gog != got[ExternalRef{SourceSteam, "292030"}] {
		t.Errorf("GOG and Steam Witcher 3 resolved to different games: %d vs %d", gog, got[ExternalRef{SourceSteam, "292030"}])
	}

	games, err := c.Games(ctx, []int64{got[ExternalRef{SourceSteam, "1145360"}]})
	if err != nil {
		t.Fatal(err)
	}
	g := games[got[ExternalRef{SourceSteam, "1145360"}]]
	if g.Name != "Hades" || g.CoverURL() == "" || g.HeroURL() == "" || len(g.Genres) == 0 || g.ReleaseDate() == "" || g.Summary == "" {
		t.Errorf("Hades metadata incomplete: name=%q cover=%v hero=%v genres=%d date=%q summary=%v",
			g.Name, g.CoverURL() != "", g.HeroURL() != "", len(g.Genres), g.ReleaseDate(), g.Summary != "")
	}
}
