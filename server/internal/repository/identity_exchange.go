package repository

import (
	"context"
	"database/sql"
	"errors"

	app "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
)

func (repository *SQLiteUserRepository) LookupIdentityUser(ctx context.Context, subject string) (app.User, bool, error) {
	record, err := repository.FindByOIDCSubject(ctx, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return app.User{}, false, nil
	}
	return identityUser(record), err == nil, err
}

func (repository *SQLiteUserRepository) CreateIdentityUser(ctx context.Context, user app.User) (app.User, error) {
	record, err := repository.Create(ctx, userapp.User{
		ID: user.ID, OIDCSubject: user.OIDCSubject, Email: user.Email,
		Name: user.Name, AvatarURL: user.AvatarURL, Role: userapp.Role(user.Role),
		CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt, OnboardedAt: user.OnboardedAt,
	})
	return identityUser(record), err
}

func identityUser(record userapp.User) app.User {
	return app.User{
		ID: record.ID, OIDCSubject: record.OIDCSubject, Email: record.Email,
		Name: record.Name, AvatarURL: record.AvatarURL, Role: app.Role(record.Role),
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, OnboardedAt: record.OnboardedAt,
	}
}
