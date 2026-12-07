// SPDX-License-Identifier: AGPL-3.0-or-later

package matching

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/igdb"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/imgproxy"
)

// Defaults for Options.
const (
	DefaultBatch    = 100
	DefaultInterval = 15 * time.Minute
	DefaultBackoff  = 15 * time.Minute
	// MetadataMaxAge is how old IGDB metadata may get before it is refreshed.
	MetadataMaxAge = 30 * 24 * time.Hour
	// RecheckAfter is how long a product IGDB did not know waits before it is
	// looked up again.
	RecheckAfter = 30 * 24 * time.Hour
)

// IGDB is the part of the IGDB client the matcher uses.
type IGDB interface {
	Configured() bool
	LookupExternal(ctx context.Context, refs []igdb.ExternalRef) (map[igdb.ExternalRef]int64, error)
	Games(ctx context.Context, ids []int64) (map[int64]igdb.Game, error)
}

// Options configures a Service.
type Options struct {
	DB *sql.DB
	// IGDB may be nil or unconfigured: matching then uses titles only.
	IGDB IGDB
	// SteamGridDB may be nil or unconfigured: banners then stay on store or
	// IGDB fallback artwork.
	SteamGridDB SteamGridDB
	// Signer signs artwork URLs in admin responses. Optional.
	Signer *imgproxy.Signer
	Log    *slog.Logger
	// Now is a test hook.
	Now func() time.Time
	// Batch is the number of products per lookup (default 100).
	Batch int
	// Interval is the pause between background passes (default 15 minutes)
	// and Backoff the pause after a failed one (default 15 minutes).
	Interval time.Duration
	Backoff  time.Duration
}

// Service matches store products onto canonical games and keeps IGDB
// metadata fresh. It is safe for concurrent use; batches run one at a time.
type Service struct {
	db     *sql.DB
	q      *sqlc.Queries
	igdb   IGDB
	sgdb   SteamGridDB
	signer *imgproxy.Signer
	log    *slog.Logger
	now    func() time.Time
	batch  int

	interval, backoff time.Duration

	mu    sync.Mutex // one batch at a time
	nudge chan struct{}
}

// NewService returns a Service.
func NewService(o Options) *Service {
	s := &Service{
		db: o.DB, q: sqlc.New(o.DB), igdb: o.IGDB, sgdb: o.SteamGridDB, signer: o.Signer, log: o.Log, now: o.Now,
		batch: o.Batch, interval: o.Interval, backoff: o.Backoff,
		nudge: make(chan struct{}, 1),
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.batch <= 0 {
		s.batch = DefaultBatch
	}
	if s.interval <= 0 {
		s.interval = DefaultInterval
	}
	if s.backoff <= 0 {
		s.backoff = DefaultBackoff
	}
	return s
}

// IGDBEnabled reports whether IGDB credentials are configured.
func (s *Service) IGDBEnabled() bool { return s.igdb != nil && s.igdb.Configured() }

// Nudge asks the background job to run soon. It never blocks.
func (s *Service) Nudge() {
	select {
	case s.nudge <- struct{}{}:
	default:
	}
}

// Run is the background job: it looks up every unlocked product IGDB has not
// seen yet, re-checks products it did not know long ago, and refreshes stale
// metadata. Progress lives in the database (igdb_checked_at,
// metadata_updated_at), so a restart resumes where it stopped. Without
// credentials it logs one line and returns: title matching happens in
// MatchUnmatched.
func (s *Service) Run(ctx context.Context) {
	if !s.IGDBEnabled() && !s.SteamGridDBEnabled() {
		s.log.InfoContext(ctx, "IGDB and SteamGridDB credentials are not set: products are matched by title only; set GGL_IGDB_CLIENT_ID/GGL_IGDB_CLIENT_SECRET or GGL_STEAMGRIDDB_API_KEY to enable enrichment")
		return
	}
	for {
		wait := s.interval
		if err := s.Pass(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			s.log.WarnContext(ctx, "matching: background pass failed, will retry", "err", err, "retry_in", s.backoff.String())
			wait = s.backoff
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		case <-s.nudge:
			t.Stop()
		}
	}
}

// Pass runs one background pass: IGDB backfill and metadata refresh (when
// configured), followed by SteamGridDB banner enrichment (when configured).
func (s *Service) Pass(ctx context.Context) error {
	if s.IGDBEnabled() {
		n, err := s.Backfill(ctx)
		if n > 0 {
			s.log.InfoContext(ctx, "matching: looked up products at IGDB", "products", n)
		}
		if err != nil {
			return err
		}
		m, err := s.RefreshMetadata(ctx)
		if m > 0 {
			s.log.InfoContext(ctx, "matching: refreshed IGDB metadata", "games", m)
		}
		if err != nil {
			return err
		}
	}
	if s.SteamGridDBEnabled() {
		b, err := s.RefreshBanners(ctx)
		if b > 0 {
			s.log.InfoContext(ctx, "matching: refreshed SteamGridDB banners", "games", b)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// MatchUnmatched gives every unlocked product without a game one. With IGDB
// configured a failed lookup falls back to titles, and the background job
// looks the product up again later. It returns how many products were
// matched.
func (s *Service) MatchUnmatched(ctx context.Context) (int, error) {
	total := 0
	for {
		n, listed, err := s.unmatchedBatch(ctx)
		total += n
		if err != nil {
			return total, err
		}
		if listed < s.batch {
			break
		}
	}
	if s.IGDBEnabled() {
		// New products, and products whose external ids a sync just changed,
		// wait for the job; wake it instead of waiting for the next interval.
		if pending, err := s.q.MatchCountIGDBPending(ctx); err == nil && pending > 0 {
			s.Nudge()
		}
	}
	if s.SteamGridDBEnabled() {
		if pending, err := s.q.MatchCountBannersPending(ctx); err == nil && pending > 0 {
			s.Nudge()
		}
	}
	return total, nil
}

func (s *Service) unmatchedBatch(ctx context.Context) (matched, listed int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	products, err := s.q.MatchListUnmatched(ctx, int64(s.batch))
	if err != nil {
		return 0, 0, fmt.Errorf("matching: list unmatched: %w", err)
	}
	n, err := s.process(ctx, products, false)
	return n, len(products), err
}

// Backfill looks up products that were never checked at IGDB, then products
// IGDB did not know a long time ago, in batches. A failed lookup stops it
// (nothing is marked checked), so it resumes cleanly on the next call.
func (s *Service) Backfill(ctx context.Context) (int, error) {
	if !s.IGDBEnabled() {
		return 0, nil
	}
	total := 0
	for {
		n, err := s.backfillBatch(ctx)
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, nil
		}
	}
}

func (s *Service) backfillBatch(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	products, err := s.q.MatchListIGDBPending(ctx, int64(s.batch))
	if err != nil {
		return 0, fmt.Errorf("matching: list pending: %w", err)
	}
	if len(products) == 0 {
		cutoff := s.now().Add(-RecheckAfter).Unix()
		products, err = s.q.MatchListIGDBStale(ctx, sqlc.MatchListIGDBStaleParams{IgdbCheckedAt: sql.NullInt64{Int64: cutoff, Valid: true}, Limit: int64(s.batch)})
		if err != nil {
			return 0, fmt.Errorf("matching: list stale: %w", err)
		}
	}
	if len(products) == 0 {
		return 0, nil
	}
	if _, err := s.process(ctx, products, true); err != nil {
		return 0, err
	}
	return len(products), nil
}

// PendingLookups counts unlocked products IGDB has not looked at yet.
func (s *Service) PendingLookups(ctx context.Context) (int64, error) {
	return s.q.MatchCountIGDBPending(ctx)
}

// process matches a batch of products. With IGDB configured it first asks
// IGDB for all of them at once (outside any transaction), then applies the
// results in one transaction. strict makes a failed lookup an error and
// leaves the products untouched; otherwise the batch continues with title
// matching and the products stay unchecked. It returns how many products got
// (or kept) a game.
func (s *Service) process(ctx context.Context, products []sqlc.StoreProduct, strict bool) (int, error) {
	if len(products) == 0 {
		return 0, nil
	}
	found := map[igdb.ExternalRef]int64{}
	looked := false
	if s.IGDBEnabled() {
		refs := make([]igdb.ExternalRef, 0, len(products))
		for _, p := range products {
			refs = append(refs, productRefs(p)...)
		}
		if len(refs) == 0 {
			looked = true // nothing to ask, so nothing can be found
		} else {
			res, err := s.igdb.LookupExternal(ctx, refs)
			switch {
			case err == nil:
				found, looked = res, true
			case strict || ctx.Err() != nil:
				return 0, err
			default:
				s.log.WarnContext(ctx, "matching: IGDB lookup failed, matching by title", "err", err)
			}
		}
	}

	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("matching: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlc.New(tx)
	matched := 0
	for _, listed := range products {
		p, err := q.MatchGetProduct(ctx, listed.ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("matching: load product: %w", err)
		}
		if p.MatchLocked != 0 {
			continue
		}
		var id sql.NullInt64
		if looked {
			if v := resolve(found, p); v > 0 {
				id = sql.NullInt64{Int64: v, Valid: true}
			}
			if _, err := q.MatchMarkProductChecked(ctx, sqlc.MatchMarkProductCheckedParams{
				IgdbID: id, CheckedAt: sql.NullInt64{Int64: now.Unix(), Valid: true}, ID: p.ID,
			}); err != nil {
				return 0, fmt.Errorf("matching: mark checked: %w", err)
			}
		}
		switch {
		case id.Valid:
			if err := attachIGDB(ctx, q, p, id.Int64, now); err != nil {
				return 0, err
			}
			matched++
		case !p.GameID.Valid:
			res, err := matchProduct(ctx, q, p, now)
			if err != nil {
				return 0, err
			}
			if !res.Skipped {
				matched++
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("matching: commit: %w", err)
	}
	return matched, nil
}

// productRefs reads the connector's external ids stored on the product.
func productRefs(p sqlc.StoreProduct) []igdb.ExternalRef {
	if !p.ExternalIds.Valid || p.ExternalIds.String == "" {
		return nil
	}
	var ids map[string]string
	if err := json.Unmarshal([]byte(p.ExternalIds.String), &ids); err != nil {
		return nil
	}
	return igdb.RefsFor(ids)
}

// resolve returns the IGDB game a product's references resolved to, trying
// them in order of reliability; 0 when none resolved.
func resolve(found map[igdb.ExternalRef]int64, p sqlc.StoreProduct) int64 {
	for _, ref := range productRefs(p) {
		if id := found[ref]; id > 0 {
			return id
		}
	}
	return 0
}

// attachIGDB puts an unlocked product into the game for IGDB game igdbID.
//
//  1. A game with that igdb_id exists: join it.
//  2. Otherwise the product's current game adopts the id when it has none and
//     none of its other products resolved to a different IGDB game.
//  3. Otherwise the product moves to a new game that carries the id.
//
// A game left without products is deleted, and its hidden-game rows follow
// the product to its new game. Re-running with the same input changes
// nothing.
func attachIGDB(ctx context.Context, q *sqlc.Queries, p sqlc.StoreProduct, igdbID int64, now time.Time) error {
	target, err := q.MatchGameByIGDB(ctx, sql.NullInt64{Int64: igdbID, Valid: true})
	switch {
	case err == nil:
		return moveProduct(ctx, q, p, target.ID, now)
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("matching: find igdb game: %w", err)
	}

	if p.GameID.Valid {
		cur, err := q.MatchGetGame(ctx, p.GameID.Int64)
		if err != nil {
			return fmt.Errorf("matching: load game: %w", err)
		}
		if !cur.IgdbID.Valid {
			conflicts, err := q.MatchSiblingConflicts(ctx, sqlc.MatchSiblingConflictsParams{
				GameID: p.GameID, ID: p.ID, IgdbID: sql.NullInt64{Int64: igdbID, Valid: true},
			})
			if err != nil {
				return fmt.Errorf("matching: sibling check: %w", err)
			}
			if conflicts == 0 {
				if _, err := q.MatchSetGameIGDB(ctx, sqlc.MatchSetGameIGDBParams{IgdbID: sql.NullInt64{Int64: igdbID, Valid: true}, ID: cur.ID}); err != nil {
					return fmt.Errorf("matching: set igdb id: %w", err)
				}
				return markProduct(ctx, q, p, cur.ID, now)
			}
		}
	}

	title := p.Title
	if title == "" {
		title = "Untitled"
	}
	gameID, err := q.MatchInsertIGDBGame(ctx, sqlc.MatchInsertIGDBGameParams{
		Title: title, SortTitle: SortTitle(title), NormalizedTitle: titleKey(title),
		IgdbID:    sql.NullInt64{Int64: igdbID, Valid: true},
		CoverUrl:  nullable(p.CoverUrl),
		HeroUrl:   nullable(p.HeroUrl),
		CreatedAt: now.Unix(),
	})
	if err != nil {
		return fmt.Errorf("matching: create igdb game: %w", err)
	}
	return moveProduct(ctx, q, p, gameID, now)
}

// markProduct records match_source igdb for a product already in gameID.
func markProduct(ctx context.Context, q *sqlc.Queries, p sqlc.StoreProduct, gameID int64, now time.Time) error {
	if p.GameID.Valid && p.GameID.Int64 == gameID && p.MatchSource.String == SourceIGDB {
		return nil
	}
	if _, err := q.MatchSetProduct(ctx, sqlc.MatchSetProductParams{
		GameID:      sql.NullInt64{Int64: gameID, Valid: true},
		MatchSource: sql.NullString{String: SourceIGDB, Valid: true},
		MatchedAt:   sql.NullInt64{Int64: now.Unix(), Valid: true},
		ID:          p.ID,
	}); err != nil {
		return fmt.Errorf("matching: attach product: %w", err)
	}
	return nil
}

// moveProduct attaches p to gameID and deletes the game it left when that
// game is now empty.
func moveProduct(ctx context.Context, q *sqlc.Queries, p sqlc.StoreProduct, gameID int64, now time.Time) error {
	if err := markProduct(ctx, q, p, gameID, now); err != nil {
		return err
	}
	if p.GameID.Valid && p.GameID.Int64 != gameID {
		return dropIfEmpty(ctx, q, p.GameID.Int64, gameID)
	}
	return nil
}

// dropIfEmpty deletes the game when no product is left in it. Hidden-game rows
// of the deleted game move to dest, so a user who hid it keeps it hidden.
func dropIfEmpty(ctx context.Context, q *sqlc.Queries, gameID, dest int64) error {
	n, err := q.MatchGameProductCount(ctx, sql.NullInt64{Int64: gameID, Valid: true})
	if err != nil {
		return fmt.Errorf("matching: count products: %w", err)
	}
	if n > 0 {
		return nil
	}
	if err := q.MatchCopyHidden(ctx, sqlc.MatchCopyHiddenParams{TargetID: dest, SourceID: gameID}); err != nil {
		return fmt.Errorf("matching: move hidden rows: %w", err)
	}
	if err := q.MatchDeleteGame(ctx, gameID); err != nil {
		return fmt.Errorf("matching: delete empty game: %w", err)
	}
	return nil
}
