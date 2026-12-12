package store

import (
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
	ErrNotFound                   = errors.New("not found")
	ErrUsernameTaken              = errors.New("username taken")
	ErrSlugTaken                  = errors.New("slug taken")
	ErrSetupClosed                = errors.New("initial setup is closed")
	ErrManagedRelationship        = errors.New("relationship is managed by a domain projection")
	ErrRelationshipExists         = errors.New("relationship already exists")
	ErrCanonicalMigrationRequired = errors.New("older Flowerpress database detected; run `neworigami migrate` before starting this version")
)

const (
	ProjectTypeArticle      = "Article"
	ProjectTypeDocument     = "Document"
	ProjectTypePhotographic = "Photographic"
	ProjectTypeArtifact     = "Artifact"
	ProjectTypeApplication  = "Application"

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
	"new": {}, "edit": {}, "about": {}, "account": {}, "archive": {}, "projects": {}, "drafts": {}, "flowers": {}, "house": {}, "index": {},
	"login": {}, "register": {}, "reset-password": {}, "user": {}, "api": {}, "uploads": {},
}

type database struct {
	NextUserID                 int64                    `json:"next_user_id"`
	NextProjectID              int64                    `json:"next_project_id"`
	NextRevisionID             int64                    `json:"next_revision_id"`
	NextAboutRevisionID        int64                    `json:"next_about_revision_id"`
	NextMediaID                int64                    `json:"next_media_id"`
	NextExhibitionID           int64                    `json:"next_exhibition_id"`
	NextPhotographID           int64                    `json:"next_photograph_id"`
	NextCollectionID           int64                    `json:"next_collection_id"`
	NextRelationshipID         int64                    `json:"next_relationship_id"`
	NextMembershipID           int64                    `json:"next_membership_id"`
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
	Photographs                []Photograph             `json:"photographs,omitempty"`
	Collections                []Collection             `json:"collections,omitempty"`
	Resources                  []Resource               `json:"resources,omitempty"`
	ResourceRelationships      []ResourceRelationship   `json:"resource_relationships,omitempty"`
	ResourceMemberships        []ResourceMembership     `json:"resource_memberships,omitempty"`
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
		NextMediaID: 1, NextExhibitionID: 1, NextPhotographID: 1, NextCollectionID: 1, NextRelationshipID: 1, NextMembershipID: 1, NextReviewLinkID: 1, NextAuditID: 1, NextListeningPublicationID: 1, NextMOTDID: 1,
		TransmissionMode: "hidden", ScrollLaboratory: DefaultScrollLaboratorySettings(),
		About: AboutPage{
			Text:            "flowerpress is a quiet space for things observed, felt, and remembered.",
			Visibility:      VisibilityPublic,
			DraftText:       "flowerpress is a quiet space for things observed, felt, and remembered.",
			DraftVisibility: VisibilityPublic,
		},
	}
}

// Open loads only the current canonical Flowerpress store. Compatibility migration
// is deliberately not part of server startup: older databases must be upgraded
// explicitly with `neworigami migrate` before the application can run.
func Open(path string) (*Store, error) {
	path = filepath.Clean(path)
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return nil, ErrCanonicalMigrationRequired
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	db, err := openSQLiteConnection(path)
	if err != nil {
		return nil, err
	}
	closeWith := func(err error) (*Store, error) {
		_ = db.close()
		return nil, err
	}

	format, hasFormat, err := db.storageFormat()
	if err != nil {
		return closeWith(fmt.Errorf("inspect database storage format: %w", err))
	}
	if !hasFormat {
		hasData, inspectErr := db.hasUserDataTables()
		if inspectErr != nil {
			return closeWith(fmt.Errorf("inspect database tables: %w", inspectErr))
		}
		if hasData {
			return closeWith(ErrCanonicalMigrationRequired)
		}
		if err := db.ensureRelationalSchema(); err != nil {
			return closeWith(fmt.Errorf("initialize canonical database schema: %w", err))
		}
		s := &Store{path: path, sqlite: db, database: defaultDatabase()}
		if err := s.rebuildDatabaseLocked(); err != nil {
			return closeWith(err)
		}
		return s, nil
	}
	if format != canonicalStorageName {
		return closeWith(fmt.Errorf("%w (storage format %q)", ErrCanonicalMigrationRequired, format))
	}
	if err := db.ensureRelationalSchema(); err != nil {
		return closeWith(fmt.Errorf("verify canonical database schema: %w", err))
	}
	rows, err := db.queryTextRows(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, DatabaseSchemaVersion)
	if err != nil || len(rows) != 1 || sqliteInt64(rows[0][0]) != 1 {
		if err != nil {
			return closeWith(fmt.Errorf("verify canonical schema version: %w", err))
		}
		return closeWith(fmt.Errorf("canonical database is missing schema version %d", DatabaseSchemaVersion))
	}
	if err := db.validateCanonicalPayloads(); err != nil {
		return closeWith(fmt.Errorf("canonical database payload validation failed: %w", err))
	}
	loaded, err := db.loadDatabase()
	if err != nil {
		return closeWith(fmt.Errorf("load canonical database: %w", err))
	}
	if err := validateCanonicalDatabase(loaded); err != nil {
		return closeWith(fmt.Errorf("canonical database validation failed: %w", err))
	}
	return &Store{path: path, sqlite: db, database: loaded}, nil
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(destination) == "" {
		return errors.New("backup destination is required")
	}
	if err := s.sqlite.quickCheck(); err != nil {
		return fmt.Errorf("verify database before backup: %w", err)
	}
	if busy, _, _, err := s.sqlite.checkpoint("PASSIVE"); err != nil {
		return fmt.Errorf("checkpoint database before backup: %w", err)
	} else if busy != 0 {
		return errors.New("database is busy; backup checkpoint could not complete")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".flowerpress-sqlite-backup-*.tmp")
	if err != nil {
		return fmt.Errorf("create backup staging file: %w", err)
	}
	temporaryPath := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return err
	}
	defer os.Remove(temporaryPath)
	if err := s.sqlite.backup(temporaryPath); err != nil {
		return err
	}
	if err := verifySQLiteFile(temporaryPath); err != nil {
		return fmt.Errorf("verify sqlite backup: %w", err)
	}
	if err := os.Chmod(temporaryPath, 0o600); err != nil {
		return fmt.Errorf("secure sqlite backup: %w", err)
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		return fmt.Errorf("publish sqlite backup: %w", err)
	}
	return nil
}

func (s *Store) UserCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.database.Users)
}

func resetDatabaseCounters(db *database) {
	if db == nil {
		return
	}
	db.NextUserID = 1
	db.NextProjectID = 1
	db.NextRevisionID = 1
	db.NextAboutRevisionID = 1
	db.NextMediaID = 1
	db.NextExhibitionID = 1
	db.NextPhotographID = 1
	db.NextCollectionID = 1
	db.NextRelationshipID = 1
	db.NextMembershipID = 1
	db.NextReviewLinkID = 1
	db.NextAuditID = 1
	db.NextListeningPublicationID = 1
	db.NextMOTDID = 1
	for _, user := range db.Users {
		if user.ID >= db.NextUserID {
			db.NextUserID = user.ID + 1
		}
	}
	for _, project := range db.Projects {
		if project.ID >= db.NextProjectID {
			db.NextProjectID = project.ID + 1
		}
	}
	for _, revision := range db.ProjectRevisions {
		if revision.ID >= db.NextRevisionID {
			db.NextRevisionID = revision.ID + 1
		}
	}
	for _, revision := range db.AboutRevisions {
		if revision.ID >= db.NextAboutRevisionID {
			db.NextAboutRevisionID = revision.ID + 1
		}
	}
	for _, asset := range db.MediaAssets {
		if asset.ID >= db.NextMediaID {
			db.NextMediaID = asset.ID + 1
		}
	}
	for _, exhibition := range db.Exhibitions {
		if exhibition.ID >= db.NextExhibitionID {
			db.NextExhibitionID = exhibition.ID + 1
		}
	}
	for _, photograph := range db.Photographs {
		if photograph.ID >= db.NextPhotographID {
			db.NextPhotographID = photograph.ID + 1
		}
	}
	for _, collection := range db.Collections {
		if collection.ID >= db.NextCollectionID {
			db.NextCollectionID = collection.ID + 1
		}
	}
	for _, rel := range db.ResourceRelationships {
		if rel.ID >= db.NextRelationshipID {
			db.NextRelationshipID = rel.ID + 1
		}
	}
	for _, membership := range db.ResourceMemberships {
		if membership.ID >= db.NextMembershipID {
			db.NextMembershipID = membership.ID + 1
		}
	}
	for _, link := range db.ReviewLinks {
		if link.ID >= db.NextReviewLinkID {
			db.NextReviewLinkID = link.ID + 1
		}
	}
	for _, link := range db.ExhibitionReviewLinks {
		if link.ID >= db.NextReviewLinkID {
			db.NextReviewLinkID = link.ID + 1
		}
	}
	if db.ListeningPublished != nil && db.ListeningPublished.ID >= db.NextListeningPublicationID {
		db.NextListeningPublicationID = db.ListeningPublished.ID + 1
	}
	for _, publication := range db.ListeningHistory {
		if publication.ID >= db.NextListeningPublicationID {
			db.NextListeningPublicationID = publication.ID + 1
		}
	}
	for _, motd := range db.TransmissionMOTDs {
		if motd.ID >= db.NextMOTDID {
			db.NextMOTDID = motd.ID + 1
		}
	}
	for _, entry := range db.AuditLog {
		if entry.ID >= db.NextAuditID {
			db.NextAuditID = entry.ID + 1
		}
	}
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
	for index := range s.database.Exhibitions {
		exhibition := &s.database.Exhibitions[index]
		if exhibition.ID >= s.database.NextExhibitionID {
			s.database.NextExhibitionID = exhibition.ID + 1
			changed = true
		}
		hadPublication := publicationStatePresent(exhibition.Publication)
		normalizeExhibition(exhibition)
		if !hadPublication {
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
	if s.ensureOntologyLocked() {
		changed = true
	}
	if s.pruneExpiredRevisionsLocked(time.Now().UTC()) {
		changed = true
	}
	return changed
}

// rebuildDatabaseLocked rewrites the complete relational representation. It is
// deliberately reserved for migration/repair and archive restore boundaries;
// ordinary runtime mutations must use the incremental persistence helpers.
func (s *Store) rebuildDatabaseLocked() error {
	if err := s.sqlite.saveDatabase(s.database); err != nil {
		return fmt.Errorf("persist relational database state: %w", err)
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
