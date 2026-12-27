package httpapi

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/observability"
	"github.com/bensuskins/family-hub/internal/application/backups"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

type BackupHandler struct {
	store    backups.Store
	exitFunc func(int)
}

const maxRestoreRequestBytes = 128 << 20

func NewBackupHandler(store backups.Store) *BackupHandler {
	return &BackupHandler{
		store:    store,
		exitFunc: os.Exit,
	}
}

func (handler *BackupHandler) Backup(writer http.ResponseWriter, request *http.Request) {
	source, err := handler.store.Snapshot(request.Context())
	if err != nil {
		writeAPIError(writer, request, http.StatusInternalServerError, "backup failed", err)
		return
	}
	defer cleanup.Close(source)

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
		defer cleanup.Run("removing upload files", request.MultipartForm.RemoveAll)
	}

	file, fileHeader, err := request.FormFile("backup")
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "backup file required")
		return
	}
	defer cleanup.Close(file)

	if !strings.HasSuffix(fileHeader.Filename, ".db.gz") {
		writeJSONError(writer, http.StatusBadRequest, "file must be a .db.gz archive")
		return
	}

	gzReader, err := gzip.NewReader(file)
	if err != nil {
		writeJSONError(writer, http.StatusBadRequest, "invalid gzip archive")
		return
	}
	defer cleanup.Close(gzReader)

	if err := handler.store.Replace(gzReader); err != nil {
		writeRestoreError(writer, request, err)
		return
	}

	writer.WriteHeader(http.StatusOK)
	httpresponse.Write(writer, []byte("Database restored successfully. Server is restarting..."))

	// Flush response before exiting so the client sees the message.
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		handler.store.DiscardLog()
		handler.exitFunc(0)
	}()
}

func writeRestoreError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, backups.ErrTooLarge):
		writeJSONError(writer, http.StatusRequestEntityTooLarge, backups.ErrTooLarge.Error())
	case errors.Is(err, backups.ErrInvalidFile):
		writeJSONError(writer, http.StatusBadRequest, backups.ErrInvalidFile.Error())
	case errors.Is(err, backups.ErrInvalidDatabase):
		writeJSONError(writer, http.StatusBadRequest, backups.ErrInvalidDatabase.Error())
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "restore failed", err)
	}
}

func parseRestoreMultipartForm(writer http.ResponseWriter, request *http.Request, maximumBytes int64) error {
	request.Body = http.MaxBytesReader(writer, request.Body, maximumBytes)
	return request.ParseMultipartForm(64 << 20)
}
