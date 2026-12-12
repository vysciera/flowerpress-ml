package store

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	DatabaseSchemaVersion = 8
	canonicalStorageName  = "canonical-v8"
	legacyCanonicalV7Name = "canonical-v7"
)

func (s *sqliteState) ensureRelationalSchema() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS store_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			recovery_key_hash TEXT NOT NULL DEFAULT '',
			session_version INTEGER NOT NULL DEFAULT 1,
			avatar_path TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS resources (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			source_type TEXT NOT NULL,
			source_id INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(source_type, source_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_resources_kind ON resources(kind)`,
		`CREATE TABLE IF NOT EXISTS resource_publication (
			resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,
			lifecycle TEXT NOT NULL,
			visibility TEXT NOT NULL,
			availability TEXT NOT NULL DEFAULT '',
			publish_at TEXT,
			unpublish_at TEXT,
			published_at TEXT,
			archived_at TEXT,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_resource_publication_state ON resource_publication(lifecycle, visibility)`,
		`CREATE INDEX IF NOT EXISTS idx_resource_publication_publish_at ON resource_publication(publish_at)`,
		`CREATE TABLE IF NOT EXISTS media_assets (
			id INTEGER PRIMARY KEY,
			path TEXT NOT NULL,
			original_name TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			alt_text TEXT NOT NULL DEFAULT '',
			width INTEGER NOT NULL DEFAULT 0,
			height INTEGER NOT NULL DEFAULT 0,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			processing_status TEXT NOT NULL DEFAULT '',
			sha256 TEXT NOT NULL DEFAULT '',
			color_profile TEXT NOT NULL DEFAULT '',
			animated INTEGER NOT NULL DEFAULT 0,
			frame_count INTEGER NOT NULL DEFAULT 0,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			poster_path TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_media_assets_path ON media_assets(path)`,
		`CREATE INDEX IF NOT EXISTS idx_media_assets_sha256 ON media_assets(sha256)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY,
			resource_id TEXT NOT NULL UNIQUE REFERENCES resources(id) ON DELETE CASCADE,
			resource_name TEXT NOT NULL DEFAULT '',
			slug TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			project_type TEXT NOT NULL,
			presentation_profile TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_slug ON projects(slug)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_type ON projects(project_type)`,
		`CREATE TABLE IF NOT EXISTS media_placements (
			container_resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			placement_id TEXT NOT NULL,
			media_id INTEGER NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT,
			role TEXT NOT NULL DEFAULT 'project_image',
			position INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			date_value TEXT NOT NULL DEFAULT '',
			alt_text TEXT NOT NULL DEFAULT '',
			focal_x REAL NOT NULL DEFAULT 50,
			focal_y REAL NOT NULL DEFAULT 50,
			article_layout TEXT NOT NULL DEFAULT 'center',
			captured_at TEXT NOT NULL DEFAULT '',
			camera TEXT NOT NULL DEFAULT '',
			lens TEXT NOT NULL DEFAULT '',
			exposure TEXT NOT NULL DEFAULT '',
			iso TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(container_resource_id, placement_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_media_placements_media ON media_placements(media_id)`,
		`CREATE INDEX IF NOT EXISTS idx_media_placements_container ON media_placements(container_resource_id, role, position)`,
		`CREATE TABLE IF NOT EXISTS exhibitions (
			id INTEGER PRIMARY KEY,
			resource_id TEXT NOT NULL UNIQUE REFERENCES resources(id) ON DELETE CASCADE,
			slug TEXT NOT NULL,
			title TEXT NOT NULL,
			starts_at TEXT,
			ends_at TEXT,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_exhibitions_slug ON exhibitions(slug)`,
		`CREATE TABLE IF NOT EXISTS photographs (
			id INTEGER PRIMARY KEY,
			resource_id TEXT NOT NULL UNIQUE REFERENCES resources(id) ON DELETE CASCADE,
			media_id INTEGER NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT,
			slug TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			caption TEXT NOT NULL DEFAULT '',
			date_value TEXT NOT NULL DEFAULT '',
			alt_text TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_photographs_media ON photographs(media_id)`,
		`CREATE TABLE IF NOT EXISTS collections (
			id INTEGER PRIMARY KEY,
			resource_id TEXT NOT NULL UNIQUE REFERENCES resources(id) ON DELETE CASCADE,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			purpose TEXT NOT NULL DEFAULT '',
			archived_at TEXT,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_collections_archived ON collections(archived_at)`,
		`CREATE TABLE IF NOT EXISTS resource_relationships (
			id INTEGER PRIMARY KEY,
			source_resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			target_resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			relationship_type TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT '',
			position INTEGER NOT NULL DEFAULT 0,
			metadata_json TEXT NOT NULL DEFAULT '{}',
			managed_by TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_relationship_source ON resource_relationships(source_resource_id, relationship_type)`,
		`CREATE INDEX IF NOT EXISTS idx_relationship_target ON resource_relationships(target_resource_id, relationship_type)`,
		`CREATE TABLE IF NOT EXISTS resource_memberships (
			id INTEGER PRIMARY KEY,
			container_resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			member_resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
			role TEXT NOT NULL,
			position INTEGER NOT NULL DEFAULT 0,
			metadata_json TEXT NOT NULL DEFAULT '{}',
			managed_by TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_membership_container ON resource_memberships(container_resource_id, role, position)`,
		`CREATE INDEX IF NOT EXISTS idx_membership_member ON resource_memberships(member_resource_id, role)`,
		`CREATE TABLE IF NOT EXISTS project_revisions (
			id INTEGER PRIMARY KEY,
			project_id INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_revisions_project ON project_revisions(project_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS about_revisions (
			id INTEGER PRIMARY KEY,
			created_at TEXT NOT NULL,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS review_links (
			id INTEGER PRIMARY KEY,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			label TEXT NOT NULL DEFAULT '',
			token_hash TEXT NOT NULL,
			expires_at TEXT,
			revoked_at TEXT,
			created_at TEXT NOT NULL,
			last_used TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_review_links_project ON review_links(project_id)`,
		`CREATE TABLE IF NOT EXISTS exhibition_review_links (
			id INTEGER PRIMARY KEY,
			exhibition_id INTEGER NOT NULL REFERENCES exhibitions(id) ON DELETE CASCADE,
			label TEXT NOT NULL DEFAULT '',
			token_hash TEXT NOT NULL,
			expires_at TEXT,
			revoked_at TEXT,
			created_at TEXT NOT NULL,
			last_used TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_exhibition_review_links_exhibition ON exhibition_review_links(exhibition_id)`,
		`CREATE TABLE IF NOT EXISTS audit_log (
			id INTEGER PRIMARY KEY,
			actor TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			entity TEXT NOT NULL DEFAULT '',
			entity_id TEXT NOT NULL DEFAULT '',
			details_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			row_order INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_log_created ON audit_log(created_at)`,
		`CREATE TABLE IF NOT EXISTS house_node_settings (
			node_id TEXT PRIMARY KEY,
			updated_at TEXT,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS house_edge_settings (
			edge_id TEXT PRIMARY KEY,
			updated_at TEXT,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS house_orbit_settings (
			node_id TEXT PRIMARY KEY,
			updated_at TEXT,
			row_order INTEGER NOT NULL,
			payload_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS listening_publications (
			scope TEXT NOT NULL,
			position INTEGER NOT NULL,
			publication_id INTEGER NOT NULL,
			published_at TEXT,
			payload_json TEXT NOT NULL,
			PRIMARY KEY(scope, position)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_listening_publication_id ON listening_publications(publication_id)`,
		`CREATE TABLE IF NOT EXISTS weekly_showcase_tracks (
			position INTEGER PRIMARY KEY,
			payload_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS transmission_motds (
			id INTEGER PRIMARY KEY,
			text TEXT NOT NULL,
			enabled INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			row_order INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS contact_sheet_presets (
			name TEXT PRIMARY KEY,
			saved_at TEXT NOT NULL,
			position INTEGER NOT NULL,
			options_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			name TEXT PRIMARY KEY,
			payload_json TEXT NOT NULL
		)`,
	}
	for _, statement := range statements {
		if err := s.exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteState) tableExists(name string) (bool, error) {
	rows, err := s.queryTextRows(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name)
	if err != nil {
		return false, err
	}
	return len(rows) == 1 && len(rows[0]) == 1 && sqliteInt64(rows[0][0]) > 0, nil
}

func (s *sqliteState) storageFormat() (string, bool, error) {
	exists, err := s.tableExists("store_meta")
	if err != nil || !exists {
		return "", false, err
	}
	rows, err := s.queryTextRows(`SELECT value FROM store_meta WHERE key = 'storage_format'`)
	if err != nil {
		return "", false, err
	}
	if len(rows) != 1 || len(rows[0]) != 1 {
		return "", false, nil
	}
	return strings.TrimSpace(sqliteString(rows[0][0])), true, nil
}

func (s *sqliteState) hasUserDataTables() (bool, error) {
	rows, err := s.queryTextRows(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		name := sqliteString(row[0])
		if name != "schema_migrations" {
			return true, nil
		}
	}
	return false, nil
}

func jsonString(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func jsonMapString(value map[string]string) string {
	if value == nil {
		return "{}"
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func jsonMapAny(value map[string]any) string {
	if value == nil {
		return "{}"
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func nullableSQLiteTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func (s *sqliteState) saveDatabase(db database) (err error) {
	s.fullSaveCount++
	if err = s.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = s.exec("ROLLBACK")
		}
	}()

	deleteOrder := []string{
		"media_placements", "resource_memberships", "resource_relationships", "resource_publication", "review_links", "exhibition_review_links",
		"project_revisions", "about_revisions", "house_node_settings", "house_edge_settings", "house_orbit_settings",
		"listening_publications", "weekly_showcase_tracks", "transmission_motds", "contact_sheet_presets",
		"photographs", "collections", "exhibitions", "projects", "media_assets", "resources", "users", "audit_log", "settings", "store_meta",
	}
	for _, table := range deleteOrder {
		if err = s.exec("DELETE FROM " + table); err != nil {
			return err
		}
	}

	for _, user := range db.Users {
		if err = s.execArgs(`INSERT INTO users(id, username, password_hash, recovery_key_hash, session_version, avatar_path, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			user.ID, user.Username, user.PasswordHash, user.RecoveryKeyHash, user.SessionVersion, user.AvatarPath, user.CreatedAt, user.UpdatedAt); err != nil {
			return err
		}
	}
	for index, asset := range db.MediaAssets {
		if err = s.upsertMediaAssetRow(asset, index); err != nil {
			return fmt.Errorf("persist media asset %d: %w", asset.ID, err)
		}
	}
	for _, resource := range db.Resources {
		if err = s.execArgs(`INSERT INTO resources(id, kind, source_type, source_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			resource.ID, resource.Kind, resource.SourceType, resource.SourceID, resource.CreatedAt, resource.UpdatedAt); err != nil {
			return err
		}
	}
	for _, project := range db.Projects {
		if strings.TrimSpace(project.ResourceID) == "" {
			continue
		}
		state := normalizePublicationState(project.Publication)
		if err = s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			project.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, project.UpdatedAt); err != nil {
			return err
		}
	}
	for _, exhibition := range db.Exhibitions {
		if strings.TrimSpace(exhibition.ResourceID) == "" {
			continue
		}
		state := normalizePublicationState(exhibition.Publication)
		if err = s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			exhibition.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, exhibition.UpdatedAt); err != nil {
			return err
		}
	}
	for index, project := range db.Projects {
		payload, marshalErr := jsonString(project)
		if marshalErr != nil {
			return fmt.Errorf("encode project %d: %w", project.ID, marshalErr)
		}
		if err = s.execArgs(`INSERT INTO projects(id, resource_id, resource_name, slug, title, project_type, presentation_profile, sort_order, created_at, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			project.ID, project.ResourceID, project.ResourceName, project.Slug, project.Title, project.Type, project.PresentationProfile, project.SortOrder, project.CreatedAt, project.UpdatedAt, index, payload); err != nil {
			return err
		}
	}
	for _, project := range db.Projects {
		if err = s.syncProjectMediaPlacements(db, project); err != nil {
			return err
		}
	}
	for index, exhibition := range db.Exhibitions {
		payload, marshalErr := jsonString(exhibition)
		if marshalErr != nil {
			return fmt.Errorf("encode exhibition %d: %w", exhibition.ID, marshalErr)
		}
		if err = s.execArgs(`INSERT INTO exhibitions(id, resource_id, slug, title, starts_at, ends_at, created_at, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			exhibition.ID, exhibition.ResourceID, exhibition.Slug, exhibition.Title, nullableSQLiteTime(exhibition.StartsAt), nullableSQLiteTime(exhibition.EndsAt), exhibition.CreatedAt, exhibition.UpdatedAt, index, payload); err != nil {
			return err
		}
	}
	for index, photograph := range db.Photographs {
		if err = s.execArgs(`INSERT INTO photographs(id, resource_id, media_id, slug, title, caption, date_value, alt_text, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			photograph.ID, photograph.ResourceID, photograph.MediaID, photograph.Slug, photograph.Title, photograph.Caption, photograph.Date, photograph.AltText, photograph.CreatedAt, photograph.UpdatedAt, index); err != nil {
			return err
		}
	}
	for index, collection := range db.Collections {
		if err = s.execArgs(`INSERT INTO collections(id, resource_id, title, description, purpose, archived_at, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			collection.ID, collection.ResourceID, collection.Title, collection.Description, collection.Purpose, collection.ArchivedAt, collection.CreatedAt, collection.UpdatedAt, index); err != nil {
			return err
		}
	}
	for _, relationship := range db.ResourceRelationships {
		if err = s.execArgs(`INSERT INTO resource_relationships(id, source_resource_id, target_resource_id, relationship_type, role, position, metadata_json, managed_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			relationship.ID, relationship.SourceResourceID, relationship.TargetResourceID, relationship.Type, relationship.Role, relationship.Position, jsonMapString(relationship.Metadata), relationship.ManagedBy, relationship.CreatedAt, relationship.UpdatedAt); err != nil {
			return err
		}
	}
	for _, membership := range db.ResourceMemberships {
		if err = s.execArgs(`INSERT INTO resource_memberships(id, container_resource_id, member_resource_id, role, position, metadata_json, managed_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			membership.ID, membership.ContainerResourceID, membership.MemberResourceID, membership.Role, membership.Position, jsonMapString(membership.Metadata), membership.ManagedBy, membership.CreatedAt, membership.UpdatedAt); err != nil {
			return err
		}
	}
	for index, revision := range db.ProjectRevisions {
		payload, marshalErr := jsonString(revision)
		if marshalErr != nil {
			return fmt.Errorf("encode project revision %d: %w", revision.ID, marshalErr)
		}
		if err = s.execArgs(`INSERT INTO project_revisions(id, project_id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?)`, revision.ID, revision.ProjectID, revision.CreatedAt, index, payload); err != nil {
			return err
		}
	}
	for index, revision := range db.AboutRevisions {
		payload, marshalErr := jsonString(revision)
		if marshalErr != nil {
			return fmt.Errorf("encode about revision %d: %w", revision.ID, marshalErr)
		}
		if err = s.execArgs(`INSERT INTO about_revisions(id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, revision.ID, revision.CreatedAt, index, payload); err != nil {
			return err
		}
	}
	for _, link := range db.ReviewLinks {
		if err = s.execArgs(`INSERT INTO review_links(id, project_id, label, token_hash, expires_at, revoked_at, created_at, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			link.ID, link.ProjectID, link.Label, link.TokenHash, nullableSQLiteTime(link.ExpiresAt), nullableSQLiteTime(link.RevokedAt), link.CreatedAt, nullableSQLiteTime(link.LastUsed)); err != nil {
			return err
		}
	}
	for _, link := range db.ExhibitionReviewLinks {
		if err = s.execArgs(`INSERT INTO exhibition_review_links(id, exhibition_id, label, token_hash, expires_at, revoked_at, created_at, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			link.ID, link.ExhibitionID, link.Label, link.TokenHash, nullableSQLiteTime(link.ExpiresAt), nullableSQLiteTime(link.RevokedAt), link.CreatedAt, nullableSQLiteTime(link.LastUsed)); err != nil {
			return err
		}
	}
	for index, entry := range db.AuditLog {
		if err = s.execArgs(`INSERT INTO audit_log(id, actor, action, entity, entity_id, details_json, created_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			entry.ID, entry.Actor, entry.Action, entry.Entity, entry.EntityID, jsonMapAny(entry.Details), entry.CreatedAt, index); err != nil {
			return err
		}
	}
	for index, setting := range db.HouseNodeSettings {
		payload, marshalErr := jsonString(setting)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO house_node_settings(node_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.NodeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
			return err
		}
	}
	for index, setting := range db.HouseEdgeSettings {
		payload, marshalErr := jsonString(setting)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO house_edge_settings(edge_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.EdgeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
			return err
		}
	}
	for index, setting := range db.HouseOrbitSettings {
		payload, marshalErr := jsonString(setting)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO house_orbit_settings(node_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.NodeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
			return err
		}
	}
	if db.ListeningPublished != nil {
		payload, marshalErr := jsonString(db.ListeningPublished)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO listening_publications(scope, position, publication_id, published_at, payload_json) VALUES ('current', 0, ?, ?, ?)`, db.ListeningPublished.ID, nullableSQLiteTime(db.ListeningPublished.PublishedAt), payload); err != nil {
			return err
		}
	}
	for index, publication := range db.ListeningHistory {
		payload, marshalErr := jsonString(publication)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO listening_publications(scope, position, publication_id, published_at, payload_json) VALUES ('history', ?, ?, ?, ?)`, index, publication.ID, nullableSQLiteTime(publication.PublishedAt), payload); err != nil {
			return err
		}
	}
	for index, track := range db.WeeklyShowcase {
		payload, marshalErr := jsonString(track)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO weekly_showcase_tracks(position, payload_json) VALUES (?, ?)`, index, payload); err != nil {
			return err
		}
	}
	for index, motd := range db.TransmissionMOTDs {
		if err = s.execArgs(`INSERT INTO transmission_motds(id, text, enabled, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?)`, motd.ID, motd.Text, motd.Enabled, motd.CreatedAt, motd.UpdatedAt, index); err != nil {
			return err
		}
	}
	for index, preset := range db.ContactSheetPresets {
		if err = s.execArgs(`INSERT INTO contact_sheet_presets(name, saved_at, position, options_json) VALUES (?, ?, ?, ?)`, preset.Name, preset.SavedAt, index, string(preset.Options)); err != nil {
			return err
		}
	}

	settings := map[string]any{
		"site_settings":          db.SiteSettings,
		"house_orbit_globals":    db.HouseOrbitGlobals,
		"lastfm_settings":        db.LastFMSettings,
		"scroll_laboratory":      db.ScrollLaboratory,
		"last_restore_rehearsal": db.LastRestoreRehearsal,
		"about":                  db.About,
	}
	for name, value := range settings {
		payload, marshalErr := jsonString(value)
		if marshalErr != nil {
			return marshalErr
		}
		if err = s.execArgs(`INSERT INTO settings(name, payload_json) VALUES (?, ?)`, name, payload); err != nil {
			return err
		}
	}

	meta := map[string]string{
		"storage_format":                canonicalStorageName,
		"next_user_id":                  strconv.FormatInt(db.NextUserID, 10),
		"next_project_id":               strconv.FormatInt(db.NextProjectID, 10),
		"next_revision_id":              strconv.FormatInt(db.NextRevisionID, 10),
		"next_about_revision_id":        strconv.FormatInt(db.NextAboutRevisionID, 10),
		"next_media_id":                 strconv.FormatInt(db.NextMediaID, 10),
		"next_exhibition_id":            strconv.FormatInt(db.NextExhibitionID, 10),
		"next_photograph_id":            strconv.FormatInt(db.NextPhotographID, 10),
		"next_collection_id":            strconv.FormatInt(db.NextCollectionID, 10),
		"next_relationship_id":          strconv.FormatInt(db.NextRelationshipID, 10),
		"next_membership_id":            strconv.FormatInt(db.NextMembershipID, 10),
		"next_review_link_id":           strconv.FormatInt(db.NextReviewLinkID, 10),
		"next_audit_id":                 strconv.FormatInt(db.NextAuditID, 10),
		"next_listening_publication_id": strconv.FormatInt(db.NextListeningPublicationID, 10),
		"next_motd_id":                  strconv.FormatInt(db.NextMOTDID, 10),
		"listening_visible":             strconv.FormatBool(db.ListeningVisible),
		"transmission_mode":             db.TransmissionMode,
		"weekly_showcase_from":          sqliteTime(db.WeeklyShowcaseFrom),
		"weekly_showcase_to":            sqliteTime(db.WeeklyShowcaseTo),
		"weekly_showcase_saved_at":      sqliteTime(db.WeeklyShowcaseSavedAt),
		"revision_retention_days":       strconv.Itoa(db.RevisionRetentionDays),
	}
	for key, value := range meta {
		if err = s.execArgs(`INSERT INTO store_meta(key, value) VALUES (?, ?)`, key, value); err != nil {
			return err
		}
	}
	if err = s.execArgs(`INSERT OR IGNORE INTO schema_migrations(version) VALUES (?)`, DatabaseSchemaVersion); err != nil {
		return err
	}
	if err = s.exec("COMMIT"); err != nil {
		return err
	}
	return nil
}

func (s *sqliteState) loadDatabase() (database, error) {
	db := defaultDatabase()
	metaRows, err := s.queryTextRows(`SELECT key, value FROM store_meta`)
	if err != nil {
		return database{}, err
	}
	meta := make(map[string]string, len(metaRows))
	for _, row := range metaRows {
		if len(row) >= 2 {
			meta[sqliteString(row[0])] = sqliteString(row[1])
		}
	}
	metaInt64 := func(key string, fallback int64) int64 {
		value, ok := meta[key]
		if !ok {
			return fallback
		}
		parsed, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr != nil {
			return fallback
		}
		return parsed
	}
	db.NextUserID = metaInt64("next_user_id", db.NextUserID)
	db.NextProjectID = metaInt64("next_project_id", db.NextProjectID)
	db.NextRevisionID = metaInt64("next_revision_id", db.NextRevisionID)
	db.NextAboutRevisionID = metaInt64("next_about_revision_id", db.NextAboutRevisionID)
	db.NextMediaID = metaInt64("next_media_id", db.NextMediaID)
	db.NextExhibitionID = metaInt64("next_exhibition_id", db.NextExhibitionID)
	db.NextPhotographID = metaInt64("next_photograph_id", db.NextPhotographID)
	db.NextCollectionID = metaInt64("next_collection_id", db.NextCollectionID)
	db.NextRelationshipID = metaInt64("next_relationship_id", db.NextRelationshipID)
	db.NextMembershipID = metaInt64("next_membership_id", db.NextMembershipID)
	db.NextReviewLinkID = metaInt64("next_review_link_id", db.NextReviewLinkID)
	db.NextAuditID = metaInt64("next_audit_id", db.NextAuditID)
	db.NextListeningPublicationID = metaInt64("next_listening_publication_id", db.NextListeningPublicationID)
	db.NextMOTDID = metaInt64("next_motd_id", db.NextMOTDID)
	db.ListeningVisible, _ = strconv.ParseBool(meta["listening_visible"])
	if value := strings.TrimSpace(meta["transmission_mode"]); value != "" {
		db.TransmissionMode = value
	}
	db.WeeklyShowcaseFrom = parseMetaTime(meta["weekly_showcase_from"])
	db.WeeklyShowcaseTo = parseMetaTime(meta["weekly_showcase_to"])
	db.WeeklyShowcaseSavedAt = parseMetaTime(meta["weekly_showcase_saved_at"])
	if value, parseErr := strconv.Atoi(meta["revision_retention_days"]); parseErr == nil {
		db.RevisionRetentionDays = value
	}

	rows, err := s.queryTextRows(`SELECT id, username, password_hash, recovery_key_hash, session_version, avatar_path, created_at, updated_at FROM users ORDER BY id`)
	if err != nil {
		return database{}, err
	}
	db.Users = make([]User, 0, len(rows))
	for _, row := range rows {
		db.Users = append(db.Users, User{ID: sqliteInt64(row[0]), Username: sqliteString(row[1]), PasswordHash: sqliteString(row[2]), RecoveryKeyHash: sqliteString(row[3]), SessionVersion: sqliteInt64(row[4]), AvatarPath: sqliteString(row[5]), CreatedAt: parseSQLiteTime(row[6]), UpdatedAt: parseSQLiteTime(row[7])})
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM media_assets ORDER BY row_order, id`, &db.MediaAssets); err != nil {
		return database{}, err
	}
	// v5 promotes independently queried/mutated MediaAsset fields to columns.
	// Keep derivatives and other wide state in payload_json, then overlay the
	// normalized columns as the durable authority for operational fields.
	mediaRows, mediaErr := s.queryTextRows(`SELECT id, path, original_name, title, alt_text, width, height, size_bytes, processing_status, sha256, color_profile, animated, frame_count, duration_ms, poster_path, created_at, updated_at FROM media_assets ORDER BY row_order, id`)
	if mediaErr != nil {
		return database{}, mediaErr
	}
	mediaByID := make(map[int64]int, len(db.MediaAssets))
	for index := range db.MediaAssets {
		mediaByID[db.MediaAssets[index].ID] = index
	}
	for _, row := range mediaRows {
		index, ok := mediaByID[sqliteInt64(row[0])]
		if !ok {
			continue
		}
		asset := &db.MediaAssets[index]
		asset.Path = sqliteString(row[1])
		asset.OriginalName = sqliteString(row[2])
		asset.Title = sqliteString(row[3])
		// During the v4 -> v5 upgrade the newly added columns begin with
		// zero-value defaults while payload_json still carries the old durable
		// values. Preserve a non-zero payload value for that one load; the
		// exceptional post-migration rebuild immediately backfills the columns.
		if value := sqliteString(row[4]); value != "" || asset.AltText == "" {
			asset.AltText = value
		}
		if value := sqliteInt(row[5]); value != 0 || asset.Width == 0 {
			asset.Width = value
		}
		if value := sqliteInt(row[6]); value != 0 || asset.Height == 0 {
			asset.Height = value
		}
		if value := sqliteInt64(row[7]); value != 0 || asset.SizeBytes == 0 {
			asset.SizeBytes = value
		}
		asset.ProcessingStatus = sqliteString(row[8])
		asset.SHA256 = sqliteString(row[9])
		if value := sqliteString(row[10]); value != "" || asset.ColorProfile == "" {
			asset.ColorProfile = value
		}
		if value := sqliteBool(row[11]); value || !asset.Animated {
			asset.Animated = value
		}
		if value := sqliteInt(row[12]); value != 0 || asset.FrameCount == 0 {
			asset.FrameCount = value
		}
		if value := sqliteInt(row[13]); value != 0 || asset.DurationMS == 0 {
			asset.DurationMS = value
		}
		if value := sqliteString(row[14]); value != "" || asset.PosterPath == "" {
			asset.PosterPath = value
		}
		asset.CreatedAt = parseSQLiteTime(row[15])
		asset.UpdatedAt = parseSQLiteTime(row[16])
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM projects ORDER BY row_order, id`, &db.Projects); err != nil {
		return database{}, err
	}
	if err := s.loadProjectMediaPlacements(&db); err != nil {
		return database{}, err
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM exhibitions ORDER BY row_order, id`, &db.Exhibitions); err != nil {
		return database{}, err
	}
	publicationRows, publicationErr := s.queryTextRows(`SELECT resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at FROM resource_publication`)
	if publicationErr != nil {
		return database{}, publicationErr
	}
	publicationByResource := make(map[string]PublicationState, len(publicationRows))
	for _, row := range publicationRows {
		publicationByResource[sqliteString(row[0])] = normalizePublicationState(PublicationState{
			Lifecycle: sqliteString(row[1]), Visibility: sqliteString(row[2]), Availability: sqliteString(row[3]),
			PublishAt: parseSQLiteTimePtr(row[4]), UnpublishAt: parseSQLiteTimePtr(row[5]), PublishedAt: parseSQLiteTimePtr(row[6]), ArchivedAt: parseSQLiteTimePtr(row[7]),
		})
	}
	for index := range db.Projects {
		if state, ok := publicationByResource[db.Projects[index].ResourceID]; ok {
			db.Projects[index].Publication = state
		}
	}
	for index := range db.Exhibitions {
		if state, ok := publicationByResource[db.Exhibitions[index].ResourceID]; ok {
			db.Exhibitions[index].Publication = state
		}
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM project_revisions ORDER BY row_order, id`, &db.ProjectRevisions); err != nil {
		return database{}, err
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM about_revisions ORDER BY row_order, id`, &db.AboutRevisions); err != nil {
		return database{}, err
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM house_node_settings ORDER BY row_order, node_id`, &db.HouseNodeSettings); err != nil {
		return database{}, err
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM house_edge_settings ORDER BY row_order, edge_id`, &db.HouseEdgeSettings); err != nil {
		return database{}, err
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM house_orbit_settings ORDER BY row_order, node_id`, &db.HouseOrbitSettings); err != nil {
		return database{}, err
	}

	rows, err = s.queryTextRows(`SELECT id, kind, source_type, source_id, created_at, updated_at FROM resources ORDER BY created_at, id`)
	if err != nil {
		return database{}, err
	}
	db.Resources = make([]Resource, 0, len(rows))
	for _, row := range rows {
		db.Resources = append(db.Resources, Resource{ID: sqliteString(row[0]), Kind: sqliteString(row[1]), SourceType: sqliteString(row[2]), SourceID: sqliteInt64(row[3]), CreatedAt: parseSQLiteTime(row[4]), UpdatedAt: parseSQLiteTime(row[5])})
	}
	rows, err = s.queryTextRows(`SELECT id, source_resource_id, target_resource_id, relationship_type, role, position, metadata_json, managed_by, created_at, updated_at FROM resource_relationships ORDER BY id`)
	if err != nil {
		return database{}, err
	}
	db.ResourceRelationships = make([]ResourceRelationship, 0, len(rows))
	for _, row := range rows {
		metadata := map[string]string{}
		_ = json.Unmarshal([]byte(sqliteString(row[6])), &metadata)
		db.ResourceRelationships = append(db.ResourceRelationships, ResourceRelationship{ID: sqliteInt64(row[0]), SourceResourceID: sqliteString(row[1]), TargetResourceID: sqliteString(row[2]), Type: sqliteString(row[3]), Role: sqliteString(row[4]), Position: sqliteInt(row[5]), Metadata: metadata, ManagedBy: sqliteString(row[7]), CreatedAt: parseSQLiteTime(row[8]), UpdatedAt: parseSQLiteTime(row[9])})
	}
	rows, err = s.queryTextRows(`SELECT id, container_resource_id, member_resource_id, role, position, metadata_json, managed_by, created_at, updated_at FROM resource_memberships ORDER BY id`)
	if err != nil {
		return database{}, err
	}
	db.ResourceMemberships = make([]ResourceMembership, 0, len(rows))
	for _, row := range rows {
		metadata := map[string]string{}
		_ = json.Unmarshal([]byte(sqliteString(row[5])), &metadata)
		db.ResourceMemberships = append(db.ResourceMemberships, ResourceMembership{ID: sqliteInt64(row[0]), ContainerResourceID: sqliteString(row[1]), MemberResourceID: sqliteString(row[2]), Role: sqliteString(row[3]), Position: sqliteInt(row[4]), Metadata: metadata, ManagedBy: sqliteString(row[6]), CreatedAt: parseSQLiteTime(row[7]), UpdatedAt: parseSQLiteTime(row[8])})
	}
	rows, err = s.queryTextRows(`SELECT id, resource_id, media_id, slug, title, caption, date_value, alt_text, created_at, updated_at FROM photographs ORDER BY row_order, id`)
	if err != nil {
		return database{}, err
	}
	db.Photographs = make([]Photograph, 0, len(rows))
	for _, row := range rows {
		db.Photographs = append(db.Photographs, Photograph{ID: sqliteInt64(row[0]), ResourceID: sqliteString(row[1]), MediaID: sqliteInt64(row[2]), Slug: sqliteString(row[3]), Title: sqliteString(row[4]), Caption: sqliteString(row[5]), Date: sqliteString(row[6]), AltText: sqliteString(row[7]), CreatedAt: parseSQLiteTime(row[8]), UpdatedAt: parseSQLiteTime(row[9])})
	}
	rows, err = s.queryTextRows(`SELECT id, resource_id, title, description, purpose, archived_at, created_at, updated_at FROM collections ORDER BY row_order, id`)
	if err != nil {
		return database{}, err
	}
	db.Collections = make([]Collection, 0, len(rows))
	for _, row := range rows {
		db.Collections = append(db.Collections, Collection{ID: sqliteInt64(row[0]), ResourceID: sqliteString(row[1]), Title: sqliteString(row[2]), Description: sqliteString(row[3]), Purpose: sqliteString(row[4]), ArchivedAt: parseSQLiteTimePtr(row[5]), CreatedAt: parseSQLiteTime(row[6]), UpdatedAt: parseSQLiteTime(row[7])})
	}
	rows, err = s.queryTextRows(`SELECT id, project_id, label, token_hash, expires_at, revoked_at, created_at, last_used FROM review_links ORDER BY id`)
	if err != nil {
		return database{}, err
	}
	db.ReviewLinks = make([]ReviewLink, 0, len(rows))
	for _, row := range rows {
		db.ReviewLinks = append(db.ReviewLinks, ReviewLink{ID: sqliteInt64(row[0]), ProjectID: sqliteInt64(row[1]), Label: sqliteString(row[2]), TokenHash: sqliteString(row[3]), ExpiresAt: parseSQLiteTime(row[4]), RevokedAt: parseSQLiteTime(row[5]), CreatedAt: parseSQLiteTime(row[6]), LastUsed: parseSQLiteTime(row[7])})
	}
	rows, err = s.queryTextRows(`SELECT id, exhibition_id, label, token_hash, expires_at, revoked_at, created_at, last_used FROM exhibition_review_links ORDER BY id`)
	if err != nil {
		return database{}, err
	}
	db.ExhibitionReviewLinks = make([]ExhibitionReviewLink, 0, len(rows))
	for _, row := range rows {
		db.ExhibitionReviewLinks = append(db.ExhibitionReviewLinks, ExhibitionReviewLink{ID: sqliteInt64(row[0]), ExhibitionID: sqliteInt64(row[1]), Label: sqliteString(row[2]), TokenHash: sqliteString(row[3]), ExpiresAt: parseSQLiteTime(row[4]), RevokedAt: parseSQLiteTime(row[5]), CreatedAt: parseSQLiteTime(row[6]), LastUsed: parseSQLiteTime(row[7])})
	}
	rows, err = s.queryTextRows(`SELECT id, actor, action, entity, entity_id, details_json, created_at FROM audit_log ORDER BY row_order, id`)
	if err != nil {
		return database{}, err
	}
	db.AuditLog = make([]AuditEntry, 0, len(rows))
	for _, row := range rows {
		details := map[string]any{}
		_ = json.Unmarshal([]byte(sqliteString(row[5])), &details)
		db.AuditLog = append(db.AuditLog, AuditEntry{ID: sqliteInt64(row[0]), Actor: sqliteString(row[1]), Action: sqliteString(row[2]), Entity: sqliteString(row[3]), EntityID: sqliteString(row[4]), Details: details, CreatedAt: parseSQLiteTime(row[6])})
	}

	rows, err = s.queryTextRows(`SELECT scope, payload_json FROM listening_publications ORDER BY scope, position`)
	if err != nil {
		return database{}, err
	}
	for _, row := range rows {
		var publication ListeningPublication
		if unmarshalErr := json.Unmarshal([]byte(sqliteString(row[1])), &publication); unmarshalErr != nil {
			return database{}, fmt.Errorf("decode listening publication: %w", unmarshalErr)
		}
		if sqliteString(row[0]) == "current" {
			copy := publication
			db.ListeningPublished = &copy
		} else {
			db.ListeningHistory = append(db.ListeningHistory, publication)
		}
	}
	if err := loadPayloadRows(s, `SELECT payload_json FROM weekly_showcase_tracks ORDER BY position`, &db.WeeklyShowcase); err != nil {
		return database{}, err
	}
	rows, err = s.queryTextRows(`SELECT id, text, enabled, created_at, updated_at FROM transmission_motds ORDER BY row_order, id`)
	if err != nil {
		return database{}, err
	}
	db.TransmissionMOTDs = make([]TransmissionMOTD, 0, len(rows))
	for _, row := range rows {
		db.TransmissionMOTDs = append(db.TransmissionMOTDs, TransmissionMOTD{ID: sqliteInt64(row[0]), Text: sqliteString(row[1]), Enabled: sqliteBool(row[2]), CreatedAt: parseSQLiteTime(row[3]), UpdatedAt: parseSQLiteTime(row[4])})
	}
	rows, err = s.queryTextRows(`SELECT name, saved_at, options_json FROM contact_sheet_presets ORDER BY position, name`)
	if err != nil {
		return database{}, err
	}
	db.ContactSheetPresets = make([]ContactSheetPreset, 0, len(rows))
	for _, row := range rows {
		db.ContactSheetPresets = append(db.ContactSheetPresets, ContactSheetPreset{Name: sqliteString(row[0]), SavedAt: parseSQLiteTime(row[1]), Options: json.RawMessage(sqliteString(row[2]))})
	}

	settingRows, err := s.queryTextRows(`SELECT name, payload_json FROM settings`)
	if err != nil {
		return database{}, err
	}
	for _, row := range settingRows {
		name, payload := sqliteString(row[0]), []byte(sqliteString(row[1]))
		var target any
		switch name {
		case "site_settings":
			target = &db.SiteSettings
		case "house_orbit_globals":
			target = &db.HouseOrbitGlobals
		case "lastfm_settings":
			target = &db.LastFMSettings
		case "scroll_laboratory":
			target = &db.ScrollLaboratory
		case "last_restore_rehearsal":
			target = &db.LastRestoreRehearsal
		case "about":
			target = &db.About
		default:
			continue
		}
		if unmarshalErr := json.Unmarshal(payload, target); unmarshalErr != nil {
			return database{}, fmt.Errorf("decode setting %s: %w", name, unmarshalErr)
		}
	}
	return db, nil
}

func loadPayloadRows[T any](s *sqliteState, query string, target *[]T) error {
	rows, err := s.queryTextRows(query)
	if err != nil {
		return err
	}
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		var value T
		if err := json.Unmarshal([]byte(sqliteString(row[0])), &value); err != nil {
			return fmt.Errorf("decode relational payload: %w", err)
		}
		out = append(out, value)
	}
	*target = out
	return nil
}

func parseMetaTime(value string) time.Time {
	if strings.TrimSpace(value) == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

// ensureColumn and migrateRelationalSchema advance relational installations
// without making payload decoding part of DDL. Canonical Project/Exhibition
// shape changes are transactional; v5 promotes independently queried MediaAsset
// fields to columns and the exceptional post-migration rebuild backfills them.
func (s *sqliteState) ensureColumn(table, column, definition string) error {
	rows, err := s.queryTextRows(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(row) > 1 && strings.EqualFold(sqliteString(row[1]), column) {
			return nil
		}
	}
	return s.exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + definition)
}

func (s *sqliteState) ensureMediaOperationalColumns() error {
	columns := [][2]string{
		{"alt_text", `TEXT NOT NULL DEFAULT ''`},
		{"width", `INTEGER NOT NULL DEFAULT 0`},
		{"height", `INTEGER NOT NULL DEFAULT 0`},
		{"size_bytes", `INTEGER NOT NULL DEFAULT 0`},
		{"color_profile", `TEXT NOT NULL DEFAULT ''`},
		{"animated", `INTEGER NOT NULL DEFAULT 0`},
		{"frame_count", `INTEGER NOT NULL DEFAULT 0`},
		{"duration_ms", `INTEGER NOT NULL DEFAULT 0`},
		{"poster_path", `TEXT NOT NULL DEFAULT ''`},
	}
	for _, column := range columns {
		if err := s.ensureColumn("media_assets", column[0], column[1]); err != nil {
			return err
		}
	}
	return nil
}
