package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/bensuskins/family-hub/internal/application/backups"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

const maxRestoredBytes int64 = 512 << 20

type BackupStore struct {
	database *sql.DB
	path     string
}

func NewBackupStore(database *sql.DB, path string) *BackupStore {
	return &BackupStore{database: database, path: path}
}

type snapshot struct{ *os.File }

func (copied snapshot) Close() error {
	return errors.Join(copied.File.Close(), os.Remove(copied.Name()))
}

func (store *BackupStore) Snapshot(ctx context.Context) (io.ReadCloser, error) {
	file, err := os.CreateTemp("", "family-hub-backup-*.db")
	if err != nil {
		return nil, err
	}
	path := file.Name()
	cleanup.Close(file)
	cleanup.Remove(path) // VACUUM INTO requires destination to not exist

	if _, err := store.database.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		cleanup.Remove(path)
		return nil, fmt.Errorf("copying database: %w", err)
	}
	copied, err := os.Open(path)
	if err != nil {
		cleanup.Remove(path)
		return nil, err
	}
	return snapshot{copied}, nil
}

func (store *BackupStore) Replace(copied io.Reader) error {
	file, err := os.CreateTemp("", "family-hub-restore-*.db")
	if err != nil {
		return err
	}
	path := file.Name()
	defer cleanup.Remove(path)

	if err := copyLimited(file, copied, maxRestoredBytes); err != nil {
		cleanup.Close(file)
		return errors.Join(backups.ErrInvalidFile, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("closing restored database: %w", err)
	}

	restored, err := Open(path)
	if err != nil {
		return errors.Join(backups.ErrInvalidDatabase, err)
	}
	if err := restored.Close(); err != nil {
		return fmt.Errorf("closing validated database: %w", err)
	}
	return replaceFile(path, store.path)
}

func (store *BackupStore) DiscardLog() {
	cleanup.Remove(store.path + "-wal")
	cleanup.Remove(store.path + "-shm")
}

func copyLimited(destination io.Writer, source io.Reader, maximumBytes int64) error {
	bytesWritten, err := io.Copy(destination, io.LimitReader(source, maximumBytes))
	if err != nil {
		return err
	}
	if bytesWritten < maximumBytes {
		return nil
	}
	var extraByte [1]byte
	count, err := io.ReadFull(source, extraByte[:])
	if count > 0 {
		return backups.ErrTooLarge
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func replaceFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return fmt.Errorf("creating destination directory: %w", err)
	}

	if err := os.Rename(source, destination); err == nil {
		return nil
	}

	sourceFile, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("opening source: %w", err)
	}
	defer cleanup.Close(sourceFile)

	destinationFile, err := os.Create(destination)
	if err != nil {
		return fmt.Errorf("creating destination: %w", err)
	}

	if _, err := io.Copy(destinationFile, sourceFile); err != nil {
		cleanup.Close(destinationFile)
		cleanup.Remove(destination)
		return fmt.Errorf("copying file: %w", err)
	}
	if err := destinationFile.Close(); err != nil {
		return fmt.Errorf("closing destination: %w", err)
	}

	return os.Remove(source)
}
