// Package credentials creates bearer credentials and the hashes that are stored in their place.
package credentials

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const secretBytes = 32

func NewSecret() (string, error) {
	value := make([]byte, secretBytes)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func Hash(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}
