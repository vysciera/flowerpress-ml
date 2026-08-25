package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// DatabaseOperationalStatus exposes the small set of SQLite runtime facts that
// are useful for operating Flowerpress. It intentionally avoids leaking SQL or
// filesystem paths through the HTTP layer.
type DatabaseOperationalStatus struct {
	JournalMode              string         `json:"journal_mode"`
	Synchronous              string         `json:"synchronous"`
	ForeignKeys              bool           `json:"foreign_keys"`
	BusyTimeoutMS            int64          `json:"busy_timeout_ms"`
	WALAutoCheckpointPages   int64          `json:"wal_autocheckpoint_pages"`
	PageSizeBytes            int64          `json:"page_size_bytes"`
	PageCount                int64          `json:"page_count"`
	FreelistPages            int64          `json:"freelist_pages"`
	DatabaseBytes            int64          `json:"database_bytes"`
	WALBytes                 int64          `json:"wal_bytes"`
	SHMBytes                 int64          `json:"shm_bytes"`
	ForeignKeyViolations     int            `json:"foreign_key_violations"`
	IncrementalWrites        int64          `json:"incremental_writes"`
	FullRebuilds             int64          `json:"full_rebuilds"`
	LastWriteMS              float64        `json:"last_write_ms"`
	MaxWriteMS               float64        `json:"max_write_ms"`
	AverageWriteMS           float64        `json:"average_write_ms"`
	LastCheckpointAt         *time.Time     `json:"last_checkpoint_at,omitempty"`
	LastMaintenanceAt        *time.Time     `json:"last_maintenance_at,omitempty"`
	LastMaintenanceOperation string         `json:"last_maintenance_operation,omitempty"`
	TableCounts              map[string]int `json:"table_counts"`
}

type DatabaseMaintenanceResult struct {
	Operation      string                    `json:"operation"`
	CompletedAt    time.Time                 `json:"completed_at"`
	CheckpointBusy int64                     `json:"checkpoint_busy,omitempty"`
	WALPages       int64                     `json:"wal_pages,omitempty"`
	Checkpointed   int64                     `json:"checkpointed_pages,omitempty"`
	Status         DatabaseOperationalStatus `json:"status"`
}

func (s *sqliteState) scalarText(statement string) (string, error) {
	rows, err := s.queryTextRows(statement)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 || len(rows[0]) == 0 {
		return "", nil
	}
	return sqliteString(rows[0][0]), nil
}

func (s *sqliteState) scalarInt64(statement string) (int64, error) {
	value, err := s.scalarText(statement)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return sqliteInt64(&value), nil
}

func fileSizeOrZero(path string) int64 {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

func (s *sqliteState) operationalStatus() (DatabaseOperationalStatus, error) {
	var out DatabaseOperationalStatus
	var err error
	if out.JournalMode, err = s.scalarText(`PRAGMA journal_mode`); err != nil {
		return out, err
	}
	if out.Synchronous, err = s.scalarText(`PRAGMA synchronous`); err != nil {
		return out, err
	}
	foreignKeys, err := s.scalarInt64(`PRAGMA foreign_keys`)
	if err != nil {
		return out, err
	}
	out.ForeignKeys = foreignKeys != 0
	if out.BusyTimeoutMS, err = s.scalarInt64(`PRAGMA busy_timeout`); err != nil {
		return out, err
	}
	if out.WALAutoCheckpointPages, err = s.scalarInt64(`PRAGMA wal_autocheckpoint`); err != nil {
		return out, err
	}
	if out.PageSizeBytes, err = s.scalarInt64(`PRAGMA page_size`); err != nil {
		return out, err
	}
	if out.PageCount, err = s.scalarInt64(`PRAGMA page_count`); err != nil {
		return out, err
	}
	if out.FreelistPages, err = s.scalarInt64(`PRAGMA freelist_count`); err != nil {
		return out, err
	}
	out.DatabaseBytes = fileSizeOrZero(s.path)
	out.WALBytes = fileSizeOrZero(s.path + "-wal")
	out.SHMBytes = fileSizeOrZero(s.path + "-shm")
	violations, err := s.foreignKeyViolations()
	if err != nil {
		return out, err
	}
	out.ForeignKeyViolations = len(violations)
	out.IncrementalWrites = s.incrementalSaveCount
	out.FullRebuilds = s.fullSaveCount
	out.LastWriteMS = float64(s.lastIncrementalDuration) / float64(time.Millisecond)
	out.MaxWriteMS = float64(s.maxIncrementalDuration) / float64(time.Millisecond)
	if s.incrementalSaveCount > 0 {
		out.AverageWriteMS = float64(s.totalIncrementalDuration) / float64(time.Millisecond) / float64(s.incrementalSaveCount)
	}
	if !s.lastCheckpointAt.IsZero() {
		value := s.lastCheckpointAt
		out.LastCheckpointAt = &value
	}
	if !s.lastMaintenanceAt.IsZero() {
		value := s.lastMaintenanceAt
		out.LastMaintenanceAt = &value
	}
	out.LastMaintenanceOperation = s.lastMaintenanceOperation
	out.TableCounts = map[string]int{}
	for _, table := range []string{"users", "resources", "resource_publication", "projects", "exhibitions", "photographs", "collections", "media_assets", "resource_relationships", "resource_memberships", "project_revisions", "about_revisions", "review_links", "audit_log"} {
		count, err := s.scalarInt64(`SELECT COUNT(*) FROM ` + table)
		if err != nil {
			return out, err
		}
		out.TableCounts[table] = int(count)
	}
	return out, nil
}

func (s *sqliteState) checkpoint(mode string) (busy, walPages, checkpointed int64, err error) {
	mode = strings.ToUpper(strings.TrimSpace(mode))
	switch mode {
	case "PASSIVE", "FULL", "RESTART", "TRUNCATE":
	default:
		return 0, 0, 0, errors.New("invalid WAL checkpoint mode")
	}
	rows, err := s.queryTextRows(`PRAGMA wal_checkpoint(` + mode + `)`)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(rows) > 0 && len(rows[0]) >= 3 {
		busy = sqliteInt64(rows[0][0])
		walPages = sqliteInt64(rows[0][1])
		checkpointed = sqliteInt64(rows[0][2])
	}
	s.lastCheckpointAt = time.Now().UTC()
	return busy, walPages, checkpointed, nil
}

func (s *Store) DatabaseStatus() (DatabaseOperationalStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sqlite.operationalStatus()
}

// RunDatabaseMaintenance provides deliberately bounded maintenance operations.
// VACUUM is explicit because it can take an exclusive amount of work on large
// archives; nothing invokes it automatically at startup.
func (s *Store) RunDatabaseMaintenance(operation string) (DatabaseMaintenanceResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	operation = strings.ToLower(strings.TrimSpace(operation))
	result := DatabaseMaintenanceResult{Operation: operation}
	var err error
	switch operation {
	case "check":
		err = s.sqlite.quickCheck()
		if err == nil {
			violations, fkErr := s.sqlite.foreignKeyViolations()
			if fkErr != nil {
				err = fkErr
			} else if len(violations) > 0 {
				err = fmt.Errorf("foreign-key check found %d violation(s)", len(violations))
			}
		}
	case "checkpoint":
		result.CheckpointBusy, result.WALPages, result.Checkpointed, err = s.sqlite.checkpoint("TRUNCATE")
		if err == nil && result.CheckpointBusy != 0 {
			err = errors.New("WAL checkpoint could not complete because the database is busy")
		}
	case "analyze":
		err = s.sqlite.exec(`ANALYZE`)
		if err == nil {
			err = s.sqlite.exec(`PRAGMA optimize`)
		}
	case "optimize":
		err = s.sqlite.exec(`PRAGMA optimize`)
	case "vacuum":
		if _, _, _, checkpointErr := s.sqlite.checkpoint("TRUNCATE"); checkpointErr != nil {
			return result, checkpointErr
		}
		err = s.sqlite.exec(`VACUUM`)
	default:
		return result, errors.New("unsupported database maintenance operation")
	}
	if err != nil {
		return result, err
	}
	now := time.Now().UTC()
	s.sqlite.lastMaintenanceAt = now
	s.sqlite.lastMaintenanceOperation = operation
	if metaErr := s.sqlite.execArgs(`INSERT INTO store_meta(key, value) VALUES ('last_database_maintenance', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, operation+"@"+now.Format(time.RFC3339Nano)); metaErr != nil {
		return result, metaErr
	}
	// Maintenance can legitimately write through WAL: ANALYZE/optimize update
	// SQLite statistics and the persisted maintenance marker above is itself a
	// small write. Finish every explicit maintenance action by checkpointing the
	// completed work into the main database and truncating WAL. A maintenance
	// button should not leave the database looking less settled than before it
	// was pressed.
	busy, walPages, checkpointed, checkpointErr := s.sqlite.checkpoint("TRUNCATE")
	if checkpointErr != nil {
		return result, checkpointErr
	}
	if operation != "checkpoint" {
		result.CheckpointBusy = busy
		result.WALPages = walPages
		result.Checkpointed = checkpointed
	}
	if busy != 0 {
		return result, errors.New("WAL checkpoint could not complete after database maintenance")
	}
	result.CompletedAt = now
	result.Status, err = s.sqlite.operationalStatus()
	return result, err
}
