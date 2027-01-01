package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"github.com/bensuskins/family-hub/internal/cleanup"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrate(connection *sql.DB) error {
	ctx := context.Background()
	if err := adoptEarlierVersion(ctx, connection); err != nil {
		return fmt.Errorf("adopting the earlier schema version: %w", err)
	}
	migrations, err := newMigrations(connection)
	if err != nil {
		return fmt.Errorf("loading migrations: %w", err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}

func newMigrations(connection *sql.DB) (*goose.Provider, error) {
	files, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, connection, files)
}

// adoptEarlierVersion tells Goose which migrations a database already has if it was made
// before Goose, when the version was in schema_migrations. Backups of that age can be
// restored at any time. The old table stays, so the previous release can still start.
func adoptEarlierVersion(ctx context.Context, connection *sql.DB) error {
	transaction, err := connection.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(transaction)

	version, err := earlierVersion(ctx, transaction)
	if err != nil || version == 0 {
		return err
	}
	store, err := database.NewStore(goose.DialectSQLite3, goose.DefaultTablename)
	if err != nil {
		return err
	}
	if err := store.CreateVersionTable(ctx, transaction); err != nil {
		return err
	}
	for applied := range version + 1 {
		if err := store.Insert(ctx, transaction, database.InsertRequest{Version: applied}); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

// earlierVersion returns 0 when Goose can start as it is.
func earlierVersion(ctx context.Context, transaction *sql.Tx) (int64, error) {
	var earlier, adopted, tracksFailure bool
	err := transaction.QueryRowContext(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'),
			EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?),
			EXISTS (SELECT 1 FROM pragma_table_info('schema_migrations') WHERE name = 'dirty')
	`, goose.DefaultTablename).Scan(&earlier, &adopted, &tracksFailure)
	if err != nil || !earlier || adopted {
		return 0, err
	}
	// The oldest databases have one row for each migration and no dirty column.
	if tracksFailure {
		var failed bool
		err := transaction.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE dirty)").
			Scan(&failed)
		if err != nil {
			return 0, err
		}
		if failed {
			return 0, errors.New("the last migration stopped half way, so the database needs repair")
		}
	}
	var version int64
	err = transaction.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&version)
	return version, err
}
