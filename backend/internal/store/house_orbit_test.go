package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestHouseOrbitSettingsPersistBinaryNamesAndSatelliteBarycenters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	globals := DefaultHouseOrbitGlobals()
	globals.MotionScale = 0.1
	settings := []HouseOrbitSetting{
		{
			NodeID: "resource:project:1", Mode: "binary", CompanionID: "resource:project:2", BinaryName: "double flower",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22, InnerEccentricity: .43, BarycenterX: 18, BarycenterY: -11,
		},
		{
			NodeID: "resource:project:2", Mode: "binary", CompanionID: "resource:project:1", BinaryName: "double flower",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22, InnerEccentricity: .43, BarycenterX: 18, BarycenterY: -11,
		},
		{
			NodeID: "asset:1:a", Mode: "single", Distance: 54, Eccentricity: .1, PeriodSeconds: 18,
			Direction: -1, PathVisibility: "selected-only", TrailEnabled: true, TrailLength: 8,
			TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1, SatelliteDepthInfluence: .3,
			BinaryDistanceA: 42, BinaryDistanceB: 42, BinaryPeriodSeconds: 24, BarycenterX: 37, BarycenterY: -19,
		},
	}
	if err := st.SaveHouseOrbitSettings(globals, settings); err != nil {
		t.Fatal(err)
	}
	loadedGlobals, loaded := st.HouseOrbitSettings()
	if loadedGlobals.MotionScale != .1 {
		t.Fatalf("motion scale = %v", loadedGlobals.MotionScale)
	}
	if len(loaded) != 3 {
		t.Fatalf("orbit count = %d", len(loaded))
	}
	if loaded[0].BinaryName != "double flower" {
		t.Fatalf("binary name = %q", loaded[0].BinaryName)
	}
	if loaded[0].InnerEccentricity != .43 || loaded[0].BarycenterX != 18 || loaded[0].BarycenterY != -11 {
		t.Fatalf("binary inner orbit = ecc %v barycenter %v,%v", loaded[0].InnerEccentricity, loaded[0].BarycenterX, loaded[0].BarycenterY)
	}
	if loaded[2].BarycenterX != 37 || loaded[2].BarycenterY != -19 {
		t.Fatalf("barycenter = %v,%v", loaded[2].BarycenterX, loaded[2].BarycenterY)
	}
}

func TestReconcileHouseOrbitSettingsDestroysBinaryWhenMemberIsNotPublic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	globals := DefaultHouseOrbitGlobals()
	settings := []HouseOrbitSetting{
		{
			NodeID: "resource:project:1", Mode: "binary", CompanionID: "resource:project:2", BinaryName: "temporary pair",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22,
		},
		{
			NodeID: "resource:project:2", Mode: "binary", CompanionID: "resource:project:1", BinaryName: "temporary pair",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22,
		},
		{
			NodeID: "artifact-media:2:gone", Mode: "single", Distance: 54, Eccentricity: .1, PeriodSeconds: 18,
			Direction: 1, PathVisibility: "trail-only", TrailEnabled: true, TrailLength: 8, TrailOpacity: 22,
			DepthEnabled: true, DepthStrength: 1, SatelliteDepthInfluence: .25, BinaryPeriodSeconds: 24,
		},
	}
	if err := st.SaveHouseOrbitSettings(globals, settings); err != nil {
		t.Fatal(err)
	}
	changed, err := st.ReconcileHouseOrbitSettings(map[string]bool{"resource:project:1": true})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected stale binary settings to be reconciled")
	}
	_, loaded := st.HouseOrbitSettings()
	if len(loaded) != 1 {
		t.Fatalf("orbit count = %d; want 1", len(loaded))
	}
	if loaded[0].NodeID != "resource:project:1" || loaded[0].Mode != "single" || loaded[0].CompanionID != "" || loaded[0].BinaryName != "" {
		t.Fatalf("surviving orbit = %#v", loaded[0])
	}
}

func TestHouseSettingsCanonicalizeLegacyResourceNodeIDsDuringMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first, err := st.CreateProject(Project{Title: "First", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateProject(Project{Title: "Second", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	legacyFirst := fmt.Sprintf("project:%d", first.ID)
	legacySecond := fmt.Sprintf("project:%d", second.ID)
	legacyEdge := legacyFirst + "|" + legacySecond + "|related"
	st.mu.Lock()
	st.database.HouseNodeSettings = []HouseNodeSetting{{NodeID: legacyFirst, Comment: "canonicalize me"}}
	st.database.HouseEdgeSettings = []HouseEdgeSetting{{EdgeID: legacyEdge, Hidden: true}}
	st.database.HouseOrbitSettings = []HouseOrbitSetting{{NodeID: legacyFirst, Mode: "binary", CompanionID: legacySecond, BinaryName: "pair", PeriodSeconds: 90, BinaryPeriodSeconds: 24, Direction: 1}}
	migrateLegacyHouseIDs(&st.database)
	st.mu.Unlock()
	nodes, edges := st.HouseSettings()
	if len(nodes) != 1 || nodes[0].NodeID != first.ResourceID {
		t.Fatalf("house nodes = %#v", nodes)
	}
	wantEdge := first.ResourceID + "|" + second.ResourceID + "|related"
	if len(edges) != 1 || edges[0].EdgeID != wantEdge {
		t.Fatalf("house edges = %#v", edges)
	}
	_, orbits := st.HouseOrbitSettings()
	if len(orbits) != 1 || orbits[0].NodeID != first.ResourceID || orbits[0].CompanionID != second.ResourceID {
		t.Fatalf("house orbits = %#v", orbits)
	}
}
