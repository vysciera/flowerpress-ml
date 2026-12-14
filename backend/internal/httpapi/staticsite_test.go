package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestStaticSiteExport(t *testing.T) {
	h := newHarness(t)
	_, shas, keys := h.photographicProject("Open Field", 2)
	_, lockedShas, _ := h.photographicProject("Locked Room", 1)
	lockedID := id(h.owner.json("GET", "/api/nodes/locked-room", nil, 200), "node", "id")
	h.owner.json("PUT", "/api/nodes/"+lockedID, map[string]any{"password": "letmein"}, 200)
	_, privateShas, _ := h.photographicProject("Private Room", 1)
	privateID := id(h.owner.json("GET", "/api/nodes/private-room", nil, 200), "node", "id")
	h.owner.json("PUT", "/api/nodes/"+privateID, map[string]any{"visibility": "private"}, 200)
	h.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "form": "paged", "title": "Draft Only", "body": "unpublished"}, 201)
	art := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "form": "paged", "title": "Notes",
		"body":         "# Notes\n\nSee [[project:open-field]], [[article:draft-only]] and [[project:locked-room]].\n\n::: image " + keys[0] + "\n",
		"set_contents": true, "contents": []map[string]any{{"target": id(h.owner.json("GET", "/api/nodes/"+keys[0], nil, 200), "node", "id")}}}, 201)
	h.owner.json("POST", "/api/nodes/"+id(art, "node", "id")+"/publish", nil, 200)

	if h.public.status("GET", "/api/export/static") != 401 {
		t.Fatal("static export open to the public")
	}
	resp, data := h.owner.do("GET", "/api/export/static", nil, "")
	if resp.StatusCode != 200 || !strings.HasSuffix(resp.Header.Get("Content-Disposition"), `.zip"`) {
		t.Fatalf("static export: %d %s", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		files[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	page := func(name string) string {
		t.Helper()
		b, ok := files[name]
		if !ok {
			t.Fatalf("no %s in the export; have %v", name, names(files))
		}
		return string(b)
	}

	index := page("index.html")
	for _, want := range []string{`href="projects/open-field.html"`, "Open Field", "Notes", "Locked Room", "password protected"} {
		if !strings.Contains(index, want) {
			t.Errorf("index lacks %q", want)
		}
	}
	for _, absent := range []string{"Draft Only", "Private Room", "projects/locked-room.html"} {
		if strings.Contains(index, absent) {
			t.Errorf("index shows %q", absent)
		}
	}
	for _, absent := range []string{"projects/locked-room.html", "projects/private-room.html", "articles/draft-only.html"} {
		if _, ok := files[absent]; ok {
			t.Errorf("%s exported", absent)
		}
	}

	project := page("projects/open-field.html")
	if !regexp.MustCompile(`<img src="\.\./media/[0-9a-f]{16}-w1280\.jpg"`).MatchString(project) || !strings.Contains(project, `href="../style.css"`) {
		t.Errorf("project page images or styles: %s", project)
	}
	notes := page("articles/notes.html")
	if !strings.Contains(notes, `<a href="../projects/open-field.html">`) || !strings.Contains(notes, `id="image-`+keys[0]+`"`) {
		t.Errorf("article links or inline image: %s", notes)
	}
	if regexp.MustCompile(`href="[^"]*(draft-only|locked-room)`).MatchString(notes) {
		t.Error("article links to something outside the export")
	}

	// Renditions only: no originals, nothing of the locked or private projects.
	for name := range files {
		if strings.Contains(name, "original") {
			t.Errorf("an original was exported: %s", name)
		}
		for _, sha := range append(lockedShas, privateShas...) {
			if strings.Contains(name, sha[:16]) {
				t.Errorf("media of a hidden project exported: %s", name)
			}
		}
	}
	if !hasPrefix(files, "media/"+shas[0][:16]) {
		t.Error("the open project's media missing")
	}
	// Every link is relative, and every checksum matches.
	for name, body := range files {
		if strings.HasSuffix(name, ".html") && regexp.MustCompile(`(href|src)="/`).Match(body) {
			t.Errorf("%s has a site-absolute link", name)
		}
	}
	var manifest StaticReport
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Locked) != 1 || manifest.Locked[0] != "locked-room" {
		t.Errorf("manifest locked %v", manifest.Locked)
	}
	for name, sum := range manifest.Files {
		got := sha256.Sum256(files[name])
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("checksum of %s", name)
		}
	}
}

func names(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func hasPrefix(m map[string][]byte, prefix string) bool {
	for k := range m {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func TestStaticNavFollowsContent(t *testing.T) {
	h := newHarness(t)
	h.photographicProject("Only Projects", 1)
	resp, data := h.owner.do("GET", "/api/export/static", nil, "")
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	for _, f := range zr.File {
		if f.Name != "index.html" {
			continue
		}
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		if !strings.Contains(string(body), `#projects">projects`) || strings.Contains(string(body), `#exhibitions">`) || strings.Contains(string(body), `#articles">`) {
			t.Fatalf("nav: %s", body)
		}
		return
	}
	t.Fatal("no index")
}
