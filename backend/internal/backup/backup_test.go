package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"neworigami/internal/media"
	"neworigami/internal/store"
)

func TestCreateVerifyRestore(t *testing.T) {
	data := t.TempDir()
	st, err := store.Open(filepath.Join(data, "flowerpress.db"))
	if err != nil {
		t.Fatal(err)
	}
	lib := &media.Library{Root: data}
	put, err := lib.Put(bytes.NewReader([]byte("%PDF-1.4 first")), 1<<20, "a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	st.PutMaterial(store.Material{SHA: put.SHA, MIME: put.MIME, Size: put.Size})
	title := "kept"
	st.CreateNode(store.NodeInput{Kind: "project", Title: &title})
	info, err := Create(st, lib, filepath.Join(data, "backups"), 2)
	if err != nil || info.Objects != 1 {
		t.Fatal(info, err)
	}
	snap := filepath.Join(data, "backups", info.Name)
	if _, err := Verify(snap); err != nil {
		t.Fatal(err)
	}
	// Change things after the snapshot, then restore it.
	other := "later"
	st.CreateNode(store.NodeInput{Kind: "project", Title: &other})
	st.Close()
	if err := Restore(snap, data); err != nil {
		t.Fatal(err)
	}
	st, _ = store.Open(filepath.Join(data, "flowerpress.db"))
	defer st.Close()
	nodes, _ := st.ListNodes(store.NodeFilter{})
	if len(nodes) != 1 || nodes[0].Title != "kept" {
		t.Fatalf("restored %d nodes", len(nodes))
	}
	if !lib.Has(put.SHA) {
		t.Fatal("object lost in restore")
	}
	list, _ := List(filepath.Join(data, "backups"))
	if len(list) < 2 {
		t.Fatal("restore should snapshot the state it replaced")
	}
	// Damage is caught.
	os.Chmod(filepath.Join(snap, "objects", put.SHA[:2], put.SHA[2:]), 0o600)
	os.WriteFile(filepath.Join(snap, "objects", put.SHA[:2], put.SHA[2:]), []byte("tampered"), 0o600)
	if _, err := Verify(snap); err == nil {
		t.Fatal("damaged object passed verification")
	}
}
