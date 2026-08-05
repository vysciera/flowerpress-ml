package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestListeningPublicationPersistenceAndVisibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "listening.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.SaveLastFMUsername("archive-listener")
	if err != nil || settings.Username != "archive-listener" {
		t.Fatalf("settings = %#v, err = %v", settings, err)
	}
	playedAt := time.Unix(1770000000, 0).UTC()
	published, err := st.PublishListening(ListeningTrack{
		TrackName: "The Rip", Artist: "Portishead", Album: "Third",
		LastFMURL: "https://www.last.fm/music/Portishead/_/The+Rip", PlayedAt: playedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if published.ID != 1 || published.TrackName != "The Rip" {
		t.Fatalf("published = %#v", published)
	}
	public, ok := st.PublicListening()
	if !ok || public.TrackName != "The Rip" || public.Source != "last.fm" {
		t.Fatalf("public = %#v, ok = %v", public, ok)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	state := st.ListeningState()
	if state.Published == nil || !state.Visible || len(state.History) != 1 || state.Settings.Username != "archive-listener" {
		t.Fatalf("reopened state = %#v", state)
	}
	if _, err := st.SetListeningVisibility(false); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.PublicListening(); ok {
		t.Fatal("hidden publication remained public")
	}
	if _, err := st.RepublishListening(state.History[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(st.ListeningState().History) != 2 {
		t.Fatal("republish did not append history")
	}
	if err := st.ClearPublishedListening(); err != nil {
		t.Fatal(err)
	}
	state = st.ListeningState()
	if state.Published != nil || state.Visible || len(state.History) != 2 {
		t.Fatalf("cleared state = %#v", state)
	}
}

func TestTransmissionMOTDModeAndExpandedLaboratoryPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transmission.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	motd, err := st.AddMOTD("a small sign of life")
	if err != nil || !motd.Enabled {
		t.Fatalf("MOTD = %#v, err = %v", motd, err)
	}
	lab := DefaultScrollLaboratorySettings()
	lab.Preset = "custom"
	lab.Motion = "bidirectional"
	lab.Speed = "custom"
	lab.ScrollSeconds = 73
	lab.Fields = []string{"artist", "title"}
	lab.RotationStrategy = "sequence"
	lab.ShowMOTDAlone = true
	lab.HoverEffect = "invert"
	lab.RuleInset = 6
	if _, err := st.SaveScrollLaboratory(lab); err != nil {
		t.Fatal(err)
	}
	state, err := st.SetTransmissionMode("motd")
	if err != nil || state.Mode != "motd" || !state.Visible {
		t.Fatalf("MOTD mode = %#v, err = %v", state, err)
	}
	public, ok := st.PublicTransmission()
	if !ok || len(public.Tracks) != 0 || len(public.MOTDs) != 1 || public.MOTDs[0] != "a small sign of life" {
		t.Fatalf("public MOTD transmission = %#v, ok = %v", public, ok)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	state = st.ListeningState()
	if state.Laboratory.Motion != "bidirectional" || state.Laboratory.ScrollSeconds != 73 || len(state.Laboratory.Fields) != 2 || state.Laboratory.Fields[0] != "artist" || state.Mode != "motd" {
		t.Fatalf("reopened transmission state = %#v", state)
	}
}
