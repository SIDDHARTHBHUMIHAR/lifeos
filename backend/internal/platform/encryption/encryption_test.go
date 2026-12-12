package encryption

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
)

func newKey(t *testing.T) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func TestSealOpenRoundTrip(t *testing.T) {
	kr, err := ParseKeyring("k1:" + newKey(t))
	if err != nil {
		t.Fatal(err)
	}
	id, ct, err := kr.Seal([]byte("gho_secret"), []byte("integration-1"))
	if err != nil {
		t.Fatal(err)
	}
	if id != "k1" || bytes.Contains(ct, []byte("gho_secret")) {
		t.Fatalf("unexpected seal output: id=%s", id)
	}
	pt, err := kr.Open(id, ct, []byte("integration-1"))
	if err != nil || string(pt) != "gho_secret" {
		t.Fatalf("open: %q %v", pt, err)
	}
}

func TestOpenRejectsWrongAADAndTampering(t *testing.T) {
	kr, _ := ParseKeyring("k1:" + newKey(t))
	id, ct, _ := kr.Seal([]byte("secret"), []byte("integration-1"))

	if _, err := kr.Open(id, ct, []byte("integration-2")); !errors.Is(err, ErrDecrypt) {
		t.Error("ciphertext moved to another row must not decrypt")
	}
	ct[len(ct)-1] ^= 0xff
	if _, err := kr.Open(id, ct, []byte("integration-1")); !errors.Is(err, ErrDecrypt) {
		t.Error("tampered ciphertext must not decrypt")
	}
	if _, err := kr.Open("unknown", ct, nil); !errors.Is(err, ErrDecrypt) {
		t.Error("unknown key id must fail")
	}
}

func TestRotationKeepsOldKeysReadable(t *testing.T) {
	oldKey, newK := newKey(t), newKey(t)
	before, _ := ParseKeyring("k1:" + oldKey)
	id, ct, _ := before.Seal([]byte("secret"), nil)

	after, err := ParseKeyring("k2:" + newK + ",k1:" + oldKey)
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := after.Open(id, ct, nil); err != nil || string(pt) != "secret" {
		t.Fatalf("old ciphertext unreadable after rotation: %v", err)
	}
	if newID, _, _ := after.Seal([]byte("x"), nil); newID != "k2" {
		t.Errorf("new secrets must use the first key, got %s", newID)
	}
}

func TestParseKeyringValidation(t *testing.T) {
	for _, spec := range []string{"", "nokey", "k1:notbase64!", "k1:" + base64.StdEncoding.EncodeToString([]byte("short")), "k1:" + newKey(t) + ",k1:" + newKey(t)} {
		if _, err := ParseKeyring(spec); err == nil {
			t.Errorf("expected error for %q", spec)
		}
	}
}
