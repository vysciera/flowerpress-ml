package store

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestNewDatabaseUsesCanonicalV7WithoutLegacyAppState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Canonical Work", Text: "body", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateCollection(Collection{Title: "Working Set", Purpose: CollectionPurposeWorkingSet}); err != nil {
		t.Fatal(err)
	}

	format, ok, err := st.sqlite.storageFormat()
	if err != nil || !ok || format != canonicalStorageName {
		t.Fatalf("storage format = %q, %v, %v", format, ok, err)
	}
	exists, err := st.sqlite.tableExists("app_state")
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("canonical v7 database unexpectedly contains app_state")
	}
	rows, err := st.sqlite.queryTextRows(`SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || sqliteInt(rows[0][0]) != DatabaseSchemaVersion {
		t.Fatalf("schema migrations = %#v", rows)
	}
	rows, err = st.sqlite.queryTextRows(`SELECT COUNT(*) FROM projects WHERE id = ? AND resource_id = ?`, project.ID, project.ResourceID)
	if err != nil || sqliteInt(rows[0][0]) != 1 {
		t.Fatalf("project row = %#v, %v", rows, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	loaded, _, err := reopened.ProjectBySlug(project.ResourceName)
	if err != nil || loaded.ID != project.ID || loaded.Publication.Lifecycle != LifecyclePublished {
		t.Fatalf("reopen = %#v, %v", loaded, err)
	}
}

func TestRuntimeRefusesLegacyAppStateUntilExplicitMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	raw, err := openSQLiteConnection(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.exec(`CREATE TABLE app_state (id INTEGER PRIMARY KEY CHECK (id = 1), payload TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	payload := defaultDatabase()
	payload.Users = []User{{ID: 1, Username: "legacy", PasswordHash: "hash", SessionVersion: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}
	payload.NextUserID = 2
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.execArgs(`INSERT INTO app_state(id, payload) VALUES (1, ?)`, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if err := raw.close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); !errors.Is(err, ErrCanonicalMigrationRequired) {
		t.Fatalf("Open legacy app_state = %v", err)
	}
	report, err := MigrateToCanonical(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceFormat != "app-state" || report.TargetFormat != canonicalStorageName || report.BackupPath == "" {
		t.Fatalf("migration report = %#v", report)
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.UserByUsername("legacy"); err != nil {
		t.Fatalf("migrated user = %v", err)
	}
	exists, err := st.sqlite.tableExists("app_state")
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("app_state survived canonical migration")
	}
}

func TestRuntimeRefusesLegacyRelationalFormatAndMigratorCanonicalizesVocabulary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-relational.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Legacy Photo", Type: ProjectTypePhotographic, PresentationProfile: PresentationSlideshow, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	legacyPayload := map[string]any{}
	bytes, err := json.Marshal(project)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bytes, &legacyPayload); err != nil {
		t.Fatal(err)
	}
	legacyPayload["type"] = "Collection"
	legacyPayload["presentation_profile"] = "sequence"
	legacyPayload["group"] = "Field studies"
	delete(legacyPayload, "publication")
	legacyPayload["status"] = "Draft"
	bytes, err = json.Marshal(legacyPayload)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`UPDATE projects SET payload_json = ? WHERE id = ?`, string(bytes), project.ID); err != nil {
		t.Fatal(err)
	}
	legacyRevision := map[string]any{
		"id": 1, "project_id": project.ID, "label": "legacy snapshot", "created_at": time.Now().UTC(),
		"snapshot": map[string]any{
			"id": project.ID, "resource_id": project.ResourceID, "resource_name": project.ResourceName, "title": "Legacy revision",
			"type": "Collection", "presentation_profile": "sequence", "status": "Draft",
			"published_version": map[string]any{"type": "Collection", "presentation_profile": "essay", "title": "Published legacy revision"},
		},
		"content_memberships": []map[string]any{{"id": 77, "container_resource_id": project.ResourceID, "member_resource_id": project.ResourceID, "role": MembershipProjectContent, "metadata": map[string]string{"spread": "2", "note": "legacy"}}},
	}
	revisionBytes, err := json.Marshal(legacyRevision)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`INSERT INTO project_revisions(id, project_id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?)`, 1, project.ID, time.Now().UTC(), 0, string(revisionBytes)); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`DELETE FROM resource_publication WHERE resource_id = ?`, project.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.execArgs(`UPDATE store_meta SET value = 'relational-v5' WHERE key = 'storage_format'`); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.exec(`DELETE FROM schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if err := st.sqlite.exec(`INSERT INTO schema_migrations(version) VALUES (5)`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); !errors.Is(err, ErrCanonicalMigrationRequired) {
		t.Fatalf("Open legacy relational = %v", err)
	}
	report, err := MigrateToCanonical(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.SourceFormat != "relational-v5" || report.TargetFormat != canonicalStorageName {
		t.Fatalf("report = %#v", report)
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
	if loaded.Type != ProjectTypePhotographic || loaded.PresentationProfile != PresentationSlideshow {
		t.Fatalf("canonical project = %#v", loaded)
	}
	if loaded.Publication.Lifecycle != LifecycleDraft || loaded.Publication.Visibility != VisibilityPrivate {
		t.Fatalf("publication = %#v", loaded.Publication)
	}
	collections := migrated.Collections(true)
	if len(collections) != 1 || collections[0].Title != "Field studies" {
		t.Fatalf("collections = %#v", collections)
	}
	members := migrated.CollectionMemberItems(collections[0].ID)
	if len(members) != 1 || members[0].ResourceID != loaded.ResourceID {
		t.Fatalf("members = %#v", members)
	}
	revisions := migrated.ProjectRevisions(project.ID)
	if len(revisions) != 1 {
		t.Fatalf("revisions = %#v", revisions)
	}
	if revisions[0].Snapshot.Type != ProjectTypePhotographic || revisions[0].Snapshot.PresentationProfile != PresentationSlideshow {
		t.Fatalf("canonical revision snapshot = %#v", revisions[0].Snapshot)
	}
	if revisions[0].Snapshot.PublishedVersion == nil || revisions[0].Snapshot.PublishedVersion.Type != ProjectTypePhotographic || revisions[0].Snapshot.PublishedVersion.PresentationProfile != PresentationVertical {
		t.Fatalf("canonical revision publication = %#v", revisions[0].Snapshot.PublishedVersion)
	}
	if got := revisions[0].ContentMemberships[0].Metadata; got["spread_id"] != "spread-2" || got["spread_note"] != "legacy" || got["spread"] != "" || got["note"] != "" {
		t.Fatalf("canonical revision composition metadata = %#v", got)
	}
}

func TestRelationalCoreGraphRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Photo Study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(MediaAsset{Path: "media/study.jpg", OriginalName: "study.jpg", Title: "Study"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipProjectContent}}); err != nil {
		t.Fatal(err)
	}
	collection, err := st.CreateCollection(Collection{Title: "Selection", Purpose: CollectionPurposeSelection})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipCollectionMember}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	photos := reopened.Photographs()
	if len(photos) != 1 || photos[0].ResourceID != photo.ResourceID {
		t.Fatalf("photos = %#v", photos)
	}
	contents := reopened.ProjectContentItems(project.ID, true)
	if len(contents) != 1 || contents[0].ResourceID != photo.ResourceID {
		t.Fatalf("contents = %#v", contents)
	}
	members := reopened.CollectionMemberItems(collection.ID)
	if len(members) != 1 || members[0].ResourceID != photo.ResourceID {
		t.Fatalf("members = %#v", members)
	}
}

func TestOperationalMutationsUseIncrementalPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	baselineFullSaves := st.sqlite.fullSaveCount
	baselineIncremental := st.sqlite.incrementalSaveCount

	if _, err := st.CreateInitialUser("operational-owner", "test-hash", "test-recovery"); err != nil {
		t.Fatal(err)
	}
	settings := st.Settings()
	settings.SiteTitle = "Operational Flowerpress"
	if _, err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveLastFMUsername("operational-listener"); err != nil {
		t.Fatal(err)
	}
	exhibition, err := st.SaveExhibition(Exhibition{Title: "Operational exhibition", Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}

	project, err := st.CreateProject(Project{Title: "Operational study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := st.UpsertMediaAsset(MediaAsset{Path: "media/operational.jpg", OriginalName: "operational.jpg", Title: "Operational"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipProjectContent}}); err != nil {
		t.Fatal(err)
	}
	collection, err := st.CreateCollection(Collection{Title: "Operational selection", Purpose: CollectionPurposeSelection})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID, Role: MembershipCollectionMember}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateMediaAsset(asset.ID, "Operational revised", "test alt"); err != nil {
		t.Fatal(err)
	}
	project.Title = "Operational study revised"
	if _, err := st.UpdateProject(project.ID, project); err != nil {
		t.Fatal(err)
	}

	if st.sqlite.fullSaveCount != baselineFullSaves {
		t.Fatalf("ordinary operational mutations triggered %d full-database save(s)", st.sqlite.fullSaveCount-baselineFullSaves)
	}
	if st.sqlite.incrementalSaveCount <= baselineIncremental {
		t.Fatal("ordinary operational mutations did not use incremental persistence")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if owner, err := reopened.UserByUsername("operational-owner"); err != nil || owner.ID < 1 {
		t.Fatalf("owner incremental round trip = %#v, err=%v", owner, err)
	}
	if reopened.Settings().SiteTitle != "Operational Flowerpress" {
		t.Fatalf("site settings did not round trip: %#v", reopened.Settings())
	}
	if _, err := reopened.ExhibitionBySlug(exhibition.Slug, true); err != nil {
		t.Fatalf("exhibition incremental round trip: %v", err)
	}
	persisted, err := reopened.ProjectByID(project.ID)
	if err != nil || persisted.Title != "Operational study revised" {
		t.Fatalf("project incremental round trip = %#v, err=%v", persisted, err)
	}
	persistedAsset, err := reopened.MediaAssetByID(asset.ID)
	if err != nil || persistedAsset.Title != "Operational revised" {
		t.Fatalf("media incremental round trip = %#v, err=%v", persistedAsset, err)
	}
	if got := reopened.ProjectContentMemberships(project.ID, false); len(got) != 1 || got[0].MemberResourceID != photo.ResourceID {
		t.Fatalf("project memberships after reopen = %#v", got)
	}
	if got := reopened.CollectionMemberships(collection.ID); len(got) != 1 || got[0].MemberResourceID != photo.ResourceID {
		t.Fatalf("collection memberships after reopen = %#v", got)
	}
}
