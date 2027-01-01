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

func TestMigrateAdoptsDatabasesFromBeforeGoose(t *testing.T) {
	for name, versions := range map[string]string{
		"one row with the version": `
			CREATE TABLE schema_migrations (version bigint not null primary key, dirty boolean not null);
			INSERT INTO schema_migrations VALUES (3, false)`,
		"one row for each migration": `
			CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);
			INSERT INTO schema_migrations (version) VALUES (1), (2), (3)`,
	} {
		t.Run(name, func(t *testing.T) {
			connection := databaseBeforeGoose(t, versions)
			assert.NoError(t, Migrate(connection))
			assert.NoError(t, Migrate(connection), "a second start")
			assertLatestVersion(t, connection)
			if got := strScalar(t, connection, "SELECT name FROM users WHERE id='ben'"); got != "Ben" {
				t.Errorf("user changed: %q", got)
			}
			if got := scalar(t, connection, "SELECT MAX(version) FROM schema_migrations"); got != 3 {
				t.Errorf("the previous release can no longer read its version: %d", got)
			}
		})
	}
}

func TestMigrateStopsAtAHalfFinishedMigration(t *testing.T) {
	connection := databaseBeforeGoose(t, `
		CREATE TABLE schema_migrations (version bigint not null primary key, dirty boolean not null);
		INSERT INTO schema_migrations VALUES (3, true)`)
	if err := Migrate(connection); err == nil {
		t.Fatal("migrated a damaged database")
	}
	if scalar(t, connection, "SELECT COUNT(*) FROM sqlite_master WHERE name='goose_db_version'") != 0 {
		t.Error("a damaged database was adopted")
	}
}

// databaseBeforeGoose has the first three migrations and one user.
func databaseBeforeGoose(t *testing.T, versions string) *sql.DB {
	t.Helper()
	connection, err := Open(":memory:")
	assert.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, connection.Close()) })
	migrations, err := newMigrations(connection)
	assert.NoError(t, err)
	_, err = migrations.UpTo(t.Context(), 3)
	assert.NoError(t, err)
	_, err = connection.Exec(`
		DROP TABLE goose_db_version;
		INSERT INTO users (id, oidc_subject, email, name) VALUES ('ben', 'ben', 'ben@x', 'Ben');` + versions)
	assert.NoError(t, err)
	return connection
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
