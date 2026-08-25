package store

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type CollectionSummary struct {
	Collection
	MemberCount int `json:"member_count"`
}

type ResourcePickerItem struct {
	ResourceID   string `json:"resource_id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle,omitempty"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	EditURL      string `json:"edit_url,omitempty"`
}

func normalizeCollectionRecord(collection *Collection) error {
	if collection == nil {
		return errors.New("collection is required")
	}
	collection.Title = strings.TrimSpace(collection.Title)
	collection.Description = strings.TrimSpace(collection.Description)
	purpose, ok := CanonicalCollectionPurpose(collection.Purpose)
	if !ok {
		return errors.New("invalid collection purpose")
	}
	collection.Purpose = purpose
	if collection.Title == "" {
		return errors.New("collection title is required")
	}
	return nil
}

func (s *Store) collectionMemberCountLocked(resourceID string) int {
	count := 0
	for _, membership := range s.database.ResourceMemberships {
		if membership.ContainerResourceID == resourceID && membership.Role == MembershipCollectionMember {
			count++
		}
	}
	return count
}

func (s *Store) Collections(includeArchived bool) []CollectionSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CollectionSummary, 0, len(s.database.Collections))
	for _, collection := range s.database.Collections {
		if !includeArchived && collection.Archived() {
			continue
		}
		out = append(out, CollectionSummary{Collection: collection, MemberCount: s.collectionMemberCountLocked(collection.ResourceID)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Archived() != out[j].Archived() {
			return !out[i].Archived()
		}
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func (s *Store) CollectionByID(id int64) (Collection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, collection := range s.database.Collections {
		if collection.ID == id {
			return collection, nil
		}
	}
	return Collection{}, ErrNotFound
}

func (s *Store) CreateCollection(input Collection) (Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := normalizeCollectionRecord(&input); err != nil {
		return Collection{}, err
	}
	now := time.Now().UTC()
	id := s.database.NextCollectionID
	if id < 1 {
		id = 1
	}
	input.ID = id
	input.ResourceID = defaultResourceID(ResourceSourceCollection, id)
	input.ArchivedAt = nil
	input.CreatedAt = now
	input.UpdatedAt = now
	s.database.NextCollectionID = id + 1
	s.database.Collections = append(s.database.Collections, input)
	s.ensureCollectionResourceLocked(&s.database.Collections[len(s.database.Collections)-1])
	if err := s.persistCollectionLocked(id, false); err != nil {
		return Collection{}, err
	}
	return s.database.Collections[len(s.database.Collections)-1], nil
}

func (s *Store) UpdateCollection(id int64, replacement Collection) (Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := normalizeCollectionRecord(&replacement); err != nil {
		return Collection{}, err
	}
	for index := range s.database.Collections {
		current := s.database.Collections[index]
		if current.ID != id {
			continue
		}
		replacement.ID = current.ID
		replacement.ResourceID = current.ResourceID
		replacement.CreatedAt = current.CreatedAt
		replacement.ArchivedAt = current.ArchivedAt
		replacement.UpdatedAt = time.Now().UTC()
		s.database.Collections[index] = replacement
		s.ensureCollectionResourceLocked(&s.database.Collections[index])
		if err := s.persistCollectionLocked(id, false); err != nil {
			return Collection{}, err
		}
		return s.database.Collections[index], nil
	}
	return Collection{}, ErrNotFound
}

func (s *Store) SetCollectionArchived(id int64, archived bool) (Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.Collections {
		collection := &s.database.Collections[index]
		if collection.ID != id {
			continue
		}
		if archived {
			if collection.ArchivedAt == nil {
				now := time.Now().UTC()
				collection.ArchivedAt = &now
			}
		} else {
			collection.ArchivedAt = nil
		}
		collection.UpdatedAt = time.Now().UTC()
		s.ensureCollectionResourceLocked(collection)
		if err := s.persistCollectionLocked(id, false); err != nil {
			return Collection{}, err
		}
		return *collection, nil
	}
	return Collection{}, ErrNotFound
}

func (s *Store) DeleteCollection(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, collection := range s.database.Collections {
		if collection.ID != id {
			continue
		}
		s.database.Collections = append(s.database.Collections[:index], s.database.Collections[index+1:]...)
		s.cleanupResourceLocked(collection.ResourceID)
		return s.persistCollectionLocked(id, true)
	}
	return ErrNotFound
}

func (s *Store) collectionMembershipsLocked(resourceID string) []ResourceMembership {
	out := make([]ResourceMembership, 0)
	for _, membership := range s.database.ResourceMemberships {
		if membership.ContainerResourceID != resourceID || membership.Role != MembershipCollectionMember {
			continue
		}
		out = append(out, cloneMembership(membership))
	}
	sort.SliceStable(out, func(i, j int) bool { return membershipLess(out[i], out[j]) })
	return out
}

func (s *Store) prepareCollectionMembersLocked(collectionID int64, desired []ResourceMembership) (string, []ResourceMembership, error) {
	containerResourceID := ""
	for _, collection := range s.database.Collections {
		if collection.ID == collectionID {
			containerResourceID = collection.ResourceID
			break
		}
	}
	if containerResourceID == "" {
		return "", nil, ErrNotFound
	}
	seen := map[string]struct{}{}
	prepared := make([]ResourceMembership, 0, len(desired))
	for index, membership := range desired {
		memberResourceID := strings.TrimSpace(membership.MemberResourceID)
		if memberResourceID == "" {
			return "", nil, errors.New("collection members require a resource id")
		}
		if memberResourceID == containerResourceID {
			return "", nil, errors.New("a collection cannot contain itself")
		}
		var resource Resource
		found := false
		for _, candidate := range s.database.Resources {
			if candidate.ID == memberResourceID {
				resource = candidate
				found = true
				break
			}
		}
		if !found {
			return "", nil, ErrNotFound
		}
		if resource.Kind == ResourceKindCollection || resource.SourceType == ResourceSourceCollection {
			return "", nil, errors.New("nested collections are not supported")
		}
		if _, duplicate := seen[memberResourceID]; duplicate {
			return "", nil, errors.New("a collection cannot contain the same resource twice")
		}
		seen[memberResourceID] = struct{}{}
		position := membership.Position
		if position <= 0 {
			position = index + 1
		}
		prepared = append(prepared, ResourceMembership{
			ContainerResourceID: containerResourceID,
			MemberResourceID:    memberResourceID,
			Role:                MembershipCollectionMember,
			Position:            position,
			Metadata:            normalizedStringMap(membership.Metadata),
		})
	}
	sort.SliceStable(prepared, func(i, j int) bool { return membershipLess(prepared[i], prepared[j]) })
	for index := range prepared {
		prepared[index].Position = index + 1
	}
	return containerResourceID, prepared, nil
}

func (s *Store) ValidateCollectionMembers(collectionID int64, desired []ResourceMembership) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, _, err := s.prepareCollectionMembersLocked(collectionID, desired)
	return err
}

func (s *Store) SetCollectionMembers(collectionID int64, desired []ResourceMembership) ([]ResourceMembership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	containerResourceID, prepared, err := s.prepareCollectionMembersLocked(collectionID, desired)
	if err != nil {
		return nil, err
	}
	// Collection membership is canonical, owner-authored data rather than a
	// derived projection. Reuse the managed membership synchronizer only
	// for stable IDs/reordering, using the collection role as its owner marker.
	s.syncManagedMembershipsLocked(ManagedByCollection, containerResourceID, prepared)
	memberships := s.collectionMembershipsLocked(containerResourceID)
	for index := range s.database.Collections {
		if s.database.Collections[index].ID == collectionID {
			s.database.Collections[index].UpdatedAt = time.Now().UTC()
			s.ensureCollectionResourceLocked(&s.database.Collections[index])
			break
		}
	}
	if err := s.persistCollectionLocked(collectionID, true); err != nil {
		return nil, err
	}
	return memberships, nil
}

func (s *Store) CollectionMemberships(collectionID int64) []ResourceMembership {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, collection := range s.database.Collections {
		if collection.ID == collectionID {
			return s.collectionMembershipsLocked(collection.ResourceID)
		}
	}
	return nil
}

func (s *Store) resourcePickerItemLocked(resource Resource) (ResourcePickerItem, bool) {
	item := ResourcePickerItem{ResourceID: resource.ID, Kind: resource.Kind}
	switch resource.SourceType {
	case ResourceSourceProject:
		for _, project := range s.database.Projects {
			if project.ID != resource.SourceID {
				continue
			}
			public := project.Public()
			item.Title = project.Title
			item.Subtitle = fmt.Sprintf("%s · %s", project.Type, PublicationBucket(project.Publication, time.Now().UTC()))
			item.ThumbnailURL = public.ThumbnailURL
			if item.ThumbnailURL == "" {
				item.ThumbnailURL = public.ImageURL
			}
			item.EditURL = public.EditURL
			return item, true
		}
	case ResourceSourcePhotograph:
		for _, photograph := range s.database.Photographs {
			if photograph.ID != resource.SourceID {
				continue
			}
			item.Title = photograph.Title
			item.Subtitle = photograph.Date
			for _, media := range s.database.MediaAssets {
				if media.ID == photograph.MediaID {
					public := media.Public()
					item.ThumbnailURL = public.PosterURL
					if item.ThumbnailURL == "" {
						item.ThumbnailURL = public.URL
					}
					break
				}
			}
			item.EditURL = "/account/media"
			return item, true
		}
	case ResourceSourceExhibition:
		for _, exhibition := range s.database.Exhibitions {
			if exhibition.ID != resource.SourceID {
				continue
			}
			item.Title = exhibition.Title
			item.Subtitle = fmt.Sprintf("Exhibition · %s", PublicationBucket(exhibition.Publication, time.Now().UTC()))
			item.EditURL = "/account/exhibitions?edit=" + exhibition.Slug
			return item, true
		}
	}
	return ResourcePickerItem{}, false
}

func (s *Store) ResourcePickerItems() []ResourcePickerItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ResourcePickerItem, 0, len(s.database.Resources))
	for _, resource := range s.database.Resources {
		if resource.Kind == ResourceKindCollection || resource.SourceType == ResourceSourceCollection {
			continue
		}
		if item, ok := s.resourcePickerItemLocked(resource); ok {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func (s *Store) CollectionMemberItems(collectionID int64) []CollectionMemberItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var collection *Collection
	for index := range s.database.Collections {
		if s.database.Collections[index].ID == collectionID {
			collection = &s.database.Collections[index]
			break
		}
	}
	if collection == nil {
		return nil
	}
	memberships := s.collectionMembershipsLocked(collection.ResourceID)
	resources := make(map[string]Resource, len(s.database.Resources))
	for _, resource := range s.database.Resources {
		resources[resource.ID] = resource
	}
	out := make([]CollectionMemberItem, 0, len(memberships))
	for _, membership := range memberships {
		resource, ok := resources[membership.MemberResourceID]
		if !ok {
			continue
		}
		picker, ok := s.resourcePickerItemLocked(resource)
		if !ok {
			continue
		}
		out = append(out, CollectionMemberItem{
			MembershipID: membership.ID,
			ResourceID:   resource.ID,
			Kind:         resource.Kind,
			Role:         membership.Role,
			Position:     membership.Position,
			Metadata:     cloneStringMap(membership.Metadata),
			Title:        picker.Title,
			Subtitle:     picker.Subtitle,
			ThumbnailURL: picker.ThumbnailURL,
			EditURL:      picker.EditURL,
		})
	}
	return out
}
