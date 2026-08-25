package httpapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"neworigami/internal/store"
)

func TestParseContactSheetOptions(t *testing.T) {
	req := httptest.NewRequest("GET", "/?preset=archive&format=pdf&page=a3&orientation=portrait&columns=3&fit=crop&labels=number,title,filename,dimensions&background=black&spacing=generous&images=a,b", nil)
	options := parseContactSheetOptions(req)
	applyContactSheetPreset(&options)
	if options.Preset != "archive" || options.Format != "pdf" || options.Page != "a3" || options.Orientation != "portrait" {
		t.Fatalf("unexpected options: %#v", options)
	}
	if options.Columns != 3 || options.Fit != "crop" || options.Background != "black" || options.Spacing != "generous" {
		t.Fatalf("unexpected layout options: %#v", options)
	}
	if !options.Labels["number"] || !options.Labels["title"] || !options.Labels["filename"] || !options.Labels["dimensions"] {
		t.Fatalf("expected labels to be enabled: %#v", options.Labels)
	}
	if !options.ImageIDs["a"] || !options.ImageIDs["b"] {
		t.Fatalf("expected selected image ids: %#v", options.ImageIDs)
	}
}

func TestParseContactSheetExtendedOptions(t *testing.T) {
	req := httptest.NewRequest("GET", "/?title=proof&subtitle=notes&page_numbers=1&margin=wide&annotation_lines=3&images=b,a", nil)
	options := parseContactSheetOptions(req)
	if options.Title != "proof" || options.Subtitle != "notes" || !options.PageNumbers || options.Margin != "wide" || options.AnnotationLines != 3 {
		t.Fatalf("unexpected extended options: %#v", options)
	}
	if len(options.ImageOrder) != 2 || options.ImageOrder[0] != "b" || options.ImageOrder[1] != "a" {
		t.Fatalf("image order = %#v", options.ImageOrder)
	}
}

func TestContactSheetPagePixelsRespectOrientation(t *testing.T) {
	portraitWidth, portraitHeight := contactSheetPagePixels("letter", "portrait")
	if portraitWidth >= portraitHeight {
		t.Fatalf("portrait page = %dx%d", portraitWidth, portraitHeight)
	}
	landscapeWidth, landscapeHeight := contactSheetPagePixels("letter", "landscape")
	if landscapeWidth <= landscapeHeight {
		t.Fatalf("landscape page = %dx%d", landscapeWidth, landscapeHeight)
	}
	if portraitWidth != landscapeHeight || portraitHeight != landscapeWidth {
		t.Fatalf("orientation dimensions do not transpose: portrait=%dx%d landscape=%dx%d", portraitWidth, portraitHeight, landscapeWidth, landscapeHeight)
	}
}

func TestContactSheetLabelDefaultsTitleAndReadsDimensions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.jpg")
	writeContactSheetTestImage(t, path, 37, 19, color.RGBA{R: 120, G: 90, B: 40, A: 255})
	label := contactSheetLabel(store.ProjectImage{Path: "source.jpg"}, 0, contactSheetOptions{Preset: "archive", Labels: map[string]bool{"number": true, "title": true, "dimensions": true}}, path)
	for _, expected := range []string{"01", "untitled", "37 × 19"} {
		if !strings.Contains(label, expected) {
			t.Fatalf("label %q does not contain %q", label, expected)
		}
	}
}

func TestRenderContactSheet(t *testing.T) {
	t.Setenv("CONTACT_SHEET_FONT", "Definitely-Not-A-Usable-Font")
	binary := magickBinary()
	if binary == "" {
		t.Skip("ImageMagick unavailable")
	}
	dataDir := t.TempDir()
	uploads := filepath.Join(dataDir, "uploads", "projects")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		t.Fatal(err)
	}
	writeContactSheetTestImage(t, filepath.Join(uploads, "one.jpg"), 180, 120, color.RGBA{R: 180, G: 70, B: 60, A: 255})
	writeContactSheetTestImage(t, filepath.Join(uploads, "two.jpg"), 120, 180, color.RGBA{R: 50, G: 100, B: 170, A: 255})

	s := &Server{config: Config{DataDir: dataDir}}
	project := store.Project{Title: "contact proof", Type: store.ProjectTypePhotographic}
	images := []store.ProjectImage{
		{ID: "one", Path: "projects/one.jpg", Title: "one", Date: "2026", Width: 180, Height: 120},
		{ID: "two", Path: "projects/two.jpg", Width: 120, Height: 180},
	}
	options := contactSheetOptions{Preset: "sequence", Format: "jpg", Columns: 2, Fit: "contain", Labels: map[string]bool{"number": true, "title": true, "date": true}, Background: "white", Spacing: "standard"}
	output, width, height, err := s.renderContactSheet(binary, project, images, options)
	if err != nil {
		t.Fatalf("render contact sheet: %v", err)
	}
	defer os.Remove(output)
	if width <= 0 || height <= 0 {
		t.Fatalf("invalid output dimensions %dx%d", width, height)
	}
	if width >= height {
		t.Fatalf("default portrait output dimensions = %dx%d", width, height)
	}
	file, err := os.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := jpeg.Decode(file); err != nil {
		t.Fatalf("output is not a readable JPEG: %v", err)
	}
}

func TestContactSheetInlinePreviewDisposition(t *testing.T) {
	if magickBinary() == "" {
		t.Skip("ImageMagick unavailable")
	}
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]string{{"title": "first"}, {"title": "second"}})
	body, kind := multipartBody(t, map[string][]string{
		"title": {"Preview Collection"}, "description": {"Preview."}, "text": {"Body."},
		"type": {"Photographic"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_image_metadata": {string(metadata)},
	}, []multipartTestFile{
		{Field: "images", Filename: "one.jpg", Contents: contactSheetJPEGBytes(t, 80, 60, color.RGBA{R: 120, G: 80, B: 50, A: 255})},
		{Field: "images", Filename: "two.jpg", Contents: contactSheetJPEGBytes(t, 60, 80, color.RGBA{R: 40, G: 100, B: 140, A: 255})},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		res.Body.Close()
		t.Fatalf("create collection = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/projects/preview-collection/contact-sheet?format=jpg&disposition=inline")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("preview = %d: %s", res.StatusCode, payload)
	}
	if got := res.Header.Get("Content-Disposition"); !strings.HasPrefix(got, "inline;") {
		t.Fatalf("Content-Disposition = %q", got)
	}
	if got := res.Header.Get("Content-Type"); !strings.HasPrefix(got, "image/jpeg") {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := res.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func contactSheetJPEGBytes(t *testing.T, width, height int, fill color.RGBA) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, fill)
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, canvas, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func writeContactSheetTestImage(t *testing.T, path string, width, height int, fill color.RGBA) {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetRGBA(x, y, fill)
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, canvas, &jpeg.Options{Quality: 90}); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
