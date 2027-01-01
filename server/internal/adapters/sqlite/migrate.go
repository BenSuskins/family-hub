package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrate(connection *sql.DB) error {
	ctx := context.Background()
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
