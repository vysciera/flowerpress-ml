package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/media"
	"neworigami/internal/store"
)

type harness struct {
	t      *testing.T
	srv    *Server
	http   *httptest.Server
	owner  *client
	public *client
}

type client struct {
	t   *testing.T
	h   *harness
	c   *http.Client
	jar *cookiejar.Jar
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := newEmptyHarness(t)
	h.owner.json("POST", "/api/setup", map[string]any{"username": "dirac", "password": "correct horse 42", "password_confirmation": "correct horse 42", "setup_token": strings.Repeat("t", 24)}, 201)
	return h
}

// newEmptyHarness is a server whose archive has no owner yet.
func newEmptyHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "flowerpress.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cookies, _ := auth.NewCookies(strings.Repeat("s", 32), false, time.Hour)
	srv := New(Config{DataDir: dir, BaseURL: "https://press.example.org", SetupToken: strings.Repeat("t", 24), Version: "test"},
		st, &media.Library{Root: dir}, media.Tools{}, cookies, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	h := &harness{t: t, srv: srv, http: ts}
	h.owner, h.public = h.client(), h.client()
	return h
}

func (h *harness) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: h.t, h: h, c: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, jar: jar}
}

func (c *client) csrf() string {
	u, _ := url.Parse(c.h.http.URL)
	for _, ck := range c.jar.Cookies(u) {
		if ck.Name == auth.CSRFName {
			return ck.Value
		}
	}
	resp, err := c.c.Get(c.h.http.URL + "/api/session")
	if err != nil {
		c.t.Fatal(err)
	}
	resp.Body.Close()
	return c.csrf()
}

func (c *client) do(method, path string, body io.Reader, contentType string) (*http.Response, []byte) {
	c.t.Helper()
	return c.doWith(method, path, body, contentType, nil)
}

func (c *client) doWith(method, path string, body io.Reader, contentType string, headers map[string]string) (*http.Response, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.h.http.URL+path, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != "GET" {
		req.Header.Set("X-CSRF-Token", c.csrf())
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

// json sends v and decodes the reply, failing unless the status is want.
func (c *client) json(method, path string, v any, want int) map[string]any {
	c.t.Helper()
	var body io.Reader
	if v != nil {
		raw, _ := json.Marshal(v)
		body = bytes.NewReader(raw)
	}
	resp, data := c.do(method, path, body, "application/json")
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s: %d (want %d): %s", method, path, resp.StatusCode, want, data)
	}
	out := map[string]any{}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

func (c *client) status(method, path string) int {
	c.t.Helper()
	resp, _ := c.do(method, path, nil, "")
	return resp.StatusCode
}

func testJPEG(t *testing.T, w, h int, shade uint8) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	img.Set(0, 0, color.RGBA{1, 2, 3, 255}) // distinct bytes per shade
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, nil)
	return buf.Bytes()
}

// upload sends files and returns the photograph nodes it made.
func (c *client) upload(t *testing.T, photographs bool, files ...[]byte) []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for i, f := range files {
		part, _ := mw.CreateFormFile("files", "photo-"+string(rune('a'+i))+".jpg")
		part.Write(f)
	}
	mw.Close()
	path := "/api/materials"
	if photographs {
		path += "?photograph=1"
	}
	resp, data := c.do("POST", path, &buf, mw.FormDataContentType())
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", resp.StatusCode, data)
	}
	var out struct {
		Uploads []map[string]any `json:"uploads"`
	}
	json.Unmarshal(data, &out)
	c.h.srv.RenderNow(context.Background())
	return out.Uploads
}

func id(m map[string]any, path ...string) string {
	var v any = m
	for _, p := range path {
		v = v.(map[string]any)[p]
	}
	return v.(string)
}

// photographicProject makes a published photographic project of n photos.
func (h *harness) photographicProject(title string, n int) (projectID string, shas []string, photoKeys []string) {
	var files [][]byte
	for i := 0; i < n; i++ {
		files = append(files, testJPEG(h.t, 120, 80, uint8(40+i*30+len(title)*7))) // distinct per project
	}
	ups := h.owner.upload(h.t, true, files...)
	var items []map[string]any
	for _, u := range ups {
		shas = append(shas, id(u, "material", "sha"))
		photoKeys = append(photoKeys, id(u, "photograph", "key"))
		items = append(items, map[string]any{"target": id(u, "photograph", "id")})
	}
	v := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "project", "form": "photographic", "title": title,
		"set_contents": true, "contents": items}, 201)
	projectID = id(v, "node", "id")
	h.owner.json("POST", "/api/nodes/"+projectID+"/publish", nil, 200)
	return
}

func TestSetupSessionAndCSRF(t *testing.T) {
	h := newHarness(t)
	s := h.public.json("GET", "/api/session", nil, 200)
	if s["authenticated"] != false || s["setup_required"] != false {
		t.Fatalf("session %v", s)
	}
	h.public.json("POST", "/api/setup", map[string]any{"username": "x", "password": "correct horse 42", "password_confirmation": "correct horse 42", "setup_token": strings.Repeat("t", 24)}, 409)
	if h.public.status("GET", "/api/nodes") != 401 {
		t.Fatal("owner API open to the public")
	}
	// A request without the CSRF header is refused even with a session.
	req, _ := http.NewRequest("POST", h.http.URL+"/api/nodes", strings.NewReader(`{"kind":"project"}`))
	resp, _ := h.owner.c.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("missing CSRF: %d", resp.StatusCode)
	}
	h.public.json("POST", "/api/login", map[string]any{"username": "dirac", "password": "wrong password!!"}, 401)
	h.public.json("POST", "/api/login", map[string]any{"username": "Dirac", "password": "correct horse 42"}, 200)
	if h.public.status("GET", "/api/nodes") != 200 {
		t.Fatal("login did not start a session")
	}
	// Changing the password signs other browsers out.
	h.owner.json("PUT", "/api/account", map[string]any{"current_password": "correct horse 42", "new_password": "another horse 43"}, 200)
	if h.public.status("GET", "/api/nodes") != 401 {
		t.Fatal("old session survived a password change")
	}
	if h.owner.status("GET", "/api/nodes") != 200 {
		t.Fatal("the browser that changed the password was signed out")
	}
}

func TestWitnessSeesOnlyPublishedAndBytesFollow(t *testing.T) {
	h := newHarness(t)
	pid, shas, keys := h.photographicProject("Swans", 2)
	page := h.public.json("GET", "/api/w/nodes/swans", nil, 200)
	images := page["images"].([]any)
	if len(images) != 2 {
		t.Fatalf("images %v", page)
	}
	first := images[0].(map[string]any)
	if first["url"] == "" || first["full_url"] == "" || first["id"] != keys[0] {
		t.Fatalf("image %v", first)
	}
	// Renditions flow; the original never does for images.
	if h.public.status("GET", "/m/"+shas[0]+"/full") != 200 || h.public.status("GET", "/m/"+shas[0]+"/w640") != 200 {
		t.Fatal("renditions not served")
	}
	if h.public.status("GET", "/m/"+shas[0]+"/original") != 404 {
		t.Fatal("image original reached the Witness")
	}
	if h.owner.status("GET", "/m/"+shas[0]+"/original") != 200 {
		t.Fatal("owner can't fetch the original")
	}
	resp, _ := h.public.do("GET", "/m/"+shas[0]+"/full", nil, "")
	if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("public rendition not cacheable: %q", resp.Header.Get("Cache-Control"))
	}
	// Range requests work.
	req, _ := http.NewRequest("GET", h.http.URL+"/m/"+shas[0]+"/full", nil)
	req.Header.Set("Range", "bytes=0-9")
	r2, _ := http.DefaultClient.Do(req)
	if r2.StatusCode != 206 {
		t.Fatalf("range: %d", r2.StatusCode)
	}
	// Unpublishing hides the page, its listing and its bytes.
	h.owner.json("POST", "/api/nodes/"+pid+"/unpublish", nil, 200)
	if h.public.status("GET", "/api/w/nodes/swans") != 404 || h.public.status("GET", "/m/"+shas[0]+"/full") != 404 {
		t.Fatal("unpublished project still reachable")
	}
	list := h.public.json("GET", "/api/w/nodes?kind=project", nil, 200)
	if len(list["nodes"].([]any)) != 0 {
		t.Fatal("unpublished project listed")
	}
	// v81's static uploads route is gone.
	if h.public.status("GET", "/uploads/") != 404 {
		t.Fatal("/uploads/ answers")
	}
}

func TestPublishedVersionIsLocked(t *testing.T) {
	h := newHarness(t)
	v := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "title": "Essay", "body": "first words"}, 201)
	aid := id(v, "node", "id")
	h.owner.json("POST", "/api/nodes/"+aid+"/publish", nil, 200)
	v = h.owner.json("PUT", "/api/nodes/"+aid, map[string]any{"body": "second thoughts"}, 200)
	if v["node"].(map[string]any)["working_changes"] != true {
		t.Fatal("working changes not flagged")
	}
	page := h.public.json("GET", "/api/w/nodes/essay", nil, 200)
	if page["body"] != "first words" {
		t.Fatalf("witness saw the working copy: %v", page["body"])
	}
	preview := h.owner.json("GET", "/api/nodes/"+aid+"/preview", nil, 200)
	if preview["body"] != "second thoughts" {
		t.Fatal("preview shows the published copy")
	}
	// Stale edits are refused.
	rev := v["node"].(map[string]any)["revision"].(float64)
	h.owner.json("PUT", "/api/nodes/"+aid, map[string]any{"body": "x", "revision": rev - 1}, 409)
}

func TestVisibilityPasswordAndReview(t *testing.T) {
	h := newHarness(t)
	_, shas, _ := h.photographicProject("Hidden", 1)
	pid := id(h.owner.json("GET", "/api/nodes/hidden", nil, 200), "node", "id")

	// Unlisted: opens by URL, never listed.
	h.owner.json("PUT", "/api/nodes/"+pid, map[string]any{"visibility": "unlisted"}, 200)
	if h.public.status("GET", "/api/w/nodes/hidden") != 200 {
		t.Fatal("unlisted page should open by URL")
	}
	if n := len(h.public.json("GET", "/api/w/nodes", nil, 200)["nodes"].([]any)); n != 0 {
		t.Fatal("unlisted page listed")
	}

	// Password: a lock screen with no images until unlocked; bytes follow.
	h.owner.json("PUT", "/api/nodes/"+pid, map[string]any{"visibility": "public", "password": "letmein", "password_hint": "the usual"}, 200)
	page := h.public.json("GET", "/api/w/nodes/hidden", nil, 200)
	if page["locked"] != true || page["images"] != nil || page["password_hint"] != "the usual" {
		t.Fatalf("lock screen %v", page)
	}
	if h.public.status("GET", "/m/"+shas[0]+"/full") != 404 {
		t.Fatal("protected bytes reachable before unlocking")
	}
	h.public.json("POST", "/api/w/nodes/hidden/unlock", map[string]any{"password": "nope"}, 403)
	h.public.json("POST", "/api/w/nodes/hidden/unlock", map[string]any{"password": "letmein"}, 200)
	page = h.public.json("GET", "/api/w/nodes/hidden", nil, 200)
	if page["locked"] == true || len(page["images"].([]any)) != 1 {
		t.Fatalf("unlocked page %v", page)
	}
	resp, _ := h.public.do("GET", "/m/"+shas[0]+"/full", nil, "")
	if resp.StatusCode != 200 || strings.Contains(resp.Header.Get("Cache-Control"), "public") {
		t.Fatalf("protected bytes: %d %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}

	// Private + review link: the token opens the working copy, nothing else.
	h.owner.json("PUT", "/api/nodes/"+pid, map[string]any{"visibility": "private", "password": "", "title": "Hidden (draft title)"}, 200)
	stranger := h.client()
	if stranger.status("GET", "/api/w/nodes/hidden") != 404 {
		t.Fatal("private page visible")
	}
	link := h.owner.json("POST", "/api/nodes/"+pid+"/review-links", map[string]any{"label": "for k", "days": 3}, 201)
	token := link["token"].(string)
	page = stranger.json("GET", "/api/w/nodes/hidden?review="+token, nil, 200)
	if page["title"] != "Hidden (draft title)" || page["review"] != true {
		t.Fatalf("review shows %v", page["title"])
	}
	if stranger.status("GET", "/m/"+shas[0]+"/full?review="+token) != 200 {
		t.Fatal("review token doesn't open the bytes")
	}
	if stranger.status("GET", "/m/"+shas[0]+"/full") != 404 {
		t.Fatal("bytes open without the token")
	}
	lid := int(link["review_link"].(map[string]any)["id"].(float64))
	h.owner.json("DELETE", "/api/nodes/"+pid+"/review-links/"+itoa(lid), nil, 204)
	if stranger.status("GET", "/api/w/nodes/hidden?review="+token) != 404 {
		t.Fatal("revoked token still opens the page")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestEdgesPlaceholdersBacklinksAndHouse(t *testing.T) {
	h := newHarness(t)
	mk := func(title, body string) string {
		v := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "article", "title": title, "body": body}, 201)
		return id(v, "node", "id")
	}
	a := mk("Alpha", "see [[article:beta]] and [[article:secret]]")
	b := mk("Beta", "plain")
	secret := mk("Secret", "private thoughts")
	h.owner.json("POST", "/api/edges", map[string]any{"source": a, "target": b, "kind": "relates", "label": "echoes"}, 201)
	h.owner.json("POST", "/api/edges", map[string]any{"source": a, "target": secret, "kind": "precedes", "label": "before"}, 201)
	h.owner.json("POST", "/api/edges", map[string]any{"source": b, "target": a, "kind": "derives", "visibility": "private"}, 201)
	for _, n := range []string{a, b} {
		h.owner.json("POST", "/api/nodes/"+n+"/publish", nil, 200)
	}
	page := h.public.json("GET", "/api/w/nodes/alpha", nil, 200)
	rels := page["relations"].([]any)
	if len(rels) != 2 {
		t.Fatalf("relations %v", rels)
	}
	var placeholder map[string]any
	for _, r := range rels {
		node := r.(map[string]any)["node"].(map[string]any)
		if node["hidden"] == true {
			placeholder = node
		}
	}
	if placeholder == nil || len(placeholder) != 1 {
		t.Fatalf("the placeholder must reveal only that something is there: %v", placeholder)
	}
	refs := page["references"].(map[string]any)
	if refs["beta"].(map[string]any)["url"] != "/articles/beta" || refs["secret"].(map[string]any)["hidden"] != true {
		t.Fatalf("references %v", refs)
	}
	beta := h.public.json("GET", "/api/w/nodes/beta", nil, 200)
	if bl := beta["backlinks"].([]any); len(bl) != 1 || bl[0].(map[string]any)["key"] != "alpha" {
		t.Fatalf("backlinks %v", beta["backlinks"])
	}
	house := h.public.json("GET", "/api/w/house", nil, 200)
	if len(house["nodes"].([]any)) != 2 {
		t.Fatalf("house nodes %v", house["nodes"])
	}
	// Only the public edge between visible nodes is drawn (the derives edge is private).
	edges := house["edges"].([]any)
	if len(edges) != 1 || edges[0].(map[string]any)["label"] != "echoes" {
		t.Fatalf("house edges %v", edges)
	}
}

func TestArtifactFilesAndAudio(t *testing.T) {
	h := newHarness(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "notes.txt")
	part.Write([]byte("field notes\n"))
	mw.Close()
	resp, data := h.owner.do("POST", "/api/materials", &buf, mw.FormDataContentType())
	if resp.StatusCode != 201 {
		t.Fatalf("%d %s", resp.StatusCode, data)
	}
	var up struct {
		Uploads []struct {
			Material struct{ SHA string }
		}
	}
	json.Unmarshal(data, &up)
	sha := up.Uploads[0].Material.SHA
	v := h.owner.json("POST", "/api/nodes", map[string]any{"kind": "artifact", "form": "file", "title": "Notes",
		"set_links": true, "links": []map[string]any{{"role": "file", "sha": sha}}}, 201)
	art := id(v, "node", "id")
	if h.public.status("GET", "/m/"+sha+"/original") != 404 {
		t.Fatal("draft file reachable")
	}
	h.owner.json("POST", "/api/nodes/"+art+"/publish", nil, 200)
	page := h.public.json("GET", "/api/w/nodes/notes", nil, 200)
	asset := page["assets"].([]any)[0].(map[string]any)
	if asset["display"] != "text" || asset["url"] != "/m/"+sha+"/original" {
		t.Fatalf("asset %v", asset)
	}
	if h.public.status("GET", "/m/"+sha+"/original") != 200 {
		t.Fatal("published file not served")
	}
	// Deleting media a published version still shows is refused.
	// The working copy may drop its file (minimums apply when publishing),
	// but the published version keeps showing it, so it can't be deleted.
	h.owner.json("PUT", "/api/nodes/"+art+"/links", []any{}, 200)
	h.owner.json("POST", "/api/nodes/"+art+"/publish", nil, 422)
	h.owner.json("DELETE", "/api/materials/"+sha, nil, 422)
	if h.public.status("GET", "/m/"+sha+"/original") != 200 {
		t.Fatal("the published version lost its file")
	}
}

func TestHealthBackupAndGC(t *testing.T) {
	h := newHarness(t)
	h.photographicProject("Kept", 1)
	stray := h.owner.upload(t, false, testJPEG(t, 50, 50, 200))
	if h.public.status("GET", "/readyz") != 200 {
		t.Fatal("not ready")
	}
	health := h.owner.json("GET", "/api/health/archive", nil, 200)
	if health["database"] != "ok" || len(health["unused_materials"].([]any)) != 1 {
		t.Fatalf("health %v", health)
	}
	b := h.owner.json("POST", "/api/backups", nil, 201)
	if b["objects"].(float64) != 2 {
		t.Fatalf("backup %v", b)
	}
	gc := h.owner.json("POST", "/api/health/gc", nil, 200)
	if gc["removed"].(float64) != 1 {
		t.Fatalf("gc %v", gc)
	}
	if h.owner.status("GET", "/api/materials/"+id(stray[0], "material", "sha")) != 404 {
		t.Fatal("unused material survived gc")
	}
	h.srv.Drain()
	if h.public.status("GET", "/readyz") != 503 {
		t.Fatal("ready while draining")
	}
}
