package store

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"neworigami/internal/sqlite"
)

// Summary counts what an archive holds.
type Summary struct {
	Owner     string         `json:"owner"`
	Nodes     map[string]int `json:"nodes"`
	Published int            `json:"published"`
	Materials int            `json:"materials"`
	Bytes     int64          `json:"bytes"`
	Edges     int            `json:"edges"`
}

// Summary counts nodes by kind, published nodes, materials and edges.
func (s *Store) Summary() (Summary, error) {
	sum := Summary{Nodes: map[string]int{}}
	if o, err := s.GetOwner(); err == nil {
		sum.Owner = o.Username
	}
	rows, err := s.db.Query(`SELECT kind, count(*) FROM nodes GROUP BY kind`)
	if err != nil {
		return sum, err
	}
	for _, r := range rows.Values {
		k, _ := r[0].(string)
		n, _ := r[1].(int64)
		sum.Nodes[k] = int(n)
	}
	one := func(q string) int64 {
		row, err := s.db.QueryRow(q)
		if err != nil {
			return 0
		}
		n, _ := row[0].(int64)
		return n
	}
	sum.Published = int(one(`SELECT count(*) FROM published`))
	sum.Materials = int(one(`SELECT count(*) FROM materials`))
	sum.Bytes = one(`SELECT coalesce(sum(size), 0) FROM materials`)
	sum.Edges = int(one(`SELECT count(*) FROM edges`))
	return sum, nil
}

// MaterialSHAs lists every material.
func (s *Store) MaterialSHAs() ([]string, error) {
	rows, err := s.db.Query(`SELECT sha FROM materials ORDER BY sha`)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, r := range rows.Values {
		v, _ := r[0].(string)
		out = append(out, v)
	}
	return out, nil
}

// ErrHasOwner refuses an import into an archive that already has an owner.
var ErrHasOwner = errors.New("this archive already has an owner; imports are only possible before registration")

// importSkipped tables are emptied, not copied: renditions and jobs are
// rebuilt from the originals.
var importSkipped = []string{"renditions", "jobs"}

// ImportFrom replaces this database's contents with those of the database
// at path, which must already be at this build's schema (open it with Open
// first). It refuses once an owner exists. Rendering is queued afresh.
func (s *Store) ImportFrom(path string) error {
	if s.HasOwner() {
		return ErrHasOwner
	}
	if err := s.db.Exec(`ATTACH DATABASE ? AS imp`, path); err != nil {
		return err
	}
	defer s.db.Exec(`DETACH DATABASE imp`)
	row, err := s.db.QueryRow(`PRAGMA imp.user_version`)
	if err != nil {
		return err
	}
	if v, _ := row[0].(int64); int(v) != s.SchemaVersion() {
		return fmt.Errorf("the imported database is at schema %d, not %d", v, s.SchemaVersion())
	}
	if row, err := s.db.QueryRow(`SELECT count(*) FROM imp.owner`); err != nil {
		return err
	} else if n, _ := row[0].(int64); n == 0 {
		return invalid("the archive has no owner")
	}
	return s.db.Tx(func(tx *sqlite.Tx) error {
		if s.hasOwner(tx) {
			return ErrHasOwner
		}
		if err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		tables, err := tx.Query(`SELECT name FROM main.sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
		if err != nil {
			return err
		}
		for _, t := range tables.Values {
			name, _ := t[0].(string)
			if err := tx.Exec(`DELETE FROM main."` + name + `"`); err != nil {
				return err
			}
			if slices.Contains(importSkipped, name) {
				continue
			}
			info, err := tx.Query(`SELECT name FROM pragma_table_info(?, 'main')`, name)
			if err != nil {
				return err
			}
			cols := make([]string, 0, len(info.Values))
			for _, c := range info.Values {
				col, _ := c[0].(string)
				cols = append(cols, `"`+col+`"`)
			}
			list := strings.Join(cols, ", ")
			if err := tx.Exec(`INSERT INTO main."` + name + `" (` + list + `) SELECT ` + list + ` FROM imp."` + name + `"`); err != nil {
				return fmt.Errorf("copy %s: %w", name, err)
			}
		}
		now := s.Now()
		return tx.Exec(`INSERT INTO jobs(kind, subject, created_at) SELECT 'render', sha, ? FROM materials WHERE mime LIKE 'image/%' OR mime LIKE 'audio/%'`, now)
	})
}

func (s *Store) hasOwner(q querier) bool {
	row, err := q.QueryRow(`SELECT count(*) FROM owner`)
	if err != nil {
		return false
	}
	n, _ := row[0].(int64)
	return n > 0
}
