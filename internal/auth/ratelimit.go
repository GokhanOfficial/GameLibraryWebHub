// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

// LimitPolicy describes one failure bucket. The first FreeFailures failures
// cost nothing; each further failure locks the key for BaseLockout doubled per
// extra failure, capped at MaxLockout. A key with no failure for Forget is
// dropped.
type LimitPolicy struct {
	FreeFailures int
	BaseLockout  time.Duration
	MaxLockout   time.Duration
	Forget       time.Duration
}

// LimiterConfig configures a LoginLimiter.
type LimiterConfig struct {
	IP   LimitPolicy
	User LimitPolicy
	Now  func() time.Time // defaults to time.Now
}

// DefaultLimiterConfig is generous per IP (friends may share a NAT) and
// strict per username.
var DefaultLimiterConfig = LimiterConfig{
	IP:   LimitPolicy{FreeFailures: 20, BaseLockout: 30 * time.Second, MaxLockout: 15 * time.Minute, Forget: 6 * time.Hour},
	User: LimitPolicy{FreeFailures: 5, BaseLockout: 30 * time.Second, MaxLockout: 15 * time.Minute, Forget: 6 * time.Hour},
}

const defaultMaxLimiterEntries = 10000

// LoginLimiter tracks failed password checks in memory, per client IP and per
// username, and locks keys out with exponential backoff. State is lost on
// restart, which is acceptable for an in-process limiter. Safe for concurrent
// use.
type LoginLimiter struct {
	mu         sync.Mutex
	ip, user   map[string]*limitEntry
	cfg        LimiterConfig
	now        func() time.Time
	maxEntries int
}

type limitEntry struct {
	failures    int
	lastFailure time.Time
	lockedUntil time.Time
}

// NewLoginLimiter returns an empty limiter.
func NewLoginLimiter(cfg LimiterConfig) *LoginLimiter {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &LoginLimiter{
		ip:         map[string]*limitEntry{},
		user:       map[string]*limitEntry{},
		cfg:        cfg,
		now:        now,
		maxEntries: defaultMaxLimiterEntries,
	}
}

// Allow reports whether an attempt for this IP and username may proceed. When
// not, retryAfter is how long the longer of the two lockouts still lasts. An
// empty ip or username skips that bucket.
func (l *LoginLimiter) Allow(ip, username string) (retryAfter time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, e := range []*limitEntry{l.ip[ipKey(ip)], l.user[userKey(username)]} {
		if e != nil && now.Before(e.lockedUntil) {
			retryAfter = max(retryAfter, e.lockedUntil.Sub(now))
		}
	}
	return retryAfter, retryAfter == 0
}

// Fail records a failed attempt.
func (l *LoginLimiter) Fail(ip, username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if k := ipKey(ip); k != "" {
		l.fail(l.ip, k, l.cfg.IP, now)
	}
	if k := userKey(username); k != "" {
		l.fail(l.user, k, l.cfg.User, now)
	}
}

// Succeed clears the username's failures. The IP bucket is left to decay so a
// valid login cannot reset an attacker's IP budget.
func (l *LoginLimiter) Succeed(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.user, userKey(username))
}

// Sweep drops entries that are no longer locked and past their forget window.
func (l *LoginLimiter) Sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	sweep(l.ip, l.cfg.IP, now)
	sweep(l.user, l.cfg.User, now)
}

func (l *LoginLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ip) + len(l.user)
}

func (l *LoginLimiter) fail(m map[string]*limitEntry, key string, p LimitPolicy, now time.Time) {
	e := m[key]
	if e != nil && now.Sub(e.lastFailure) >= p.Forget && !now.Before(e.lockedUntil) {
		e = nil
	}
	if e == nil {
		if len(m) >= l.maxEntries {
			sweep(m, p, now)
			// Still full (spray of distinct keys): evict arbitrary unlocked
			// entries rather than grow without bound.
			for k, v := range m {
				if len(m) < l.maxEntries {
					break
				}
				if !now.Before(v.lockedUntil) {
					delete(m, k)
				}
			}
			if len(m) >= l.maxEntries {
				return
			}
		}
		e = &limitEntry{}
		m[key] = e
	}
	e.failures++
	e.lastFailure = now
	if over := e.failures - p.FreeFailures; over > 0 {
		d := p.MaxLockout
		if over <= 30 {
			d = min(p.BaseLockout<<(over-1), p.MaxLockout)
		}
		e.lockedUntil = now.Add(d)
	}
}

func sweep(m map[string]*limitEntry, p LimitPolicy, now time.Time) {
	for k, e := range m {
		if !now.Before(e.lockedUntil) && now.Sub(e.lastFailure) >= p.Forget {
			delete(m, k)
		}
	}
}

func userKey(username string) string {
	username = strings.ToLower(strings.TrimSpace(username))
	if len(username) > 64 {
		username = username[:64]
	}
	return username
}

// ipKey groups IPv6 clients by /64, since one host usually controls a whole
// /64 and could otherwise rotate addresses.
func ipKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap()
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}
