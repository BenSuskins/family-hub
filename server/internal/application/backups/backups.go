package backups

import (
	"context"
	"errors"
	"io"
)

var (
	ErrInvalidFile     = errors.New("invalid backup file")
	ErrInvalidDatabase = errors.New("uploaded file is not a Family Hub backup that this release can restore")
	ErrTooLarge        = errors.New("restored database exceeds size limit")
)

type Store interface {
	// Snapshot returns a consistent copy of the database. The caller must close it.
	Snapshot(ctx context.Context) (io.ReadCloser, error)
	// Replace checks the copy before it takes the place of the database. The
	// server must restart to use it.
	Replace(copied io.Reader) error
	// DiscardLog removes what the old database had yet to write, so that a
	// restarted server doesn't apply it to the new one.
	DiscardLog()
}
