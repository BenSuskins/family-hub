package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	displayapp "github.com/bensuskins/family-hub/internal/application/displays"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestDisplayPairingRequiresApprovalAndAllowsOneClaim(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	users := sqlite.NewUserRepository(database)
	user, err := users.Create(ctx, userapp.User{OIDCSubject: "display-pairing", Email: "display@example.com", Name: "Display Admin", Role: userapp.RoleAdmin})
	assert.NoError(t, err, "creating user")
	pairings := sqlite.NewDisplayPairingRepository(database)
	tokens := sqlite.NewAPITokenRepository(database)
	secretHash := credentials.Hash("pairing-secret")
	assert.NoError(t, pairings.CreateChallenge(ctx, "challenge-1", secretHash, time.Now().Add(5*time.Minute)), "creating challenge")
	if err := pairings.ClaimChallenge(ctx, "challenge-1", secretHash, credentials.Hash("display-token")); !errors.Is(err, displayapp.ErrPairingUnavailable) {
		t.Fatalf("unapproved challenge claim error = %v", err)
	}
	if err := pairings.ApproveChallenge(ctx, "challenge-1", credentials.Hash("wrong-secret"), "Kitchen", user.ID); !errors.Is(err, displayapp.ErrPairingUnavailable) {
		t.Fatalf("wrong secret approval error = %v", err)
	}
	assert.NoError(t, pairings.ApproveChallenge(ctx, "challenge-1", secretHash, "Kitchen", user.ID), "approving challenge")
	assert.NoError(t, pairings.ClaimChallenge(ctx, "challenge-1", secretHash, credentials.Hash("display-token")), "claiming challenge")
	if err := pairings.ClaimChallenge(ctx, "challenge-1", secretHash, credentials.Hash("second-token")); !errors.Is(err, displayapp.ErrPairingUnavailable) {
		t.Fatalf("second claim error = %v", err)
	}
	token, err := tokens.FindByTokenHash(ctx, credentials.Hash("display-token"))
	if err != nil || token.Scope != identityapp.TokenScopeDisplay || token.CreatedByUserID != "" {
		t.Fatalf("display token = %#v, %v", token, err)
	}
	displays, err := pairings.List(ctx)
	if err != nil || len(displays) != 1 || displays[0].Name != "Kitchen" {
		t.Fatalf("paired displays = %#v, %v", displays, err)
	}
	assert.Must(database.ExecContext(ctx, `DELETE FROM users WHERE id=?`, user.ID))(t)
	displays, err = pairings.List(ctx)
	if err != nil || len(displays) != 1 || displays[0].Name != "Kitchen" {
		t.Fatalf("admin deletion removed paired display: %#v, %v", displays, err)
	}
	assert.NoError(t, pairings.Revoke(ctx, "challenge-1"), "revoking display")
	if _, err := tokens.FindByTokenHash(ctx, credentials.Hash("display-token")); err == nil {
		t.Fatal("revoking display left its token active")
	}
}

func TestDisplayClaimRollsBackAfterTokenConflict(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "rollback-pair", Email: "rollback@example.com", Name: "Admin", Role: userapp.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	tokens := sqlite.NewAPITokenRepository(database)
	if _, err := tokens.Create(ctx, identityapp.TokenRecord{Name: "existing", TokenHash: "duplicate", Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID}); err != nil {
		t.Fatal(err)
	}
	pairings := sqlite.NewDisplayPairingRepository(database)
	if err := pairings.CreateChallenge(ctx, "challenge", "code-hash", time.Now().Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := pairings.ApproveChallenge(ctx, "challenge", "code-hash", "Kitchen", user.ID); err != nil {
		t.Fatal(err)
	}
	if err := pairings.ClaimChallenge(ctx, "challenge", "code-hash", "duplicate"); err == nil {
		t.Fatal("expected duplicate token failure")
	}
	if err := pairings.ClaimChallenge(ctx, "challenge", "code-hash", "unique"); err != nil {
		t.Fatalf("claim after rollback: %v", err)
	}
	displays, err := pairings.List(ctx)
	if err != nil || len(displays) != 1 {
		t.Fatalf("displays=%+v err=%v", displays, err)
	}
}

func TestDisplayCommuteRestoresLegacySettingsWithoutRewriting(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	ctx := context.Background()
	user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "legacy-display", Email: "legacy-display@example.com", Name: "Admin", Role: userapp.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewDisplayPairingRepository(database)
	if err := store.CreateChallenge(ctx, "legacy", "hash", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := store.ApproveChallenge(ctx, "legacy", "hash", "Kitchen", user.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.ClaimChallenge(ctx, "legacy", "hash", "token"); err != nil {
		t.Fatal(err)
	}
	legacy := `{"toWork":{"enabled":true,"weekdays":null,"start":"legacy","end":""},"toHome":{"weekdays":[]},"homeStationCode":"bad","trainCount":99,"extra":"retained"}`
	if _, err := database.ExecContext(ctx, `UPDATE paired_displays SET commute_preferences=? WHERE id=?`, legacy, "legacy"); err != nil {
		t.Fatal(err)
	}
	item, err := store.FindByID(ctx, "legacy")
	if err != nil || !item.CommutePreferences.ToWork.Enabled || item.CommutePreferences.ToWork.Weekdays != nil || item.CommutePreferences.ToHome.Weekdays == nil || item.CommutePreferences.HomeStationCode != "bad" || item.CommutePreferences.TrainCount != 99 {
		t.Fatalf("legacy settings: %+v %v", item, err)
	}
	items, err := store.List(ctx)
	if err != nil || len(items) != 1 || items[0].CommutePreferences.TrainCount != 99 {
		t.Fatalf("list legacy: %+v %v", items, err)
	}
	var stored string
	if err := database.QueryRowContext(ctx, `SELECT commute_preferences FROM paired_displays WHERE id=?`, "legacy").Scan(&stored); err != nil || stored != legacy {
		t.Fatalf("stored=%q err=%v", stored, err)
	}
}
