package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/bensuskins/family-hub/internal/application/identity"
)

type tokenFinderFake struct {
	token app.TokenRecord
	err   error
}

func (finder tokenFinderFake) FindByTokenHash(_ context.Context, hash string) (app.TokenRecord, error) {
	if finder.err != nil {
		return app.TokenRecord{}, finder.err
	}
	if hash != finder.token.TokenHash {
		return app.TokenRecord{}, app.ErrTokenNotFound
	}
	return finder.token, nil
}

func TestAuthenticateChecksSecretScopeAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Second), now.Add(time.Second)
	lookupFailed := errors.New("lookup failed")
	for _, test := range []struct {
		name    string
		secret  string
		expires *time.Time
		scope   string
		lookup  error
		want    error
	}{
		{name: "no expiry", secret: "secret", scope: app.TokenScopeAPI},
		{name: "not expired", secret: "secret", expires: &future, scope: app.TokenScopeAPI},
		{name: "expired", secret: "secret", expires: &past, scope: app.TokenScopeAPI, want: app.ErrTokenRejected},
		{name: "unknown secret", secret: "other", scope: app.TokenScopeAPI, want: app.ErrTokenRejected},
		{name: "another scope", secret: "secret", scope: app.TokenScopeDisplay, want: app.ErrTokenRejected},
		{name: "storage failure", secret: "secret", scope: app.TokenScopeAPI, lookup: lookupFailed, want: lookupFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			finder := tokenFinderFake{err: test.lookup, token: app.TokenRecord{ID: "token", TokenHash: "hash:secret", Scope: app.TokenScopeAPI, ExpiresAt: test.expires}}
			authenticator := app.NewAuthenticator(finder, func(secret string) string { return "hash:" + secret }, func() time.Time { return now })
			token, err := authenticator.Authenticate(context.Background(), test.secret, test.scope)
			if !errors.Is(err, test.want) || (test.want == nil) != (token.ID == "token") {
				t.Fatalf("got %+v, %v, want error %v", token, err, test.want)
			}
		})
	}
}
