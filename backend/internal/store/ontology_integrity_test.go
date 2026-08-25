package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContentExportCarriesVerifiableOntologyFingerprint(t *testing.T) {
	st := openOntologyTestStore(t)
	media, err := st.UpsertMediaAsset(MediaAsset{Path: "images/integrity.jpg", OriginalName: "integrity.jpg", Title: "Integrity"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Integrity project", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photo.ResourceID}}); err != nil {
		t.Fatal(err)
	}

	exported := st.ContentExport()
	if exported.Version != ContentExportVersion {
		t.Fatalf("version = %d", exported.Version)
	}
	if exported.Integrity.OntologySHA256 == "" {
		t.Fatal("missing ontology fingerprint")
	}
	if err := ValidateContentExport(exported); err != nil {
		t.Fatalf("valid export rejected: %v", err)
	}

	exported.ResourceMemberships[0].MemberResourceID = "resource:photograph:9999"
	if err := ValidateContentExport(exported); err == nil || !strings.Contains(err.Error(), "integrity") {
		t.Fatalf("tampered export validation = %v", err)
	}
}

func TestLegacyVersionNineOntologyExportRequiresExplicitMigration(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{Title: "Legacy compatible", Type: ProjectTypePhotographic, PresentationProfile: PresentationSlideshow, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	exported := st.ContentExport()
	exported.Version = 9
	exported.Integrity = ArchiveIntegrity{}
	exported.Projects[0].Type = "Collection"
	exported.Projects[0].PresentationProfile = "sequence"
	exported.Projects[0].PublishedVersion = &ProjectPublication{Type: "Collection", PresentationProfile: "essay", Title: project.Title}
	if err := ValidateContentExport(exported); err == nil {
		t.Fatal("v9 export unexpectedly accepted by canonical runtime")
	}
	contents, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	// Inject a field removed from the current Project struct so this exercises
	// the migration-only raw archive decoder rather than current JSON decoding.
	var legacyDocument map[string]any
	if err := json.Unmarshal(contents, &legacyDocument); err != nil {
		t.Fatal(err)
	}
	projects, ok := legacyDocument["projects"].([]any)
	if !ok || len(projects) != 1 {
		t.Fatalf("legacy projects = %#v", legacyDocument["projects"])
	}
	projectDocument, ok := projects[0].(map[string]any)
	if !ok {
		t.Fatalf("legacy project = %#v", projects[0])
	}
	projectDocument["group"] = "Legacy working set"
	contents, err = json.Marshal(legacyDocument)
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := MigrateContentExport(contents)
	if err != nil {
		t.Fatal(err)
	}
	if migrated.Version != ContentExportVersion || migrated.Integrity.OntologySHA256 == "" {
		t.Fatalf("migrated export = %#v", migrated)
	}
	if migrated.Projects[0].Type != ProjectTypePhotographic || migrated.Projects[0].PresentationProfile != PresentationSlideshow {
		t.Fatalf("migrated project = %#v", migrated.Projects[0])
	}
	if migrated.Projects[0].PublishedVersion == nil || migrated.Projects[0].PublishedVersion.Type != ProjectTypePhotographic || migrated.Projects[0].PublishedVersion.PresentationProfile != PresentationVertical {
		t.Fatalf("migrated published snapshot = %#v", migrated.Projects[0].PublishedVersion)
	}
	if len(migrated.Collections) != 1 || migrated.Collections[0].Title != "Legacy working set" {
		t.Fatalf("migrated collections = %#v", migrated.Collections)
	}
	foundMembership := false
	for _, membership := range migrated.ResourceMemberships {
		if membership.ContainerResourceID == migrated.Collections[0].ResourceID && membership.MemberResourceID == migrated.Projects[0].ResourceID && membership.Role == MembershipCollectionMember {
			foundMembership = true
			break
		}
	}
	if !foundMembership {
		t.Fatalf("legacy group was not materialized as collection membership: %#v", migrated.ResourceMemberships)
	}
	if err := ValidateContentExport(migrated); err != nil {
		t.Fatalf("canonical migrated export rejected: %v", err)
	}
}

func TestOntologyDiagnosticsReportsCanonicalCountsAndHealthyGraph(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{Title: "Diagnostic project", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := st.CreateCollection(Collection{Title: "Diagnostic collection"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{{MemberResourceID: project.ResourceID}}); err != nil {
		t.Fatal(err)
	}

	diagnostics := st.OntologyDiagnostics()
	if !diagnostics.Healthy || diagnostics.Counts["errors"] != 0 {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	if diagnostics.Counts["resources"] < 2 || diagnostics.Counts["memberships"] != 1 || diagnostics.Counts["collections"] != 1 {
		t.Fatalf("counts = %#v", diagnostics.Counts)
	}
}
