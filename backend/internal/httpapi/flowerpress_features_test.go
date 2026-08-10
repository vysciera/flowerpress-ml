package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"neworigami/internal/store"
)

func TestArtifactHouseTopology(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title":       {"Recovered object"},
		"description": {"An **artifact** description."},
		"type":        {"Artifact"},
		"status":      {"Published"},
	}, []multipartTestFile{{Field: "images", Filename: "artifact.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		defer res.Body.Close()
		t.Fatalf("create artifact = %d", res.StatusCode)
	}
	var created struct {
		Project struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}
	artifactID := fmt.Sprintf("project:%d", created.Project.ID)
	foundCenter := false
	foundArtifact := false
	foundSatellite := false
	for _, node := range house.Nodes {
		switch {
		case node.ID == "flowerpress" && node.Kind == "flowerpress" && node.ThumbnailURL == "/favicon.ico":
			foundCenter = true
		case node.ID == artifactID && node.Kind == "artifact" && node.Label == "Recovered object":
			foundArtifact = true
		case node.HostID == artifactID:
			foundSatellite = true
		}
	}
	if !foundCenter || !foundArtifact || !foundSatellite {
		t.Fatalf("house nodes incomplete: center=%t artifact=%t satellite=%t nodes=%#v", foundCenter, foundArtifact, foundSatellite, house.Nodes)
	}
	for _, edge := range house.Edges {
		if (edge.Source == "flowerpress" && edge.Target == artifactID) || (edge.Target == "flowerpress" && edge.Source == artifactID) {
			t.Fatalf("artifact must not be connected to the central graph: %#v", edge)
		}
	}
}

func TestDraftMayBeEmptyButPublishedArticleNeedsContent(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)

	for _, test := range []struct {
		name       string
		status     string
		wantStatus int
	}{
		{name: "empty draft", status: "Draft", wantStatus: http.StatusCreated},
		{name: "empty published article", status: "Published", wantStatus: http.StatusUnprocessableEntity},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, kind := multipartBody(t, map[string][]string{
				"title":  {test.name},
				"type":   {"Article"},
				"status": {test.status},
			}, nil)
			req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
			req.Header.Set("Content-Type", kind)
			req.Header.Set("X-CSRF-Token", csrf)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != test.wantStatus {
				t.Fatalf("status = %d; want %d", res.StatusCode, test.wantStatus)
			}
		})
	}
}

func TestBacklinkVisibilityIsAuthorControlled(t *testing.T) {
	server, ownerClient, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, ownerClient, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title":          {"Hidden references"},
		"type":           {"Article"},
		"status":         {"Published"},
		"text":           {"Primary body."},
		"hide_backlinks": {"true"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var primary struct {
		Project struct {
			ID      int64  `json:"id"`
			LinkURL string `json:"link_url"`
		} `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&primary); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	body, kind = multipartBody(t, map[string][]string{
		"title":  {"Referencing article"},
		"type":   {"Article"},
		"status": {"Published"},
		"text":   {fmt.Sprintf("See [[project:%d|Hidden references]].", primary.Project.ID)},
	}, nil)
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api" + primary.Project.LinkURL)
	if err != nil {
		t.Fatal(err)
	}
	var publicResponse struct {
		Project struct {
			ShowBacklinks bool `json:"show_backlinks"`
		} `json:"project"`
		Backlinks []any `json:"backlinks"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicResponse); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if publicResponse.Project.ShowBacklinks || len(publicResponse.Backlinks) != 0 {
		t.Fatalf("public backlinks leaked: %#v", publicResponse)
	}

	res, err = ownerClient.Get(server.URL + "/api" + primary.Project.LinkURL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var ownerResponse struct {
		Backlinks []any `json:"backlinks"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ownerResponse); err != nil {
		t.Fatal(err)
	}
	if len(ownerResponse.Backlinks) != 1 {
		t.Fatalf("owner backlinks = %d; want 1", len(ownerResponse.Backlinks))
	}
}

func TestArtifactMediaRulesAndUntitledDefault(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title":           {""},
		"type":            {"Artifact"},
		"status":          {"Draft"},
		"artifact_layout": {"Stacked"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		defer res.Body.Close()
		t.Fatalf("create empty artifact draft = %d", res.StatusCode)
	}
	var created struct {
		Project struct {
			Title                 string `json:"title"`
			ArtifactLayout        string `json:"artifact_layout"`
			ArtifactSubtype       string `json:"artifact_subtype"`
			ShowArtifactImageInfo bool   `json:"show_artifact_image_info"`
		} `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Project.Title != "untitled" || created.Project.ArtifactLayout != "Stacked" || created.Project.ArtifactSubtype != "image" || !created.Project.ShowArtifactImageInfo {
		t.Fatalf("artifact defaults = %#v", created.Project)
	}

	body, kind = multipartBody(t, map[string][]string{
		"title":  {"mixed artifact"},
		"type":   {"Artifact"},
		"status": {"Published"},
	}, []multipartTestFile{
		{Field: "images", Filename: "image.png", Contents: tinyPNG()},
		{Field: "assets", Filename: "notes.txt", Contents: []byte("artifact notes\n")},
	})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("mixed artifact status = %d; want %d", res.StatusCode, http.StatusUnprocessableEntity)
	}
}

func TestArtifactSubtypeValidation(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title": {"audio object"}, "type": {"Artifact"}, "status": {"Published"}, "artifact_subtype": {"audio"},
	}, []multipartTestFile{{Field: "assets", Filename: "notes.txt", Contents: []byte("not audio")}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("audio subtype accepted document = %d", res.StatusCode)
	}
}

func TestHouseNodeSettingsAndAssociationVisibility(t *testing.T) {
	server, ownerClient, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, ownerClient, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title":  {"House article"},
		"type":   {"Article"},
		"status": {"Published"},
		"text":   {"Body."},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Project struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	projectNodeID := fmt.Sprintf("project:%d", created.Project.ID)
	edgeID := topologyEdgeID("flowerpress", projectNodeID, "house-member")
	payload := fmt.Sprintf(`{"node":{"node_id":%q,"label":"house study","comment":"visitor note","hide_associations":true},"edges":[{"edge_id":%q,"hidden":true}]}`, projectNodeID, edgeID)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/account/house", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("update house node = %d", res.StatusCode)
	}
	res.Body.Close()

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}
	foundNode := false
	for _, node := range house.Nodes {
		if node.ID == projectNodeID {
			foundNode = node.Label == "house study" && node.Comment == "visitor note" && node.Subtitle == "Article" && !node.ShowImmediateAssociations
		}
	}
	if !foundNode {
		t.Fatalf("updated house node missing: %#v", house.Nodes)
	}
	for _, edge := range house.Edges {
		if edge.ID == edgeID {
			t.Fatalf("hidden association leaked publicly: %#v", edge)
		}
	}
}

func TestHouseBinarySystemIsDestroyedWhenMemberLeavesPublicTopology(t *testing.T) {
	server, ownerClient, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, ownerClient, csrf)

	createArtifact := func(title, slug string) store.PublicProject {
		t.Helper()
		body, kind := multipartBody(t, map[string][]string{
			"title": {title}, "slug": {slug}, "type": {"Artifact"}, "status": {"Published"}, "artifact_subtype": {"image"},
		}, []multipartTestFile{{Field: "images", Filename: slug + ".png", Contents: tinyPNG()}})
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
		req.Header.Set("Content-Type", kind)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := ownerClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create artifact %q = %d", title, res.StatusCode)
		}
		var payload struct {
			Project store.PublicProject `json:"project"`
		}
		if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return payload.Project
	}

	left := createArtifact("Left member", "left-member")
	right := createArtifact("Right member", "right-member")
	leftID := fmt.Sprintf("project:%d", left.ID)
	rightID := fmt.Sprintf("project:%d", right.ID)
	binaryOrbit := func(nodeID, companionID string) store.HouseOrbitSetting {
		return store.HouseOrbitSetting{
			NodeID: nodeID, Mode: "binary", CompanionID: companionID, BinaryName: "temporary pair",
			Distance: 420, Eccentricity: .2, PeriodSeconds: 90, Direction: 1, PathVisibility: "trail-only",
			TrailEnabled: true, TrailLength: 18, TrailOpacity: 22, DepthEnabled: true, DepthStrength: 1,
			SatelliteDepthInfluence: .25, BinaryDistanceA: 36, BinaryDistanceB: 48, BinaryPeriodSeconds: 22,
		}
	}
	staleUpdate := houseSettingsUpdate{
		OrbitGlobals: store.DefaultHouseOrbitGlobals(),
		Orbits:       []store.HouseOrbitSetting{binaryOrbit(leftID, rightID), binaryOrbit(rightID, leftID)},
	}
	body, _ := json.Marshal(staleUpdate)
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/account/house", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("create binary system = %d", res.StatusCode)
	}
	res.Body.Close()

	existingImages, _ := json.Marshal([]map[string]string{{
		"url": right.Images[0].URL, "title": right.Images[0].Title, "description": right.Images[0].Description, "date": right.Images[0].Date,
	}})
	updateBody, updateKind := multipartBody(t, map[string][]string{
		"slug": {right.Slug}, "title": {right.Title}, "type": {"Artifact"}, "status": {"Archived"}, "artifact_subtype": {"image"},
		"existing_images": {string(existingImages)}, "new_image_metadata": {"[]"},
	}, nil)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api"+right.LinkURL, updateBody)
	req.Header.Set("Content-Type", updateKind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("archive binary member = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = ownerClient.Get(server.URL + "/api/account/house")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("load house after archive = %d", res.StatusCode)
	}
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(house.OrbitSettings) != 1 {
		t.Fatalf("orbit settings after archive = %#v", house.OrbitSettings)
	}
	if house.OrbitSettings[0].NodeID != leftID || house.OrbitSettings[0].Mode != "single" || house.OrbitSettings[0].CompanionID != "" || house.OrbitSettings[0].BinaryName != "" {
		t.Fatalf("surviving artifact orbit = %#v", house.OrbitSettings[0])
	}

	// A dashboard that still holds the pre-archive binary payload must also be
	// accepted. The server discards the vanished member and saves the survivor
	// as an independent orbit instead of returning 422.
	body, _ = json.Marshal(staleUpdate)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/account/house", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = ownerClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stale orbital update after archive = %d; want 200", res.StatusCode)
	}
}

func TestHouseDeduplicatesSharedImageNodes(t *testing.T) {
	server, ownerClient, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, ownerClient, csrf)

	projectIDs := make([]string, 0, 2)
	for _, title := range []string{"Shared image one", "Shared image two"} {
		body, kind := multipartBody(t, map[string][]string{
			"title": {title}, "type": {"Collection"}, "status": {"Published"}, "text": {"Body."},
		}, []multipartTestFile{{Field: "images", Filename: "shared.png", Contents: tinyPNG()}})
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
		req.Header.Set("Content-Type", kind)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := ownerClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusCreated {
			res.Body.Close()
			t.Fatalf("create %q = %d", title, res.StatusCode)
		}
		var payload struct {
			Project store.PublicProject `json:"project"`
		}
		if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
			res.Body.Close()
			t.Fatal(err)
		}
		res.Body.Close()
		projectIDs = append(projectIDs, fmt.Sprintf("project:%d", payload.Project.ID))
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err := publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}

	mediaIDs := []string{}
	for _, node := range house.Nodes {
		if node.Kind == "media" {
			mediaIDs = append(mediaIDs, node.ID)
		}
	}
	if len(mediaIDs) != 1 {
		t.Fatalf("shared bytes should create one media node, got %d: %#v", len(mediaIDs), mediaIDs)
	}
	attached := map[string]bool{}
	for _, edge := range house.Edges {
		if edge.Target == mediaIDs[0] && edge.Kind == "contains" {
			attached[edge.Source] = true
		}
	}
	for _, projectID := range projectIDs {
		if !attached[projectID] {
			t.Fatalf("shared media node missing attachment from %s; edges=%#v", projectID, house.Edges)
		}
	}
}

func TestHouseDeduplicatesSharedFileNodes(t *testing.T) {
	server, ownerClient, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, ownerClient, csrf)

	projectIDs := make([]string, 0, 2)
	for _, title := range []string{"Shared file one", "Shared file two"} {
		body, kind := multipartBody(t, map[string][]string{
			"title": {title}, "type": {"Document"}, "status": {"Published"}, "text": {"Body."},
		}, []multipartTestFile{{Field: "assets", Filename: "shared.txt", Contents: []byte("the same shared file\n")}})
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
		req.Header.Set("Content-Type", kind)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := ownerClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusCreated {
			res.Body.Close()
			t.Fatalf("create %q = %d", title, res.StatusCode)
		}
		var payload struct {
			Project store.PublicProject `json:"project"`
		}
		if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
			res.Body.Close()
			t.Fatal(err)
		}
		res.Body.Close()
		projectIDs = append(projectIDs, fmt.Sprintf("project:%d", payload.Project.ID))
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err := publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}

	fileIDs := []string{}
	for _, node := range house.Nodes {
		if node.Kind == "text" || node.Kind == "document" || node.Kind == "archive" || node.Kind == "audio" {
			if strings.HasPrefix(node.ID, "asset:") {
				fileIDs = append(fileIDs, node.ID)
			}
		}
	}
	if len(fileIDs) != 1 {
		t.Fatalf("shared bytes should create one file node, got %d: %#v", len(fileIDs), fileIDs)
	}
	attached := map[string]bool{}
	for _, edge := range house.Edges {
		if edge.Target == fileIDs[0] && edge.Kind == "contains" {
			attached[edge.Source] = true
		}
	}
	for _, projectID := range projectIDs {
		if !attached[projectID] {
			t.Fatalf("shared file node missing attachment from %s; edges=%#v", projectID, house.Edges)
		}
	}
}

func TestApplicationProjectBinding(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)

	body, kind := multipartBody(t, map[string][]string{
		"title":              {"Flowers runtime"},
		"slug":               {"flowers-runtime"},
		"description":        {"A live Flowerpress application."},
		"text":               {"Runtime notes and project context."},
		"type":               {"Application"},
		"status":             {"Published"},
		"application_id":     {"flowers"},
		"application_url":    {"https://flowers.example.test"},
		"application_status": {"online"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		defer res.Body.Close()
		t.Fatalf("create application = %d", res.StatusCode)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Project.Type != store.ProjectTypeApplication || created.Project.ApplicationID != "flowers" || created.Project.ApplicationURL != "https://flowers.example.test" || created.Project.ApplicationStatus != store.ApplicationStatusOnline {
		t.Fatalf("application binding = %#v", created.Project)
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/projects/flowers-runtime")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("public application = %d", res.StatusCode)
	}
	var public struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&public); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if public.Project.ApplicationURL != "https://flowers.example.test" || public.Project.ApplicationStatus != store.ApplicationStatusOnline {
		t.Fatalf("public application binding = %#v", public.Project)
	}

	res, err = publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}
	foundApplication := false
	for _, node := range house.Nodes {
		if node.ID == fmt.Sprintf("project:%d", created.Project.ID) && node.Kind == "application" {
			foundApplication = true
			break
		}
	}
	if !foundApplication {
		t.Fatalf("application node missing from house: %#v", house.Nodes)
	}
}

func TestApplicationProjectRejectsUnsafeURL(t *testing.T) {
	values := map[string][]string{
		"title":              {"Unsafe app"},
		"text":               {"Context."},
		"type":               {"Application"},
		"status":             {"Published"},
		"application_url":    {"javascript:alert(1)"},
		"application_status": {"online"},
	}
	body, kind := multipartBody(t, values, nil)
	r := httptest.NewRequest(http.MethodPost, "/api/projects", body)
	r.Header.Set("Content-Type", kind)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		t.Fatal(err)
	}
	_, err := projectFromForm(r)
	if err == nil || !strings.Contains(err.Error(), "absolute HTTP or HTTPS URL") {
		t.Fatalf("unsafe application URL = %v", err)
	}
}
