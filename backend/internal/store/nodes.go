package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"neworigami/internal/sqlite"
)

// Node is one resource of any kind: the owner's working copy.
type Node struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Form       string     `json:"form"`
	Key        string     `json:"key"`
	Slug       string     `json:"slug,omitempty"`
	Title      string     `json:"title"`
	Summary    string     `json:"summary"`
	Body       string     `json:"body"`
	Date       string     `json:"date"`
	Attributes Attributes `json:"attributes"`
	Cover      string     `json:"cover,omitempty"` // photograph node id

	Lifecycle    string     `json:"lifecycle"`
	Visibility   string     `json:"visibility"`
	Protected    bool       `json:"protected"`
	PasswordHint string     `json:"password_hint,omitempty"`
	PublishAt    *time.Time `json:"publish_at,omitempty"`
	UnpublishAt  *time.Time `json:"unpublish_at,omitempty"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`
	ArchivedAt   *time.Time `json:"archived_at,omitempty"`
	SortOrder    int        `json:"sort_order"`

	PublishedRevision int64     `json:"published_revision,omitempty"`
	Revision          int64     `json:"revision"`
	WorkingChanges    bool      `json:"working_changes"`
	Aliases           []string  `json:"aliases,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	passwordHash string
}

// PasswordHash is the stored password hash ("" when unprotected).
func (n Node) PasswordHash() string { return n.passwordHash }

const nodeColumns = `id, kind, form, key, COALESCE(slug,''), title, summary, body, date, attributes, COALESCE(cover,''),
	lifecycle, visibility, password_hash, password_hint, publish_at, unpublish_at, published_at, archived_at,
	sort_order, COALESCE(published_revision,0), created_at, updated_at,
	(SELECT COALESCE(MAX(number),0) FROM revisions r WHERE r.node_id = nodes.id)`

func scanNode(row []any) (Node, error) {
	var n Node
	var attrs string
	var publishAt, unpublishAt, publishedAt, archivedAt any
	err := sqlite.Scan(row, &n.ID, &n.Kind, &n.Form, &n.Key, &n.Slug, &n.Title, &n.Summary, &n.Body, &n.Date, &attrs, &n.Cover,
		&n.Lifecycle, &n.Visibility, &n.passwordHash, &n.PasswordHint, &publishAt, &unpublishAt, &publishedAt, &archivedAt,
		&n.SortOrder, &n.PublishedRevision, &n.CreatedAt, &n.UpdatedAt, &n.Revision)
	if err != nil {
		return n, err
	}
	if err := json.Unmarshal([]byte(attrs), &n.Attributes); err != nil {
		return n, fmt.Errorf("node %s attributes: %w", n.ID, err)
	}
	n.PublishAt, n.UnpublishAt, n.PublishedAt, n.ArchivedAt = timePtr(publishAt), timePtr(unpublishAt), timePtr(publishedAt), timePtr(archivedAt)
	n.Protected = n.passwordHash != ""
	n.WorkingChanges = n.PublishedRevision != 0 && n.Revision != n.PublishedRevision
	return n, nil
}

type querier interface {
	Query(sql string, args ...any) (*sqlite.Rows, error)
	QueryRow(sql string, args ...any) ([]any, error)
}

func getNode(q querier, where string, args ...any) (Node, error) {
	row, err := q.QueryRow(`SELECT `+nodeColumns+` FROM nodes WHERE `+where, args...)
	if errors.Is(err, sqlite.ErrNoRows) {
		return Node{}, ErrNotFound
	}
	if err != nil {
		return Node{}, err
	}
	n, err := scanNode(row)
	if err != nil {
		return n, err
	}
	aliases, err := q.Query(`SELECT alias FROM node_aliases WHERE node_id = ? ORDER BY alias`, n.ID)
	if err != nil {
		return n, err
	}
	for _, a := range aliases.Values {
		n.Aliases = append(n.Aliases, a[0].(string))
	}
	return n, nil
}

// GetNode returns a node by id.
func (s *Store) GetNode(id string) (Node, error) { return getNode(s.db, `id = ?`, id) }

// ResolveNode finds a node by id, key, slug or an earlier alias.
func (s *Store) ResolveNode(ref string) (Node, error) {
	ref = strings.TrimSpace(ref)
	n, err := getNode(s.db, `id = ? OR key = ? OR slug = ?`, ref, ref, ref)
	if !errors.Is(err, ErrNotFound) {
		return n, err
	}
	return getNode(s.db, `id = (SELECT node_id FROM node_aliases WHERE alias = ?)`, ref)
}

// NodeFilter narrows ListNodes.
type NodeFilter struct {
	Kind      string
	Form      string
	Lifecycle string
	Search    string
	IDs       []string
}

// ListNodes returns working copies, newest first within sort order.
func (s *Store) ListNodes(f NodeFilter) ([]Node, error) {
	var where []string
	var args []any
	if f.Kind != "" {
		where, args = append(where, "kind = ?"), append(args, f.Kind)
	}
	if f.Form != "" {
		where, args = append(where, "form = ?"), append(args, f.Form)
	}
	if f.Lifecycle != "" {
		where, args = append(where, "lifecycle = ?"), append(args, f.Lifecycle)
	}
	if f.Search != "" {
		where = append(where, "(title LIKE ? ESCAPE '\\' OR key LIKE ? ESCAPE '\\' OR summary LIKE ? ESCAPE '\\')")
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Search) + "%"
		args = append(args, like, like, like)
	}
	if len(f.IDs) > 0 {
		where = append(where, "id IN ("+strings.TrimSuffix(strings.Repeat("?,", len(f.IDs)), ",")+")")
		for _, id := range f.IDs {
			args = append(args, id)
		}
	}
	sql := `SELECT ` + nodeColumns + ` FROM nodes`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	rows, err := s.db.Query(sql+` ORDER BY sort_order, date DESC, created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Node, 0, len(rows.Values))
	for _, row := range rows.Values {
		n, err := scanNode(row)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// NodeInput is what the owner sends to create or edit a node. Nil fields
// are left unchanged on edit.
type NodeInput struct {
	Kind         string      `json:"kind,omitempty"` // create only
	Form         *string     `json:"form,omitempty"`
	Title        *string     `json:"title,omitempty"`
	Summary      *string     `json:"summary,omitempty"`
	Body         *string     `json:"body,omitempty"`
	Date         *string     `json:"date,omitempty"`
	Slug         *string     `json:"slug,omitempty"`
	Attributes   *Attributes `json:"attributes,omitempty"`
	Cover        *string     `json:"cover,omitempty"` // photograph id or key; "" clears
	Visibility   *string     `json:"visibility,omitempty"`
	PasswordHash *string     `json:"-"` // set by the API from a typed password; "" clears
	PasswordHint *string     `json:"password_hint,omitempty"`
	PublishAt    **time.Time `json:"publish_at,omitempty"`
	UnpublishAt  **time.Time `json:"unpublish_at,omitempty"`
	SortOrder    *int        `json:"sort_order,omitempty"`
	Note         string      `json:"note,omitempty"` // revision note
}

func (in *NodeInput) apply(n *Node) {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&n.Form, in.Form)
	set(&n.Title, in.Title)
	set(&n.Summary, in.Summary)
	set(&n.Body, in.Body)
	set(&n.Date, in.Date)
	set(&n.Slug, in.Slug)
	set(&n.Cover, in.Cover)
	set(&n.Visibility, in.Visibility)
	set(&n.passwordHash, in.PasswordHash)
	set(&n.PasswordHint, in.PasswordHint)
	if in.Attributes != nil {
		n.Attributes = *in.Attributes
	}
	if in.PublishAt != nil {
		n.PublishAt = *in.PublishAt
	}
	if in.UnpublishAt != nil {
		n.UnpublishAt = *in.UnpublishAt
	}
	if in.SortOrder != nil {
		n.SortOrder = *in.SortOrder
	}
}

func (s *Store) validateNode(tx *sqlite.Tx, n *Node) error {
	n.Title = strings.TrimSpace(n.Title)
	n.Summary = strings.TrimSpace(n.Summary)
	n.Date = strings.TrimSpace(n.Date)
	n.Slug = strings.TrimSpace(strings.ToLower(n.Slug))
	n.PasswordHint = strings.TrimSpace(n.PasswordHint)
	if n.Form == "" {
		n.Form = defaultForm(n.Kind)
	}
	if !slices.Contains(kindForms[n.Kind], n.Form) {
		return invalid("%s has no form %q", n.Kind, n.Form)
	}
	switch {
	case len(n.Title) > 200:
		return invalid("titles are at most 200 characters")
	case len(n.Summary) > 2000:
		return invalid("summaries are at most 2000 characters")
	case len(n.Body) > 2_000_000:
		return invalid("the text is too long")
	case len(n.Date) > 40:
		return invalid("dates are at most 40 characters")
	case len(n.PasswordHint) > 200:
		return invalid("password hints are at most 200 characters")
	}
	if !slices.Contains([]string{"public", "unlisted", "private"}, n.Visibility) {
		return invalid("visibility is public, unlisted or private")
	}
	if n.Slug != "" {
		if !validSlug(n.Slug) {
			return invalid("a slug is lowercase letters, digits and single dashes")
		}
		if reservedRoute(n.Slug) {
			return invalid("%q is reserved", n.Slug)
		}
		if taken, err := routeTaken(tx, n.Slug, n.ID); err != nil {
			return err
		} else if taken {
			return invalid("%q is already used by another resource", n.Slug)
		}
	}
	if n.PublishAt != nil && n.UnpublishAt != nil && !n.UnpublishAt.After(*n.PublishAt) {
		return invalid("unpublishing must come after publishing")
	}
	if n.Cover != "" {
		cover, err := getNode(tx, `(id = ? OR key = ?) AND kind = 'photograph'`, n.Cover, n.Cover)
		if errors.Is(err, ErrNotFound) {
			return invalid("the cover must be a photograph")
		}
		if err != nil {
			return err
		}
		if cover.ID == n.ID {
			return invalid("a photograph can't be its own cover")
		}
		n.Cover = cover.ID
	}
	return n.Attributes.normalize(n.Kind, n.Form)
}

// CreateNode stores a new draft and its first revision.
func (s *Store) CreateNode(in NodeInput) (Node, error) {
	if !validKind(in.Kind) {
		return Node{}, invalid("unknown kind %q", in.Kind)
	}
	now := s.Now()
	n := Node{ID: newID(now), Kind: in.Kind, Lifecycle: "draft", Visibility: "public", CreatedAt: now, UpdatedAt: now}
	in.apply(&n)
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		if err := s.validateNode(tx, &n); err != nil {
			return err
		}
		key, err := uniqueKey(tx, n.Title, n.Kind)
		if err != nil {
			return err
		}
		n.Key = key
		if err := tx.Exec(`INSERT INTO nodes(id, kind, form, key, slug, title, summary, body, date, attributes, cover,
			lifecycle, visibility, password_hash, password_hint, publish_at, unpublish_at, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.ID, n.Kind, n.Form, n.Key, nullable(n.Slug), n.Title, n.Summary, n.Body, n.Date, mustJSON(n.Attributes), nullable(n.Cover),
			n.Visibility, n.passwordHash, n.PasswordHint, msPtr(n.PublishAt), msPtr(n.UnpublishAt), n.SortOrder, now, now); err != nil {
			return err
		}
		if err := syncReferences(tx, n.ID, n.Body, now); err != nil {
			return err
		}
		return s.recordRevision(tx, n.ID, in.Note)
	})
	if err != nil {
		return Node{}, err
	}
	return s.GetNode(n.ID)
}

// UpdateNode edits the working copy and records a revision. When expected
// is non-zero it must match the current revision (lost-update guard).
func (s *Store) UpdateNode(id string, in NodeInput, expected int64) (Node, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		n, err := getNode(tx, `id = ?`, id)
		if err != nil {
			return err
		}
		if expected != 0 && expected != n.Revision {
			return ErrConflict
		}
		oldSlug := n.Slug
		oldForm := n.Form
		in.apply(&n)
		if err := s.validateNode(tx, &n); err != nil {
			return err
		}
		if n.Form != oldForm {
			if err := checkFormChange(tx, n); err != nil {
				return err
			}
		}
		now := s.Now()
		if err := tx.Exec(`UPDATE nodes SET form = ?, slug = ?, title = ?, summary = ?, body = ?, date = ?, attributes = ?, cover = ?,
			visibility = ?, password_hash = ?, password_hint = ?, publish_at = ?, unpublish_at = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
			n.Form, nullable(n.Slug), n.Title, n.Summary, n.Body, n.Date, mustJSON(n.Attributes), nullable(n.Cover),
			n.Visibility, n.passwordHash, n.PasswordHint, msPtr(n.PublishAt), msPtr(n.UnpublishAt), n.SortOrder, now, id); err != nil {
			return err
		}
		if oldSlug != "" && oldSlug != n.Slug {
			if err := tx.Exec(`INSERT OR IGNORE INTO node_aliases(alias, node_id) VALUES (?, ?)`, oldSlug, id); err != nil {
				return err
			}
		}
		if n.Slug != "" {
			if err := tx.Exec(`DELETE FROM node_aliases WHERE alias = ? AND node_id = ?`, n.Slug, id); err != nil {
				return err
			}
		}
		if err := syncReferences(tx, id, n.Body, now); err != nil {
			return err
		}
		return s.recordRevision(tx, id, in.Note)
	})
	if err != nil {
		return Node{}, err
	}
	return s.GetNode(id)
}

// checkFormChange refuses a form whose rules the node's links or contents break.
func checkFormChange(tx *sqlite.Tx, n Node) error {
	links, err := tx.Query(`SELECT role, count(*) FROM links WHERE node_id = ? GROUP BY role`, n.ID)
	if err != nil {
		return err
	}
	rules := linkRules(n.Kind, n.Form)
	for _, row := range links.Values {
		role, count := row[0].(string), int(row[1].(int64))
		limit, ok := rules[role]
		if !ok || count > limit[1] {
			return invalid("remove the %s media before changing to %s", role, n.Form)
		}
	}
	allowed := containsKinds(n.Kind, n.Form)
	items, err := tx.Query(`SELECT DISTINCT t.kind FROM edges e JOIN nodes t ON t.id = e.target WHERE e.source = ? AND e.kind = 'contains'`, n.ID)
	if err != nil {
		return err
	}
	for _, row := range items.Values {
		if !slices.Contains(allowed, row[0].(string)) {
			return invalid("a %s %s can't contain %ss", n.Form, n.Kind, row[0])
		}
	}
	if !spreadsAllowed(n.Kind, n.Form) {
		return tx.Exec(`UPDATE edges SET joined = 0 WHERE source = ? AND kind = 'contains'`, n.ID)
	}
	return nil
}

// DeleteNode removes a node and its edges, links and revisions. Materials
// stay until garbage collection.
func (s *Store) DeleteNode(id string) error {
	return s.db.Tx(func(tx *sqlite.Tx) error {
		if err := tx.Exec(`DELETE FROM nodes WHERE id = ?`, id); err != nil {
			return err
		}
		if tx.Changes() == 0 {
			return ErrNotFound
		}
		return tx.Exec(`DELETE FROM published_members WHERE target = ?`, id)
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Routes.

var reserved = []string{"new", "edit", "account", "api", "m", "static", "assets", "uploads", "admin", "login", "logout", "register", "setup", "feed", "sitemap", "house", "about", "flowers", "projects", "articles", "exhibitions", "photographs", "artifacts", "applications"}

func reservedRoute(s string) bool { return slices.Contains(reserved, s) }

func validSlug(s string) bool {
	if s == "" || len(s) > 80 || s[0] == '-' || s[len(s)-1] == '-' || strings.Contains(s, "--") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// Slugify turns a title into route text: lowercase ASCII letters and digits
// joined by single dashes.
func Slugify(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			dash = true
		}
		if b.Len() >= 60 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func routeTaken(q querier, route, except string) (bool, error) {
	row, err := q.QueryRow(`SELECT
		(SELECT count(*) FROM nodes WHERE (key = ?1 OR slug = ?1) AND id <> ?2) +
		(SELECT count(*) FROM node_aliases WHERE alias = ?1 AND node_id <> ?2)`, route, except)
	if err != nil {
		return false, err
	}
	return row[0].(int64) > 0, nil
}

func uniqueKey(q querier, title, kind string) (string, error) {
	base := Slugify(title)
	if base == "" || reservedRoute(base) {
		base = "untitled-" + kind
	}
	candidate := base
	for i := 2; ; i++ {
		taken, err := routeTaken(q, candidate, "")
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
}
