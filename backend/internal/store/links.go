package store

import (
	"encoding/json"
	"errors"
	"strings"

	"neworigami/internal/sqlite"
)

// Link ties a node to a material with a role.
type Link struct {
	Role     string          `json:"role"`
	Position int             `json:"position"`
	SHA      string          `json:"sha"`
	Context  json.RawMessage `json:"context,omitempty"`
}

// LinkInput is one link the owner sets.
type LinkInput struct {
	Role    string          `json:"role"`
	SHA     string          `json:"sha"`
	Context json.RawMessage `json:"context,omitempty"`
}

// Links returns a node's links in role and position order.
func (s *Store) Links(id string) ([]Link, error) { return links(s.db, id) }

func links(q querier, id string) ([]Link, error) {
	rows, err := q.Query(`SELECT role, position, sha, context FROM links WHERE node_id = ? ORDER BY role, position`, id)
	if err != nil {
		return nil, err
	}
	out := make([]Link, 0, len(rows.Values))
	for _, row := range rows.Values {
		var l Link
		var ctx string
		if err := sqlite.Scan(row, &l.Role, &l.Position, &l.SHA, &ctx); err != nil {
			return nil, err
		}
		if ctx != "" && ctx != "{}" {
			l.Context = json.RawMessage(ctx)
		}
		out = append(out, l)
	}
	return out, nil
}

// SetLinks replaces a node's links, checking them against its kind and form.
func (s *Store) SetLinks(id string, in []LinkInput) ([]Link, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		n, err := getNode(tx, `id = ?`, id)
		if err != nil {
			return err
		}
		if err := setLinks(tx, n, in); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE nodes SET updated_at = ? WHERE id = ?`, s.Now(), id); err != nil {
			return err
		}
		return s.recordRevision(tx, id, "media")
	})
	if err != nil {
		return nil, err
	}
	return s.Links(id)
}

func setLinks(tx *sqlite.Tx, n Node, in []LinkInput) error {
	rules := linkRules(n.Kind, n.Form)
	counts := map[string]int{}
	for _, l := range in {
		limit, ok := rules[l.Role]
		if !ok {
			return invalid("a %s %s takes no %s media", n.Form, n.Kind, l.Role)
		}
		counts[l.Role]++
		if counts[l.Role] > limit[1] {
			return invalid("a %s %s takes at most %d %s item(s)", n.Form, n.Kind, limit[1], l.Role)
		}
	}
	if err := tx.Exec(`DELETE FROM links WHERE node_id = ?`, n.ID); err != nil {
		return err
	}
	positions := map[string]int{}
	for _, l := range in {
		row, err := tx.QueryRow(`SELECT mime FROM materials WHERE sha = ?`, strings.ToLower(l.SHA))
		if errors.Is(err, sqlite.ErrNoRows) {
			return invalid("no such media %q", l.SHA)
		}
		if err != nil {
			return err
		}
		mime := row[0].(string)
		switch {
		case l.Role == "subject" && !strings.HasPrefix(mime, "image/"):
			return invalid("a subject must be an image")
		case l.Role == "audio" && !strings.HasPrefix(mime, "audio/"):
			return invalid("audio must be an audio file")
		}
		ctx, err := cleanContext(l.Context)
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO links(node_id, role, position, sha, context) VALUES (?, ?, ?, ?, ?)`,
			n.ID, l.Role, positions[l.Role], strings.ToLower(l.SHA), ctx); err != nil {
			return err
		}
		positions[l.Role]++
	}
	return nil
}

// LinkMinimums reports the first role whose minimum count isn't met, for
// publish checks.
func linkShortfall(q querier, n Node) (string, error) {
	rows, err := q.Query(`SELECT role, count(*) FROM links WHERE node_id = ? GROUP BY role`, n.ID)
	if err != nil {
		return "", err
	}
	have := map[string]int{}
	for _, row := range rows.Values {
		have[row[0].(string)] = int(row[1].(int64))
	}
	for role, limit := range linkRules(n.Kind, n.Form) {
		if have[role] < limit[0] {
			return role, nil
		}
	}
	return "", nil
}
