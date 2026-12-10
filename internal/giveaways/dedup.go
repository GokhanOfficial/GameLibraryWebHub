// SPDX-License-Identifier: AGPL-3.0-or-later

package giveaways

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/matching"
)

type giveawayIdentity struct {
	ids   []string
	title string
}

func deduplicate(rows []sqlc.Giveaway, games []sqlc.GiveawayGame) ([]sqlc.Giveaway, []sqlc.GiveawayGame, error) {
	stores := make(map[int64]string, len(rows))
	for _, row := range rows {
		if row.RedeemStore.Valid {
			stores[row.ID] = row.RedeemStore.String
		}
	}
	identities := make(map[int64][]giveawayIdentity, len(stores))
	for _, game := range games {
		store := stores[game.GiveawayID]
		if store == "" {
			continue
		}
		var ids productIDs
		if err := json.Unmarshal([]byte(game.StoreIds), &ids); err != nil {
			return nil, nil, err
		}
		identities[game.GiveawayID] = append(identities[game.GiveawayID], giveawayIdentity{ids[store], matching.Normalize(game.Title)})
	}
	ordered := slices.Clone(rows)
	slices.SortStableFunc(ordered, func(a, b sqlc.Giveaway) int {
		return cmp.Compare(priority(a, identities[a.ID]), priority(b, identities[b.ID]))
	})
	accepted := make(map[string][]sqlc.Giveaway)
	dropped := make(map[int64]bool)
	for _, row := range ordered {
		store := stores[row.ID]
		if store == "" {
			continue
		}
		for _, other := range accepted[store] {
			if row.Source != other.Source && overlaps(row, other) && sameGames(identities[row.ID], identities[other.ID]) {
				dropped[row.ID] = true
				break
			}
		}
		if !dropped[row.ID] {
			accepted[store] = append(accepted[store], row)
		}
	}
	rows = slices.DeleteFunc(rows, func(row sqlc.Giveaway) bool { return dropped[row.ID] })
	games = slices.DeleteFunc(games, func(game sqlc.GiveawayGame) bool { return dropped[game.GiveawayID] })
	return rows, games, nil
}

func priority(row sqlc.Giveaway, games []giveawayIdentity) int {
	switch row.Source {
	case sourceEpic:
		for _, game := range games {
			if len(game.ids) != 0 {
				return 0
			}
		}
		return 3
	case sourceLuna:
		return 1
	default:
		return 2
	}
}

func overlaps(a, b sqlc.Giveaway) bool {
	return (!a.ExpiresAt.Valid || b.PublishedAt < a.ExpiresAt.Int64) &&
		(!b.ExpiresAt.Valid || a.PublishedAt < b.ExpiresAt.Int64)
}

func sameGames(a, b []giveawayIdentity) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	// Match exact IDs before titles so a title-only entry cannot take an
	// exact match needed to identify the rest of a bundle.
	usedA, usedB := make([]bool, len(a)), make([]bool, len(b))
	for i, game := range a {
		for j, other := range b {
			if !usedB[j] && slices.ContainsFunc(game.ids, func(id string) bool { return slices.Contains(other.ids, id) }) {
				usedA[i], usedB[j] = true, true
				break
			}
		}
	}
	for i, game := range a {
		if usedA[i] {
			continue
		}
		matched := false
		for j, other := range b {
			if !usedB[j] && (len(game.ids) == 0 || len(other.ids) == 0) && game.title != "" && game.title == other.title {
				usedB[j], matched = true, true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
