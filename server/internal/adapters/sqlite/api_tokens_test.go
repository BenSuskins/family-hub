package sqlite_test

import (
	"context"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestAPITokenRepository_CreateAndFindByHash(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := sqlite.NewUserRepository(db)
	tokenRepo := sqlite.NewAPITokenRepository(db)
	ctx := context.Background()

	user := createTestUser(t, userRepo)

	rawToken := "test-token-12345"
	tokenHash := credentials.Hash(rawToken)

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

func TestAPITokenRepository_FindByUserIDAndName(t *testing.T) {
	db := testutil.NewTestDatabase(t)
	userRepo := sqlite.NewUserRepository(db)
	tokenRepo := sqlite.NewAPITokenRepository(db)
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

func TestHashToken(t *testing.T) {
	hash1 := credentials.Hash("token1")
	hash2 := credentials.Hash("token2")

	if hash1 == hash2 {
		t.Error("different tokens should produce different hashes")
	}

	hash1Again := credentials.Hash("token1")
	if hash1 != hash1Again {
		t.Error("same token should produce same hash")
	}
}
