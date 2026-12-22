package database

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/golang-migrate/migrate/v4"
	sqlitedriver "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func TestMigrate016_DropsRuleColumnsAddsFKPreservesData(t *testing.T) {
	database, err := Open(":memory:")
	assert.NoError(t, err, "opening database")
	defer assert.Succeeds(t, database.Close)

	assert.NoError(t, convertLegacyMigrationsTable(database), "legacy conversion")
	source, err := iofs.New(migrationsFS, "migrations")
	assert.NoError(t, err, "source")
	defer assert.Succeeds(t, source.Close)
	driver, err := sqlitedriver.WithInstance(database, &sqlitedriver.Config{NoTxWrap: true})
	assert.NoError(t, err, "driver")
	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	assert.NoError(t, err, "migrator")

	assert.NoError(t, migrator.Migrate(15), "migrate to 15")

	// Seed representative pre-016 data using the old schema (rule columns live
	// on chores; no chore_series rows yet).
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatalf("seed exec %q: %v", q, err)
		}
	}
	exec(`INSERT INTO users (id, oidc_subject, email, name, role) VALUES ('u1','s1','u1@x','U1','member')`)
	exec(`INSERT INTO chores (id, name, description, created_by_user_id, assigned_to_user_id, due_date,
		recurrence_type, recurrence_value, recur_on_complete, series_id, status)
		VALUES ('c1','Bins','',  'u1','u1','2025-01-01','weekly','{"interval":1}',0,'c1','pending')`)
	exec(`INSERT INTO chores (id, name, description, created_by_user_id, assigned_to_user_id, due_date,
		recurrence_type, recurrence_value, recur_on_complete, series_id, status)
		VALUES ('c2','Bins','',  'u1','u1','2025-01-08','weekly','{"interval":1}',0,'c1','pending')`)
	exec(`INSERT INTO chores (id, name, description, created_by_user_id, due_date,
		recurrence_type, recurrence_value, recur_on_complete, status)
		VALUES ('c3','Mop','','u1','2025-02-01','monthly','{"interval":1}',0,'pending')`)
	exec(`INSERT INTO chores (id, name, description, created_by_user_id, status)
		VALUES ('c4','One off','','u1','pending')`)
	// Children with ON DELETE CASCADE that must survive the rebuild.
	exec(`INSERT INTO chore_assignments (id, chore_id, user_id, status) VALUES ('a1','c1','u1','assigned')`)
	exec(`INSERT INTO chore_eligible_assignees (chore_id, user_id) VALUES ('c1','u1')`)

	assert.NoError(t, migrator.Migrate(16), "migrate to 16")

	checkMigrated016Data(t, database)
}

func checkMigrated016Data(t *testing.T, database *sql.DB) {
	for _, col := range []string{"recurrence_type", "recurrence_value", "recur_on_complete", "recurrence_until", "recurrence_count"} {
		if _, err := database.Exec("SELECT " + col + " FROM chores LIMIT 1"); err == nil {
			t.Errorf("expected column %s to be dropped from chores", col)
		}
	}

	if n := scalar(t, database, "SELECT COUNT(*) FROM chore_assignments"); n != 1 {
		t.Errorf("chore_assignments lost: got %d want 1", n)
	}
	if n := scalar(t, database, "SELECT COUNT(*) FROM chore_eligible_assignees"); n != 1 {
		t.Errorf("chore_eligible_assignees lost: got %d want 1", n)
	}
	if n := scalar(t, database, "SELECT COUNT(*) FROM chores"); n != 4 {
		t.Errorf("chores lost: got %d want 4", n)
	}

	if n := scalar(t, database, "SELECT COUNT(*) FROM chore_series"); n != 2 {
		t.Errorf("expected 2 backfilled series, got %d", n)
	}
	if rt := strScalar(t, database, "SELECT recurrence_type FROM chore_series WHERE id='c1'"); rt != "weekly" {
		t.Errorf("series c1 recurrence_type = %q, want weekly", rt)
	}
	if sid := strScalar(t, database, "SELECT series_id FROM chores WHERE id='c3'"); sid != "c3" {
		t.Errorf("legacy chore series_id = %q, want c3", sid)
	}
	if n := scalar(t, database, "SELECT COUNT(*) FROM chore_series_eligible_assignees WHERE series_id='c1'"); n != 1 {
		t.Errorf("series eligible pool not backfilled: got %d want 1", n)
	}

	// New FK enforced on series_id; NULL still allowed.
	if _, err := database.Exec(`INSERT INTO chores (id,name,created_by_user_id,series_id,status) VALUES ('bad','B','u1','nope','pending')`); err == nil || !strings.Contains(strings.ToLower(err.Error()), "foreign key") {
		t.Errorf("expected FK violation for bogus series_id, got: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO chores (id,name,created_by_user_id,series_id,status) VALUES ('ok','B','u1',NULL,'pending')`); err != nil {
		t.Errorf("NULL series_id should be allowed: %v", err)
	}
}

func scalar(t *testing.T, db *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatalf("scalar %q: %v", q, err)
	}
	return n
}

func strScalar(t *testing.T, db *sql.DB, q string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(q).Scan(&s); err != nil {
		t.Fatalf("strScalar %q: %v", q, err)
	}
	return s
}
