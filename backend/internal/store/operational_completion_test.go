package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOperationalSQLitePolicyAndMaintenance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	status, err := st.DatabaseStatus()
	if err != nil {
		t.Fatal(err)
	}
	if strings.ToLower(status.JournalMode) != "wal" {
		t.Fatalf("journal mode = %q", status.JournalMode)
	}
	if !status.ForeignKeys {
		t.Fatal("foreign-key enforcement is disabled")
	}
	if status.BusyTimeoutMS != 5000 {
		t.Fatalf("busy timeout = %d", status.BusyTimeoutMS)
	}
	if status.WALAutoCheckpointPages != 1000 {
		t.Fatalf("wal autocheckpoint = %d", status.WALAutoCheckpointPages)
	}

	for _, operation := range []string{"check", "checkpoint", "analyze", "optimize", "vacuum"} {
		result, err := st.RunDatabaseMaintenance(operation)
		if err != nil {
			t.Fatalf("maintenance %s: %v", operation, err)
		}
		if result.Operation != operation || result.CompletedAt.IsZero() {
			t.Fatalf("maintenance result = %#v", result)
		}
		if result.Status.WALBytes != 0 {
			t.Fatalf("maintenance %s left WAL at %d bytes", operation, result.Status.WALBytes)
		}
	}
}

func TestIncrementalFailureRestoresCommittedMemoryState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Committed title", Text: "body", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	replacement := project
	replacement.Title = "Must roll back"
	// BEGIN succeeds, then fail during the compound Project transaction.
	st.sqlite.testFailAfter = 4
	if _, err := st.UpdateProject(project.ID, replacement); err == nil {
		t.Fatal("expected injected persistence failure")
	}
	loaded, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Committed title" {
		t.Fatalf("memory retained failed mutation: %q", loaded.Title)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, err = reopened.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Committed title" {
		t.Fatalf("sqlite retained failed mutation: %q", loaded.Title)
	}
}

func TestMediaOperationalColumnsAndBatchDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.UpsertMediaAsset(MediaAsset{Path: "media/one.jpg", OriginalName: "one.jpg", Title: "one", AltText: "alt one", Width: 100, Height: 80, SizeBytes: 1234, SHA256: "hash-one", ColorProfile: "sRGB"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.UpsertMediaAsset(MediaAsset{Path: "media/two.jpg", OriginalName: "two.jpg", Title: "two", AltText: "alt two", Width: 200, Height: 160, SizeBytes: 4321, SHA256: "hash-two", ColorProfile: "Display P3"})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := st.sqlite.queryTextRows(`SELECT alt_text, width, height, size_bytes, color_profile FROM media_assets WHERE id = ?`, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || sqliteString(rows[0][0]) != "alt one" || sqliteInt(rows[0][1]) != 100 || sqliteInt64(rows[0][3]) != 1234 || sqliteString(rows[0][4]) != "sRGB" {
		t.Fatalf("normalized media row = %#v", rows)
	}
	byHash, err := st.MediaAssetByHash("hash-two")
	if err != nil || byHash.ID != second.ID {
		t.Fatalf("hash lookup = %#v, %v", byHash, err)
	}
	deleted, err := st.DeleteMediaAssets([]int64{first.ID, second.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 2 {
		t.Fatalf("deleted = %#v", deleted)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if assets := reopened.MediaAssets(); len(assets) != 0 {
		t.Fatalf("media survived batch delete: %#v", assets)
	}
}

func TestVerifiedOnlineBackupReopens(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProject(Project{Title: "Backed up", Text: "body", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPublic}}); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "snapshot.sqlite")
	if err := st.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(backup); err != nil || info.Size() == 0 {
		t.Fatalf("backup stat = %#v, %v", info, err)
	}
	if err := verifySQLiteFile(backup); err != nil {
		t.Fatalf("immutable backup verification: %v", err)
	}
	if _, err := os.Stat(backup + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("backup verification created WAL sidecar: %v", err)
	}
	if _, err := os.Stat(backup + "-shm"); !os.IsNotExist(err) {
		t.Fatalf("backup verification created SHM sidecar: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(backup)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	projects := reopened.Projects(true)
	if len(projects) != 1 || projects[0].Title != "Backed up" {
		t.Fatalf("backup projects = %#v", projects)
	}
}

func TestRelationalV4MediaColumnsMigrateAndBackfill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(MediaAsset{
		Path: "media/legacy.jpg", OriginalName: "legacy.jpg", Title: "legacy", AltText: "legacy alt",
		Width: 640, Height: 480, SizeBytes: 8192, SHA256: "legacy-hash", ColorProfile: "sRGB",
		Animated: true, FrameCount: 3, DurationMS: 750, PosterPath: "derivatives/legacy-poster.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Recreate only media_assets in its relational-v4 shape. payload_json keeps
	// the wide MediaAsset representation that v5 promotes back into columns.
	raw, err := openSQLiteState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.exec(`PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatal(err)
	}
	if err := raw.exec(`PRAGMA legacy_alter_table=ON`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`DROP INDEX IF EXISTS idx_media_assets_sha256`,
		`ALTER TABLE media_assets RENAME TO media_assets_v5`,
		`CREATE TABLE media_assets (
			id INTEGER PRIMARY KEY,
			path TEXT NOT NULL,
			original_name TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			processing_status TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`INSERT INTO media_assets(id, path, original_name, title, processing_status, sha256, created_at, updated_at, row_order, payload_json)
		 SELECT id, path, original_name, title, processing_status, sha256, created_at, updated_at, row_order, payload_json FROM media_assets_v5`,
		`DROP TABLE media_assets_v5`,
		`CREATE INDEX idx_media_assets_path ON media_assets(path)`,
		`UPDATE store_meta SET value = 'relational-v4' WHERE key = 'storage_format'`,
		`DELETE FROM schema_migrations`,
		`INSERT INTO schema_migrations(version) VALUES (4)`,
	} {
		if err := raw.exec(statement); err != nil {
			_ = raw.close()
			t.Fatal(err)
		}
	}
	if err := raw.exec(`PRAGMA legacy_alter_table=OFF`); err != nil {
		t.Fatal(err)
	}
	if err := raw.close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); !errors.Is(err, ErrCanonicalMigrationRequired) {
		t.Fatalf("legacy v4 runtime open error = %v, want migration-required", err)
	}
	report, err := MigrateToCanonical(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceFormat != "relational-v4" || report.TargetFormat != canonicalStorageName || report.BackupPath == "" {
		t.Fatalf("migration report = %#v", report)
	}
	upgraded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	loaded, err := upgraded.MediaAssetByID(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AltText != "legacy alt" || loaded.Width != 640 || loaded.Height != 480 || loaded.SizeBytes != 8192 || loaded.ColorProfile != "sRGB" || !loaded.Animated || loaded.FrameCount != 3 || loaded.DurationMS != 750 || loaded.PosterPath != "derivatives/legacy-poster.jpg" {
		t.Fatalf("migrated media = %#v", loaded)
	}
	rows, err := upgraded.sqlite.queryTextRows(`SELECT alt_text, width, height, size_bytes, color_profile, animated, frame_count, duration_ms, poster_path FROM media_assets WHERE id = ?`, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || sqliteString(rows[0][0]) != "legacy alt" || sqliteInt(rows[0][1]) != 640 || sqliteInt(rows[0][2]) != 480 || sqliteInt64(rows[0][3]) != 8192 || sqliteString(rows[0][4]) != "sRGB" || !sqliteBool(rows[0][5]) || sqliteInt(rows[0][6]) != 3 || sqliteInt(rows[0][7]) != 750 || sqliteString(rows[0][8]) != "derivatives/legacy-poster.jpg" {
		t.Fatalf("v5 media row = %#v", rows)
	}
	format, err := upgraded.sqlite.scalarText(`SELECT value FROM store_meta WHERE key = 'storage_format'`)
	if err != nil || format != canonicalStorageName {
		t.Fatalf("storage format = %q, %v", format, err)
	}
}
