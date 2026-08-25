package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorePersistsSlugsStatusAndRedirects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser("archive", "hash", "recovery")
	if err != nil {
		t.Fatal(err)
	}
	if user.SessionVersion != 1 {
		t.Fatalf("session version = %d", user.SessionVersion)
	}
	if _, err := st.CreateUser("ARCHIVE", "hash", "recovery"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected username conflict, got %v", err)
	}

	created, err := st.CreateProject(Project{
		Slug: "field-notes", Title: "Field Notes", DateYear: "jul '26", Description: "A summary.", Text: "Full text.",
		Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic},
		Images: []ProjectImage{{Path: "projects/a.png", Description: "First image", Date: "jul 2026"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Public().LinkURL != "/articles/field-notes" {
		t.Fatalf("unexpected link: %#v", created.Public())
	}
	if created.Public().Images[0].Title != "untitled" {
		t.Fatalf("blank image title was not normalized: %#v", created.Public().Images[0])
	}
	if created.Public().Images[0].Date != "jul 2026" || created.Public().Images[0].Description != "First image" {
		t.Fatalf("image editorial metadata was not preserved: %#v", created.Public().Images[0])
	}

	updated, err := st.UpdateProject(created.ID, Project{
		Slug: "field-notes-revised", Title: "Field Notes", DateYear: "aug '26", Description: "Updated.", Text: "Updated text.",
		Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		Images:        []ProjectImage{{Path: "projects/a.png", Description: "Updated metadata"}, {Path: "projects/b.png"}},
		ThumbnailPath: "projects/b.png",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ResourceName != "field-notes" || updated.Public().LinkURL != "/projects/field-notes-revised" {
		t.Fatalf("updated routing = %#v", updated.Public())
	}
	if _, redirected, err := st.ProjectBySlug("field-notes"); err != nil || !redirected {
		t.Fatalf("old slug lookup = redirected %v err %v", redirected, err)
	}
	if got := st.Projects(false); len(got) != 0 {
		t.Fatalf("draft leaked into public list: %#v", got)
	}
	if got := st.Projects(true); len(got) != 1 {
		t.Fatalf("admin list count = %d", len(got))
	}

	generated, err := st.CreateProject(Project{Title: "Without Slug", DateYear: "", Description: "Summary", Text: "Body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Images: []ProjectImage{{Path: "projects/c.png", Title: "Cover"}}})
	if err != nil {
		t.Fatal(err)
	}
	if generated.ResourceName != "without-slug" || generated.Public().LinkURL != "/articles/without-slug" {
		t.Fatalf("generated resource link = %#v", generated.Public())
	}
	collision, err := st.CreateProject(Project{Title: "Without Slug", Description: "Second", Text: "Body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Images: []ProjectImage{{Path: "projects/d.png"}}})
	if err != nil {
		t.Fatal(err)
	}
	if collision.ResourceName != "without-slug-2" {
		t.Fatalf("resource collision = %q", collision.ResourceName)
	}
	renamed, err := st.UpdateProject(generated.ID, Project{Title: "Renamed Resource", Description: "Summary", Text: "Body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Images: generated.Images, ThumbnailPath: generated.ThumbnailPath})
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Public().LinkURL != "/articles/renamed-resource" {
		t.Fatalf("renamed resource = %#v", renamed.Public())
	}
	if old, redirected, err := st.ProjectBySlug("without-slug"); err != nil || !redirected || old.ID != generated.ID {
		t.Fatalf("old resource redirect = %#v %v %v", old, redirected, err)
	}

	about, err := st.SaveAbout(AboutPage{
		Text: "About", ImagePath: "about/portrait.jpg", ImageDisplaySize: AboutImageSizeMedium,
		ImageMetadata: AboutImageMetadata{Title: "portrait", Date: "aug 4", Description: "archive portrait", AltText: "A portrait beside a window"},
		ContactLinks:  []ContactLink{{Label: "email", URL: "mailto:test@example.com"}},
	})
	if err != nil || about.Text != "About" {
		t.Fatalf("about save: %#v %v", about, err)
	}
	publicAbout := about.Public()
	if publicAbout.Image == nil || publicAbout.Image.Title != "portrait" || publicAbout.Image.Date != "aug 4" || publicAbout.Image.Description != "archive portrait" || publicAbout.Image.AltText != "A portrait beside a window" {
		t.Fatalf("about image metadata: %#v", publicAbout.Image)
	}
	if publicAbout.ImageDisplaySize != AboutImageSizeMedium {
		t.Fatalf("about image display size = %q", publicAbout.ImageDisplaySize)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.UserByID(user.ID)
	if err != nil || loaded.Username != "archive" {
		t.Fatalf("user persistence: %#v %v", loaded, err)
	}
	p, _, err := reopened.ProjectBySlug("field-notes-revised")
	if err != nil || p.Publication.Lifecycle != LifecycleDraft || p.Publication.Visibility != VisibilityPrivate || len(p.Images) != 2 {
		t.Fatalf("project persistence: %#v %v", p, err)
	}
}

func TestSlugValidation(t *testing.T) {
	for _, slug := range []string{"new", "About", "has space", "../bad", "1234"} {
		if ValidateSlug(slug) == nil {
			t.Fatalf("accepted invalid slug %q", slug)
		}
	}
	if err := ValidateSlug("coastal-studies"); err != nil {
		t.Fatal(err)
	}
	if got := Slugify("Coastal Studies: July 2026"); got != "coastal-studies-july-2026" {
		t.Fatalf("slugify = %q", got)
	}
}

func TestLegacyJSONRequiresExplicitMigration(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "database.json")
	payload := defaultDatabase()
	payload.Users = []User{{ID: 1, Username: "legacy", PasswordHash: "hash", RecoveryKeyHash: "recovery", SessionVersion: 1}}
	payload.NextUserID = 2
	contents, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(legacyPath); !errors.Is(err, ErrCanonicalMigrationRequired) {
		t.Fatalf("legacy JSON runtime open = %v", err)
	}
	report, err := MigrateToCanonical(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceFormat != "json" || report.TargetFormat != canonicalStorageName {
		t.Fatalf("migration report = %#v", report)
	}
	if filepath.Base(report.DatabasePath) != "neworigami.sqlite" {
		t.Fatalf("database path = %q, want neworigami.sqlite", report.DatabasePath)
	}
	st, err := Open(report.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.UserByUsername("legacy"); err != nil {
		t.Fatalf("legacy user missing after explicit migration: %v", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy JSON source should be retained: %v", err)
	}
	if err := st.IntegrityCheck(); err != nil {
		t.Fatalf("SQLite integrity check failed: %v", err)
	}
}

func TestAudioViewerPresentationNormalizesToInline(t *testing.T) {
	asset := ProjectAsset{
		ID:           "audio-1",
		Kind:         AssetKindAudio,
		Format:       "mp3",
		OriginalName: "field-recording.mp3",
		Path:         "assets/field-recording.mp3",
		DisplayMode:  AssetDisplayViewer,
	}
	asset.Normalize()
	if asset.DisplayMode != AssetDisplayInline {
		t.Fatalf("audio display mode = %q, want %q", asset.DisplayMode, AssetDisplayInline)
	}
}

func TestProjectRedirectMayBeDiscardedOnRename(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	created, err := st.CreateProject(Project{Title: "First Name", Text: "Body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	if created.Public().LinkURL != "/articles/first-name" {
		t.Fatalf("initial route = %q", created.Public().LinkURL)
	}

	updated, err := st.UpdateProjectWithRedirect(created.ID, Project{Title: "Second Name", Text: "Body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Public().LinkURL != "/articles/second-name" {
		t.Fatalf("updated route = %q", updated.Public().LinkURL)
	}
	if _, _, err := st.ProjectBySlug("first-name"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("discarded route should be unavailable, got %v", err)
	}
}

func TestExhibitionRedirectMayBePreservedOrDiscarded(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	created, err := st.SaveExhibition(Exhibition{Title: "First Exhibition", Slug: "first-exhibition", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	preserved, err := st.SaveExhibitionWithRedirect(Exhibition{ID: created.ID, Title: "Second Exhibition", Slug: "second-exhibition", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, redirected, err := st.ExhibitionBySlugWithRedirect("first-exhibition", false); err != nil || !redirected {
		t.Fatalf("preserved exhibition route = redirected %v err %v", redirected, err)
	}
	if _, err := st.SaveExhibitionWithRedirect(Exhibition{ID: preserved.ID, Title: "Third Exhibition", Slug: "third-exhibition", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}}, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ExhibitionBySlugWithRedirect("second-exhibition", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("discarded exhibition route should be unavailable, got %v", err)
	}
	if _, redirected, err := st.ExhibitionBySlugWithRedirect("first-exhibition", false); err != nil || !redirected {
		t.Fatalf("older preserved exhibition route should remain, redirected %v err %v", redirected, err)
	}
}

func TestExhibitionCurationAndReviewLinks(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	project, err := st.CreateProject(Project{Title: "Curated Work", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	exhibition, err := st.SaveExhibition(Exhibition{
		Title: "Curated Show", Slug: "curated-show", Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		CuratedProjectIDs: []int64{project.ID, project.ID},
		Items:             []ExhibitionItem{{ProjectID: project.ID, ImageID: "image-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(exhibition.CuratedProjectIDs) != 1 || exhibition.CuratedProjectIDs[0] != project.ID {
		t.Fatalf("curated project ids = %#v", exhibition.CuratedProjectIDs)
	}

	token := "exhibition-review-token"
	link, err := st.CreateExhibitionReviewLink(exhibition.ID, "editor", HashReviewToken(token), time.Now().UTC().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !st.ValidateExhibitionReviewToken(exhibition.ID, token) {
		t.Fatal("expected exhibition review token to validate")
	}
	if err := st.RevokeExhibitionReviewLink(exhibition.ID, link.ID); err != nil {
		t.Fatal(err)
	}
	if st.ValidateExhibitionReviewToken(exhibition.ID, token) {
		t.Fatal("revoked exhibition review token still validates")
	}
}

func TestCanonicalResourceReviewTokenValidation(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "review-resource.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject(Project{Title: "Review Project", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	projectToken := "project-review-token"
	if _, err := st.CreateReviewLink(project.ID, "editor", HashReviewToken(projectToken), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !st.ValidateResourceReviewToken(project.ResourceID, projectToken) {
		t.Fatal("canonical project resource token did not validate")
	}

	exhibition, err := st.SaveExhibition(Exhibition{Title: "Review Exhibition", Slug: "review-exhibition", Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	exhibitionToken := "exhibition-review-token"
	if _, err := st.CreateExhibitionReviewLink(exhibition.ID, "curator", HashReviewToken(exhibitionToken), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !st.ValidateResourceReviewToken(exhibition.ResourceID, exhibitionToken) {
		t.Fatal("canonical exhibition resource token did not validate")
	}
	if st.ValidateResourceReviewToken(project.ResourceID, exhibitionToken) {
		t.Fatal("review token crossed canonical resource boundary")
	}
}
