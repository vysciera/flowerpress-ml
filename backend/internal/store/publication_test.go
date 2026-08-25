package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLegacyPublicationMappingExistsOnlyAtDecodeBoundary(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	cases := []struct {
		name       string
		payload    string
		lifecycle  string
		visibility string
		scheduled  bool
	}{
		{"draft", `{"title":"Draft","type":"Document","status":"Draft"}`, LifecycleDraft, VisibilityPrivate, false},
		{"published", `{"title":"Published","type":"Document","status":"Published"}`, LifecyclePublished, VisibilityPublic, false},
		{"unlisted", `{"title":"Unlisted","type":"Document","status":"Unlisted"}`, LifecyclePublished, VisibilityUnlisted, false},
		{"archived", `{"title":"Archived","type":"Document","status":"Archived"}`, LifecycleArchived, VisibilityPublic, false},
		{"scheduled", `{"title":"Scheduled","type":"Document","status":"Scheduled","publish_at":"` + future.Format(time.RFC3339) + `"}`, LifecycleDraft, VisibilityPublic, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := decodeLegacyProject([]byte(tc.payload))
			if err != nil {
				t.Fatal(err)
			}
			project := decoded.Project
			if project.Publication.Lifecycle != tc.lifecycle || project.Publication.Visibility != tc.visibility {
				t.Fatalf("decoded publication = %#v", project.Publication)
			}
			if tc.scheduled != (project.Publication.PublishAt != nil) {
				t.Fatalf("decoded schedule = %#v", project.Publication.PublishAt)
			}
			encoded, err := json.Marshal(project)
			if err != nil {
				t.Fatal(err)
			}
			for _, legacy := range []string{`"status"`, `"collection_view"`, `"image_path"`, `"image_paths"`, `"group"`} {
				if strings.Contains(string(encoded), legacy) {
					t.Fatalf("current serialization leaked legacy field %s: %s", legacy, encoded)
				}
			}
		})
	}
}

func TestPublicationAccessSeparatesViewAndDiscovery(t *testing.T) {
	now := time.Now().UTC()
	public := PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}
	unlisted := PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityUnlisted}
	private := PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPrivate}
	archived := PublicationState{Lifecycle: LifecycleArchived, Visibility: VisibilityPublic}

	if !CanViewPublication(public, now, AccessContext{}) || !CanDiscoverPublication(public, now, AccessContext{}) {
		t.Fatal("public resource should be viewable and discoverable")
	}
	if !CanViewPublication(unlisted, now, AccessContext{}) || CanDiscoverPublication(unlisted, now, AccessContext{}) {
		t.Fatal("unlisted resource should be viewable but not discoverable")
	}
	if CanViewPublication(private, now, AccessContext{}) || CanDiscoverPublication(private, now, AccessContext{}) {
		t.Fatal("private resource leaked publicly")
	}
	if CanViewPublication(archived, now, AccessContext{}) {
		t.Fatal("archived resource should not be publicly readable")
	}
	if !CanViewPublication(private, now, AccessContext{Reviewer: true}) {
		t.Fatal("review capability should view working/private resource")
	}
	if !CanViewPublication(archived, now, AccessContext{Owner: true}) {
		t.Fatal("owner should view archived resource")
	}
}

func TestPublicationAccessDoesNotSimulateScheduledTransitions(t *testing.T) {
	now := time.Now().UTC()
	past := now.Add(-time.Minute)
	future := now.Add(time.Minute)
	state := PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPublic, PublishAt: &future}
	if CanViewPublication(state, now, AccessContext{}) {
		t.Fatal("future schedule should not be readable")
	}
	state.PublishAt = &past
	if CanViewPublication(state, now, AccessContext{}) || CanDiscoverPublication(state, now, AccessContext{}) {
		t.Fatal("past-due schedule must remain draft until the persisted transition runs")
	}
}

func TestApplyScheduledPublicationTransitionsPersistsProjectLifecycle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "publication.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().UTC().Truncate(time.Second)
	past := now.Add(-time.Minute)
	project, err := st.CreateProject(Project{
		Title: "Scheduled Work", Type: ProjectTypeDocument,
		Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPublic, PublishAt: &past},
		Text:        "scheduled body",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := st.ApplyScheduledPublicationTransitions(now)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProjectsPublished != 1 || !result.Changed() {
		t.Fatalf("publish transition result = %#v", result)
	}
	published, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if published.Publication.Lifecycle != LifecyclePublished || published.Publication.Visibility != VisibilityPublic || published.PublishedVersion == nil {
		t.Fatalf("published project = %#v", published)
	}
	if published.Publication.PublishAt != nil {
		t.Fatal("publish_at should be consumed after persisted publication")
	}

	unpublishPast := now.Add(-30 * time.Second)
	published.Publication.UnpublishAt = &unpublishPast
	published, err = st.UpdateProject(published.ID, published)
	if err != nil {
		t.Fatal(err)
	}
	result, err = st.ApplyScheduledPublicationTransitions(now)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProjectsArchived != 1 {
		t.Fatalf("archive transition result = %#v", result)
	}
	archived, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if archived.Publication.Lifecycle != LifecycleArchived || archived.Publication.Visibility != VisibilityPublic {
		t.Fatalf("archived project = %#v", archived.Publication)
	}
	if archived.Publication.UnpublishAt != nil {
		t.Fatal("unpublish_at should be consumed after persisted archival")
	}
}

func TestCurrentProjectAndExhibitionSerializationIsCanonical(t *testing.T) {
	project := Project{Title: "Work", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityUnlisted}}
	project.normalize()
	exhibition := Exhibition{Title: "Show", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPrivate}}
	normalizeExhibition(&exhibition)
	for name, value := range map[string]any{"project": project, "exhibition": exhibition} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), `"status"`) {
			t.Fatalf("%s serialization leaked status: %s", name, encoded)
		}
	}
}

func TestBulkPublicationUpdateUsesCanonicalAxes(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "bulk-publication.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject(Project{
		Title: "Bulk Work", Type: ProjectTypeDocument,
		Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Text: "body",
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := st.BulkUpdateProjectsPublication([]int64{project.ID}, BulkPublicationUpdate{Visibility: VisibilityUnlisted})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != 1 || updated[0].Publication.Visibility != VisibilityUnlisted {
		t.Fatalf("bulk publication result = %#v", updated)
	}
	persisted, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Publication.Lifecycle != LifecyclePublished || persisted.Publication.Visibility != VisibilityUnlisted {
		t.Fatalf("persisted publication = %#v", persisted.Publication)
	}
}
