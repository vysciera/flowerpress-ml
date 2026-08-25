package store

import (
	"path/filepath"
	"testing"
)

func TestDeleteAllProjectsPurgesProjectPhotographsAndMedia(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	media, err := st.UpsertMediaAsset(MediaAsset{Path: "media/project.jpg", OriginalName: "project.jpg", Title: "project"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{
		Title: "Project", Type: ProjectTypePhotographic,
		Images: []ProjectImage{{ID: "image-1", Path: media.Path}}, ThumbnailPath: media.Path,
		Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipProjectContent, Position: 1}}); err != nil {
		t.Fatal(err)
	}
	if got := st.MediaAssets(); len(got) != 1 || got[0].UsageCount < 2 {
		t.Fatalf("pre-delete media usage = %#v", got)
	}

	deleted, err := st.DeleteAllProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 {
		t.Fatalf("deleted projects = %#v", deleted)
	}
	if got := st.Projects(true); len(got) != 0 {
		t.Fatalf("projects survived = %#v", got)
	}
	if got := st.Photographs(); len(got) != 0 {
		t.Fatalf("photographs survived project purge = %#v", got)
	}
	if got := st.MediaAssets(); len(got) != 0 {
		t.Fatalf("media survived project purge = %#v", got)
	}
	if diagnostics := st.OntologyDiagnostics(); !diagnostics.Healthy {
		t.Fatalf("ontology after purge = %#v", diagnostics)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if len(reopened.Projects(true)) != 0 || len(reopened.Photographs()) != 0 || len(reopened.MediaAssets()) != 0 {
		t.Fatal("project-dependent media state survived reopen")
	}
}

func TestReconcileMissingStorageDetachesMissingOriginals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	media, err := st.UpsertMediaAsset(MediaAsset{
		Path: "media/missing.jpg", OriginalName: "missing.jpg", Title: "missing",
		Derivatives: []ImageDerivative{{Width: 640, Path: "media/missing-640.jpg"}}, PosterPath: "media/missing-poster.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{
		Title: "Damaged", Type: ProjectTypeDocument,
		Images:        []ProjectImage{{ID: "image-1", Path: media.Path, Derivatives: []ImageDerivative{{Width: 640, Path: "media/missing-640.jpg"}}}},
		ThumbnailPath: media.Path,
		Publication:   PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipProjectContent, Position: 1}}); err != nil {
		t.Fatal(err)
	}

	report, err := st.ReconcileMissingStorage([]string{"media/missing.jpg", "media/missing-640.jpg", "media/missing-poster.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if report.RemovedProjectImages != 1 || report.RemovedMediaAssets != 1 || report.RemovedPhotographs != 1 {
		t.Fatalf("reconcile report = %#v", report)
	}
	got, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 0 || got.ThumbnailPath != "" {
		t.Fatalf("damaged image references survived = %#v", got)
	}
	if len(st.MediaAssets()) != 0 || len(st.Photographs()) != 0 || len(st.ProjectContentMemberships(project.ID, false)) != 0 {
		t.Fatal("missing-original dependent state survived reconciliation")
	}
	if diagnostics := st.OntologyDiagnostics(); !diagnostics.Healthy {
		t.Fatalf("ontology after reconciliation = %#v", diagnostics)
	}
}

func TestReconcileMissingStorageClearsGeneratedFilesButKeepsOriginal(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	media, err := st.UpsertMediaAsset(MediaAsset{
		Path: "media/original.jpg", OriginalName: "original.jpg",
		Derivatives: []ImageDerivative{{Width: 640, Path: "media/original-640.jpg"}}, PosterPath: "media/original-poster.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{
		Title: "Repairable", Type: ProjectTypeDocument,
		Images:      []ProjectImage{{ID: "image-1", Path: media.Path, Derivatives: []ImageDerivative{{Width: 640, Path: "media/original-640.jpg"}}, PosterPath: "media/original-poster.jpg"}},
		Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
	})
	if err != nil {
		t.Fatal(err)
	}

	report, err := st.ReconcileMissingStorage([]string{"media/original-640.jpg", "media/original-poster.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if report.RemovedMediaAssets != 0 || report.RemovedProjectImages != 0 || report.ClearedGenerated < 2 {
		t.Fatalf("reconcile report = %#v", report)
	}
	got, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 1 || len(got.Images[0].Derivatives) != 0 || got.Images[0].PosterPath != "" {
		t.Fatalf("project generated paths = %#v", got.Images)
	}
	asset, err := st.MediaAssetByID(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(asset.Derivatives) != 0 || asset.PosterPath != "" {
		t.Fatalf("media generated paths = %#v", asset)
	}
}

func TestRestoreContentClearsAbsentOwnerAvatar(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	user, err := st.CreateInitialUser("owner", "password-hash", "recovery-hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateAvatarPath(user.ID, "avatars/old.png"); err != nil {
		t.Fatal(err)
	}
	content := st.ContentExport()
	content.OwnerAvatarPath = ""
	if err := st.RestoreContent(content); err != nil {
		t.Fatal(err)
	}
	got, err := st.FirstUser()
	if err != nil {
		t.Fatal(err)
	}
	if got.AvatarPath != "" {
		t.Fatalf("avatar survived exact content restore: %q", got.AvatarPath)
	}
}
