package store

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// Material is stored bytes and the facts derived from them. It is never
// edited; renditions and meaning live elsewhere.
type Material struct {
	SHA          string            `json:"sha"`
	MIME         string            `json:"mime"`
	Size         int64             `json:"size"`
	Width        int               `json:"width,omitempty"`
	Height       int               `json:"height,omitempty"`
	DurationMS   int64             `json:"duration_ms,omitempty"`
	Frames       int               `json:"frames,omitempty"`
	Pages        int               `json:"pages,omitempty"`
	Orientation  int               `json:"orientation,omitempty"`
	EXIF         map[string]string `json:"exif,omitempty"`
	OriginalName string            `json:"original_name,omitempty"`
	Title        string            `json:"title,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	Renditions   []Rendition       `json:"renditions,omitempty"`
	Uses         int               `json:"uses"`
}

// Rendition is one derivative of a material.
type Rendition struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	MIME      string    `json:"mime,omitempty"`
	Ext       string    `json:"ext,omitempty"`
	Width     int       `json:"width,omitempty"`
	Height    int       `json:"height,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

const materialColumns = `sha, mime, size, width, height, duration_ms, frames, pages, orientation, exif, original_name, title, created_at,
	(SELECT count(*) FROM links WHERE links.sha = materials.sha) + (SELECT count(*) FROM owner WHERE owner.avatar = materials.sha)`

func scanMaterial(row []any) (Material, error) {
	var m Material
	var exif string
	if err := sqlite.Scan(row, &m.SHA, &m.MIME, &m.Size, &m.Width, &m.Height, &m.DurationMS, &m.Frames, &m.Pages, &m.Orientation, &exif, &m.OriginalName, &m.Title, &m.CreatedAt, &m.Uses); err != nil {
		return m, err
	}
	if exif != "" && exif != "{}" {
		_ = json.Unmarshal([]byte(exif), &m.EXIF)
	}
	return m, nil
}

// PutMaterial records a material if it's new and reports whether it was.
func (s *Store) PutMaterial(m Material) (bool, error) {
	if m.Orientation == 0 {
		m.Orientation = 1
	}
	exif := "{}"
	if len(m.EXIF) > 0 {
		exif = mustJSON(m.EXIF)
	}
	err := s.db.Exec(`INSERT INTO materials(sha, mime, size, width, height, duration_ms, frames, pages, orientation, exif, original_name, title, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(sha) DO NOTHING`,
		m.SHA, m.MIME, m.Size, m.Width, m.Height, m.DurationMS, m.Frames, m.Pages, m.Orientation, exif, m.OriginalName, m.Title, s.Now())
	if err != nil {
		return false, err
	}
	return s.db.Changes() > 0, nil
}

// GetMaterial returns one material with its renditions.
func (s *Store) GetMaterial(sha string) (Material, error) {
	row, err := s.db.QueryRow(`SELECT `+materialColumns+` FROM materials WHERE sha = ?`, strings.ToLower(sha))
	if errors.Is(err, sqlite.ErrNoRows) {
		return Material{}, ErrNotFound
	}
	if err != nil {
		return Material{}, err
	}
	m, err := scanMaterial(row)
	if err != nil {
		return m, err
	}
	m.Renditions, err = s.Renditions(m.SHA)
	return m, err
}

// ListMaterials returns every material, newest first, with renditions.
func (s *Store) ListMaterials() ([]Material, error) {
	rows, err := s.db.Query(`SELECT ` + materialColumns + ` FROM materials ORDER BY created_at DESC, sha`)
	if err != nil {
		return nil, err
	}
	renditions, err := s.allRenditions()
	if err != nil {
		return nil, err
	}
	out := make([]Material, 0, len(rows.Values))
	for _, row := range rows.Values {
		m, err := scanMaterial(row)
		if err != nil {
			return nil, err
		}
		m.Renditions = renditions[m.SHA]
		out = append(out, m)
	}
	return out, nil
}

// SetMaterialTitle names a material in the library (its bytes never change).
func (s *Store) SetMaterialTitle(sha, title string) error {
	title = strings.TrimSpace(title)
	if len(title) > 200 {
		return invalid("titles are at most 200 characters")
	}
	if err := s.db.Exec(`UPDATE materials SET title = ? WHERE sha = ?`, title, sha); err != nil {
		return err
	}
	if s.db.Changes() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMaterial removes an unused material's record. Callers then remove its files.
func (s *Store) DeleteMaterial(sha string) error {
	if row, err := s.db.QueryRow(`SELECT count(*) FROM published_materials WHERE sha = ?`, sha); err != nil {
		return err
	} else if row[0].(int64) > 0 {
		return invalid("a published version still shows this media; republish or unpublish it first")
	}
	err := s.db.Exec(`DELETE FROM materials WHERE sha = ?`, sha)
	if sqlite.IsConstraint(err) {
		return invalid("this media is still used; remove it from its resources first")
	}
	if err != nil {
		return err
	}
	if s.db.Changes() == 0 {
		return ErrNotFound
	}
	return nil
}

// MaterialUsers returns the nodes linking a material.
func (s *Store) MaterialUsers(sha string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT node_id FROM links WHERE sha = ?`, sha)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, row[0].(string))
	}
	return out, nil
}

// UnusedMaterials lists materials nothing links to (garbage collection).
func (s *Store) UnusedMaterials() ([]string, error) {
	rows, err := s.db.Query(`SELECT sha FROM materials m WHERE NOT EXISTS (SELECT 1 FROM links l WHERE l.sha = m.sha)
		AND NOT EXISTS (SELECT 1 FROM owner o WHERE o.avatar = m.sha)
		AND NOT EXISTS (SELECT 1 FROM published_materials p WHERE p.sha = m.sha)`)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, row[0].(string))
	}
	return out, nil
}

// Renditions returns a material's renditions.
func (s *Store) Renditions(sha string) ([]Rendition, error) {
	rows, err := s.db.Query(`SELECT name, status, mime, ext, width, height, size, error, updated_at FROM renditions WHERE sha = ? ORDER BY name`, sha)
	if err != nil {
		return nil, err
	}
	return scanRenditions(rows)
}

func scanRenditions(rows *sqlite.Rows) ([]Rendition, error) {
	out := make([]Rendition, 0, len(rows.Values))
	for _, row := range rows.Values {
		var r Rendition
		if err := sqlite.Scan(row[len(row)-9:], &r.Name, &r.Status, &r.MIME, &r.Ext, &r.Width, &r.Height, &r.Size, &r.Error, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) allRenditions() (map[string][]Rendition, error) {
	rows, err := s.db.Query(`SELECT sha, name, status, mime, ext, width, height, size, error, updated_at FROM renditions ORDER BY sha, name`)
	if err != nil {
		return nil, err
	}
	list, err := scanRenditions(rows)
	if err != nil {
		return nil, err
	}
	out := map[string][]Rendition{}
	for i, row := range rows.Values {
		sha := row[0].(string)
		out[sha] = append(out[sha], list[i])
	}
	return out, nil
}

// GetRendition returns one rendition.
func (s *Store) GetRendition(sha, name string) (Rendition, error) {
	rows, err := s.db.Query(`SELECT name, status, mime, ext, width, height, size, error, updated_at FROM renditions WHERE sha = ? AND name = ?`, sha, name)
	if err != nil {
		return Rendition{}, err
	}
	list, err := scanRenditions(rows)
	if err != nil {
		return Rendition{}, err
	}
	if len(list) == 0 {
		return Rendition{}, ErrNotFound
	}
	return list[0], nil
}

// PutRendition records a rendition's state.
func (s *Store) PutRendition(sha string, r Rendition) error {
	return s.db.Exec(`INSERT INTO renditions(sha, name, status, mime, ext, width, height, size, error, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(sha, name) DO UPDATE SET status = excluded.status, mime = excluded.mime, ext = excluded.ext, width = excluded.width,
		height = excluded.height, size = excluded.size, error = excluded.error, updated_at = excluded.updated_at`,
		sha, r.Name, r.Status, r.MIME, r.Ext, r.Width, r.Height, r.Size, r.Error, s.Now())
}

// Jobs: a durable queue of work for the media worker.

// Job is one queued unit of work.
type Job struct {
	ID       int64
	Kind     string
	Subject  string
	Attempts int
}

// Enqueue adds a job unless the same one is already queued.
func (s *Store) Enqueue(kind, subject string) error {
	return s.db.Exec(`INSERT INTO jobs(kind, subject, created_at) VALUES (?, ?, ?) ON CONFLICT(kind, subject) DO NOTHING`, kind, subject, s.Now())
}

// NextJob returns the oldest job with fewer than max attempts.
func (s *Store) NextJob(max int) (Job, bool, error) {
	row, err := s.db.QueryRow(`SELECT id, kind, subject, attempts FROM jobs WHERE attempts < ? ORDER BY id LIMIT 1`, max)
	if errors.Is(err, sqlite.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	var j Job
	return j, true, sqlite.Scan(row, &j.ID, &j.Kind, &j.Subject, &j.Attempts)
}

// FinishJob removes a done job, or records a failure for a retry.
func (s *Store) FinishJob(id int64, failure error) error {
	if failure == nil {
		return s.db.Exec(`DELETE FROM jobs WHERE id = ?`, id)
	}
	return s.db.Exec(`UPDATE jobs SET attempts = attempts + 1, error = ? WHERE id = ?`, failure.Error(), id)
}

// PendingJobs counts queued jobs.
func (s *Store) PendingJobs() (int, error) {
	row, err := s.db.QueryRow(`SELECT count(*) FROM jobs`)
	if err != nil {
		return 0, err
	}
	return int(row[0].(int64)), nil
}
