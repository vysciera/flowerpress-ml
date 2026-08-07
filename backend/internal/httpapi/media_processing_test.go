package httpapi

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
)

func TestMagickAndContactSheetFontEnvironmentOverrides(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "magick")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	font := filepath.Join(dir, "Courier.ttf")
	if err := os.WriteFile(font, []byte("font"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IMAGEMAGICK_BIN", binary)
	t.Setenv("CONTACT_SHEET_FONT", font)
	if got := magickBinary(); got != binary {
		t.Fatalf("magickBinary() = %q, want %q", got, binary)
	}
	if got := contactSheetFont(binary); got != font {
		t.Fatalf("contactSheetFont() = %q, want %q", got, font)
	}
}

func TestInspectGIFPreservesAnimationMetadataAndCreatesPoster(t *testing.T) {
	dataDir := t.TempDir()
	relative := filepath.ToSlash(filepath.Join("projects", "animated.gif"))
	absolute := filepath.Join(dataDir, "uploads", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		t.Fatal(err)
	}
	palette := color.Palette{color.Transparent, color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 3, 2), palette)
	second := image.NewPaletted(image.Rect(0, 0, 3, 2), palette)
	first.SetColorIndex(0, 0, 1)
	second.SetColorIndex(2, 1, 2)
	file, err := os.Create(absolute)
	if err != nil {
		t.Fatal(err)
	}
	if err := gif.EncodeAll(file, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{4, 9}, LoopCount: 0, Config: image.Config{ColorModel: palette, Width: 3, Height: 2}}); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	server := &Server{config: Config{DataDir: dataDir}}
	animated, frames, duration, poster := server.inspectGIF(relative, absolute)
	if !animated || frames != 2 || duration != 130 {
		t.Fatalf("GIF metadata = animated %v frames %d duration %d", animated, frames, duration)
	}
	if poster == "" {
		t.Fatal("poster path is empty")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "uploads", filepath.FromSlash(poster))); err != nil {
		t.Fatalf("poster was not created: %v", err)
	}
}
