package httpapi

import (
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
