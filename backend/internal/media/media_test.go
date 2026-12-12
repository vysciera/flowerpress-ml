package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
)

// jpegWithExif builds a w×h JPEG with an APP1 EXIF block carrying the
// orientation and a camera model.
func jpegWithExif(t *testing.T, w, h, orientation int, model string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255}) // left half red
			} else {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	// TIFF, little endian: IFD0 with Model (ASCII, offset) and Orientation (SHORT).
	var tiff bytes.Buffer
	le := binary.LittleEndian
	tiff.WriteString("II")
	binary.Write(&tiff, le, uint16(42))
	binary.Write(&tiff, le, uint32(8))
	binary.Write(&tiff, le, uint16(2))
	modelBytes := append([]byte(model), 0)
	modelOffset := uint32(8 + 2 + 2*12 + 4)
	binary.Write(&tiff, le, uint16(0x0110))
	binary.Write(&tiff, le, uint16(2))
	binary.Write(&tiff, le, uint32(len(modelBytes)))
	binary.Write(&tiff, le, modelOffset)
	binary.Write(&tiff, le, uint16(0x0112))
	binary.Write(&tiff, le, uint16(3))
	binary.Write(&tiff, le, uint32(1))
	binary.Write(&tiff, le, uint16(orientation))
	binary.Write(&tiff, le, uint16(0))
	binary.Write(&tiff, le, uint32(0))
	tiff.Write(modelBytes)
	app1 := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write([]byte{0xff, 0xd8, 0xff, 0xe1})
	binary.Write(&out, binary.BigEndian, uint16(len(app1)+2))
	out.Write(app1)
	out.Write(plain.Bytes()[2:])
	return out.Bytes()
}

func TestSniff(t *testing.T) {
	cases := map[string]string{
		"\xff\xd8\xff\xe0rest":         "image/jpeg",
		"\x89PNG\r\n\x1a\nxxxx":        "image/png",
		"GIF89a....":                   "image/gif",
		"RIFF\x00\x00\x00\x00WEBPVP8 ": "image/webp",
		"RIFF\x00\x00\x00\x00WAVEfmt ": "audio/wav",
		"fLaC\x00":                     "audio/flac",
		"ID3\x04\x00":                  "audio/mpeg",
		"%PDF-1.7":                     "application/pdf",
		"PK\x03\x04" + strings.Repeat("\x00", 26) + "mimetypeapplication/vnd.oasis.opendocument.text": "application/vnd.oasis.opendocument.text",
		"PK\x03\x04plainzip": "application/zip",
		"<html>":             "",
		"MZ\x90\x00":         "",
	}
	for head, want := range cases {
		if got, _ := Sniff([]byte(head), "x.bin"); got != want {
			t.Errorf("%q: got %q want %q", head[:min(8, len(head))], got, want)
		}
	}
	if got, _ := Sniff([]byte("hello\nworld"), "notes.txt"); !strings.HasPrefix(got, "text/plain") {
		t.Error("text by name")
	}
	if got, _ := Sniff([]byte("hello"), "notes.exe"); got != "" {
		t.Error("text without .txt accepted")
	}
}

func TestPutDedupesAndRefuses(t *testing.T) {
	lib := &Library{Root: t.TempDir()}
	data := jpegWithExif(t, 40, 20, 1, "X")
	a, err := lib.Put(bytes.NewReader(data), 1<<20, "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	b, err := lib.Put(bytes.NewReader(data), 1<<20, "b.jpg")
	if err != nil || b.SHA != a.SHA || !lib.Has(a.SHA) {
		t.Fatal(b, err)
	}
	if _, err := lib.Put(bytes.NewReader(data), 100, "a.jpg"); err != ErrTooLarge {
		t.Fatalf("limit: %v", err)
	}
	if _, err := lib.Put(strings.NewReader("#!/bin/sh\nrm -rf /"), 1<<20, "x.sh"); err != ErrUnsupported {
		t.Fatalf("script accepted: %v", err)
	}
	objects, _ := lib.Objects()
	if len(objects) != 1 {
		t.Fatalf("objects %v", objects)
	}
	if err := lib.Remove(a.SHA); err != nil || lib.Has(a.SHA) {
		t.Fatal(err)
	}
}

func TestInspectAndRenderRespectOrientation(t *testing.T) {
	lib := &Library{Root: t.TempDir()}
	// Stored 400×200 (landscape), orientation 6: displayed 200×400 (portrait).
	data := jpegWithExif(t, 400, 200, 6, "Leica M6")
	st, err := lib.Put(bytes.NewReader(data), 1<<20, "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	facts := Inspect(lib.objectPath(st.SHA), st.MIME)
	if facts.Width != 200 || facts.Height != 400 || facts.Orientation != 6 || facts.EXIF["camera"] != "Leica M6" {
		t.Fatalf("facts %+v", facts)
	}
	results, err := lib.Render(context.Background(), Tools{}, st.SHA, st.MIME, facts.Orientation, 0)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Result{}
	for _, r := range results {
		byName[r.Name] = r
	}
	full := byName["full"]
	if full.Width != 200 || full.Height != 400 || full.Status != "ready" {
		t.Fatalf("full %+v", full)
	}
	// Never upscaled: every sized rendition is at most the original width.
	if byName["w640"].Width != 200 {
		t.Fatalf("w640 %+v", byName["w640"])
	}
	raw, _ := os.ReadFile(lib.RenditionPath(st.SHA, "full", full.Ext))
	if bytes.Contains(raw, []byte("Exif")) || bytes.Contains(raw, []byte("Leica")) {
		t.Fatal("the full rendition kept EXIF")
	}
	img, _ := jpeg.Decode(bytes.NewReader(raw))
	// Rotated 90° clockwise: the stored left (red) half is now on top.
	r, _, b, _ := img.At(100, 20).RGBA()
	if r < b {
		t.Fatal("orientation not applied")
	}
}

func TestResampleAveragesAndKeepsAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			if x%2 == 0 {
				src.Set(x, y, color.NRGBA{255, 255, 255, 255})
			} else {
				src.Set(x, y, color.NRGBA{0, 0, 0, 0}) // transparent
			}
		}
	}
	out := Resample(src, 2, 1).(*image.NRGBA)
	p := out.NRGBAAt(0, 0)
	if p.A < 120 || p.A > 135 || p.R != 255 {
		t.Fatalf("got %+v; want white at half alpha (transparent pixels must not darken)", p)
	}
	var buf bytes.Buffer
	png.Encode(&buf, out)
	lib := &Library{Root: t.TempDir()}
	st, _ := lib.Put(&buf, 1<<20, "a.png")
	results, _ := lib.Render(context.Background(), Tools{}, st.SHA, st.MIME, 1, 0)
	if results[0].MIME != "image/png" {
		t.Fatal("transparent image rendered as JPEG")
	}
}

func TestAnimatedGIF(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	anim := &gif.GIF{}
	for i := 0; i < 3; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 10, 10), pal)
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, 20)
	}
	var buf bytes.Buffer
	gif.EncodeAll(&buf, anim)
	lib := &Library{Root: t.TempDir()}
	st, _ := lib.Put(&buf, 1<<20, "a.gif")
	facts := Inspect(lib.objectPath(st.SHA), st.MIME)
	if facts.Frames != 3 || facts.DurationMS != 600 {
		t.Fatalf("facts %+v", facts)
	}
	results, err := lib.Render(context.Background(), Tools{}, st.SHA, st.MIME, 1, facts.Frames)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, r := range results {
		names[r.Name] = r.MIME
	}
	if names["full"] != "image/gif" || names["poster"] == "" {
		t.Fatalf("animated renditions %v", names)
	}
}

func TestUnsupportedWithoutTools(t *testing.T) {
	lib := &Library{Root: t.TempDir()}
	webp := []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00\x30\x01\x00\x9d\x01\x2a\x10\x00\x08\x00")
	st, err := lib.Put(bytes.NewReader(webp), 1<<20, "a.webp")
	if err != nil {
		t.Fatal(err)
	}
	if f := Inspect(lib.objectPath(st.SHA), st.MIME); f.Width != 16 || f.Height != 8 {
		t.Fatalf("webp size %+v", f)
	}
	results, _ := lib.Render(context.Background(), Tools{}, st.SHA, st.MIME, 1, 0)
	for _, r := range results {
		if r.Status != "unsupported" {
			t.Fatalf("%+v", r)
		}
	}
}
