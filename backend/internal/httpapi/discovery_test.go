package httpapi

import (
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"neworigami/internal/store"
)

func newDiscoveryTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	return &Server{config: Config{BaseURL: "https://flowerpress.test"}, store: st}, st
}

func TestDiscoveryProjectMetaKeepsSearchAndSocialOverridesSeparate(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	_, err := st.CreateProject(store.Project{
		Title:       "Ordinary article title",
		Slug:        "ordinary-article",
		Type:        store.ProjectTypeArticle,
		Description: "Ordinary article description.",
		Publication: store.PublicationState{Lifecycle: store.LifecyclePublished, Visibility: store.VisibilityPublic},
		Discovery: store.DiscoveryMetadata{
			Title:             "Search title",
			Description:       "Search description.",
			SocialTitle:       "Share title",
			SocialDescription: "Share description.",
			SocialImageURL:    "/uploads/share.jpg",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "https://flowerpress.test/articles/ordinary-article", nil)
	meta := s.pageMetaForRequest(req)
	if meta.Title != "Search title — new origami." {
		t.Fatalf("search title = %q", meta.Title)
	}
	if meta.Description != "Search description." {
		t.Fatalf("search description = %q", meta.Description)
	}
	if meta.SocialTitle != "Share title" {
		t.Fatalf("social title = %q", meta.SocialTitle)
	}
	if meta.SocialDescription != "Share description." {
		t.Fatalf("social description = %q", meta.SocialDescription)
	}
	if meta.Image != "https://flowerpress.test/uploads/share.jpg" {
		t.Fatalf("social image = %q", meta.Image)
	}
	if meta.Robots != "index,follow" {
		t.Fatalf("robots = %q", meta.Robots)
	}
}

func TestDiscoveryNoindexCannotPromoteUnlistedResource(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	_, err := st.CreateProject(store.Project{
		Title: "Quiet project",
		Slug:  "quiet-project",
		Type:  store.ProjectTypeDocument,
		Publication: store.PublicationState{
			Lifecycle:  store.LifecyclePublished,
			Visibility: store.VisibilityUnlisted,
		},
		Discovery: store.DiscoveryMetadata{Indexing: store.DiscoveryIndexAllow},
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "https://flowerpress.test/projects/quiet-project", nil)
	meta := s.pageMetaForRequest(req)
	if meta.Robots != "noindex,nofollow" {
		t.Fatalf("unlisted resource robots = %q", meta.Robots)
	}
}

func TestDiscoveryMachineEndpoints(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	_, err := st.CreateProject(store.Project{
		Title:       "Listed project",
		Slug:        "listed-project",
		Type:        store.ProjectTypeDocument,
		Description: "Listed description.",
		Publication: store.PublicationState{Lifecycle: store.LifecyclePublished, Visibility: store.VisibilityPublic},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateProject(store.Project{
		Title:       "Excluded project",
		Slug:        "excluded-project",
		Type:        store.ProjectTypeDocument,
		Description: "Excluded description.",
		Publication: store.PublicationState{Lifecycle: store.LifecyclePublished, Visibility: store.VisibilityPublic},
		Discovery:   store.DiscoveryMetadata{Indexing: store.DiscoveryIndexDeny},
	})
	if err != nil {
		t.Fatal(err)
	}

	robots := httptest.NewRecorder()
	s.robotsTXT(robots, httptest.NewRequest("GET", "/robots.txt", nil))
	if robots.Code != 200 || !strings.Contains(robots.Body.String(), "Sitemap: https://flowerpress.test/sitemap.xml") {
		t.Fatalf("robots response = %d %q", robots.Code, robots.Body.String())
	}

	sitemap := httptest.NewRecorder()
	s.sitemapXML(sitemap, httptest.NewRequest("GET", "/sitemap.xml", nil))
	body := sitemap.Body.String()
	if !strings.Contains(body, "https://flowerpress.test/projects/listed-project") {
		t.Fatalf("sitemap missing listed project: %s", body)
	}
	if strings.Contains(body, "excluded-project") {
		t.Fatalf("sitemap contains noindex project: %s", body)
	}

	feed := httptest.NewRecorder()
	s.feedXML(feed, httptest.NewRequest("GET", "/feed.xml", nil))
	feedBody, _ := io.ReadAll(feed.Result().Body)
	if feed.Code != 200 || !strings.Contains(string(feedBody), "Listed project") || strings.Contains(string(feedBody), "Excluded project") {
		t.Fatalf("feed response = %d %q", feed.Code, string(feedBody))
	}

	manifest := httptest.NewRecorder()
	s.webManifest(manifest, httptest.NewRequest("GET", "/site.webmanifest", nil))
	if got := manifest.Header().Get("Content-Type"); got != "application/manifest+json; charset=utf-8" {
		t.Fatalf("manifest content type = %q", got)
	}
}

func TestDiscoverySiteHiddenWinsGlobally(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	settings := st.Settings()
	settings.SearchVisibility = store.SearchVisibilityHidden
	if _, err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}

	robots := httptest.NewRecorder()
	s.robotsTXT(robots, httptest.NewRequest("GET", "/robots.txt", nil))
	if got := robots.Body.String(); got != "User-agent: *\nDisallow: /\n" {
		t.Fatalf("hidden robots = %q", got)
	}

	sitemap := httptest.NewRecorder()
	s.sitemapXML(sitemap, httptest.NewRequest("GET", "/sitemap.xml", nil))
	if strings.Contains(sitemap.Body.String(), "<url>") {
		t.Fatalf("hidden sitemap should contain no URLs: %s", sitemap.Body.String())
	}
}

func TestDiscoveryMetadataIsInjectedIntoRootIndex(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	settings := st.Settings()
	settings.SiteTitle = "Root identity"
	settings.SiteDescription = "Root description"
	if _, err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	s.config.StaticFS = fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html><head><title>fallback</title><meta name="description" content="fallback"></head><body><div id="app"></div></body></html>`)},
	}
	recorder := httptest.NewRecorder()
	s.serveFrontend(recorder, httptest.NewRequest("GET", "https://flowerpress.test/", nil))
	if recorder.Code != 200 {
		t.Fatalf("root frontend status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{"<title>Root identity</title>", `content="Root description"`, `rel="canonical" href="https://flowerpress.test/"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("root metadata missing %q: %s", expected, body)
		}
	}
}

func TestDiscoveryAboutVisibilityControlsIndexing(t *testing.T) {
	s, st := newDiscoveryTestServer(t)
	about := st.About()
	about.Visibility = store.VisibilityUnlisted
	about.DraftVisibility = store.VisibilityUnlisted
	if _, err := st.SaveAbout(about); err != nil {
		t.Fatal(err)
	}
	meta := s.pageMetaForRequest(httptest.NewRequest("GET", "https://flowerpress.test/about", nil))
	if meta.Robots != "noindex,nofollow" {
		t.Fatalf("unlisted about robots = %q", meta.Robots)
	}
	sitemap := httptest.NewRecorder()
	s.sitemapXML(sitemap, httptest.NewRequest("GET", "/sitemap.xml", nil))
	if strings.Contains(sitemap.Body.String(), "https://flowerpress.test/about") {
		t.Fatalf("unlisted about should not be in sitemap: %s", sitemap.Body.String())
	}
}
