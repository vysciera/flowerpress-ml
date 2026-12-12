package store

import (
	"errors"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// ReviewLink grants one node's unpublished or protected view to whoever
// holds the token, until it expires or is revoked.
type ReviewLink struct {
	ID         int64      `json:"id"`
	NodeID     string     `json:"node_id"`
	Label      string     `json:"label,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateReviewLink stores the hash of a new token.
func (s *Store) CreateReviewLink(nodeID, label, tokenHash string, expires time.Time) (ReviewLink, error) {
	label = strings.TrimSpace(label)
	if len(label) > 120 {
		return ReviewLink{}, invalid("labels are at most 120 characters")
	}
	if !expires.After(s.Now()) || expires.After(s.Now().AddDate(1, 0, 0)) {
		return ReviewLink{}, invalid("a review link lasts between a minute and a year")
	}
	if _, err := s.GetNode(nodeID); err != nil {
		return ReviewLink{}, err
	}
	if err := s.db.Exec(`INSERT INTO review_links(node_id, label, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		nodeID, label, tokenHash, expires, s.Now()); err != nil {
		return ReviewLink{}, err
	}
	links, err := s.ReviewLinks(nodeID)
	if err != nil || len(links) == 0 {
		return ReviewLink{}, err
	}
	return links[0], nil
}

// ReviewLinks lists a node's links, newest first.
func (s *Store) ReviewLinks(nodeID string) ([]ReviewLink, error) {
	rows, err := s.db.Query(`SELECT id, node_id, label, expires_at, revoked_at, last_used_at, created_at FROM review_links WHERE node_id = ? ORDER BY id DESC`, nodeID)
	if err != nil {
		return nil, err
	}
	out := make([]ReviewLink, 0, len(rows.Values))
	for _, row := range rows.Values {
		var l ReviewLink
		var revoked, used any
		if err := sqlite.Scan(row, &l.ID, &l.NodeID, &l.Label, &l.ExpiresAt, &revoked, &used, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.RevokedAt, l.LastUsedAt = timePtr(revoked), timePtr(used)
		out = append(out, l)
	}
	return out, nil
}

// RevokeReviewLink ends a link now.
func (s *Store) RevokeReviewLink(nodeID string, id int64) error {
	if err := s.db.Exec(`UPDATE review_links SET revoked_at = ? WHERE id = ? AND node_id = ? AND revoked_at IS NULL`, s.Now(), id, nodeID); err != nil {
		return err
	}
	if s.db.Changes() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReviewTokenNode returns the node a live token opens, recording its use.
func (s *Store) ReviewTokenNode(tokenHash string) (string, error) {
	row, err := s.db.QueryRow(`SELECT id, node_id FROM review_links WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`, tokenHash, s.Now())
	if errors.Is(err, sqlite.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_ = s.db.Exec(`UPDATE review_links SET last_used_at = ? WHERE id = ?`, s.Now(), row[0])
	return row[1].(string), nil
}
