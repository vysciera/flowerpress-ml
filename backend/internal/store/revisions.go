package store

import (
	"encoding/json"
	"errors"
	"time"

	"neworigami/internal/sqlite"
)

// Content is a node's content at one revision: its own fields, its ordered
// items and its material links. Publication state is not part of it.
type Content struct {
	Kind       string        `json:"kind"`
	Form       string        `json:"form"`
	Key        string        `json:"key"`
	Slug       string        `json:"slug,omitempty"`
	Title      string        `json:"title"`
	Summary    string        `json:"summary"`
	Body       string        `json:"body"`
	Date       string        `json:"date"`
	Attributes Attributes    `json:"attributes"`
	Cover      string        `json:"cover,omitempty"`
	Items      []ContentItem `json:"items,omitempty"`
	Links      []Link        `json:"links,omitempty"`
}

func readContent(q querier, id string) (Content, error) {
	n, err := getNode(q, `id = ?`, id)
	if err != nil {
		return Content{}, err
	}
	c := Content{Kind: n.Kind, Form: n.Form, Key: n.Key, Slug: n.Slug, Title: n.Title, Summary: n.Summary,
		Body: n.Body, Date: n.Date, Attributes: n.Attributes, Cover: n.Cover}
	edges, err := contents(q, id)
	if err != nil {
		return c, err
	}
	for _, e := range edges {
		c.Items = append(c.Items, ContentItem{Target: e.Target, Joined: e.Joined, Context: e.Context, Visibility: e.Visibility})
	}
	c.Links, err = links(q, id)
	return c, err
}

const revisionsKept = 100

func (s *Store) recordRevision(tx *sqlite.Tx, id, note string) error {
	c, err := readContent(tx, id)
	if err != nil {
		return err
	}
	snapshot := mustJSON(c)
	row, err := tx.QueryRow(`SELECT COALESCE(MAX(number), 0), COALESCE((SELECT snapshot FROM revisions WHERE node_id = ?1 ORDER BY number DESC LIMIT 1), '') FROM revisions WHERE node_id = ?1`, id)
	if err != nil {
		return err
	}
	last, previous := row[0].(int64), row[1].(string)
	if previous == snapshot {
		return nil // nothing changed: no new revision
	}
	if len(note) > 200 {
		note = note[:200]
	}
	if err := tx.Exec(`INSERT INTO revisions(node_id, number, snapshot, note, created_at) VALUES (?, ?, ?, ?, ?)`, id, last+1, snapshot, note, s.Now()); err != nil {
		return err
	}
	// Keep the newest revisions and the published one.
	return tx.Exec(`DELETE FROM revisions WHERE node_id = ?1 AND number <= ?2 - ?3
		AND number <> COALESCE((SELECT published_revision FROM nodes WHERE id = ?1), 0)`, id, last+1, revisionsKept)
}

// Revision is one stored revision.
type Revision struct {
	Number    int64     `json:"number"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	Published bool      `json:"published"`
	Content   *Content  `json:"content,omitempty"`
}

// Revisions lists a node's revisions, newest first, without their content.
func (s *Store) Revisions(id string) ([]Revision, error) {
	rows, err := s.db.Query(`SELECT r.number, r.note, r.created_at, r.number = COALESCE(n.published_revision, 0)
		FROM revisions r JOIN nodes n ON n.id = r.node_id WHERE r.node_id = ? ORDER BY r.number DESC`, id)
	if err != nil {
		return nil, err
	}
	out := make([]Revision, 0, len(rows.Values))
	for _, row := range rows.Values {
		var r Revision
		if err := sqlite.Scan(row, &r.Number, &r.Note, &r.CreatedAt, &r.Published); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// GetRevision returns one revision with its content.
func (s *Store) GetRevision(id string, number int64) (Revision, error) {
	row, err := s.db.QueryRow(`SELECT r.number, r.note, r.created_at, r.number = COALESCE(n.published_revision, 0), r.snapshot
		FROM revisions r JOIN nodes n ON n.id = r.node_id WHERE r.node_id = ? AND r.number = ?`, id, number)
	if errors.Is(err, sqlite.ErrNoRows) {
		return Revision{}, ErrNotFound
	}
	if err != nil {
		return Revision{}, err
	}
	var r Revision
	var snapshot string
	if err := sqlite.Scan(row, &r.Number, &r.Note, &r.CreatedAt, &r.Published, &snapshot); err != nil {
		return r, err
	}
	r.Content = &Content{}
	return r, json.Unmarshal([]byte(snapshot), r.Content)
}

// RestoreRevision makes an earlier revision the working copy (as a new
// revision). Items and links whose targets or materials are gone are dropped.
func (s *Store) RestoreRevision(id string, number int64) (Node, error) {
	rev, err := s.GetRevision(id, number)
	if err != nil {
		return Node{}, err
	}
	c := rev.Content
	err = s.db.Tx(func(tx *sqlite.Tx) error {
		n, err := getNode(tx, `id = ?`, id)
		if err != nil {
			return err
		}
		n.Form, n.Title, n.Summary, n.Body, n.Date, n.Attributes = c.Form, c.Title, c.Summary, c.Body, c.Date, c.Attributes
		n.Cover = c.Cover
		if n.Cover != "" {
			if _, err := getNode(tx, `id = ?`, n.Cover); errors.Is(err, ErrNotFound) {
				n.Cover = ""
			}
		}
		if c.Slug != n.Slug {
			if taken, err := routeTaken(tx, c.Slug, id); err != nil {
				return err
			} else if !taken {
				n.Slug = c.Slug
			}
		}
		if err := s.validateNode(tx, &n); err != nil {
			return err
		}
		now := s.Now()
		if err := tx.Exec(`UPDATE nodes SET form = ?, slug = ?, title = ?, summary = ?, body = ?, date = ?, attributes = ?, cover = ?, updated_at = ? WHERE id = ?`,
			n.Form, nullable(n.Slug), n.Title, n.Summary, n.Body, n.Date, mustJSON(n.Attributes), nullable(n.Cover), now, id); err != nil {
			return err
		}
		var items []ContentItem
		for _, item := range c.Items {
			if _, err := getNode(tx, `id = ?`, item.Target); err == nil {
				items = append(items, item)
			}
		}
		if err := setContents(tx, id, items, now); err != nil {
			return err
		}
		var kept []LinkInput
		for _, l := range c.Links {
			if row, _ := tx.QueryRow(`SELECT 1 FROM materials WHERE sha = ?`, l.SHA); row != nil {
				kept = append(kept, LinkInput{Role: l.Role, SHA: l.SHA, Context: l.Context})
			}
		}
		if err := setLinks(tx, n, kept); err != nil {
			return err
		}
		if err := syncReferences(tx, id, n.Body, now); err != nil {
			return err
		}
		return s.recordRevision(tx, id, "restored revision")
	})
	if err != nil {
		return Node{}, err
	}
	return s.GetNode(id)
}
