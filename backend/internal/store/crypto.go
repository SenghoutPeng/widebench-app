package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Cipher provides AES-256-GCM authenticated encryption for stored database credentials.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher initializes an AES-256-GCM cipher from WIDEBENCH_SECRET_KEY or a
// persistent key file under dataDir.
func NewCipher(dataDir string) (*Cipher, error) {
	var rawKey []byte
	if envKey := os.Getenv("WIDEBENCH_SECRET_KEY"); envKey != "" {
		sum := sha256.Sum256([]byte(envKey))
		rawKey = sum[:]
	} else {
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		keyPath := filepath.Join(dataDir, ".secret.key")
		b, err := os.ReadFile(keyPath)
		if err == nil && len(b) >= 32 {
			decoded, decErr := base64.StdEncoding.DecodeString(string(b))
			if decErr == nil && len(decoded) == 32 {
				rawKey = decoded
			}
		}
		if len(rawKey) != 32 {
			rawKey = make([]byte, 32)
			if _, err := io.ReadFull(rand.Reader, rawKey); err != nil {
				return nil, fmt.Errorf("generate secret key: %w", err)
			}
			encoded := base64.StdEncoding.EncodeToString(rawKey)
			if err := os.WriteFile(keyPath, []byte(encoded), 0o600); err != nil {
				return nil, fmt.Errorf("persist secret key: %w", err)
			}
		}
	}

	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, fmt.Errorf("init AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init GCM: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt encrypts plaintext into a base64 string (nonce || ciphertext).
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decodes and decrypts a base64 ciphertext produced by Encrypt.
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:ns], raw[ns:]
	pt, err := c.aead.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt credential: %w", err)
	}
	return string(pt), nil
}

