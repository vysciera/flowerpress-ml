package store

import (
	"path/filepath"
	"testing"
)

func TestCanonicalContentExportRoundTripsHouseSettingsAndProjectLayout(t *testing.T) {
	source, err := Open(filepath.Join(t.TempDir(), "source.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()

	first, err := source.CreateProject(Project{Title: "House one", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.CreateProject(Project{Title: "House two", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}

	nodeSetting := HouseNodeSetting{
		NodeID: first.ResourceID, Label: "orbital artifact", OverrideLabel: true,
		Description: "visitor-facing description", Date: "2026", Comment: "house note",
		HideAssociations: true,
	}
	edgeSetting := HouseEdgeSetting{EdgeID: first.ResourceID + "|artifact-media:1:1|artifact-satellite", Hidden: true}
	if err := source.SaveHouseSettings(nodeSetting, []HouseEdgeSetting{edgeSetting}); err != nil {
		t.Fatal(err)
	}

	globals := DefaultHouseOrbitGlobals()
	globals.MotionScale = 0.35
	globals.ArtifactDistance = 512
	globals.SatelliteDistance = 67
	orbits := []HouseOrbitSetting{
		{
			NodeID: first.ResourceID, Mode: "binary", CompanionID: second.ResourceID, BinaryName: "paired archive",
			Distance: 450, Eccentricity: .31, Orientation: 18, PeriodSeconds: 104, Phase: .2,
			Direction: 1, PathVisibility: "always-visible", TrailEnabled: true, TrailLength: 24,
			TrailOpacity: 28, DepthEnabled: true, DepthStrength: .9, SatelliteDepthInfluence: .27,
			BinaryDistanceA: 37, BinaryDistanceB: 49, BinaryPeriodSeconds: 21, InnerEccentricity: .42,
			BarycenterX: 16, BarycenterY: -12,
		},
		{
			NodeID: second.ResourceID, Mode: "binary", CompanionID: first.ResourceID, BinaryName: "paired archive",
			Distance: 450, Eccentricity: .31, Orientation: 18, PeriodSeconds: 104, Phase: .2,
			Direction: 1, PathVisibility: "always-visible", TrailEnabled: true, TrailLength: 24,
			TrailOpacity: 28, DepthEnabled: true, DepthStrength: .9, SatelliteDepthInfluence: .27,
			BinaryDistanceA: 37, BinaryDistanceB: 49, BinaryPeriodSeconds: 21, InnerEccentricity: .42,
			BarycenterX: 16, BarycenterY: -12,
		},
		{
			NodeID: "artifact-media:1:1", Mode: "single", Distance: 64, Eccentricity: .18,
			Orientation: -24, PeriodSeconds: 17, Phase: .6, Direction: -1,
			PathVisibility: "selected-only", TrailEnabled: true, TrailLength: 10, TrailOpacity: 18,
			DepthEnabled: true, DepthStrength: .75, SatelliteDepthInfluence: .33,
			BinaryDistanceA: 42, BinaryDistanceB: 42, BinaryPeriodSeconds: 24,
			BarycenterX: 21, BarycenterY: -9,
		},
	}
	if err := source.SaveHouseOrbitSettings(globals, orbits); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SaveProjectIndexLayout("field"); err != nil {
		t.Fatal(err)
	}

	exported := source.ContentExport()
	if exported.Version != ContentExportVersion {
		t.Fatalf("export version = %d, want current", exported.Version)
	}
	if len(exported.HouseNodeSettings) != 1 || len(exported.HouseEdgeSettings) != 1 || len(exported.HouseOrbitSettings) != 3 {
		t.Fatalf("house export sizes = nodes %d edges %d orbits %d", len(exported.HouseNodeSettings), len(exported.HouseEdgeSettings), len(exported.HouseOrbitSettings))
	}
	if exported.HouseOrbitGlobals.MotionScale != .35 || exported.HouseOrbitGlobals.ArtifactDistance != 512 {
		t.Fatalf("exported globals = %#v", exported.HouseOrbitGlobals)
	}
	if exported.ProjectIndexLayout != "field" || exported.SiteSettings.ProjectIndexLayout != "field" {
		t.Fatalf("exported project layout = top-level %q settings %q", exported.ProjectIndexLayout, exported.SiteSettings.ProjectIndexLayout)
	}

	target, err := Open(filepath.Join(t.TempDir(), "target.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := target.RestoreContent(exported); err != nil {
		t.Fatal(err)
	}

	nodes, edges := target.HouseSettings()
	if len(nodes) != 1 || nodes[0].Label != "orbital artifact" || !nodes[0].OverrideLabel || !nodes[0].HideAssociations {
		t.Fatalf("restored node settings = %#v", nodes)
	}
	if len(edges) != 1 || edges[0].EdgeID != edgeSetting.EdgeID || !edges[0].Hidden {
		t.Fatalf("restored edge settings = %#v", edges)
	}
	restoredGlobals, restoredOrbits := target.HouseOrbitSettings()
	if restoredGlobals.MotionScale != .35 || restoredGlobals.ArtifactDistance != 512 || restoredGlobals.SatelliteDistance != 67 {
		t.Fatalf("restored globals = %#v", restoredGlobals)
	}
	if len(restoredOrbits) != 3 {
		t.Fatalf("restored orbit count = %d", len(restoredOrbits))
	}
	if restoredOrbits[0].BinaryName != "paired archive" || restoredOrbits[0].InnerEccentricity != .42 || restoredOrbits[0].BarycenterX != 16 {
		t.Fatalf("restored binary orbit = %#v", restoredOrbits[0])
	}
	if restoredOrbits[2].BarycenterX != 21 || restoredOrbits[2].BarycenterY != -9 {
		t.Fatalf("restored satellite barycenter = %#v", restoredOrbits[2])
	}
	if got := target.Settings().ProjectIndexLayout; got != "field" {
		t.Fatalf("restored project layout = %q, want field", got)
	}
}

func TestRestoreRejectsLegacyArchiveWithoutChangingHouseSettings(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject(Project{Title: "House anchor", Type: ProjectTypeDocument, Publication: PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveHouseSettings(HouseNodeSetting{NodeID: project.ResourceID, Comment: "keep me"}, nil); err != nil {
		t.Fatal(err)
	}
	globals := DefaultHouseOrbitGlobals()
	globals.MotionScale = .4
	if err := st.SaveHouseOrbitSettings(globals, []HouseOrbitSetting{{NodeID: project.ResourceID, Mode: "single", Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only", TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1, SatelliteDepthInfluence: .25, BinaryDistanceA: 42, BinaryDistanceB: 42, BinaryPeriodSeconds: 24}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RestoreContent(ContentExport{Version: 5}); err == nil {
		t.Fatal("legacy archive unexpectedly restored at runtime")
	}
	nodes, _ := st.HouseSettings()
	if len(nodes) != 1 || nodes[0].Comment != "keep me" {
		t.Fatalf("failed restore changed node settings: %#v", nodes)
	}
	restoredGlobals, restoredOrbits := st.HouseOrbitSettings()
	if restoredGlobals.MotionScale != .4 || len(restoredOrbits) != 1 || restoredOrbits[0].NodeID != project.ResourceID {
		t.Fatalf("failed restore changed orbit settings: globals %#v orbits %#v", restoredGlobals, restoredOrbits)
	}
}
