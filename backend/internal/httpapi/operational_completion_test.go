package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"neworigami/internal/store"
)

func TestOperationalMaintenanceAndMediaGarbageCollection(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	res, err := client.Get(server.URL + "/api/account/database-status")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("database status = %d", res.StatusCode)
	}
	var dbStatus struct {
		Database struct {
			JournalMode string `json:"journal_mode"`
			ForeignKeys bool   `json:"foreign_keys"`
		} `json:"database"`
	}
	if err := json.NewDecoder(res.Body).Decode(&dbStatus); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if dbStatus.Database.JournalMode != "wal" || !dbStatus.Database.ForeignKeys {
		t.Fatalf("database status = %#v", dbStatus.Database)
	}

	maintenance := bytes.NewBufferString(`{"operation":"checkpoint"}`)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/database-maintenance", maintenance)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("database maintenance = %d", res.StatusCode)
	}
	res.Body.Close()

	body, contentType := multipartBody(t, nil, []multipartTestFile{{Field: "image", Filename: "unused.png", Contents: tinyPNG()}})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/media", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload media = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/account/media-gc")
	if err != nil {
		t.Fatal(err)
	}
	var gc struct {
		MediaGC struct {
			UnusedAssets []any `json:"unused_assets"`
		} `json:"media_gc"`
	}
	if err := json.NewDecoder(res.Body).Decode(&gc); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(gc.MediaGC.UnusedAssets) != 1 {
		t.Fatalf("unused assets = %#v", gc.MediaGC.UnusedAssets)
	}

	cleanup := bytes.NewBufferString(`{"unused_assets":true,"untracked_files":false}`)
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/account/media-gc", cleanup)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("media gc cleanup = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var media struct {
		Media []any `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&media); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(media.Media) != 0 {
		t.Fatalf("media remains after cleanup: %#v", media.Media)
	}
}

func TestUploadQuarantineRollbackRestoresFiles(t *testing.T) {
	dataDir := t.TempDir()
	s := &Server{config: Config{DataDir: dataDir}}
	paths := map[string]string{
		"media/original.jpg":            "original",
		"derivatives/original-640w.jpg": "derivative",
	}
	for relative, contents := range paths {
		absolute := filepath.Join(dataDir, "uploads", filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(contents), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	q, err := s.quarantineUploadPaths("media/original.jpg", "derivatives/original-640w.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for relative := range paths {
		if _, err := os.Stat(filepath.Join(dataDir, "uploads", filepath.FromSlash(relative))); !os.IsNotExist(err) {
			t.Fatalf("%s remained public during quarantine", relative)
		}
	}
	q.rollback()
	for relative, expected := range paths {
		contents, err := os.ReadFile(filepath.Join(dataDir, "uploads", filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		if string(contents) != expected {
			t.Fatalf("%s restored %q, want %q", relative, contents, expected)
		}
	}
}

func TestDeleteMediaDatabaseFailureRestoresQuarantinedFiles(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(store.MediaAsset{
		Path: "media/original.jpg", OriginalName: "original.jpg", SizeBytes: 8,
		Derivatives: []store.ImageDerivative{{Path: "derivatives/original-640w.jpg", Width: 640}},
	})
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{
		asset.Path:                "original",
		asset.Derivatives[0].Path: "derivative",
	}
	for relative, contents := range paths {
		absolute := filepath.Join(dataDir, "uploads", filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(contents), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	// Closing SQLite forces the persistence step to fail after the files have
	// been quarantined. The HTTP operation must compensate by restoring them.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: Config{DataDir: dataDir}, store: st}
	req := httptest.NewRequest(http.MethodDelete, "/api/media/"+strconv.FormatInt(asset.ID, 10), nil)
	req.SetPathValue("id", strconv.FormatInt(asset.ID, 10))
	recorder := httptest.NewRecorder()
	s.deleteMedia(recorder, req, store.User{ID: 1, Username: "owner"})
	if recorder.Code != http.StatusConflict {
		t.Fatalf("delete status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	for relative, expected := range paths {
		contents, err := os.ReadFile(filepath.Join(dataDir, "uploads", filepath.FromSlash(relative)))
		if err != nil {
			t.Fatalf("restored %s: %v", relative, err)
		}
		if string(contents) != expected {
			t.Fatalf("restored %s = %q, want %q", relative, contents, expected)
		}
	}
}

func TestRestoreRehearsalVerifiesIsolatedSQLiteBackup(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/restore-rehearsal", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var payload map[string]any
		_ = json.NewDecoder(res.Body).Decode(&payload)
		t.Fatalf("restore rehearsal = %d %#v", res.StatusCode, payload)
	}
	var payload struct {
		Rehearsal struct {
			Status     string `json:"status"`
			DatabaseOK bool   `json:"database_ok"`
		} `json:"rehearsal"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Rehearsal.Status != "ok" || !payload.Rehearsal.DatabaseOK {
		t.Fatalf("restore rehearsal = %#v", payload.Rehearsal)
	}
}
