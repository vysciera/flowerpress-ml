package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func multipartZip(t *testing.T, name string, data []byte) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("archive", name)
	part.Write(data)
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func (h *harness) exportZip() []byte {
	h.t.Helper()
	resp, data := h.owner.do("GET", "/api/export", nil, "")
	if resp.StatusCode != 200 {
		h.t.Fatalf("export: %d", resp.StatusCode)
	}
	return data
}

// rewriteZip copies a ZIP, letting edit change or drop entries.
func rewriteZip(t *testing.T, data []byte, edit func(name string, body []byte) ([]byte, bool)) []byte {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		body, keep := edit(f.Name, body)
		if !keep {
			continue
		}
		w, _ := zw.Create(f.Name)
		w.Write(body)
	}
	zw.Close()
	return out.Bytes()
}

func TestImportAtRegistration(t *testing.T) {
	src := newHarness(t)
	project, _, _ := src.photographicProject("Carried Over", 2)
	src.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "form": "paged", "title": "Draft stays a draft", "body": "x"}, 201)
	export := src.exportZip()
	names := zipNames(t, export)
	if !contains(names, "manifest.json") || !contains(names, "flowerpress.db") {
		t.Fatalf("export entries %v", names)
	}

	dst := newEmptyHarness(t)
	token := map[string]string{"X-Setup-Token": strings.Repeat("t", 24)}
	body, ct := multipartZip(t, "site.zip", export)
	if resp, _ := dst.owner.doWith("POST", "/api/setup/import", body, ct, map[string]string{"X-Setup-Token": "wrong-token-wrong-token-"}); resp.StatusCode != 403 {
		t.Fatalf("wrong token: %d", resp.StatusCode)
	}
	if resp, _ := dst.owner.doWith("GET", "/api/setup/import", nil, "", nil); resp.StatusCode != 403 {
		t.Fatal("import status readable without the token")
	}
	body, ct = multipartZip(t, "site.zip", export)
	if resp, data := dst.owner.doWith("POST", "/api/setup/import", body, ct, token); resp.StatusCode != 202 {
		t.Fatalf("import: %d %s", resp.StatusCode, data)
	}
	var status struct {
		Operation   *Operation `json:"operation"`
		OwnerExists bool       `json:"owner_exists"`
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		_, data := dst.owner.doWith("GET", "/api/setup/import", nil, "", token)
		json.Unmarshal(data, &status)
		if status.Operation != nil && status.Operation.Status != "running" {
			break
		}
	}
	if status.Operation == nil || status.Operation.Status != "ok" || !status.OwnerExists {
		t.Fatalf("import status %+v", status.Operation)
	}

	// The owner and their password came with the export.
	dst.owner.json("POST", "/api/login", map[string]any{"username": "dirac", "password": "correct horse 42"}, 200)
	got := dst.public.json("GET", "/api/w/nodes", nil, 200)
	want := src.public.json("GET", "/api/w/nodes", nil, 200)
	if keys(got) != keys(want) || keys(got) == "" {
		t.Fatalf("witness differs after import: %s vs %s", keys(got), keys(want))
	}
	if dst.owner.status("GET", "/api/nodes/"+project) != 200 {
		t.Fatal("project not imported")
	}
	drafts := dst.owner.json("GET", "/api/nodes?kind=article", nil, 200)
	if !strings.Contains(string(mustMarshal(drafts)), "Draft stays a draft") {
		t.Fatal("draft not imported")
	}
	// Renditions are rebuilt; the Witness gets its images.
	dst.srv.RenderNow(t.Context())
	page := dst.public.json("GET", "/api/w/nodes/carried-over", nil, 200)
	img := page["images"].([]any)[0].(map[string]any)
	if url, _ := img["url"].(string); url == "" || dst.public.status("GET", url) != 200 {
		t.Fatalf("rendition not served after import: %v", img)
	}

	// Once there's an owner, imports are closed.
	body, ct = multipartZip(t, "site.zip", export)
	if resp, _ := dst.owner.doWith("POST", "/api/setup/import", body, ct, token); resp.StatusCode != 409 {
		t.Fatalf("second import: %d", resp.StatusCode)
	}
}

func TestImportRefusesDamagedAndForeignArchives(t *testing.T) {
	src := newHarness(t)
	src.photographicProject("Checked", 1)
	export := src.exportZip()
	token := map[string]string{"X-Setup-Token": strings.Repeat("t", 24)}
	run := func(data []byte) *Operation {
		dst := newEmptyHarness(t)
		body, ct := multipartZip(t, "x.zip", data)
		if resp, out := dst.owner.doWith("POST", "/api/setup/import", body, ct, token); resp.StatusCode != 202 {
			t.Fatalf("import: %d %s", resp.StatusCode, out)
		}
		var status struct {
			Operation   *Operation `json:"operation"`
			OwnerExists bool       `json:"owner_exists"`
		}
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			_, out := dst.owner.doWith("GET", "/api/setup/import", nil, "", token)
			json.Unmarshal(out, &status)
			if status.Operation != nil && status.Operation.Status != "running" {
				break
			}
		}
		if status.OwnerExists {
			t.Fatal("a refused import left an owner")
		}
		if objects, _ := dst.srv.lib.Objects(); len(objects) != 0 {
			t.Fatal("a refused import left originals in the library")
		}
		return status.Operation
	}
	damaged := rewriteZip(t, export, func(name string, body []byte) ([]byte, bool) {
		if strings.HasPrefix(name, "objects/") {
			return []byte("tampered"), true
		}
		return body, true
	})
	if op := run(damaged); op.Status != "failed" || !strings.Contains(op.Error, "failed its checks") {
		t.Fatalf("damaged export: %+v", op)
	}
	foreign := rewriteZip(t, export, func(name string, body []byte) ([]byte, bool) { return body, name != "flowerpress.db" })
	if op := run(foreign); op.Status != "failed" || !strings.Contains(op.Error, "no flowerpress.db") {
		t.Fatalf("foreign archive: %+v", op)
	}
	escape := rewriteZip(t, export, func(name string, body []byte) ([]byte, bool) { return body, true })
	escape = appendEntry(t, escape, "../escape.txt", []byte("x"))
	if op := run(escape); op.Status != "failed" || !strings.Contains(op.Error, "unexpected entry") {
		t.Fatalf("path escape: %+v", op)
	}
}

func TestRestoreRehearsals(t *testing.T) {
	h := newHarness(t)
	_, shas, _ := h.photographicProject("Rehearsed", 2)
	h.owner.json("POST", "/api/operations/rehearsal", map[string]any{}, 422) // nothing to rehearse yet
	b := h.owner.json("POST", "/api/backups", map[string]any{}, 201)

	h.owner.json("POST", "/api/operations/rehearsal", map[string]any{}, 202)
	op := h.waitOperation("rehearsal")
	rep := op["result"].(map[string]any)
	if op["status"] != "ok" || rep["restorable"] != true || rep["summary"].(map[string]any)["owner"] != "dirac" || rep["objects"].(float64) != 2 {
		t.Fatalf("snapshot rehearsal %v", op)
	}
	h.owner.json("POST", "/api/operations/rehearsal", map[string]any{"backup": "flowerpress-nope"}, 404)

	// A damaged snapshot copy is caught. (Objects are hard links, so this
	// damages the library too: the point is that the rehearsal says so.)
	obj := filepath.Join(h.srv.cfg.DataDir, "backups", b["name"].(string), "objects", shas[0][:2], shas[0][2:])
	os.Chmod(obj, 0o600)
	os.WriteFile(obj, []byte("bit rot"), 0o600)
	h.owner.json("POST", "/api/operations/rehearsal", map[string]any{"backup": b["name"]}, 202)
	op = h.waitOperation("rehearsal")
	if op["status"] != "attention" || op["result"].(map[string]any)["restorable"] != false {
		t.Fatalf("damaged snapshot rehearsal %v", op)
	}

	// An export rehearsal unpacks and checks, then leaves nothing behind.
	h2 := newHarness(t)
	h2.photographicProject("Exported", 1)
	body, ct := multipartZip(t, "offsite.zip", h2.exportZip())
	if resp, data := h2.owner.do("POST", "/api/operations/rehearsal/export", body, ct); resp.StatusCode != 202 {
		t.Fatalf("export rehearsal: %d %s", resp.StatusCode, data)
	}
	op = h2.waitOperation("rehearsal")
	if op["status"] != "ok" || op["result"].(map[string]any)["kind"] != "export" || op["label"] != "offsite.zip" {
		t.Fatalf("export rehearsal %v", op)
	}
	left, _ := filepath.Glob(filepath.Join(h2.srv.cfg.DataDir, "tmp", "*"))
	if len(left) != 0 {
		t.Fatalf("rehearsal left files behind: %v", left)
	}
}

func zipNames(t *testing.T, data []byte) []any {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out []any
	for _, f := range zr.File {
		out = append(out, f.Name)
	}
	return out
}

func appendEntry(t *testing.T, data []byte, name string, body []byte) []byte {
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.CreateRaw(&f.FileHeader)
		rc, _ := f.OpenRaw()
		io.Copy(w, rc)
	}
	w, _ := zw.Create(name)
	w.Write(body)
	zw.Close()
	return out.Bytes()
}

func keys(list map[string]any) string {
	nodes, _ := list["nodes"].([]any)
	var out []string
	for _, n := range nodes {
		if k, ok := n.(map[string]any)["key"].(string); ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func mustMarshal(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}
