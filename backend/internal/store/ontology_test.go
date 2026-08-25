package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func openOntologyTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "ontology.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func resourceByID(resources []Resource, id string) (Resource, bool) {
	for _, resource := range resources {
		if resource.ID == id {
			return resource, true
		}
	}
	return Resource{}, false
}

func TestOntologyBacksProjectsWithStableResourcesAndManagedRelationships(t *testing.T) {
	st := openOntologyTestStore(t)

	parent, err := st.CreateProject(Project{Title: "Parent", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	child, err := st.CreateProject(Project{
		Title: "Child", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		ParentProjectID: parent.ID, RelatedProjectIDs: []int64{parent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if parent.ResourceID == "" || child.ResourceID == "" || parent.ResourceID == child.ResourceID {
		t.Fatalf("resource ids = parent %q child %q", parent.ResourceID, child.ResourceID)
	}
	resources := st.Resources()
	parentResource, ok := resourceByID(resources, parent.ResourceID)
	if !ok || parentResource.Kind != ResourceKindProject {
		t.Fatalf("parent resource = %#v, found=%v", parentResource, ok)
	}
	childResource, ok := resourceByID(resources, child.ResourceID)
	if !ok || childResource.Kind != ResourceKindArticle {
		t.Fatalf("child resource = %#v, found=%v", childResource, ok)
	}

	relationships := st.ResourceRelationships()
	seenChild := false
	seenRelated := false
	for _, relationship := range relationships {
		if relationship.SourceResourceID != child.ResourceID || relationship.TargetResourceID != parent.ResourceID {
			continue
		}
		switch relationship.Type {
		case RelationshipChildOf:
			seenChild = relationship.ManagedBy == ManagedByProjectFields
		case RelationshipRelatedTo:
			seenRelated = relationship.ManagedBy == ManagedByProjectFields
		}
	}
	if !seenChild || !seenRelated {
		t.Fatalf("managed relationships = %#v", relationships)
	}

	originalResourceID := child.ResourceID
	child.Type = ProjectTypeArtifact
	child.Title = "Child Artifact"
	child.PresentationProfile = defaultPresentationProfile(child)
	updated, err := st.UpdateProject(child.ID, child)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ResourceID != originalResourceID {
		t.Fatalf("resource id changed: %q -> %q", originalResourceID, updated.ResourceID)
	}
	updatedResource, ok := resourceByID(st.Resources(), originalResourceID)
	if !ok || updatedResource.Kind != ResourceKindArtifact {
		t.Fatalf("updated resource = %#v, found=%v", updatedResource, ok)
	}
}

func TestPresentationProfileUsesCanonicalProfile(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{
		Title: "Proof", Type: ProjectTypePhotographic,
		Publication:         PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		PresentationProfile: PresentationContactSheet,
	})
	if err != nil {
		t.Fatal(err)
	}
	if project.PresentationProfile != PresentationContactSheet {
		t.Fatalf("presentation profile = %q, want %q", project.PresentationProfile, PresentationContactSheet)
	}
}

func TestFieldPresentationIsPhotographicOnly(t *testing.T) {
	if !PresentationProfileAllowed(ProjectTypePhotographic, PresentationField) {
		t.Fatal("field presentation must be available to Photographic Projects")
	}
	if PresentationProfileAllowed(ProjectTypeDocument, PresentationField) {
		t.Fatal("field presentation must not be available to Document Projects")
	}
}

func TestLegacyPresentationTokensAreRejectedAtRuntime(t *testing.T) {
	profiles := SupportedPresentationProfiles(ProjectTypePhotographic)
	for _, legacy := range []string{"sequence", "spreads", "essay", "interspersed"} {
		if canonical, ok := CanonicalPresentationProfile(legacy); ok {
			t.Fatalf("legacy presentation %q unexpectedly accepted as %q", legacy, canonical)
		}
		for _, profile := range profiles {
			if profile == legacy {
				t.Fatalf("legacy presentation %q exposed at runtime", legacy)
			}
		}
	}
}

func TestLegacyCollectionProjectIsMigrationOnly(t *testing.T) {
	legacy := []byte(`{"title":"Legacy slideshow","type":"Collection","status":"Draft","collection_view":"Slideshow"}`)
	decoded, err := decodeLegacyProject(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Project.Type != ProjectTypePhotographic || decoded.Project.PresentationProfile != PresentationSlideshow {
		t.Fatalf("migration decode = %#v", decoded.Project)
	}
	if decoded.Project.Publication.Lifecycle != LifecycleDraft || decoded.Project.Publication.Visibility != VisibilityPrivate {
		t.Fatalf("migration publication = %#v", decoded.Project.Publication)
	}

	var runtime Project
	if err := json.Unmarshal(legacy, &runtime); err != nil {
		t.Fatal(err)
	}
	if err := validateCanonicalProject(runtime); err == nil {
		t.Fatal("runtime representation unexpectedly accepted legacy Collection project")
	}

	st := openOntologyTestStore(t)
	fresh, err := st.CreateProject(Project{Title: "New photo study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	if fresh.PresentationProfile != PresentationSlideshow {
		t.Fatalf("new photographic presentation = %q", fresh.PresentationProfile)
	}
}

func TestExhibitionProjectsBecomeOrderedResourceMemberships(t *testing.T) {
	st := openOntologyTestStore(t)
	first, err := st.CreateProject(Project{Title: "First", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateProject(Project{Title: "Second", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	exhibition, err := st.SaveExhibition(Exhibition{
		Title: "Sequence", Slug: "sequence", Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic},
		CuratedProjectIDs: []int64{first.ID, second.ID},
		Items:             []ExhibitionItem{{ProjectID: second.ID, ImageID: "frame-2", Caption: "second frame"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if exhibition.ResourceID == "" {
		t.Fatal("exhibition resource id was not assigned")
	}
	memberships := st.ResourceMemberships()
	curated := 0
	item := false
	for _, membership := range memberships {
		if membership.ContainerResourceID != exhibition.ResourceID {
			continue
		}
		if membership.Role == MembershipExhibitionProject {
			curated++
		}
		if membership.Role == MembershipExhibitionItem && membership.MemberResourceID == second.ResourceID {
			item = membership.Position == 1 && membership.Metadata["image_id"] == "frame-2" && membership.Metadata["caption"] == "second frame"
		}
	}
	if curated != 2 || !item {
		t.Fatalf("memberships = %#v", memberships)
	}
}

func TestPhotographPromotesMediaWithoutReplacingMediaIdentity(t *testing.T) {
	st := openOntologyTestStore(t)
	media, err := st.UpsertMediaAsset(MediaAsset{Path: "images/study.jpg", OriginalName: "study.jpg", Title: "Study I", AltText: "A study"})
	if err != nil {
		t.Fatal(err)
	}
	photograph, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	if photograph.MediaID != media.ID || photograph.ResourceID == "" || photograph.Title != "Study I" {
		t.Fatalf("photograph = %#v", photograph)
	}
	resource, ok := resourceByID(st.Resources(), photograph.ResourceID)
	if !ok || resource.Kind != ResourceKindPhotograph {
		t.Fatalf("photograph resource = %#v, found=%v", resource, ok)
	}
	listed := st.MediaAssets()
	if len(listed) != 1 || listed[0].PhotographID != photograph.ID || listed[0].UsageCount != 1 {
		t.Fatalf("media listing = %#v", listed)
	}
	if _, err := st.DeleteMediaAsset(media.Path); err == nil {
		t.Fatal("expected photograph-backed media deletion to be blocked")
	}
	if err := st.DeletePhotograph(photograph.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteMediaAsset(media.Path); err != nil {
		t.Fatalf("delete media after photograph removal: %v", err)
	}
}

func TestOntologyRoundTripsThroughVersionEightExport(t *testing.T) {
	source := openOntologyTestStore(t)
	project, err := source.CreateProject(Project{Title: "Archive", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}, PresentationProfile: PresentationGrid})
	if err != nil {
		t.Fatal(err)
	}
	media, err := source.UpsertMediaAsset(MediaAsset{Path: "images/archive.png", OriginalName: "archive.png", Title: "Archive image"})
	if err != nil {
		t.Fatal(err)
	}
	photograph, err := source.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	exported := source.ContentExport()
	if exported.Version != ContentExportVersion || len(exported.Resources) < 2 || len(exported.Photographs) != 1 {
		t.Fatalf("export ontology = version %d resources %d photographs %d", exported.Version, len(exported.Resources), len(exported.Photographs))
	}

	target, err := Open(filepath.Join(t.TempDir(), "restored.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := target.RestoreContent(exported); err != nil {
		t.Fatal(err)
	}
	restoredProject, err := target.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restoredProject.ResourceID != project.ResourceID || restoredProject.PresentationProfile != PresentationGrid {
		t.Fatalf("restored project = %#v", restoredProject)
	}
	restoredPhoto, err := target.PhotographByMediaID(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restoredPhoto.ResourceID != photograph.ResourceID {
		t.Fatalf("restored photograph resource = %q, want %q", restoredPhoto.ResourceID, photograph.ResourceID)
	}
}

func TestRelationshipAndMembershipIdentitySurvivesReordering(t *testing.T) {
	st := openOntologyTestStore(t)
	first, err := st.CreateProject(Project{Title: "First", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateProject(Project{Title: "Second", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateProject(Project{Title: "Source", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}, RelatedProjectIDs: []int64{first.ID, second.ID}})
	if err != nil {
		t.Fatal(err)
	}

	relationshipIDs := map[string]int64{}
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID == source.ResourceID && relationship.Type == RelationshipRelatedTo {
			relationshipIDs[relationship.TargetResourceID] = relationship.ID
		}
	}
	if len(relationshipIDs) != 2 {
		t.Fatalf("related relationship ids = %#v", relationshipIDs)
	}

	source.RelatedProjectIDs = []int64{second.ID, first.ID}
	if _, err := st.UpdateProject(source.ID, source); err != nil {
		t.Fatal(err)
	}
	positions := map[string]int{}
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID != source.ResourceID || relationship.Type != RelationshipRelatedTo {
			continue
		}
		if relationshipIDs[relationship.TargetResourceID] != relationship.ID {
			t.Fatalf("relationship id changed for %s: got %d want %d", relationship.TargetResourceID, relationship.ID, relationshipIDs[relationship.TargetResourceID])
		}
		positions[relationship.TargetResourceID] = relationship.Position
	}
	if positions[second.ResourceID] != 1 || positions[first.ResourceID] != 2 {
		t.Fatalf("relationship positions = %#v", positions)
	}

	exhibition, err := st.SaveExhibition(Exhibition{Title: "Sequence", Slug: "sequence-order", Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}, CuratedProjectIDs: []int64{first.ID, second.ID}})
	if err != nil {
		t.Fatal(err)
	}
	membershipIDs := map[string]int64{}
	for _, membership := range st.ResourceMemberships() {
		if membership.ContainerResourceID == exhibition.ResourceID && membership.Role == MembershipExhibitionProject {
			membershipIDs[membership.MemberResourceID] = membership.ID
		}
	}
	if len(membershipIDs) != 2 {
		t.Fatalf("membership ids = %#v", membershipIDs)
	}
	exhibition.CuratedProjectIDs = []int64{second.ID, first.ID}
	if _, err := st.SaveExhibition(exhibition); err != nil {
		t.Fatal(err)
	}
	membershipPositions := map[string]int{}
	for _, membership := range st.ResourceMemberships() {
		if membership.ContainerResourceID != exhibition.ResourceID || membership.Role != MembershipExhibitionProject {
			continue
		}
		if membershipIDs[membership.MemberResourceID] != membership.ID {
			t.Fatalf("membership id changed for %s: got %d want %d", membership.MemberResourceID, membership.ID, membershipIDs[membership.MemberResourceID])
		}
		membershipPositions[membership.MemberResourceID] = membership.Position
	}
	if membershipPositions[second.ResourceID] != 1 || membershipPositions[first.ResourceID] != 2 {
		t.Fatalf("membership positions = %#v", membershipPositions)
	}
}

func TestMarkdownReferencesBecomeCanonicalRelationshipsAndBacklinks(t *testing.T) {
	st := openOntologyTestStore(t)
	target, err := st.CreateProject(Project{Title: "Target", Slug: "target", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateProject(Project{
		Title: "Source", Type: ProjectTypeArticle, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate},
		Text: "See [[project:target|Target]] and [again](/projects/target).",
	})
	if err != nil {
		t.Fatal(err)
	}

	var reference ResourceRelationship
	count := 0
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID == source.ResourceID && relationship.TargetResourceID == target.ResourceID && relationship.Type == RelationshipReferences {
			reference = relationship
			count++
		}
	}
	if count != 1 || reference.ManagedBy != ManagedByProjectMarkdown {
		t.Fatalf("markdown relationships = count %d relationship %#v", count, reference)
	}
	backlinks := st.ProjectBacklinks(target.ID)
	if len(backlinks) != 1 || backlinks[0].ID != source.ID {
		t.Fatalf("backlinks = %#v", backlinks)
	}

	originalRelationshipID := reference.ID
	target.Slug = "target-renamed"
	if _, err := st.UpdateProjectWithRedirect(target.ID, target, true); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID == source.ResourceID && relationship.TargetResourceID == target.ResourceID && relationship.Type == RelationshipReferences {
			found = relationship.ID == originalRelationshipID
		}
	}
	if !found {
		t.Fatalf("reference through preserved slug history lost or changed identity: %#v", st.ResourceRelationships())
	}
}

func TestManualResourceRelationshipsAreValidatedAndManagedEdgesProtected(t *testing.T) {
	st := openOntologyTestStore(t)
	first, err := st.CreateProject(Project{Title: "First", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateProject(Project{Title: "Second", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}

	manual, err := st.CreateResourceRelationship(ResourceRelationship{SourceResourceID: first.ResourceID, TargetResourceID: second.ResourceID, Type: RelationshipDocuments, Role: "source", Metadata: map[string]string{" Note ": " authored "}})
	if err != nil {
		t.Fatal(err)
	}
	if manual.ManagedBy != "" || manual.Type != RelationshipDocuments || manual.Metadata["note"] != "authored" {
		t.Fatalf("manual relationship = %#v", manual)
	}
	manual.Type = RelationshipDerivedFrom
	manual.Position = 3
	updated, err := st.UpdateResourceRelationship(manual.ID, manual)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Type != RelationshipDerivedFrom || updated.Position != 3 || updated.ID != manual.ID {
		t.Fatalf("updated relationship = %#v", updated)
	}
	if err := st.DeleteResourceRelationship(updated.ID); err != nil {
		t.Fatal(err)
	}

	first.RelatedProjectIDs = []int64{second.ID}
	if _, err := st.UpdateProject(first.ID, first); err != nil {
		t.Fatal(err)
	}
	var managedID int64
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID == first.ResourceID && relationship.TargetResourceID == second.ResourceID && relationship.Type == RelationshipRelatedTo {
			managedID = relationship.ID
			break
		}
	}
	if managedID == 0 {
		t.Fatal("expected managed relationship")
	}
	if err := st.DeleteResourceRelationship(managedID); err != ErrManagedRelationship {
		t.Fatalf("delete managed relationship error = %v", err)
	}

	if _, err := st.CreateResourceRelationship(ResourceRelationship{SourceResourceID: first.ResourceID, TargetResourceID: second.ResourceID, Type: "not-a-type"}); err == nil {
		t.Fatal("expected invalid relationship type to be rejected")
	}
}

func TestLegacyRelationshipAliasesAreMigrationOnly(t *testing.T) {
	for input, want := range map[string]string{"previous": RelationshipFollows, "next": RelationshipPrecedes, "related": RelationshipRelatedTo, "child-of": RelationshipChildOf} {
		if got, ok := CanonicalRelationshipType(input); ok {
			t.Fatalf("runtime accepted legacy relationship %q as %q", input, got)
		}
		if got := legacyRelationshipType(input); got != want {
			t.Fatalf("migration mapping %q = %q, want %q", input, got, want)
		}
	}
}

func TestManualRelationshipsRoundTripThroughOntologyExport(t *testing.T) {
	source := openOntologyTestStore(t)
	first, err := source.CreateProject(Project{Title: "First", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.CreateProject(Project{Title: "Second", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	created, err := source.CreateResourceRelationship(ResourceRelationship{
		SourceResourceID: first.ResourceID,
		TargetResourceID: second.ResourceID,
		Type:             RelationshipCompanionTo,
		Role:             "pair",
		Position:         2,
		Metadata:         map[string]string{"note": "paired studies"},
	})
	if err != nil {
		t.Fatal(err)
	}

	target, err := Open(filepath.Join(t.TempDir(), "relationship-restore.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := target.RestoreContent(source.ContentExport()); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, relationship := range target.ResourceRelationships() {
		if relationship.ID == created.ID && relationship.SourceResourceID == first.ResourceID && relationship.TargetResourceID == second.ResourceID && relationship.Type == RelationshipCompanionTo && relationship.Role == "pair" && relationship.Position == 2 && relationship.Metadata["note"] == "paired studies" && relationship.ManagedBy == "" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("restored relationships = %#v", target.ResourceRelationships())
	}
}

func TestPublicResourceRelationshipsUsePublishedProjectSnapshot(t *testing.T) {
	st := openOntologyTestStore(t)
	publishedTarget, err := st.CreateProject(Project{Title: "Published Target", Slug: "published-target", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Text: "Published target."})
	if err != nil {
		t.Fatal(err)
	}
	workingTarget, err := st.CreateProject(Project{Title: "Working Target", Slug: "working-target", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}, Text: "Working target."})
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateProject(Project{
		Title: "Source", Slug: "source", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic},
		Text: "See [[project:published-target|Published Target]].",
	})
	if err != nil {
		t.Fatal(err)
	}

	source.PublishedVersion = PublicationFromProject(source)
	source.WorkingCopy = true
	source.Publication.Lifecycle = LifecycleDraft
	source.Publication.Visibility = VisibilityPrivate
	source.Text = "See [[project:working-target|Working Target]]."
	updated, err := st.UpdateProject(source.ID, source)
	if err != nil {
		t.Fatal(err)
	}

	currentTargets := map[string]bool{}
	for _, relationship := range st.ResourceRelationships() {
		if relationship.SourceResourceID == updated.ResourceID && relationship.Type == RelationshipReferences {
			currentTargets[relationship.TargetResourceID] = true
		}
	}
	if !currentTargets[workingTarget.ResourceID] || currentTargets[publishedTarget.ResourceID] {
		t.Fatalf("current relationship targets = %#v", currentTargets)
	}

	publicTargets := map[string]bool{}
	for _, relationship := range st.PublicResourceRelationships() {
		if relationship.SourceResourceID == updated.ResourceID && relationship.Type == RelationshipReferences {
			publicTargets[relationship.TargetResourceID] = true
		}
	}
	if !publicTargets[publishedTarget.ResourceID] || publicTargets[workingTarget.ResourceID] {
		t.Fatalf("public relationship targets = %#v", publicTargets)
	}
	currentBacklinks := st.ProjectBacklinks(workingTarget.ID)
	if len(currentBacklinks) != 1 || currentBacklinks[0].ID != updated.ID {
		t.Fatalf("current working backlinks = %#v", currentBacklinks)
	}
	if publicBacklinks := st.ProjectBacklinks(workingTarget.ID, true); len(publicBacklinks) != 0 {
		t.Fatalf("working target leaked into public backlinks = %#v", publicBacklinks)
	}
	publicBacklinks := st.ProjectBacklinks(publishedTarget.ID, true)
	if len(publicBacklinks) != 1 || publicBacklinks[0].ID != updated.ID || publicBacklinks[0].Text != updated.PublishedCopy().Text {
		t.Fatalf("published backlinks = %#v", publicBacklinks)
	}
}

func TestProjectContentsRejectArtifactsAndCollections(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{Title: "Photo study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := st.CreateProject(Project{Title: "Print file", Type: ProjectTypeArtifact, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: artifact.ResourceID}}); err == nil {
		t.Fatal("artifact unexpectedly accepted as authored project content")
	}
	collection, err := st.CreateCollection(Collection{Title: "Working set"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: collection.ResourceID}}); err == nil {
		t.Fatal("collection unexpectedly accepted as authored project content")
	}
}

func TestProjectContentsUseStableOrderedMemberships(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{Title: "Photo study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	firstMedia, err := st.UpsertMediaAsset(MediaAsset{Path: "images/first.jpg", OriginalName: "first.jpg", Title: "First"})
	if err != nil {
		t.Fatal(err)
	}
	secondMedia, err := st.UpsertMediaAsset(MediaAsset{Path: "images/second.jpg", OriginalName: "second.jpg", Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.CreatePhotographFromMedia(firstMedia.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreatePhotographFromMedia(secondMedia.ID)
	if err != nil {
		t.Fatal(err)
	}

	contents, err := st.SetProjectContents(project.ID, []ResourceMembership{
		{MemberResourceID: first.ResourceID, Position: 1},
		{MemberResourceID: second.ResourceID, Position: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(contents) != 2 || contents[0].Role != MembershipProjectContent || contents[0].ManagedBy != ManagedByProjectContents {
		t.Fatalf("contents = %#v", contents)
	}
	ids := map[string]int64{}
	for _, item := range contents {
		ids[item.MemberResourceID] = item.ID
	}

	reordered, err := st.SetProjectContents(project.ID, []ResourceMembership{
		{MemberResourceID: second.ResourceID, Position: 1},
		{MemberResourceID: first.ResourceID, Position: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(reordered) != 2 || reordered[0].MemberResourceID != second.ResourceID || reordered[1].MemberResourceID != first.ResourceID {
		t.Fatalf("reordered contents = %#v", reordered)
	}
	for _, item := range reordered {
		if ids[item.MemberResourceID] != item.ID {
			t.Fatalf("membership id changed for %s: got %d want %d", item.MemberResourceID, item.ID, ids[item.MemberResourceID])
		}
	}
}

func TestProjectContentsRespectPublishedWorkingCopyBoundary(t *testing.T) {
	st := openOntologyTestStore(t)
	firstMedia, err := st.UpsertMediaAsset(MediaAsset{Path: "images/live.jpg", OriginalName: "live.jpg", Title: "Live"})
	if err != nil {
		t.Fatal(err)
	}
	secondMedia, err := st.UpsertMediaAsset(MediaAsset{Path: "images/draft.jpg", OriginalName: "draft.jpg", Title: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.CreatePhotographFromMedia(firstMedia.ID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreatePhotographFromMedia(secondMedia.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(Project{Title: "Published study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: first.ResourceID}}); err != nil {
		t.Fatal(err)
	}

	project, err = st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	project.Publication.Lifecycle = LifecycleDraft
	project.Publication.Visibility = VisibilityPrivate
	project.WorkingCopy = true
	project.Title = "Working study"
	if _, err := st.UpdateProject(project.ID, project); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: second.ResourceID}}); err != nil {
		t.Fatal(err)
	}

	ownerItems := st.ProjectContentItems(project.ID, false)
	publicItems := st.ProjectContentItems(project.ID, true)
	if len(ownerItems) != 1 || ownerItems[0].ResourceID != second.ResourceID {
		t.Fatalf("owner contents = %#v", ownerItems)
	}
	if len(publicItems) != 1 || publicItems[0].ResourceID != first.ResourceID {
		t.Fatalf("public contents = %#v", publicItems)
	}

	working, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	working.Publication.Lifecycle = LifecyclePublished
	working.Publication.Visibility = VisibilityPublic
	working.WorkingCopy = false
	if _, err := st.UpdateProject(working.ID, working); err != nil {
		t.Fatal(err)
	}
	publicItems = st.ProjectContentItems(project.ID, true)
	if len(publicItems) != 1 || publicItems[0].ResourceID != second.ResourceID {
		t.Fatalf("published contents = %#v", publicItems)
	}
}

func TestProjectRevisionRestoresCapturedContents(t *testing.T) {
	st := openOntologyTestStore(t)
	firstMedia, _ := st.UpsertMediaAsset(MediaAsset{Path: "images/revision-first.jpg", OriginalName: "revision-first.jpg", Title: "First"})
	secondMedia, _ := st.UpsertMediaAsset(MediaAsset{Path: "images/revision-second.jpg", OriginalName: "revision-second.jpg", Title: "Second"})
	first, _ := st.CreatePhotographFromMedia(firstMedia.ID)
	second, _ := st.CreatePhotographFromMedia(secondMedia.ID)
	project, err := st.CreateProject(Project{Title: "Revision contents", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: first.ResourceID}}); err != nil {
		t.Fatal(err)
	}
	project.Title = "Revision contents changed"
	if _, err := st.UpdateProject(project.ID, project); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: second.ResourceID}}); err != nil {
		t.Fatal(err)
	}
	revisions := st.ProjectRevisions(project.ID)
	if len(revisions) == 0 || !revisions[0].ContentsCaptured {
		t.Fatalf("revisions = %#v", revisions)
	}
	if _, err := st.RestoreProjectRevision(project.ID, revisions[0].ID); err != nil {
		t.Fatal(err)
	}
	contents := st.ProjectContentItems(project.ID, false)
	if len(contents) != 1 || contents[0].ResourceID != first.ResourceID {
		t.Fatalf("restored contents = %#v", contents)
	}
}

func TestProjectContentsSurviveContentExportRestore(t *testing.T) {
	source := openOntologyTestStore(t)
	media, err := source.UpsertMediaAsset(MediaAsset{Path: "images/export-study.jpg", OriginalName: "export-study.jpg", Title: "Export study"})
	if err != nil {
		t.Fatal(err)
	}
	photograph, err := source.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := source.CreateProject(Project{Title: "Exported photo study", Slug: "exported-photo-study", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetProjectContents(project.ID, []ResourceMembership{{MemberResourceID: photograph.ResourceID}}); err != nil {
		t.Fatal(err)
	}

	target, err := Open(filepath.Join(t.TempDir(), "project-content-restore.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := target.RestoreContent(source.ContentExport()); err != nil {
		t.Fatal(err)
	}
	restored, _, err := target.ProjectBySlug("exported-photo-study")
	if err != nil {
		t.Fatal(err)
	}
	ownerContents := target.ProjectContentItems(restored.ID, false)
	publicContents := target.ProjectContentItems(restored.ID, true)
	if len(ownerContents) != 1 || ownerContents[0].ResourceID != photograph.ResourceID || ownerContents[0].Media == nil {
		t.Fatalf("restored owner contents = %#v", ownerContents)
	}
	if len(publicContents) != 1 || publicContents[0].ResourceID != photograph.ResourceID {
		t.Fatalf("restored public contents = %#v", publicContents)
	}
}

func TestLegacyProjectGroupMigratesOnlyThroughImporter(t *testing.T) {
	one, err := decodeLegacyProject([]byte(`{"id":1,"title":"One","type":"Document","status":"Draft","group":"Field studies"}`))
	if err != nil {
		t.Fatal(err)
	}
	two, err := decodeLegacyProject([]byte(`{"id":2,"title":"Two","type":"Collection","status":"Draft","group":"Field studies"}`))
	if err != nil {
		t.Fatal(err)
	}
	st := openOntologyTestStore(t)
	st.mu.Lock()
	st.database.Projects = []Project{one.Project, two.Project}
	st.database.NextProjectID = 3
	st.repairAndNormalize()
	changed := st.migrateLegacyGroupsLocked(map[int64]string{one.Project.ID: one.Group, two.Project.ID: two.Group})
	st.mu.Unlock()
	if !changed {
		t.Fatal("expected explicit legacy group migration")
	}
	collections := st.Collections(true)
	if len(collections) != 1 || collections[0].Title != "Field studies" {
		t.Fatalf("migrated collections = %#v", collections)
	}
	members := st.CollectionMemberItems(collections[0].ID)
	if len(members) != 2 {
		t.Fatalf("migrated collection members = %#v", members)
	}
	for _, project := range st.Projects() {
		if project.Type == "Collection" {
			t.Fatalf("legacy project type survived migration: %#v", project)
		}
	}
}
func TestCollectionsGroupCanonicalResourcesWithoutChangingAuthorship(t *testing.T) {
	st := openOntologyTestStore(t)
	project, err := st.CreateProject(Project{Title: "Winter Fields", Type: ProjectTypePhotographic, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	media, err := st.UpsertMediaAsset(MediaAsset{Path: "images/winter.jpg", OriginalName: "winter.jpg", Title: "Winter I"})
	if err != nil {
		t.Fatal(err)
	}
	photograph, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := st.CreateCollection(Collection{Title: "Possible exhibition", Description: "Working set", Purpose: CollectionPurposeWorkingSet})
	if err != nil {
		t.Fatal(err)
	}
	if collection.ResourceID == "" {
		t.Fatal("collection missing canonical resource id")
	}
	resource, ok := resourceByID(st.Resources(), collection.ResourceID)
	if !ok || resource.Kind != ResourceKindCollection || resource.SourceType != ResourceSourceCollection {
		t.Fatalf("collection resource = %#v found=%v", resource, ok)
	}
	members, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{
		{MemberResourceID: photograph.ResourceID},
		{MemberResourceID: project.ResourceID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 || members[0].Role != MembershipCollectionMember || members[1].Role != MembershipCollectionMember {
		t.Fatalf("collection memberships = %#v", members)
	}
	firstID, secondID := members[0].ID, members[1].ID
	reordered, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{
		{MemberResourceID: project.ResourceID},
		{MemberResourceID: photograph.ResourceID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(reordered) != 2 || reordered[0].ID != secondID || reordered[1].ID != firstID {
		t.Fatalf("reorder changed membership identity: before=%#v after=%#v", members, reordered)
	}
	items := st.CollectionMemberItems(collection.ID)
	if len(items) != 2 || items[0].Title != project.Title || items[1].Title != photograph.Title {
		t.Fatalf("resolved collection members = %#v", items)
	}
	if _, err := st.SetCollectionMembers(collection.ID, []ResourceMembership{{MemberResourceID: collection.ResourceID}}); err == nil {
		t.Fatal("expected self-membership to be rejected")
	}
}

func TestCollectionsArchiveAndRoundTripThroughExport(t *testing.T) {
	source := openOntologyTestStore(t)
	project, err := source.CreateProject(Project{Title: "Reference project", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := source.CreateCollection(Collection{Title: "Reference", Purpose: CollectionPurposeReference})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetCollectionMembers(collection.ID, []ResourceMembership{{MemberResourceID: project.ResourceID}}); err != nil {
		t.Fatal(err)
	}
	archived, err := source.SetCollectionArchived(collection.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !archived.Archived() {
		t.Fatal("collection was not archived")
	}
	exported := source.ContentExport()
	if exported.Version != ContentExportVersion || len(exported.Collections) != 1 {
		t.Fatalf("export = version %d collections %d", exported.Version, len(exported.Collections))
	}

	restored := openOntologyTestStore(t)
	if err := restored.RestoreContent(exported); err != nil {
		t.Fatal(err)
	}
	collections := restored.Collections(true)
	if len(collections) != 1 || collections[0].ResourceID != collection.ResourceID || !collections[0].Archived() || collections[0].MemberCount != 1 {
		t.Fatalf("restored collections = %#v", collections)
	}
	members := restored.CollectionMemberItems(collection.ID)
	if len(members) != 1 || members[0].ResourceID != project.ResourceID {
		t.Fatalf("restored collection members = %#v", members)
	}
}
