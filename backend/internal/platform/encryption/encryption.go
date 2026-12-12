// Package encryption seals secrets (integration tokens) with AES-256-GCM before they reach the database.
//
// Keys come from ENCRYPTION_KEYS as "id:base64key,id:base64key". The first key encrypts; every key
// can decrypt, so rotation means prepending a new key and re-encrypting at leisure.
package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

var ErrDecrypt = errors.New("decryption failed")

type Keyring struct {
	activeID string
	aeads    map[string]cipher.AEAD
}

// ParseKeyring parses "id:base64(32 bytes)[,id:base64(32 bytes)...]".
func ParseKeyring(spec string) (*Keyring, error) {
	kr := &Keyring{aeads: map[string]cipher.AEAD{}}
	for i, entry := range strings.Split(spec, ",") {
		id, b64, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok || id == "" {
			return nil, fmt.Errorf("encryption key %d: expected id:base64key", i)
		}
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(key) != 32 {
			return nil, fmt.Errorf("encryption key %q: must be 32 bytes, base64-encoded", id)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		if _, dup := kr.aeads[id]; dup {
			return nil, fmt.Errorf("encryption key %q: duplicate id", id)
		}
		kr.aeads[id] = aead
		if i == 0 {
			kr.activeID = id
		}
	}
	return kr, nil
}

// Seal encrypts plaintext with the active key. aad binds the ciphertext to its owner (e.g. the
// integration ID), so a ciphertext copied onto another row will not decrypt.
func (k *Keyring) Seal(plaintext, aad []byte) (keyID string, ciphertext []byte, err error) {
	aead := k.aeads[k.activeID]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", nil, err
	}
	return k.activeID, aead.Seal(nonce, nonce, plaintext, aad), nil
}

func (k *Keyring) Open(keyID string, ciphertext, aad []byte) ([]byte, error) {
	aead, ok := k.aeads[keyID]
	if !ok || len(ciphertext) < aead.NonceSize() {
		return nil, ErrDecrypt
	}
	nonce, sealed := ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():]
	plaintext, err := aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}
