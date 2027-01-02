package testutil

import (
	"context"
	"database/sql"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
)

func NewTestDatabase(test testing.TB) *sql.DB {
	test.Helper()

	connection, err := sqlite.Open(":memory:")
	if err != nil {
		test.Fatalf("opening test database: %v", err)
	}

	if err := sqlite.Migrate(connection); err != nil {
		test.Fatalf("migrating test database: %v", err)
	}

	test.Cleanup(func() {
		if err := connection.Close(); err != nil {
			test.Errorf("closing test database: %v", err)
		}
	})

	return connection
}

// HouseholdTimezone stands in for the time zone that the home settings hold.
func HouseholdTimezone(context.Context) (string, error) { return "Europe/London", nil }
