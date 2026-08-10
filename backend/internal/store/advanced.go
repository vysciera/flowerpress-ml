package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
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
	Title             string           `json:"title"`
	Slug              string           `json:"slug"`
	SlugHistory       []string         `json:"slug_history,omitempty"`
	Text              string           `json:"text,omitempty"`
	Status            string           `json:"status,omitempty"`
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
	Title             string                 `json:"title"`
	Slug              string                 `json:"slug"`
	URLHistory        []string               `json:"url_history,omitempty"`
	Text              string                 `json:"text,omitempty"`
	Status            string                 `json:"status"`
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
	_ = s.saveLocked()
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

func (s *Store) ProjectBacklinks(projectID int64) []Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var target Project
	for _, project := range s.database.Projects {
		if project.ID == projectID {
			target = project
			break
		}
	}
	target.normalize()
	out := make([]Project, 0)
	for _, project := range s.database.Projects {
		if project.ID == projectID {
			continue
		}
		references := project.ParentProjectID == projectID || project.PreviousProjectID == projectID || project.NextProjectID == projectID
		if !references {
			for _, relatedID := range project.RelatedProjectIDs {
				if relatedID == projectID {
					references = true
					break
				}
			}
		}
		if !references {
			id := strconv.FormatInt(projectID, 10)
			text := strings.ToLower(project.Description + "\n" + project.Text)
			for _, marker := range []string{"[[project:" + id, "](/project-id/" + id, "[[project:" + strings.ToLower(target.ResourceKey()), "[[project:" + strings.ToLower(target.ResourceName), "[[project:" + strings.ToLower(target.Slug), "](/projects/" + strings.ToLower(target.ResourceKey())} {
				if marker != "[[project:" && marker != "](/projects/" && strings.Contains(text, marker) {
					references = true
					break
				}
			}
		}
		if references {
			project.normalize()
			out = append(out, project)
		}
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
	for _, asset := range s.database.MediaAssets {
		if asset.SHA256 == hash {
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
				if image.Path == asset.Path {
					image.SHA256 = asset.SHA256
					image.ColorProfile = asset.ColorProfile
					image.ProcessingStatus = asset.ProcessingStatus
					image.Derivatives = append([]ImageDerivative(nil), asset.Derivatives...)
				}
			}
		}
		if err := s.saveLocked(); err != nil {
			return MediaAsset{}, err
		}
		return *asset, nil
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) BulkUpdateProjects(ids []int64, status, group string) ([]Project, error) {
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
	status = strings.TrimSpace(status)
	if status != "" && status != ProjectStatusDraft && status != ProjectStatusPublished && status != ProjectStatusUnlisted && status != ProjectStatusScheduled && status != ProjectStatusArchived {
		return nil, errors.New("invalid project status")
	}
	updated := make([]Project, 0, len(wanted))
	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		if _, ok := wanted[project.ID]; !ok {
			continue
		}
		s.appendProjectRevisionLocked(*project, "bulk edit")
		if status != "" {
			project.Status = status
		}
		if group != "" {
			project.Group = strings.TrimSpace(group)
		}
		project.UpdatedAt = time.Now().UTC()
		project.normalize()
		updated = append(updated, *project)
	}
	if err := s.saveLocked(); err != nil {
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
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return updated, nil
}

func normalizeExhibition(exhibition *Exhibition) {
	exhibition.Title = strings.TrimSpace(exhibition.Title)
	exhibition.Slug = strings.TrimSpace(exhibition.Slug)
	exhibition.Text = strings.TrimSpace(exhibition.Text)
	exhibition.Status = strings.TrimSpace(exhibition.Status)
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
	if exhibition.Status == "" {
		exhibition.Status = ProjectStatusDraft
	}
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
		ID: exhibition.ID, Title: exhibition.Title, Slug: exhibition.Slug, URLHistory: append([]string(nil), exhibition.SlugHistory...), Text: exhibition.Text, Status: exhibition.Status,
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
			if exhibition.Status != ProjectStatusPublished {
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
		if !includePrivate && exhibition.Status != ProjectStatusPublished {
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
				s.database.Exhibitions[index] = exhibition
				if err := s.saveLocked(); err != nil {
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
	s.database.Exhibitions = append(s.database.Exhibitions, exhibition)
	if err := s.saveLocked(); err != nil {
		return Exhibition{}, err
	}
	return exhibition, nil
}

func (s *Store) DeleteExhibition(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.Exhibitions {
		if s.database.Exhibitions[index].ID == id {
			s.database.Exhibitions = append(s.database.Exhibitions[:index], s.database.Exhibitions[index+1:]...)
			links := s.database.ExhibitionReviewLinks[:0]
			for _, link := range s.database.ExhibitionReviewLinks {
				if link.ExhibitionID != id {
					links = append(links, link)
				}
			}
			s.database.ExhibitionReviewLinks = links
			return s.saveLocked()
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
	if err := s.saveLocked(); err != nil {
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
		_ = s.saveLocked()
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
			return s.saveLocked()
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
	if err := s.saveLocked(); err != nil {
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
		_ = s.saveLocked()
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
			return s.saveLocked()
		}
	}
	return ErrNotFound
}
