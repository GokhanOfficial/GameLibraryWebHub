// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build live

package igdb

import (
	"context"
	"os"
	"strings"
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

func TestLiveLookupByTitles(t *testing.T) {
	c := liveClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	// Simple test normalizer (package igdb cannot import matching).
	norm := func(s string) string {
		s = strings.ToLower(s)
		var b strings.Builder
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			} else if r != '\'' && r != '’' {
				b.WriteByte(' ')
			}
		}
		toks := strings.Fields(b.String())
		if len(toks) > 1 && (toks[0] == "the" || toks[0] == "a" || toks[0] == "an") {
			toks = toks[1:]
		}
		return strings.Join(toks, " ")
	}

	titles := []string{
		"A Plague Tale: Innocence",
		"Disco Elysium - The Final Cut",
		"Fallout: A Post Nuclear Role Playing Game",
		"Trine 2: Complete Story",
		"Prey",
	}
	got, err := c.LookupByTitles(ctx, titles, norm, true)
	if err != nil {
		t.Fatalf("LookupByTitles failed: %v", err)
	}
	t.Logf("LookupByTitles resolved: %+v", got)
	if got["A Plague Tale: Innocence"] != 27316 {
		t.Errorf("A Plague Tale: Innocence = %d, want 27316", got["A Plague Tale: Innocence"])
	}
	if got["Disco Elysium - The Final Cut"] != 26472 {
		t.Errorf("Disco Elysium - The Final Cut = %d, want 26472 (base game)", got["Disco Elysium - The Final Cut"])
	}
	if got["Fallout: A Post Nuclear Role Playing Game"] != 13 {
		t.Errorf("Fallout = %d, want 13", got["Fallout: A Post Nuclear Role Playing Game"])
	}
	if got["Trine 2: Complete Story"] != 6250 {
		t.Errorf("Trine 2: Complete Story = %d, want 6250 (base game)", got["Trine 2: Complete Story"])
	}
	if got["Prey"] != 0 {
		t.Errorf("ambiguous title Prey unexpectedly resolved to %d", got["Prey"])
	}
}
