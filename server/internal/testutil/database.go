package testutil

import (
	"context"
	"database/sql"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
)

func NewTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	connection, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}

	if err := sqlite.Migrate(connection); err != nil {
		t.Fatalf("migrating test database: %v", err)
	}

	t.Cleanup(func() {
		if err := connection.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})

	return connection
}

// HouseholdTimezone stands in for the time zone that the home settings hold.
func HouseholdTimezone(context.Context) (string, error) { return "Europe/London", nil }
