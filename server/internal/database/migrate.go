package database

import (
	"database/sql"
	"embed"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	sqlitedriver "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrate(database *sql.DB) error {
	if err := convertLegacyMigrationsTable(database); err != nil {
		return err
	}

	source, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("creating migration source: %w", err)
	}
	defer source.Close()

	// NoTxWrap runs each migration as a single multi-statement Exec on one
	// connection rather than wrapping it in a transaction. This is required by
	// migration 016, which toggles PRAGMA foreign_keys (a no-op inside a
	// transaction) to rebuild the chores table without cascade-deleting children.
	driver, err := sqlitedriver.WithInstance(database, &sqlitedriver.Config{NoTxWrap: true})
	if err != nil {
		return fmt.Errorf("creating sqlite driver: %w", err)
	}

	migrator, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	if err != nil {
		return fmt.Errorf("creating migrator: %w", err)
	}

	if err := migrator.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("running migrations: %w", err)
	}

	return nil
}

func convertLegacyMigrationsTable(database *sql.DB) error {
	var hasLegacyColumn int
	err := database.QueryRow(`
		SELECT COUNT(*) FROM pragma_table_info('schema_migrations') WHERE name = 'applied_at'
	`).Scan(&hasLegacyColumn)
	if err != nil {
		return fmt.Errorf("checking legacy migrations table: %w", err)
	}
	if hasLegacyColumn == 0 {
		return nil
	}

	var maxVersion sql.NullInt64
	if err := database.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&maxVersion); err != nil {
		return fmt.Errorf("reading max migration version: %w", err)
	}
	if !maxVersion.Valid {
		if _, err := database.Exec("DROP TABLE schema_migrations"); err != nil {
			return fmt.Errorf("dropping empty legacy migrations table: %w", err)
		}
		return nil
	}

	transaction, err := database.Begin()
	if err != nil {
		return fmt.Errorf("beginning legacy migration transaction: %w", err)
	}
	defer transaction.Rollback()

	if _, err := transaction.Exec("DROP TABLE schema_migrations"); err != nil {
		return fmt.Errorf("dropping legacy migrations table: %w", err)
	}

	if _, err := transaction.Exec(`
		CREATE TABLE schema_migrations (version bigint not null primary key, dirty boolean not null)
	`); err != nil {
		return fmt.Errorf("creating schema_migrations table: %w", err)
	}

	if _, err := transaction.Exec("INSERT INTO schema_migrations (version, dirty) VALUES (?, false)", maxVersion.Int64); err != nil {
		return fmt.Errorf("inserting current version: %w", err)
	}

	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("committing legacy migration: %w", err)
	}

	return nil
}
