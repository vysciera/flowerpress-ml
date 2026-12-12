package store

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// EdgeKinds are the five fixed kinds; behaviour follows the kind, meaning the label.
var EdgeKinds = []string{"contains", "precedes", "derives", "references", "relates"}

// Edge is a typed, optionally labelled link between two nodes.
type Edge struct {
	ID         int64           `json:"id"`
	Source     string          `json:"source"`
	Target     string          `json:"target"`
	Kind       string          `json:"kind"`
	Label      string          `json:"label,omitempty"`
	Directed   bool            `json:"directed,omitempty"`
	Position   int             `json:"position"`
	Joined     bool            `json:"joined,omitempty"`
	Context    json.RawMessage `json:"context,omitempty"`
	Visibility string          `json:"visibility"`
	Derived    bool            `json:"derived,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

const edgeColumns = `id, source, target, kind, label, directed, position, joined, context, visibility, derived, created_at`

func scanEdges(rows *sqlite.Rows) ([]Edge, error) {
	out := make([]Edge, 0, len(rows.Values))
	for _, row := range rows.Values {
		var e Edge
		var ctx string
		if err := sqlite.Scan(row, &e.ID, &e.Source, &e.Target, &e.Kind, &e.Label, &e.Directed, &e.Position, &e.Joined, &ctx, &e.Visibility, &e.Derived, &e.CreatedAt); err != nil {
			return nil, err
		}
		if ctx != "" && ctx != "{}" {
			e.Context = json.RawMessage(ctx)
		}
		out = append(out, e)
	}
	return out, nil
}

// EdgesOf returns the edges touching a node, in either direction.
func (s *Store) EdgesOf(id string) ([]Edge, error) {
	rows, err := s.db.Query(`SELECT `+edgeColumns+` FROM edges WHERE source = ?1 OR target = ?1 ORDER BY kind, source, position, id`, id)
	if err != nil {
		return nil, err
	}
	return scanEdges(rows)
}

// AllEdges returns every edge (for House and integrity checks).
func (s *Store) AllEdges() ([]Edge, error) {
	rows, err := s.db.Query(`SELECT ` + edgeColumns + ` FROM edges ORDER BY source, kind, position, id`)
	if err != nil {
		return nil, err
	}
	return scanEdges(rows)
}

// Contents returns a node's ordered contains edges.
func (s *Store) Contents(id string) ([]Edge, error) {
	return contents(s.db, id)
}

func contents(q querier, id string) ([]Edge, error) {
	rows, err := q.Query(`SELECT `+edgeColumns+` FROM edges WHERE source = ? AND kind = 'contains' ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	return scanEdges(rows)
}

// ContentItem is one entry of a node's ordered contents.
type ContentItem struct {
	Target     string          `json:"target"` // node id or key
	Joined     bool            `json:"joined,omitempty"`
	Context    json.RawMessage `json:"context,omitempty"`
	Visibility string          `json:"visibility,omitempty"`
}

// ItemContext is the per-use context the frontend understands. Unknown keys
// are refused so the context stays a documented shape.
type ItemContext struct {
	Caption    string  `json:"caption,omitempty"`
	Alt        string  `json:"alt,omitempty"`
	Title      string  `json:"title,omitempty"`
	Date       string  `json:"date,omitempty"`
	Note       string  `json:"note,omitempty"`  // spread note, on a run's first item
	Width      string  `json:"width,omitempty"` // presentation width (e.g. "full", "wide", "50")
	FocalX     float64 `json:"focal_x,omitempty"`
	FocalY     float64 `json:"focal_y,omitempty"`
	Layout     string  `json:"layout,omitempty"` // article image layout
	HideInfo   bool    `json:"hide_info,omitempty"`
	ShowOnPage bool    `json:"show_on_page,omitempty"`
}

func cleanContext(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "{}", nil
	}
	var c ItemContext
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return "", invalid("item context: %v", err)
	}
	if c.FocalX < 0 || c.FocalX > 100 || c.FocalY < 0 || c.FocalY > 100 {
		return "", invalid("focal points are percentages")
	}
	for _, v := range []string{c.Caption, c.Alt, c.Title, c.Note} {
		if len(v) > 4000 {
			return "", invalid("item text is too long")
		}
	}
	return mustJSON(c), nil
}

// SetContents replaces a node's ordered contains list.
func (s *Store) SetContents(id string, items []ContentItem) ([]Edge, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		if err := setContents(tx, id, items, s.Now()); err != nil {
			return err
		}
		return s.recordRevision(tx, id, "contents")
	})
	if err != nil {
		return nil, err
	}
	return s.Contents(id)
}

func setContents(tx *sqlite.Tx, id string, items []ContentItem, now time.Time) error {
	container, err := getNode(tx, `id = ?`, id)
	if err != nil {
		return err
	}
	allowed := containsKinds(container.Kind, container.Form)
	if len(items) > 0 && allowed == nil {
		return invalid("a %s holds no items", container.Kind)
	}
	if len(items) > 2000 {
		return invalid("at most 2000 items")
	}
	if err := tx.Exec(`DELETE FROM edges WHERE source = ? AND kind = 'contains'`, id); err != nil {
		return err
	}
	run := 0
	seen := map[string]bool{}
	for i, item := range items {
		target, err := getNode(tx, `id = ? OR key = ?`, item.Target, item.Target)
		if errors.Is(err, ErrNotFound) {
			return invalid("item %d: no such resource %q", i+1, item.Target)
		}
		if err != nil {
			return err
		}
		if !slices.Contains(allowed, target.Kind) {
			return invalid("a %s %s can't contain a %s", container.Form, container.Kind, target.Kind)
		}
		if target.ID == id {
			return invalid("a resource can't contain itself")
		}
		if seen[target.ID] && container.Kind != "project" {
			return invalid("%q is listed twice", target.Key)
		}
		seen[target.ID] = true
		if cyclic, err := reaches(tx, target.ID, id); err != nil {
			return err
		} else if cyclic {
			return invalid("%q already contains this resource", target.Key)
		}
		if item.Joined {
			if !spreadsAllowed(container.Kind, container.Form) {
				return invalid("only photographic sequences have spreads")
			}
			if i == 0 {
				return invalid("the first item can't join a previous one")
			}
			run++
			if run > 2 {
				return invalid("a spread holds at most three photographs")
			}
		} else {
			run = 0
		}
		ctx, err := cleanContext(item.Context)
		if err != nil {
			return err
		}
		visibility := item.Visibility
		if visibility == "" {
			visibility = "public"
		}
		if visibility != "public" && visibility != "private" {
			return invalid("edge visibility is public or private")
		}
		if err := tx.Exec(`INSERT INTO edges(source, target, kind, position, joined, context, visibility, created_at)
			VALUES (?, ?, 'contains', ?, ?, ?, ?, ?)`, id, target.ID, i, item.Joined, ctx, visibility, now); err != nil {
			return err
		}
	}
	return tx.Exec(`UPDATE nodes SET updated_at = ? WHERE id = ?`, now, id)
}

// reaches reports whether from contains to (directly or not).
func reaches(q querier, from, to string) (bool, error) {
	row, err := q.QueryRow(`WITH RECURSIVE down(id) AS (
		SELECT ?1 UNION SELECT e.target FROM edges e JOIN down d ON e.source = d.id WHERE e.kind = 'contains')
		SELECT count(*) FROM down WHERE id = ?2`, from, to)
	if err != nil {
		return false, err
	}
	return row[0].(int64) > 0, nil
}

// EdgeInput authors a graph edge (anything but contains and references).
type EdgeInput struct {
	Source     string `json:"source"`
	Target     string `json:"target"`
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Directed   bool   `json:"directed"`
	Visibility string `json:"visibility"`
}

func (s *Store) checkEdge(tx *sqlite.Tx, in *EdgeInput) error {
	in.Label = strings.TrimSpace(in.Label)
	if len(in.Label) > 80 {
		return invalid("labels are at most 80 characters")
	}
	switch in.Kind {
	case "precedes", "derives", "relates":
	case "contains":
		return invalid("set contents through the resource's item list")
	case "references":
		return invalid("references come from text and aren't authored by hand")
	default:
		return invalid("unknown edge kind %q", in.Kind)
	}
	if in.Kind != "relates" {
		in.Directed = true // precedes and derives always have a direction
	}
	if in.Visibility == "" {
		in.Visibility = "public"
	}
	if in.Visibility != "public" && in.Visibility != "private" {
		return invalid("edge visibility is public or private")
	}
	for _, ref := range []*string{&in.Source, &in.Target} {
		n, err := getNode(tx, `id = ? OR key = ?`, *ref, *ref)
		if errors.Is(err, ErrNotFound) {
			return invalid("no such resource %q", *ref)
		}
		if err != nil {
			return err
		}
		*ref = n.ID
	}
	if in.Source == in.Target {
		return invalid("an edge needs two different resources")
	}
	return nil
}

// CreateEdge authors an edge.
func (s *Store) CreateEdge(in EdgeInput) (Edge, error) {
	var id int64
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		if err := s.checkEdge(tx, &in); err != nil {
			return err
		}
		err := tx.Exec(`INSERT INTO edges(source, target, kind, label, directed, visibility, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			in.Source, in.Target, in.Kind, in.Label, in.Directed, in.Visibility, s.Now())
		if sqlite.IsConstraint(err) {
			return invalid("that edge already exists")
		}
		if err != nil {
			return err
		}
		row, err := tx.QueryRow(`SELECT last_insert_rowid()`)
		if err != nil {
			return err
		}
		id = row[0].(int64)
		return nil
	})
	if err != nil {
		return Edge{}, err
	}
	return s.edge(id)
}

func (s *Store) edge(id int64) (Edge, error) {
	rows, err := s.db.Query(`SELECT `+edgeColumns+` FROM edges WHERE id = ?`, id)
	if err != nil {
		return Edge{}, err
	}
	edges, err := scanEdges(rows)
	if err != nil {
		return Edge{}, err
	}
	if len(edges) == 0 {
		return Edge{}, ErrNotFound
	}
	return edges[0], nil
}

// UpdateEdge changes an authored edge's label, direction or visibility.
// Derived and contains edges can only change visibility.
func (s *Store) UpdateEdge(id int64, in EdgeInput) (Edge, error) {
	current, err := s.edge(id)
	if err != nil {
		return Edge{}, err
	}
	if current.Kind == "contains" || current.Derived {
		if in.Visibility != "public" && in.Visibility != "private" {
			return Edge{}, invalid("edge visibility is public or private")
		}
		return current, s.db.Exec(`UPDATE edges SET visibility = ? WHERE id = ?`, in.Visibility, id)
	}
	in.Source, in.Target, in.Kind = current.Source, current.Target, current.Kind
	err = s.db.Tx(func(tx *sqlite.Tx) error {
		if err := s.checkEdge(tx, &in); err != nil {
			return err
		}
		err := tx.Exec(`UPDATE edges SET label = ?, directed = ?, visibility = ? WHERE id = ?`, in.Label, in.Directed, in.Visibility, id)
		if sqlite.IsConstraint(err) {
			return invalid("that edge already exists")
		}
		return err
	})
	if err != nil {
		return Edge{}, err
	}
	return s.edge(id)
}

// DeleteEdge removes an authored edge. Contains edges go through SetContents
// and derived edges follow the text.
func (s *Store) DeleteEdge(id int64) error {
	current, err := s.edge(id)
	if err != nil {
		return err
	}
	if current.Kind == "contains" || current.Derived {
		return invalid("this edge follows the resource's items or text")
	}
	return s.db.Exec(`DELETE FROM edges WHERE id = ?`, id)
}

// Label is a label in use and how often.
type Label struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Labels lists authored labels with usage counts.
func (s *Store) Labels() ([]Label, error) {
	rows, err := s.db.Query(`SELECT kind, label, count(*) FROM edges WHERE label <> '' GROUP BY kind, label ORDER BY kind, label`)
	if err != nil {
		return nil, err
	}
	out := make([]Label, 0, len(rows.Values))
	for _, row := range rows.Values {
		var l Label
		if err := sqlite.Scan(row, &l.Kind, &l.Label, &l.Count); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// RenameLabel renames (or, when the new label exists, merges) a label for one kind.
func (s *Store) RenameLabel(kind, from, to string) (int64, error) {
	to = strings.TrimSpace(to)
	if to == "" || len(to) > 80 {
		return 0, invalid("labels are 1-80 characters")
	}
	var changed int64
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		// Merging: drop edges that would collide with an existing one.
		if err := tx.Exec(`DELETE FROM edges WHERE kind = ?1 AND label = ?2 AND EXISTS (
			SELECT 1 FROM edges o WHERE o.kind = ?1 AND o.label = ?3 AND o.source = edges.source AND o.target = edges.target AND o.derived = edges.derived)`, kind, from, to); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE edges SET label = ? WHERE kind = ? AND label = ?`, to, kind, from); err != nil {
			return err
		}
		changed = tx.Changes()
		return nil
	})
	return changed, err
}

// References.

var referencePattern = regexp.MustCompile(`\[\[(project|article|exhibition|artifact|application|image|photograph|node):([a-z0-9][a-z0-9-]*)(?:\|[^\]\n]*)?\]\]`)

// ReferencedKeys extracts the resource keys a text references, in order.
func ReferencedKeys(text string) []string {
	var out []string
	for _, m := range referencePattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(out, m[2]) {
			out = append(out, m[2])
		}
	}
	return out
}

// syncReferences replaces a node's derived references edges with those its
// text names. Unknown keys are ignored (the text may name a resource not yet
// made); authored edges are never touched.
func syncReferences(tx *sqlite.Tx, id, text string, now time.Time) error {
	if err := tx.Exec(`DELETE FROM edges WHERE source = ? AND kind = 'references' AND derived = 1`, id); err != nil {
		return err
	}
	for _, key := range ReferencedKeys(text) {
		target, err := getNode(tx, `id = ? OR key = ? OR slug = ? OR id = (SELECT node_id FROM node_aliases WHERE alias = ?)`, key, key, key, key)
		if errors.Is(err, ErrNotFound) || (err == nil && target.ID == id) {
			continue
		}
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT OR IGNORE INTO edges(source, target, kind, directed, derived, created_at) VALUES (?, ?, 'references', 1, 1, ?)`, id, target.ID, now); err != nil {
			return err
		}
	}
	return nil
}
