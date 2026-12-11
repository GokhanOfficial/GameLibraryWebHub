// SPDX-License-Identifier: AGPL-3.0-or-later

package giveaways

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/itad"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/matching"
)

const lookupAge = 72 * time.Hour

var shops = [...]struct {
	id    int64
	store string
}{{61, "steam"}, {35, "gog"}, {16, "epic"}}

type productIDs map[string][]string

func normalizeProductID(store, raw string) string {
	switch store {
	case "steam", "gog":
		if store == "steam" {
			raw = strings.TrimPrefix(raw, "app/")
		}
		if n, err := strconv.ParseUint(raw, 10, 64); err == nil && n > 0 {
			return strconv.FormatUint(n, 10)
		}
	case "epic":
		// The connector stores namespace:catalogItemID. Slugs and offer
		// IDs cannot be converted to this tuple.
		namespace, item, ok := strings.Cut(raw, ":")
		if ok && namespace != "" && item != "" && !strings.ContainsAny(namespace+item, "/\\: \t\r\n") {
			return raw
		}
	}
	return ""
}

// lookupProducts reads cached identifiers and batches stale or missing IDs.
// Failed batches keep their last known identifiers and can retry next time.
func (s *itadSource) lookupProducts(ctx context.Context, rows []itad.Giveaway, now time.Time) (map[string]productIDs, map[string]productIDs, error) {
	out := map[string]productIDs{}
	var pending []string
	cutoff := now.Add(-lookupAge).Unix()
	for _, row := range rows {
		for _, game := range row.Games {
			if _, seen := out[game.ID]; seen {
				continue
			}
			var ids productIDs
			cached, err := s.q.ITADGetLookup(ctx, game.ID)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				pending = append(pending, game.ID)
			case err != nil:
				return nil, nil, err
			default:
				if err := json.Unmarshal([]byte(cached.ShopIds), &ids); err != nil {
					return nil, nil, err
				}
				if cached.CheckedAt <= cutoff {
					pending = append(pending, game.ID)
				}
			}
			out[game.ID] = ids
		}
	}
	newLookups := map[string]productIDs{}
	for batch := range slices.Chunk(pending, 50) {
		found := make(map[string]productIDs, len(batch))
		for _, shop := range shops {
			data, err := s.client.Lookup(ctx, shop.id, batch)
			if err != nil {
				if ctx.Err() != nil {
					return nil, nil, ctx.Err()
				}
				s.log.WarnContext(ctx, "giveaways: shop ID lookup failed", "shop", shop.id, "err", err)
				return out, newLookups, nil
			}
			for _, id := range batch {
				for _, raw := range data[id] {
					if normalized := normalizeProductID(shop.store, raw); normalized != "" {
						if found[id] == nil {
							found[id] = productIDs{}
						}
						found[id][shop.store] = append(found[id][shop.store], normalized)
					}
				}
			}
		}
		for _, id := range batch {
			out[id] = found[id]
			newLookups[id] = found[id]
		}
	}
	return out, newLookups, nil
}

func resolveItemGame(ctx context.Context, q *sqlc.Queries, source, store string, game ItemGame) (sql.NullInt64, error) {
	switch source {
	case sourceITAD:
		return resolveGame(ctx, q, game.IDs, game.Title)
	case sourceEpic:
		matched, err := resolveProducts(ctx, q, productIDs{sourceEpic: game.IDs[sourceEpic]})
		if errors.Is(err, errAmbiguousProduct) {
			return sql.NullInt64{}, nil
		}
		if err != nil || matched.Valid {
			return matched, err
		}
		// Edition promos and vaulted holiday mystery offers often carry an offer
		// or placeholder catalog item that differs from the owned library item.
		return resolveTitle(ctx, q, sourceEpic, game.Title)
	case sourceLuna:
		title := matching.Normalize(game.Title)
		if store == "" || title == "" {
			return sql.NullInt64{}, nil
		}
		games, err := q.GiveawayGamesByStoreTitle(ctx, sqlc.GiveawayGamesByStoreTitleParams{Store: store, NormalizedTitle: title})
		return uniqueGame(games, err)
	default:
		return sql.NullInt64{}, nil
	}
}

func resolveTitle(ctx context.Context, q *sqlc.Queries, store, rawTitle string) (sql.NullInt64, error) {
	title := matching.Normalize(rawTitle)
	if title == "" {
		return sql.NullInt64{}, nil
	}
	if store != "" {
		games, err := q.GiveawayGamesByStoreTitle(ctx, sqlc.GiveawayGamesByStoreTitleParams{Store: store, NormalizedTitle: title})
		if err != nil || len(games) > 0 {
			return uniqueGame(games, err)
		}
	}
	games, err := q.GiveawayGamesByTitle(ctx, title)
	return uniqueGame(games, err)
}

func resolveStoredGame(ctx context.Context, q *sqlc.Queries, source, store string, game sqlc.GiveawayGame) (sql.NullInt64, error) {
	if game.GameID.Valid {
		return game.GameID, nil
	}
	var ids productIDs
	if game.StoreIds != "" {
		if err := json.Unmarshal([]byte(game.StoreIds), &ids); err != nil {
			return sql.NullInt64{}, err
		}
	}
	return resolveItemGame(ctx, q, source, store, ItemGame{Title: game.Title, IDs: ids})
}

func resolveGame(ctx context.Context, q *sqlc.Queries, ids productIDs, title string) (sql.NullInt64, error) {
	matched, err := resolveProducts(ctx, q, ids)
	if errors.Is(err, errAmbiguousProduct) {
		return sql.NullInt64{}, nil
	}
	normalized := matching.Normalize(title)
	if err != nil || matched.Valid || normalized == "" {
		return matched, err
	}
	games, err := q.GiveawayGamesByTitle(ctx, normalized)
	return uniqueGame(games, err)
}

func uniqueGame(games []int64, err error) (sql.NullInt64, error) {
	if err != nil || len(games) != 1 {
		return sql.NullInt64{}, err
	}
	return sql.NullInt64{Int64: games[0], Valid: true}, nil
}

var errAmbiguousProduct = errors.New("conflicting giveaway product identifiers")

func resolveProducts(ctx context.Context, q *sqlc.Queries, ids productIDs) (sql.NullInt64, error) {
	var matched sql.NullInt64
	for _, shop := range shops {
		for _, id := range ids[shop.store] {
			game, err := q.GiveawayGameByProduct(ctx, sqlc.GiveawayGameByProductParams{Store: shop.store, StoreProductID: id})
			switch {
			case errors.Is(err, sql.ErrNoRows):
				continue
			case err != nil:
				return sql.NullInt64{}, err
			case matched.Valid && matched != game:
				return sql.NullInt64{}, errAmbiguousProduct
			default:
				matched = game
			}
		}
	}
	return matched, nil
}
