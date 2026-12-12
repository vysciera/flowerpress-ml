package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
)

type ExhibitionItem struct {
	ProjectID int64  `json:"project_id"`
	ImageID   string `json:"image_id,omitempty"`
	Caption   string `json:"caption,omitempty"`
}

type Exhibition struct {
	ID                int64            `json:"id"`
	ResourceID        string           `json:"resource_id,omitempty"`
	Title             string           `json:"title"`
	Slug              string           `json:"slug"`
	SlugHistory       []string         `json:"slug_history,omitempty"`
	Text              string           `json:"text,omitempty"`
	Publication       PublicationState `json:"publication,omitempty"`
	CuratedProjectIDs []int64          `json:"curated_project_ids,omitempty"`
	Items             []ExhibitionItem `json:"items,omitempty"`
	StartsAt          time.Time        `json:"starts_at,omitempty"`
	EndsAt            time.Time        `json:"ends_at,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

type PublicExhibitionItem struct {
	Project PublicProject       `json:"project"`
	Image   *PublicProjectImage `json:"image,omitempty"`
	Caption string              `json:"caption,omitempty"`
}

type PublicExhibition struct {
	ID                int64                  `json:"id"`
	ResourceID        string                 `json:"resource_id"`
	Title             string                 `json:"title"`
	Slug              string                 `json:"slug"`
	URLHistory        []string               `json:"url_history,omitempty"`
	Text              string                 `json:"text,omitempty"`
	Publication       PublicationState       `json:"publication"`
	CuratedProjectIDs []int64                `json:"curated_project_ids,omitempty"`
	Items             []PublicExhibitionItem `json:"items,omitempty"`
	StartsAt          time.Time              `json:"starts_at,omitempty"`
	EndsAt            time.Time              `json:"ends_at,omitempty"`
	LinkURL           string                 `json:"link_url"`
	EditURL           string                 `json:"edit_url"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type ReviewLink struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Label     string    `json:"label,omitempty"`
	TokenHash string    `json:"token_hash"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	RevokedAt time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	LastUsed  time.Time `json:"last_used,omitempty"`
}

type PublicReviewLink struct {
	ID        int64      `json:"id"`
	ProjectID int64      `json:"project_id"`
	Label     string     `json:"label,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	LastUsed  *time.Time `json:"last_used,omitempty"`
}

type ExhibitionReviewLink struct {
	ID           int64     `json:"id"`
	ExhibitionID int64     `json:"exhibition_id"`
	Label        string    `json:"label,omitempty"`
	TokenHash    string    `json:"token_hash"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	RevokedAt    time.Time `json:"revoked_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	LastUsed     time.Time `json:"last_used,omitempty"`
}

type PublicExhibitionReviewLink struct {
	ID           int64      `json:"id"`
	ExhibitionID int64      `json:"exhibition_id"`
	Label        string     `json:"label,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	LastUsed     *time.Time `json:"last_used,omitempty"`
}

type AuditEntry struct {
	ID        int64          `json:"id"`
	Actor     string         `json:"actor,omitempty"`
	Action    string         `json:"action"`
	Entity    string         `json:"entity,omitempty"`
	EntityID  string         `json:"entity_id,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

func HashReviewToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func (s *Store) AppendAudit(actor, action, entity, entityID string, details map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := AuditEntry{
		ID: s.database.NextAuditID, Actor: strings.TrimSpace(actor), Action: strings.TrimSpace(action),
		Entity: strings.TrimSpace(entity), EntityID: strings.TrimSpace(entityID), Details: details, CreatedAt: time.Now().UTC(),
	}
	s.database.NextAuditID++
	s.database.AuditLog = append(s.database.AuditLog, entry)
	if len(s.database.AuditLog) > 1000 {
		s.database.AuditLog = append([]AuditEntry(nil), s.database.AuditLog[len(s.database.AuditLog)-1000:]...)
	}
	_ = s.persistAuditEntryLocked(entry)
}

func (s *Store) AuditEntries(limit int) []AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit < 1 || limit > 500 {
		limit = 100
	}
	start := len(s.database.AuditLog) - limit
	if start < 0 {
		start = 0
	}
	out := append([]AuditEntry(nil), s.database.AuditLog[start:]...)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) ProjectBacklinks(projectID int64, publicOnlyArgs ...bool) []Project {
	publicOnly := len(publicOnlyArgs) > 0 && publicOnlyArgs[0]
	s.mu.RLock()
	defer s.mu.RUnlock()
	targetResourceID := s.projectResourceIDLocked(projectID)
	if targetResourceID == "" {
		return nil
	}
	now := time.Now().UTC()
	projectByResource := make(map[string]Project, len(s.database.Projects))
	for _, project := range s.database.Projects {
		if project.ID == projectID || strings.TrimSpace(project.ResourceID) == "" {
			continue
		}
		if publicOnly {
			if !project.IsListed(now) {
				continue
			}
			project = project.PublishedCopy()
		}
		projectByResource[project.ResourceID] = project
	}
	relationships := s.database.ResourceRelationships
	if publicOnly {
		relationships = s.publicResourceRelationshipsLocked(now)
	}
	seen := map[int64]struct{}{}
	out := make([]Project, 0)
	for _, relationship := range relationships {
		if relationship.TargetResourceID != targetResourceID {
			continue
		}
		project, ok := projectByResource[relationship.SourceResourceID]
		if !ok {
			continue
		}
		if _, duplicate := seen[project.ID]; duplicate {
			continue
		}
		seen[project.ID] = struct{}{}
		project.normalize()
		out = append(out, project)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) MediaAssetByHash(hash string) (MediaAsset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return MediaAsset{}, ErrNotFound
	}
	rows, err := s.sqlite.queryTextRows(`SELECT id FROM media_assets WHERE sha256 = ? LIMIT 1`, hash)
	if err != nil {
		return MediaAsset{}, err
	}
	if len(rows) == 0 || len(rows[0]) == 0 {
		return MediaAsset{}, ErrNotFound
	}
	id := sqliteInt64(rows[0][0])
	for _, asset := range s.database.MediaAssets {
		if asset.ID == id {
			return asset, nil
		}
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) UpdateMediaTechnical(id int64, sha256, colorProfile, status string, derivatives []ImageDerivative) (MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.MediaAssets {
		asset := &s.database.MediaAssets[index]
		if asset.ID != id {
			continue
		}
		asset.SHA256 = strings.TrimSpace(sha256)
		asset.ColorProfile = strings.TrimSpace(colorProfile)
		asset.ProcessingStatus = strings.TrimSpace(status)
		if asset.ProcessingStatus == "" {
			asset.ProcessingStatus = "ready"
		}
		asset.Derivatives = append([]ImageDerivative(nil), derivatives...)
		asset.UpdatedAt = time.Now().UTC()
		for projectIndex := range s.database.Projects {
			for imageIndex := range s.database.Projects[projectIndex].Images {
				image := &s.database.Projects[projectIndex].Images[imageIndex]
				if image.MediaID == asset.ID || (image.MediaID == 0 && image.Path == asset.Path) {
					image.MediaID = asset.ID
					image.SHA256 = asset.SHA256
					image.ColorProfile = asset.ColorProfile
					image.ProcessingStatus = asset.ProcessingStatus
					image.Derivatives = append([]ImageDerivative(nil), asset.Derivatives...)
				}
			}
		}
		if err := s.persistMediaAssetLocked(asset.ID, projectIDsUsingMediaPath(s.database, asset.Path)...); err != nil {
			return MediaAsset{}, err
		}
		return *asset, nil
	}
	return MediaAsset{}, ErrNotFound
}

type BulkPublicationUpdate struct {
	Lifecycle  string
	Visibility string
}

// BulkUpdateProjectsPublication applies canonical publication changes. Empty
// lifecycle or visibility values preserve the current value.
func (s *Store) BulkUpdateProjectsPublication(ids []int64, publication BulkPublicationUpdate) ([]Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wanted := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id > 0 {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil, errors.New("select at least one project")
	}
	publication.Lifecycle = strings.ToLower(strings.TrimSpace(publication.Lifecycle))
	publication.Visibility = strings.ToLower(strings.TrimSpace(publication.Visibility))
	if publication.Lifecycle != "" {
		switch publication.Lifecycle {
		case LifecycleDraft, LifecyclePublished, LifecycleArchived:
		default:
			return nil, errors.New("invalid project lifecycle")
		}
	}
	if publication.Visibility != "" {
		switch publication.Visibility {
		case VisibilityPublic, VisibilityUnlisted, VisibilityPrivate:
		default:
			return nil, errors.New("invalid project visibility")
		}
	}

	now := time.Now().UTC()
	updated := make([]Project, 0, len(wanted))
	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		if _, ok := wanted[project.ID]; !ok {
			continue
		}
		s.appendProjectRevisionLocked(*project, "bulk edit")
		previous := normalizePublicationState(project.Publication)
		next := previous
		if publication.Lifecycle != "" {
			next.Lifecycle = publication.Lifecycle
		}
		if publication.Visibility != "" {
			next.Visibility = publication.Visibility
		}
		next = preparePublicationTransition(next, previous, now)
		project.Publication = next
		project.UpdatedAt = now

		switch next.Lifecycle {
		case LifecyclePublished:
			if project.WorkingCopy && project.PublishedVersion != nil && previous.Lifecycle == LifecyclePublished {
				// Publication metadata may change without publishing unrelated
				// working-copy edits. Keep the existing visitor snapshot and only
				// update its publication envelope.
				project.PublishedVersion.Publication = next
			} else {
				project.PublishedVersion = PublicationFromProjectWithContents(*project, s.projectContentMembershipsLocked(project.ResourceID))
				project.WorkingCopy = false
			}
		case LifecycleArchived:
			project.WorkingCopy = false
			if project.PublishedVersion != nil {
				project.PublishedVersion.Publication = next
			}
		case LifecycleDraft:
			project.PublishedVersion = nil
			project.WorkingCopy = false
		}
		project.normalize()
		updated = append(updated, *project)
	}
	idsToPersist := make([]int64, 0, len(updated))
	for _, project := range updated {
		idsToPersist = append(idsToPersist, project.ID)
	}
	if err := s.persistProjectsLocked(idsToPersist, false); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Store) BulkUpdateMedia(ids []int64, title, altText string) ([]MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wanted := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id > 0 {
			wanted[id] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil, errors.New("select at least one media asset")
	}
	updated := make([]MediaAsset, 0, len(wanted))
	for index := range s.database.MediaAssets {
		asset := &s.database.MediaAssets[index]
		if _, ok := wanted[asset.ID]; !ok {
			continue
		}
		if title != "" {
			asset.Title = strings.TrimSpace(title)
		}
		if altText != "" {
			asset.AltText = strings.TrimSpace(altText)
		}
		asset.UpdatedAt = time.Now().UTC()
		updated = append(updated, *asset)
	}
	idsToPersist := make([]int64, 0, len(updated))
	for _, asset := range updated {
		idsToPersist = append(idsToPersist, asset.ID)
	}
	if err := s.persistMediaAssetsLocked(idsToPersist); err != nil {
		return nil, err
	}
	return updated, nil
}

func normalizeExhibition(exhibition *Exhibition) {
	exhibition.Title = strings.TrimSpace(exhibition.Title)
	exhibition.Slug = strings.TrimSpace(exhibition.Slug)
	exhibition.Text = strings.TrimSpace(exhibition.Text)
	if !publicationStatePresent(exhibition.Publication) {
		exhibition.Publication = PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}
	} else {
		exhibition.Publication = normalizePublicationState(exhibition.Publication)
	}
	curated := make([]int64, 0, len(exhibition.CuratedProjectIDs))
	seenCurated := map[int64]struct{}{}
	for _, id := range exhibition.CuratedProjectIDs {
		if id <= 0 {
			continue
		}
		if _, exists := seenCurated[id]; exists {
			continue
		}
		seenCurated[id] = struct{}{}
		curated = append(curated, id)
	}
	exhibition.CuratedProjectIDs = curated
	items := make([]ExhibitionItem, 0, len(exhibition.Items))
	for _, item := range exhibition.Items {
		if item.ProjectID <= 0 {
			continue
		}
		item.ImageID = strings.TrimSpace(item.ImageID)
		item.Caption = strings.TrimSpace(item.Caption)
		items = append(items, item)
	}
	exhibition.Items = items
}

func (s *Store) exhibitionPublicLocked(exhibition Exhibition) PublicExhibition {
	items := make([]PublicExhibitionItem, 0, len(exhibition.Items))
	for _, item := range exhibition.Items {
		var project Project
		found := false
		for _, candidate := range s.database.Projects {
			if candidate.ID == item.ProjectID {
				project = candidate
				found = true
				break
			}
		}
		if !found {
			continue
		}
		publicProject := project.Public()
		var selected *PublicProjectImage
		if item.ImageID != "" {
			for index := range publicProject.Images {
				if publicProject.Images[index].ID == item.ImageID {
					copy := publicProject.Images[index]
					selected = &copy
					break
				}
			}
		}
		items = append(items, PublicExhibitionItem{Project: publicProject, Image: selected, Caption: item.Caption})
	}
	return PublicExhibition{
		ID: exhibition.ID, ResourceID: exhibition.ResourceID, Title: exhibition.Title, Slug: exhibition.Slug, URLHistory: append([]string(nil), exhibition.SlugHistory...), Text: exhibition.Text, Publication: exhibition.Publication,
		CuratedProjectIDs: append([]int64(nil), exhibition.CuratedProjectIDs...), Items: items, StartsAt: exhibition.StartsAt, EndsAt: exhibition.EndsAt, LinkURL: "/exhibitions/" + exhibition.Slug,
		EditURL: "/account/exhibitions?edit=" + exhibition.Slug, CreatedAt: exhibition.CreatedAt, UpdatedAt: exhibition.UpdatedAt,
	}
}

func (s *Store) Exhibitions(includePrivate bool) []PublicExhibition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	out := make([]PublicExhibition, 0, len(s.database.Exhibitions))
	for _, exhibition := range s.database.Exhibitions {
		if !includePrivate {
			if !CanDiscoverPublication(exhibition.Publication, now, AccessContext{}) {
				continue
			}
			if !exhibition.StartsAt.IsZero() && exhibition.StartsAt.After(now) {
				continue
			}
			if !exhibition.EndsAt.IsZero() && exhibition.EndsAt.Before(now) {
				continue
			}
		}
		out = append(out, s.exhibitionPublicLocked(exhibition))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

func (s *Store) ExhibitionBySlug(slug string, includePrivate bool) (PublicExhibition, error) {
	exhibition, _, err := s.ExhibitionBySlugWithRedirect(slug, includePrivate)
	return exhibition, err
}

func (s *Store) ExhibitionBySlugWithRedirect(slug string, includePrivate bool) (PublicExhibition, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	slug = strings.TrimSpace(slug)
	rows, err := s.sqlite.queryTextRows(`SELECT id FROM exhibitions WHERE slug = ? LIMIT 1`, slug)
	if err != nil {
		return PublicExhibition{}, false, err
	}
	if len(rows) == 1 && len(rows[0]) > 0 {
		id := sqliteInt64(rows[0][0])
		for _, exhibition := range s.database.Exhibitions {
			if exhibition.ID != id {
				continue
			}
			if !includePrivate && !CanViewPublication(exhibition.Publication, time.Now().UTC(), AccessContext{}) {
				return PublicExhibition{}, false, ErrNotFound
			}
			return s.exhibitionPublicLocked(exhibition), false, nil
		}
	}
	for _, exhibition := range s.database.Exhibitions {
		redirected := false
		if exhibition.Slug != slug {
			matched := false
			for _, previous := range exhibition.SlugHistory {
				if previous == slug {
					matched = true
					redirected = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if !includePrivate && !CanViewPublication(exhibition.Publication, time.Now().UTC(), AccessContext{}) {
			return PublicExhibition{}, false, ErrNotFound
		}
		return s.exhibitionPublicLocked(exhibition), redirected, nil
	}
	return PublicExhibition{}, false, ErrNotFound
}

func (s *Store) SaveExhibition(exhibition Exhibition) (Exhibition, error) {
	return s.SaveExhibitionWithRedirect(exhibition, true)
}

func (s *Store) SaveExhibitionWithRedirect(exhibition Exhibition, preserveRedirect bool) (Exhibition, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalizeExhibition(&exhibition)
	if exhibition.Title == "" {
		return Exhibition{}, errors.New("title is required")
	}
	if exhibition.Slug == "" {
		exhibition.Slug = Slugify(exhibition.Title)
	}
	if err := ValidateSlug(exhibition.Slug); err != nil {
		return Exhibition{}, err
	}
	for _, current := range s.database.Exhibitions {
		if current.ID == exhibition.ID {
			continue
		}
		if current.Slug == exhibition.Slug {
			return Exhibition{}, ErrSlugTaken
		}
		for _, previous := range current.SlugHistory {
			if previous == exhibition.Slug {
				return Exhibition{}, ErrSlugTaken
			}
		}
	}
	now := time.Now().UTC()
	if exhibition.ID > 0 {
		for index := range s.database.Exhibitions {
			if s.database.Exhibitions[index].ID == exhibition.ID {
				current := s.database.Exhibitions[index]
				exhibition.ResourceID = current.ResourceID
				exhibition.CreatedAt = current.CreatedAt
				exhibition.UpdatedAt = now
				history := append([]string(nil), current.SlugHistory...)
				if exhibition.Slug != current.Slug {
					if preserveRedirect && current.Slug != "" {
						history = append(history, current.Slug)
					} else if !preserveRedirect {
						filtered := history[:0]
						for _, route := range history {
							if route != current.Slug {
								filtered = append(filtered, route)
							}
						}
						history = filtered
					}
				}
				exhibition.SlugHistory = uniqueStrings(history)
				filteredHistory := exhibition.SlugHistory[:0]
				for _, route := range exhibition.SlugHistory {
					if route != exhibition.Slug {
						filteredHistory = append(filteredHistory, route)
					}
				}
				exhibition.SlugHistory = filteredHistory
				exhibition.Publication = preparePublicationTransition(exhibition.Publication, current.Publication, now)
				s.database.Exhibitions[index] = exhibition
				s.ensureExhibitionResourceLocked(&s.database.Exhibitions[index])
				s.syncExhibitionMembershipsLocked(s.database.Exhibitions[index])
				if err := s.persistExhibitionLocked(exhibition.ID, true); err != nil {
					return Exhibition{}, err
				}
				return exhibition, nil
			}
		}
		return Exhibition{}, ErrNotFound
	}
	exhibition.ID = s.database.NextExhibitionID
	s.database.NextExhibitionID++
	exhibition.CreatedAt = now
	exhibition.UpdatedAt = now
	exhibition.Publication = preparePublicationTransition(exhibition.Publication, PublicationState{}, now)
	exhibition.ResourceID = defaultResourceID(ResourceSourceExhibition, exhibition.ID)
	s.database.Exhibitions = append(s.database.Exhibitions, exhibition)
	s.ensureExhibitionResourceLocked(&s.database.Exhibitions[len(s.database.Exhibitions)-1])
	s.syncExhibitionMembershipsLocked(s.database.Exhibitions[len(s.database.Exhibitions)-1])
	if err := s.persistExhibitionLocked(exhibition.ID, true); err != nil {
		return Exhibition{}, err
	}
	return exhibition, nil
}

func (s *Store) DeleteExhibition(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.Exhibitions {
		if s.database.Exhibitions[index].ID == id {
			resourceID := s.database.Exhibitions[index].ResourceID
			s.database.Exhibitions = append(s.database.Exhibitions[:index], s.database.Exhibitions[index+1:]...)
			links := s.database.ExhibitionReviewLinks[:0]
			for _, link := range s.database.ExhibitionReviewLinks {
				if link.ExhibitionID != id {
					links = append(links, link)
				}
			}
			s.database.ExhibitionReviewLinks = links
			s.cleanupResourceLocked(resourceID)
			return s.persistExhibitionLocked(id, true)
		}
	}
	return ErrNotFound
}

func (s *Store) CreateReviewLink(projectID int64, label, tokenHash string, expiresAt time.Time) (ReviewLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, project := range s.database.Projects {
		if project.ID == projectID {
			found = true
			break
		}
	}
	if !found {
		return ReviewLink{}, ErrNotFound
	}
	link := ReviewLink{ID: s.database.NextReviewLinkID, ProjectID: projectID, Label: strings.TrimSpace(label), TokenHash: strings.TrimSpace(tokenHash), ExpiresAt: expiresAt, CreatedAt: time.Now().UTC()}
	if link.TokenHash == "" {
		return ReviewLink{}, errors.New("review token is required")
	}
	s.database.NextReviewLinkID++
	s.database.ReviewLinks = append(s.database.ReviewLinks, link)
	if err := s.persistReviewLinksLocked(); err != nil {
		return ReviewLink{}, err
	}
	return link, nil
}

func (s *Store) ReviewLinks(projectID int64) []PublicReviewLink {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PublicReviewLink, 0)
	for _, link := range s.database.ReviewLinks {
		if link.ProjectID != projectID {
			continue
		}
		public := PublicReviewLink{ID: link.ID, ProjectID: link.ProjectID, Label: link.Label, CreatedAt: link.CreatedAt}
		if !link.ExpiresAt.IsZero() {
			value := link.ExpiresAt
			public.ExpiresAt = &value
		}
		if !link.RevokedAt.IsZero() {
			value := link.RevokedAt
			public.RevokedAt = &value
		}
		if !link.LastUsed.IsZero() {
			value := link.LastUsed
			public.LastUsed = &value
		}
		out = append(out, public)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) ValidateReviewToken(projectID int64, token string) bool {
	hash := HashReviewToken(token)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.ReviewLinks {
		link := &s.database.ReviewLinks[index]
		if link.ProjectID != projectID || link.TokenHash != hash || !link.RevokedAt.IsZero() || (!link.ExpiresAt.IsZero() && link.ExpiresAt.Before(now)) {
			continue
		}
		link.LastUsed = now
		_ = s.persistReviewLinksLocked()
		return true
	}
	return false
}

func (s *Store) RevokeReviewLink(projectID, linkID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.ReviewLinks {
		link := &s.database.ReviewLinks[index]
		if link.ID == linkID && link.ProjectID == projectID {
			link.RevokedAt = time.Now().UTC()
			return s.persistReviewLinksLocked()
		}
	}
	return ErrNotFound
}

func (s *Store) CreateExhibitionReviewLink(exhibitionID int64, label, tokenHash string, expiresAt time.Time) (ExhibitionReviewLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, exhibition := range s.database.Exhibitions {
		if exhibition.ID == exhibitionID {
			found = true
			break
		}
	}
	if !found {
		return ExhibitionReviewLink{}, ErrNotFound
	}
	link := ExhibitionReviewLink{ID: s.database.NextReviewLinkID, ExhibitionID: exhibitionID, Label: strings.TrimSpace(label), TokenHash: strings.TrimSpace(tokenHash), ExpiresAt: expiresAt, CreatedAt: time.Now().UTC()}
	if link.TokenHash == "" {
		return ExhibitionReviewLink{}, errors.New("review token is required")
	}
	s.database.NextReviewLinkID++
	s.database.ExhibitionReviewLinks = append(s.database.ExhibitionReviewLinks, link)
	if err := s.persistReviewLinksLocked(); err != nil {
		return ExhibitionReviewLink{}, err
	}
	return link, nil
}

func (s *Store) ExhibitionReviewLinks(exhibitionID int64) []PublicExhibitionReviewLink {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PublicExhibitionReviewLink, 0)
	for _, link := range s.database.ExhibitionReviewLinks {
		if link.ExhibitionID != exhibitionID {
			continue
		}
		public := PublicExhibitionReviewLink{ID: link.ID, ExhibitionID: link.ExhibitionID, Label: link.Label, CreatedAt: link.CreatedAt}
		if !link.ExpiresAt.IsZero() {
			value := link.ExpiresAt
			public.ExpiresAt = &value
		}
		if !link.RevokedAt.IsZero() {
			value := link.RevokedAt
			public.RevokedAt = &value
		}
		if !link.LastUsed.IsZero() {
			value := link.LastUsed
			public.LastUsed = &value
		}
		out = append(out, public)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) ValidateExhibitionReviewToken(exhibitionID int64, token string) bool {
	hash := HashReviewToken(token)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.ExhibitionReviewLinks {
		link := &s.database.ExhibitionReviewLinks[index]
		if link.ExhibitionID != exhibitionID || link.TokenHash != hash || !link.RevokedAt.IsZero() || (!link.ExpiresAt.IsZero() && link.ExpiresAt.Before(now)) {
			continue
		}
		link.LastUsed = now
		_ = s.persistReviewLinksLocked()
		return true
	}
	return false
}

func (s *Store) RevokeExhibitionReviewLink(exhibitionID, linkID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.ExhibitionReviewLinks {
		link := &s.database.ExhibitionReviewLinks[index]
		if link.ID == linkID && link.ExhibitionID == exhibitionID {
			link.RevokedAt = time.Now().UTC()
			return s.persistReviewLinksLocked()
		}
	}
	return ErrNotFound
}

// ValidateResourceReviewToken resolves review capability access through the
// canonical Resource identity. Projects (including Articles/Artifacts) and
// Exhibitions keep their existing storage during new-internal.3, but callers no
// longer need to know which review-link table backs the resource.
func (s *Store) ValidateResourceReviewToken(resourceID, token string) bool {
	resourceID = strings.TrimSpace(resourceID)
	token = strings.TrimSpace(token)
	if resourceID == "" || token == "" {
		return false
	}
	hash := HashReviewToken(token)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	var resource Resource
	found := false
	for _, candidate := range s.database.Resources {
		if candidate.ID == resourceID {
			resource = candidate
			found = true
			break
		}
	}
	if !found {
		return false
	}
	validLink := func(tokenHash string, expiresAt, revokedAt time.Time) bool {
		return tokenHash == hash && revokedAt.IsZero() && (expiresAt.IsZero() || !expiresAt.Before(now))
	}
	switch resource.SourceType {
	case ResourceSourceProject:
		for index := range s.database.ReviewLinks {
			link := &s.database.ReviewLinks[index]
			if link.ProjectID != resource.SourceID || !validLink(link.TokenHash, link.ExpiresAt, link.RevokedAt) {
				continue
			}
			link.LastUsed = now
			_ = s.persistReviewLinksLocked()
			return true
		}
	case ResourceSourceExhibition:
		for index := range s.database.ExhibitionReviewLinks {
			link := &s.database.ExhibitionReviewLinks[index]
			if link.ExhibitionID != resource.SourceID || !validLink(link.TokenHash, link.ExpiresAt, link.RevokedAt) {
				continue
			}
			link.LastUsed = now
			_ = s.persistReviewLinksLocked()
			return true
		}
	}
	return false
}
