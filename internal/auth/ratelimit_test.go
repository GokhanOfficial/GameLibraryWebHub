// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newClock() *fakeClock { return &fakeClock{t: time.Unix(1_800_000_000, 0)} }

func testLimiter(c *fakeClock) *LoginLimiter {
	return NewLoginLimiter(LimiterConfig{
		IP:   LimitPolicy{FreeFailures: 10, BaseLockout: 30 * time.Second, MaxLockout: 15 * time.Minute, Forget: 6 * time.Hour},
		User: LimitPolicy{FreeFailures: 3, BaseLockout: 30 * time.Second, MaxLockout: 15 * time.Minute, Forget: 6 * time.Hour},
		Now:  c.Now,
	})
}

func TestLimiterLocksUserWithExponentialBackoff(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	for i := range 3 {
		if _, ok := l.Allow("192.0.2.1", "alice"); !ok {
			t.Fatalf("attempt %d should be allowed", i)
		}
		l.Fail("192.0.2.1", "alice")
	}
	// Fourth failure starts the lockout.
	l.Fail("192.0.2.1", "alice")
	ra, ok := l.Allow("192.0.2.9", "ALICE") // other IP, other case: same user
	if ok || ra != 30*time.Second {
		t.Fatalf("after 4 failures: retry=%v ok=%v", ra, ok)
	}
	c.Advance(30 * time.Second)
	if _, ok := l.Allow("192.0.2.9", "alice"); !ok {
		t.Fatal("lockout should expire")
	}
	l.Fail("192.0.2.9", "alice")
	if ra, _ := l.Allow("192.0.2.9", "alice"); ra != 60*time.Second {
		t.Fatalf("second lockout = %v, want 60s", ra)
	}
	for range 20 {
		l.Fail("192.0.2.9", "alice")
	}
	if ra, _ := l.Allow("192.0.2.9", "alice"); ra != 15*time.Minute {
		t.Fatalf("lockout must cap at 15m, got %v", ra)
	}
	// Other users are unaffected.
	if _, ok := l.Allow("192.0.2.200", "bob"); !ok {
		t.Fatal("bob must not be locked")
	}
}

func TestLimiterLocksIP(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	for i := range 11 {
		l.Fail("198.51.100.7", "user"+string(rune('a'+i)))
	}
	if _, ok := l.Allow("198.51.100.7", "fresh"); ok {
		t.Fatal("IP should be locked after 11 failures across usernames")
	}
	if _, ok := l.Allow("198.51.100.8", "fresh"); !ok {
		t.Fatal("other IP must be allowed")
	}
}

func TestLimiterGroupsIPv6By64(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	for i := range 11 {
		l.Fail("2001:db8:1:2::"+string(rune('1'+i%9)), "")
	}
	if _, ok := l.Allow("2001:db8:1:2:ffff::1", ""); ok {
		t.Fatal("addresses in one /64 share a bucket")
	}
}

func TestLimiterSuccessResetsUser(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	for range 3 {
		l.Fail("192.0.2.1", "alice")
	}
	l.Succeed("alice")
	l.Fail("192.0.2.1", "alice")
	if _, ok := l.Allow("192.0.2.1", "alice"); !ok {
		t.Fatal("success must reset the user counter")
	}
}

func TestLimiterForgetsAfterIdle(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	for range 5 {
		l.Fail("192.0.2.1", "alice")
	}
	c.Advance(7 * time.Hour)
	l.Sweep()
	if n := l.size(); n != 0 {
		t.Fatalf("sweep left %d entries", n)
	}
	l.Fail("192.0.2.1", "alice")
	if _, ok := l.Allow("192.0.2.1", "alice"); !ok {
		t.Fatal("old failures must be forgotten")
	}
}

func TestLimiterBoundedMemory(t *testing.T) {
	c := newClock()
	l := testLimiter(c)
	l.maxEntries = 100
	for i := range 1000 {
		l.Fail("", "u"+time.Duration(i).String())
	}
	if n := l.size(); n > 100 {
		t.Fatalf("limiter grew to %d entries", n)
	}
}
