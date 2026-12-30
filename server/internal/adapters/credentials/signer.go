package credentials

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// NewSigner signs text with a key that lasts until the server restarts.
func NewSigner() func(string) string {
	key := make([]byte, secretBytes)
	// crypto/rand.Read never returns an error. It stops the program instead.
	_, _ = rand.Read(key)
	return func(text string) string {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte(text))
		return hex.EncodeToString(mac.Sum(nil))
	}
}
