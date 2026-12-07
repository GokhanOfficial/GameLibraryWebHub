// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// testParams keeps tests fast; production uses DefaultParams.
var testParams = Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32}

func newTestHasher(t *testing.T) *Hasher {
	t.Helper()
	h, err := NewHasher(testParams, 2)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHashVerify(t *testing.T) {
	ctx := context.Background()
	h := newTestHasher(t)
	enc, err := h.Hash(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("not PHC argon2id: %q", enc)
	}
	enc2, _ := h.Hash(ctx, "correct horse battery")
	if enc == enc2 {
		t.Fatal("salts must be random")
	}
	ok, rehash, err := h.Verify(ctx, "correct horse battery", enc)
	if err != nil || !ok || rehash {
		t.Fatalf("Verify good = %v %v %v", ok, rehash, err)
	}
	ok, _, err = h.Verify(ctx, "wrong horse battery", enc)
	if err != nil || ok {
		t.Fatalf("Verify bad = %v %v", ok, err)
	}
}

func TestVerifyNeedsRehashWhenParamsChange(t *testing.T) {
	ctx := context.Background()
	old, _ := NewHasher(Params{Memory: 32, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32}, 1)
	enc, _ := old.Hash(ctx, "some password")
	ok, rehash, err := newTestHasher(t).Verify(ctx, "some password", enc)
	if err != nil || !ok || !rehash {
		t.Fatalf("Verify = %v %v %v; want match and rehash", ok, rehash, err)
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	h := newTestHasher(t)
	for _, enc := range []string{
		"",
		"plaintext",
		"$argon2i$v=19$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$argon2id$v=18$m=64,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$argon2id$v=19$m=x,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$argon2id$v=19$m=64,t=1,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaA",
	} {
		if ok, _, err := h.Verify(context.Background(), "x", enc); ok || !errors.Is(err, ErrInvalidHash) {
			t.Errorf("Verify(%q) = %v, %v", enc, ok, err)
		}
	}
}

func TestHasherLimitsConcurrency(t *testing.T) {
	h, _ := NewHasher(testParams, 1)
	h.sem <- struct{}{} // occupy the only slot
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "password123"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Hash with full semaphore = %v", err)
	}
	<-h.sem
	if _, err := h.Hash(context.Background(), "password123"); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultParamsBudget(t *testing.T) {
	mib := DefaultParams.Memory / 1024
	if mib < 19 || mib > 64 || DefaultParams.Iterations < 1 || DefaultParams.SaltLen < 16 || DefaultParams.KeyLen < 32 {
		t.Fatalf("DefaultParams out of budget: %+v", DefaultParams)
	}
	if DefaultMaxConcurrentHashes < 1 || int(mib)*DefaultMaxConcurrentHashes > 128 {
		t.Fatalf("peak hashing memory too high: %d MiB", int(mib)*DefaultMaxConcurrentHashes)
	}
}

func TestVerifyDummyDoesNotPanic(t *testing.T) {
	if err := newTestHasher(t).VerifyDummy(context.Background(), "whatever"); err != nil {
		t.Fatal(err)
	}
}

func TestHasherWaitForSlotIsBounded(t *testing.T) {
	h, _ := NewHasher(testParams, 1)
	h.waitTimeout = 20 * time.Millisecond
	h.sem <- struct{}{} // occupy the only slot
	start := time.Now()
	_, err := h.Hash(context.Background(), "password123")
	if !errors.Is(err, ErrHasherBusy) {
		t.Fatalf("Hash with full semaphore and live context = %v, want ErrHasherBusy", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("waited %v for a slot", d)
	}
	if err := h.VerifyDummy(context.Background(), "x"); !errors.Is(err, ErrHasherBusy) {
		t.Fatalf("VerifyDummy = %v, want ErrHasherBusy", err)
	}
}

func TestDefaultHashWaitIsShort(t *testing.T) {
	if DefaultHashWait < 2*time.Second || DefaultHashWait > 5*time.Second {
		t.Fatalf("DefaultHashWait = %v, want 2-5s", DefaultHashWait)
	}
	if h := newTestHasher(t); h.waitTimeout != DefaultHashWait {
		t.Fatalf("new hashers wait %v", h.waitTimeout)
	}
}
