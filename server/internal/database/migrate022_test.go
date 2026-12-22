package database

import (
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
	"github.com/golang-migrate/migrate/v4"
	sqlitedriver "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func TestMigrate022PreservesHistoryAndOldestOwner(t *testing.T) {
	connection, err := Open(":memory:")
	assert.NoError(t, err)
	defer assert.Succeeds(t, connection.Close)
	source, err := iofs.New(migrationsFS, "migrations")
	assert.NoError(t, err)
	defer assert.Succeeds(t, source.Close)
	driver, err := sqlitedriver.WithInstance(connection, &sqlitedriver.Config{NoTxWrap: true})
	assert.NoError(t, err)
	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	assert.NoError(t, err)
	assert.NoError(t, migrator.Migrate(21))
	_, err = connection.Exec(`
 INSERT INTO users (id,oidc_subject,email,name) VALUES ('ben','ben','ben@x','Ben'),('alex','alex','alex@x','Alex');
 INSERT INTO chore_series (id,name,created_by_user_id,recurrence_type,rotation_cursor_user_id) VALUES ('bins','Bins','ben','daily','alex');
 INSERT INTO chores (id,name,created_by_user_id,series_id,due_date,assigned_to_user_id,status) VALUES
 ('old','Bins','ben','bins','2026-10-01','ben','overdue'),
 ('duplicate','Bins','ben','bins','2026-10-02','alex','overdue'),
 ('future','Bins','ben','bins','2026-11-01','alex','pending'),
 ('done','Bins','ben','bins','2026-09-01','ben','completed'),
 ('one','One off','ben',NULL,NULL,'ben','pending');
 INSERT INTO chore_assignments (id,chore_id,user_id) VALUES ('assignment','old','ben'),('helped','done','ben');
UPDATE chores SET completed_by_user_id='alex',completed_at='2026-09-01' WHERE id='done';
 INSERT INTO chore_eligible_assignees (chore_id,user_id) VALUES ('old','ben');`)
	assert.NoError(t, err)
	assert.NoError(t, migrator.Migrate(22))
	if got := scalar(t, connection, "SELECT COUNT(*) FROM chores"); got != 5 {
		t.Fatalf("lost history: %d", got)
	}
	if got := scalar(t, connection, "SELECT COUNT(*) FROM chores WHERE status='superseded'"); got != 2 {
		t.Fatalf("superseded: %d", got)
	}
	if got := strScalar(t, connection, "SELECT assigned_to_user_id FROM chores WHERE id='old'"); got != "ben" {
		t.Fatal(got)
	}
	if got := strScalar(t, connection, "SELECT rotation_cursor_user_id FROM chore_series WHERE id='bins'"); got != "ben" {
		t.Fatal(got)
	}
	if got := strScalar(t, connection, "SELECT series_id FROM chores WHERE id='one'"); got != "one" {
		t.Fatal(got)
	}
	if got := scalar(t, connection, "SELECT COUNT(*) FROM chore_assignments"); got != 3 {
		t.Fatal(got)
	}
	if got := strScalar(t, connection, "SELECT user_id FROM chore_assignments WHERE chore_id='done' AND status='completed'"); got != "alex" {
		t.Fatal(got)
	}
	rows, err := connection.Query("PRAGMA foreign_key_check")
	assert.NoError(t, err)
	if rows.Next() {
		t.Fatal("broken foreign keys")
	}
	assert.NoError(t, rows.Close())
	if _, err := connection.Exec(`INSERT INTO chores (id,name,created_by_user_id,series_id) VALUES ('extra','Bins','ben','bins')`); err == nil {
		t.Fatal("duplicate outstanding task accepted")
	}
	assert.NoError(t, Migrate(connection))
}
