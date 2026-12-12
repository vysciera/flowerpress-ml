package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func TestUploadsNeverListDirectories(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewSessionManager("01234567890123456789012345678901", false)
	if err != nil {
		t.Fatal(err)
	}
	images := filepath.Join(dataDir, "uploads", "images")
	if err := os.MkdirAll(images, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(images, "a.jpg"), []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{SetupToken: "invite", DataDir: dataDir, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, st, sessions).Handler())
	defer server.Close()

	for _, path := range []string{"/uploads/", "/uploads/images/", "/uploads/images", "/uploads/images/."} {
		res, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d %s", path, res.StatusCode, body)
		}
	}
	res, err := http.Get(server.URL + "/uploads/images/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || string(body) != "jpeg" {
		t.Fatalf("file: %d %q", res.StatusCode, body)
	}
}
