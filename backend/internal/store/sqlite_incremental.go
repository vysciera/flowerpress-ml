package store

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (s *sqliteState) withImmediateTx(fn func() error) (err error) {
	started := time.Now()
	s.incrementalSaveCount++
	defer func() {
		duration := time.Since(started)
		s.lastIncrementalDuration = duration
		s.totalIncrementalDuration += duration
		if duration > s.maxIncrementalDuration {
			s.maxIncrementalDuration = duration
		}
	}()
	if err = s.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = s.exec("ROLLBACK")
		}
	}()
	if err = fn(); err != nil {
		return err
	}
	return s.exec("COMMIT")
}

func (s *sqliteState) persistMetaCounters(db database) error {
	return s.execArgs(`INSERT INTO store_meta(key, value) VALUES
		('storage_format', ?),
		('next_user_id', ?),
		('next_project_id', ?),
		('next_revision_id', ?),
		('next_about_revision_id', ?),
		('next_media_id', ?),
		('next_exhibition_id', ?),
		('next_photograph_id', ?),
		('next_collection_id', ?),
		('next_relationship_id', ?),
		('next_membership_id', ?),
		('next_review_link_id', ?),
		('next_audit_id', ?),
		('next_listening_publication_id', ?),
		('next_motd_id', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		canonicalStorageName,
		strconv.FormatInt(db.NextUserID, 10),
		strconv.FormatInt(db.NextProjectID, 10),
		strconv.FormatInt(db.NextRevisionID, 10),
		strconv.FormatInt(db.NextAboutRevisionID, 10),
		strconv.FormatInt(db.NextMediaID, 10),
		strconv.FormatInt(db.NextExhibitionID, 10),
		strconv.FormatInt(db.NextPhotographID, 10),
		strconv.FormatInt(db.NextCollectionID, 10),
		strconv.FormatInt(db.NextRelationshipID, 10),
		strconv.FormatInt(db.NextMembershipID, 10),
		strconv.FormatInt(db.NextReviewLinkID, 10),
		strconv.FormatInt(db.NextAuditID, 10),
		strconv.FormatInt(db.NextListeningPublicationID, 10),
		strconv.FormatInt(db.NextMOTDID, 10))
}

func (s *sqliteState) upsertResource(resource Resource) error {
	return s.execArgs(`INSERT INTO resources(id, kind, source_type, source_id, created_at, updated_at)
        VALUES (?, ?, ?, ?, ?, ?)
        ON CONFLICT(id) DO UPDATE SET kind=excluded.kind, source_type=excluded.source_type, source_id=excluded.source_id, created_at=excluded.created_at, updated_at=excluded.updated_at`,
		resource.ID, resource.Kind, resource.SourceType, resource.SourceID, resource.CreatedAt, resource.UpdatedAt)
}

func resourceForSource(db database, sourceType string, sourceID int64) (Resource, bool) {
	for _, resource := range db.Resources {
		if resource.SourceType == sourceType && resource.SourceID == sourceID {
			return resource, true
		}
	}
	return Resource{}, false
}

func projectByIDFromDatabase(db database, id int64) (Project, int, bool) {
	for index, project := range db.Projects {
		if project.ID == id {
			return project, index, true
		}
	}
	return Project{}, -1, false
}

func mediaByIDFromDatabase(db database, id int64) (MediaAsset, int, bool) {
	for index, asset := range db.MediaAssets {
		if asset.ID == id {
			return asset, index, true
		}
	}
	return MediaAsset{}, -1, false
}

func (s *sqliteState) upsertMediaAssetRow(asset MediaAsset, rowOrder int) error {
	payload, err := jsonString(asset)
	if err != nil {
		return err
	}
	return s.execArgs(`INSERT INTO media_assets(
		id, path, original_name, title, alt_text, width, height, size_bytes,
		processing_status, sha256, color_profile, animated, frame_count, duration_ms,
		poster_path, created_at, updated_at, row_order, payload_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		path=excluded.path, original_name=excluded.original_name, title=excluded.title,
		alt_text=excluded.alt_text, width=excluded.width, height=excluded.height,
		size_bytes=excluded.size_bytes, processing_status=excluded.processing_status,
		sha256=excluded.sha256, color_profile=excluded.color_profile,
		animated=excluded.animated, frame_count=excluded.frame_count,
		duration_ms=excluded.duration_ms, poster_path=excluded.poster_path,
		created_at=excluded.created_at, updated_at=excluded.updated_at,
		row_order=excluded.row_order, payload_json=excluded.payload_json`,
		asset.ID, asset.Path, asset.OriginalName, asset.Title, asset.AltText,
		asset.Width, asset.Height, asset.SizeBytes, asset.ProcessingStatus, asset.SHA256,
		asset.ColorProfile, asset.Animated, asset.FrameCount, asset.DurationMS,
		asset.PosterPath, asset.CreatedAt, asset.UpdatedAt, rowOrder, payload)
}

func photographByIDFromDatabase(db database, id int64) (Photograph, int, bool) {
	for index, photograph := range db.Photographs {
		if photograph.ID == id {
			return photograph, index, true
		}
	}
	return Photograph{}, -1, false
}

func collectionByIDFromDatabase(db database, id int64) (Collection, int, bool) {
	for index, collection := range db.Collections {
		if collection.ID == id {
			return collection, index, true
		}
	}
	return Collection{}, -1, false
}

// syncRelationshipGraph applies the canonical relationship graph as an
// upsert/delete delta. It intentionally avoids the old delete-and-reinsert
// strategy so ordering changes do not churn unrelated rows or indexes.
func (s *sqliteState) syncRelationshipGraph(db database) error {
	wanted := make(map[int64]struct{}, len(db.ResourceRelationships))
	for _, item := range db.ResourceRelationships {
		wanted[item.ID] = struct{}{}
		if err := s.execArgs(`INSERT INTO resource_relationships(id, source_resource_id, target_resource_id, relationship_type, role, position, metadata_json, managed_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET source_resource_id=excluded.source_resource_id, target_resource_id=excluded.target_resource_id, relationship_type=excluded.relationship_type, role=excluded.role, position=excluded.position, metadata_json=excluded.metadata_json, managed_by=excluded.managed_by, created_at=excluded.created_at, updated_at=excluded.updated_at`,
			item.ID, item.SourceResourceID, item.TargetResourceID, item.Type, item.Role, item.Position, jsonMapString(item.Metadata), item.ManagedBy, item.CreatedAt, item.UpdatedAt); err != nil {
			return err
		}
	}
	rows, err := s.queryTextRows(`SELECT id FROM resource_relationships`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		id := sqliteInt64(row[0])
		if _, ok := wanted[id]; ok {
			continue
		}
		if err := s.execArgs(`DELETE FROM resource_relationships WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// syncMembershipGraph is the membership analogue of syncRelationshipGraph.
// Position-only resequencing therefore becomes a set of row updates inside one
// transaction rather than a complete graph rebuild.
func (s *sqliteState) syncMembershipGraph(db database) error {
	wanted := make(map[int64]struct{}, len(db.ResourceMemberships))
	for _, item := range db.ResourceMemberships {
		wanted[item.ID] = struct{}{}
		if err := s.execArgs(`INSERT INTO resource_memberships(id, container_resource_id, member_resource_id, role, position, metadata_json, managed_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET container_resource_id=excluded.container_resource_id, member_resource_id=excluded.member_resource_id, role=excluded.role, position=excluded.position, metadata_json=excluded.metadata_json, managed_by=excluded.managed_by, created_at=excluded.created_at, updated_at=excluded.updated_at`,
			item.ID, item.ContainerResourceID, item.MemberResourceID, item.Role, item.Position, jsonMapString(item.Metadata), item.ManagedBy, item.CreatedAt, item.UpdatedAt); err != nil {
			return err
		}
	}
	rows, err := s.queryTextRows(`SELECT id FROM resource_memberships`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		id := sqliteInt64(row[0])
		if _, ok := wanted[id]; ok {
			continue
		}
		if err := s.execArgs(`DELETE FROM resource_memberships WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func userByIDFromDatabase(db database, id int64) (User, bool) {
	for _, user := range db.Users {
		if user.ID == id {
			return user, true
		}
	}
	return User{}, false
}

func (s *sqliteState) persistUser(db database, id int64) error {
	return s.withImmediateTx(func() error {
		user, exists := userByIDFromDatabase(db, id)
		if !exists {
			if err := s.execArgs(`DELETE FROM users WHERE id = ?`, id); err != nil {
				return err
			}
		} else if err := s.execArgs(`INSERT INTO users(id, username, password_hash, recovery_key_hash, session_version, avatar_path, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET username=excluded.username, password_hash=excluded.password_hash, recovery_key_hash=excluded.recovery_key_hash, session_version=excluded.session_version, avatar_path=excluded.avatar_path, created_at=excluded.created_at, updated_at=excluded.updated_at`, user.ID, user.Username, user.PasswordHash, user.RecoveryKeyHash, user.SessionVersion, user.AvatarPath, user.CreatedAt, user.UpdatedAt); err != nil {
			return err
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistAuditEntry(db database, entry AuditEntry) error {
	return s.withImmediateTx(func() error {
		rowOrder := len(db.AuditLog) - 1
		if rowOrder < 0 {
			rowOrder = 0
		}
		if err := s.execArgs(`INSERT INTO audit_log(id, actor, action, entity, entity_id, details_json, created_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET actor=excluded.actor, action=excluded.action, entity=excluded.entity, entity_id=excluded.entity_id, details_json=excluded.details_json, created_at=excluded.created_at, row_order=excluded.row_order`,
			entry.ID, entry.Actor, entry.Action, entry.Entity, entry.EntityID, jsonMapAny(entry.Details), entry.CreatedAt, rowOrder); err != nil {
			return err
		}
		if len(db.AuditLog) > 0 {
			minID := db.AuditLog[0].ID
			if err := s.execArgs(`DELETE FROM audit_log WHERE id < ?`, minID); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistAuditLog(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM audit_log`); err != nil {
			return err
		}
		for index, entry := range db.AuditLog {
			if err := s.execArgs(`INSERT INTO audit_log(id, actor, action, entity, entity_id, details_json, created_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, entry.ID, entry.Actor, entry.Action, entry.Entity, entry.EntityID, jsonMapAny(entry.Details), entry.CreatedAt, index); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func exhibitionByIDFromDatabase(db database, id int64) (Exhibition, int, bool) {
	for index, exhibition := range db.Exhibitions {
		if exhibition.ID == id {
			return exhibition, index, true
		}
	}
	return Exhibition{}, -1, false
}

func (s *sqliteState) persistExhibition(db database, id int64, graph bool) error {
	return s.withImmediateTx(func() error {
		exhibition, rowOrder, exists := exhibitionByIDFromDatabase(db, id)
		if !exists {
			rows, err := s.queryTextRows(`SELECT id FROM resources WHERE source_type = ? AND source_id = ?`, ResourceSourceExhibition, id)
			if err != nil {
				return err
			}
			if len(rows) > 0 && len(rows[0]) > 0 {
				if err := s.execArgs(`DELETE FROM resources WHERE id = ?`, sqliteString(rows[0][0])); err != nil {
					return err
				}
			} else if err := s.execArgs(`DELETE FROM exhibitions WHERE id = ?`, id); err != nil {
				return err
			}
		} else {
			resource, ok := resourceForSource(db, ResourceSourceExhibition, id)
			if !ok {
				return fmt.Errorf("exhibition %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			state := normalizePublicationState(exhibition.Publication)
			if err := s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(resource_id) DO UPDATE SET lifecycle=excluded.lifecycle, visibility=excluded.visibility, availability=excluded.availability, publish_at=excluded.publish_at, unpublish_at=excluded.unpublish_at, published_at=excluded.published_at, archived_at=excluded.archived_at, updated_at=excluded.updated_at`, exhibition.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, exhibition.UpdatedAt); err != nil {
				return err
			}
			payload, err := jsonString(exhibition)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO exhibitions(id, resource_id, slug, title, starts_at, ends_at, created_at, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET resource_id=excluded.resource_id, slug=excluded.slug, title=excluded.title, starts_at=excluded.starts_at, ends_at=excluded.ends_at, created_at=excluded.created_at, updated_at=excluded.updated_at, row_order=excluded.row_order, payload_json=excluded.payload_json`, exhibition.ID, exhibition.ResourceID, exhibition.Slug, exhibition.Title, nullableSQLiteTime(exhibition.StartsAt), nullableSQLiteTime(exhibition.EndsAt), exhibition.CreatedAt, exhibition.UpdatedAt, rowOrder, payload); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncMembershipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistReviewLinks(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM review_links`); err != nil {
			return err
		}
		for _, link := range db.ReviewLinks {
			if err := s.execArgs(`INSERT INTO review_links(id, project_id, label, token_hash, expires_at, revoked_at, created_at, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, link.ID, link.ProjectID, link.Label, link.TokenHash, nullableSQLiteTime(link.ExpiresAt), nullableSQLiteTime(link.RevokedAt), link.CreatedAt, nullableSQLiteTime(link.LastUsed)); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM exhibition_review_links`); err != nil {
			return err
		}
		for _, link := range db.ExhibitionReviewLinks {
			if err := s.execArgs(`INSERT INTO exhibition_review_links(id, exhibition_id, label, token_hash, expires_at, revoked_at, created_at, last_used) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, link.ID, link.ExhibitionID, link.Label, link.TokenHash, nullableSQLiteTime(link.ExpiresAt), nullableSQLiteTime(link.RevokedAt), link.CreatedAt, nullableSQLiteTime(link.LastUsed)); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistNamedSetting(name string, value any) error {
	return s.withImmediateTx(func() error {
		payload, err := jsonString(value)
		if err != nil {
			return err
		}
		return s.execArgs(`INSERT INTO settings(name, payload_json) VALUES (?, ?) ON CONFLICT(name) DO UPDATE SET payload_json=excluded.payload_json`, name, payload)
	})
}

func (s *sqliteState) persistAbout(db database) error {
	return s.withImmediateTx(func() error {
		payload, err := jsonString(db.About)
		if err != nil {
			return err
		}
		if err := s.execArgs(`INSERT INTO settings(name, payload_json) VALUES ('about', ?) ON CONFLICT(name) DO UPDATE SET payload_json=excluded.payload_json`, payload); err != nil {
			return err
		}
		if err := s.exec(`DELETE FROM about_revisions`); err != nil {
			return err
		}
		for index, revision := range db.AboutRevisions {
			payload, err := jsonString(revision)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO about_revisions(id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, revision.ID, revision.CreatedAt, index, payload); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistHouse(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM house_node_settings`); err != nil {
			return err
		}
		for index, setting := range db.HouseNodeSettings {
			payload, err := jsonString(setting)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO house_node_settings(node_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.NodeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM house_edge_settings`); err != nil {
			return err
		}
		for index, setting := range db.HouseEdgeSettings {
			payload, err := jsonString(setting)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO house_edge_settings(edge_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.EdgeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM house_orbit_settings`); err != nil {
			return err
		}
		for index, setting := range db.HouseOrbitSettings {
			payload, err := jsonString(setting)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO house_orbit_settings(node_id, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, setting.NodeID, nullableSQLiteTime(setting.UpdatedAt), index, payload); err != nil {
				return err
			}
		}
		payload, err := jsonString(db.HouseOrbitGlobals)
		if err != nil {
			return err
		}
		if err := s.execArgs(`INSERT INTO settings(name, payload_json) VALUES ('house_orbit_globals', ?) ON CONFLICT(name) DO UPDATE SET payload_json=excluded.payload_json`, payload); err != nil {
			return err
		}
		return nil
	})
}

func (s *sqliteState) persistListening(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM listening_publications`); err != nil {
			return err
		}
		if db.ListeningPublished != nil {
			payload, err := jsonString(db.ListeningPublished)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO listening_publications(scope, position, publication_id, published_at, payload_json) VALUES ('current', 0, ?, ?, ?)`, db.ListeningPublished.ID, nullableSQLiteTime(db.ListeningPublished.PublishedAt), payload); err != nil {
				return err
			}
		}
		for index, publication := range db.ListeningHistory {
			payload, err := jsonString(publication)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO listening_publications(scope, position, publication_id, published_at, payload_json) VALUES ('history', ?, ?, ?, ?)`, index, publication.ID, nullableSQLiteTime(publication.PublishedAt), payload); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM weekly_showcase_tracks`); err != nil {
			return err
		}
		for index, track := range db.WeeklyShowcase {
			payload, err := jsonString(track)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO weekly_showcase_tracks(position, payload_json) VALUES (?, ?)`, index, payload); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM transmission_motds`); err != nil {
			return err
		}
		for index, motd := range db.TransmissionMOTDs {
			if err := s.execArgs(`INSERT INTO transmission_motds(id, text, enabled, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?)`, motd.ID, motd.Text, motd.Enabled, motd.CreatedAt, motd.UpdatedAt, index); err != nil {
				return err
			}
		}
		for name, value := range map[string]any{"lastfm_settings": db.LastFMSettings, "scroll_laboratory": db.ScrollLaboratory} {
			payload, err := jsonString(value)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO settings(name, payload_json) VALUES (?, ?) ON CONFLICT(name) DO UPDATE SET payload_json=excluded.payload_json`, name, payload); err != nil {
				return err
			}
		}
		meta := map[string]string{
			"next_listening_publication_id": strconv.FormatInt(db.NextListeningPublicationID, 10),
			"next_motd_id":                  strconv.FormatInt(db.NextMOTDID, 10),
			"listening_visible":             strconv.FormatBool(db.ListeningVisible),
			"transmission_mode":             db.TransmissionMode,
			"weekly_showcase_from":          sqliteTime(db.WeeklyShowcaseFrom),
			"weekly_showcase_to":            sqliteTime(db.WeeklyShowcaseTo),
			"weekly_showcase_saved_at":      sqliteTime(db.WeeklyShowcaseSavedAt),
		}
		for key, value := range meta {
			if err := s.execArgs(`INSERT INTO store_meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sqliteState) persistContactSheetPresets(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM contact_sheet_presets`); err != nil {
			return err
		}
		for index, preset := range db.ContactSheetPresets {
			if err := s.execArgs(`INSERT INTO contact_sheet_presets(name, saved_at, position, options_json) VALUES (?, ?, ?, ?)`, preset.Name, preset.SavedAt, index, string(preset.Options)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sqliteState) persistRevisionState(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM project_revisions`); err != nil {
			return err
		}
		for index, revision := range db.ProjectRevisions {
			payload, err := jsonString(revision)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO project_revisions(id, project_id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?)`, revision.ID, revision.ProjectID, revision.CreatedAt, index, payload); err != nil {
				return err
			}
		}
		if err := s.exec(`DELETE FROM about_revisions`); err != nil {
			return err
		}
		for index, revision := range db.AboutRevisions {
			payload, err := jsonString(revision)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO about_revisions(id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?)`, revision.ID, revision.CreatedAt, index, payload); err != nil {
				return err
			}
		}
		if err := s.persistMetaCounters(db); err != nil {
			return err
		}
		return s.execArgs(`INSERT INTO store_meta(key, value) VALUES ('revision_retention_days', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.Itoa(db.RevisionRetentionDays))
	})
}

func (s *sqliteState) persistAllMediaAssets(db database) error {
	return s.withImmediateTx(func() error {
		for index, asset := range db.MediaAssets {
			if err := s.upsertMediaAssetRow(asset, index); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistDeleteAllProjects(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.exec(`DELETE FROM project_revisions`); err != nil {
			return err
		}
		if err := s.execArgs(`DELETE FROM resources WHERE source_type = ?`, ResourceSourceProject); err != nil {
			return err
		}
		if err := s.syncRelationshipGraph(db); err != nil {
			return err
		}
		if err := s.syncMembershipGraph(db); err != nil {
			return err
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistScheduledTransitions(db database, projectIDs, exhibitionIDs []int64, graph bool) error {
	return s.withImmediateTx(func() error {
		for _, id := range uniquePositiveIDs(projectIDs) {
			project, rowOrder, exists := projectByIDFromDatabase(db, id)
			if !exists {
				continue
			}
			resource, ok := resourceForSource(db, ResourceSourceProject, id)
			if !ok {
				return fmt.Errorf("project %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			state := normalizePublicationState(project.Publication)
			if err := s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(resource_id) DO UPDATE SET lifecycle=excluded.lifecycle, visibility=excluded.visibility, availability=excluded.availability, publish_at=excluded.publish_at, unpublish_at=excluded.unpublish_at, published_at=excluded.published_at, archived_at=excluded.archived_at, updated_at=excluded.updated_at`, project.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, project.UpdatedAt); err != nil {
				return err
			}
			payload, err := jsonString(project)
			if err != nil {
				return err
			}
			if err := s.execArgs(`UPDATE projects SET resource_id=?, resource_name=?, slug=?, title=?, project_type=?, presentation_profile=?, sort_order=?, created_at=?, updated_at=?, row_order=?, payload_json=? WHERE id=?`, project.ResourceID, project.ResourceName, project.Slug, project.Title, project.Type, project.PresentationProfile, project.SortOrder, project.CreatedAt, project.UpdatedAt, rowOrder, payload, project.ID); err != nil {
				return err
			}
		}
		for _, id := range uniquePositiveIDs(exhibitionIDs) {
			exhibition, rowOrder, exists := exhibitionByIDFromDatabase(db, id)
			if !exists {
				continue
			}
			resource, ok := resourceForSource(db, ResourceSourceExhibition, id)
			if !ok {
				return fmt.Errorf("exhibition %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			state := normalizePublicationState(exhibition.Publication)
			if err := s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(resource_id) DO UPDATE SET lifecycle=excluded.lifecycle, visibility=excluded.visibility, availability=excluded.availability, publish_at=excluded.publish_at, unpublish_at=excluded.unpublish_at, published_at=excluded.published_at, archived_at=excluded.archived_at, updated_at=excluded.updated_at`, exhibition.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, exhibition.UpdatedAt); err != nil {
				return err
			}
			payload, err := jsonString(exhibition)
			if err != nil {
				return err
			}
			if err := s.execArgs(`UPDATE exhibitions SET resource_id=?, slug=?, title=?, starts_at=?, ends_at=?, created_at=?, updated_at=?, row_order=?, payload_json=? WHERE id=?`, exhibition.ResourceID, exhibition.Slug, exhibition.Title, nullableSQLiteTime(exhibition.StartsAt), nullableSQLiteTime(exhibition.EndsAt), exhibition.CreatedAt, exhibition.UpdatedAt, rowOrder, payload, exhibition.ID); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncRelationshipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) syncProjectRevisions(db database, projectID int64) error {
	wanted := map[int64]struct{}{}
	rowOrder := 0
	for _, revision := range db.ProjectRevisions {
		if revision.ProjectID != projectID {
			continue
		}
		wanted[revision.ID] = struct{}{}
		payload, err := jsonString(revision)
		if err != nil {
			return err
		}
		if err := s.execArgs(`INSERT INTO project_revisions(id, project_id, created_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET project_id=excluded.project_id, created_at=excluded.created_at, row_order=excluded.row_order, payload_json=excluded.payload_json`, revision.ID, revision.ProjectID, revision.CreatedAt, rowOrder, payload); err != nil {
			return err
		}
		rowOrder++
	}
	rows, err := s.queryTextRows(`SELECT id FROM project_revisions WHERE project_id = ?`, projectID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		id := sqliteInt64(row[0])
		if _, ok := wanted[id]; ok {
			continue
		}
		if err := s.execArgs(`DELETE FROM project_revisions WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteState) persistProject(db database, id int64, graph bool) error {
	return s.withImmediateTx(func() error {
		project, rowOrder, exists := projectByIDFromDatabase(db, id)
		if !exists {
			if err := s.execArgs(`DELETE FROM project_revisions WHERE project_id = ?`, id); err != nil {
				return err
			}
			rows, err := s.queryTextRows(`SELECT id FROM resources WHERE source_type = ? AND source_id = ?`, ResourceSourceProject, id)
			if err != nil {
				return err
			}
			if len(rows) > 0 && len(rows[0]) > 0 {
				if err := s.execArgs(`DELETE FROM resources WHERE id = ?`, sqliteString(rows[0][0])); err != nil {
					return err
				}
			} else if err := s.execArgs(`DELETE FROM projects WHERE id = ?`, id); err != nil {
				return err
			}
		} else {
			resource, ok := resourceForSource(db, ResourceSourceProject, id)
			if !ok {
				return fmt.Errorf("project %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			state := normalizePublicationState(project.Publication)
			if err := s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(resource_id) DO UPDATE SET lifecycle=excluded.lifecycle, visibility=excluded.visibility, availability=excluded.availability, publish_at=excluded.publish_at, unpublish_at=excluded.unpublish_at, published_at=excluded.published_at, archived_at=excluded.archived_at, updated_at=excluded.updated_at`,
				project.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, project.UpdatedAt); err != nil {
				return err
			}
			payload, err := jsonString(project)
			if err != nil {
				return fmt.Errorf("encode project %d: %w", id, err)
			}
			if err := s.execArgs(`INSERT INTO projects(id, resource_id, resource_name, slug, title, project_type, presentation_profile, sort_order, created_at, updated_at, row_order, payload_json)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(id) DO UPDATE SET resource_id=excluded.resource_id, resource_name=excluded.resource_name, slug=excluded.slug, title=excluded.title, project_type=excluded.project_type, presentation_profile=excluded.presentation_profile, sort_order=excluded.sort_order, created_at=excluded.created_at, updated_at=excluded.updated_at, row_order=excluded.row_order, payload_json=excluded.payload_json`,
				project.ID, project.ResourceID, project.ResourceName, project.Slug, project.Title, project.Type, project.PresentationProfile, project.SortOrder, project.CreatedAt, project.UpdatedAt, rowOrder, payload); err != nil {
				return err
			}
			if err := s.syncProjectMediaPlacements(db, project); err != nil {
				return err
			}
			if err := s.syncProjectRevisions(db, id); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncRelationshipGraph(db); err != nil {
				return err
			}
			if err := s.syncMembershipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistProjects(db database, ids []int64, graph bool) error {
	return s.withImmediateTx(func() error {
		for _, id := range ids {
			project, rowOrder, exists := projectByIDFromDatabase(db, id)
			if !exists {
				continue
			}
			resource, ok := resourceForSource(db, ResourceSourceProject, id)
			if !ok {
				return fmt.Errorf("project %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			state := normalizePublicationState(project.Publication)
			if err := s.execArgs(`INSERT INTO resource_publication(resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(resource_id) DO UPDATE SET lifecycle=excluded.lifecycle, visibility=excluded.visibility, availability=excluded.availability, publish_at=excluded.publish_at, unpublish_at=excluded.unpublish_at, published_at=excluded.published_at, archived_at=excluded.archived_at, updated_at=excluded.updated_at`, project.ResourceID, state.Lifecycle, state.Visibility, state.Availability, state.PublishAt, state.UnpublishAt, state.PublishedAt, state.ArchivedAt, project.UpdatedAt); err != nil {
				return err
			}
			payload, err := jsonString(project)
			if err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO projects(id, resource_id, resource_name, slug, title, project_type, presentation_profile, sort_order, created_at, updated_at, row_order, payload_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(id) DO UPDATE SET resource_id=excluded.resource_id, resource_name=excluded.resource_name, slug=excluded.slug, title=excluded.title, project_type=excluded.project_type, presentation_profile=excluded.presentation_profile, sort_order=excluded.sort_order, created_at=excluded.created_at, updated_at=excluded.updated_at, row_order=excluded.row_order, payload_json=excluded.payload_json`, project.ID, project.ResourceID, project.ResourceName, project.Slug, project.Title, project.Type, project.PresentationProfile, project.SortOrder, project.CreatedAt, project.UpdatedAt, rowOrder, payload); err != nil {
				return err
			}
			if err := s.syncProjectMediaPlacements(db, project); err != nil {
				return err
			}
			if err := s.syncProjectRevisions(db, id); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncRelationshipGraph(db); err != nil {
				return err
			}
			if err := s.syncMembershipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistMediaAsset(db database, id int64, projectIDs []int64) error {
	return s.withImmediateTx(func() error {
		asset, rowOrder, exists := mediaByIDFromDatabase(db, id)
		if !exists {
			if err := s.execArgs(`DELETE FROM media_assets WHERE id = ?`, id); err != nil {
				return err
			}
		} else {
			if err := s.upsertMediaAssetRow(asset, rowOrder); err != nil {
				return err
			}
		}
		for _, projectID := range projectIDs {
			project, rowOrder, ok := projectByIDFromDatabase(db, projectID)
			if !ok {
				continue
			}
			payload, err := jsonString(project)
			if err != nil {
				return err
			}
			if err := s.execArgs(`UPDATE projects SET updated_at=?, row_order=?, payload_json=? WHERE id=?`, project.UpdatedAt, rowOrder, payload, project.ID); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistMediaAssets(db database, ids []int64) error {
	return s.withImmediateTx(func() error {
		for _, id := range uniquePositiveIDs(ids) {
			asset, rowOrder, exists := mediaByIDFromDatabase(db, id)
			if !exists {
				if err := s.execArgs(`DELETE FROM media_assets WHERE id = ?`, id); err != nil {
					return err
				}
				continue
			}
			if err := s.upsertMediaAssetRow(asset, rowOrder); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistPhotograph(db database, id int64, graph bool) error {
	return s.withImmediateTx(func() error {
		photograph, rowOrder, exists := photographByIDFromDatabase(db, id)
		if !exists {
			rows, err := s.queryTextRows(`SELECT id FROM resources WHERE source_type = ? AND source_id = ?`, ResourceSourcePhotograph, id)
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				if err := s.execArgs(`DELETE FROM resources WHERE id=?`, sqliteString(rows[0][0])); err != nil {
					return err
				}
			}
		} else {
			resource, ok := resourceForSource(db, ResourceSourcePhotograph, id)
			if !ok {
				return fmt.Errorf("photograph %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO photographs(id, resource_id, media_id, slug, title, caption, date_value, alt_text, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(id) DO UPDATE SET resource_id=excluded.resource_id, media_id=excluded.media_id, slug=excluded.slug, title=excluded.title, caption=excluded.caption, date_value=excluded.date_value, alt_text=excluded.alt_text, created_at=excluded.created_at, updated_at=excluded.updated_at, row_order=excluded.row_order`, photograph.ID, photograph.ResourceID, photograph.MediaID, photograph.Slug, photograph.Title, photograph.Caption, photograph.Date, photograph.AltText, photograph.CreatedAt, photograph.UpdatedAt, rowOrder); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncMembershipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistCollection(db database, id int64, graph bool) error {
	return s.withImmediateTx(func() error {
		collection, rowOrder, exists := collectionByIDFromDatabase(db, id)
		if !exists {
			rows, err := s.queryTextRows(`SELECT id FROM resources WHERE source_type = ? AND source_id = ?`, ResourceSourceCollection, id)
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				if err := s.execArgs(`DELETE FROM resources WHERE id=?`, sqliteString(rows[0][0])); err != nil {
					return err
				}
			}
		} else {
			resource, ok := resourceForSource(db, ResourceSourceCollection, id)
			if !ok {
				return fmt.Errorf("collection %d is missing canonical resource", id)
			}
			if err := s.upsertResource(resource); err != nil {
				return err
			}
			if err := s.execArgs(`INSERT INTO collections(id, resource_id, title, description, purpose, archived_at, created_at, updated_at, row_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
                ON CONFLICT(id) DO UPDATE SET resource_id=excluded.resource_id, title=excluded.title, description=excluded.description, purpose=excluded.purpose, archived_at=excluded.archived_at, created_at=excluded.created_at, updated_at=excluded.updated_at, row_order=excluded.row_order`, collection.ID, collection.ResourceID, collection.Title, collection.Description, collection.Purpose, collection.ArchivedAt, collection.CreatedAt, collection.UpdatedAt, rowOrder); err != nil {
				return err
			}
		}
		if graph {
			if err := s.syncMembershipGraph(db); err != nil {
				return err
			}
		}
		return s.persistMetaCounters(db)
	})
}

func (s *sqliteState) persistGraph(db database) error {
	return s.withImmediateTx(func() error {
		if err := s.syncRelationshipGraph(db); err != nil {
			return err
		}
		if err := s.syncMembershipGraph(db); err != nil {
			return err
		}
		return s.persistMetaCounters(db)
	})
}

func uniquePositiveIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func (s *Store) rollbackMemoryFromSQLiteLocked() {
	loaded, err := s.sqlite.loadDatabase()
	if err == nil {
		s.database = loaded
	}
}

func (s *Store) persistUserLocked(id int64) error {
	if err := s.sqlite.persistUser(s.database, id); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist user %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistAuditEntryLocked(entry AuditEntry) error {
	if err := s.sqlite.persistAuditEntry(s.database, entry); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist audit entry %d: %w", entry.ID, err)
	}
	return nil
}

func (s *Store) persistAuditLogLocked() error {
	if err := s.sqlite.persistAuditLog(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist audit log: %w", err)
	}
	return nil
}

func (s *Store) persistExhibitionLocked(id int64, graph bool) error {
	if err := s.sqlite.persistExhibition(s.database, id, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist exhibition %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistReviewLinksLocked() error {
	if err := s.sqlite.persistReviewLinks(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist review links: %w", err)
	}
	return nil
}

func (s *Store) persistNamedSettingLocked(name string, value any) error {
	if err := s.sqlite.persistNamedSetting(name, value); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist setting %s: %w", name, err)
	}
	return nil
}

func (s *Store) persistAboutLocked() error {
	if err := s.sqlite.persistAbout(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist about page: %w", err)
	}
	return nil
}

func (s *Store) persistHouseLocked() error {
	if err := s.sqlite.persistHouse(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist house settings: %w", err)
	}
	return nil
}

func (s *Store) persistListeningLocked() error {
	if err := s.sqlite.persistListening(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist listening state: %w", err)
	}
	return nil
}

func (s *Store) persistContactSheetPresetsLocked() error {
	if err := s.sqlite.persistContactSheetPresets(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist contact sheet presets: %w", err)
	}
	return nil
}

func (s *Store) persistRevisionStateLocked() error {
	if err := s.sqlite.persistRevisionState(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist revision state: %w", err)
	}
	return nil
}

func (s *Store) persistAllMediaAssetsLocked() error {
	if err := s.sqlite.persistAllMediaAssets(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist media assets: %w", err)
	}
	return nil
}

func (s *Store) persistDeleteAllProjectsLocked() error {
	if err := s.sqlite.persistDeleteAllProjects(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("delete all projects: %w", err)
	}
	return nil
}

func (s *Store) persistScheduledTransitionsLocked(projectIDs, exhibitionIDs []int64, graph bool) error {
	if err := s.sqlite.persistScheduledTransitions(s.database, projectIDs, exhibitionIDs, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist scheduled publication transitions: %w", err)
	}
	return nil
}

func (s *Store) persistProjectLocked(id int64, graph bool) error {
	if err := s.sqlite.persistProject(s.database, id, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist project %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistProjectsLocked(ids []int64, graph bool) error {
	ids = uniquePositiveIDs(ids)
	if err := s.sqlite.persistProjects(s.database, ids, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist projects: %w", err)
	}
	return nil
}

func (s *Store) persistMediaAssetLocked(id int64, projectIDs ...int64) error {
	if err := s.sqlite.persistMediaAsset(s.database, id, uniquePositiveIDs(projectIDs)); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist media asset %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistMediaAssetsLocked(ids []int64) error {
	if err := s.sqlite.persistMediaAssets(s.database, ids); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist media assets: %w", err)
	}
	return nil
}

func (s *Store) persistPhotographLocked(id int64, graph bool) error {
	if err := s.sqlite.persistPhotograph(s.database, id, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist photograph %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistCollectionLocked(id int64, graph bool) error {
	if err := s.sqlite.persistCollection(s.database, id, graph); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist collection %d: %w", id, err)
	}
	return nil
}

func (s *Store) persistGraphLocked() error {
	if err := s.sqlite.persistGraph(s.database); err != nil {
		s.rollbackMemoryFromSQLiteLocked()
		return fmt.Errorf("persist resource graph: %w", err)
	}
	return nil
}

func projectIDsUsingMediaPath(db database, path string) []int64 {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	if path == "" {
		return nil
	}
	mediaID := int64(0)
	for _, asset := range db.MediaAssets {
		if strings.TrimPrefix(strings.TrimSpace(asset.Path), "/") == path {
			mediaID = asset.ID
			break
		}
	}
	ids := make([]int64, 0)
	for _, project := range db.Projects {
		found := false
		for _, image := range project.Images {
			if (mediaID > 0 && image.MediaID == mediaID) || (image.MediaID == 0 && image.Path == path) {
				found = true
				break
			}
		}
		if !found {
			for _, asset := range project.Assets {
				if asset.Path == path {
					found = true
					break
				}
			}
		}
		if found {
			ids = append(ids, project.ID)
		}
	}
	return ids
}
