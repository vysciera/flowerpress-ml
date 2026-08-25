package store

import (
	"errors"
	"reflect"
	"strings"
	"time"
)

// HouseNodeSetting stores owner-authored card information for one generated
// House node. Empty values fall back to the node's archive-derived metadata.
type HouseNodeSetting struct {
	NodeID           string    `json:"node_id"`
	Label            string    `json:"label,omitempty"`
	OverrideLabel    bool      `json:"override_label"`
	Description      string    `json:"description,omitempty"`
	Date             string    `json:"date,omitempty"`
	Comment          string    `json:"comment,omitempty"`
	HideAssociations bool      `json:"hide_associations"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

// HouseEdgeSetting records an owner decision to hide a generated association.
// Associations are visible by default, so visible records need not be stored.
type HouseEdgeSetting struct {
	EdgeID    string    `json:"edge_id"`
	Hidden    bool      `json:"hidden"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// HouseOrbitGlobalSettings stores playback and default orbital presentation.
// Initialized distinguishes saved false/zero values from an older database with
// no orbital settings at all.
type HouseOrbitGlobalSettings struct {
	Initialized            bool    `json:"initialized"`
	TrailEnabled           bool    `json:"trail_enabled"`
	TrailLength            int     `json:"trail_length"`
	TrailOpacity           int     `json:"trail_opacity"`
	SatelliteTrailLength   int     `json:"satellite_trail_length"`
	DepthEnabled           bool    `json:"depth_enabled"`
	DepthOcclusion         bool    `json:"depth_occlusion"`
	ReducedMotion          bool    `json:"reduced_motion"`
	Paused                 bool    `json:"paused"`
	MotionScale            float64 `json:"motion_scale"`
	DefaultSatelliteDepth  float64 `json:"default_satellite_depth"`
	ArtifactDistance       float64 `json:"artifact_distance"`
	ArtifactEccentricity   float64 `json:"artifact_eccentricity"`
	ArtifactOrientation    float64 `json:"artifact_orientation"`
	ArtifactPeriodSeconds  float64 `json:"artifact_period_seconds"`
	ArtifactDirection      int     `json:"artifact_direction"`
	SatelliteDistance      float64 `json:"satellite_distance"`
	SatelliteEccentricity  float64 `json:"satellite_eccentricity"`
	SatelliteOrientation   float64 `json:"satellite_orientation"`
	SatellitePeriodSeconds float64 `json:"satellite_period_seconds"`
	SatelliteDirection     int     `json:"satellite_direction"`
}

// HouseOrbitSetting stores owner-authored orbital behaviour for one artifact or
// artifact satellite. Binary settings are mirrored onto both artifact members.
type HouseOrbitSetting struct {
	NodeID                  string    `json:"node_id"`
	Mode                    string    `json:"mode"`
	CompanionID             string    `json:"companion_id,omitempty"`
	Distance                float64   `json:"distance"`
	Eccentricity            float64   `json:"eccentricity"`
	Orientation             float64   `json:"orientation"`
	PeriodSeconds           float64   `json:"period_seconds"`
	Phase                   float64   `json:"phase"`
	Direction               int       `json:"direction"`
	PathVisibility          string    `json:"path_visibility"`
	TrailEnabled            bool      `json:"trail_enabled"`
	TrailLength             int       `json:"trail_length"`
	TrailOpacity            int       `json:"trail_opacity"`
	DepthEnabled            bool      `json:"depth_enabled"`
	DepthStrength           float64   `json:"depth_strength"`
	SatelliteDepthInfluence float64   `json:"satellite_depth_influence"`
	BinaryDistanceA         float64   `json:"binary_distance_a"`
	BinaryDistanceB         float64   `json:"binary_distance_b"`
	BinaryPeriodSeconds     float64   `json:"binary_period_seconds"`
	InnerEccentricity       float64   `json:"inner_eccentricity"`
	BinaryName              string    `json:"binary_name,omitempty"`
	BarycenterX             float64   `json:"barycenter_x"`
	BarycenterY             float64   `json:"barycenter_y"`
	UpdatedAt               time.Time `json:"updated_at,omitempty"`
}

func DefaultHouseOrbitGlobals() HouseOrbitGlobalSettings {
	return HouseOrbitGlobalSettings{
		Initialized:            true,
		TrailEnabled:           true,
		TrailLength:            18,
		TrailOpacity:           22,
		SatelliteTrailLength:   8,
		DepthEnabled:           true,
		DepthOcclusion:         true,
		MotionScale:            1,
		DefaultSatelliteDepth:  0.25,
		ArtifactDistance:       420,
		ArtifactEccentricity:   0.28,
		ArtifactPeriodSeconds:  96,
		ArtifactDirection:      1,
		SatelliteDistance:      54,
		SatelliteEccentricity:  0.16,
		SatellitePeriodSeconds: 18,
		SatelliteDirection:     -1,
	}
}

func (s *Store) HouseSettings() ([]HouseNodeSetting, []HouseEdgeSetting) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	nodes := append([]HouseNodeSetting(nil), s.database.HouseNodeSettings...)
	edges := append([]HouseEdgeSetting(nil), s.database.HouseEdgeSettings...)
	return nodes, edges
}

func (s *Store) SaveHouseSettings(node HouseNodeSetting, edges []HouseEdgeSetting) error {
	node.Label = strings.TrimSpace(node.Label)
	node.Description = strings.TrimSpace(node.Description)
	node.Date = strings.TrimSpace(node.Date)
	node.Comment = strings.TrimSpace(node.Comment)
	if node.NodeID == "" || len(node.NodeID) > 300 {
		return errors.New("house node id is invalid")
	}
	if legacyHouseID(node.NodeID) {
		return errors.New("house node id must use canonical resource identity")
	}
	if len(node.Label) > 160 || len(node.Description) > 4000 || len(node.Date) > 120 || len(node.Comment) > 4000 {
		return errors.New("one or more house node fields are too long")
	}
	if !node.OverrideLabel {
		node.Label = ""
	}

	now := time.Now().UTC()
	node.UpdatedAt = now
	cleanEdges := make([]HouseEdgeSetting, 0, len(edges))
	seen := map[string]struct{}{}
	for _, edge := range edges {
		if edge.EdgeID == "" || len(edge.EdgeID) > 1000 {
			return errors.New("house association id is invalid")
		}
		parts := strings.SplitN(edge.EdgeID, "|", 3)
		if len(parts) >= 2 && (legacyHouseID(parts[0]) || legacyHouseID(parts[1])) {
			return errors.New("house association must use canonical resource identities")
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
			if !node.OverrideLabel && node.Description == "" && node.Date == "" && node.Comment == "" && !node.HideAssociations {
				s.database.HouseNodeSettings = append(s.database.HouseNodeSettings[:index], s.database.HouseNodeSettings[index+1:]...)
			} else {
				s.database.HouseNodeSettings[index] = node
			}
			break
		}
	}
	if !found && (node.OverrideLabel || node.Description != "" || node.Date != "" || node.Comment != "" || node.HideAssociations) {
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
	return s.persistHouseLocked()
}

func normalizeHousePathVisibility(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "hidden", "none":
		return "hidden"
	case "selected-only", "selected":
		return "selected-only"
	case "always", "always-visible":
		return "always-visible"
	case "trail-only":
		return "trail-only"
	default:
		return "trail-only"
	}
}

func normalizeHouseOrbitGlobals(globals HouseOrbitGlobalSettings) HouseOrbitGlobalSettings {
	if !globals.Initialized {
		return DefaultHouseOrbitGlobals()
	}
	if globals.TrailLength < 0 {
		globals.TrailLength = 0
	}
	if globals.TrailLength > 100 {
		globals.TrailLength = 100
	}
	if globals.SatelliteTrailLength < 0 {
		globals.SatelliteTrailLength = 0
	}
	if globals.SatelliteTrailLength > 100 {
		globals.SatelliteTrailLength = 100
	}
	if globals.TrailOpacity < 0 {
		globals.TrailOpacity = 0
	}
	if globals.TrailOpacity > 100 {
		globals.TrailOpacity = 100
	}
	if globals.MotionScale < 0.1 {
		globals.MotionScale = 0.1
	}
	if globals.MotionScale > 4 {
		globals.MotionScale = 4
	}
	if globals.DefaultSatelliteDepth < 0 {
		globals.DefaultSatelliteDepth = 0
	}
	if globals.DefaultSatelliteDepth > 1 {
		globals.DefaultSatelliteDepth = 1
	}
	if globals.ArtifactDistance < 150 || globals.ArtifactDistance > 620 {
		globals.ArtifactDistance = 420
	}
	if globals.ArtifactEccentricity < 0 || globals.ArtifactEccentricity > 0.85 {
		globals.ArtifactEccentricity = 0.28
	}
	if globals.ArtifactOrientation < -180 || globals.ArtifactOrientation > 180 {
		globals.ArtifactOrientation = 0
	}
	if globals.ArtifactPeriodSeconds < 24 || globals.ArtifactPeriodSeconds > 240 {
		globals.ArtifactPeriodSeconds = 96
	}
	if globals.ArtifactDirection != -1 && globals.ArtifactDirection != 1 {
		globals.ArtifactDirection = 1
	}
	if globals.SatelliteDistance < 18 || globals.SatelliteDistance > 180 {
		globals.SatelliteDistance = 54
	}
	if globals.SatelliteEccentricity < 0 || globals.SatelliteEccentricity > 0.85 {
		globals.SatelliteEccentricity = 0.16
	}
	if globals.SatelliteOrientation < -180 || globals.SatelliteOrientation > 180 {
		globals.SatelliteOrientation = 0
	}
	if globals.SatellitePeriodSeconds < 4 || globals.SatellitePeriodSeconds > 120 {
		globals.SatellitePeriodSeconds = 18
	}
	if globals.SatelliteDirection != -1 && globals.SatelliteDirection != 1 {
		globals.SatelliteDirection = -1
	}
	globals.Initialized = true
	return globals
}

func (s *Store) HouseOrbitSettings() (HouseOrbitGlobalSettings, []HouseOrbitSetting) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings := append([]HouseOrbitSetting(nil), s.database.HouseOrbitSettings...)
	return normalizeHouseOrbitGlobals(s.database.HouseOrbitGlobals), settings
}

// ReconciledHouseOrbitSettings removes settings for nodes no longer present in
// the public House topology. If one member of a binary system disappears, the
// surviving public artifact is converted back to an independent orbit and the
// binary relationship is discarded.
func ReconciledHouseOrbitSettings(settings []HouseOrbitSetting, validNodeIDs map[string]bool) []HouseOrbitSetting {
	byNode := make(map[string]HouseOrbitSetting, len(settings))
	for _, setting := range settings {
		setting.NodeID = strings.TrimSpace(setting.NodeID)
		setting.CompanionID = strings.TrimSpace(setting.CompanionID)
		if setting.NodeID == "" || !validNodeIDs[setting.NodeID] {
			continue
		}
		byNode[setting.NodeID] = setting
	}

	clean := make([]HouseOrbitSetting, 0, len(byNode))
	seen := make(map[string]struct{}, len(byNode))
	for _, original := range settings {
		id := strings.TrimSpace(original.NodeID)
		setting, exists := byNode[id]
		if !exists {
			continue
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		if setting.Mode == "binary" {
			companion, companionExists := byNode[setting.CompanionID]
			if !companionExists || companion.Mode != "binary" || companion.CompanionID != setting.NodeID || strings.TrimSpace(companion.BinaryName) != strings.TrimSpace(setting.BinaryName) {
				setting.Mode = "single"
				setting.CompanionID = ""
				setting.BinaryName = ""
			}
		}
		clean = append(clean, setting)
	}
	return clean
}

// ReconcileHouseOrbitSettings persists the public-topology reconciliation.
// It returns true only when stale or invalid binary records were changed.
func (s *Store) ReconcileHouseOrbitSettings(validNodeIDs map[string]bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current := append([]HouseOrbitSetting(nil), s.database.HouseOrbitSettings...)
	clean := ReconciledHouseOrbitSettings(current, validNodeIDs)
	if reflect.DeepEqual(current, clean) {
		return false, nil
	}
	s.database.HouseOrbitSettings = clean
	if err := s.persistHouseLocked(); err != nil {
		s.database.HouseOrbitSettings = current
		return false, err
	}
	return true, nil
}

func (s *Store) SaveHouseOrbitSettings(globals HouseOrbitGlobalSettings, settings []HouseOrbitSetting) error {
	globals.Initialized = true
	globals = normalizeHouseOrbitGlobals(globals)

	now := time.Now().UTC()
	clean := make([]HouseOrbitSetting, 0, len(settings))
	seen := map[string]struct{}{}
	for _, setting := range settings {
		setting.Mode = strings.ToLower(strings.TrimSpace(setting.Mode))
		setting.PathVisibility = normalizeHousePathVisibility(setting.PathVisibility)
		setting.BinaryName = strings.TrimSpace(setting.BinaryName)
		if setting.NodeID == "" || len(setting.NodeID) > 300 {
			return errors.New("house orbit node id is invalid")
		}
		if legacyHouseID(setting.NodeID) || legacyHouseID(setting.CompanionID) {
			return errors.New("house orbit ids must use canonical resource identities")
		}
		if setting.Mode == "" {
			setting.Mode = "single"
		}
		if setting.Mode != "single" && setting.Mode != "binary" {
			return errors.New("house orbit mode is invalid")
		}
		if len(setting.CompanionID) > 300 {
			return errors.New("house orbit companion id is invalid")
		}
		if len(setting.BinaryName) > 160 {
			return errors.New("house binary system name is too long")
		}
		if setting.Distance < 0 || setting.Distance > 2000 || setting.Eccentricity < 0 || setting.Eccentricity > 0.9 || setting.Orientation < -360 || setting.Orientation > 360 || setting.PeriodSeconds < 1 || setting.PeriodSeconds > 10000 || setting.Phase < 0 || setting.Phase > 1 || setting.TrailLength < 0 || setting.TrailLength > 100 || setting.TrailOpacity < 0 || setting.TrailOpacity > 100 || setting.DepthStrength < 0 || setting.DepthStrength > 1 || setting.SatelliteDepthInfluence < 0 || setting.SatelliteDepthInfluence > 1 || setting.BinaryDistanceA < 0 || setting.BinaryDistanceA > 250 || setting.BinaryDistanceB < 0 || setting.BinaryDistanceB > 250 || setting.BinaryPeriodSeconds < 1 || setting.BinaryPeriodSeconds > 10000 || setting.InnerEccentricity < 0 || setting.InnerEccentricity > 0.85 || setting.BarycenterX < -240 || setting.BarycenterX > 240 || setting.BarycenterY < -240 || setting.BarycenterY > 240 {
			return errors.New("one or more house orbit fields are invalid")
		}
		if setting.Direction != -1 && setting.Direction != 1 {
			return errors.New("house orbit direction is invalid")
		}
		if setting.Mode == "binary" {
			if setting.CompanionID == "" {
				return errors.New("binary house orbit requires a companion")
			}
			if setting.BinaryDistanceA == 0 {
				setting.BinaryDistanceA = 42
			}
			if setting.BinaryDistanceB == 0 {
				setting.BinaryDistanceB = 42
			}
			if setting.BinaryPeriodSeconds == 0 {
				setting.BinaryPeriodSeconds = 24
			}
		}
		setting.UpdatedAt = now
		if _, exists := seen[setting.NodeID]; exists {
			continue
		}
		seen[setting.NodeID] = struct{}{}
		clean = append(clean, setting)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.HouseOrbitGlobals = globals
	s.database.HouseOrbitSettings = clean
	return s.persistHouseLocked()
}
