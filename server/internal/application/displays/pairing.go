package displays

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrPairingUnavailable = errors.New("pairing challenge is invalid, expired, or already used")
	ErrSecretGeneration   = errors.New("could not generate pairing secret")
)

type PairingStore interface {
	CreateChallenge(context.Context, string, string, time.Time) error
	ApproveChallenge(context.Context, string, string, string, string) error
	ClaimChallenge(context.Context, string, string, string) error
}
type Challenge struct {
	ID        string
	Code      string
	ExpiresAt time.Time
}
type Pairing struct {
	store  PairingStore
	secret func() (string, error)
	hash   func(string) string
	id     func() string
	now    func() time.Time
}

func NewPairing(
	store PairingStore,
	secret func() (string, error),
	hash func(string) string,
	id func() string,
	now func() time.Time,
) *Pairing {
	return &Pairing{store: store, secret: secret, hash: hash, id: id, now: now}
}

func (p *Pairing) Create(ctx context.Context) (Challenge, error) {
	secret, err := p.secret()
	if err != nil {
		return Challenge{}, fmt.Errorf("%w: %w", ErrSecretGeneration, err)
	}
	challenge := Challenge{ID: p.id(), Code: secret, ExpiresAt: p.now().UTC().Add(5 * time.Minute)}
	if err := p.store.CreateChallenge(ctx, challenge.ID, p.hash(secret), challenge.ExpiresAt); err != nil {
		return Challenge{}, err
	}
	return challenge, nil
}

func (p *Pairing) Approve(ctx context.Context, id, code, name, userID string) error {
	return p.store.ApproveChallenge(ctx, id, p.hash(code), name, userID)
}

func (p *Pairing) Claim(ctx context.Context, id, code string) (string, error) {
	secret, err := p.secret()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSecretGeneration, err)
	}
	if err := p.store.ClaimChallenge(ctx, id, p.hash(code), p.hash(secret)); err != nil {
		return "", err
	}
	return secret, nil
}
