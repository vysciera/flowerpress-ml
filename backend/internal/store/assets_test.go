package store

import (
	"path/filepath"
	"testing"
)

func TestProjectAssetPublicIncludesWaveform(t *testing.T) {
	asset := ProjectAsset{ID: "track", Kind: AssetKindAudio, Format: "flac", OriginalName: "track.flac", Path: "assets/track.flac", MIMEType: "audio/flac", DisplayMode: AssetDisplayInline, PlaybackPath: "audio/track.mp3", WaveformPath: "audio/track-waveform.png"}
	public := asset.Public("project")
	if public.PlaybackURL == "" || public.WaveformURL == "" {
		t.Fatalf("expected playback and waveform URLs: %#v", public)
	}
}

func TestSiteSettingsDefaultTitle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if got := st.Settings().SiteTitle; got != "new origami." {
		t.Fatalf("default site title = %q", got)
	}
}
