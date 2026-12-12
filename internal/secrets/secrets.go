// Package secrets encrypts credentials before they are written to the database.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const prefix = "enc:v1:"

// Box seals and opens values with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

// New derives a box from key material of at least 32 characters.
func New(key string) (*Box, error) {
	if len(key) < 32 {
		return nil, errors.New("secret key must be at least 32 characters")
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// Load uses key when set, and otherwise reads the key file, creating it on
// first start. Losing the key makes stored credentials unreadable.
func Load(key, path string) (*Box, error) {
	if key != "" {
		return New(key)
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		b := make([]byte, 32)
		if _, err = io.ReadFull(rand.Reader, b); err != nil {
			return nil, err
		}
		raw = []byte(hex.EncodeToString(b))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("create secret key: %w", err)
		}
		_, err = f.Write(raw)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, fmt.Errorf("write secret key: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("read secret key: %w", err)
	}
	return New(strings.TrimSpace(string(raw)))
}

// Sealed reports whether a stored value is already encrypted.
func Sealed(value string) bool { return strings.HasPrefix(value, prefix) }

// Seal encrypts plain. The purpose is authenticated, so a value sealed for one
// kind of record cannot be opened as another.
func (b *Box) Seal(purpose, plain string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(plain), []byte(purpose))
	return prefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// Open decrypts a sealed value. Values written before encryption existed are
// returned unchanged.
func (b *Box) Open(purpose, value string) (string, error) {
	if !Sealed(value) {
		return value, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(value[len(prefix):])
	n := b.aead.NonceSize()
	if err != nil || len(raw) < n {
		return "", errors.New("stored secret is damaged")
	}
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], []byte(purpose))
	if err != nil {
		return "", errors.New("stored secret cannot be opened; check the secret key")
	}
	return string(plain), nil
}
