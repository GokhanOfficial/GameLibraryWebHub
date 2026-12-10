// SPDX-License-Identifier: AGPL-3.0-or-later

package igdb

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

const timeToBeatEndpoint = "game_time_to_beats"

// TimeToBeat holds IGDB's average completion times in seconds and submission count.
type TimeToBeat struct {
	Hastily    int64 `json:"hastily"`
	Normally   int64 `json:"normally"`
	Completely int64 `json:"completely"`
	Count      int64 `json:"count"`
}

// TimeToBeats fetches completion times keyed by IGDB game ID. Games without a
// row are absent. An error in any request discards all results from the call.
func (c *Client) TimeToBeats(ctx context.Context, ids []int64) (map[int64]TimeToBeat, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	uniq, _ := uniqueGameIDs(ids)
	out := make(map[int64]TimeToBeat, len(uniq))
	for chunk := range slices.Chunk(uniq, GameBatchSize) {
		body := fmt.Sprintf("fields game_id,hastily,normally,completely,count; where game_id = (%s); limit %d;",
			formatGameIDs(chunk), pageLimit)
		data, err := c.query(ctx, timeToBeatEndpoint, body)
		if err != nil {
			return nil, err
		}
		var rows []struct {
			GameID int64 `json:"game_id"`
			TimeToBeat
		}
		if err := json.Unmarshal(data, &rows); err != nil || rows == nil {
			return nil, fmt.Errorf("igdb: %s: malformed response: %w", timeToBeatEndpoint, ErrUpstream)
		}
		for _, row := range rows {
			if _, duplicate := out[row.GameID]; duplicate || !slices.Contains(chunk, row.GameID) {
				return nil, fmt.Errorf("igdb: %s: unexpected game ID: %w", timeToBeatEndpoint, ErrUpstream)
			}
			out[row.GameID] = row.TimeToBeat
		}
	}
	return out, nil
}
