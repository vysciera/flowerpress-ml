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

func TestProjectIndexLayoutDefaultsAndPersists(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if got := st.Settings().ProjectIndexLayout; got != "classic" {
		t.Fatalf("default project index layout = %q", got)
	}
	settings, err := st.SaveProjectIndexLayout("contact-sheet")
	if err != nil {
		t.Fatal(err)
	}
	if settings.ProjectIndexLayout != "contact-sheet" || st.Settings().ProjectIndexLayout != "contact-sheet" {
		t.Fatalf("saved project index layout = %#v", settings)
	}
	settings, err = st.SaveProjectIndexLayout("visual")
	if err != nil {
		t.Fatal(err)
	}
	if settings.ProjectIndexLayout != "visual" {
		t.Fatalf("visual project index layout should persist, got %q", settings.ProjectIndexLayout)
	}
	settings, err = st.SaveProjectIndexLayout("not-a-layout")
	if err != nil {
		t.Fatal(err)
	}
	if settings.ProjectIndexLayout != "classic" {
		t.Fatalf("invalid project index layout should normalize to classic, got %q", settings.ProjectIndexLayout)
	}
}

func TestFeaturedProjectsAndArticlesRemainSeparate(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	project, err := st.CreateProject(Project{Title: "Featured Project", Type: ProjectTypeDocument, Text: "body", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	article, err := st.CreateProject(Project{Title: "Featured Article", Type: ProjectTypeArticle, Text: "body", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.SaveSettings(SiteSettings{FeaturedProjectIDs: []int64{project.ID, article.ID}, FeaturedArticleIDs: []int64{article.ID, project.ID}, ArticleIntro: "writing"})
	if err != nil {
		t.Fatal(err)
	}
	if got := st.FeaturedProjects(); len(got) != 1 || got[0].ID != project.ID {
		t.Fatalf("featured projects = %#v", got)
	}
	if got := st.FeaturedArticles(); len(got) != 1 || got[0].ID != article.ID {
		t.Fatalf("featured articles = %#v", got)
	}
	if got := st.Settings().ArticleIntro; got != "writing" {
		t.Fatalf("article intro = %q", got)
	}
}
