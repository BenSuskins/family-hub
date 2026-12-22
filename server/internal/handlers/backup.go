package handlers

import (
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/database"
	"github.com/bensuskins/family-hub/internal/observability"
)

type BackupHandler struct {
	db           *sql.DB
	databasePath string
	exitFunc     func(int)
}

const (
	maxRestoreRequestBytes         = 128 << 20
	maxRestoredDatabaseBytes int64 = 512 << 20
)

func NewBackupHandler(db *sql.DB, databasePath string) *BackupHandler {
	return &BackupHandler{
		db:           db,
		databasePath: databasePath,
		exitFunc:     os.Exit,
	}
}

func (handler *BackupHandler) Backup(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()

	tempFile, err := os.CreateTemp("", "family-hub-backup-*.db")
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "backup failed", err)
		return
	}
	tempPath := tempFile.Name()
	tempFile.Close()
	os.Remove(tempPath) // VACUUM INTO requires destination to not exist
	defer os.Remove(tempPath)

	if _, err := handler.db.ExecContext(ctx, "VACUUM INTO ?", tempPath); err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "backup failed", err)
		return
	}

	source, err := os.Open(tempPath)
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "backup failed", err)
		return
	}
	defer source.Close()

	filename := fmt.Sprintf("family-hub-backup-%s.db.gz", time.Now().Format(DateFormat))
	writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	writer.Header().Set("Content-Type", "application/gzip")

	gzWriter := gzip.NewWriter(writer)
	defer func() {
		if err := gzWriter.Close(); err != nil {
			slog.Error("closing gzip writer for backup", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", err)
		}
	}()

	if _, err := io.Copy(gzWriter, source); err != nil {
		// Headers already sent; cannot change status code. Client will receive a truncated archive.
		slog.Error("streaming backup", "method", request.Method, "route", observability.RoutePattern(request), "status", http.StatusOK, "error", err)
	}
}

func (handler *BackupHandler) Restore(writer http.ResponseWriter, request *http.Request) {
	if err := parseRestoreMultipartForm(writer, request, maxRestoreRequestBytes); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "backup request exceeds size limit")
		} else {
			writeJSONError(writer, http.StatusBadRequest, "invalid request")
		}
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}

	file, fileHeader, err := request.FormFile("backup")
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "backup file required")
		return
	}
	defer file.Close()

	if !strings.HasSuffix(fileHeader.Filename, ".db.gz") {
		writeJSONError(writer, http.StatusBadRequest, "file must be a .db.gz archive")
		return
	}

	gzReader, err := gzip.NewReader(file)
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid gzip archive")
		return
	}
	defer gzReader.Close()

	tempFile, err := os.CreateTemp("", "family-hub-restore-*.db")
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "restore failed", err)
		return
	}
	tempPath := tempFile.Name()

	_, err = copyRestoreDatabase(tempFile, gzReader, maxRestoredDatabaseBytes)
	if err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		var maxBytesError *restoreSizeLimitError
		if errors.As(err, &maxBytesError) {
			writeJSONError(writer, http.StatusRequestEntityTooLarge, "restored database exceeds size limit")
		} else {
			writeJSONError(writer, http.StatusBadRequest, "invalid backup file")
		}
		return
	}
	tempFile.Close()

	validationDB, err := database.Open(tempPath)
	if err != nil {
		os.Remove(tempPath)
		writeJSONError(writer, http.StatusBadRequest, "uploaded file is not a valid SQLite database")
		return
	}
	validationDB.Close()

	if err := replaceFile(tempPath, handler.databasePath); err != nil {
		os.Remove(tempPath)
		writeAPIError(writer, request, http.StatusInternalServerError, "restore failed", err)
		return
	}

	writer.WriteHeader(http.StatusOK)
	writer.Write([]byte("Database restored successfully. Server is restarting..."))

	// Flush response before exiting so the client sees the message.
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		// Remove stale WAL/SHM files after the response is sent so that the
		// restarted process doesn't try to apply the old write-ahead log
		// against the freshly restored database.
		os.Remove(handler.databasePath + "-wal")
		os.Remove(handler.databasePath + "-shm")
		handler.exitFunc(0)
	}()
}

func parseRestoreMultipartForm(writer http.ResponseWriter, request *http.Request, maximumBytes int64) error {
	request.Body = http.MaxBytesReader(writer, request.Body, maximumBytes)
	return request.ParseMultipartForm(64 << 20)
}

type restoreSizeLimitError struct{}

func (restoreSizeLimitError) Error() string { return "restored database exceeds size limit" }

func copyRestoreDatabase(destination io.Writer, source io.Reader, maximumBytes int64) (int64, error) {
	bytesWritten, err := io.Copy(destination, io.LimitReader(source, maximumBytes))
	if err != nil {
		return bytesWritten, err
	}
	if bytesWritten < maximumBytes {
		return bytesWritten, nil
	}
	var extraByte [1]byte
	count, err := io.ReadFull(source, extraByte[:])
	if count > 0 {
		return bytesWritten, restoreSizeLimitError{}
	}
	if err != nil && err != io.EOF {
		return bytesWritten, err
	}
	return bytesWritten, nil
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
	defer sourceFile.Close()

	destinationFile, err := os.Create(destination)
	if err != nil {
		return fmt.Errorf("creating destination: %w", err)
	}

	if _, err := io.Copy(destinationFile, sourceFile); err != nil {
		destinationFile.Close()
		os.Remove(destination)
		return fmt.Errorf("copying file: %w", err)
	}
	destinationFile.Close()

	return os.Remove(source)
}
