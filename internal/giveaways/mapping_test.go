// SPDX-License-Identifier: AGPL-3.0-or-later

package giveaways

import "testing"

func TestNormalizeProductID(t *testing.T) {
	for _, tt := range []struct {
		store, raw, want string
	}{
		{"steam", "app/220", "220"},
		{"steam", "220", "220"},
		{"steam", "sub/220", ""},
		{"steam", "bundle/220", ""},
		{"steam", "app/0", ""},
		{"gog", "1200012345", "1200012345"},
		{"gog", "the-example-game", ""},
		{"epic", "namespace:catalogitem", "namespace:catalogitem"},
		{"epic", "the-example-game", ""},
		{"epic", "offer/namespace:catalogitem", ""},
		{"amazon", "A-LOCAL-ID", ""},
	} {
		if got := normalizeProductID(tt.store, tt.raw); got != tt.want {
			t.Errorf("%s %q = %q, want %q", tt.store, tt.raw, got, tt.want)
		}
	}
}
