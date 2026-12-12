package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type CanonicalMigrationReport struct {
	SourceFormat string `json:"source_format"`
	TargetFormat string `json:"target_format"`
	DatabasePath string `json:"database_path"`
	BackupPath   string `json:"backup_path,omitempty"`
	Projects     int    `json:"projects"`
	Photographs  int    `json:"photographs"`
	Collections  int    `json:"collections"`
	Resources    int    `json:"resources"`
}

// MigrateToCanonical is the one explicit bridge from historical Flowerpress
// persistence into the current canonical schema. It is intentionally separate from Store.Open.
func MigrateToCanonical(path string) (CanonicalMigrationReport, error) {
	path = filepath.Clean(path)
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return migrateLegacyJSONFile(path)
	}
	if !strings.EqualFold(filepath.Ext(path), ".sqlite") {
		return CanonicalMigrationReport{}, errors.New("migration source must be a .sqlite or legacy .json database")
	}
	if _, err := os.Stat(path); err != nil {
		return CanonicalMigrationReport{}, fmt.Errorf("open migration source: %w", err)
	}
	db, err := openSQLiteConnection(path)
	if err != nil {
		return CanonicalMigrationReport{}, err
	}
	defer db.close()

	format, hasFormat, err := db.storageFormat()
	if err != nil {
		return CanonicalMigrationReport{}, err
	}
	if hasFormat && format == canonicalStorageName {
		rows, checkErr := db.queryTextRows(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, DatabaseSchemaVersion)
		if checkErr != nil || len(rows) != 1 || sqliteInt64(rows[0][0]) != 1 {
			if checkErr != nil {
				return CanonicalMigrationReport{}, checkErr
			}
			return CanonicalMigrationReport{}, fmt.Errorf("canonical database is missing schema version %d", DatabaseSchemaVersion)
		}
		if err := db.validateCanonicalPayloads(); err != nil {
			return CanonicalMigrationReport{}, err
		}
		data, err := db.loadDatabase()
		if err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := validateCanonicalDatabase(data); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := db.quickCheck(); err != nil {
			return CanonicalMigrationReport{}, err
		}
		return CanonicalMigrationReport{SourceFormat: format, TargetFormat: canonicalStorageName, DatabasePath: path, Projects: len(data.Projects), Photographs: len(data.Photographs), Collections: len(data.Collections), Resources: len(data.Resources)}, nil
	}
	backupPath := path + ".pre-v8-" + time.Now().UTC().Format("20060102T150405Z")
	if err := db.backup(backupPath); err != nil {
		return CanonicalMigrationReport{}, fmt.Errorf("create pre-v8 backup: %w", err)
	}
	_ = os.Chmod(backupPath, 0o600)

	// canonical-v7 is already semantically canonical; v8 only introduces an
	// explicit FK-backed media-placement identity for Project/Article images.
	// The explicit migration therefore loads the v7 project payloads once,
	// resolves each historical image path to its MediaAsset ID, and rebuilds the
	// same database under canonical-v8. Runtime startup never performs this step.
	if hasFormat && format == legacyCanonicalV7Name {
		if err := db.ensureRelationalSchema(); err != nil {
			return CanonicalMigrationReport{}, fmt.Errorf("prepare v8 media placement schema: %w", err)
		}
		data, loadErr := db.loadDatabase()
		if loadErr != nil {
			return CanonicalMigrationReport{}, loadErr
		}
		st := &Store{path: path, sqlite: db, database: data}
		if st.ensureMediaAssetsLocked() {
			// IDs and technical metadata are now canonicalized in memory; the
			// rebuild below persists both parent MediaAssets and placements.
		}
		if err := bindProjectImageMediaIDs(&st.database); err != nil {
			return CanonicalMigrationReport{}, fmt.Errorf("bind v7 project images to media assets: %w", err)
		}
		if err := st.rebuildDatabaseLocked(); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := db.exec(`DELETE FROM schema_migrations`); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := db.execArgs(`INSERT INTO schema_migrations(version) VALUES (?)`, DatabaseSchemaVersion); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := db.validateCanonicalPayloads(); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := validateCanonicalDatabase(st.database); err != nil {
			return CanonicalMigrationReport{}, err
		}
		if err := db.quickCheck(); err != nil {
			return CanonicalMigrationReport{}, err
		}
		return CanonicalMigrationReport{SourceFormat: legacyCanonicalV7Name, TargetFormat: canonicalStorageName, DatabasePath: path, BackupPath: backupPath, Projects: len(st.database.Projects), Photographs: len(st.database.Photographs), Collections: len(st.database.Collections), Resources: len(st.database.Resources)}, nil
	}

	var data database
	groups := map[int64]string{}
	sourceFormat := format
	if hasFormat && strings.HasPrefix(format, "relational-v") {
		if _, err := db.migrateLegacyRelationalToV5(); err != nil {
			return CanonicalMigrationReport{}, fmt.Errorf("prepare legacy relational schema: %w", err)
		}
		if err := db.ensureRelationalSchema(); err != nil {
			return CanonicalMigrationReport{}, fmt.Errorf("prepare canonical tables: %w", err)
		}
		data, groups, err = db.loadLegacyRelationalDatabase()
		if err != nil {
			return CanonicalMigrationReport{}, err
		}
	} else {
		hasAppState, tableErr := db.tableExists("app_state")
		if tableErr != nil {
			return CanonicalMigrationReport{}, tableErr
		}
		if !hasAppState {
			return CanonicalMigrationReport{}, ErrCanonicalMigrationRequired
		}
		rows, readErr := db.queryTextRows(`SELECT payload FROM app_state WHERE id = 1`)
		if readErr != nil || len(rows) != 1 || len(rows[0]) != 1 {
			return CanonicalMigrationReport{}, errors.New("legacy app_state payload is missing")
		}
		data, groups, err = decodeLegacyDatabaseJSON([]byte(sqliteString(rows[0][0])))
		if err != nil {
			return CanonicalMigrationReport{}, fmt.Errorf("decode legacy app_state: %w", err)
		}
		sourceFormat = "app-state"
		if err := db.ensureRelationalSchema(); err != nil {
			return CanonicalMigrationReport{}, err
		}
	}

	st := &Store{path: path, sqlite: db, database: data}
	if err := st.canonicalizeImportedDatabase(groups); err != nil {
		return CanonicalMigrationReport{}, err
	}
	if err := st.rebuildDatabaseLocked(); err != nil {
		return CanonicalMigrationReport{}, err
	}
	// Cut the cord: the canonical database retains no runtime migration payload
	// and only advertises the current canonical schema boundary.
	_ = db.exec(`DROP TABLE IF EXISTS app_state`)
	if err := db.exec(`DELETE FROM schema_migrations`); err != nil {
		return CanonicalMigrationReport{}, err
	}
	if err := db.execArgs(`INSERT INTO schema_migrations(version) VALUES (?)`, DatabaseSchemaVersion); err != nil {
		return CanonicalMigrationReport{}, err
	}
	if err := db.validateCanonicalPayloads(); err != nil {
		return CanonicalMigrationReport{}, err
	}
	if err := validateCanonicalDatabase(st.database); err != nil {
		return CanonicalMigrationReport{}, err
	}
	if err := db.quickCheck(); err != nil {
		return CanonicalMigrationReport{}, err
	}
	return CanonicalMigrationReport{
		SourceFormat: sourceFormat, TargetFormat: canonicalStorageName, DatabasePath: path, BackupPath: backupPath,
		Projects: len(st.database.Projects), Photographs: len(st.database.Photographs), Collections: len(st.database.Collections), Resources: len(st.database.Resources),
	}, nil
}

func migrateLegacyJSONFile(source string) (CanonicalMigrationReport, error) {
	contents, err := os.ReadFile(source)
	if err != nil {
		return CanonicalMigrationReport{}, err
	}
	data, groups, err := decodeLegacyDatabaseJSON(contents)
	if err != nil {
		return CanonicalMigrationReport{}, fmt.Errorf("decode legacy JSON database: %w", err)
	}
	target := strings.TrimSuffix(source, filepath.Ext(source)) + ".sqlite"
	if strings.EqualFold(filepath.Base(source), "database.json") {
		target = filepath.Join(filepath.Dir(source), "neworigami.sqlite")
	}
	if _, err := os.Stat(target); err == nil {
		return CanonicalMigrationReport{}, fmt.Errorf("migration target already exists: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return CanonicalMigrationReport{}, err
	}
	db, err := openSQLiteState(target)
	if err != nil {
		return CanonicalMigrationReport{}, err
	}
	st := &Store{path: target, sqlite: db, database: data}
	if err := st.canonicalizeImportedDatabase(groups); err != nil {
		_ = db.close()
		_ = os.Remove(target)
		return CanonicalMigrationReport{}, err
	}
	if err := st.rebuildDatabaseLocked(); err != nil {
		_ = db.close()
		_ = os.Remove(target)
		return CanonicalMigrationReport{}, err
	}
	if err := db.exec(`DELETE FROM schema_migrations`); err == nil {
		err = db.execArgs(`INSERT INTO schema_migrations(version) VALUES (?)`, DatabaseSchemaVersion)
	}
	if err == nil {
		err = validateCanonicalDatabase(st.database)
	}
	if err == nil {
		err = db.quickCheck()
	}
	_ = db.close()
	if err != nil {
		_ = os.Remove(target)
		return CanonicalMigrationReport{}, err
	}
	return CanonicalMigrationReport{SourceFormat: "json", TargetFormat: canonicalStorageName, DatabasePath: target, BackupPath: source, Projects: len(st.database.Projects), Photographs: len(st.database.Photographs), Collections: len(st.database.Collections), Resources: len(st.database.Resources)}, nil
}

func (s *Store) canonicalizeImportedDatabase(groups map[int64]string) error {
	for index := range s.database.ResourceRelationships {
		s.database.ResourceRelationships[index].Type = legacyRelationshipType(s.database.ResourceRelationships[index].Type)
	}
	for index := range s.database.ResourceMemberships {
		s.database.ResourceMemberships[index].Metadata = migrateLegacyCompositionMetadata(s.database.ResourceMemberships[index].Metadata)
	}
	// First pass establishes resource identities required by the group and House
	// migration steps. This function is migration-only; runtime startup never
	// repairs canonical data.
	s.repairAndNormalize()
	s.migrateLegacyGroupsLocked(groups)
	migrateLegacyHouseIDs(&s.database)
	for index := range s.database.Projects {
		migrateImportedProjectReferences(&s.database.Projects[index], s.database.Projects)
	}
	for index := range s.database.ProjectRevisions {
		migrateImportedProjectReferences(&s.database.ProjectRevisions[index].Snapshot, s.database.Projects)
		for membershipIndex := range s.database.ProjectRevisions[index].ContentMemberships {
			s.database.ProjectRevisions[index].ContentMemberships[membershipIndex].Metadata = migrateLegacyCompositionMetadata(s.database.ProjectRevisions[index].ContentMemberships[membershipIndex].Metadata)
		}
	}
	s.repairAndNormalize()
	if err := validateCanonicalDatabase(s.database); err != nil {
		return fmt.Errorf("canonicalize imported database: %w", err)
	}
	return nil
}

func migrateImportedProjectReferences(project *Project, projects []Project) {
	if project == nil {
		return
	}
	project.Text = migrateLegacyProjectReferences(project.Text, projects)
	project.Description = migrateLegacyProjectReferences(project.Description, projects)
	if project.PublishedVersion == nil {
		return
	}
	project.PublishedVersion.Text = migrateLegacyProjectReferences(project.PublishedVersion.Text, projects)
	project.PublishedVersion.Description = migrateLegacyProjectReferences(project.PublishedVersion.Description, projects)
	for index := range project.PublishedVersion.ContentMemberships {
		project.PublishedVersion.ContentMemberships[index].Metadata = migrateLegacyCompositionMetadata(project.PublishedVersion.ContentMemberships[index].Metadata)
	}
}

func (s *sqliteState) loadLegacyRelationalDatabase() (database, map[int64]string, error) {
	db, err := s.loadDatabase()
	if err != nil {
		return database{}, nil, fmt.Errorf("load legacy relational database: %w", err)
	}
	groups := map[int64]string{}
	rows, err := s.queryTextRows(`SELECT payload_json FROM projects ORDER BY row_order, id`)
	if err != nil {
		return database{}, nil, err
	}
	db.Projects = make([]Project, 0, len(rows))
	for _, row := range rows {
		decoded, err := decodeLegacyProject([]byte(sqliteString(row[0])))
		if err != nil {
			return database{}, nil, err
		}
		db.Projects = append(db.Projects, decoded.Project)
		if decoded.Group != "" {
			groups[decoded.Project.ID] = decoded.Group
		}
	}
	rows, err = s.queryTextRows(`SELECT payload_json FROM exhibitions ORDER BY row_order, id`)
	if err != nil {
		return database{}, nil, err
	}
	db.Exhibitions = make([]Exhibition, 0, len(rows))
	for _, row := range rows {
		exhibition, err := decodeLegacyExhibition([]byte(sqliteString(row[0])))
		if err != nil {
			return database{}, nil, err
		}
		db.Exhibitions = append(db.Exhibitions, exhibition)
	}
	rows, err = s.queryTextRows(`SELECT payload_json FROM project_revisions ORDER BY row_order, id`)
	if err != nil {
		return database{}, nil, err
	}
	db.ProjectRevisions = make([]ProjectRevision, 0, len(rows))
	for _, row := range rows {
		revision, err := decodeLegacyProjectRevision([]byte(sqliteString(row[0])))
		if err != nil {
			return database{}, nil, err
		}
		db.ProjectRevisions = append(db.ProjectRevisions, revision)
	}
	// Publication columns are more authoritative than old payload status fields.
	publicationRows, err := s.queryTextRows(`SELECT resource_id, lifecycle, visibility, availability, publish_at, unpublish_at, published_at, archived_at FROM resource_publication`)
	if err == nil {
		byResource := map[string]PublicationState{}
		for _, row := range publicationRows {
			byResource[sqliteString(row[0])] = normalizePublicationState(PublicationState{Lifecycle: sqliteString(row[1]), Visibility: sqliteString(row[2]), Availability: sqliteString(row[3]), PublishAt: parseSQLiteTimePtr(row[4]), UnpublishAt: parseSQLiteTimePtr(row[5]), PublishedAt: parseSQLiteTimePtr(row[6]), ArchivedAt: parseSQLiteTimePtr(row[7])})
		}
		for index := range db.Projects {
			if state, ok := byResource[db.Projects[index].ResourceID]; ok {
				db.Projects[index].Publication = state
			}
		}
		for index := range db.Exhibitions {
			if state, ok := byResource[db.Exhibitions[index].ResourceID]; ok {
				db.Exhibitions[index].Publication = state
			}
		}
	}
	return db, groups, nil
}

func migrateLegacyProjectForArchive(project *Project, projects []Project) {
	if project == nil {
		return
	}
	if strings.EqualFold(strings.TrimSpace(project.Type), "Collection") {
		project.Type = ProjectTypePhotographic
	}
	project.PresentationProfile = legacyPresentationProfile(project.PresentationProfile, "")
	project.AlternatePresentations = migrateLegacyPresentationList(project.AlternatePresentations)
	project.Text = migrateLegacyProjectReferences(project.Text, projects)
	project.Description = migrateLegacyProjectReferences(project.Description, projects)
	if project.PublishedVersion != nil {
		version := project.PublishedVersion
		if strings.EqualFold(strings.TrimSpace(version.Type), "Collection") {
			version.Type = ProjectTypePhotographic
		}
		version.PresentationProfile = legacyPresentationProfile(version.PresentationProfile, "")
		version.AlternatePresentations = migrateLegacyPresentationList(version.AlternatePresentations)
		version.Text = migrateLegacyProjectReferences(version.Text, projects)
		version.Description = migrateLegacyProjectReferences(version.Description, projects)
		if !publicationStatePresent(version.Publication) {
			version.Publication = normalizePublicationState(PublicationState{Lifecycle: LifecyclePublished, Visibility: VisibilityPublic})
		}
		for index := range version.ContentMemberships {
			version.ContentMemberships[index].Metadata = migrateLegacyCompositionMetadata(version.ContentMemberships[index].Metadata)
		}
	}
}

// MigrateContentExport converts an older JSON content-export document into the
// current canonical archive shape without teaching RestoreContent about old
// archive versions.
func MigrateContentExport(contents []byte) (ContentExport, error) {
	var export ContentExport
	if err := json.Unmarshal(contents, &export); err != nil {
		return ContentExport{}, err
	}
	if export.Version == ContentExportVersion {
		if err := ValidateContentExport(export); err != nil {
			return ContentExport{}, err
		}
		return export, nil
	}
	if export.Version < 1 || export.Version >= ContentExportVersion {
		return ContentExport{}, fmt.Errorf("unsupported legacy export version %d", export.Version)
	}
	// Versions 8-11 already carry enough of the canonical ontology. Earlier archives do
	// not have enough information to reconstruct it safely in isolation and must
	// be restored by 6.2 first, then exported again before this cutover.
	if export.Version < 8 {
		return ContentExport{}, fmt.Errorf("export version %d predates the resource graph; restore it with Flowerpress 6.2 and re-export before v7 migration", export.Version)
	}
	// Decode historical Project/Exhibition payloads through the migration-only
	// envelopes before current structs can discard removed fields such as
	// status or collection_view. Runtime restore never performs this step.
	var raw struct {
		Projects    []json.RawMessage `json:"projects"`
		Exhibitions []json.RawMessage `json:"exhibitions"`
	}
	if err := json.Unmarshal(contents, &raw); err != nil {
		return ContentExport{}, err
	}
	legacyGroups := map[int64]string{}
	if len(raw.Projects) == len(export.Projects) {
		for index, payload := range raw.Projects {
			decoded, err := decodeLegacyProject(payload)
			if err != nil {
				return ContentExport{}, fmt.Errorf("decode legacy archive project %d: %w", index, err)
			}
			export.Projects[index] = decoded.Project
			if decoded.Group != "" {
				legacyGroups[decoded.Project.ID] = decoded.Group
			}
		}
	}
	if len(raw.Exhibitions) == len(export.Exhibitions) {
		for index, payload := range raw.Exhibitions {
			exhibition, err := decodeLegacyExhibition(payload)
			if err != nil {
				return ContentExport{}, fmt.Errorf("decode legacy archive exhibition %d: %w", index, err)
			}
			export.Exhibitions[index] = exhibition
		}
	}
	for index := range export.Projects {
		migrateLegacyProjectForArchive(&export.Projects[index], export.Projects)
	}
	for index := range export.ResourceRelationships {
		export.ResourceRelationships[index].Type = legacyRelationshipType(export.ResourceRelationships[index].Type)
	}
	for index := range export.ResourceMemberships {
		export.ResourceMemberships[index].Metadata = migrateLegacyCompositionMetadata(export.ResourceMemberships[index].Metadata)
	}
	// The removed Project.group field was an owner-side organizational hint.
	// Preserve it exactly once by materializing canonical Collections and
	// collection_member graph rows in the migrated archive; current restore
	// never knows that the field existed.
	if len(legacyGroups) > 0 {
		graph := database{
			Projects:            append([]Project(nil), export.Projects...),
			Collections:         append([]Collection(nil), export.Collections...),
			Resources:           append([]Resource(nil), export.Resources...),
			ResourceMemberships: append([]ResourceMembership(nil), export.ResourceMemberships...),
		}
		resetDatabaseCounters(&graph)
		st := &Store{database: graph}
		st.migrateLegacyGroupsLocked(legacyGroups)
		export.Collections = st.database.Collections
		export.Resources = st.database.Resources
		export.ResourceMemberships = st.database.ResourceMemberships
	}
	house := database{Resources: export.Resources, HouseNodeSettings: export.HouseNodeSettings, HouseEdgeSettings: export.HouseEdgeSettings, HouseOrbitSettings: export.HouseOrbitSettings}
	migrateLegacyHouseIDs(&house)
	export.HouseNodeSettings = house.HouseNodeSettings
	export.HouseEdgeSettings = house.HouseEdgeSettings
	export.HouseOrbitSettings = house.HouseOrbitSettings
	export.Version = ContentExportVersion
	integrity, err := archiveIntegrity(exportOntologySnapshot(export))
	if err != nil {
		return ContentExport{}, err
	}
	export.Integrity = integrity
	if err := ValidateContentExport(export); err != nil {
		return ContentExport{}, err
	}
	return export, nil
}
