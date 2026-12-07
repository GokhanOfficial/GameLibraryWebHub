// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Params are argon2id cost parameters. Memory is in KiB.
type Params struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLen     uint32
	KeyLen      uint32
}

// DefaultParams follow the OWASP argon2id baseline (m=19 MiB, t=2, p=1). The
// instance runs on a small shared server next to other services, so memory per
// hash stays at the low end of the recommended range and the iteration count
// carries the rest of the cost. One hash takes tens of milliseconds on a
// modern core.
var DefaultParams = Params{Memory: 19 * 1024, Iterations: 2, Parallelism: 1, SaltLen: 16, KeyLen: 32}

// DefaultMaxConcurrentHashes caps simultaneous hashes so a login burst cannot
// allocate more than 2 x 19 MiB at once; further requests wait for a slot, but
// only for DefaultHashWait.
const DefaultMaxConcurrentHashes = 2

// DefaultHashWait bounds how long a request waits for a hash slot. Past it the
// request fails with ErrHasherBusy (HTTP 503 with Retry-After) instead of
// queueing without limit behind an attacker's burst.
const DefaultHashWait = 3 * time.Second

// maxMemoryKiB bounds parameters parsed from a stored hash, so a corrupted
// row cannot make one verification allocate gigabytes.
const maxMemoryKiB = 256 * 1024

// ErrInvalidHash means a stored password hash could not be parsed.
var ErrInvalidHash = errors.New("auth: invalid password hash")

// ErrHasherBusy means every hash slot stayed occupied for DefaultHashWait.
var ErrHasherBusy = errors.New("auth: password hasher busy")

// Hasher hashes and verifies passwords with argon2id. It is safe for
// concurrent use.
type Hasher struct {
	params Params
	sem    chan struct{}
	dummy  string

	waitTimeout time.Duration
	hook        func() // tests only: runs while a slot is held
}

// NewHasher returns a Hasher using p that runs at most maxConcurrent hashes
// at a time.
func NewHasher(p Params, maxConcurrent int) (*Hasher, error) {
	if p.Memory == 0 || p.Iterations == 0 || p.Parallelism == 0 || p.SaltLen < 8 || p.KeyLen < 16 {
		return nil, errors.New("auth: invalid argon2 parameters")
	}
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	h := &Hasher{params: p, sem: make(chan struct{}, maxConcurrent), waitTimeout: DefaultHashWait}
	dummy, err := h.Hash(context.Background(), "dummy password for timing equalization")
	if err != nil {
		return nil, err
	}
	h.dummy = dummy
	return h, nil
}

// Hash returns a PHC-format argon2id hash of password:
// $argon2id$v=19$m=<KiB>,t=<iterations>,p=<parallelism>$<salt>$<hash>
// (salt and hash are unpadded standard base64).
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, h.params.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: salt: %w", err)
	}
	key, err := h.derive(ctx, password, salt, h.params)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.params.Memory, h.params.Iterations, h.params.Parallelism,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify reports whether password matches encoded, and whether encoded uses
// parameters other than the current ones and should be replaced after a
// successful login. The comparison is constant-time.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (match, needsRehash bool, err error) {
	p, salt, want, err := decodeHash(encoded)
	if err != nil {
		return false, false, err
	}
	got, err := h.derive(ctx, password, salt, p)
	if err != nil {
		return false, false, err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false, false, nil
	}
	return true, p != h.params, nil
}

// VerifyDummy spends the same time as a real verification. Call it when the
// username does not exist so response timing does not reveal valid names.
// It returns ErrHasherBusy like Verify does, so unknown and known usernames
// fail the same way under load.
func (h *Hasher) VerifyDummy(ctx context.Context, password string) error {
	_, _, err := h.Verify(ctx, password, h.dummy)
	return err
}

func (h *Hasher) derive(ctx context.Context, password string, salt []byte, p Params) ([]byte, error) {
	timer := time.NewTimer(h.waitTimeout)
	defer timer.Stop()
	select {
	case h.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrHasherBusy
	}
	defer func() { <-h.sem }()
	if h.hook != nil {
		h.hook()
	}
	return argon2.IDKey([]byte(password), salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLen), nil
}

func decodeHash(encoded string) (Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Params{}, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Params{}, nil, nil, ErrInvalidHash
	}
	var p Params
	var par uint32
	n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Iterations, &par)
	if err != nil || n != 3 || p.Memory == 0 || p.Memory > maxMemoryKiB || p.Iterations == 0 || p.Iterations > 64 || par == 0 || par > 16 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	p.Parallelism = uint8(par)
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 128 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	p.SaltLen = uint32(len(salt)) //nolint:gosec // bounded above
	p.KeyLen = uint32(len(key))   //nolint:gosec // bounded above
	return p, salt, key, nil
}
