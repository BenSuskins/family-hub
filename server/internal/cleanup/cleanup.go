// Package cleanup releases resources where a failure should be logged but
// cannot change the result of the operation.
package cleanup

import (
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
)

func Close(resource io.Closer) {
	Run("closing resource", resource.Close)
}

// Rollback is safe to defer: a committed transaction is not an error.
func Rollback(transaction *sql.Tx) {
	if err := transaction.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Warn("rolling back transaction", "error", err)
	}
}

func Remove(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("removing file", "path", path, "error", err)
	}
}

func Run(description string, operation func() error) {
	if err := operation(); err != nil {
		slog.Warn("cleanup failed", "operation", description, "error", err)
	}
}
