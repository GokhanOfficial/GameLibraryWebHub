// SPDX-License-Identifier: AGPL-3.0-or-later

package giveaways

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/db"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/db/sqlc"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/imgproxy"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/library"
)

func TestSourceHealthAndSnapshotIsolation(t *testing.T) {
	conn, err := db.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.Migrate(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, "INSERT INTO users (id, username, display_name, password_hash, role, password_changed_at, created_at) VALUES (1,'viewer','Viewer','unused','user',1,1)")
	mustExec(t, conn, "INSERT INTO games (id,title,sort_title,normalized_title,created_at) VALUES (11,'Different Game','Different Game','different game',1),(12,'Example Lunar','Example Lunar','example lunar',1),(13,'Other Platform','Other Platform','example lunar',1)")
	mustExec(t, conn, "INSERT INTO store_products (store,store_product_id,title,game_id,created_at,updated_at) VALUES ('epic','space:item','Different Game',11,1,1),('gog','45','Example Lunar',12,1,1),('steam','46','Other Platform',13,1,1)")
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	first := now.Unix()
	stage := 0
	makeItem := func(title, store string, ids productIDs) Item {
		expires := now.Add(48 * time.Hour)
		return Item{ExternalID: "shared-id", Title: title, RedeemStore: store, URL: "https://example.com/claim",
			DetailsURL: "https://example.com/details", Published: now, Expires: &expires,
			Games: []ItemGame{{Title: title, IDs: ids}}}
	}
	epic := testSource{sourceEpic, func(context.Context) ([]Item, error) {
		switch stage {
		case 1:
			return nil, errors.New("sanitized fixture failure")
		case 2:
			return nil, nil
		default:
			return []Item{makeItem("Epic Name", sourceEpic, productIDs{sourceEpic: {"space:item"}})}, nil
		}
	}}
	luna := testSource{sourceLuna, func(context.Context) ([]Item, error) {
		title := "Luna Name"
		store := sourceEpic
		if stage > 0 {
			title, store = "Example Lunar", "gog"
		}
		item := makeItem(title, store, nil)
		item.Requires = "prime"
		if stage == 0 {
			item.Games[0].IDs = productIDs{sourceEpic: {"space:item"}}
		}
		return []Item{item}, nil
	}}
	signer := imgproxy.NewSigner(bytes.Repeat([]byte{1}, 32))
	svc := New(Options{DB: conn, Sources: []Source{luna, epic}, Library: library.New(conn, signer, nil), Signer: signer, Now: func() time.Time { return now }})
	read := func() Response {
		t.Helper()
		got, err := svc.List(t.Context(), 1, library.Scope{}, false)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := svc.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	initial := read()
	if initial.UnownedCount != 1 || len(initial.Giveaways) != 1 || initial.Giveaways[0].Source != sourceEpic ||
		initial.Giveaways[0].Games[0].GameID == nil || *initial.Giveaways[0].Games[0].GameID != 11 {
		t.Fatalf("priority or exact ownership match wrong: %+v", initial)
	}
	for stage = 1; stage <= 2; stage++ {
		now = now.Add(time.Hour)
		if stage == 2 {
			mustExec(t, conn, "INSERT INTO store_products (store,store_product_id,title,game_id,created_at,updated_at) VALUES ('gog','46','Other Platform',13,1,1)")
		}
		if err := svc.refresh(t.Context()); (err != nil) != (stage == 1) {
			t.Fatalf("stage %d refresh = %v", stage, err)
		}
		got := read()
		if got.UnownedCount != 2 || len(got.Giveaways) != 2 || got.UpdatedAt == nil || *got.UpdatedAt != now.Unix() {
			t.Fatalf("stage %d lost a snapshot: %+v", stage, got)
		}
		if len(got.Sources) != 3 || got.Sources[0].Enabled || got.Sources[0].OK ||
			got.Sources[1].ID != sourceEpic || !got.Sources[1].Enabled || got.Sources[1].OK ||
			got.Sources[1].UpdatedAt == nil || *got.Sources[1].UpdatedAt != first ||
			got.Sources[2].ID != sourceLuna || !got.Sources[2].OK || got.Sources[2].UpdatedAt == nil || *got.Sources[2].UpdatedAt != now.Unix() {
			t.Fatalf("stage %d wrong source status: %+v", stage, got.Sources)
		}
		lunar := got.Giveaways[1]
		if lunar.Source != sourceLuna {
			t.Fatalf("missing Luna giveaway: %+v", lunar)
		}
		match := lunar.Games[0].GameID
		if stage == 1 && (match == nil || *match != 12) {
			t.Fatalf("Luna matching ignored redemption store: %+v", lunar)
		}
		if stage == 2 && match != nil {
			t.Fatalf("Luna matched an ambiguous title: %+v", lunar)
		}
	}
}

func TestDedupUsesStoreProductBeforeTitle(t *testing.T) {
	for _, tc := range []struct {
		name, epicID, itadID, itadStore string
		itadStart                       int64
		want                            int
	}{
		{"title fallback", "folder:item", "", "epic", 10, 1},
		{"same product", "folder:item", "folder:item", "epic", 10, 1},
		{"distinct products", "folder:item", "folder:other", "epic", 10, 2},
		{"distinct stores", "folder:item", "", "gog", 10, 2},
		{"disjoint windows", "folder:item", "folder:item", "epic", 20, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := []sqlc.Giveaway{
				{ID: 1, Source: sourceITAD, RedeemStore: nonempty(tc.itadStore), PublishedAt: tc.itadStart},
				{ID: 2, Source: sourceEpic, RedeemStore: nonempty("epic"), PublishedAt: 5, ExpiresAt: unixTime(time.Unix(20, 0))},
			}
			storeIDs := "{}"
			if tc.itadID != "" {
				storeIDs = fmt.Sprintf(`{"epic":[%q]}`, tc.itadID)
			}
			games := []sqlc.GiveawayGame{
				{GiveawayID: 1, Title: "The Example Game!", StoreIds: storeIDs},
				{GiveawayID: 2, Title: "Example Game", StoreIds: fmt.Sprintf(`{"epic":[%q]}`, tc.epicID)},
			}
			got, _, err := deduplicate(rows, games)
			if err != nil || len(got) != tc.want || tc.want == 1 && got[0].Source != sourceEpic {
				t.Fatalf("deduplicate = %+v, %v", got, err)
			}
		})
	}
}

func TestDedupPrefersLunaOverITAD(t *testing.T) {
	rows := []sqlc.Giveaway{
		{ID: 1, Source: sourceITAD, RedeemStore: nonempty("gog"), PublishedAt: 1},
		{ID: 2, Source: sourceLuna, RedeemStore: nonempty("gog"), PublishedAt: 1, Requires: nonempty("prime")},
	}
	games := []sqlc.GiveawayGame{
		{GiveawayID: 1, Title: "Example Game", StoreIds: `{"gog":["15"]}`},
		{GiveawayID: 2, Title: "Example Game", StoreIds: "{}"},
	}
	got, _, err := deduplicate(rows, games)
	if err != nil || len(got) != 1 || got[0].Source != sourceLuna {
		t.Fatalf("deduplicate = %+v, %v", got, err)
	}
}
