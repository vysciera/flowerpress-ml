package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	ResourceKindProject    = "project"
	ResourceKindArticle    = "article"
	ResourceKindArtifact   = "artifact"
	ResourceKindExhibition = "exhibition"
	ResourceKindPhotograph = "photograph"
	ResourceKindCollection = "collection"

	ResourceSourceProject    = "project"
	ResourceSourceExhibition = "exhibition"
	ResourceSourcePhotograph = "photograph"
	ResourceSourceCollection = "collection"

	RelationshipChildOf     = "child_of"
	RelationshipFollows     = "follows"
	RelationshipPrecedes    = "precedes"
	RelationshipRelatedTo   = "related_to"
	RelationshipReferences  = "references"
	RelationshipDocuments   = "documents"
	RelationshipDerivedFrom = "derived_from"
	RelationshipCompanionTo = "companion_to"
	RelationshipPartOf      = "part_of"

	MembershipExhibitionProject = "exhibition_project"
	MembershipExhibitionItem    = "exhibition_item"
	MembershipProjectContent    = "project_content"
	MembershipCollectionMember  = "collection_member"

	ManagedByProjectFields   = "project_fields"
	ManagedByProjectMarkdown = "project_markdown"
	ManagedByProjectContents = "project_contents"
	ManagedByExhibition      = "exhibition"
	ManagedByCollection      = "collection"

	PresentationStandard     = "standard"
	PresentationReader       = "reader"
	PresentationSlideshow    = "slideshow"
	PresentationVertical     = "vertical"
	PresentationGrid         = "grid"
	PresentationField        = "field"
	PresentationContactSheet = "contact_sheet"
	PresentationArtifact     = "artifact"
	PresentationApplication  = "application"
)

var presentationProfiles = map[string]struct{}{
	PresentationStandard: {}, PresentationReader: {}, PresentationSlideshow: {},
	PresentationVertical: {}, PresentationGrid: {}, PresentationField: {}, PresentationContactSheet: {},
	PresentationArtifact: {}, PresentationApplication: {},
}

var relationshipTypes = map[string]struct{}{
	RelationshipChildOf: {}, RelationshipFollows: {}, RelationshipPrecedes: {},
	RelationshipRelatedTo: {}, RelationshipReferences: {}, RelationshipDocuments: {},
	RelationshipDerivedFrom: {}, RelationshipCompanionTo: {}, RelationshipPartOf: {},
}

var markdownProjectReference = regexp.MustCompile(`(?i)\[\[project:([a-z0-9][a-z0-9-]*)(?:\|[^\]]+)?\]\]|\]\(/(?:projects|articles)/([a-z0-9][a-z0-9-]*)(?:[#?)][^)]*)?\)`)

// Resource is Flowerpress's stable cross-domain identity. SourceType and
// SourceID describe where the resource's canonical record currently lives;
// Kind describes what the resource means. Kind can evolve without changing ID.
type Resource struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	SourceType string    `json:"source_type"`
	SourceID   int64     `json:"source_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ResourceRelationship stores semantic edges between canonical resources.
// ManagedBy identifies relationships authored through a domain-specific editor
// so they can be synchronized without disturbing manually-authored graph edges.
type ResourceRelationship struct {
	ID               int64             `json:"id"`
	SourceResourceID string            `json:"source_resource_id"`
	TargetResourceID string            `json:"target_resource_id"`
	Type             string            `json:"type"`
	Role             string            `json:"role,omitempty"`
	Position         int               `json:"position,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	ManagedBy        string            `json:"managed_by,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// ResourceMembership stores ordered contextual membership separately from the
// canonical resource. It is intentionally presentation-aware: captions or a
// selected image can vary by container without mutating the member.
type ResourceMembership struct {
	ID                  int64             `json:"id"`
	ContainerResourceID string            `json:"container_resource_id"`
	MemberResourceID    string            `json:"member_resource_id"`
	Role                string            `json:"role"`
	Position            int               `json:"position,omitempty"`
	Metadata            map[string]string `json:"metadata,omitempty"`
	ManagedBy           string            `json:"managed_by,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// Photograph turns an image MediaAsset into an authored resource. The image
// file remains owned by MediaAsset; Photograph only carries authored identity
// and canonical descriptive metadata.
type Photograph struct {
	ID         int64     `json:"id"`
	ResourceID string    `json:"resource_id"`
	MediaID    int64     `json:"media_id"`
	Slug       string    `json:"slug,omitempty"`
	Title      string    `json:"title"`
	Caption    string    `json:"caption,omitempty"`
	Date       string    `json:"date,omitempty"`
	AltText    string    `json:"alt_text,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type PublicPhotograph struct {
	ID         int64            `json:"id"`
	ResourceID string           `json:"resource_id"`
	MediaID    int64            `json:"media_id"`
	Slug       string           `json:"slug,omitempty"`
	Title      string           `json:"title"`
	Caption    string           `json:"caption,omitempty"`
	Date       string           `json:"date,omitempty"`
	AltText    string           `json:"alt_text,omitempty"`
	Media      PublicMediaAsset `json:"media"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

const (
	CollectionPurposeWorkingSet = "working_set"
	CollectionPurposeArchive    = "archive"
	CollectionPurposeReference  = "reference"
	CollectionPurposeSelection  = "selection"
)

var collectionPurposes = map[string]struct{}{
	CollectionPurposeWorkingSet: {},
	CollectionPurposeArchive:    {},
	CollectionPurposeReference:  {},
	CollectionPurposeSelection:  {},
}

// Collection is an owner-first organizational resource. It groups existing
// canonical resources without claiming that those members constitute a work or
// an exhibition. Public publication is intentionally not part of this model.
type Collection struct {
	ID          int64      `json:"id"`
	ResourceID  string     `json:"resource_id"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Purpose     string     `json:"purpose,omitempty"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (c Collection) Archived() bool { return c.ArchivedAt != nil }

type CollectionMemberItem struct {
	MembershipID int64             `json:"membership_id"`
	ResourceID   string            `json:"resource_id"`
	Kind         string            `json:"kind"`
	Role         string            `json:"role"`
	Position     int               `json:"position"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	Title        string            `json:"title,omitempty"`
	Subtitle     string            `json:"subtitle,omitempty"`
	ThumbnailURL string            `json:"thumbnail_url,omitempty"`
	EditURL      string            `json:"edit_url,omitempty"`
}

func CanonicalCollectionPurpose(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", true
	}
	_, ok := collectionPurposes[value]
	return value, ok
}

func SupportedCollectionPurposes() []string {
	out := make([]string, 0, len(collectionPurposes))
	for value := range collectionPurposes {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// ProjectContentItem is the resolved, visitor/editor-facing form of a canonical
// ResourceMembership. Membership carries contextual ordering and metadata; the
// optional resolved payload gives the authoring UI enough information to render
// the member without teaching Project itself about every resource subtype.
type ProjectContentItem struct {
	MembershipID int64             `json:"membership_id"`
	ResourceID   string            `json:"resource_id"`
	Kind         string            `json:"kind"`
	Role         string            `json:"role"`
	Position     int               `json:"position"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	Title        string            `json:"title,omitempty"`
	Caption      string            `json:"caption,omitempty"`
	Date         string            `json:"date,omitempty"`
	AltText      string            `json:"alt_text,omitempty"`
	Media        *PublicMediaAsset `json:"media,omitempty"`
	Project      *PublicProject    `json:"project,omitempty"`
}

func CanonicalPresentationProfile(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	_, ok := presentationProfiles[value]
	return value, ok
}

func SupportedPresentationProfiles(projectType string) []string {
	projectType, _ = CanonicalProjectType(projectType)
	var values []string
	switch projectType {
	case ProjectTypeArticle:
		values = []string{PresentationReader}
	case ProjectTypePhotographic:
		values = []string{PresentationSlideshow, PresentationContactSheet, PresentationVertical, PresentationGrid, PresentationField}
	case ProjectTypeArtifact:
		values = []string{PresentationArtifact}
	case ProjectTypeApplication:
		values = []string{PresentationApplication}
	default:
		values = []string{PresentationStandard, PresentationReader}
	}
	return append([]string(nil), values...)
}

func PresentationProfileAllowed(projectType, profile string) bool {
	profile, ok := CanonicalPresentationProfile(profile)
	if !ok {
		return false
	}
	for _, allowed := range SupportedPresentationProfiles(projectType) {
		if profile == allowed {
			return true
		}
	}
	return false
}

func CanonicalRelationshipType(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	_, ok := relationshipTypes[value]
	return value, ok
}

func RelationshipIsSymmetric(value string) bool {
	value, ok := CanonicalRelationshipType(value)
	return ok && (value == RelationshipRelatedTo || value == RelationshipCompanionTo)
}

func SupportedRelationshipTypes() []string {
	out := make([]string, 0, len(relationshipTypes))
	for value := range relationshipTypes {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func defaultPresentationProfile(project Project) string {
	switch project.Type {
	case ProjectTypeArticle:
		return PresentationReader
	case ProjectTypeArtifact:
		return PresentationArtifact
	case ProjectTypeApplication:
		return PresentationApplication
	case ProjectTypePhotographic:
		return PresentationSlideshow
	default:
		return PresentationStandard
	}
}

func resourceKindForProject(project Project) string {
	switch project.Type {
	case ProjectTypeArticle:
		return ResourceKindArticle
	case ProjectTypeArtifact:
		return ResourceKindArtifact
	default:
		return ResourceKindProject
	}
}

func defaultResourceID(sourceType string, sourceID int64) string {
	return fmt.Sprintf("resource:%s:%d", sourceType, sourceID)
}

func (s *Store) resourceExistsLocked(resourceID string) bool {
	for _, resource := range s.database.Resources {
		if resource.ID == resourceID {
			return true
		}
	}
	return false
}

func (s *Store) projectResourceIDLocked(projectID int64) string {
	for _, project := range s.database.Projects {
		if project.ID == projectID {
			return project.ResourceID
		}
	}
	return ""
}

func (s *Store) upsertResourceLocked(resource Resource) bool {
	resource.ID = strings.TrimSpace(resource.ID)
	resource.Kind = strings.ToLower(strings.TrimSpace(resource.Kind))
	resource.SourceType = strings.ToLower(strings.TrimSpace(resource.SourceType))
	if resource.ID == "" || resource.SourceID <= 0 {
		return false
	}
	for index := range s.database.Resources {
		current := &s.database.Resources[index]
		if current.ID != resource.ID {
			continue
		}
		changed := false
		if current.Kind != resource.Kind {
			current.Kind = resource.Kind
			changed = true
		}
		if current.SourceType != resource.SourceType {
			current.SourceType = resource.SourceType
			changed = true
		}
		if current.SourceID != resource.SourceID {
			current.SourceID = resource.SourceID
			changed = true
		}
		if current.CreatedAt.IsZero() && !resource.CreatedAt.IsZero() {
			current.CreatedAt = resource.CreatedAt
			changed = true
		}
		if current.UpdatedAt.IsZero() || (!resource.UpdatedAt.IsZero() && !current.UpdatedAt.Equal(resource.UpdatedAt)) {
			current.UpdatedAt = resource.UpdatedAt
			changed = true
		}
		return changed
	}
	s.database.Resources = append(s.database.Resources, resource)
	return true
}

func (s *Store) ensureProjectResourceLocked(project *Project) bool {
	if project == nil || project.ID <= 0 {
		return false
	}
	changed := false
	if strings.TrimSpace(project.ResourceID) == "" || (s.resourceExistsLocked(project.ResourceID) && !s.resourceIDBelongsToLocked(project.ResourceID, ResourceSourceProject, project.ID)) {
		project.ResourceID = defaultResourceID(ResourceSourceProject, project.ID)
		changed = true
	}
	if s.upsertResourceLocked(Resource{ID: project.ResourceID, Kind: resourceKindForProject(*project), SourceType: ResourceSourceProject, SourceID: project.ID, CreatedAt: project.CreatedAt, UpdatedAt: project.UpdatedAt}) {
		changed = true
	}
	return changed
}

func (s *Store) ensureExhibitionResourceLocked(exhibition *Exhibition) bool {
	if exhibition == nil || exhibition.ID <= 0 {
		return false
	}
	changed := false
	if strings.TrimSpace(exhibition.ResourceID) == "" || (s.resourceExistsLocked(exhibition.ResourceID) && !s.resourceIDBelongsToLocked(exhibition.ResourceID, ResourceSourceExhibition, exhibition.ID)) {
		exhibition.ResourceID = defaultResourceID(ResourceSourceExhibition, exhibition.ID)
		changed = true
	}
	if s.upsertResourceLocked(Resource{ID: exhibition.ResourceID, Kind: ResourceKindExhibition, SourceType: ResourceSourceExhibition, SourceID: exhibition.ID, CreatedAt: exhibition.CreatedAt, UpdatedAt: exhibition.UpdatedAt}) {
		changed = true
	}
	return changed
}

func (s *Store) ensurePhotographResourceLocked(photograph *Photograph) bool {
	if photograph == nil || photograph.ID <= 0 {
		return false
	}
	changed := false
	if strings.TrimSpace(photograph.ResourceID) == "" || (s.resourceExistsLocked(photograph.ResourceID) && !s.resourceIDBelongsToLocked(photograph.ResourceID, ResourceSourcePhotograph, photograph.ID)) {
		photograph.ResourceID = defaultResourceID(ResourceSourcePhotograph, photograph.ID)
		changed = true
	}
	if s.upsertResourceLocked(Resource{ID: photograph.ResourceID, Kind: ResourceKindPhotograph, SourceType: ResourceSourcePhotograph, SourceID: photograph.ID, CreatedAt: photograph.CreatedAt, UpdatedAt: photograph.UpdatedAt}) {
		changed = true
	}
	return changed
}

func (s *Store) ensureCollectionResourceLocked(collection *Collection) bool {
	if collection == nil || collection.ID <= 0 {
		return false
	}
	changed := false
	if strings.TrimSpace(collection.ResourceID) == "" || (s.resourceExistsLocked(collection.ResourceID) && !s.resourceIDBelongsToLocked(collection.ResourceID, ResourceSourceCollection, collection.ID)) {
		collection.ResourceID = defaultResourceID(ResourceSourceCollection, collection.ID)
		changed = true
	}
	if s.upsertResourceLocked(Resource{ID: collection.ResourceID, Kind: ResourceKindCollection, SourceType: ResourceSourceCollection, SourceID: collection.ID, CreatedAt: collection.CreatedAt, UpdatedAt: collection.UpdatedAt}) {
		changed = true
	}
	return changed
}

func (s *Store) resourceIDBelongsToLocked(resourceID, sourceType string, sourceID int64) bool {
	for _, resource := range s.database.Resources {
		if resource.ID == resourceID {
			return resource.SourceType == sourceType && resource.SourceID == sourceID
		}
	}
	return false
}

func relationshipKey(item ResourceRelationship) string {
	return strings.Join([]string{item.SourceResourceID, item.TargetResourceID, item.Type, item.Role}, "\x00")
}

func membershipKey(item ResourceMembership) string {
	// Position is deliberately excluded: reordering a sequence must preserve the
	// identity of the membership row. image_id is the stable discriminator for
	// Exhibition item selection, where one Project can contribute more
	// than one selected image.
	return strings.Join([]string{item.ContainerResourceID, item.MemberResourceID, item.Role, item.Metadata["image_id"]}, "\x00")
}

func cloneStringMap(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func normalizedStringMap(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]string, len(input))
	for key, value := range input {
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func equalStringMap(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func normalizeRelationshipRecord(item *ResourceRelationship) bool {
	if item == nil {
		return false
	}
	changed := false
	cleanSource := strings.TrimSpace(item.SourceResourceID)
	cleanTarget := strings.TrimSpace(item.TargetResourceID)
	cleanRole := strings.ToLower(strings.TrimSpace(item.Role))
	cleanManagedBy := strings.ToLower(strings.TrimSpace(item.ManagedBy))
	cleanType, ok := CanonicalRelationshipType(item.Type)
	if !ok {
		cleanType = strings.ToLower(strings.TrimSpace(item.Type))
	}
	cleanMetadata := normalizedStringMap(item.Metadata)
	if cleanSource != item.SourceResourceID {
		item.SourceResourceID = cleanSource
		changed = true
	}
	if cleanTarget != item.TargetResourceID {
		item.TargetResourceID = cleanTarget
		changed = true
	}
	if cleanType != item.Type {
		item.Type = cleanType
		changed = true
	}
	if cleanRole != item.Role {
		item.Role = cleanRole
		changed = true
	}
	if cleanManagedBy != item.ManagedBy {
		item.ManagedBy = cleanManagedBy
		changed = true
	}
	if !equalStringMap(cleanMetadata, item.Metadata) {
		item.Metadata = cleanMetadata
		changed = true
	}
	if item.Position < 0 {
		item.Position = 0
		changed = true
	}
	return changed
}

func normalizeMembershipRecord(item *ResourceMembership) bool {
	if item == nil {
		return false
	}
	changed := false
	cleanContainer := strings.TrimSpace(item.ContainerResourceID)
	cleanMember := strings.TrimSpace(item.MemberResourceID)
	cleanRole := strings.ToLower(strings.TrimSpace(item.Role))
	cleanManagedBy := strings.ToLower(strings.TrimSpace(item.ManagedBy))
	cleanMetadata := normalizedStringMap(item.Metadata)
	if cleanContainer != item.ContainerResourceID {
		item.ContainerResourceID = cleanContainer
		changed = true
	}
	if cleanMember != item.MemberResourceID {
		item.MemberResourceID = cleanMember
		changed = true
	}
	if cleanRole != item.Role {
		item.Role = cleanRole
		changed = true
	}
	if cleanManagedBy != item.ManagedBy {
		item.ManagedBy = cleanManagedBy
		changed = true
	}
	if !equalStringMap(cleanMetadata, item.Metadata) {
		item.Metadata = cleanMetadata
		changed = true
	}
	if item.Position < 0 {
		item.Position = 0
		changed = true
	}
	return changed
}

func (s *Store) syncManagedRelationshipsLocked(managedBy, sourceResourceID string, desired []ResourceRelationship) bool {
	now := time.Now().UTC()
	managedBy = strings.ToLower(strings.TrimSpace(managedBy))
	sourceResourceID = strings.TrimSpace(sourceResourceID)
	existing := map[string]ResourceRelationship{}
	kept := make([]ResourceRelationship, 0, len(s.database.ResourceRelationships)+len(desired))
	for _, item := range s.database.ResourceRelationships {
		normalizeRelationshipRecord(&item)
		if item.ManagedBy == managedBy && item.SourceResourceID == sourceResourceID {
			existing[relationshipKey(item)] = item
			continue
		}
		kept = append(kept, item)
	}
	changed := false
	seen := map[string]struct{}{}
	for _, item := range desired {
		item.SourceResourceID = strings.TrimSpace(item.SourceResourceID)
		item.TargetResourceID = strings.TrimSpace(item.TargetResourceID)
		canonicalType, ok := CanonicalRelationshipType(item.Type)
		if !ok {
			continue
		}
		item.Type = canonicalType
		item.Role = strings.ToLower(strings.TrimSpace(item.Role))
		item.Metadata = normalizedStringMap(item.Metadata)
		item.ManagedBy = managedBy
		if item.Position < 0 {
			item.Position = 0
		}
		if item.SourceResourceID == "" || item.TargetResourceID == "" || item.SourceResourceID == item.TargetResourceID {
			continue
		}
		if !s.resourceExistsLocked(item.SourceResourceID) || !s.resourceExistsLocked(item.TargetResourceID) {
			continue
		}
		key := relationshipKey(item)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if current, ok := existing[key]; ok {
			item.ID = current.ID
			item.CreatedAt = current.CreatedAt
			item.UpdatedAt = current.UpdatedAt
			if item.Position != current.Position || !equalStringMap(item.Metadata, current.Metadata) {
				item.UpdatedAt = now
				changed = true
			}
			delete(existing, key)
		} else {
			item.ID = s.database.NextRelationshipID
			s.database.NextRelationshipID++
			item.CreatedAt = now
			item.UpdatedAt = now
			changed = true
		}
		kept = append(kept, item)
	}
	if len(existing) > 0 {
		changed = true
	}
	s.database.ResourceRelationships = kept
	return changed
}

func (s *Store) projectResourceIDByReferenceLocked(reference string) string {
	reference = strings.ToLower(strings.TrimSpace(reference))
	if reference == "" {
		return ""
	}
	for _, project := range s.database.Projects {
		if strings.EqualFold(project.ResourceKey(), reference) || strings.EqualFold(project.ResourceName, reference) || strings.EqualFold(project.Slug, reference) {
			return project.ResourceID
		}
		for _, old := range project.SlugHistory {
			if strings.EqualFold(old, reference) {
				return project.ResourceID
			}
		}
		if project.PublishedVersion != nil {
			version := project.PublishedVersion
			if strings.EqualFold(version.ResourceName, reference) || strings.EqualFold(version.Slug, reference) {
				return project.ResourceID
			}
			for _, old := range version.SlugHistory {
				if strings.EqualFold(old, reference) {
					return project.ResourceID
				}
			}
		}
	}
	return ""
}

func projectMarkdownReferences(project Project) []string {
	text := project.Description + "\n" + project.Text
	matches := markdownProjectReference.FindAllStringSubmatch(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		for index := 1; index < len(match); index++ {
			if value := strings.TrimSpace(match[index]); value != "" {
				out = append(out, value)
				break
			}
		}
	}
	return out
}

func (s *Store) projectFieldRelationshipsLocked(project Project) []ResourceRelationship {
	if strings.TrimSpace(project.ResourceID) == "" {
		return nil
	}
	desired := make([]ResourceRelationship, 0, len(project.RelatedProjectIDs)+3)
	appendProjectEdge := func(targetID int64, relationshipType string, position int) {
		if targetID <= 0 || targetID == project.ID {
			return
		}
		targetResourceID := s.projectResourceIDLocked(targetID)
		if targetResourceID == "" {
			return
		}
		desired = append(desired, ResourceRelationship{SourceResourceID: project.ResourceID, TargetResourceID: targetResourceID, Type: relationshipType, Position: position})
	}
	appendProjectEdge(project.ParentProjectID, RelationshipChildOf, 0)
	appendProjectEdge(project.PreviousProjectID, RelationshipFollows, 0)
	appendProjectEdge(project.NextProjectID, RelationshipPrecedes, 0)
	for index, id := range project.RelatedProjectIDs {
		appendProjectEdge(id, RelationshipRelatedTo, index+1)
	}
	return desired
}

func (s *Store) projectMarkdownRelationshipsLocked(project Project) []ResourceRelationship {
	if strings.TrimSpace(project.ResourceID) == "" {
		return nil
	}
	desired := make([]ResourceRelationship, 0)
	seenReferences := map[string]struct{}{}
	for _, reference := range projectMarkdownReferences(project) {
		targetResourceID := s.projectResourceIDByReferenceLocked(reference)
		if targetResourceID == "" || targetResourceID == project.ResourceID {
			continue
		}
		if _, duplicate := seenReferences[targetResourceID]; duplicate {
			continue
		}
		seenReferences[targetResourceID] = struct{}{}
		desired = append(desired, ResourceRelationship{SourceResourceID: project.ResourceID, TargetResourceID: targetResourceID, Type: RelationshipReferences, Position: len(desired) + 1})
	}
	return desired
}

func (s *Store) syncProjectRelationshipsLocked(project Project) bool {
	if strings.TrimSpace(project.ResourceID) == "" {
		return false
	}
	changed := s.syncManagedRelationshipsLocked(ManagedByProjectFields, project.ResourceID, s.projectFieldRelationshipsLocked(project))
	if s.syncManagedRelationshipsLocked(ManagedByProjectMarkdown, project.ResourceID, s.projectMarkdownRelationshipsLocked(project)) {
		changed = true
	}
	return changed
}

func (s *Store) syncAllProjectRelationshipsLocked() bool {
	changed := false
	for _, project := range s.database.Projects {
		if s.syncProjectRelationshipsLocked(project) {
			changed = true
		}
	}
	return changed
}

func (s *Store) syncManagedMembershipsLocked(managedBy, containerResourceID string, desired []ResourceMembership) bool {
	now := time.Now().UTC()
	managedBy = strings.ToLower(strings.TrimSpace(managedBy))
	containerResourceID = strings.TrimSpace(containerResourceID)
	existing := map[string]ResourceMembership{}
	kept := make([]ResourceMembership, 0, len(s.database.ResourceMemberships)+len(desired))
	for _, item := range s.database.ResourceMemberships {
		normalizeMembershipRecord(&item)
		if item.ManagedBy == managedBy && item.ContainerResourceID == containerResourceID {
			existing[membershipKey(item)] = item
			continue
		}
		kept = append(kept, item)
	}
	changed := false
	seen := map[string]struct{}{}
	for _, item := range desired {
		item.ContainerResourceID = strings.TrimSpace(item.ContainerResourceID)
		item.MemberResourceID = strings.TrimSpace(item.MemberResourceID)
		item.Role = strings.ToLower(strings.TrimSpace(item.Role))
		item.Metadata = normalizedStringMap(item.Metadata)
		item.ManagedBy = managedBy
		if item.Position < 0 {
			item.Position = 0
		}
		if item.ContainerResourceID == "" || item.MemberResourceID == "" || item.Role == "" {
			continue
		}
		if !s.resourceExistsLocked(item.ContainerResourceID) || !s.resourceExistsLocked(item.MemberResourceID) {
			continue
		}
		key := membershipKey(item)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if current, ok := existing[key]; ok {
			item.ID = current.ID
			item.CreatedAt = current.CreatedAt
			item.UpdatedAt = current.UpdatedAt
			if item.Position != current.Position || !equalStringMap(item.Metadata, current.Metadata) {
				item.UpdatedAt = now
				changed = true
			}
			delete(existing, key)
		} else {
			item.ID = s.database.NextMembershipID
			s.database.NextMembershipID++
			item.CreatedAt = now
			item.UpdatedAt = now
			changed = true
		}
		kept = append(kept, item)
	}
	if len(existing) > 0 {
		changed = true
	}
	s.database.ResourceMemberships = kept
	return changed
}

func (s *Store) syncExhibitionMembershipsLocked(exhibition Exhibition) bool {
	if strings.TrimSpace(exhibition.ResourceID) == "" {
		return false
	}
	desired := make([]ResourceMembership, 0, len(exhibition.CuratedProjectIDs)+len(exhibition.Items))
	for index, projectID := range exhibition.CuratedProjectIDs {
		member := s.projectResourceIDLocked(projectID)
		if member != "" {
			desired = append(desired, ResourceMembership{ContainerResourceID: exhibition.ResourceID, MemberResourceID: member, Role: MembershipExhibitionProject, Position: index + 1})
		}
	}
	for index, item := range exhibition.Items {
		member := s.projectResourceIDLocked(item.ProjectID)
		if member == "" {
			continue
		}
		metadata := map[string]string{}
		if strings.TrimSpace(item.ImageID) != "" {
			metadata["image_id"] = strings.TrimSpace(item.ImageID)
		}
		if strings.TrimSpace(item.Caption) != "" {
			metadata["caption"] = strings.TrimSpace(item.Caption)
		}
		desired = append(desired, ResourceMembership{ContainerResourceID: exhibition.ResourceID, MemberResourceID: member, Role: MembershipExhibitionItem, Position: index + 1, Metadata: metadata})
	}
	return s.syncManagedMembershipsLocked(ManagedByExhibition, exhibition.ResourceID, desired)
}

func (s *Store) cleanupResourceLocked(resourceID string) bool {
	resourceID = strings.TrimSpace(resourceID)
	if resourceID == "" {
		return false
	}
	changed := false
	resources := s.database.Resources[:0]
	for _, item := range s.database.Resources {
		if item.ID == resourceID {
			changed = true
			continue
		}
		resources = append(resources, item)
	}
	s.database.Resources = resources
	relationships := s.database.ResourceRelationships[:0]
	for _, item := range s.database.ResourceRelationships {
		if item.SourceResourceID == resourceID || item.TargetResourceID == resourceID {
			changed = true
			continue
		}
		relationships = append(relationships, item)
	}
	s.database.ResourceRelationships = relationships
	memberships := s.database.ResourceMemberships[:0]
	for _, item := range s.database.ResourceMemberships {
		if item.ContainerResourceID == resourceID || item.MemberResourceID == resourceID {
			changed = true
			continue
		}
		memberships = append(memberships, item)
	}
	s.database.ResourceMemberships = memberships
	return changed
}

func (s *Store) ensureOntologyLocked() bool {
	changed := false
	if s.database.NextRelationshipID < 1 {
		s.database.NextRelationshipID = 1
		changed = true
	}
	if s.database.NextMembershipID < 1 {
		s.database.NextMembershipID = 1
		changed = true
	}
	if s.database.NextPhotographID < 1 {
		s.database.NextPhotographID = 1
		changed = true
	}
	if s.database.NextCollectionID < 1 {
		s.database.NextCollectionID = 1
		changed = true
	}
	for index := range s.database.ResourceRelationships {
		relationship := &s.database.ResourceRelationships[index]
		if normalizeRelationshipRecord(relationship) {
			changed = true
		}
		if relationship.ID >= s.database.NextRelationshipID {
			s.database.NextRelationshipID = relationship.ID + 1
			changed = true
		}
	}
	for index := range s.database.ResourceMemberships {
		membership := &s.database.ResourceMemberships[index]
		if normalizeMembershipRecord(membership) {
			changed = true
		}
		if membership.ID >= s.database.NextMembershipID {
			s.database.NextMembershipID = membership.ID + 1
			changed = true
		}
	}
	for index := range s.database.Photographs {
		photograph := &s.database.Photographs[index]
		if photograph.ID >= s.database.NextPhotographID {
			s.database.NextPhotographID = photograph.ID + 1
			changed = true
		}
		photograph.Title = strings.TrimSpace(photograph.Title)
		if photograph.Title == "" {
			photograph.Title = "untitled"
			changed = true
		}
		photograph.Slug = strings.TrimSpace(photograph.Slug)
		if photograph.Slug == "" || ValidateSlug(photograph.Slug) != nil {
			photograph.Slug = uniquePhotographSlugLocked(s.database.Photographs, photograph.ID, photograph.Title)
			changed = true
		}
		photograph.Caption = strings.TrimSpace(photograph.Caption)
		photograph.Date = strings.TrimSpace(photograph.Date)
		photograph.AltText = strings.TrimSpace(photograph.AltText)
		if s.ensurePhotographResourceLocked(photograph) {
			changed = true
		}
	}
	for index := range s.database.Collections {
		collection := &s.database.Collections[index]
		if collection.ID >= s.database.NextCollectionID {
			s.database.NextCollectionID = collection.ID + 1
			changed = true
		}
		before := *collection
		if err := normalizeCollectionRecord(collection); err != nil {
			collection.Title = strings.TrimSpace(collection.Title)
			if collection.Title == "" {
				collection.Title = fmt.Sprintf("collection %d", collection.ID)
			}
			collection.Description = strings.TrimSpace(collection.Description)
			collection.Purpose = ""
		}
		if before.Title != collection.Title || before.Description != collection.Description || before.Purpose != collection.Purpose {
			changed = true
		}
		if s.ensureCollectionResourceLocked(collection) {
			changed = true
		}
	}
	for index := range s.database.Projects {
		if s.ensureProjectResourceLocked(&s.database.Projects[index]) {
			changed = true
		}
	}
	for index := range s.database.Exhibitions {
		normalizeExhibition(&s.database.Exhibitions[index])
		if s.ensureExhibitionResourceLocked(&s.database.Exhibitions[index]) {
			changed = true
		}
	}
	if s.syncAllProjectRelationshipsLocked() {
		changed = true
	}
	for _, exhibition := range s.database.Exhibitions {
		if s.syncExhibitionMembershipsLocked(exhibition) {
			changed = true
		}
	}
	return changed
}

func uniquePhotographSlugLocked(photographs []Photograph, exceptID int64, title string) string {
	base := Slugify(title)
	if base == "" || ValidateSlug(base) != nil {
		base = fmt.Sprintf("photograph-%d", exceptID)
		if exceptID <= 0 {
			base = "photograph"
		}
	}
	used := map[string]struct{}{}
	for _, photograph := range photographs {
		if photograph.ID != exceptID && strings.TrimSpace(photograph.Slug) != "" {
			used[photograph.Slug] = struct{}{}
		}
	}
	candidate := base
	for suffix := 2; ; suffix++ {
		if _, exists := used[candidate]; !exists {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}
}

func isImageMediaPath(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func (s *Store) Resources() []Resource {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]Resource(nil), s.database.Resources...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind == out[j].Kind {
			return out[i].ID < out[j].ID
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

func (s *Store) ResourceByID(resourceID string) (Resource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	resourceID = strings.TrimSpace(resourceID)
	for _, resource := range s.database.Resources {
		if resource.ID == resourceID {
			return resource, nil
		}
	}
	return Resource{}, ErrNotFound
}

func cloneRelationship(item ResourceRelationship) ResourceRelationship {
	item.Metadata = cloneStringMap(item.Metadata)
	return item
}

func cloneMembership(item ResourceMembership) ResourceMembership {
	item.Metadata = cloneStringMap(item.Metadata)
	return item
}

func relationshipLess(left, right ResourceRelationship) bool {
	if left.SourceResourceID != right.SourceResourceID {
		return left.SourceResourceID < right.SourceResourceID
	}
	if left.Type != right.Type {
		return left.Type < right.Type
	}
	if left.Position != right.Position {
		if left.Position == 0 {
			return false
		}
		if right.Position == 0 {
			return true
		}
		return left.Position < right.Position
	}
	if left.TargetResourceID != right.TargetResourceID {
		return left.TargetResourceID < right.TargetResourceID
	}
	return left.ID < right.ID
}

func (s *Store) ResourceRelationships() []ResourceRelationship {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ResourceRelationship, 0, len(s.database.ResourceRelationships))
	for _, item := range s.database.ResourceRelationships {
		out = append(out, cloneRelationship(item))
	}
	sort.SliceStable(out, func(i, j int) bool { return relationshipLess(out[i], out[j]) })
	return out
}

// publicResourceRelationshipsLocked returns the relationship graph as visitors
// should experience it. The caller must hold at least a read lock.
func (s *Store) publicResourceRelationshipsLocked(now time.Time) []ResourceRelationship {
	out := make([]ResourceRelationship, 0, len(s.database.ResourceRelationships))
	seen := map[string]struct{}{}
	appendRelationship := func(item ResourceRelationship) {
		normalizeRelationshipRecord(&item)
		if item.SourceResourceID == "" || item.TargetResourceID == "" || item.Type == "" {
			return
		}
		key := relationshipKey(item)
		if _, duplicate := seen[key]; duplicate {
			return
		}
		seen[key] = struct{}{}
		out = append(out, cloneRelationship(item))
	}

	// Relationships owned by project-derived sources are current-edit
	// projections. Rebuild those below from PublishedCopy instead. Other
	// relationship owners (including manual canonical edges) remain reusable.
	for _, item := range s.database.ResourceRelationships {
		if item.ManagedBy == ManagedByProjectFields || item.ManagedBy == ManagedByProjectMarkdown {
			continue
		}
		appendRelationship(item)
	}

	for _, project := range s.database.Projects {
		if !project.IsListed(now) {
			continue
		}
		display := project.PublishedCopy()
		for _, item := range s.projectFieldRelationshipsLocked(display) {
			item.ManagedBy = ManagedByProjectFields
			appendRelationship(item)
		}
		for _, item := range s.projectMarkdownRelationshipsLocked(display) {
			item.ManagedBy = ManagedByProjectMarkdown
			appendRelationship(item)
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return relationshipLess(out[i], out[j]) })
	return out
}

// PublicResourceRelationships exposes the published relationship projection.
// Current/draft project-authored edges remain available through
// ResourceRelationships for owner-facing authoring and inspection.
func (s *Store) PublicResourceRelationships() []ResourceRelationship {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.publicResourceRelationshipsLocked(time.Now().UTC())
}

func (s *Store) ResourceRelationshipsFor(resourceID string) []ResourceRelationship {
	s.mu.RLock()
	defer s.mu.RUnlock()
	resourceID = strings.TrimSpace(resourceID)
	out := []ResourceRelationship{}
	for _, item := range s.database.ResourceRelationships {
		if item.SourceResourceID == resourceID || item.TargetResourceID == resourceID {
			out = append(out, cloneRelationship(item))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return relationshipLess(out[i], out[j]) })
	return out
}

func (s *Store) ResourceMemberships() []ResourceMembership {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ResourceMembership, 0, len(s.database.ResourceMemberships))
	for _, item := range s.database.ResourceMemberships {
		out = append(out, cloneMembership(item))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ContainerResourceID != out[j].ContainerResourceID {
			return out[i].ContainerResourceID < out[j].ContainerResourceID
		}
		if out[i].Role != out[j].Role {
			return out[i].Role < out[j].Role
		}
		if out[i].Position != out[j].Position {
			if out[i].Position == 0 {
				return false
			}
			if out[j].Position == 0 {
				return true
			}
			return out[i].Position < out[j].Position
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func membershipLess(left, right ResourceMembership) bool {
	if left.ContainerResourceID != right.ContainerResourceID {
		return left.ContainerResourceID < right.ContainerResourceID
	}
	if left.Role != right.Role {
		return left.Role < right.Role
	}
	if left.Position != right.Position {
		if left.Position == 0 {
			return false
		}
		if right.Position == 0 {
			return true
		}
		return left.Position < right.Position
	}
	if left.MemberResourceID != right.MemberResourceID {
		return left.MemberResourceID < right.MemberResourceID
	}
	return left.ID < right.ID
}

func (s *Store) projectContentMembershipsLocked(resourceID string) []ResourceMembership {
	resourceID = strings.TrimSpace(resourceID)
	out := make([]ResourceMembership, 0)
	for _, item := range s.database.ResourceMemberships {
		if item.ContainerResourceID != resourceID || item.ManagedBy != ManagedByProjectContents || item.Role != MembershipProjectContent {
			continue
		}
		out = append(out, cloneMembership(item))
	}
	sort.SliceStable(out, func(i, j int) bool { return membershipLess(out[i], out[j]) })
	return out
}

func (s *Store) prepareProjectContentsLocked(projectID int64, desired []ResourceMembership) (string, []ResourceMembership, error) {
	containerResourceID := ""
	if projectID > 0 {
		for _, project := range s.database.Projects {
			if project.ID == projectID {
				containerResourceID = project.ResourceID
				break
			}
		}
		if containerResourceID == "" {
			return "", nil, ErrNotFound
		}
	}
	seen := map[string]struct{}{}
	prepared := make([]ResourceMembership, 0, len(desired))
	for index, item := range desired {
		memberResourceID := strings.TrimSpace(item.MemberResourceID)
		if memberResourceID == "" {
			return "", nil, errors.New("project contents require a resource id")
		}
		if memberResourceID == containerResourceID {
			return "", nil, errors.New("a project cannot contain itself")
		}
		if !s.resourceExistsLocked(memberResourceID) {
			return "", nil, ErrNotFound
		}
		memberKind := ""
		for _, resource := range s.database.Resources {
			if resource.ID == memberResourceID {
				memberKind = resource.Kind
				break
			}
		}
		switch memberKind {
		case ResourceKindArtifact:
			return "", nil, errors.New("artifacts belong in project connections, not authored contents")
		case ResourceKindCollection:
			return "", nil, errors.New("collections are associative working sets and cannot be project contents")
		}
		if _, duplicate := seen[memberResourceID]; duplicate {
			return "", nil, errors.New("project contents cannot contain the same resource twice")
		}
		seen[memberResourceID] = struct{}{}
		position := item.Position
		if position <= 0 {
			position = index + 1
		}
		prepared = append(prepared, ResourceMembership{
			ContainerResourceID: containerResourceID,
			MemberResourceID:    memberResourceID,
			Role:                MembershipProjectContent,
			Position:            position,
			Metadata:            normalizedStringMap(item.Metadata),
		})
	}
	sort.SliceStable(prepared, func(i, j int) bool { return membershipLess(prepared[i], prepared[j]) })
	for index := range prepared {
		prepared[index].Position = index + 1
	}
	return containerResourceID, prepared, nil
}

func (s *Store) ValidateProjectContents(projectID int64, desired []ResourceMembership) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, _, err := s.prepareProjectContentsLocked(projectID, desired)
	return err
}

func (s *Store) SetProjectContents(projectID int64, desired []ResourceMembership) ([]ResourceMembership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	containerResourceID, prepared, err := s.prepareProjectContentsLocked(projectID, desired)
	if err != nil {
		return nil, err
	}
	for index := range prepared {
		prepared[index].ContainerResourceID = containerResourceID
	}
	s.syncManagedMembershipsLocked(ManagedByProjectContents, containerResourceID, prepared)
	contents := s.projectContentMembershipsLocked(containerResourceID)
	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		if project.ID != projectID {
			continue
		}
		if project.Publication.Lifecycle == LifecyclePublished && !project.WorkingCopy {
			if project.PublishedVersion == nil {
				project.PublishedVersion = PublicationFromProjectWithContents(*project, contents)
			} else {
				project.PublishedVersion.ContentMemberships = make([]ResourceMembership, 0, len(contents))
				for _, item := range contents {
					project.PublishedVersion.ContentMemberships = append(project.PublishedVersion.ContentMemberships, cloneMembership(item))
				}
			}
		}
		break
	}
	if err := s.persistProjectLocked(projectID, true); err != nil {
		return nil, err
	}
	return contents, nil
}

func (s *Store) ProjectContentMemberships(projectID int64, publicOnly bool) []ResourceMembership {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, project := range s.database.Projects {
		if project.ID != projectID {
			continue
		}
		if publicOnly && project.WorkingCopy && project.PublishedVersion != nil {
			out := make([]ResourceMembership, 0, len(project.PublishedVersion.ContentMemberships))
			for _, item := range project.PublishedVersion.ContentMemberships {
				out = append(out, cloneMembership(item))
			}
			sort.SliceStable(out, func(i, j int) bool { return membershipLess(out[i], out[j]) })
			return out
		}
		return s.projectContentMembershipsLocked(project.ResourceID)
	}
	return nil
}

func (s *Store) projectContentItemsLocked(projectID int64, publicOnly bool, now time.Time) []ProjectContentItem {
	var project *Project
	for index := range s.database.Projects {
		if s.database.Projects[index].ID == projectID {
			project = &s.database.Projects[index]
			break
		}
	}
	if project == nil {
		return nil
	}
	memberships := s.projectContentMembershipsLocked(project.ResourceID)
	if publicOnly && project.WorkingCopy && project.PublishedVersion != nil {
		memberships = make([]ResourceMembership, 0, len(project.PublishedVersion.ContentMemberships))
		for _, item := range project.PublishedVersion.ContentMemberships {
			memberships = append(memberships, cloneMembership(item))
		}
		sort.SliceStable(memberships, func(i, j int) bool { return membershipLess(memberships[i], memberships[j]) })
	}
	resources := make(map[string]Resource, len(s.database.Resources))
	for _, resource := range s.database.Resources {
		resources[resource.ID] = resource
	}
	out := make([]ProjectContentItem, 0, len(memberships))
	for _, membership := range memberships {
		resource, ok := resources[membership.MemberResourceID]
		if !ok {
			continue
		}
		item := ProjectContentItem{MembershipID: membership.ID, ResourceID: resource.ID, Kind: resource.Kind, Role: membership.Role, Position: membership.Position, Metadata: cloneStringMap(membership.Metadata)}
		switch resource.SourceType {
		case ResourceSourcePhotograph:
			for _, photograph := range s.database.Photographs {
				if photograph.ID != resource.SourceID {
					continue
				}
				item.Title = photograph.Title
				item.Caption = photograph.Caption
				item.Date = photograph.Date
				item.AltText = photograph.AltText
				for _, media := range s.database.MediaAssets {
					if media.ID == photograph.MediaID {
						publicMedia := media.Public()
						item.Media = &publicMedia
						if item.AltText == "" {
							item.AltText = media.AltText
						}
						break
					}
				}
				break
			}
		case ResourceSourceProject:
			for _, memberProject := range s.database.Projects {
				if memberProject.ID != resource.SourceID {
					continue
				}
				display := memberProject
				if publicOnly {
					if !memberProject.IsPubliclyReadable(now) {
						item = ProjectContentItem{}
						break
					}
					display = memberProject.PublishedCopy()
				}
				publicProject := display.Public()
				item.Title = publicProject.Title
				item.Project = &publicProject
				break
			}
		}
		if item.ResourceID != "" {
			out = append(out, item)
		}
	}
	return out
}

func (s *Store) ProjectContentItems(projectID int64, publicOnly bool) []ProjectContentItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.projectContentItemsLocked(projectID, publicOnly, time.Now().UTC())
}

func (s *Store) ProjectContentImages(projectID int64, publicOnly bool) []ProjectImage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var project *Project
	for index := range s.database.Projects {
		if s.database.Projects[index].ID == projectID {
			project = &s.database.Projects[index]
			break
		}
	}
	if project == nil {
		return nil
	}
	memberships := s.projectContentMembershipsLocked(project.ResourceID)
	if publicOnly && project.WorkingCopy && project.PublishedVersion != nil {
		memberships = make([]ResourceMembership, 0, len(project.PublishedVersion.ContentMemberships))
		for _, item := range project.PublishedVersion.ContentMemberships {
			memberships = append(memberships, cloneMembership(item))
		}
		sort.SliceStable(memberships, func(i, j int) bool { return membershipLess(memberships[i], memberships[j]) })
	}
	resources := make(map[string]Resource, len(s.database.Resources))
	for _, resource := range s.database.Resources {
		resources[resource.ID] = resource
	}
	out := make([]ProjectImage, 0, len(memberships))
	for _, membership := range memberships {
		resource, ok := resources[membership.MemberResourceID]
		if !ok || resource.SourceType != ResourceSourcePhotograph {
			continue
		}
		var photograph *Photograph
		for index := range s.database.Photographs {
			if s.database.Photographs[index].ID == resource.SourceID {
				photograph = &s.database.Photographs[index]
				break
			}
		}
		if photograph == nil {
			continue
		}
		for _, media := range s.database.MediaAssets {
			if media.ID != photograph.MediaID {
				continue
			}
			altText := photograph.AltText
			if altText == "" {
				altText = media.AltText
			}
			out = append(out, ProjectImage{
				ID: fmt.Sprintf("photograph-%d", membership.ID), Path: media.Path, Title: photograph.Title, Description: photograph.Caption, Date: photograph.Date, AltText: altText,
				FocalX: 50, FocalY: 50, Width: media.Width, Height: media.Height, SizeBytes: media.SizeBytes, ProcessingStatus: media.ProcessingStatus, SHA256: media.SHA256,
				ColorProfile: media.ColorProfile, Derivatives: append([]ImageDerivative(nil), media.Derivatives...), Animated: media.Animated, FrameCount: media.FrameCount, DurationMS: media.DurationMS, PosterPath: media.PosterPath,
			})
			break
		}
	}
	return out
}

func relationshipsEquivalent(left, right ResourceRelationship) bool {
	if left.Type != right.Type || left.Role != right.Role {
		return false
	}
	if left.SourceResourceID == right.SourceResourceID && left.TargetResourceID == right.TargetResourceID {
		return true
	}
	return RelationshipIsSymmetric(left.Type) && left.SourceResourceID == right.TargetResourceID && left.TargetResourceID == right.SourceResourceID
}

func (s *Store) prepareManualRelationshipLocked(input ResourceRelationship) (ResourceRelationship, error) {
	input.ID = 0
	input.SourceResourceID = strings.TrimSpace(input.SourceResourceID)
	input.TargetResourceID = strings.TrimSpace(input.TargetResourceID)
	canonicalType, ok := CanonicalRelationshipType(input.Type)
	if !ok {
		return ResourceRelationship{}, errors.New("invalid relationship type")
	}
	input.Type = canonicalType
	input.Role = strings.ToLower(strings.TrimSpace(input.Role))
	input.Metadata = normalizedStringMap(input.Metadata)
	input.ManagedBy = ""
	input.CreatedAt = time.Time{}
	input.UpdatedAt = time.Time{}
	if input.Position < 0 {
		return ResourceRelationship{}, errors.New("relationship position cannot be negative")
	}
	if input.SourceResourceID == "" || input.TargetResourceID == "" || input.SourceResourceID == input.TargetResourceID {
		return ResourceRelationship{}, errors.New("relationship requires two distinct resources")
	}
	if !s.resourceExistsLocked(input.SourceResourceID) || !s.resourceExistsLocked(input.TargetResourceID) {
		return ResourceRelationship{}, ErrNotFound
	}
	return input, nil
}

func (s *Store) CreateResourceRelationship(input ResourceRelationship) (ResourceRelationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prepared, err := s.prepareManualRelationshipLocked(input)
	if err != nil {
		return ResourceRelationship{}, err
	}
	for _, current := range s.database.ResourceRelationships {
		if relationshipsEquivalent(current, prepared) {
			return ResourceRelationship{}, ErrRelationshipExists
		}
	}
	now := time.Now().UTC()
	prepared.ID = s.database.NextRelationshipID
	if prepared.ID < 1 {
		prepared.ID = 1
	}
	s.database.NextRelationshipID = prepared.ID + 1
	prepared.CreatedAt = now
	prepared.UpdatedAt = now
	s.database.ResourceRelationships = append(s.database.ResourceRelationships, prepared)
	if err := s.persistGraphLocked(); err != nil {
		return ResourceRelationship{}, err
	}
	return cloneRelationship(prepared), nil
}

func (s *Store) UpdateResourceRelationship(id int64, replacement ResourceRelationship) (ResourceRelationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id <= 0 {
		return ResourceRelationship{}, ErrNotFound
	}
	for index := range s.database.ResourceRelationships {
		current := s.database.ResourceRelationships[index]
		if current.ID != id {
			continue
		}
		if strings.TrimSpace(current.ManagedBy) != "" {
			return ResourceRelationship{}, ErrManagedRelationship
		}
		prepared, err := s.prepareManualRelationshipLocked(replacement)
		if err != nil {
			return ResourceRelationship{}, err
		}
		for _, other := range s.database.ResourceRelationships {
			if other.ID != id && relationshipsEquivalent(other, prepared) {
				return ResourceRelationship{}, ErrRelationshipExists
			}
		}
		prepared.ID = current.ID
		prepared.CreatedAt = current.CreatedAt
		prepared.UpdatedAt = time.Now().UTC()
		s.database.ResourceRelationships[index] = prepared
		if err := s.persistGraphLocked(); err != nil {
			return ResourceRelationship{}, err
		}
		return cloneRelationship(prepared), nil
	}
	return ResourceRelationship{}, ErrNotFound
}

func (s *Store) DeleteResourceRelationship(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, current := range s.database.ResourceRelationships {
		if current.ID != id {
			continue
		}
		if strings.TrimSpace(current.ManagedBy) != "" {
			return ErrManagedRelationship
		}
		s.database.ResourceRelationships = append(s.database.ResourceRelationships[:index], s.database.ResourceRelationships[index+1:]...)
		return s.persistGraphLocked()
	}
	return ErrNotFound
}

func (s *Store) CreatePhotographFromMedia(mediaID int64) (Photograph, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var media MediaAsset
	found := false
	for _, asset := range s.database.MediaAssets {
		if asset.ID == mediaID {
			media = asset
			found = true
			break
		}
	}
	if !found {
		return Photograph{}, ErrNotFound
	}
	if !isImageMediaPath(media.Path) {
		return Photograph{}, errors.New("photographs require image media")
	}
	for _, photograph := range s.database.Photographs {
		if photograph.MediaID == mediaID {
			return photograph, nil
		}
	}
	now := time.Now().UTC()
	id := s.database.NextPhotographID
	if id < 1 {
		id = 1
	}
	title := strings.TrimSpace(media.Title)
	if title == "" {
		title = strings.TrimSuffix(strings.TrimSpace(media.OriginalName), filepath.Ext(media.OriginalName))
	}
	if title == "" {
		title = "untitled"
	}
	photograph := Photograph{
		ID: id, ResourceID: defaultResourceID(ResourceSourcePhotograph, id), MediaID: mediaID,
		Title: title, AltText: strings.TrimSpace(media.AltText), CreatedAt: now, UpdatedAt: now,
	}
	photograph.Slug = uniquePhotographSlugLocked(s.database.Photographs, photograph.ID, photograph.Title)
	s.database.NextPhotographID = id + 1
	s.database.Photographs = append(s.database.Photographs, photograph)
	s.ensurePhotographResourceLocked(&s.database.Photographs[len(s.database.Photographs)-1])
	if err := s.persistPhotographLocked(id, false); err != nil {
		return Photograph{}, err
	}
	return s.database.Photographs[len(s.database.Photographs)-1], nil
}

func (s *Store) UpdatePhotograph(id int64, replacement Photograph) (Photograph, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.Photographs {
		current := s.database.Photographs[index]
		if current.ID != id {
			continue
		}
		replacement.ID = current.ID
		replacement.ResourceID = current.ResourceID
		replacement.MediaID = current.MediaID
		replacement.Title = strings.TrimSpace(replacement.Title)
		if replacement.Title == "" {
			replacement.Title = "untitled"
		}
		replacement.Slug = strings.TrimSpace(replacement.Slug)
		if replacement.Slug == "" {
			replacement.Slug = uniquePhotographSlugLocked(s.database.Photographs, id, replacement.Title)
		} else if ValidateSlug(replacement.Slug) != nil {
			return Photograph{}, errors.New("invalid photograph slug")
		} else {
			for _, other := range s.database.Photographs {
				if other.ID != id && other.Slug == replacement.Slug {
					return Photograph{}, ErrSlugTaken
				}
			}
		}
		replacement.Caption = strings.TrimSpace(replacement.Caption)
		replacement.Date = strings.TrimSpace(replacement.Date)
		replacement.AltText = strings.TrimSpace(replacement.AltText)
		replacement.CreatedAt = current.CreatedAt
		replacement.UpdatedAt = time.Now().UTC()
		s.database.Photographs[index] = replacement
		s.ensurePhotographResourceLocked(&s.database.Photographs[index])
		if err := s.persistPhotographLocked(id, false); err != nil {
			return Photograph{}, err
		}
		return s.database.Photographs[index], nil
	}
	return Photograph{}, ErrNotFound
}

func (s *Store) DeletePhotograph(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, photograph := range s.database.Photographs {
		if photograph.ID != id {
			continue
		}
		s.database.Photographs = append(s.database.Photographs[:index], s.database.Photographs[index+1:]...)
		s.cleanupResourceLocked(photograph.ResourceID)
		return s.persistPhotographLocked(id, true)
	}
	return ErrNotFound
}

func (s *Store) Photographs() []PublicPhotograph {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PublicPhotograph, 0, len(s.database.Photographs))
	for _, photograph := range s.database.Photographs {
		for _, media := range s.database.MediaAssets {
			if media.ID == photograph.MediaID {
				out = append(out, PublicPhotograph{ID: photograph.ID, ResourceID: photograph.ResourceID, MediaID: photograph.MediaID, Slug: photograph.Slug, Title: photograph.Title, Caption: photograph.Caption, Date: photograph.Date, AltText: photograph.AltText, Media: media.Public(), CreatedAt: photograph.CreatedAt, UpdatedAt: photograph.UpdatedAt})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) PhotographByMediaID(mediaID int64) (Photograph, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, photograph := range s.database.Photographs {
		if photograph.MediaID == mediaID {
			return photograph, nil
		}
	}
	return Photograph{}, ErrNotFound
}
