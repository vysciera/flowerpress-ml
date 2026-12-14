package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// DatabaseStatus describes the database file.
type DatabaseStatus struct {
	Bytes       int64      `json:"bytes"`
	WALBytes    int64      `json:"wal_bytes"`
	PageSize    int64      `json:"page_size"`
	Pages       int64      `json:"pages"`
	FreePages   int64      `json:"free_pages"`
	JournalMode string     `json:"journal_mode"`
	Schema      int        `json:"schema"`
	LastRun     string     `json:"last_maintenance,omitempty"`
	LastRunAt   *time.Time `json:"last_maintenance_at,omitempty"`
}

// MaintenanceResult is what one maintenance operation did.
type MaintenanceResult struct {
	Operation    string         `json:"operation"`
	Message      string         `json:"message"`
	Violations   int            `json:"foreign_key_violations,omitempty"`
	Problems     []string       `json:"problems,omitempty"`
	WALFrames    int64          `json:"wal_frames,omitempty"`
	Checkpointed int64          `json:"checkpointed_frames,omitempty"`
	Before       DatabaseStatus `json:"before"`
	After        DatabaseStatus `json:"after"`
}

// MaintenanceOperations are the operations Maintain accepts, in the order
// the archive health page offers them.
var MaintenanceOperations = []string{"check", "checkpoint", "analyze", "optimize", "vacuum"}

func (s *Store) pragmaInt(name string) int64 {
	row, err := s.db.QueryRow(`PRAGMA ` + name)
	if err != nil || len(row) == 0 {
		return 0
	}
	v, _ := row[0].(int64)
	return v
}

// DatabaseStatus reports sizes, free pages and the last maintenance run.
func (s *Store) DatabaseStatus() DatabaseStatus {
	st := DatabaseStatus{PageSize: s.pragmaInt("page_size"), Pages: s.pragmaInt("page_count"),
		FreePages: s.pragmaInt("freelist_count"), Schema: s.SchemaVersion()}
	st.Bytes = st.PageSize * st.Pages
	if row, err := s.db.QueryRow(`PRAGMA journal_mode`); err == nil {
		st.JournalMode, _ = row[0].(string)
	}
	if s.path != "" {
		if info, err := os.Stat(s.path + "-wal"); err == nil {
			st.WALBytes = info.Size()
		}
	}
	var last struct {
		Operation string    `json:"operation"`
		At        time.Time `json:"at"`
	}
	if s.GetSetting("database.maintenance", &last) == nil && last.Operation != "" {
		st.LastRun, st.LastRunAt = last.Operation, &last.At
	}
	return st
}

func (s *Store) checkpoint() (frames, done int64, err error) {
	row, err := s.db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`)
	if err != nil {
		return 0, 0, err
	}
	busy, _ := row[0].(int64)
	frames, _ = row[1].(int64)
	done, _ = row[2].(int64)
	if busy != 0 {
		return frames, done, errors.New("the database is busy; the checkpoint couldn't finish")
	}
	return frames, done, nil
}

// Maintain runs one bounded maintenance operation:
//
//	check       full integrity check and foreign-key check (read-only)
//	checkpoint  write the WAL back into the database and truncate it
//	analyze     refresh the query planner's statistics
//	optimize    SQLite's own light optimisation
//	vacuum      rebuild the file, returning free pages to the disk
//
// Every operation but check ends with a checkpoint, so the database is left
// settled.
func (s *Store) Maintain(op string) (MaintenanceResult, error) {
	op = strings.ToLower(strings.TrimSpace(op))
	res := MaintenanceResult{Operation: op, Before: s.DatabaseStatus()}
	var err error
	switch op {
	case "check":
		var rows *sqlite.Rows
		if rows, err = s.db.Query(`PRAGMA integrity_check`); err == nil {
			for _, r := range rows.Values {
				if v, _ := r[0].(string); v != "ok" {
					res.Problems = append(res.Problems, v)
				}
			}
		}
		if err == nil {
			if rows, err = s.db.Query(`PRAGMA foreign_key_check`); err == nil {
				res.Violations = len(rows.Values)
				for i, r := range rows.Values {
					if i == 20 {
						break
					}
					res.Problems = append(res.Problems, fmt.Sprintf("foreign key: %v row %v refers to a missing %v", r[0], r[1], r[2]))
				}
			}
		}
		if err == nil {
			res.Message = "the database is sound"
			if len(res.Problems) > 0 {
				res.Message = fmt.Sprintf("%d problem(s) found", len(res.Problems))
			}
		}
	case "checkpoint":
		res.WALFrames, res.Checkpointed, err = s.checkpoint()
		res.Message = fmt.Sprintf("%d WAL frame(s) written back", res.Checkpointed)
	case "analyze":
		err = s.db.Exec(`ANALYZE; PRAGMA optimize;`)
		res.Message = "statistics refreshed"
	case "optimize":
		err = s.db.Exec(`PRAGMA optimize`)
		res.Message = "optimised"
	case "vacuum":
		if _, _, err = s.checkpoint(); err == nil {
			err = s.db.Exec(`VACUUM`)
		}
		res.Message = "database rebuilt"
	default:
		return res, invalid("unknown maintenance operation %q", op)
	}
	if err != nil {
		return res, err
	}
	if op != "check" {
		_ = s.PutSetting("database.maintenance", map[string]any{"operation": op, "at": s.Now()})
		frames, done, cerr := s.checkpoint()
		if cerr != nil {
			return res, cerr
		}
		if op != "checkpoint" {
			res.WALFrames, res.Checkpointed = frames, done
		}
		if op == "vacuum" {
			res.Message = fmt.Sprintf("database rebuilt; %d free page(s) returned", res.Before.FreePages)
		}
	}
	res.After = s.DatabaseStatus()
	return res, nil
}

// RebuildReferences re-derives every node's references edges from its text.
// It returns how many derived edges changed in number.
func (s *Store) RebuildReferences() (before, after int, err error) {
	count := func(q querier) int {
		row, err := q.QueryRow(`SELECT count(*) FROM edges WHERE kind = 'references' AND derived = 1`)
		if err != nil {
			return 0
		}
		n, _ := row[0].(int64)
		return int(n)
	}
	err = s.db.Tx(func(tx *sqlite.Tx) error {
		before = count(tx)
		rows, err := tx.Query(`SELECT id, body FROM nodes`)
		if err != nil {
			return err
		}
		now := s.Now()
		for _, r := range rows.Values {
			id, _ := r[0].(string)
			body, _ := r[1].(string)
			if err := syncReferences(tx, id, body, now); err != nil {
				return err
			}
		}
		after = count(tx)
		return nil
	})
	return before, after, err
}

// RequeueRenders resets the renditions of the given materials and queues
// them for rendering again, clearing any exhausted attempts.
func (s *Store) RequeueRenders(shas []string) error {
	return s.db.Tx(func(tx *sqlite.Tx) error {
		for _, sha := range shas {
			if err := tx.Exec(`DELETE FROM renditions WHERE sha = ?`, sha); err != nil {
				return err
			}
			if err := tx.Exec(`DELETE FROM jobs WHERE kind = 'render' AND subject = ?`, sha); err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO jobs(kind, subject, created_at) VALUES ('render', ?, ?)`, sha, s.Now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// QueuedRenders lists materials with a render job still able to run.
func (s *Store) QueuedRenders(maxAttempts int) (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT subject FROM jobs WHERE kind = 'render' AND attempts < ?`, maxAttempts)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, r := range rows.Values {
		v, _ := r[0].(string)
		out[v] = true
	}
	return out, nil
}
