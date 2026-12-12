package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}

	if ok, err := VerifyPassword("correct horse battery", hash); err != nil || !ok {
		t.Errorf("correct password rejected: ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong password", hash); ok {
		t.Error("wrong password accepted")
	}

	other, _ := HashPassword("correct horse battery")
	if other == hash {
		t.Error("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=x$salt$key"} {
		if _, err := VerifyPassword("x", h); err == nil {
			t.Errorf("expected error for %q", h)
		}
	}
}

func TestSessionTokenIsRandomAndHashed(t *testing.T) {
	t1, h1, _ := newSessionToken()
	t2, _, _ := newSessionToken()
	if t1 == t2 {
		t.Fatal("tokens must be unique")
	}
	if len(t1) != 43 { // 32 bytes, base64url without padding
		t.Errorf("token length = %d, want 43", len(t1))
	}
	if string(hashToken(t1)) != string(h1) {
		t.Error("stored hash must be derivable from the token")
	}
}
