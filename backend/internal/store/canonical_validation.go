package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var canonicalMembershipRoles = map[string]struct{}{
	MembershipExhibitionProject: {},
	MembershipExhibitionItem:    {},
	MembershipProjectContent:    {},
	MembershipCollectionMember:  {},
}

func validateCanonicalProjectMutation(project Project) error {
	projectType, ok := CanonicalProjectType(project.Type)
	if !ok || projectType != project.Type {
		return fmt.Errorf("project type must be canonical, got %q", project.Type)
	}
	if profile := strings.TrimSpace(project.PresentationProfile); profile != "" {
		canonical, ok := CanonicalPresentationProfile(profile)
		if !ok || canonical != profile || !PresentationProfileAllowed(project.Type, profile) {
			return fmt.Errorf("project presentation must be canonical, got %q", project.PresentationProfile)
		}
	}
	for _, profile := range project.AlternatePresentations {
		canonical, ok := CanonicalPresentationProfile(profile)
		if !ok || canonical != profile || !PresentationProfileAllowed(project.Type, profile) {
			return fmt.Errorf("alternate presentation must be canonical, got %q", profile)
		}
	}
	if publicationStatePresent(project.Publication) {
		if err := validateCanonicalPublication(project.Publication); err != nil {
			return err
		}
	}
	if strings.Contains(project.Text, "/project-id/") || strings.Contains(project.Description, "/project-id/") {
		return errors.New("removed /project-id/ references are not accepted")
	}
	return nil
}

func validateCanonicalPublication(state PublicationState) error {
	switch state.Lifecycle {
	case LifecycleDraft, LifecyclePublished, LifecycleArchived:
	default:
		return fmt.Errorf("invalid publication lifecycle %q", state.Lifecycle)
	}
	switch state.Visibility {
	case VisibilityPublic, VisibilityUnlisted, VisibilityPrivate:
	default:
		return fmt.Errorf("invalid publication visibility %q", state.Visibility)
	}
	switch state.Availability {
	case "", AvailabilityOnline, AvailabilityOffline:
	default:
		return fmt.Errorf("invalid publication availability %q", state.Availability)
	}
	return nil
}

func validateCanonicalMembershipMetadata(label string, membership ResourceMembership) error {
	for _, removed := range []string{"spread", "note", "essay_note"} {
		if _, exists := membership.Metadata[removed]; exists {
			return fmt.Errorf("%s contains removed composition metadata %q", label, removed)
		}
	}
	return nil
}

func validateCanonicalProject(project Project) error {
	if strings.TrimSpace(project.ResourceID) == "" || strings.TrimSpace(project.ResourceName) == "" {
		return fmt.Errorf("project %d is missing canonical resource identity", project.ID)
	}
	projectType, ok := CanonicalProjectType(project.Type)
	if !ok || projectType != project.Type {
		return fmt.Errorf("project %d has non-canonical type %q", project.ID, project.Type)
	}
	if project.PresentationProfile == "" || !PresentationProfileAllowed(project.Type, project.PresentationProfile) {
		return fmt.Errorf("project %d has non-canonical presentation %q", project.ID, project.PresentationProfile)
	}
	seen := map[string]struct{}{project.PresentationProfile: {}}
	for _, profile := range project.AlternatePresentations {
		if !PresentationProfileAllowed(project.Type, profile) {
			return fmt.Errorf("project %d has non-canonical alternate presentation %q", project.ID, profile)
		}
		if _, duplicate := seen[profile]; duplicate {
			return fmt.Errorf("project %d repeats presentation %q", project.ID, profile)
		}
		seen[profile] = struct{}{}
	}
	if err := validateCanonicalPublication(project.Publication); err != nil {
		return fmt.Errorf("project %d: %w", project.ID, err)
	}
	if strings.Contains(project.Text, "/project-id/") || strings.Contains(project.Description, "/project-id/") {
		return fmt.Errorf("project %d contains removed /project-id/ reference", project.ID)
	}
	if project.PublishedVersion != nil {
		published := project.PublishedVersion
		publishedType, ok := CanonicalProjectType(published.Type)
		if !ok || publishedType != published.Type {
			return fmt.Errorf("project %d published snapshot has non-canonical type %q", project.ID, published.Type)
		}
		if published.PresentationProfile == "" || !PresentationProfileAllowed(published.Type, published.PresentationProfile) {
			return fmt.Errorf("project %d published snapshot has non-canonical presentation %q", project.ID, published.PresentationProfile)
		}
		seenPublished := map[string]struct{}{published.PresentationProfile: {}}
		for _, profile := range published.AlternatePresentations {
			if !PresentationProfileAllowed(published.Type, profile) {
				return fmt.Errorf("project %d published snapshot has non-canonical alternate presentation %q", project.ID, profile)
			}
			if _, duplicate := seenPublished[profile]; duplicate {
				return fmt.Errorf("project %d published snapshot repeats presentation %q", project.ID, profile)
			}
			seenPublished[profile] = struct{}{}
		}
		if err := validateCanonicalPublication(published.Publication); err != nil {
			return fmt.Errorf("project %d published snapshot: %w", project.ID, err)
		}
		for index, membership := range published.ContentMemberships {
			if err := validateCanonicalMembershipMetadata(fmt.Sprintf("project %d published membership %d", project.ID, index), membership); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCanonicalDatabase(db database) error {
	mediaByID := make(map[int64]MediaAsset, len(db.MediaAssets))
	for _, asset := range db.MediaAssets {
		mediaByID[asset.ID] = asset
	}
	for _, project := range db.Projects {
		if err := validateCanonicalProject(project); err != nil {
			return err
		}
		for _, image := range project.Images {
			if image.MediaID <= 0 {
				return fmt.Errorf("project %d image %q is missing canonical media identity", project.ID, image.ID)
			}
			asset, ok := mediaByID[image.MediaID]
			if !ok {
				return fmt.Errorf("project %d image %q references missing media asset %d", project.ID, image.ID, image.MediaID)
			}
			if strings.TrimPrefix(strings.TrimSpace(image.Path), "/") != strings.TrimPrefix(strings.TrimSpace(asset.Path), "/") {
				return fmt.Errorf("project %d image %q media path disagrees with media asset %d", project.ID, image.ID, image.MediaID)
			}
		}
	}
	for _, revision := range db.ProjectRevisions {
		if err := validateCanonicalProject(revision.Snapshot); err != nil {
			return fmt.Errorf("project revision %d: %w", revision.ID, err)
		}
		for index, membership := range revision.ContentMemberships {
			if err := validateCanonicalMembershipMetadata(fmt.Sprintf("project revision %d membership %d", revision.ID, index), membership); err != nil {
				return err
			}
		}
	}
	for _, exhibition := range db.Exhibitions {
		if err := validateCanonicalPublication(exhibition.Publication); err != nil {
			return fmt.Errorf("exhibition %d: %w", exhibition.ID, err)
		}
	}
	for _, collection := range db.Collections {
		purpose, ok := CanonicalCollectionPurpose(collection.Purpose)
		if !ok || purpose != collection.Purpose {
			return fmt.Errorf("collection %d has non-canonical purpose %q", collection.ID, collection.Purpose)
		}
	}
	for _, relationship := range db.ResourceRelationships {
		kind, ok := CanonicalRelationshipType(relationship.Type)
		if !ok || kind != relationship.Type {
			return fmt.Errorf("relationship %d has non-canonical type %q", relationship.ID, relationship.Type)
		}
	}
	for _, membership := range db.ResourceMemberships {
		if _, ok := canonicalMembershipRoles[membership.Role]; !ok {
			return fmt.Errorf("membership %d has non-canonical role %q", membership.ID, membership.Role)
		}
		if err := validateCanonicalMembershipMetadata(fmt.Sprintf("membership %d", membership.ID), membership); err != nil {
			return err
		}
	}
	for _, setting := range db.HouseNodeSettings {
		if legacyHouseID(setting.NodeID) {
			return fmt.Errorf("house node %q uses removed legacy identity", setting.NodeID)
		}
	}
	for _, setting := range db.HouseOrbitSettings {
		if legacyHouseID(setting.NodeID) || legacyHouseID(setting.CompanionID) {
			return fmt.Errorf("house orbit %q uses removed legacy identity", setting.NodeID)
		}
	}
	for _, setting := range db.HouseEdgeSettings {
		parts := strings.SplitN(setting.EdgeID, "|", 3)
		if len(parts) >= 2 && (legacyHouseID(parts[0]) || legacyHouseID(parts[1])) {
			return fmt.Errorf("house edge %q uses removed legacy identity", setting.EdgeID)
		}
	}
	for _, issue := range scanOntology(databaseOntologySnapshot(db)) {
		if issue.Severity == "error" {
			return fmt.Errorf("ontology %s (%s %s): %s", issue.Code, issue.Entity, issue.EntityID, issue.Message)
		}
	}
	return nil
}

func legacyHouseID(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(value, "project:") || strings.HasPrefix(value, "exhibition:")
}

// validateCanonicalPayloads rejects removed serialized vocabulary rather than
// silently ignoring it through encoding/json. The runtime can therefore trust
// that the canonical storage marker means canonical data, not merely a version label.
func (s *sqliteState) validateCanonicalPayloads() error {
	for _, table := range []string{"projects", "exhibitions", "project_revisions"} {
		rows, err := s.queryTextRows("SELECT payload_json FROM " + table)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if len(row) == 0 {
				continue
			}
			var value any
			if err := json.Unmarshal([]byte(sqliteString(row[0])), &value); err != nil {
				return fmt.Errorf("decode %s canonical payload: %w", table, err)
			}
			if key, ok := findRemovedVocabulary(value); ok {
				return fmt.Errorf("%s payload contains removed field %q", table, key)
			}
		}
	}
	return nil
}

func findRemovedVocabulary(value any) (string, bool) {
	removed := map[string]struct{}{
		"status": {}, "collection_view": {}, "group": {}, "image_path": {}, "image_paths": {},
		"essay_note": {},
	}
	var walk func(any) (string, bool)
	walk = func(current any) (string, bool) {
		switch typed := current.(type) {
		case map[string]any:
			for key, child := range typed {
				if _, bad := removed[strings.ToLower(strings.TrimSpace(key))]; bad {
					return key, true
				}
				if found, ok := walk(child); ok {
					return found, true
				}
			}
		case []any:
			for _, child := range typed {
				if found, ok := walk(child); ok {
					return found, true
				}
			}
		}
		return "", false
	}
	return walk(value)
}
