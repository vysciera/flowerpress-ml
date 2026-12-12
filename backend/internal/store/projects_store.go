package store

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func defaultResourceBase(title string, id int64) string {
	base := Slugify(title)
	if base != "" && ValidateSlug(base) == nil {
		return base
	}
	return fmt.Sprintf("project-%d", id)
}

func uniqueRouteName(base string, ownerID int64, used map[string]int64) string {
	if base == "" || ValidateSlug(base) != nil {
		base = fmt.Sprintf("project-%d", ownerID)
	}
	candidate := base
	for suffix := 2; ; suffix++ {
		owner, inUse := used[candidate]
		if !inUse || owner == ownerID {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}
}

func (s *Store) routeInUse(route string, exceptID int64) bool {
	if strings.TrimSpace(route) == "" {
		return false
	}
	for _, p := range s.database.Projects {
		if p.ID == exceptID {
			continue
		}
		if p.ResourceName == route || p.Slug == route {
			return true
		}
		for _, old := range p.SlugHistory {
			if old == route {
				return true
			}
		}
	}
	return false
}

func (s *Store) CreateProject(project Project) (Project, error) {
	if err := validateCanonicalProjectMutation(project); err != nil {
		return Project{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateSlug(project.Slug); err != nil {
		return Project{}, err
	}
	if s.routeInUse(project.Slug, 0) {
		return Project{}, ErrSlugTaken
	}
	now := time.Now().UTC()
	project.ID = s.database.NextProjectID
	project.ResourceID = defaultResourceID(ResourceSourceProject, project.ID)
	base := defaultResourceBase(project.Title, project.ID)
	used := make(map[string]int64)
	for _, existing := range s.database.Projects {
		used[existing.ResourceName] = existing.ID
		if existing.Slug != "" {
			used[existing.Slug] = existing.ID
		}
		for _, old := range existing.SlugHistory {
			used[old] = existing.ID
		}
	}
	if project.Slug != "" {
		used[project.Slug] = project.ID
	}
	project.ResourceName = uniqueRouteName(base, project.ID, used)
	project.normalize()
	project.CreatedAt = now
	project.UpdatedAt = now
	if err := s.bindProjectMediaLocked(&project); err != nil {
		return Project{}, err
	}
	project.Publication = preparePublicationTransition(project.Publication, PublicationState{}, now)
	if project.Publication.Lifecycle == LifecyclePublished {
		project.PublishedVersion = PublicationFromProjectWithContents(project, nil)
		project.WorkingCopy = false
	}
	s.database.NextProjectID++
	s.database.Projects = append(s.database.Projects, project)
	s.ensureProjectResourceLocked(&s.database.Projects[len(s.database.Projects)-1])
	s.syncAllProjectRelationshipsLocked()
	if err := s.persistProjectLocked(project.ID, true); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (s *Store) UpdateProject(id int64, replacement Project) (Project, error) {
	return s.UpdateProjectWithRedirect(id, replacement, true)
}

func (s *Store) UpdateProjectWithRedirect(id int64, replacement Project, preserveRedirect bool) (Project, error) {
	if err := validateCanonicalProjectMutation(replacement); err != nil {
		return Project{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateSlug(replacement.Slug); err != nil {
		return Project{}, err
	}
	if s.routeInUse(replacement.Slug, id) {
		return Project{}, ErrSlugTaken
	}
	for i := range s.database.Projects {
		current := s.database.Projects[i]
		if current.ID != id {
			continue
		}
		s.appendProjectRevisionLocked(current, "saved")
		replacement.ID = current.ID
		replacement.ResourceID = current.ResourceID
		if strings.TrimSpace(replacement.PresentationProfile) == "" {
			replacement.PresentationProfile = defaultPresentationProfile(replacement)
		}
		used := make(map[string]int64)
		for _, existing := range s.database.Projects {
			if existing.ID == id {
				continue
			}
			used[existing.ResourceName] = existing.ID
			if existing.Slug != "" {
				used[existing.Slug] = existing.ID
			}
			for _, old := range existing.SlugHistory {
				used[old] = existing.ID
			}
		}
		if replacement.Slug != "" {
			used[replacement.Slug] = replacement.ID
		}
		replacement.ResourceName = uniqueRouteName(defaultResourceBase(replacement.Title, replacement.ID), replacement.ID, used)
		replacement.CreatedAt = current.CreatedAt
		replacement.UpdatedAt = time.Now().UTC()
		history := append([]string(nil), current.SlugHistory...)
		if preserveRedirect {
			if replacement.Slug != current.Slug && current.Slug != "" {
				history = append(history, current.Slug)
			}
			if replacement.ResourceName != current.ResourceName && current.ResourceName != "" {
				history = append(history, current.ResourceName)
			}
		} else {
			// The owner explicitly chose not to keep the address being replaced.
			// Older aliases remain intact; only the route that just stopped being
			// canonical is removed from redirect history.
			filtered := history[:0]
			for _, route := range history {
				if route == current.Slug || route == current.ResourceName {
					continue
				}
				filtered = append(filtered, route)
			}
			history = filtered
		}
		replacement.SlugHistory = uniqueStrings(history)
		activeRoutes := map[string]struct{}{replacement.ResourceName: {}}
		if replacement.Slug != "" {
			activeRoutes[replacement.Slug] = struct{}{}
		}
		filteredHistory := replacement.SlugHistory[:0]
		for _, route := range replacement.SlugHistory {
			if _, active := activeRoutes[route]; !active {
				filteredHistory = append(filteredHistory, route)
			}
		}
		replacement.SlugHistory = filteredHistory
		replacement.normalize()
		if err := s.bindProjectMediaLocked(&replacement); err != nil {
			return Project{}, err
		}
		if replacement.WorkingCopy && current.PublishedVersion != nil {
			// Editing a published resource does not demote the visitor-facing publication.
			replacement.Publication = current.Publication
			replacement.PublishedVersion = current.PublishedVersion
			replacement.WorkingCopy = true
		} else if replacement.Publication.Lifecycle == LifecyclePublished {
			replacement.Publication = preparePublicationTransition(replacement.Publication, current.Publication, replacement.UpdatedAt)
			replacement.PublishedVersion = PublicationFromProjectWithContents(replacement, s.projectContentMembershipsLocked(current.ResourceID))
			replacement.WorkingCopy = false
		} else if replacement.Publication.Lifecycle == LifecycleArchived {
			replacement.Publication = preparePublicationTransition(replacement.Publication, current.Publication, replacement.UpdatedAt)
			replacement.PublishedVersion = current.PublishedVersion
			replacement.WorkingCopy = false
		} else {
			replacement.PublishedVersion = nil
			replacement.WorkingCopy = false
		}
		s.database.Projects[i] = replacement
		s.ensureProjectResourceLocked(&s.database.Projects[i])
		s.syncAllProjectRelationshipsLocked()
		if err := s.persistProjectLocked(id, true); err != nil {
			return Project{}, err
		}
		return replacement, nil
	}
	return Project{}, ErrNotFound
}

func uniqueStrings(items []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func (s *Store) Projects(includeDraftsArgs ...bool) []Project {
	includePrivate := false
	if len(includeDraftsArgs) > 0 {
		includePrivate = includeDraftsArgs[0]
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	out := []Project{}
	for _, p := range s.database.Projects {
		p.normalize()
		if includePrivate || p.IsListed(now) {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i], out[j]
		if left.SortOrder != right.SortOrder {
			if left.SortOrder == 0 {
				return false
			}
			if right.SortOrder == 0 {
				return true
			}
			return left.SortOrder < right.SortOrder
		}
		if left.CreatedAt.Equal(right.CreatedAt) {
			return left.ID > right.ID
		}
		return left.CreatedAt.After(right.CreatedAt)
	})
	return out
}

func (s *Store) ProjectByID(id int64) (Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.database.Projects {
		if p.ID == id {
			p.normalize()
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (s *Store) ProjectBySlug(slug string) (Project, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	slug = strings.TrimSpace(slug)
	rows, err := s.sqlite.queryTextRows(`SELECT id FROM projects WHERE slug = ? LIMIT 1`, slug)
	if err != nil {
		return Project{}, false, err
	}
	if len(rows) == 1 && len(rows[0]) > 0 {
		id := sqliteInt64(rows[0][0])
		for _, p := range s.database.Projects {
			if p.ID == id {
				p.normalize()
				return p, false, nil
			}
		}
	}
	for _, p := range s.database.Projects {
		if p.ResourceName == slug {
			p.normalize()
			return p, true, nil
		}
	}
	for _, p := range s.database.Projects {
		for _, old := range p.SlugHistory {
			if old == slug {
				p.normalize()
				return p, true, nil
			}
		}
	}
	return Project{}, false, ErrNotFound
}

func (s *Store) DeleteProject(id int64) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.database.Projects {
		if p.ID == id {
			resourceID := p.ResourceID
			s.database.Projects = append(s.database.Projects[:i], s.database.Projects[i+1:]...)
			revisions := s.database.ProjectRevisions[:0]
			for _, revision := range s.database.ProjectRevisions {
				if revision.ProjectID != id {
					revisions = append(revisions, revision)
				}
			}
			s.database.ProjectRevisions = revisions
			s.cleanupResourceLocked(resourceID)
			if err := s.persistProjectLocked(id, true); err != nil {
				return Project{}, err
			}
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (s *Store) DeleteAllProjects() ([]Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]Project(nil), s.database.Projects...)
	projectMediaPaths := map[string]struct{}{}
	for _, project := range old {
		for _, path := range project.AllImagePaths() {
			path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "/"))
			if path != "" {
				projectMediaPaths[path] = struct{}{}
			}
		}
		s.cleanupResourceLocked(project.ResourceID)
	}
	s.database.Projects = nil
	s.database.ProjectRevisions = nil
	s.database.SiteSettings.FeaturedProjectIDs = nil
	s.database.SiteSettings.FeaturedArticleIDs = nil

	// Project images are authored as Photograph resources by default. Removing
	// only the Project left those Photograph identities alive, which in turn
	// kept MediaAssets permanently "in use" and made the media library
	// impossible to clear. Project-wide deletion owns that dependency chain:
	// detach Photograph resources backed by images from the deleted Projects,
	// then remove media rows that are no longer used elsewhere (for example an
	// About image may legitimately keep a shared MediaAsset alive).
	candidateMediaIDs := map[int64]struct{}{}
	for _, asset := range s.database.MediaAssets {
		if _, ok := projectMediaPaths[asset.Path]; ok {
			candidateMediaIDs[asset.ID] = struct{}{}
		}
	}
	photographs := s.database.Photographs[:0]
	for _, photograph := range s.database.Photographs {
		if _, candidate := candidateMediaIDs[photograph.MediaID]; candidate {
			s.cleanupResourceLocked(photograph.ResourceID)
			continue
		}
		photographs = append(photographs, photograph)
	}
	s.database.Photographs = photographs

	media := s.database.MediaAssets[:0]
	for _, asset := range s.database.MediaAssets {
		if _, candidate := candidateMediaIDs[asset.ID]; candidate {
			if usage, _ := s.mediaUsageLocked(asset.Path); usage == 0 {
				continue
			}
		}
		media = append(media, asset)
	}
	s.database.MediaAssets = media

	// This is a destructive account-data boundary, so rewrite the relational
	// representation as one canonical state instead of leaving dependent rows
	// to a sequence of partial incremental deletes.
	if err := s.rebuildDatabaseLocked(); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return nil, fmt.Errorf("delete all projects: %w", err)
	}
	return old, nil
}
