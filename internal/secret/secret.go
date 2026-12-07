// Package secret encrypts stored secrets with AES-256-GCM under a key kept in a file.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Box seals and opens secrets.
type Box struct{ aead cipher.AEAD }

// Load reads the key file. A missing file is created (0600) only when create is true — the caller passes
// false when the database already holds secrets, so a lost key is an error and not a silent new key.
func Load(path string, create bool) (*Box, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return nil, fmt.Errorf("secret key %s is missing and the database holds secrets encrypted with it", path)
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		b = []byte(hex.EncodeToString(key) + "\n")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("secret key %s must be 64 hex characters", path)
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// Seal encrypts s; an empty string stays empty (no secret set).
func (b *Box) Seal(s string) []byte {
	if s == "" {
		return nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return b.aead.Seal(nonce, nonce, []byte(s), nil)
}

// Open decrypts what Seal produced.
func (b *Box) Open(c []byte) (string, error) {
	if len(c) == 0 {
		return "", nil
	}
	n := b.aead.NonceSize()
	if len(c) < n {
		return "", errors.New("secret: short ciphertext")
	}
	p, err := b.aead.Open(nil, c[:n], c[n:], nil)
	if err != nil {
		return "", errors.New("secret: wrong key or corrupted value")
	}
	return string(p), nil
}
