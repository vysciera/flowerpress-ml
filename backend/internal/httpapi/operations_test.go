package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// waitOperation polls until the running operation ends and returns the last
// operation of kind.
func (h *harness) waitOperation(kind string) map[string]any {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		v := h.owner.json("GET", "/api/operations", nil, 200)
		if v["current"] == nil {
			last, _ := v["last"].(map[string]any)
			if op, ok := last[kind].(map[string]any); ok {
				return op
			}
			h.t.Fatalf("no %s operation recorded: %v", kind, v)
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatal("operation still running")
	return nil
}

func TestDatabaseMaintenance(t *testing.T) {
	h := newHarness(t)
	h.photographicProject("Maintained", 2)
	for _, op := range []string{"check", "checkpoint", "analyze", "optimize", "vacuum"} {
		h.owner.json("POST", "/api/operations/maintenance", map[string]any{"operation": op}, 202)
		got := h.waitOperation("maintenance")
		if got["status"] != "ok" || got["label"] != op {
			t.Fatalf("%s: %v", op, got)
		}
	}
	h.owner.json("POST", "/api/operations/maintenance", map[string]any{"operation": "drop"}, 422)
	v := h.owner.json("GET", "/api/operations", nil, 200)
	db := v["database"].(map[string]any)
	if db["last_maintenance"] != "vacuum" || db["bytes"].(float64) <= 0 {
		t.Fatalf("database status %v", db)
	}
	if h.public.status("POST", "/api/operations/repair") != 403 && h.public.status("GET", "/api/operations") != 401 {
		t.Fatal("operations open to the public")
	}
}

func TestRepairRestoresFromSnapshotsAndRequeues(t *testing.T) {
	h := newHarness(t)
	_, shas, keys := h.photographicProject("Repaired", 3)
	note := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "form": "paged", "title": "Note",
		"body": "see [[photograph:" + keys[0] + "]]"}, 201)
	h.owner.json("POST", "/api/backups", map[string]any{}, 201)

	dir := h.srv.cfg.DataDir
	object := func(sha string) string { return filepath.Join(dir, "objects", sha[:2], sha[2:]) }
	// 0: deleted from the library (the snapshot keeps its own link).
	if err := os.Remove(object(shas[0])); err != nil {
		t.Fatal(err)
	}
	// 1: damaged in place; the snapshot shares the file, so it's damaged too.
	os.Chmod(object(shas[1]), 0o600)
	if err := os.WriteFile(object(shas[1]), []byte("not a photograph"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 2: a rendition file lost.
	renditions, _ := filepath.Glob(filepath.Join(dir, "renditions", shas[2], "*"))
	if len(renditions) == 0 {
		t.Fatal("no renditions to lose")
	}
	os.Remove(renditions[0])
	// The derived reference edge lost.
	h.srv.store.DB().Exec(`DELETE FROM edges WHERE kind = 'references'`)

	// A quick repair looks for files; it doesn't hash them.
	h.owner.json("POST", "/api/operations/repair", map[string]any{}, 202)
	op := h.waitOperation("repair")
	rep := op["result"].(map[string]any)
	if op["status"] != "ok" || len(rep["restored_originals"].([]any)) != 1 || len(rep["unrecoverable"].([]any)) != 0 {
		t.Fatalf("quick repair %v", op)
	}
	if _, err := os.Stat(object(shas[0])); err != nil {
		t.Fatal("original not restored from the snapshot")
	}
	if !contains(rep["renditions_requeued"].([]any), shas[2]) || rep["references_after"].(float64) != 1 {
		t.Fatalf("renditions or references not repaired: %v", rep)
	}
	h.srv.RenderNow(context.Background())
	if _, err := os.Stat(renditions[0]); err != nil {
		t.Fatal("rendition not rebuilt")
	}
	if v := h.owner.json("GET", "/api/nodes/"+id(note, "node", "id"), nil, 200); len(v["relations"].([]any)) == 0 {
		t.Fatalf("note has no references edge again: %v", v["relations"])
	}

	// Verifying finds the damaged one, sets it aside, and says it can't be
	// put back.
	h.owner.json("POST", "/api/operations/repair", map[string]any{"verify": true}, 202)
	op = h.waitOperation("repair")
	rep = op["result"].(map[string]any)
	if op["status"] != "attention" || !contains(rep["damaged_originals"].([]any), shas[1]) || !contains(rep["unrecoverable"].([]any), shas[1]) {
		t.Fatalf("verify repair %v", op)
	}
	if damaged, _ := filepath.Glob(filepath.Join(dir, "damaged", shas[1]+"-*")); len(damaged) != 1 {
		t.Fatal("damaged original not kept aside")
	}
	health := h.owner.json("GET", "/api/health/archive", nil, 200)
	if !contains(health["missing_originals"].([]any), shas[1]) {
		t.Fatalf("health doesn't report the lost original: %v", health["missing_originals"])
	}
}

func TestOneOperationAtATime(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	_, err := h.srv.startOperation("repair", "held", "", func(ctx context.Context, step func(string)) (any, bool, error) {
		<-release
		return nil, false, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.owner.json("POST", "/api/operations/maintenance", map[string]any{"operation": "check"}, 409)
	close(release)
	h.waitOperation("repair")
	h.owner.json("POST", "/api/operations/maintenance", map[string]any{"operation": "check"}, 202)
	h.waitOperation("maintenance")
}

func contains(list []any, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestContactSheetPresets(t *testing.T) {
	h := newHarness(t)
	if v := h.owner.json("GET", "/api/settings/contact-sheet", nil, 200); len(v["presets"].([]any)) != 0 {
		t.Fatalf("presets %v", v)
	}
	h.owner.json("PUT", "/api/settings/contact-sheet", map[string]any{"presets": []map[string]any{
		{"name": "darkroom 6", "options": map[string]any{"preset": "darkroom", "columns": 6}}}}, 200)
	v := h.owner.json("GET", "/api/settings/contact-sheet", nil, 200)
	p := v["presets"].([]any)[0].(map[string]any)
	if p["name"] != "darkroom 6" || p["options"].(map[string]any)["columns"].(float64) != 6 || p["saved_at"] == "" {
		t.Fatalf("preset %v", p)
	}
	h.owner.json("PUT", "/api/settings/contact-sheet", map[string]any{"presets": []map[string]any{{"name": "a"}, {"name": "A"}}}, 422)
	if h.public.status("GET", "/api/settings/contact-sheet") != 401 {
		t.Fatal("presets open to the public")
	}
}
