// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func (f *fx) gameWithIGDB(title string, igdbID, rc, cc, hypes, ar any) int64 {
	return f.exec(
		`INSERT INTO games (title, sort_title, normalized_title, igdb_id, igdb_rating_count, igdb_critic_count, igdb_hypes, igdb_age_ratings_count, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)`,
		title, title, strings.ToLower(title), igdbID, rc, cc, hypes, ar,
	)
}

func TestObscureClassificationRules(t *testing.T) {
	f := newFx(t)
	alice := f.user("alice")
	acct := f.account(alice, "steam", "main")

	oldPlay := f.now.Add(-200 * 24 * time.Hour).Unix()
	recentPlay := f.now.Add(-30 * 24 * time.Hour).Unix()

	cases := []struct {
		title      string
		igdbID     any
		rc         any
		cc         any
		hypes      any
		ar         any
		playtime   any
		lastPlayed any
		want       bool
	}{
		// Shovelware / trading-card filler (0..2 IGDB ratings, 0 critic/hypes/age ratings, idled years ago or unplayed).
		{"Card Filler Zero", 1001, 0, 0, 0, 0, 273, oldPlay, true},
		{"Space Mess Filler", 1002, 0, 0, 0, 0, 274, oldPlay, true},
		{"Unplayed Obscure", 1003, 2, 0, 0, 0, 0, nil, true},
		// Rule #2: unchecked / non-IGDB / missing-from-IGDB games are never flagged.
		{"No IGDB Match", nil, nil, nil, nil, nil, 0, nil, false},
		{"Unfetched Recognition", 1004, nil, nil, nil, nil, 0, nil, false},
		{"Missing IGDB Sentinel", 1005, -1, nil, nil, nil, 0, nil, false},
		// Indie & recognition signals protect legitimate games.
		{"Indie Above Threshold", 1006, 3, 0, 0, 0, 0, nil, false},
		{"Well Known Indie", 1007, 28, 1, 4, 2, 0, nil, false},
		{"Has Critic Review", 1008, 1, 1, 0, 0, 0, nil, false},
		{"Has Hypes", 1009, 0, 0, 1, 0, 0, nil, false},
		{"Has Age Rating", 1010, 0, 0, 0, 1, 0, nil, false},
		// Rule #1: genuinely played (10+ hours) or recently played (within 180 days) games are protected.
		{"Ten Hours Played", 1011, 0, 0, 0, 0, ObscurePlaytimeProtectMinutes, oldPlay, false},
		{"Recently Played Brief", 1012, 0, 0, 0, 0, 30, recentPlay, false},
	}

	ids := make(map[string]int64, len(cases))
	for _, tc := range cases {
		gid := f.gameWithIGDB(tc.title, tc.igdbID, tc.rc, tc.cc, tc.hypes, tc.ar)
		ids[tc.title] = gid
		f.own(acct, gid, "steam", tc.playtime, tc.lastPlayed)
	}

	snap := f.snapshot(alice, "me")
	for _, tc := range cases {
		card := snap.card(tc.title)
		if card == nil {
			t.Fatalf("missing card %q", tc.title)
		}
		if card.Obscure != tc.want {
			t.Errorf("%q: Card.Obscure = %v, want %v", tc.title, card.Obscure, tc.want)
		}
	}

	// Detail.Obscure matches Card.Obscure.
	sc, _ := ParseScope("me")
	det, err := f.svc.Game(f.ctx, alice, sc, ids["Card Filler Zero"])
	if err != nil {
		t.Fatal(err)
	}
	if !det.Obscure {
		t.Error("Detail.Obscure = false for shovelware, want true")
	}
	detIndie, err := f.svc.Game(f.ctx, alice, sc, ids["Well Known Indie"])
	if err != nil {
		t.Fatal(err)
	}
	if detIndie.Obscure {
		t.Error("Detail.Obscure = true for indie, want false")
	}
}

func TestObscureGroupPerOwnerPlaytimeAndETag(t *testing.T) {
	f := newFx(t)
	alice := f.user("alice")
	bob := f.user("bob")
	carol := f.user("carol")
	gid := f.group("Friends", alice, bob, carol)

	oldPlay := f.now.Add(-365 * 24 * time.Hour).Unix()

	// Three friends each idled the same trading-card filler for 273m (sum=819m >= 600m,
	// but no individual owner reached 600m): must still classify as obscure.
	cardFiller := f.gameWithIGDB("Shared Card Filler", 2001, 0, 0, 0, 0)
	for _, u := range []int64{alice, bob, carol} {
		acct := f.account(u, "steam", "s")
		f.own(acct, cardFiller, "steam", 273, oldPlay)
	}

	// A second obscure-rated game where one friend actually played 700m: protected in the group.
	playedByOne := f.gameWithIGDB("Played By Bob", 2002, 0, 0, 0, 0)
	f.own(f.account(alice, "steam", "s2"), playedByOne, "steam", 0, nil)
	f.own(f.account(bob, "steam", "s2"), playedByOne, "steam", 700, oldPlay)

	scope := fmt.Sprintf("group-%d", gid)
	snap1 := f.snapshot(alice, scope)
	if !snap1.card("Shared Card Filler").Obscure {
		t.Fatal("group sum of trading-card idling must not defeat per-owner playtime threshold")
	}
	if snap1.card("Played By Bob").Obscure {
		t.Fatal("one visible owner with >= 600m playtime must protect the game in group scope")
	}

	// Updating IGDB recognition counts flips Obscure and must change Snapshot.ETag.
	f.exec(`UPDATE games SET igdb_rating_count = 50 WHERE id = ?`, cardFiller)
	snap2 := f.snapshot(alice, scope)
	if snap2.card("Shared Card Filler").Obscure {
		t.Fatal("expected Obscure=false after IGDB rating count increased")
	}
	if snap1.ETag == snap2.ETag {
		t.Fatal("Snapshot.ETag must change when a card's Obscure flag changes")
	}
}
