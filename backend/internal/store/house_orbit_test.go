package store

import (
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
			NodeID: "project:1", Mode: "binary", CompanionID: "project:2", BinaryName: "double flower",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22, InnerEccentricity: .43, BarycenterX: 18, BarycenterY: -11,
		},
		{
			NodeID: "project:2", Mode: "binary", CompanionID: "project:1", BinaryName: "double flower",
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
			NodeID: "project:1", Mode: "binary", CompanionID: "project:2", BinaryName: "temporary pair",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22,
		},
		{
			NodeID: "project:2", Mode: "binary", CompanionID: "project:1", BinaryName: "temporary pair",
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
	changed, err := st.ReconcileHouseOrbitSettings(map[string]bool{"project:1": true})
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
	if loaded[0].NodeID != "project:1" || loaded[0].Mode != "single" || loaded[0].CompanionID != "" || loaded[0].BinaryName != "" {
		t.Fatalf("surviving orbit = %#v", loaded[0])
	}
}
