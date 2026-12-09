package repository

import (
	"context"
	"database/sql"
	"errors"

	app "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/models"
)

func (repository *SQLiteUserRepository) LookupIdentityUser(ctx context.Context, subject string) (app.User, bool, error) {
	record, err := repository.FindByOIDCSubject(ctx, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return app.User{}, false, nil
	}
	return identityUser(record), err == nil, err
}

func (repository *SQLiteUserRepository) CreateIdentityUser(ctx context.Context, user app.User) (app.User, error) {
	record, err := repository.Create(ctx, models.User{
		ID: user.ID, OIDCSubject: user.OIDCSubject, Email: user.Email,
		Name: user.Name, AvatarURL: user.AvatarURL, Role: models.Role(user.Role),
		CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt, OnboardedAt: user.OnboardedAt,
	})
	return identityUser(record), err
}

func identityUser(record models.User) app.User {
	onboarded := record.OnboardedAt
	if onboarded != nil {
		value := *onboarded
		onboarded = &value
	}
	return app.User{
		ID: record.ID, OIDCSubject: record.OIDCSubject, Email: record.Email,
		Name: record.Name, AvatarURL: record.AvatarURL, Role: app.Role(record.Role),
		CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, OnboardedAt: onboarded,
	}
}

func (repository *SQLiteAPITokenRepository) FindClientTokens(ctx context.Context, userID, name string) ([]app.TokenRecord, error) {
	records, err := repository.FindByUserIDAndName(ctx, userID, name)
	if err != nil {
		return nil, err
	}
	if records == nil {
		return nil, nil
	}
	result := make([]app.TokenRecord, len(records))
	for i, record := range records {
		result[i] = managedTokenRecord(record)
	}
	return result, nil
}
