// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestAdminUsersListPatchDelete(t *testing.T) {
	w := newWorld(t)
	bob := w.newUser("bob")
	bobID := userID(t, bob)
	adminID := userID(t, w.admin)

	st, body, _ := w.admin.call("GET", "/api/v1/admin/users", nil)
	users := body["users"].([]any)
	if st != 200 || len(users) != 2 || users[0].(map[string]any)["role"] != "admin" {
		t.Fatalf("list = %d %v", st, body)
	}
	if s := toJSON(body); strings.Contains(s, "password") || strings.Contains(s, "Hash") {
		t.Fatalf("list leaks credentials: %s", s)
	}
	if users[1].(map[string]any)["invitedBy"] != float64(1) || users[1].(map[string]any)["disabled"] != false {
		t.Fatalf("bob = %v", users[1])
	}

	// Guards.
	st, body, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+adminID, map[string]any{"role": "user"})
	if st != 409 || errCode(body) != "last_admin" {
		t.Fatalf("demote last admin = %d %v", st, body)
	}
	st, body, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+adminID, map[string]any{"disabled": true})
	if st != 409 || errCode(body) != "cannot_disable_self" {
		t.Fatalf("disable self = %d %v", st, body)
	}
	st, body, _ = w.admin.call("DELETE", "/api/v1/admin/users/"+adminID, nil)
	if st != 409 || errCode(body) != "cannot_delete_self" {
		t.Fatalf("delete self = %d %v", st, body)
	}
	if st, body, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"role": "root"}); st != 400 || errCode(body) != "role_invalid" {
		t.Fatalf("bad role = %d %v", st, body)
	}
	if st, body, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"password": "x"}); st != 400 || errCode(body) != "unknown_field" {
		t.Fatalf("unknown field = %d %v", st, body)
	}
	if st, _, _ = w.admin.call("PATCH", "/api/v1/admin/users/9999", map[string]any{"role": "user"}); st != 404 {
		t.Fatalf("unknown user = %d", st)
	}

	// Promote bob, then the original admin can be demoted by bob, but bob is last.
	st, body, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"role": "admin"})
	if st != 200 || body["user"].(map[string]any)["role"] != "admin" {
		t.Fatalf("promote = %d %v", st, body)
	}
	if st, _, _ = bob.call("GET", "/api/v1/admin/users", nil); st != 200 {
		t.Fatalf("promoted user is not admin on the next request: %d", st)
	}
	if st, _, _ = bob.call("PATCH", "/api/v1/admin/users/"+adminID, map[string]any{"role": "user"}); st != 200 {
		t.Fatalf("demote original admin = %d", st)
	}
	if st, _, _ = w.admin.call("GET", "/api/v1/admin/users", nil); st != 403 {
		t.Fatalf("demoted admin still has access: %d", st)
	}
	st, body, _ = bob.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"role": "user"})
	if st != 409 || errCode(body) != "last_admin" {
		t.Fatalf("demote only admin = %d %v", st, body)
	}
	st, body, _ = bob.call("DELETE", "/api/v1/admin/users/"+adminID, nil)
	if st != 204 {
		t.Fatalf("delete user = %d %v", st, body)
	}
	if st, _, _ = w.admin.call("GET", "/api/v1/auth/me", nil); st != 401 {
		t.Fatalf("deleted user's session still valid: %d", st)
	}
}

func TestDisablingUserRevokesSessionsAndBlocksLogin(t *testing.T) {
	w := newWorld(t)
	bob := w.newUser("bob")
	bobID := userID(t, bob)
	second := newClient(t, w.srv)
	if st, _, _ := second.call("POST", "/api/v1/auth/login", map[string]string{"username": "bob", "password": "password-123"}); st != 200 {
		t.Fatal("second login")
	}

	st, body, _ := w.admin.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"disabled": true})
	u := body["user"].(map[string]any)
	if st != 200 || u["disabled"] != true || u["disabledAt"] == nil {
		t.Fatalf("disable = %d %v", st, body)
	}
	for _, c := range []*client{bob, second} {
		if st, _, _ := c.call("GET", "/api/v1/auth/me", nil); st != 401 {
			t.Fatalf("session survived disable: %d", st)
		}
	}
	if st, body, _ := newClient(t, w.srv).call("POST", "/api/v1/auth/login", map[string]string{"username": "bob", "password": "password-123"}); st != 401 {
		t.Fatalf("disabled login = %d %v", st, body)
	}
	if st, _, _ = w.admin.call("PATCH", "/api/v1/admin/users/"+bobID, map[string]any{"disabled": false}); st != 200 {
		t.Fatal("enable")
	}
	if st, _, _ := newClient(t, w.srv).call("POST", "/api/v1/auth/login", map[string]string{"username": "bob", "password": "password-123"}); st != 200 {
		t.Fatalf("login after enable = %d", st)
	}
}

func TestDeletingOwnerTransfersGroups(t *testing.T) {
	w := newWorld(t)
	alice, bob := w.newUser("alice"), w.newUser("bob")
	gid := w.newGroup(alice, "Crew")
	if st, _, _ := alice.call("POST", "/api/v1/groups/"+gid+"/members", map[string]string{"username": "bob"}); st != 201 {
		t.Fatal("add bob")
	}
	solo := w.newGroup(alice, "Solo")
	if st, _, _ := w.admin.call("DELETE", "/api/v1/admin/users/"+userID(t, alice), nil); st != 204 {
		t.Fatal("delete alice")
	}
	st, body, _ := bob.call("GET", "/api/v1/groups/"+gid, nil)
	if st != 200 || body["group"].(map[string]any)["role"] != "owner" {
		t.Fatalf("bob after succession = %d %v", st, body)
	}
	if st, _, _ = w.admin.call("GET", "/api/v1/groups/"+solo, nil); st != 404 {
		t.Fatalf("solo group should be gone: %d", st)
	}
}

func TestAdminSettings(t *testing.T) {
	w := newWorld(t)
	st, body, _ := w.admin.call("GET", "/api/v1/admin/settings", nil)
	si, _ := body["sync.interval"].(map[string]any)
	if st != 200 || si["value"] != "12h" || si["locked"] != false || si["source"] != "default" {
		t.Fatalf("get = %d %v", st, body)
	}
	if sk := body["steam.api_key"].(map[string]any); sk["value"].(map[string]any)["set"] != false {
		t.Fatalf("steam key = %v", sk)
	}
	st, body, _ = w.admin.call("PATCH", "/api/v1/admin/settings", map[string]any{"sync.interval": "6h"})
	if st != 200 || body["sync.interval"].(map[string]any)["source"] != "db" || body["sync.interval"].(map[string]any)["value"] != "6h" {
		t.Fatalf("patch = %d %v", st, body)
	}
	for _, tc := range []struct {
		body any
		st   int
		code string
	}{
		{map[string]any{"sync.interval": "1m"}, 400, "setting_invalid"},
		{map[string]any{"sync.interval": 5}, 400, "setting_invalid"},
		{map[string]any{"nope": "x"}, 400, "unknown_setting"},
		{map[string]any{"steam.api_key": "k"}, 409, "setting_locked"},
	} {
		st, body, _ := w.admin.call("PATCH", "/api/v1/admin/settings", tc.body)
		if st != tc.st || errCode(body) != tc.code {
			t.Errorf("%v = %d %v", tc.body, st, body)
		}
	}

}
