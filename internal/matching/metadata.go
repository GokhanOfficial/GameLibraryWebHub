// SPDX-License-Identifier: AGPL-3.0-or-later

package matching

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/igdb"
)

// RefreshMetadata fills summary, genres, release date and artwork from IGDB
// for games that have an igdb_id and no metadata yet or metadata older than
// MetadataMaxAge. It returns how many games it updated. Values IGDB lacks keep
// what the game has (store artwork stays the fallback, D15).
func (s *Service) RefreshMetadata(ctx context.Context) (int, error) {
	if !s.IGDBEnabled() {
		return 0, nil
	}
	total := 0
	for {
		n, listed, err := s.metadataBatch(ctx)
		total += n
		if err != nil {
			return total, err
		}
		if listed < s.batch {
			return total, nil
		}
	}
}

func (s *Service) metadataBatch(ctx context.Context) (updated, listed int, err error) {
	now := s.now()
	rows, err := func() ([]sqlc.MatchListGamesNeedingMetadataRow, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.q.MatchListGamesNeedingMetadata(ctx, sqlc.MatchListGamesNeedingMetadataParams{
			MetadataUpdatedAt: sql.NullInt64{Int64: now.Add(-MetadataMaxAge).Unix(), Valid: true},
			Limit:             int64(s.batch),
		})
	}()
	if err != nil {
		return 0, 0, fmt.Errorf("matching: list metadata queue: %w", err)
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.IgdbID.Int64)
	}
	slices.Sort(ids)
	// Network lookup runs outside s.mu so background metadata refreshes never
	// stall a concurrent store sync.
	games, err := s.igdb.Games(ctx, ids)
	if err != nil {
		return 0, 0, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("matching: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlc.New(tx)
	for _, r := range rows {
		g, ok := games[r.IgdbID.Int64]
		if !ok {
			// IGDB no longer lists it: try again after the usual interval
			// instead of on every pass.
			if err := q.MatchTouchGameMetadata(ctx, sqlc.MatchTouchGameMetadataParams{
				MetadataUpdatedAt: sql.NullInt64{Int64: now.Unix(), Valid: true}, ID: r.ID,
			}); err != nil {
				return 0, 0, fmt.Errorf("matching: touch game: %w", err)
			}
			continue
		}
		if err := q.MatchApplyIGDBMetadata(ctx, metadataParams(r.ID, g, now.Unix())); err != nil {
			return 0, 0, fmt.Errorf("matching: apply metadata: %w", err)
		}
		updated++
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("matching: commit: %w", err)
	}
	return updated, len(rows), nil
}

func metadataParams(gameID int64, g igdb.Game, at int64) sqlc.MatchApplyIGDBMetadataParams {
	genres := g.Genres
	if genres == nil {
		genres = []string{}
	}
	raw, _ := json.Marshal(genres) // a string slice always marshals
	return sqlc.MatchApplyIGDBMetadataParams{
		Summary:     textOrNull(g.Summary),
		Genres:      string(raw),
		ReleaseDate: textOrNull(g.ReleaseDate()),
		CoverUrl:    textOrNull(g.CoverURL()),
		HeroUrl:     textOrNull(g.HeroURL()),
		At:          sql.NullInt64{Int64: at, Valid: true},
		ID:          gameID,

		IgdbNormalizedTitle: textOrNull(Normalize(g.Name)),
		IgdbRatingCount:     sql.NullInt64{Int64: int64(max(0, g.TotalRatingCount)), Valid: true},
		IgdbCriticCount:     sql.NullInt64{Int64: int64(max(0, g.AggregatedRatingCount)), Valid: true},
		IgdbHypes:           sql.NullInt64{Int64: int64(max(0, g.Hypes)), Valid: true},
		IgdbAgeRatingsCount: sql.NullInt64{Int64: int64(max(0, g.AgeRatingsCount)), Valid: true},
	}
}

func textOrNull(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
