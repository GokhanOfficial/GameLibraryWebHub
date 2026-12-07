// SPDX-License-Identifier: AGPL-3.0-or-later

package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func testMaster() []byte { return bytes.Repeat([]byte{0x42}, 32) }

func TestDeriveKeysDistinctAndDeterministic(t *testing.T) {
	a, err := DeriveKeys(testMaster())
	if err != nil {
		t.Fatal(err)
	}
	b, err := DeriveKeys(testMaster())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.TokenEncryption, b.TokenEncryption) || !bytes.Equal(a.CSRF, b.CSRF) || !bytes.Equal(a.ImageSigning, b.ImageSigning) {
		t.Fatal("derivation must be deterministic")
	}
	keys := [][]byte{a.TokenEncryption, a.ImageSigning, a.CSRF}
	for i := range keys {
		if len(keys[i]) != 32 {
			t.Fatalf("key %d has length %d", i, len(keys[i]))
		}
		if bytes.Equal(keys[i], testMaster()) {
			t.Fatalf("key %d equals the master key", i)
		}
		for j := i + 1; j < len(keys); j++ {
			if bytes.Equal(keys[i], keys[j]) {
				t.Fatalf("keys %d and %d are equal", i, j)
			}
		}
	}
	other := bytes.Repeat([]byte{0x43}, 32)
	c, _ := DeriveKeys(other)
	if bytes.Equal(a.CSRF, c.CSRF) {
		t.Fatal("different masters must give different subkeys")
	}
}

func TestDeriveKeysRejectsBadMaster(t *testing.T) {
	if _, err := DeriveKeys(make([]byte, 16)); err == nil {
		t.Fatal("short master key must fail")
	}
}

func newTestSealer(t *testing.T) *Sealer {
	t.Helper()
	k, err := DeriveKeys(testMaster())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSealer(k.TokenEncryption)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSealOpenRoundTrip(t *testing.T) {
	s := newTestSealer(t)
	aad := AAD("store_credentials", 7)
	ct, err := s.Seal([]byte("refresh-token"), aad)
	if err != nil {
		t.Fatal(err)
	}
	if ct[0] != KeyVersion {
		t.Fatalf("version prefix = %d", ct[0])
	}
	if bytes.Contains(ct, []byte("refresh-token")) {
		t.Fatal("ciphertext contains plaintext")
	}
	pt, err := s.Open(ct, aad)
	if err != nil || string(pt) != "refresh-token" {
		t.Fatalf("Open = %q, %v", pt, err)
	}
	ct2, _ := s.Seal([]byte("refresh-token"), aad)
	if bytes.Equal(ct, ct2) {
		t.Fatal("nonces must be random")
	}
}

func TestOpenDetectsTampering(t *testing.T) {
	s := newTestSealer(t)
	aad := AAD("store_credentials", 7)
	ct, _ := s.Seal([]byte("secret"), aad)
	for i := range ct {
		bad := bytes.Clone(ct)
		bad[i] ^= 0x01
		if _, err := s.Open(bad, aad); !errors.Is(err, ErrDecrypt) {
			t.Fatalf("flipping byte %d: err = %v", i, err)
		}
	}
	if _, err := s.Open(ct[:len(ct)-1], aad); !errors.Is(err, ErrDecrypt) {
		t.Fatal("truncated ciphertext must fail")
	}
	if _, err := s.Open(nil, aad); !errors.Is(err, ErrDecrypt) {
		t.Fatal("empty ciphertext must fail")
	}
}

func TestOpenWrongAAD(t *testing.T) {
	s := newTestSealer(t)
	ct, _ := s.Seal([]byte("secret"), AAD("store_credentials", 7))
	if _, err := s.Open(ct, AAD("store_credentials", 8)); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other row: %v", err)
	}
	if _, err := s.Open(ct, AAD("pending_auth", 7)); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other table: %v", err)
	}
}

func TestOpenWrongKey(t *testing.T) {
	s := newTestSealer(t)
	ct, _ := s.Seal([]byte("secret"), nil)
	other, _ := NewSealer(bytes.Repeat([]byte{1}, 32))
	if _, err := other.Open(ct, nil); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestNewSealerRejectsBadKey(t *testing.T) {
	if _, err := NewSealer(make([]byte, 16)); err == nil {
		t.Fatal("AES-128 key must be rejected")
	}
}

func TestAAD(t *testing.T) {
	if got := string(AAD("store_credentials", 42)); got != "store_credentials:42" {
		t.Fatalf("AAD = %q", got)
	}
}
