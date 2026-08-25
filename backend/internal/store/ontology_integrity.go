package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const ContentExportVersion = 12

type OntologyIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Entity   string `json:"entity"`
	EntityID string `json:"entity_id,omitempty"`
	Message  string `json:"message"`
}

type OntologyDiagnostics struct {
	Healthy   bool            `json:"healthy"`
	CheckedAt time.Time       `json:"checked_at"`
	Counts    map[string]int  `json:"counts"`
	Issues    []OntologyIssue `json:"issues"`
}

type ArchiveIntegrity struct {
	Resources      int    `json:"resources"`
	Relationships  int    `json:"relationships"`
	Memberships    int    `json:"memberships"`
	Photographs    int    `json:"photographs"`
	Collections    int    `json:"collections"`
	Publications   int    `json:"publications"`
	OntologySHA256 string `json:"ontology_sha256"`
}

type ontologyPublicationDigest struct {
	ResourceID  string           `json:"resource_id"`
	Publication PublicationState `json:"publication"`
}

type ontologySnapshot struct {
	Projects              []Project
	Exhibitions           []Exhibition
	Photographs           []Photograph
	Collections           []Collection
	MediaAssets           []MediaAsset
	Resources             []Resource
	ResourceRelationships []ResourceRelationship
	ResourceMemberships   []ResourceMembership
}

func databaseOntologySnapshot(db database) ontologySnapshot {
	return ontologySnapshot{
		Projects: db.Projects, Exhibitions: db.Exhibitions, Photographs: db.Photographs,
		Collections: db.Collections, MediaAssets: db.MediaAssets, Resources: db.Resources,
		ResourceRelationships: db.ResourceRelationships, ResourceMemberships: db.ResourceMemberships,
	}
}

func exportOntologySnapshot(content ContentExport) ontologySnapshot {
	return ontologySnapshot{
		Projects: content.Projects, Exhibitions: content.Exhibitions, Photographs: content.Photographs,
		Collections: content.Collections, MediaAssets: content.MediaAssets, Resources: content.Resources,
		ResourceRelationships: content.ResourceRelationships, ResourceMemberships: content.ResourceMemberships,
	}
}

func ontologyPublications(snapshot ontologySnapshot) []ontologyPublicationDigest {
	out := make([]ontologyPublicationDigest, 0, len(snapshot.Projects)+len(snapshot.Exhibitions))
	for _, project := range snapshot.Projects {
		out = append(out, ontologyPublicationDigest{ResourceID: strings.TrimSpace(project.ResourceID), Publication: normalizePublicationState(project.Publication)})
	}
	for _, exhibition := range snapshot.Exhibitions {
		out = append(out, ontologyPublicationDigest{ResourceID: strings.TrimSpace(exhibition.ResourceID), Publication: normalizePublicationState(exhibition.Publication)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ResourceID < out[j].ResourceID })
	return out
}

func ontologyDigest(snapshot ontologySnapshot) (string, error) {
	resources := append([]Resource(nil), snapshot.Resources...)
	relationships := append([]ResourceRelationship(nil), snapshot.ResourceRelationships...)
	memberships := append([]ResourceMembership(nil), snapshot.ResourceMemberships...)
	photographs := append([]Photograph(nil), snapshot.Photographs...)
	collections := append([]Collection(nil), snapshot.Collections...)
	sort.Slice(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
	sort.Slice(relationships, func(i, j int) bool { return relationships[i].ID < relationships[j].ID })
	sort.Slice(memberships, func(i, j int) bool { return memberships[i].ID < memberships[j].ID })
	sort.Slice(photographs, func(i, j int) bool { return photographs[i].ID < photographs[j].ID })
	sort.Slice(collections, func(i, j int) bool { return collections[i].ID < collections[j].ID })
	payload := struct {
		Resources     []Resource                  `json:"resources"`
		Relationships []ResourceRelationship      `json:"relationships"`
		Memberships   []ResourceMembership        `json:"memberships"`
		Photographs   []Photograph                `json:"photographs"`
		Collections   []Collection                `json:"collections"`
		Publications  []ontologyPublicationDigest `json:"publications"`
	}{resources, relationships, memberships, photographs, collections, ontologyPublications(snapshot)}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func archiveIntegrity(snapshot ontologySnapshot) (ArchiveIntegrity, error) {
	digest, err := ontologyDigest(snapshot)
	if err != nil {
		return ArchiveIntegrity{}, err
	}
	return ArchiveIntegrity{
		Resources: len(snapshot.Resources), Relationships: len(snapshot.ResourceRelationships), Memberships: len(snapshot.ResourceMemberships),
		Photographs: len(snapshot.Photographs), Collections: len(snapshot.Collections), Publications: len(ontologyPublications(snapshot)), OntologySHA256: digest,
	}, nil
}

func expectedResourceKind(sourceType string, sourceID int64, snapshot ontologySnapshot) (string, bool) {
	switch sourceType {
	case ResourceSourceProject:
		for _, item := range snapshot.Projects {
			if item.ID == sourceID {
				return resourceKindForProject(item), true
			}
		}
	case ResourceSourceExhibition:
		for _, item := range snapshot.Exhibitions {
			if item.ID == sourceID {
				return ResourceKindExhibition, true
			}
		}
	case ResourceSourcePhotograph:
		for _, item := range snapshot.Photographs {
			if item.ID == sourceID {
				return ResourceKindPhotograph, true
			}
		}
	case ResourceSourceCollection:
		for _, item := range snapshot.Collections {
			if item.ID == sourceID {
				return ResourceKindCollection, true
			}
		}
	}
	return "", false
}

func resourceIDForSource(sourceType string, sourceID int64, snapshot ontologySnapshot) string {
	for _, resource := range snapshot.Resources {
		if resource.SourceType == sourceType && resource.SourceID == sourceID {
			return resource.ID
		}
	}
	return ""
}

func scanOntology(snapshot ontologySnapshot) []OntologyIssue {
	issues := make([]OntologyIssue, 0)
	add := func(code, severity, entity, id, message string) {
		issues = append(issues, OntologyIssue{Code: code, Severity: severity, Entity: entity, EntityID: id, Message: message})
	}
	resources := make(map[string]Resource, len(snapshot.Resources))
	sources := make(map[string]string, len(snapshot.Resources))
	for _, resource := range snapshot.Resources {
		id := strings.TrimSpace(resource.ID)
		if id == "" {
			add("resource-id-empty", "error", "resource", "", "resource has an empty canonical id")
			continue
		}
		if _, exists := resources[id]; exists {
			add("resource-id-duplicate", "error", "resource", id, "canonical resource id is duplicated")
			continue
		}
		resources[id] = resource
		sourceKey := fmt.Sprintf("%s:%d", resource.SourceType, resource.SourceID)
		if previous, exists := sources[sourceKey]; exists {
			add("resource-source-duplicate", "error", "resource", id, "source is already represented by "+previous)
		} else {
			sources[sourceKey] = id
		}
		expectedKind, exists := expectedResourceKind(resource.SourceType, resource.SourceID, snapshot)
		if !exists {
			add("resource-source-missing", "error", "resource", id, "canonical resource points to a missing source record")
		} else if resource.Kind != expectedKind {
			add("resource-kind-mismatch", "error", "resource", id, fmt.Sprintf("resource kind %q does not match source kind %q", resource.Kind, expectedKind))
		}
	}
	for _, project := range snapshot.Projects {
		if strings.TrimSpace(project.ResourceID) == "" || resourceIDForSource(ResourceSourceProject, project.ID, snapshot) != project.ResourceID {
			add("project-resource-missing", "error", "project", fmt.Sprintf("%d", project.ID), "project is not backed by its canonical resource")
		}
	}
	for _, exhibition := range snapshot.Exhibitions {
		if strings.TrimSpace(exhibition.ResourceID) == "" || resourceIDForSource(ResourceSourceExhibition, exhibition.ID, snapshot) != exhibition.ResourceID {
			add("exhibition-resource-missing", "error", "exhibition", fmt.Sprintf("%d", exhibition.ID), "exhibition is not backed by its canonical resource")
		}
	}
	mediaIDs := make(map[int64]struct{}, len(snapshot.MediaAssets))
	for _, media := range snapshot.MediaAssets {
		mediaIDs[media.ID] = struct{}{}
	}
	for _, photograph := range snapshot.Photographs {
		if strings.TrimSpace(photograph.ResourceID) == "" || resourceIDForSource(ResourceSourcePhotograph, photograph.ID, snapshot) != photograph.ResourceID {
			add("photograph-resource-missing", "error", "photograph", fmt.Sprintf("%d", photograph.ID), "photograph is not backed by its canonical resource")
		}
		if _, exists := mediaIDs[photograph.MediaID]; !exists {
			add("photograph-media-missing", "error", "photograph", photograph.ResourceID, fmt.Sprintf("photograph references missing media %d", photograph.MediaID))
		}
	}
	for _, collection := range snapshot.Collections {
		if strings.TrimSpace(collection.ResourceID) == "" || resourceIDForSource(ResourceSourceCollection, collection.ID, snapshot) != collection.ResourceID {
			add("collection-resource-missing", "error", "collection", fmt.Sprintf("%d", collection.ID), "collection is not backed by its canonical resource")
		}
	}

	relSeen := map[string]int64{}
	for _, relationship := range snapshot.ResourceRelationships {
		if _, exists := resources[relationship.SourceResourceID]; !exists {
			add("relationship-source-missing", "error", "relationship", fmt.Sprintf("%d", relationship.ID), "relationship source resource is missing")
		}
		if _, exists := resources[relationship.TargetResourceID]; !exists {
			add("relationship-target-missing", "error", "relationship", fmt.Sprintf("%d", relationship.ID), "relationship target resource is missing")
		}
		if relationship.SourceResourceID == relationship.TargetResourceID && relationship.SourceResourceID != "" {
			add("relationship-self-reference", "error", "relationship", fmt.Sprintf("%d", relationship.ID), "relationship points a resource to itself")
		}
		if canonical, ok := CanonicalRelationshipType(relationship.Type); !ok || canonical != relationship.Type {
			add("relationship-type-invalid", "error", "relationship", fmt.Sprintf("%d", relationship.ID), "relationship type is not canonical")
		}
		key := relationshipKey(relationship)
		if previous, exists := relSeen[key]; exists {
			add("relationship-duplicate", "warning", "relationship", fmt.Sprintf("%d", relationship.ID), fmt.Sprintf("duplicates relationship %d", previous))
		} else {
			relSeen[key] = relationship.ID
		}
	}

	membershipRoles := map[string]struct{}{MembershipExhibitionProject: {}, MembershipExhibitionItem: {}, MembershipProjectContent: {}, MembershipCollectionMember: {}}
	membershipSeen := map[string]int64{}
	positions := map[string]map[int]int64{}
	for _, membership := range snapshot.ResourceMemberships {
		container, containerOK := resources[membership.ContainerResourceID]
		member, memberOK := resources[membership.MemberResourceID]
		if !containerOK {
			add("membership-container-missing", "error", "membership", fmt.Sprintf("%d", membership.ID), "membership container resource is missing")
		}
		if !memberOK {
			add("membership-member-missing", "error", "membership", fmt.Sprintf("%d", membership.ID), "membership member resource is missing")
		}
		if membership.ContainerResourceID == membership.MemberResourceID && membership.ContainerResourceID != "" {
			add("membership-self-reference", "error", "membership", fmt.Sprintf("%d", membership.ID), "resource cannot contain itself")
		}
		if _, ok := membershipRoles[membership.Role]; !ok {
			add("membership-role-invalid", "error", "membership", fmt.Sprintf("%d", membership.ID), "membership role is not canonical")
		}
		if containerOK && memberOK && container.Kind == ResourceKindCollection && member.Kind == ResourceKindCollection {
			add("collection-nesting", "error", "membership", fmt.Sprintf("%d", membership.ID), "collections may not contain collections")
		}
		key := membershipKey(membership)
		if previous, exists := membershipSeen[key]; exists {
			add("membership-duplicate", "warning", "membership", fmt.Sprintf("%d", membership.ID), fmt.Sprintf("duplicates membership %d", previous))
		} else {
			membershipSeen[key] = membership.ID
		}
		if membership.Position > 0 {
			positionKey := membership.ContainerResourceID + "\x00" + membership.Role
			if positions[positionKey] == nil {
				positions[positionKey] = map[int]int64{}
			}
			if previous, exists := positions[positionKey][membership.Position]; exists {
				add("membership-position-duplicate", "warning", "membership", fmt.Sprintf("%d", membership.ID), fmt.Sprintf("shares position %d with membership %d", membership.Position, previous))
			} else {
				positions[positionKey][membership.Position] = membership.ID
			}
		}
	}
	for _, project := range snapshot.Projects {
		if project.PublishedVersion == nil {
			continue
		}
		for _, membership := range project.PublishedVersion.ContentMemberships {
			if _, exists := resources[membership.MemberResourceID]; !exists {
				add("published-membership-member-missing", "error", "project", project.ResourceID, "published Project contents reference a missing resource")
			}
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity < issues[j].Severity
		}
		if issues[i].Code != issues[j].Code {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].EntityID < issues[j].EntityID
	})
	return issues
}

func (s *Store) OntologyDiagnostics() OntologyDiagnostics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := databaseOntologySnapshot(s.database)
	issues := scanOntology(snapshot)
	if violations, err := s.sqlite.foreignKeyViolations(); err != nil {
		issues = append(issues, OntologyIssue{Code: "sqlite-foreign-key-check", Severity: "error", Entity: "database", Message: err.Error()})
	} else {
		for _, violation := range violations {
			issues = append(issues, OntologyIssue{Code: "sqlite-foreign-key-violation", Severity: "error", Entity: violation.Table, EntityID: violation.RowID, Message: "references missing parent table " + violation.Parent})
		}
	}
	counts := map[string]int{
		"resources": len(snapshot.Resources), "relationships": len(snapshot.ResourceRelationships), "memberships": len(snapshot.ResourceMemberships),
		"projects": len(snapshot.Projects), "exhibitions": len(snapshot.Exhibitions), "photographs": len(snapshot.Photographs), "collections": len(snapshot.Collections),
		"publications": len(ontologyPublications(snapshot)), "errors": 0, "warnings": 0,
	}
	for _, issue := range issues {
		if issue.Severity == "error" {
			counts["errors"]++
		} else {
			counts["warnings"]++
		}
	}
	return OntologyDiagnostics{Healthy: counts["errors"] == 0, CheckedAt: time.Now().UTC(), Counts: counts, Issues: issues}
}

func ValidateContentExport(content ContentExport) error {
	if content.Version != ContentExportVersion {
		return fmt.Errorf("archive version %d is not canonical v%d; migrate it explicitly before restore", content.Version, ContentExportVersion)
	}
	snapshot := exportOntologySnapshot(content)
	issues := scanOntology(snapshot)
	for _, issue := range issues {
		if issue.Severity == "error" {
			return fmt.Errorf("archive ontology integrity: %s (%s %s): %s", issue.Code, issue.Entity, issue.EntityID, issue.Message)
		}
	}
	expected, err := archiveIntegrity(snapshot)
	if err != nil {
		return err
	}
	if content.Integrity.Resources != expected.Resources || content.Integrity.Relationships != expected.Relationships || content.Integrity.Memberships != expected.Memberships || content.Integrity.Photographs != expected.Photographs || content.Integrity.Collections != expected.Collections || content.Integrity.Publications != expected.Publications {
		return errors.New("archive ontology integrity counts do not match manifest")
	}
	if strings.TrimSpace(content.Integrity.OntologySHA256) == "" || !strings.EqualFold(content.Integrity.OntologySHA256, expected.OntologySHA256) {
		return errors.New("archive ontology integrity fingerprint does not match manifest")
	}
	return nil
}
