package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestProjectImagesPersistAsMediaPlacements(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(MediaAsset{
		Path: "projects/shared.jpg", OriginalName: "shared.jpg", Width: 1200, Height: 800,
		SHA256: "shared-hash", ProcessingStatus: "ready",
	})
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{
		Title: "Article placements", Text: "::: image image-a\n\n::: image image-b", Type: ProjectTypeArticle,
		Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		Images: []ProjectImage{
			{ID: "image-a", Path: asset.Path, Title: "First context", AltText: "first alt", FocalX: 25, FocalY: 60, ArticleLayout: "left"},
			{ID: "image-b", Path: asset.Path, Title: "Second context", AltText: "second alt", FocalX: 75, FocalY: 40, ArticleLayout: "right"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Images) != 2 || project.Images[0].MediaID != asset.ID || project.Images[1].MediaID != asset.ID {
		t.Fatalf("project image media ids = %#v", project.Images)
	}
	rows, err := st.sqlite.queryTextRows(`SELECT placement_id, media_id, position, title, alt_text FROM media_placements WHERE container_resource_id = ? ORDER BY position`, project.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || sqliteString(rows[0][0]) != "image-a" || sqliteInt64(rows[0][1]) != asset.ID || sqliteInt(rows[0][2]) != 0 || sqliteString(rows[1][0]) != "image-b" || sqliteInt64(rows[1][1]) != asset.ID || sqliteInt(rows[1][2]) != 1 {
		t.Fatalf("media placements = %#v", rows)
	}
	if err := st.sqlite.execArgs(`DELETE FROM media_assets WHERE id = ?`, asset.ID); err == nil {
		t.Fatal("foreign key allowed deletion of a placed media asset")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err := reopened.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Images) != 2 || loaded.Images[0].MediaID != asset.ID || loaded.Images[0].Title != "First context" || loaded.Images[0].Width != asset.Width || loaded.Images[1].AltText != "second alt" {
		t.Fatalf("reloaded placements = %#v", loaded.Images)
	}
}

func TestExplicitMigrationBuildsV8MediaPlacementsFromCanonicalV7Paths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(MediaAsset{Path: "projects/legacy.jpg", Width: 640, Height: 480, ProcessingStatus: "ready"})
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{
		Title: "Legacy article", Text: "body", Type: ProjectTypeArticle,
		Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		Images:      []ProjectImage{{ID: "legacy-image", Path: asset.Path, Title: "Legacy placement"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Emulate the durable shape immediately before this change: canonical-v7
	// Project JSON with path identity and no relational media placement rows.
	legacyProject := project
	legacyProject.Images[0].MediaID = 0
	payload, err := jsonString(legacyProject)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`UPDATE projects SET payload_json = ? WHERE id = ?`, payload, project.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.exec(`DELETE FROM media_placements`); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`UPDATE store_meta SET value = ? WHERE key = 'storage_format'`, legacyCanonicalV7Name); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.exec(`DELETE FROM schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`INSERT INTO schema_migrations(version, applied_at) VALUES (7, ?)`, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); !errors.Is(err, ErrCanonicalMigrationRequired) {
		t.Fatalf("Open canonical-v7 = %v", err)
	}
	report, err := MigrateToCanonical(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceFormat != legacyCanonicalV7Name || report.TargetFormat != canonicalStorageName || report.BackupPath == "" {
		t.Fatalf("migration report = %#v", report)
	}

	migrated, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	loaded, err := migrated.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Images) != 1 || loaded.Images[0].MediaID != asset.ID || loaded.Images[0].Path != asset.Path {
		t.Fatalf("migrated image = %#v", loaded.Images)
	}
	rows, err := migrated.sqlite.queryTextRows(`SELECT media_id FROM media_placements WHERE container_resource_id = ? AND placement_id = ?`, project.ResourceID, "legacy-image")
	if err != nil || len(rows) != 1 || sqliteInt64(rows[0][0]) != asset.ID {
		t.Fatalf("migrated placement = %#v, %v", rows, err)
	}
}
