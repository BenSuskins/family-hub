package repository_test

import (
	"context"
	"testing"

	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestAPITokenRepository_CreateAndFindByHash(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	tokenRepo := repository.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	rawToken := "test-token-12345"
	tokenHash := repository.HashToken(rawToken)

	token := identityapp.TokenRecord{
		Name:            "Test Token",
		TokenHash:       tokenHash,
		CreatedByUserID: user.ID,
	}

	created, err := tokenRepo.Create(ctx, token)
	if err != nil {
		t.Fatalf("creating token: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	found, err := tokenRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		t.Fatalf("finding token by hash: %v", err)
	}
	if found.Name != "Test Token" {
		t.Errorf("expected 'Test Token', got '%s'", found.Name)
	}
}

func TestAPITokenRepository_FindAll(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	tokenRepo := repository.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	assert.Must(tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "Token 1", TokenHash: "hash1", CreatedByUserID: user.ID,
	}))(t)
	assert.Must(tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "Token 2", TokenHash: "hash2", CreatedByUserID: user.ID,
	}))(t)

	tokens, err := tokenRepo.FindAll(ctx)
	if err != nil {
		t.Fatalf("finding tokens: %v", err)
	}
	if len(tokens) != 2 {
		t.Errorf("expected 2 tokens, got %d", len(tokens))
	}
}

func TestAPITokenRepository_Delete(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	tokenRepo := repository.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	created := assert.Must(tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "To Delete", TokenHash: "hash-delete", CreatedByUserID: user.ID,
	}))(t)

	if err := tokenRepo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("deleting token: %v", err)
	}

	tokens := assert.Must(tokenRepo.FindAll(ctx))(t)
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens after delete, got %d", len(tokens))
	}
}

func TestAPITokenRepository_FindByUserIDAndName(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	tokenRepo := repository.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	assert.Must(tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "iCal Feed", TokenHash: "hash-ical-1", CreatedByUserID: user.ID,
	}))(t)
	assert.Must(tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "Other Token", TokenHash: "hash-other", CreatedByUserID: user.ID,
	}))(t)

	tokens, err := tokenRepo.FindByUserIDAndName(ctx, user.ID, "iCal Feed")
	if err != nil {
		t.Fatalf("finding tokens by user and name: %v", err)
	}
	if len(tokens) != 1 {
		t.Errorf("expected 1 token, got %d", len(tokens))
	}
	if len(tokens) > 0 && tokens[0].Name != "iCal Feed" {
		t.Errorf("expected name 'iCal Feed', got '%s'", tokens[0].Name)
	}

	tokens, err = tokenRepo.FindByUserIDAndName(ctx, user.ID, "Nonexistent")
	if err != nil {
		t.Fatalf("finding nonexistent tokens: %v", err)
	}
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens, got %d", len(tokens))
	}
}

func TestAPITokenRepository_ScopeRoundTrip(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := repository.NewUserRepository(db)
	tokenRepo := repository.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	_, err := tokenRepo.Create(ctx, identityapp.TokenRecord{
		Name: "API Key", TokenHash: "hash-api", Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID,
	})
	if err != nil {
		t.Fatalf("creating api token: %v", err)
	}

	found, err := tokenRepo.FindByTokenHash(ctx, "hash-api")
	if err != nil {
		t.Fatalf("finding api token: %v", err)
	}
	if found.Scope != identityapp.TokenScopeAPI {
		t.Errorf("expected scope 'api', got '%s'", found.Scope)
	}
}

func TestHashToken(t *testing.T) {
	hash1 := repository.HashToken("token1")
	hash2 := repository.HashToken("token2")

	if hash1 == hash2 {
		t.Error("different tokens should produce different hashes")
	}

	hash1Again := repository.HashToken("token1")
	if hash1 != hash1Again {
		t.Error("same token should produce same hash")
	}
}
