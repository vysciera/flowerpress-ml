package store

import "strings"

// migrateLegacyRelationalToV5 is migration-command-only code. It upgrades the
// old relational table shapes far enough for the explicit canonical importer to
// read them. Runtime Store.Open never calls it.
func (s *sqliteState) migrateLegacyRelationalToV5() (migrated bool, err error) {
	format, ok, err := s.storageFormat()
	if err != nil || !ok {
		return false, err
	}
	if format == "relational-v5" {
		return false, nil
	}
	if !strings.HasPrefix(format, "relational-v") {
		return false, nil
	}
	if format == "relational-v4" {
		if err = s.exec("BEGIN IMMEDIATE"); err != nil {
			return false, err
		}
		defer func() {
			if err != nil {
				_ = s.exec("ROLLBACK")
			}
		}()
		if err = s.ensureMediaOperationalColumns(); err != nil {
			return false, err
		}
		for _, statement := range []string{
			`CREATE INDEX IF NOT EXISTS idx_media_assets_sha256 ON media_assets(sha256)`,
			`UPDATE store_meta SET value = 'relational-v5' WHERE key = 'storage_format'`,
			`INSERT OR IGNORE INTO schema_migrations(version) VALUES (5)`,
		} {
			if err = s.exec(statement); err != nil {
				return false, err
			}
		}
		if err = s.exec("COMMIT"); err != nil {
			return false, err
		}
		return true, nil
	}

	if format != "relational-v2" && format != "relational-v3" {
		return false, nil
	}
	if err = s.exec("PRAGMA foreign_keys=OFF"); err != nil {
		return false, err
	}
	defer func() {
		_ = s.exec("PRAGMA legacy_alter_table=OFF")
		_ = s.exec("PRAGMA foreign_keys=ON")
	}()
	if err = s.exec("PRAGMA legacy_alter_table=ON"); err != nil {
		return false, err
	}
	if err = s.exec("BEGIN IMMEDIATE"); err != nil {
		return false, err
	}
	defer func() {
		if err != nil {
			_ = s.exec("ROLLBACK")
		}
	}()
	statements := []string{
		`ALTER TABLE projects RENAME TO projects_precanonical`,
		`CREATE TABLE projects (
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
		`INSERT INTO projects(id, resource_id, resource_name, slug, title, project_type, presentation_profile, sort_order, created_at, updated_at, row_order, payload_json)
		 SELECT id, resource_id, resource_name, slug, title, project_type, presentation_profile, sort_order, created_at, updated_at, row_order, payload_json FROM projects_precanonical`,
		`DROP TABLE projects_precanonical`,
		`CREATE INDEX idx_projects_slug ON projects(slug)`,
		`CREATE INDEX idx_projects_type ON projects(project_type)`,
		`ALTER TABLE exhibitions RENAME TO exhibitions_precanonical`,
		`CREATE TABLE exhibitions (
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
		`INSERT INTO exhibitions(id, resource_id, slug, title, starts_at, ends_at, created_at, updated_at, row_order, payload_json)
		 SELECT id, resource_id, slug, title, starts_at, ends_at, created_at, updated_at, row_order, payload_json FROM exhibitions_precanonical`,
		`DROP TABLE exhibitions_precanonical`,
		`CREATE INDEX idx_exhibitions_slug ON exhibitions(slug)`,
		`CREATE INDEX IF NOT EXISTS idx_media_assets_sha256 ON media_assets(sha256)`,
		`UPDATE store_meta SET value = 'relational-v5' WHERE key = 'storage_format'`,
		`INSERT OR IGNORE INTO schema_migrations(version) VALUES (4)`,
		`INSERT OR IGNORE INTO schema_migrations(version) VALUES (5)`,
	}
	for _, statement := range statements {
		if err = s.exec(statement); err != nil {
			return false, err
		}
	}
	if err = s.ensureMediaOperationalColumns(); err != nil {
		return false, err
	}
	if err = s.exec("COMMIT"); err != nil {
		return false, err
	}
	return true, nil
}
