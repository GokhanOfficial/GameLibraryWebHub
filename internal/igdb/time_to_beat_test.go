// SPDX-License-Identifier: AGPL-3.0-or-later

package igdb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestTimeToBeatsBatchesNumericGameIDs(t *testing.T) {
	f := newFake(t)
	ids := []int64{0, -1, 1}
	parts := make([]string, GameBatchSize)
	for i := range parts {
		id := int64(i + 1)
		ids = append(ids, id)
		parts[i] = strconv.FormatInt(id, 10)
	}
	ids = append(ids, 9223372036854775807)
	f.apiHandler = func(w http.ResponseWriter, endpoint, body string) {
		const prefix = "fields game_id,hastily,normally,completely,count; where game_id = ("
		const suffix = "); limit 500;"
		switch {
		case endpoint != "game_time_to_beats":
			t.Errorf("endpoint = %q", endpoint)
			w.WriteHeader(http.StatusBadRequest)
		case body == prefix+strings.Join(parts, ",")+suffix:
			fmt.Fprint(w, `[{"game_id":1,"hastily":3600,"normally":7200,"completely":14400,"count":3}]`)
		case body == prefix+"9223372036854775807"+suffix:
			fmt.Fprint(w, "[]")
		default:
			t.Errorf("unexpected Apicalypse body %q", body)
			w.WriteHeader(http.StatusBadRequest)
		}
	}
	got, err := f.client().TimeToBeats(context.Background(), ids)
	if err != nil || len(got) != 1 || got[1] != (TimeToBeat{Hastily: 3600, Normally: 7200, Completely: 14400, Count: 3}) {
		t.Fatalf("time to beat = %+v, %v", got, err)
	}
	if f.requestCount() != 2 {
		t.Fatalf("requests = %d, want 2", f.requestCount())
	}
}

func TestTimeToBeatsDiscardsPartialResultsOnFailure(t *testing.T) {
	f := newFake(t)
	ids := make([]int64, GameBatchSize+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	f.apiHandler = func(w http.ResponseWriter, _ string, body string) {
		if strings.Contains(body, "where game_id = (1,") {
			fmt.Fprint(w, `[{"game_id":1,"hastily":3600,"count":1}]`)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}
	got, err := f.client().TimeToBeats(context.Background(), ids)
	if got != nil || !errors.Is(err, ErrUpstream) {
		t.Fatalf("time to beat = %+v, %v; want no results and ErrUpstream", got, err)
	}
}

func TestTimeToBeatsRejectsUnusableResponses(t *testing.T) {
	for _, body := range []string{"", "null", `[{"game_id":2,"hastily":3600}]`, `[{"game_id":1},{"game_id":1}]`} {
		t.Run(body, func(t *testing.T) {
			f := newFake(t)
			f.apiHandler = func(w http.ResponseWriter, _, _ string) { fmt.Fprint(w, body) }
			got, err := f.client().TimeToBeats(context.Background(), []int64{1})
			if got != nil || !errors.Is(err, ErrUpstream) {
				t.Fatalf("time to beat = %+v, %v; want no results and ErrUpstream", got, err)
			}
		})
	}
}
