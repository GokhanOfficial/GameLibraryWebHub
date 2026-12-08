// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// Page size limits of the paginated listing (D31).
const (
	DefaultPageLimit = 60
	MaxPageLimit     = 200
)

// Ownership filter values.
const (
	OwnAll      = "all"
	OwnMine     = "mine"
	OwnMissing  = "missing"
	OwnEveryone = "everyone"
)

// Sort keys.
const (
	SortByTitle    = "title"
	SortByRecent   = "recent"
	SortByPlaytime = "playtime"
)

// PageQuery selects one page of a library. The caller validates the values;
// zero values mean no filtering, title order and the default limit.
type PageQuery struct {
	Limit, Offset int
	Own           string   // group scopes only
	Stores        []string // any of
	Owners        []int64  // any of; group scopes only
	Search        string
	Sort          string
	Locale        string // "en" (default) or "tr"; title collation
	HideObscure   bool
}

// OwnershipCounts are the sizes of the ownership filters.
type OwnershipCounts struct {
	All      int `json:"all"`
	Mine     int `json:"mine"`
	Missing  int `json:"missing"`
	Everyone int `json:"everyone"`
}

// Page is one page of a filtered and sorted library. The "base set" is every
// visible game of the scope, without the obscure ones when HideObscure is on.
type Page struct {
	Summary       Summary         `json:"summary"`
	Counts        OwnershipCounts `json:"counts"`        // over the base set
	PresentStores []string        `json:"presentStores"` // over the base set
	ObscureCount  int             `json:"obscureCount"`  // in the scope, before HideObscure
	Total         int             `json:"total"`         // size of the base set
	FilteredTotal int             `json:"filteredTotal"` // games matching all filters
	Games         []Card          `json:"games"`
	Offset        int             `json:"offset"`
	Limit         int             `json:"limit"`
	HasMore       bool            `json:"hasMore"`
	NextOffset    *int            `json:"nextOffset"`
	ETag          string          `json:"-"`
}

// fold lowercases and strips accents so that "ı"/"i" and "é"/"e" match. It
// mirrors fold in web/src/api/mock/library.ts, including Turkish casing of "I"/"İ".
func fold(s string) string {
	s = strings.ToLowerSpecial(unicode.TurkishCase, s)
	s = norm.NFD.String(strings.ReplaceAll(s, "ı", "i"))
	return strings.Map(func(r rune) rune {
		if r >= 0x0300 && r <= 0x036F { // combining diacritical marks
			return -1
		}
		return r
	}, s)
}

// matches reports whether the folded needle occurs in the title, the sort title
// or a genre.
func (e scopeEntry) matches(needle string) bool {
	has := func(s string) bool { return strings.Contains(fold(s), needle) }
	return has(e.game.Title) || has(e.game.SortTitle) || slices.ContainsFunc(parseGenres(e.game.Genres), has)
}

// ownsAny reports whether a visible owner has the game in one of the stores.
func (a *agg) ownsAny(want []string) bool {
	for _, set := range a.owners {
		for _, st := range want {
			if set[st] {
				return true
			}
		}
	}
	return false
}

// sortEntries orders by the sort key, then by title (case- and accent-blind,
// numbers by value, in the locale's alphabet), then by id, so that offsets are
// stable between requests.
func sortEntries(entries []scopeEntry, key, locale string) []scopeEntry {
	tag := language.English
	if locale == "tr" {
		tag = language.Turkish
	}
	col := collate.New(tag, collate.Loose, collate.Numeric) // not safe for concurrent use
	var buf collate.Buffer
	type ranked struct {
		scopeEntry
		value int64
		title []byte
	}
	list := make([]ranked, len(entries))
	for i, e := range entries {
		r := ranked{scopeEntry: e, title: col.KeyFromString(&buf, e.game.SortTitle)}
		switch key {
		case SortByRecent:
			if e.agg.hasLast {
				r.value = e.agg.lastPlayed
			}
		case SortByPlaytime:
			r.value = -1 // unknown playtime goes after zero
			if e.agg.hasPlay {
				r.value = e.agg.playtime
			}
		}
		list[i] = r
	}
	slices.SortFunc(list, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.value, a.value), bytes.Compare(a.title, b.title), cmp.Compare(a.game.ID, b.game.ID))
	})
	out := make([]scopeEntry, len(list))
	for i, r := range list {
		out[i] = r.scopeEntry
	}
	return out
}

// Page returns one page of a scope's library. Cards, and their signed image
// URLs, are built for the returned games only.
func (s *Service) Page(ctx context.Context, userID int64, sc Scope, q PageQuery) (*Page, error) {
	v, err := s.view(ctx, userID, sc)
	if err != nil {
		return nil, err
	}
	if q.Limit <= 0 {
		q.Limit = DefaultPageLimit
	}
	q.Limit = min(q.Limit, MaxPageLimit)
	q.Offset = max(q.Offset, 0)

	p := &Page{Summary: v.summary, Offset: q.Offset, Limit: q.Limit}
	needle := fold(strings.TrimSpace(q.Search))
	members := len(v.summary.Members)
	present := map[string]bool{}
	var matched []scopeEntry
	for _, e := range v.entries {
		if isObscure(e.game, e.agg, v.now) {
			p.ObscureCount++
			if q.HideObscure {
				continue
			}
		}
		mine := len(e.agg.mine) > 0
		everyone := members > 0 && len(e.agg.owners) >= members
		p.Total++
		if mine {
			p.Counts.Mine++
		} else {
			p.Counts.Missing++
		}
		if everyone {
			p.Counts.Everyone++
		}
		for _, set := range e.agg.owners {
			for st := range set {
				present[st] = true
			}
		}

		if sc.Group {
			if (q.Own == OwnMine && !mine) || (q.Own == OwnMissing && mine) || (q.Own == OwnEveryone && !everyone) {
				continue
			}
			if len(q.Owners) > 0 && !slices.ContainsFunc(q.Owners, func(u int64) bool { return e.agg.owners[u] != nil }) {
				continue
			}
		}
		if len(q.Stores) > 0 && !e.agg.ownsAny(q.Stores) {
			continue
		}
		if needle != "" && !e.matches(needle) {
			continue
		}
		matched = append(matched, e)
	}
	p.Counts.All = p.Total
	p.PresentStores = storeList(present)
	p.FilteredTotal = len(matched)

	start := min(q.Offset, len(matched))
	end := start + min(q.Limit, len(matched)-start)
	p.Games = make([]Card, 0, end-start)
	if start < end {
		for _, e := range sortEntries(matched, q.Sort, q.Locale)[start:end] {
			p.Games = append(p.Games, s.card(e.game, e.agg, v.order, v.now))
		}
	}
	if end < len(matched) {
		p.HasMore, p.NextOffset = true, &end
	}
	p.ETag, err = contentTag(p)
	return p, err
}
