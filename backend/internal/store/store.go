package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrUsernameTaken = errors.New("username taken")
	ErrSlugTaken     = errors.New("slug taken")
	ErrSetupClosed   = errors.New("initial setup is closed")
)

const (
	ProjectTypeArticle     = "Article"
	ProjectTypeDocument    = "Document"
	ProjectTypeCollection  = "Collection"
	ProjectTypeArtifact    = "Artifact"
	ProjectTypeApplication = "Application"
	ProjectStatusDraft     = "Draft"
	ProjectStatusPublished = "Published"
	ProjectStatusUnlisted  = "Unlisted"
	ProjectStatusScheduled = "Scheduled"
	ProjectStatusArchived  = "Archived"

	CollectionViewSlideshow    = "Slideshow"
	CollectionViewVertical     = "Vertical"
	CollectionViewGrid         = "Grid"
	CollectionViewContactSheet = "ContactSheet"
	CollectionViewInterspersed = "Interspersed"

	ReadingModePaged      = "Paged"
	ReadingModeContinuous = "Continuous"

	ArtifactLayoutSideBySide = "SideBySide"
	ArtifactLayoutStacked    = "Stacked"

	ArtifactSubtypeImage = "image"
	ArtifactSubtypeAudio = "audio"
	ArtifactSubtypeFile  = "file"

	ApplicationStatusOnline      = "online"
	ApplicationStatusStarting    = "starting"
	ApplicationStatusOffline     = "offline"
	ApplicationStatusUnavailable = "unavailable"
)

var (
	slugPattern       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	slugLetterPattern = regexp.MustCompile(`[a-z]`)
)

var reservedSlugs = map[string]struct{}{
	"new": {}, "edit": {}, "about": {}, "account": {}, "archive": {}, "projects": {}, "drafts": {}, "flowers": {}, "house": {}, "index": {}, "internal-topology": {}, "project-id": {},
	"login": {}, "register": {}, "reset-password": {}, "user": {}, "api": {}, "uploads": {},
}

type database struct {
	NextUserID                 int64                    `json:"next_user_id"`
	NextProjectID              int64                    `json:"next_project_id"`
	NextRevisionID             int64                    `json:"next_revision_id"`
	NextAboutRevisionID        int64                    `json:"next_about_revision_id"`
	NextMediaID                int64                    `json:"next_media_id"`
	NextExhibitionID           int64                    `json:"next_exhibition_id"`
	NextReviewLinkID           int64                    `json:"next_review_link_id"`
	NextAuditID                int64                    `json:"next_audit_id"`
	NextListeningPublicationID int64                    `json:"next_listening_publication_id"`
	NextMOTDID                 int64                    `json:"next_motd_id"`
	Users                      []User                   `json:"users"`
	Projects                   []Project                `json:"projects"`
	ProjectRevisions           []ProjectRevision        `json:"project_revisions,omitempty"`
	AboutRevisions             []AboutRevision          `json:"about_revisions,omitempty"`
	MediaAssets                []MediaAsset             `json:"media_assets,omitempty"`
	Exhibitions                []Exhibition             `json:"exhibitions,omitempty"`
	ReviewLinks                []ReviewLink             `json:"review_links,omitempty"`
	ExhibitionReviewLinks      []ExhibitionReviewLink   `json:"exhibition_review_links,omitempty"`
	AuditLog                   []AuditEntry             `json:"audit_log,omitempty"`
	SiteSettings               SiteSettings             `json:"site_settings,omitempty"`
	HouseNodeSettings          []HouseNodeSetting       `json:"house_node_settings,omitempty"`
	HouseEdgeSettings          []HouseEdgeSetting       `json:"house_edge_settings,omitempty"`
	HouseOrbitGlobals          HouseOrbitGlobalSettings `json:"house_orbit_globals,omitempty"`
	HouseOrbitSettings         []HouseOrbitSetting      `json:"house_orbit_settings,omitempty"`
	LastFMSettings             LastFMSettings           `json:"lastfm_settings,omitempty"`
	ListeningPublished         *ListeningPublication    `json:"listening_published,omitempty"`
	ListeningVisible           bool                     `json:"listening_visible,omitempty"`
	ListeningHistory           []ListeningPublication   `json:"listening_history,omitempty"`
	TransmissionMode           string                   `json:"transmission_mode,omitempty"`
	WeeklyShowcase             []ListeningTrack         `json:"weekly_showcase,omitempty"`
	WeeklyShowcaseFrom         time.Time                `json:"weekly_showcase_from,omitempty"`
	WeeklyShowcaseTo           time.Time                `json:"weekly_showcase_to,omitempty"`
	WeeklyShowcaseSavedAt      time.Time                `json:"weekly_showcase_saved_at,omitempty"`
	TransmissionMOTDs          []TransmissionMOTD       `json:"transmission_motds,omitempty"`
	ScrollLaboratory           ScrollLaboratorySettings `json:"scroll_laboratory,omitempty"`
	RevisionRetentionDays      int                      `json:"revision_retention_days,omitempty"`
	ContactSheetPresets        []ContactSheetPreset     `json:"contact_sheet_presets,omitempty"`
	LastRestoreRehearsal       RestoreRehearsal         `json:"last_restore_rehearsal,omitempty"`
	About                      AboutPage                `json:"about"`
}

type Store struct {
	mu       sync.RWMutex
	path     string
	sqlite   *sqliteState
	database database
}

func defaultDatabase() database {
	return database{
		NextUserID: 1, NextProjectID: 1, NextRevisionID: 1, NextAboutRevisionID: 1,
		NextMediaID: 1, NextExhibitionID: 1, NextReviewLinkID: 1, NextAuditID: 1, NextListeningPublicationID: 1, NextMOTDID: 1,
		TransmissionMode: "hidden", ScrollLaboratory: DefaultScrollLaboratorySettings(),
		About: AboutPage{
			Text:      "flowerpress is a quiet space for things observed, felt, and remembered.",
			DraftText: "flowerpress is a quiet space for things observed, felt, and remembered.",
		},
	}
}

// Open loads the application state from SQLite. A legacy JSON path is accepted so
// existing installations and older tests migrate without a separate command.
func Open(path string) (*Store, error) {
	path = filepath.Clean(path)
	legacyPath := ""
	if strings.EqualFold(filepath.Ext(path), ".json") {
		legacyPath = path
		path = strings.TrimSuffix(path, filepath.Ext(path)) + ".sqlite"
	} else if strings.EqualFold(filepath.Ext(path), ".sqlite") {
		legacyPath = filepath.Join(filepath.Dir(path), "database.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	db, err := openSQLiteState(path)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, sqlite: db, database: defaultDatabase()}
	contents, err := db.load()
	migratedLegacy := false
	if err != nil {
		_ = db.close()
		return nil, err
	}
	if len(contents) == 0 && legacyPath != "" {
		legacyContents, readErr := os.ReadFile(legacyPath)
		if readErr == nil && len(legacyContents) > 0 {
			contents = legacyContents
			migratedLegacy = true
		}
	}
	if len(contents) > 0 {
		if err := json.Unmarshal(contents, &s.database); err != nil {
			_ = db.close()
			return nil, fmt.Errorf("decode database state: %w", err)
		}
	}
	changed := s.repairAndNormalize()
	if len(contents) == 0 || changed {
		if err := s.saveLocked(); err != nil {
			_ = db.close()
			return nil, err
		}
	}
	if migratedLegacy {
		_ = os.Rename(legacyPath, legacyPath+".migrated")
	}
	return s, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sqlite.close()
}

func (s *Store) DatabasePath() string { return s.path }

func (s *Store) IntegrityCheck() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sqlite.quickCheck()
}

func (s *Store) Backup(destination string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sqlite.backup(destination)
}

func (s *Store) UserCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.database.Users)
}

func (s *Store) repairAndNormalize() bool {
	changed := false
	if s.database.RevisionRetentionDays < 0 || s.database.RevisionRetentionDays > maxRevisionRetentionDays {
		s.database.RevisionRetentionDays = 0
		changed = true
	}
	for i := range s.database.Users {
		u := &s.database.Users[i]
		if u.ID >= s.database.NextUserID {
			s.database.NextUserID = u.ID + 1
			changed = true
		}
		if u.SessionVersion < 1 {
			u.SessionVersion = 1
			changed = true
		}
	}
	usedRoutes := map[string]int64{}
	for i := range s.database.Projects {
		p := &s.database.Projects[i]
		for _, route := range append([]string{strings.TrimSpace(p.Slug)}, p.SlugHistory...) {
			if route != "" {
				if _, exists := usedRoutes[route]; !exists {
					usedRoutes[route] = p.ID
				}
			}
		}
	}
	for i := range s.database.Projects {
		p := &s.database.Projects[i]
		if p.ID >= s.database.NextProjectID {
			s.database.NextProjectID = p.ID + 1
			changed = true
		}
		if p.normalize() {
			changed = true
		}
		if p.Slug != "" && ValidateSlug(p.Slug) != nil {
			p.Slug = ""
			changed = true
		}
		base := strings.TrimSpace(p.ResourceName)
		if base == "" || ValidateSlug(base) != nil {
			base = defaultResourceBase(p.Title, p.ID)
		}
		resourceName := uniqueRouteName(base, p.ID, usedRoutes)
		if p.ResourceName != resourceName {
			p.ResourceName = resourceName
			changed = true
		}
		usedRoutes[resourceName] = p.ID
	}
	for _, revision := range s.database.ProjectRevisions {
		if revision.ID >= s.database.NextRevisionID {
			s.database.NextRevisionID = revision.ID + 1
			changed = true
		}
	}
	for _, revision := range s.database.AboutRevisions {
		if revision.ID >= s.database.NextAboutRevisionID {
			s.database.NextAboutRevisionID = revision.ID + 1
			changed = true
		}
	}
	for _, asset := range s.database.MediaAssets {
		if asset.ID >= s.database.NextMediaID {
			s.database.NextMediaID = asset.ID + 1
			changed = true
		}
	}
	for _, exhibition := range s.database.Exhibitions {
		if exhibition.ID >= s.database.NextExhibitionID {
			s.database.NextExhibitionID = exhibition.ID + 1
			changed = true
		}
	}
	for _, link := range s.database.ReviewLinks {
		if link.ID >= s.database.NextReviewLinkID {
			s.database.NextReviewLinkID = link.ID + 1
			changed = true
		}
	}
	for _, link := range s.database.ExhibitionReviewLinks {
		if link.ID >= s.database.NextReviewLinkID {
			s.database.NextReviewLinkID = link.ID + 1
			changed = true
		}
	}
	for _, entry := range s.database.AuditLog {
		if entry.ID >= s.database.NextAuditID {
			s.database.NextAuditID = entry.ID + 1
			changed = true
		}
	}
	for _, publication := range s.database.ListeningHistory {
		if publication.ID >= s.database.NextListeningPublicationID {
			s.database.NextListeningPublicationID = publication.ID + 1
			changed = true
		}
	}
	if s.database.ListeningPublished != nil && s.database.ListeningPublished.ID >= s.database.NextListeningPublicationID {
		s.database.NextListeningPublicationID = s.database.ListeningPublished.ID + 1
		changed = true
	}
	if s.database.NextUserID < 1 {
		s.database.NextUserID = 1
		changed = true
	}
	if s.database.NextProjectID < 1 {
		s.database.NextProjectID = 1
		changed = true
	}
	if s.database.NextRevisionID < 1 {
		s.database.NextRevisionID = 1
		changed = true
	}
	if s.database.NextAboutRevisionID < 1 {
		s.database.NextAboutRevisionID = 1
		changed = true
	}
	if s.database.NextMediaID < 1 {
		s.database.NextMediaID = 1
		changed = true
	}
	if s.database.NextExhibitionID < 1 {
		s.database.NextExhibitionID = 1
		changed = true
	}
	if s.database.NextReviewLinkID < 1 {
		s.database.NextReviewLinkID = 1
		changed = true
	}
	if s.database.NextAuditID < 1 {
		s.database.NextAuditID = 1
		changed = true
	}
	if s.database.NextListeningPublicationID < 1 {
		s.database.NextListeningPublicationID = 1
		changed = true
	}
	if len(s.database.ListeningHistory) > maxListeningHistory {
		s.database.ListeningHistory = append([]ListeningPublication(nil), s.database.ListeningHistory[:maxListeningHistory]...)
		changed = true
	}
	if s.database.ListeningPublished == nil && s.database.ListeningVisible {
		s.database.ListeningVisible = false
		changed = true
	}
	if s.ensureMediaAssetsLocked() {
		changed = true
	}
	if s.pruneExpiredRevisionsLocked(time.Now().UTC()) {
		changed = true
	}
	return changed
}

func (s *Store) saveLocked() error {
	contents, err := json.Marshal(s.database)
	if err != nil {
		return fmt.Errorf("encode database state: %w", err)
	}
	if err := s.sqlite.save(contents); err != nil {
		return fmt.Errorf("persist database state: %w", err)
	}
	return nil
}

func publicUploadURL(relative string) string {
	relative = filepath.ToSlash(strings.TrimSpace(relative))
	relative = strings.TrimPrefix(relative, "/")
	if relative == "" {
		return ""
	}
	return "/uploads/" + relative
}
