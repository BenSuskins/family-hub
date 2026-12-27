package identity

import (
	"context"
	"fmt"
	"time"
)

const (
	TokenScopeAPI     = "api"
	TokenScopeDisplay = "display"
)

type TokenRecord struct {
	ID              string
	Name            string
	TokenHash       string
	Scope           string
	CreatedByUserID string
	ExpiresAt       *time.Time
	CreatedAt       time.Time
}

type TokenStore interface {
	Create(context.Context, TokenRecord) (TokenRecord, error)
	FindAll(context.Context) ([]TokenRecord, error)
	Delete(context.Context, string) error
}

type CreatedToken struct{ ID, Name, Token string }

type TokenAdministration struct {
	store  TokenStore
	secret func() (string, error)
	hash   func(string) string
}

func NewTokenAdministration(
	store TokenStore,
	secret func() (string, error),
	hash func(string) string,
) *TokenAdministration {
	return &TokenAdministration{store: store, secret: secret, hash: hash}
}

func (t *TokenAdministration) Create(ctx context.Context, name, userID string) (CreatedToken, error) {
	secret, err := t.secret()
	if err != nil {
		return CreatedToken{}, fmt.Errorf("%w: %w", ErrGenerateToken, err)
	}
	record, err := t.store.Create(
		ctx,
		TokenRecord{Name: name, TokenHash: t.hash(secret), Scope: TokenScopeAPI, CreatedByUserID: userID},
	)
	if err != nil {
		return CreatedToken{}, fmt.Errorf("%w: %w", ErrCreateToken, err)
	}
	return CreatedToken{ID: record.ID, Name: record.Name, Token: secret}, nil
}

func (t *TokenAdministration) List(ctx context.Context) ([]TokenRecord, error) {
	records, err := t.store.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]TokenRecord, len(records))
	for index, record := range records {
		result[index] = record
		if record.ExpiresAt != nil {
			expiry := *record.ExpiresAt
			result[index].ExpiresAt = &expiry
		}
	}
	return result, nil
}

func (t *TokenAdministration) Delete(ctx context.Context, id string) error {
	return t.store.Delete(ctx, id)
}
