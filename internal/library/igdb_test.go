// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/igdb"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/matching"
)

type stubIGDB struct{ games map[int64]igdb.Game }

func (stubIGDB) Configured() bool { return true }
func (stubIGDB) LookupExternal(context.Context, []igdb.ExternalRef) (map[igdb.ExternalRef]int64, error) {
	return nil, nil
}
func (stubIGDB) LookupByTitles(context.Context, []string, func(string) string, bool) (map[string]int64, error) {
	return nil, nil
}
func (s stubIGDB) Games(_ context.Context, ids []int64) (map[int64]igdb.Game, error) {
	out := map[int64]igdb.Game{}
	for _, id := range ids {
		if g, ok := s.games[id]; ok {
			out[id] = g
		}
	}
	return out, nil
}

func (stubIGDB) TimeToBeats(context.Context, []int64) (map[int64]igdb.TimeToBeat, error) {
	return nil, nil
}

// proxiedSource decodes the source URL of a signed /img/<sig>/<payload>.<ext>.
func proxiedSource(t *testing.T, u *string) string {
	t.Helper()
	if u == nil {
		return ""
	}
	last := (*u)[strings.LastIndex(*u, "/")+1:]
	payload := last[:strings.LastIndex(last, ".")]
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("payload %q: %v", payload, err)
	}
	return string(raw)
}

// D15: cover, genres and description prefer IGDB; store artwork is the fallback.
func TestLibraryPrefersIGDBMetadataAndFallsBackToStoreArt(t *testing.T) {
	f := newFx(t)
	alice := f.user("alice")
	acct := f.account(alice, "steam", "main")

	withIGDB := f.exec(`INSERT INTO games (title, sort_title, normalized_title, igdb_id, cover_url, hero_url, created_at) VALUES ('Has IGDB', 'has igdb', 'has igdb', 10, 'https://cdn.example.com/store-a.jpg', 'https://cdn.example.com/store-a-hero.jpg', 1)`)
	noArt := f.exec(`INSERT INTO games (title, sort_title, normalized_title, igdb_id, cover_url, hero_url, created_at) VALUES ('No IGDB Art', 'no igdb art', 'no igdb art', 20, 'https://cdn.example.com/store-b.jpg', 'https://cdn.example.com/store-b-hero.jpg', 1)`)
	storeOnly := f.exec(`INSERT INTO games (title, sort_title, normalized_title, cover_url, created_at) VALUES ('Store Only', 'store only', 'store only', 'https://cdn.example.com/store-c.jpg', 1)`)
	for _, g := range []int64{withIGDB, noArt, storeOnly} {
		f.own(acct, g, "steam", 0, nil)
	}

	svc := matching.NewService(matching.Options{DB: f.db, IGDB: stubIGDB{games: map[int64]igdb.Game{
		10: {ID: 10, Summary: "IGDB summary.", Genres: []string{"Adventure"}, FirstReleaseDate: time.Date(2020, 9, 17, 0, 0, 0, 0, time.UTC),
			CoverImageID: "co1abc", ArtworkImageIDs: []string{"ar1xyz"}},
		20: {ID: 20, Summary: "Text only."},
	}}, Now: func() time.Time { return f.now }})
	if _, err := svc.RefreshMetadata(f.ctx); err != nil {
		t.Fatal(err)
	}

	snap := f.snapshot(alice, "me")
	a, b, c := snap.card("Has IGDB"), snap.card("No IGDB Art"), snap.card("Store Only")
	if got := proxiedSource(t, a.CoverURL); got != "https://images.igdb.com/igdb/image/upload/t_cover_big_2x/co1abc.jpg" {
		t.Errorf("IGDB cover = %q", got)
	}
	// D28: IGDB covers win, but IGDB never overwrites an existing store hero banner.
	if got := proxiedSource(t, a.HeroURL); got != "https://cdn.example.com/store-a-hero.jpg" {
		t.Errorf("store hero = %q", got)
	}
	if len(a.Genres) != 1 || a.Genres[0] != "Adventure" || a.ReleaseYear == nil || *a.ReleaseYear != 2020 {
		t.Errorf("IGDB genres/year = %v %v", a.Genres, a.ReleaseYear)
	}
	if got := proxiedSource(t, b.CoverURL); got != "https://cdn.example.com/store-b.jpg" {
		t.Errorf("store cover fallback = %q", got)
	}
	if got := proxiedSource(t, b.HeroURL); got != "https://cdn.example.com/store-b-hero.jpg" {
		t.Errorf("store hero fallback = %q", got)
	}
	if got := proxiedSource(t, c.CoverURL); got != "https://cdn.example.com/store-c.jpg" {
		t.Errorf("store-only cover = %q", got)
	}

	sc, _ := ParseScope("me")
	d, err := f.svc.Game(f.ctx, alice, sc, withIGDB)
	if err != nil {
		t.Fatal(err)
	}
	if d.Summary == nil || *d.Summary != "IGDB summary." || d.ReleaseDate == nil || *d.ReleaseDate != "2020-09-17" {
		t.Errorf("detail summary/date = %v %v", d.Summary, d.ReleaseDate)
	}
}
