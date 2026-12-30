package recipes

import (
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// CookLinkLifetime covers finding a recipe in the morning and cooking it that evening.
const CookLinkLifetime = 12 * time.Hour

// CookLinks makes codes that open one recipe without signing in, for screens
// that cannot run the app. The signature carries the expiry, so nothing is stored.
type CookLinks struct {
	sign func(string) string
	now  func() time.Time
}

func NewCookLinks(sign func(string) string, now func() time.Time) *CookLinks {
	return &CookLinks{sign: sign, now: now}
}

func (c *CookLinks) Issue(recipeID string) (code string, expiresAt time.Time) {
	expiresAt = c.now().Add(CookLinkLifetime).UTC().Truncate(time.Second)
	payload := base64.RawURLEncoding.EncodeToString([]byte(recipeID)) + "." + strconv.FormatInt(expiresAt.Unix(), 10)
	return payload + "." + c.sign(payload), expiresAt
}

// RecipeID returns ErrNotFound for a code that was changed or has expired.
func (c *CookLinks) RecipeID(code string) (string, error) {
	separator := strings.LastIndex(code, ".")
	if separator < 0 {
		return "", ErrNotFound
	}
	payload, signature := code[:separator], code[separator+1:]
	if subtle.ConstantTimeCompare([]byte(signature), []byte(c.sign(payload))) != 1 {
		return "", ErrNotFound
	}
	encodedID, expiry, _ := strings.Cut(payload, ".")
	seconds, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || !c.now().Before(time.Unix(seconds, 0)) {
		return "", ErrNotFound
	}
	recipeID, err := base64.RawURLEncoding.DecodeString(encodedID)
	if err != nil {
		return "", ErrNotFound
	}
	return string(recipeID), nil
}
