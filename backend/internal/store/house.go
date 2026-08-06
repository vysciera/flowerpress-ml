package store

import (
	"errors"
	"strings"
	"time"
)

// HouseNodeSetting stores owner-authored card information for one generated
// House node. Empty values fall back to the node's archive-derived metadata.
type HouseNodeSetting struct {
	NodeID           string    `json:"node_id"`
	Label            string    `json:"label,omitempty"`
	Description      string    `json:"description,omitempty"`
	Date             string    `json:"date,omitempty"`
	Comment          string    `json:"comment,omitempty"`
	HideAssociations bool      `json:"hide_associations,omitempty"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

// HouseEdgeSetting records an owner decision to hide a generated association.
// Associations are visible by default, so visible records need not be stored.
type HouseEdgeSetting struct {
	EdgeID    string    `json:"edge_id"`
	Hidden    bool      `json:"hidden,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

func (s *Store) HouseSettings() ([]HouseNodeSetting, []HouseEdgeSetting) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	nodes := append([]HouseNodeSetting(nil), s.database.HouseNodeSettings...)
	edges := append([]HouseEdgeSetting(nil), s.database.HouseEdgeSettings...)
	return nodes, edges
}

func (s *Store) SaveHouseSettings(node HouseNodeSetting, edges []HouseEdgeSetting) error {
	node.NodeID = strings.TrimSpace(node.NodeID)
	node.Label = strings.TrimSpace(node.Label)
	node.Description = strings.TrimSpace(node.Description)
	node.Date = strings.TrimSpace(node.Date)
	node.Comment = strings.TrimSpace(node.Comment)
	if node.NodeID == "" || len(node.NodeID) > 300 {
		return errors.New("house node id is invalid")
	}
	if len(node.Label) > 160 || len(node.Description) > 4000 || len(node.Date) > 120 || len(node.Comment) > 4000 {
		return errors.New("one or more house node fields are too long")
	}

	now := time.Now().UTC()
	node.UpdatedAt = now
	cleanEdges := make([]HouseEdgeSetting, 0, len(edges))
	seen := map[string]struct{}{}
	for _, edge := range edges {
		edge.EdgeID = strings.TrimSpace(edge.EdgeID)
		if edge.EdgeID == "" || len(edge.EdgeID) > 1000 {
			return errors.New("house association id is invalid")
		}
		if _, exists := seen[edge.EdgeID]; exists {
			continue
		}
		seen[edge.EdgeID] = struct{}{}
		edge.UpdatedAt = now
		cleanEdges = append(cleanEdges, edge)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	found := false
	for index := range s.database.HouseNodeSettings {
		if s.database.HouseNodeSettings[index].NodeID == node.NodeID {
			found = true
			if node.Label == "" && node.Description == "" && node.Date == "" && node.Comment == "" && !node.HideAssociations {
				s.database.HouseNodeSettings = append(s.database.HouseNodeSettings[:index], s.database.HouseNodeSettings[index+1:]...)
			} else {
				s.database.HouseNodeSettings[index] = node
			}
			break
		}
	}
	if !found && (node.Label != "" || node.Description != "" || node.Date != "" || node.Comment != "" || node.HideAssociations) {
		s.database.HouseNodeSettings = append(s.database.HouseNodeSettings, node)
	}

	byID := make(map[string]int, len(s.database.HouseEdgeSettings))
	for index, setting := range s.database.HouseEdgeSettings {
		byID[setting.EdgeID] = index
	}
	for _, edge := range cleanEdges {
		if index, exists := byID[edge.EdgeID]; exists {
			if edge.Hidden {
				s.database.HouseEdgeSettings[index] = edge
			} else {
				s.database.HouseEdgeSettings[index].EdgeID = ""
			}
		} else if edge.Hidden {
			s.database.HouseEdgeSettings = append(s.database.HouseEdgeSettings, edge)
		}
	}
	filtered := s.database.HouseEdgeSettings[:0]
	for _, setting := range s.database.HouseEdgeSettings {
		if strings.TrimSpace(setting.EdgeID) != "" && setting.Hidden {
			filtered = append(filtered, setting)
		}
	}
	s.database.HouseEdgeSettings = filtered
	return s.saveLocked()
}
