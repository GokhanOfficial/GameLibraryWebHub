// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
)

const setupBody = `{"username":"admin","displayName":"Admin","password":"password-123"`

func TestInviteSprayDoesNotLockOutLogins(t *testing.T) {
	w := newWorld(t)
	_, body, _ := w.admin.call("POST", "/api/v1/admin/invites", map[string]int{"maxUses": 1, "expiresInHours": 1})
	validInvite := inviteToken(t, body)

	anon := newClient(t, w.srv)
	var st int
	for range 40 {
		st, _, _ = anon.call("POST", "/api/v1/invites/"+strings.Repeat("Q", 43)+"/signup", map[string]string{"username": "xx-user", "displayName": "X", "password": "password-123"})
		if st == 429 {
			break
		}
	}
	if st != 429 {
		t.Fatalf("invite spray was never limited: %d", st)
	}
	// Same client address: logging in must be unaffected.
	st, body, _ = newClient(t, w.srv).call("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "password-123"})
	if st != 200 {
		t.Fatalf("login after invite spray = %d %v", st, body)
	}
	_ = validInvite
}

func TestFailedLoginsDoNotBlockInviteSignup(t *testing.T) {
	w := newWorld(t)
	_, body, _ := w.admin.call("POST", "/api/v1/admin/invites", map[string]int{"maxUses": 1, "expiresInHours": 1})
	token := inviteToken(t, body)

	var st int
	for range 60 {
		st, _, _ = newClient(t, w.srv).call("POST", "/api/v1/auth/login", map[string]string{"username": "nobody-" + strings.Repeat("x", 3), "password": "wrong-password"})
		if st == 429 {
			break
		}
	}
	if st != 429 {
		t.Fatalf("logins were never limited: %d", st)
	}
	st, body, _ = newClient(t, w.srv).call("POST", "/api/v1/invites/"+token+"/signup", map[string]string{"username": "friend", "displayName": "Friend", "password": "password-123"})
	if st != 201 {
		t.Fatalf("signup while the login budget is exhausted = %d %v", st, body)
	}
}

func TestParallelWrongLoginsAreRejectedBeyondTheBudget(t *testing.T) {
	w := newWorld(t)
	const n = 40
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		counts = map[int]int{}
	)
	for range n {
		wg.Go(func() {
			st, _, _ := newClient(t, w.srv).call("POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "wrong-password"})
			mu.Lock()
			counts[st]++
			mu.Unlock()
		})
	}
	wg.Wait()
	// Per-username budget: 5 free failures + the one that starts the lockout.
	if counts[401] > 6 || counts[401]+counts[429] != n {
		t.Fatalf("status counts = %v, want at most 6x401 and the rest 429", counts)
	}
}

func TestSetupTokenFlow(t *testing.T) {
	srv, _ := newTestServerOpts(t, testDist, "", testOpts{setupToken: "correct-setup-token"})
	c := newClient(t, srv)
	st, body, _ := c.call("GET", "/api/v1/setup/status", nil)
	if st != 200 || body["needsSetup"] != true || body["setupTokenRequired"] != true {
		t.Fatalf("status = %d %v", st, body)
	}
	for _, tc := range []struct{ name, body string }{
		{"missing", setupBody + `}`},
		{"wrong", setupBody + `,"setupToken":"nope"}`},
	} {
		st, body, _ = c.call("POST", "/api/v1/setup", tc.body)
		if st != 403 || errCode(body) != "setup_token_invalid" {
			t.Fatalf("%s token = %d %v", tc.name, st, body)
		}
	}
	st, body, _ = c.call("POST", "/api/v1/setup", setupBody+`,"setupToken":"correct-setup-token"}`)
	if st != 201 {
		t.Fatalf("setup with token = %d %v", st, body)
	}
	if st, body, _ = c.call("GET", "/api/v1/setup/status", nil); body["needsSetup"] != false || body["setupTokenRequired"] != false {
		t.Fatalf("status after setup = %d %v", st, body)
	}
	if st, body, _ = newClient(t, srv).call("POST", "/api/v1/setup", setupBody+`,"setupToken":"wrong"}`); st != 409 || errCode(body) != "already_set_up" {
		t.Fatalf("setup after setup = %d %v", st, body)
	}
}

func TestSetupWithoutTokenConfiguredIsUnchanged(t *testing.T) {
	srv, _ := newTestServerWith(t, testDist, "")
	c := newClient(t, srv)
	if _, body, _ := c.call("GET", "/api/v1/setup/status", nil); body["setupTokenRequired"] != false {
		t.Fatalf("status = %v", body)
	}
	if st, body, _ := c.call("POST", "/api/v1/setup", setupBody+`}`); st != 201 {
		t.Fatalf("setup = %d %v", st, body)
	}
}

func TestSecureInstanceSetsHostPrefixedCookies(t *testing.T) {
	srv, _ := newTestServer(t, testDist) // base URL is https
	resp, err := http.Post(srv.URL+"/api/v1/setup", "application/json", strings.NewReader(setupBody+`}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("setup = %d", resp.StatusCode)
	}
	names := map[string]*http.Cookie{}
	for _, c := range resp.Cookies() {
		names[c.Name] = c
	}
	sess, csrf := names["__Host-ggl_session"], names["__Host-ggl_csrf"]
	if sess == nil || csrf == nil || len(names) != 2 {
		t.Fatalf("cookies = %v", names)
	}
	for _, c := range []*http.Cookie{sess, csrf} {
		if !c.Secure || c.Path != "/" || c.Domain != "" {
			t.Fatalf("%s breaks the __Host- prefix rules: %+v", c.Name, c)
		}
	}
	if !sess.HttpOnly || csrf.HttpOnly {
		t.Fatal("session must be HttpOnly, CSRF readable")
	}

	// Presenting them over the secure name authenticates; the plain name does not.
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "ggl_session", Value: sess.Value})
	r2, _ := http.DefaultClient.Do(req)
	_ = r2.Body.Close()
	if r2.StatusCode != 401 {
		t.Fatalf("plain-named cookie accepted over https config: %d", r2.StatusCode)
	}
	req, _ = http.NewRequest("GET", srv.URL+"/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "__Host-ggl_session", Value: sess.Value})
	r3, _ := http.DefaultClient.Do(req)
	_ = r3.Body.Close()
	if r3.StatusCode != 200 {
		t.Fatalf("prefixed cookie = %d", r3.StatusCode)
	}
}

func TestPlainHTTPInstanceKeepsPlainCookieNames(t *testing.T) {
	srv, _ := newTestServerWith(t, testDist, "")
	c := newClient(t, srv)
	if st, _, _ := c.call("POST", "/api/v1/setup", setupBody+`}`); st != 201 {
		t.Fatal("setup failed")
	}
	if c.cookie(auth.SessionCookie) == "" || c.cookie(auth.CSRFCookie) == "" {
		t.Fatalf("plain-http instance must use the unprefixed names: session=%q csrf=%q", c.cookie(auth.SessionCookie), c.cookie(auth.CSRFCookie))
	}
}

func TestClientIPOptInForCloudflareHeader(t *testing.T) {
	proxy := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	// End to end: rotate CF-Connecting-IP per request and see whether the
	// per-IP budget is dodged. The username bucket would still stop a single
	// victim, so spread the guesses over many usernames.
	run := func(trustCF bool) (limited bool) {
		srv, _ := newTestServerOpts(t, testDist, "", testOpts{trusted: proxy, trustCF: trustCF})
		for i := range 60 {
			req, _ := http.NewRequest("POST", srv.URL+"/api/v1/auth/login", strings.NewReader(fmt.Sprintf(`{"username":"user%d","password":"wrong-password"}`, i)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("CF-Connecting-IP", fmt.Sprintf("198.51.100.%d", i+1))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode == 429 {
				return true
			}
		}
		return false
	}
	// Opted out: the header is ignored, all requests share the peer address,
	// so the budget runs out. Opted in: each request claims a new address.
	if !run(false) {
		t.Fatal("CF-Connecting-IP rotation dodged the limiter although the header is not trusted")
	}
	if run(true) {
		t.Fatal("with the opt-in the header should identify the client (distinct IPs, no shared lockout)")
	}
}

type fakeUnlinker struct {
	mu     sync.Mutex
	called []int64
}

func (f *fakeUnlinker) UnlinkAllForUser(_ context.Context, userID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.called = append(f.called, userID)
}

func TestAdminDeleteUserUnlinksStoreAccounts(t *testing.T) {
	fu := &fakeUnlinker{}
	srv, _ := newTestServerOpts(t, testDist, "", testOpts{unlinker: fu})
	admin := newClient(t, srv)
	if st, _, _ := admin.call("POST", "/api/v1/setup", setupBody+`}`); st != 201 {
		t.Fatal("setup failed")
	}
	_, body, _ := admin.call("POST", "/api/v1/admin/invites", map[string]int{"maxUses": 1, "expiresInHours": 1})
	bob := newClient(t, srv)
	if st, b, _ := bob.call("POST", "/api/v1/invites/"+inviteToken(t, body)+"/signup", map[string]string{"username": "bobby", "displayName": "Bob", "password": "password-123"}); st != 201 {
		t.Fatalf("signup = %d %v", st, b)
	}
	bobID := userID(t, bob)
	if st, _, _ := admin.call("DELETE", "/api/v1/admin/users/"+bobID, nil); st != 204 {
		t.Fatalf("delete = %d", st)
	}
	fu.mu.Lock()
	defer fu.mu.Unlock()
	if len(fu.called) != 1 || fu.called[0] != mustInt(t, bobID) {
		t.Fatalf("unlinker calls = %v, want one for user %s", fu.called, bobID)
	}
}

func TestAdminInvitesKindFilterAndRevokeAnyKind(t *testing.T) {
	w := newWorld(t)
	alice := w.newUser("alice")
	gid := w.newGroup(alice, "Crew")
	_, gb, _ := alice.call("POST", "/api/v1/groups/"+gid+"/invites", map[string]int{"maxUses": 2, "expiresInHours": 5})
	groupInviteID := id(gb["invite"].(map[string]any))
	gtoken := inviteToken(t, gb)

	list := func(q string) []any {
		t.Helper()
		st, body, _ := w.admin.call("GET", "/api/v1/admin/invites"+q, nil)
		if st != 200 {
			t.Fatalf("GET invites%s = %d %v", q, st, body)
		}
		return body["invites"].([]any)
	}
	kinds := func(l []any) map[string]int {
		m := map[string]int{}
		for _, i := range l {
			m[i.(map[string]any)["kind"].(string)]++
		}
		return m
	}
	// Default stays instance-only (backward compatible).
	if k := kinds(list("")); k["group"] != 0 || k["instance"] != 1 {
		t.Fatalf("default list = %v", k)
	}
	if k := kinds(list("?kind=instance")); k["group"] != 0 || k["instance"] != 1 {
		t.Fatalf("kind=instance = %v", k)
	}
	if k := kinds(list("?kind=group")); k["group"] != 1 || k["instance"] != 0 {
		t.Fatalf("kind=group = %v", k)
	}
	all := list("?kind=all")
	if k := kinds(all); k["group"] != 1 || k["instance"] != 1 {
		t.Fatalf("kind=all = %v", k)
	}
	for _, i := range all {
		m := i.(map[string]any)
		if m["kind"] == "group" && (m["groupName"] != "Crew" || id(map[string]any{"id": m["groupId"]}) != gid || m["createdBy"] != "Alice") {
			t.Fatalf("group invite JSON = %v", m)
		}
		if m["kind"] == "instance" && (m["groupId"] != nil || m["groupName"] != nil) {
			t.Fatalf("instance invite JSON = %v", m)
		}
	}
	if strings.Contains(toJSON(all), gtoken) {
		t.Fatal("token leaked in the admin list")
	}
	st, body, _ := w.admin.call("GET", "/api/v1/admin/invites?kind=bogus", nil)
	if st != 400 || errCode(body) != "invite_kind_invalid" {
		t.Fatalf("bad kind = %d %v", st, body)
	}

	anon := newClient(t, w.srv)
	if _, b, _ := anon.call("GET", "/api/v1/invites/"+gtoken, nil); b["valid"] != true {
		t.Fatalf("group invite should be valid: %v", b)
	}
	if st, _, _ := w.admin.call("DELETE", "/api/v1/admin/invites/"+groupInviteID, nil); st != 204 {
		t.Fatalf("admin revoke of a group invite = %d", st)
	}
	if _, b, _ := anon.call("GET", "/api/v1/invites/"+gtoken, nil); b["valid"] != false {
		t.Fatalf("revoked group invite still valid: %v", b)
	}
	if st, _, _ := w.admin.call("DELETE", "/api/v1/admin/invites/"+groupInviteID, nil); st != 204 {
		t.Fatalf("revoking twice = %d, want idempotent 204", st)
	}
	// Non-admins cannot.
	if st, _, _ := alice.call("GET", "/api/v1/admin/invites?kind=all", nil); st != 403 {
		t.Fatalf("non-admin list = %d", st)
	}
}

func TestOwnershipTransferKillsOldInvites(t *testing.T) {
	w := newWorld(t)
	alice, bob := w.newUser("alice"), w.newUser("bobby")
	gid := w.newGroup(alice, "Crew")
	if st, _, _ := alice.call("POST", "/api/v1/groups/"+gid+"/members", map[string]string{"username": "bobby"}); st != 201 {
		t.Fatal("add member failed")
	}
	_, gb, _ := alice.call("POST", "/api/v1/groups/"+gid+"/invites", map[string]int{"maxUses": 2, "expiresInHours": 5})
	tok := inviteToken(t, gb)
	anon := newClient(t, w.srv)
	if _, b, _ := anon.call("GET", "/api/v1/invites/"+tok, nil); b["valid"] != true {
		t.Fatal("invite should be valid before transfer")
	}
	if st, b, _ := alice.call("POST", "/api/v1/groups/"+gid+"/owner", map[string]int64{"userId": mustInt(t, userID(t, bob))}); st != 200 {
		t.Fatalf("transfer = %d %v", st, b)
	}
	if _, b, _ := anon.call("GET", "/api/v1/invites/"+tok, nil); b["valid"] != false {
		t.Fatal("the previous owner's invite survived the ownership transfer")
	}
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	for _, c := range s {
		n = n*10 + int64(c-'0')
	}
	return n
}
