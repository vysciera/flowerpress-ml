package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareScratchEmptiesTmpInsideData(t *testing.T) {
	data := t.TempDir()
	tmp := filepath.Join(data, "tmp")
	if err := os.MkdirAll(filepath.Join(tmp, "left"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "upload-1"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	t.Setenv("MAGICK_TEMPORARY_PATH", tmp)
	if err := prepareScratch(data); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if e.Name() != "" && e.Name()[0] != '.' {
			t.Fatalf("leftover %s", e.Name())
		}
	}

	// Outside the data directory nothing is removed; a missing dir is created.
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", outside)
	t.Setenv("MAGICK_TEMPORARY_PATH", filepath.Join(data, "magick"))
	if err := prepareScratch(data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("removed a file outside DATA_DIR")
	}
	if info, err := os.Stat(filepath.Join(data, "magick")); err != nil || !info.IsDir() {
		t.Fatal("MAGICK_TEMPORARY_PATH was not created")
	}
}
