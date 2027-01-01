package httpapi

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestBackupHandler_Restore_ValidBackup_RestartsServer(t *testing.T) {
	sourceDB := testutil.NewTestDatabase(t)
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "family-hub.db")

	backupGz := createTestBackupGz(t, sourceDB)

	exitCalled := make(chan struct{})
	handler := &BackupHandler{
		store:    sqlite.NewBackupStore(sourceDB, dbPath),
		exitFunc: func(code int) { close(exitCalled) },
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/restore", backupGz.body)
	req.Header.Set("Content-Type", backupGz.contentType)
	w := httptest.NewRecorder()
	handler.Restore(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Error("expected restored database file to exist at dbPath")
	}

	select {
	case <-exitCalled:
	case <-time.After(500 * time.Millisecond):
		t.Error("expected exitFunc to be called after successful restore")
	}
}

func TestBackupHandler_Restore_InvalidFileExtension_Returns400(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tmpDir := t.TempDir()

	exitCalled := false
	handler := &BackupHandler{
		store:    sqlite.NewBackupStore(database, filepath.Join(tmpDir, "family-hub.db")),
		exitFunc: func(int) { exitCalled = true },
	}

	body, contentType := buildMultipartFile(t, "backup.txt", []byte("not a database"))

	req := httptest.NewRequest(http.MethodPost, "/admin/restore", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	handler.Restore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
	if exitCalled {
		t.Error("expected exitFunc NOT to be called on invalid file")
	}
}

func TestBackupHandler_Restore_CorruptGzip_Returns400(t *testing.T) {
	database := testutil.NewTestDatabase(t)
	tmpDir := t.TempDir()

	exitCalled := false
	handler := &BackupHandler{
		store:    sqlite.NewBackupStore(database, filepath.Join(tmpDir, "family-hub.db")),
		exitFunc: func(int) { exitCalled = true },
	}

	body, contentType := buildMultipartFile(t, "backup.db.gz", []byte("not valid gzip data"))

	req := httptest.NewRequest(http.MethodPost, "/admin/restore", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	handler.Restore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
	if exitCalled {
		t.Error("expected exitFunc NOT to be called on corrupt gzip")
	}
}

func TestBackupHandler_Restore_DatabaseFromBeforeGoose_KeepsTheCurrentOne(t *testing.T) {
	earlier := testutil.NewTestDatabase(t)
	_, err := earlier.ExecContext(t.Context(), `
		DROP TABLE goose_db_version;
		CREATE TABLE schema_migrations (version uint64, dirty bool);
		INSERT INTO schema_migrations VALUES (31, false)`)
	assert.NoError(t, err)
	backup := createTestBackupGz(t, earlier)
	path := filepath.Join(t.TempDir(), "family-hub.db")
	assert.NoError(t, os.WriteFile(path, []byte("current"), 0o600))
	handler := &BackupHandler{
		store:    sqlite.NewBackupStore(earlier, path),
		exitFunc: func(int) { t.Error("server stopped") },
	}

	request := httptest.NewRequest(http.MethodPost, "/admin/restore", backup.body)
	request.Header.Set("Content-Type", backup.contentType)
	response := httptest.NewRecorder()
	handler.Restore(response, request)

	if response.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", response.Code, response.Body)
	}
	if current, err := os.ReadFile(path); err != nil || string(current) != "current" {
		t.Errorf("the current database changed: %q %v", current, err)
	}
}

type testBackupGz struct {
	body        io.Reader
	contentType string
}

func createTestBackupGz(t *testing.T, db *sql.DB) testBackupGz {
	t.Helper()

	tempPath := filepath.Join(t.TempDir(), "source.db")
	if _, err := db.ExecContext(t.Context(), "VACUUM INTO ?", tempPath); err != nil {
		t.Fatalf("creating backup for test: %v", err)
	}

	raw, err := os.ReadFile(tempPath)
	if err != nil {
		t.Fatalf("reading backup file: %v", err)
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	assert.NoError(t, gz.Close())

	body, contentType := buildMultipartFile(t, "backup.db.gz", buf.Bytes())
	return testBackupGz{body: body, contentType: contentType}
}

func buildMultipartFile(t *testing.T, filename string, data []byte) (io.Reader, string) {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="backup"; filename="%s"`, filename))
	header.Set("Content-Type", "application/octet-stream")

	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("creating multipart: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("writing multipart: %v", err)
	}
	assert.NoError(t, writer.Close())

	return &buf, writer.FormDataContentType()
}
