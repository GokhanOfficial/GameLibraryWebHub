// SPDX-License-Identifier: AGPL-3.0-or-later

package igdb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// testNormalize stands in for matching.Normalize (which cannot be imported
// here): lower case, punctuation as spaces, no leading article.
func testNormalize(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "'", "")
	f := strings.Fields(regexp.MustCompile(`[^\p{L}\p{N}]+`).ReplaceAllString(s, " "))
	if len(f) > 1 && (f[0] == "a" || f[0] == "an" || f[0] == "the") {
		f = f[1:]
	}
	return strings.Join(f, " ")
}

// serveTitles answers the batched query with batch and any search with search.
func serveTitles(f *fakeIGDB, batch, search string) {
	f.apiHandler = func(w http.ResponseWriter, endpoint, body string) {
		if endpoint != "games" {
			f.t.Errorf("endpoint = %q", endpoint)
		}
		if strings.HasPrefix(body, "search ") {
			fmt.Fprint(w, search)
			return
		}
		fmt.Fprint(w, batch)
	}
}

func lookupTitles(t *testing.T, f *fakeIGDB, search bool, titles ...string) map[string]int64 {
	t.Helper()
	got, err := f.client().LookupByTitles(context.Background(), titles, testNormalize, search)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestLookupByTitlesMatching(t *testing.T) {
	cases := []struct {
		name, title, rows string
		want              int64
	}{
		{"by name", "A Plague Tale: Innocence", `[{"id":10,"name":"A Plague Tale: Innocence","slug":"a-plague-tale-innocence","game_type":0,"platforms":[6]}]`, 10},
		{"trademark sign", "Example Quest™", `[{"id":10,"name":"Example Quest","slug":"other"}]`, 10},
		{"by alternative name", "Example Quest", `[{"id":10,"name":"Другое","slug":"x","alternative_names":[{"name":"Example Quest"}]}]`, 10},
		{"by slug", "Example Quest", `[{"id":10,"name":"Example Quest (2019)","slug":"example-quest"}]`, 10},
		{"unrelated rows", "Example Quest", `[{"id":10,"name":"Example Quest 2","slug":"example-quest-2"}]`, 0},
		{"dlc by game_type", "Example Quest", `[{"id":10,"name":"Example Quest","game_type":1}]`, 0},
		{"bundle by category", "Example Quest", `[{"id":10,"name":"Example Quest","category":3}]`, 0},
		{"expanded game_type", "Example Quest", `[{"id":10,"name":"Example Quest","game_type":{"id":13}}]`, 0},
		{"remaster allowed", "Example Quest", `[{"id":10,"name":"Example Quest","game_type":9}]`, 10},
		{"dlc ignored beside the game", "Example Quest", `[{"id":10,"name":"Example Quest","game_type":0},{"id":11,"name":"Example Quest","game_type":1}]`, 10},
		{"same name on PC is ambiguous", "Prey", `[{"id":1,"name":"Prey","slug":"prey","platforms":[6,12]},{"id":2,"name":"Prey","slug":"prey--1","game_type":8,"platforms":[6]}]`, 0},
		{"only one on PC", "Prey", `[{"id":1,"name":"Prey","slug":"prey","platforms":[12]},{"id":2,"name":"Prey","slug":"prey--1","platforms":[6]}]`, 2},
		{"several, none on PC", "Prey", `[{"id":1,"name":"Prey","platforms":[12]},{"id":2,"name":"Prey","platforms":[48]}]`, 0},
		{"edition collapses to parent", "Example Quest", `[{"id":10,"name":"Example Quest"},{"id":11,"name":"Example Quest","version_parent":{"id":10}}]`, 10},
		{"two hop parent", "Example Quest", `[{"id":30,"name":"Example Quest","version_parent":{"id":20,"version_parent":10}}]`, 10},
		{"plain parent", "Example Quest", `[{"id":30,"name":"Example Quest","version_parent":10}]`, 10},
		{"single-game edition bundle collapses to version_parent", "Example Quest Complete", `[{"id":31,"name":"Example Quest Complete","game_type":3,"version_parent":{"id":10}}]`, 10},
		{"expanded game collapses to parent_game", "Example Quest: Final Cut", `[{"id":32,"name":"Example Quest: Final Cut","game_type":10,"parent_game":10}]`, 10},
		{"remake keeps own id despite parent_game", "Example Quest Remake", `[{"id":33,"name":"Example Quest Remake","game_type":8,"parent_game":10}]`, 33},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			serveTitles(f, tc.rows, `[]`)
			if got := lookupTitles(t, f, false, tc.title)[tc.title]; got != tc.want {
				t.Fatalf("id = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestLookupByTitlesQueryAndSearch(t *testing.T) {
	f := newFake(t)
	serveTitles(f, `[]`, `[{"id":7,"name":"Hidden Gem: Part One"}]`)
	if got := lookupTitles(t, f, false, "Assassin’s Example"); len(got) != 0 || f.requestCount() != 1 {
		t.Fatalf("without search: got %v after %d requests", got, f.requestCount())
	}
	b := f.bodies[0]
	for _, want := range []string{
		`where slug = ("assassins-example","assassin-s-example")`, `name ~ "assassin's example"`, `name ~ "assassins example"`,
		"version_parent.id,version_parent.version_parent", "alternative_names.name", "limit 500;",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("query lacks %q: %s", want, b)
		}
	}

	f.bodies = nil
	got := lookupTitles(t, f, true, "Hidden Gem - Part One", "Hidden Gem - Part One™")
	if got["Hidden Gem - Part One"] != 7 || got["Hidden Gem - Part One™"] != 7 {
		t.Fatalf("search result = %v", got)
	}
	if f.requestCount() != 2 || !strings.HasPrefix(f.bodies[1], `search "Hidden Gem - Part One"; fields `) || !strings.HasSuffix(f.bodies[1], "limit 10;") {
		t.Fatalf("requests = %v", f.bodies)
	}
}

// An ambiguous title must not reach the search, which could return only one of
// the candidates.
func TestLookupByTitlesDoesNotSearchAmbiguous(t *testing.T) {
	f := newFake(t)
	serveTitles(f, `[{"id":1,"name":"Prey","platforms":[6]},{"id":2,"name":"Prey","platforms":[6]}]`, `[{"id":1,"name":"Prey","platforms":[6]}]`)
	if got := lookupTitles(t, f, true, "Prey"); len(got) != 0 || f.requestCount() != 1 {
		t.Fatalf("got %v after %d requests", got, f.requestCount())
	}
}

func TestLookupByTitlesFullPageResolvesNothing(t *testing.T) {
	f := newFake(t)
	rows := slices.Repeat([]string{`{"id":1,"name":"Example"}`}, pageLimit)
	serveTitles(f, "["+strings.Join(rows, ",")+"]", `[{"id":1,"name":"Example"}]`)
	if got := lookupTitles(t, f, true, "Example"); len(got) != 0 || f.requestCount() != 1 {
		t.Fatalf("got %v after %d requests", got, f.requestCount())
	}
}

func TestLookupByTitlesFullPageBisectsBatch(t *testing.T) {
	f := newFake(t)
	flood := "[" + strings.Join(slices.Repeat([]string{`{"id":1,"name":"Flood"}`}, pageLimit), ",") + "]"
	f.apiHandler = func(w http.ResponseWriter, _, body string) {
		switch {
		case strings.Contains(body, `"flood"`):
			fmt.Fprint(w, flood)
		case strings.Contains(body, `"clean-neighbor"`):
			fmt.Fprint(w, `[{"id":42,"name":"Clean Neighbor"}]`)
		default:
			fmt.Fprint(w, `[]`)
		}
	}
	got := lookupTitles(t, f, true, "Flood", "Clean Neighbor")
	if got["Clean Neighbor"] != 42 {
		t.Fatalf("Clean Neighbor = %d, want 42 (got %v)", got["Clean Neighbor"], got)
	}
	if got["Flood"] != 0 {
		t.Fatalf("Flood = %d, want 0", got["Flood"])
	}
	if f.requestCount() != 3 { // full batch -> left half ("Flood") -> right half ("Clean Neighbor")
		t.Fatalf("requests = %d, want 3", f.requestCount())
	}
}

func TestLookupByTitlesBatchesAndEscapes(t *testing.T) {
	f := newFake(t)
	var titles []string
	for i := range 120 {
		titles = append(titles, fmt.Sprintf("Game%d", i))
	}
	lookupTitles(t, f, false, titles...)
	if f.requestCount() != 5 { // capped by titleBatch (25 per request)
		t.Fatalf("requests = %d, want 5", f.requestCount())
	}

	// Non-ASCII titles produce zero slugs; batching must still bound name clauses.
	f.bodies = nil
	var cyrillic []string
	for i := range 60 {
		cyrillic = append(cyrillic, fmt.Sprintf("Метро %d", i))
	}
	lookupTitles(t, f, false, cyrillic...)
	if f.requestCount() != 3 { // 60 / 25 = 3 requests
		t.Fatalf("non-ASCII requests = %d, want 3", f.requestCount())
	}

	f.bodies = nil
	lookupTitles(t, f, false, `x"; fields *; "`, "™", "  ", strings.Repeat("a", maxTitleLen+1))
	if f.requestCount() != 1 || !strings.Contains(f.bodies[0], `name ~ "x\"; fields ; \""`) {
		t.Fatalf("requests = %v", f.bodies)
	}

	// Letters outside ASCII give no slug, only the name clause.
	f.bodies = nil
	lookupTitles(t, f, false, "Метро 2")
	if f.requestCount() != 1 || strings.Contains(f.bodies[0], "slug =") || !strings.Contains(f.bodies[0], `where name ~ "метро 2"`) {
		t.Fatalf("requests = %v", f.bodies)
	}
}

func TestLookupByTitlesError(t *testing.T) {
	f := newFake(t)
	f.apiHandler = func(w http.ResponseWriter, _, _ string) { fmt.Fprint(w, `{}`) }
	if _, err := f.client().LookupByTitles(context.Background(), []string{"x"}, testNormalize, true); !errors.Is(err, ErrUpstream) {
		t.Fatalf("err = %v, want ErrUpstream", err)
	}
}

func TestLookupExternalCollapsesTwoParentHops(t *testing.T) {
	f := newFake(t)
	f.apiHandler = func(w http.ResponseWriter, _, body string) {
		if !strings.Contains(body, "game.version_parent.id,game.version_parent.version_parent") {
			t.Errorf("query does not expand the parent: %s", body)
		}
		fmt.Fprint(w, `[
			{"uid":"a","external_game_source":1,"game":{"id":30,"version_parent":{"id":20,"version_parent":10}}},
			{"uid":"b","external_game_source":1,"game":{"id":31,"version_parent":{"id":21}}},
			{"uid":"c","external_game_source":1,"game":{"id":32,"version_parent":22}}
		]`)
	}
	got, err := f.client().LookupExternal(context.Background(), []ExternalRef{{1, "a"}, {1, "b"}, {1, "c"}})
	if err != nil {
		t.Fatal(err)
	}
	if got[ExternalRef{1, "a"}] != 10 || got[ExternalRef{1, "b"}] != 21 || got[ExternalRef{1, "c"}] != 22 {
		t.Fatalf("got %v", got)
	}
}
