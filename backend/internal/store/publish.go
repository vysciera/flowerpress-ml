package store

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// Published is the Witness copy of a node: the content locked at publication
// plus the node's live publication state.
type Published struct {
	Node     Node      // live row: lifecycle, visibility, schedule, password
	Revision int64     `json:"revision"`
	Content  Content   `json:"content"`
	At       time.Time `json:"published_at"`
}

// Publish locks the current working copy as what the Witness sees.
func (s *Store) Publish(id string) (Node, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		return s.publish(tx, id)
	})
	if err != nil {
		return Node{}, err
	}
	return s.GetNode(id)
}

func (s *Store) publish(tx *sqlite.Tx, id string) error {
	n, err := getNode(tx, `id = ?`, id)
	if err != nil {
		return err
	}
	if n.Kind == "photograph" {
		return invalid("photographs have no publication of their own; they are visible where a published resource shows them")
	}
	if err := publishable(tx, n); err != nil {
		return err
	}
	// Make sure the working copy is a recorded revision.
	if err := s.recordRevision(tx, id, ""); err != nil {
		return err
	}
	row, err := tx.QueryRow(`SELECT number, snapshot FROM revisions WHERE node_id = ? ORDER BY number DESC LIMIT 1`, id)
	if err != nil {
		return err
	}
	number, snapshot := row[0].(int64), row[1].(string)
	var c Content
	if err := json.Unmarshal([]byte(snapshot), &c); err != nil {
		return err
	}
	now := s.Now()
	if err := tx.Exec(`INSERT INTO published(node_id, revision, snapshot, published_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(node_id) DO UPDATE SET revision = excluded.revision, snapshot = excluded.snapshot, published_at = excluded.published_at`,
		id, number, snapshot, now); err != nil {
		return err
	}
	if err := tx.Exec(`DELETE FROM published_materials WHERE node_id = ?`, id); err != nil {
		return err
	}
	for _, l := range c.Links {
		if err := tx.Exec(`INSERT OR IGNORE INTO published_materials(node_id, sha) VALUES (?, ?)`, id, l.SHA); err != nil {
			return err
		}
	}
	if err := tx.Exec(`DELETE FROM published_members WHERE source = ?`, id); err != nil {
		return err
	}
	member := func(target, via string) error {
		return tx.Exec(`INSERT OR IGNORE INTO published_members(source, target, via) VALUES (?, ?, ?)`, id, target, via)
	}
	for _, item := range c.Items {
		if err := member(item.Target, "contains"); err != nil {
			return err
		}
	}
	if c.Cover != "" {
		if err := member(c.Cover, "cover"); err != nil {
			return err
		}
	}
	for _, key := range ReferencedKeys(c.Body) {
		target, err := getNode(tx, `key = ? OR slug = ? OR id = (SELECT node_id FROM node_aliases WHERE alias = ?)`, key, key, key)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if err := member(target.ID, "references"); err != nil {
			return err
		}
	}
	return tx.Exec(`UPDATE nodes SET lifecycle = 'published', published_revision = ?, publish_at = NULL,
		published_at = COALESCE(published_at, ?), archived_at = NULL, updated_at = ? WHERE id = ?`, number, now, now, id)
}

// publishable checks the rules a resource must meet to be shown.
func publishable(q querier, n Node) error {
	if strings.TrimSpace(n.Title) == "" && n.Kind != "artifact" {
		return invalid("give it a title before publishing")
	}
	if role, err := linkShortfall(q, n); err != nil {
		return err
	} else if role != "" {
		return invalid("add the %s media before publishing", role)
	}
	switch {
	case n.Kind == "article" && strings.TrimSpace(n.Body) == "":
		return invalid("an article needs text before publishing")
	case n.Kind == "project" && n.Form == "photographic":
		row, err := q.QueryRow(`SELECT count(*) FROM edges WHERE source = ? AND kind = 'contains'`, n.ID)
		if err != nil {
			return err
		}
		if row[0].(int64) == 0 {
			return invalid("a photographic project needs photographs before publishing")
		}
	}
	return nil
}

// Unpublish withdraws a node to draft; its working copy is kept.
func (s *Store) Unpublish(id string) (Node, error) {
	return s.withdraw(id, "draft")
}

// Archive withdraws a node and marks it archived.
func (s *Store) Archive(id string) (Node, error) {
	return s.withdraw(id, "archived")
}

func (s *Store) withdraw(id, lifecycle string) (Node, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		if _, err := getNode(tx, `id = ?`, id); err != nil {
			return err
		}
		now := s.Now()
		archived := any(nil)
		if lifecycle == "archived" {
			archived = now.UnixMilli()
		}
		if err := tx.Exec(`DELETE FROM published WHERE node_id = ?`, id); err != nil {
			return err
		}
		return tx.Exec(`UPDATE nodes SET lifecycle = ?, published_revision = NULL, unpublish_at = NULL, archived_at = ?, updated_at = ? WHERE id = ?`,
			lifecycle, archived, now, id)
	})
	if err != nil {
		return Node{}, err
	}
	return s.GetNode(id)
}

// ApplySchedules publishes drafts whose time has come and archives
// published nodes past their end. It returns the ids it changed.
func (s *Store) ApplySchedules() ([]string, error) {
	now := s.Now().UnixMilli()
	rows, err := s.db.Query(`SELECT id, lifecycle FROM nodes WHERE (lifecycle = 'draft' AND publish_at IS NOT NULL AND publish_at <= ?1)
		OR (lifecycle = 'published' AND unpublish_at IS NOT NULL AND unpublish_at <= ?1)`, now)
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, row := range rows.Values {
		id, lifecycle := row[0].(string), row[1].(string)
		var err error
		if lifecycle == "draft" {
			_, err = s.Publish(id)
		} else {
			_, err = s.Archive(id)
		}
		if IsValidation(err) {
			// Can't publish (e.g. missing media): drop the schedule so it isn't retried forever.
			_ = s.db.Exec(`UPDATE nodes SET publish_at = NULL WHERE id = ?`, id)
			s.Audit("schedule.failed", id, err.Error(), "")
			continue
		}
		if err != nil {
			return changed, err
		}
		changed = append(changed, id)
	}
	return changed, nil
}

// GetPublished returns the Witness copy of a node, or ErrNotFound when it
// has none. Callers still apply the membrane (visibility, schedule, password).
func (s *Store) GetPublished(id string) (Published, error) {
	n, err := s.GetNode(id)
	if err != nil {
		return Published{}, err
	}
	row, err := s.db.QueryRow(`SELECT revision, snapshot, published_at FROM published WHERE node_id = ?`, id)
	if errors.Is(err, sqlite.ErrNoRows) {
		return Published{}, ErrNotFound
	}
	if err != nil {
		return Published{}, err
	}
	p := Published{Node: n}
	var snapshot string
	if err := sqlite.Scan(row, &p.Revision, &snapshot, &p.At); err != nil {
		return p, err
	}
	return p, json.Unmarshal([]byte(snapshot), &p.Content)
}

// ListPublished returns every node with a Witness copy, optionally of one kind.
func (s *Store) ListPublished(kind string) ([]Published, error) {
	sql := `SELECT n.id FROM published p JOIN nodes n ON n.id = p.node_id`
	var args []any
	if kind != "" {
		sql += ` WHERE n.kind = ?`
		args = append(args, kind)
	}
	rows, err := s.db.Query(sql+` ORDER BY n.sort_order, n.date DESC, n.published_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Published, 0, len(rows.Values))
	for _, row := range rows.Values {
		p, err := s.GetPublished(row[0].(string))
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Showing returns the published nodes that show target (through contains,
// cover or references), for the membrane and backlinks.
func (s *Store) Showing(target string, via ...string) ([]string, error) {
	sql := `SELECT DISTINCT source FROM published_members WHERE target = ?`
	args := []any{target}
	if len(via) > 0 {
		sql += ` AND via IN (` + strings.TrimSuffix(strings.Repeat("?,", len(via)), ",") + `)`
		for _, v := range via {
			args = append(args, v)
		}
	}
	rows, err := s.db.Query(sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, row[0].(string))
	}
	return out, nil
}

// MaterialShowers returns the published nodes through which a material may
// reach the Witness: those that link it in their snapshot, and those that
// show a photograph whose subject it is.
func (s *Store) MaterialShowers(sha string) ([]string, error) {
	rows, err := s.db.Query(`SELECT node_id FROM published_materials WHERE sha = ?1
		UNION SELECT m.source FROM published_members m JOIN links l ON l.node_id = m.target WHERE l.sha = ?1 AND l.role = 'subject'`, sha)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, row := range rows.Values {
		out = append(out, row[0].(string))
	}
	return out, nil
}
