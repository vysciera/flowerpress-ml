package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"neworigami/internal/store"
)

func TestCreateAndVerifyBackup(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads", "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "uploads", "projects", "sample.jpg"), []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup, err := createBackup(st, dataDir, filepath.Join(dataDir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyBackup(backup); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyBackupRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	manifest := backupManifest{Version: 1, Files: map[string]string{"../outside": "deadbeef"}}
	contents, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyBackup(root); err == nil {
		t.Fatal("expected unsafe manifest path to be rejected")
	}
}

func TestRestoreBackupReplacesDatabaseAndUploads(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser("before", "hash", "recovery"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads", "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(dataDir, "uploads", "projects", "sample.jpg")
	if err := os.WriteFile(imagePath, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := createBackup(st, dataDir, filepath.Join(dataDir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	changed, err := store.Open(filepath.Join(dataDir, "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changed.CreateUser("after", "hash", "recovery"); err != nil {
		t.Fatal(err)
	}
	if err := changed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := restoreBackup(dataDir, snapshot); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(filepath.Join(dataDir, "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err := restored.UserByUsername("before"); err != nil {
		t.Fatalf("snapshot owner missing: %v", err)
	}
	if _, err := restored.UserByUsername("after"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("post-snapshot user survived restore: %v", err)
	}
	contents, err := os.ReadFile(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "before" {
		t.Fatalf("restored upload = %q", contents)
	}
}

func TestPruneBackupsKeepsNewestSnapshots(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"neworigami-20260801T010000Z",
		"neworigami-20260802T010000Z",
		"neworigami-20260803T010000Z",
		"unrelated",
	} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	pruneBackups(root, 2)

	if _, err := os.Stat(filepath.Join(root, "neworigami-20260801T010000Z")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest snapshot was not removed: %v", err)
	}
	for _, name := range []string{"neworigami-20260802T010000Z", "neworigami-20260803T010000Z", "unrelated"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("expected %s to remain: %v", name, err)
		}
	}
}
