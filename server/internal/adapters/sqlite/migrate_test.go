package sqlite

import (
	"database/sql"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestMigrateBuildsTheWholeSchemaOnce(t *testing.T) {
	connection, err := Open(":memory:")
	assert.NoError(t, err)
	defer assert.Succeeds(t, connection.Close)
	assert.NoError(t, Migrate(connection))
	assert.NoError(t, Migrate(connection), "a second start")
	assertLatestVersion(t, connection)
	for _, table := range []string{"users", "categories", "chores", "chore_assignments", "api_tokens", "upkeep_jobs"} {
		if scalar(t, connection, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='"+table+"'") != 1 {
			t.Errorf("table %s is missing", table)
		}
	}
}

func assertLatestVersion(t *testing.T, connection *sql.DB) {
	t.Helper()
	migrations, err := newMigrations(connection)
	assert.NoError(t, err)
	current, latest, err := migrations.GetVersions(t.Context())
	assert.NoError(t, err)
	if current != latest || latest == 0 {
		t.Errorf("at version %d of %d", current, latest)
	}
}
