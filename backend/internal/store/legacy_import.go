package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Everything in this file is invoked only by the explicit `neworigami migrate`
// command. The running v7 server never decodes or normalizes these historical
// representations.

type legacyProjectEnvelope struct {
	Status         string    `json:"status"`
	PublishAt      time.Time `json:"publish_at"`
	ImagePath      string    `json:"image_path"`
	ImagePaths     []string  `json:"image_paths"`
	CollectionView string    `json:"collection_view"`
	Group          string    `json:"group"`
}

type legacyProjectDecoded struct {
	Project Project
	Group   string
}

func legacyPublicationState(status string, publishAt time.Time, applicationStatus string) PublicationState {
	state := PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft":
		state.Lifecycle, state.Visibility = LifecycleDraft, VisibilityPrivate
	case "scheduled":
		state.Lifecycle, state.Visibility, state.PublishAt = LifecycleDraft, VisibilityPublic, timePtr(publishAt)
	case "unlisted":
		state.Visibility = VisibilityUnlisted
	case "archived":
		state.Lifecycle = LifecycleArchived
	case "published", "":
	default:
		state.Lifecycle, state.Visibility = LifecycleDraft, VisibilityPrivate
	}
	switch strings.ToLower(strings.TrimSpace(applicationStatus)) {
	case ApplicationStatusOnline, ApplicationStatusStarting:
		state.Availability = AvailabilityOnline
	case ApplicationStatusOffline, ApplicationStatusUnavailable:
		state.Availability = AvailabilityOffline
	}
	return normalizePublicationState(state)
}

func legacyPresentationProfile(profile, collectionView string) string {
	value := strings.ToLower(strings.TrimSpace(profile))
	switch value {
	case "sequence":
		return PresentationSlideshow
	case "spreads", "essay", "interspersed":
		return PresentationVertical
	case "":
		switch strings.ToLower(strings.TrimSpace(collectionView)) {
		case "vertical", "interspersed":
			return PresentationVertical
		case "grid":
			return PresentationGrid
		case "contactsheet", "contact-sheet", "contact sheet":
			return PresentationContactSheet
		case "slideshow":
			return PresentationSlideshow
		}
	}
	return value
}

func migrateLegacyPresentationList(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		canonical := legacyPresentationProfile(value, "")
		if _, ok := presentationProfiles[canonical]; !ok || canonical == "" {
			continue
		}
		if _, duplicate := seen[canonical]; duplicate {
			continue
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	return out
}

func decodeLegacyProject(data []byte) (legacyProjectDecoded, error) {
	type projectAlias Project
	var current projectAlias
	if err := json.Unmarshal(data, &current); err != nil {
		return legacyProjectDecoded{}, err
	}
	var legacy legacyProjectEnvelope
	if err := json.Unmarshal(data, &legacy); err != nil {
		return legacyProjectDecoded{}, err
	}
	project := Project(current)
	if strings.EqualFold(strings.TrimSpace(project.Type), "Collection") {
		project.Type = ProjectTypePhotographic
	}
	project.PresentationProfile = legacyPresentationProfile(project.PresentationProfile, legacy.CollectionView)
	project.AlternatePresentations = migrateLegacyPresentationList(project.AlternatePresentations)
	if !publicationStatePresent(project.Publication) {
		project.Publication = legacyPublicationState(legacy.Status, legacy.PublishAt, project.ApplicationStatus)
	}
	if len(project.Images) == 0 {
		paths := make([]string, 0, len(legacy.ImagePaths)+1)
		if path := strings.TrimSpace(legacy.ImagePath); path != "" {
			paths = append(paths, path)
		}
		paths = append(paths, legacy.ImagePaths...)
		seen := map[string]struct{}{}
		for _, path := range paths {
			path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "/"))
			if path == "" {
				continue
			}
			if _, duplicate := seen[path]; duplicate {
				continue
			}
			seen[path] = struct{}{}
			project.Images = append(project.Images, ProjectImage{Path: path})
		}
	}
	var wrapper struct {
		PublishedVersion json.RawMessage `json:"published_version"`
	}
	if err := json.Unmarshal(data, &wrapper); err == nil && len(wrapper.PublishedVersion) > 0 && string(wrapper.PublishedVersion) != "null" {
		published, err := decodeLegacyProjectPublication(wrapper.PublishedVersion)
		if err != nil {
			return legacyProjectDecoded{}, err
		}
		project.PublishedVersion = &published
	}
	return legacyProjectDecoded{Project: project, Group: strings.TrimSpace(legacy.Group)}, nil
}

func decodeLegacyProjectPublication(data []byte) (ProjectPublication, error) {
	type publicationAlias ProjectPublication
	var current publicationAlias
	if err := json.Unmarshal(data, &current); err != nil {
		return ProjectPublication{}, err
	}
	var legacy struct {
		CollectionView string `json:"collection_view"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return ProjectPublication{}, err
	}
	publication := ProjectPublication(current)
	if strings.EqualFold(strings.TrimSpace(publication.Type), "Collection") {
		publication.Type = ProjectTypePhotographic
	}
	publication.PresentationProfile = legacyPresentationProfile(publication.PresentationProfile, legacy.CollectionView)
	publication.AlternatePresentations = migrateLegacyPresentationList(publication.AlternatePresentations)
	if !publicationStatePresent(publication.Publication) {
		publication.Publication = normalizePublicationState(PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic})
	}
	for index := range publication.ContentMemberships {
		publication.ContentMemberships[index].Metadata = migrateLegacyCompositionMetadata(publication.ContentMemberships[index].Metadata)
	}
	return publication, nil
}

func decodeLegacyProjectRevision(data []byte) (ProjectRevision, error) {
	var envelope struct {
		ID                 int64                `json:"id"`
		ProjectID          int64                `json:"project_id"`
		Label              string               `json:"label"`
		Snapshot           json.RawMessage      `json:"snapshot"`
		ContentsCaptured   bool                 `json:"contents_captured,omitempty"`
		ContentMemberships []ResourceMembership `json:"content_memberships,omitempty"`
		CreatedAt          time.Time            `json:"created_at"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return ProjectRevision{}, err
	}
	var snapshot Project
	if len(envelope.Snapshot) > 0 && string(envelope.Snapshot) != "null" {
		decoded, err := decodeLegacyProject(envelope.Snapshot)
		if err != nil {
			return ProjectRevision{}, err
		}
		snapshot = decoded.Project
	}
	for index := range envelope.ContentMemberships {
		envelope.ContentMemberships[index].Metadata = migrateLegacyCompositionMetadata(envelope.ContentMemberships[index].Metadata)
	}
	return ProjectRevision{
		ID: envelope.ID, ProjectID: envelope.ProjectID, Label: envelope.Label, Snapshot: snapshot,
		ContentsCaptured: envelope.ContentsCaptured, ContentMemberships: envelope.ContentMemberships, CreatedAt: envelope.CreatedAt,
	}, nil
}

func decodeLegacyExhibition(data []byte) (Exhibition, error) {
	type exhibitionAlias Exhibition
	var current exhibitionAlias
	if err := json.Unmarshal(data, &current); err != nil {
		return Exhibition{}, err
	}
	var legacy struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return Exhibition{}, err
	}
	exhibition := Exhibition(current)
	if !publicationStatePresent(exhibition.Publication) {
		exhibition.Publication = legacyPublicationState(legacy.Status, time.Time{}, "")
	}
	return exhibition, nil
}

func legacyRelationshipType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "previous":
		return RelationshipFollows
	case "next":
		return RelationshipPrecedes
	case "child-of":
		return RelationshipChildOf
	case "related":
		return RelationshipRelatedTo
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func (s *Store) migrateLegacyGroupsLocked(groups map[int64]string) bool {
	changed := false
	now := time.Now().UTC()
	byTitle := map[string]int{}
	for index := range s.database.Collections {
		key := strings.ToLower(strings.TrimSpace(s.database.Collections[index].Title))
		if key != "" {
			byTitle[key] = index
		}
	}
	for _, project := range s.database.Projects {
		group := strings.TrimSpace(groups[project.ID])
		if group == "" {
			continue
		}
		key := strings.ToLower(group)
		collectionIndex, exists := byTitle[key]
		if !exists {
			id := s.database.NextCollectionID
			if id < 1 {
				id = 1
			}
			s.database.NextCollectionID = id + 1
			collection := Collection{ID: id, ResourceID: defaultResourceID(ResourceSourceCollection, id), Title: group, Description: "Migrated from the pre-v7 Project group field.", Purpose: CollectionPurposeWorkingSet, CreatedAt: now, UpdatedAt: now}
			s.database.Collections = append(s.database.Collections, collection)
			collectionIndex = len(s.database.Collections) - 1
			byTitle[key] = collectionIndex
			s.ensureCollectionResourceLocked(&s.database.Collections[collectionIndex])
			changed = true
		}
		collection := s.database.Collections[collectionIndex]
		if project.ResourceID == "" {
			continue
		}
		duplicate := false
		for _, membership := range s.database.ResourceMemberships {
			if membership.ContainerResourceID == collection.ResourceID && membership.MemberResourceID == project.ResourceID && membership.Role == MembershipCollectionMember {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		s.database.ResourceMemberships = append(s.database.ResourceMemberships, ResourceMembership{ID: s.database.NextMembershipID, ContainerResourceID: collection.ResourceID, MemberResourceID: project.ResourceID, Role: MembershipCollectionMember, Position: len(s.database.ResourceMemberships) + 1, ManagedBy: "migration", CreatedAt: now, UpdatedAt: now})
		s.database.NextMembershipID++
		changed = true
	}
	return changed
}

var legacyProjectIDLink = regexp.MustCompile(`/project-id/([0-9]+)`)
var legacyNumericProjectRef = regexp.MustCompile(`\[\[project:([0-9]+)(\|[^\]]+)?\]\]`)

func migrateLegacyProjectReferences(text string, projects []Project) string {
	byID := make(map[int64]Project, len(projects))
	for _, project := range projects {
		byID[project.ID] = project
	}
	text = legacyProjectIDLink.ReplaceAllStringFunc(text, func(match string) string {
		parts := legacyProjectIDLink.FindStringSubmatch(match)
		id, _ := strconv.ParseInt(parts[1], 10, 64)
		project, ok := byID[id]
		if !ok {
			return match
		}
		base := "/projects/"
		if project.Type == ProjectTypeArticle {
			base = "/articles/"
		}
		return base + project.ResourceName
	})
	text = legacyNumericProjectRef.ReplaceAllStringFunc(text, func(match string) string {
		parts := legacyNumericProjectRef.FindStringSubmatch(match)
		id, _ := strconv.ParseInt(parts[1], 10, 64)
		project, ok := byID[id]
		if !ok {
			return match
		}
		return "[[project:" + project.ResourceName + parts[2] + "]]"
	})
	return text
}

func migrateLegacyCompositionMetadata(metadata map[string]string) map[string]string {
	if len(metadata) == 0 {
		return metadata
	}
	out := cloneStringMap(metadata)
	if out["spread_id"] == "" && strings.TrimSpace(out["spread"]) != "" {
		out["spread_id"] = "spread-" + strings.TrimSpace(out["spread"])
	}
	if out["spread_note"] == "" {
		out["spread_note"] = strings.TrimSpace(out["note"])
	}
	delete(out, "spread")
	delete(out, "note")
	delete(out, "essay_note")
	return normalizedStringMap(out)
}

func migrateLegacyHouseResourceID(db database, nodeID string) string {
	nodeID = strings.TrimSpace(nodeID)
	var sourceType, rawID string
	switch {
	case strings.HasPrefix(nodeID, "project:"):
		sourceType, rawID = ResourceSourceProject, strings.TrimPrefix(nodeID, "project:")
	case strings.HasPrefix(nodeID, "exhibition:"):
		sourceType, rawID = ResourceSourceExhibition, strings.TrimPrefix(nodeID, "exhibition:")
	default:
		return nodeID
	}
	sourceID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || sourceID <= 0 {
		return nodeID
	}
	for _, resource := range db.Resources {
		if resource.SourceType == sourceType && resource.SourceID == sourceID {
			return resource.ID
		}
	}
	return nodeID
}

func migrateLegacyHouseIDs(db *database) {
	for index := range db.HouseNodeSettings {
		db.HouseNodeSettings[index].NodeID = migrateLegacyHouseResourceID(*db, db.HouseNodeSettings[index].NodeID)
	}
	for index := range db.HouseEdgeSettings {
		parts := strings.SplitN(db.HouseEdgeSettings[index].EdgeID, "|", 3)
		if len(parts) == 3 {
			parts[0] = migrateLegacyHouseResourceID(*db, parts[0])
			parts[1] = migrateLegacyHouseResourceID(*db, parts[1])
			db.HouseEdgeSettings[index].EdgeID = strings.Join(parts, "|")
		}
	}
	for index := range db.HouseOrbitSettings {
		db.HouseOrbitSettings[index].NodeID = migrateLegacyHouseResourceID(*db, db.HouseOrbitSettings[index].NodeID)
		db.HouseOrbitSettings[index].CompanionID = migrateLegacyHouseResourceID(*db, db.HouseOrbitSettings[index].CompanionID)
	}
}

func decodeLegacyDatabaseJSON(data []byte) (database, map[int64]string, error) {
	var db database
	if err := json.Unmarshal(data, &db); err != nil {
		return database{}, nil, err
	}
	var raw struct {
		Projects         []json.RawMessage `json:"projects"`
		Exhibitions      []json.RawMessage `json:"exhibitions"`
		ProjectRevisions []json.RawMessage `json:"project_revisions"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return database{}, nil, err
	}
	groups := map[int64]string{}
	db.Projects = make([]Project, 0, len(raw.Projects))
	for _, payload := range raw.Projects {
		decoded, err := decodeLegacyProject(payload)
		if err != nil {
			return database{}, nil, fmt.Errorf("decode legacy project: %w", err)
		}
		db.Projects = append(db.Projects, decoded.Project)
		if decoded.Group != "" {
			groups[decoded.Project.ID] = decoded.Group
		}
	}
	db.Exhibitions = make([]Exhibition, 0, len(raw.Exhibitions))
	for _, payload := range raw.Exhibitions {
		exhibition, err := decodeLegacyExhibition(payload)
		if err != nil {
			return database{}, nil, fmt.Errorf("decode legacy exhibition: %w", err)
		}
		db.Exhibitions = append(db.Exhibitions, exhibition)
	}
	db.ProjectRevisions = make([]ProjectRevision, 0, len(raw.ProjectRevisions))
	for _, payload := range raw.ProjectRevisions {
		revision, err := decodeLegacyProjectRevision(payload)
		if err != nil {
			return database{}, nil, fmt.Errorf("decode legacy project revision: %w", err)
		}
		db.ProjectRevisions = append(db.ProjectRevisions, revision)
	}
	return db, groups, nil
}
