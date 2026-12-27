package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrTokenNotFound is returned by a TokenFinder when no token has the hash.
	ErrTokenNotFound = errors.New("token not found")
	// ErrTokenRejected covers unknown and expired tokens, and tokens of another scope.
	ErrTokenRejected = errors.New("token rejected")
)

type TokenFinder interface {
	FindByTokenHash(ctx context.Context, hash string) (TokenRecord, error)
}

type Authenticator struct {
	tokens TokenFinder
	hash   func(string) string
	now    func() time.Time
}

func NewAuthenticator(tokens TokenFinder, hash func(string) string, now func() time.Time) *Authenticator {
	return &Authenticator{tokens: tokens, hash: hash, now: now}
}

func (authenticator *Authenticator) Authenticate(ctx context.Context, secret, scope string) (TokenRecord, error) {
	token, err := authenticator.tokens.FindByTokenHash(ctx, authenticator.hash(secret))
	if errors.Is(err, ErrTokenNotFound) {
		return TokenRecord{}, ErrTokenRejected
	}
	if err != nil {
		return TokenRecord{}, fmt.Errorf("looking up token: %w", err)
	}
	if token.Scope != scope {
		return TokenRecord{}, ErrTokenRejected
	}
	if token.ExpiresAt != nil && token.ExpiresAt.Before(authenticator.now()) {
		return TokenRecord{}, ErrTokenRejected
	}
	return token, nil
}
