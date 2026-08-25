package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

type multipartTestFile struct {
	Field, Filename string
	Contents        []byte
}

func newTestServerMode(t *testing.T, authenticated bool) (*httptest.Server, *http.Client, string) {
	t.Helper()
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewSessionManager("01234567890123456789012345678901", false)
	if err != nil {
		t.Fatal(err)
	}
	var owner store.User
	if authenticated {
		owner, err = st.CreateInitialUser("archive", "test-only-password-hash", "test-only-recovery-hash")
		if err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(New(Config{SetupToken: "invite", DataDir: dataDir, Logger: slog.New(slog.NewTextHandler(os.Stderr, nil))}, st, sessions).Handler())
	jar, _ := cookiejar.New(nil)
	client := server.Client()
	client.Jar = jar
	serverURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if authenticated {
		recorder := httptest.NewRecorder()
		if err := sessions.SetVersionedSession(recorder, owner.ID, owner.SessionVersion); err != nil {
			t.Fatal(err)
		}
		jar.SetCookies(serverURL, recorder.Result().Cookies())
	}
	if _, err := client.Get(server.URL + "/api/session"); err != nil {
		t.Fatal(err)
	}
	return server, client, csrfCookie(t, jar, server.URL)
}

func newTestServer(t *testing.T) (*httptest.Server, *http.Client, string) {
	return newTestServerMode(t, false)
}

func newAuthenticatedTestServer(t *testing.T) (*httptest.Server, *http.Client, string) {
	return newTestServerMode(t, true)
}

func registerTestUser(t *testing.T, server *httptest.Server, client *http.Client, csrf string) string {
	t.Helper()
	body, kind := multipartBody(t, map[string][]string{"username": {"archive"}, "password": {"password1234"}, "password_confirmation": {"password1234"}, "uniqkey": {"invite"}, "license_accepted": {"true"}}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/register", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("register = %d", res.StatusCode)
	}
	var payload struct {
		RecoveryKey string `json:"recovery_key"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.RecoveryKey == "" {
		t.Fatal("missing recovery key")
	}
	return payload.RecoveryKey
}

func TestRegisterProjectsSlugsDraftsAndRecovery(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	recovery := registerTestUser(t, server, client, csrf)
	articleBody, articleType := multipartBody(t, map[string][]string{
		"slug": {"neworigami"}, "title": {"New Origami"}, "date_year": {"jul '26"}, "description": {"Go and Vue recreation"}, "text": {"A full article body.\n\nSecond paragraph."}, "type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"},
	}, []multipartTestFile{{Field: "images", Filename: "project.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", articleBody)
	req.Header.Set("Content-Type", articleType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create article = %d", res.StatusCode)
	}
	res.Body.Close()

	draftBody, draftType := multipartBody(t, map[string][]string{"slug": {"private-notes"}, "title": {"Private Notes"}, "date_year": {"2026"}, "description": {"Hidden"}, "text": {"Draft text"}, "type": {"Photographic"}, "lifecycle": {"draft"}, "visibility": {"private"}}, []multipartTestFile{{Field: "images", Filename: "one.png", Contents: tinyPNG()}, {Field: "images", Filename: "two.png", Contents: tinyPNG()}})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", draftBody)
	req.Header.Set("Content-Type", draftType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create draft = %d", res.StatusCode)
	}
	res.Body.Close()

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/projects?limit=5")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Projects []store.PublicProject `json:"projects"`
		Total    int                   `json:"total"`
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if list.Total != 1 || list.Projects[0].Slug != "neworigami" {
		t.Fatalf("public list = %#v", list)
	}

	res, err = client.Get(server.URL + "/api/projects?admin=1&limit=5")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if list.Total != 2 {
		t.Fatalf("admin total = %d", list.Total)
	}

	res, err = client.Get(server.URL + "/api/projects?admin=1&status=Draft&limit=100")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("legacy status filter = %d; want %d", res.StatusCode, http.StatusBadRequest)
	}

	res, err = client.Get(server.URL + "/api/projects?admin=1&lifecycle=draft&scheduled=false&limit=100")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if list.Total != 1 || list.Projects[0].Publication.Lifecycle != store.LifecycleDraft {
		t.Fatalf("canonical draft list = %#v", list)
	}

	verifyBody, _ := json.Marshal(map[string]string{"username": "archive", "recovery_key": recovery})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/password-reset/verify", bytes.NewReader(verifyBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("verify recovery = %d", res.StatusCode)
	}
	res.Body.Close()
	resetBody, _ := json.Marshal(map[string]string{"username": "archive", "recovery_key": recovery, "password": "newpassword1234", "password_confirmation": "newpassword1234"})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/password-reset", bytes.NewReader(resetBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("reset = %d", res.StatusCode)
	}
	var reset struct {
		RecoveryKey string `json:"recovery_key"`
	}
	if err := json.NewDecoder(res.Body).Decode(&reset); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if reset.RecoveryKey == "" || reset.RecoveryKey == recovery {
		t.Fatal("recovery key not rotated")
	}
}

func TestProjectImageMetadataThumbnailAndGeneratedResource(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]string{
		{"title": "first title", "description": "first frame", "date": "aug 1"},
		{"title": "second title", "description": "second frame", "date": "aug 2"},
	})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {""}, "title": {"Untitled Collection"}, "date_year": {"2026"},
		"description": {"A collection."}, "text": {"Collection text."},
		"type": {"Photographic"}, "lifecycle": {"published"}, "visibility": {"public"},
		"new_image_metadata": {string(metadata)}, "thumbnail_new_index": {"1"},
	}, []multipartTestFile{
		{Field: "images", Filename: "one.png", Contents: tinyPNG()},
		{Field: "images", Filename: "two.png", Contents: tinyPNG()},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create collection = %d", res.StatusCode)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Project.LinkURL != "/projects/untitled-collection" || created.Project.ResourceName != "untitled-collection" || len(created.Project.Images) != 2 {
		t.Fatalf("created project = %#v", created.Project)
	}
	if created.Project.Images[0].Title != "first title" || created.Project.Images[0].Description != "first frame" || created.Project.Images[1].Date != "aug 2" {
		t.Fatalf("image metadata = %#v", created.Project.Images)
	}
	if created.Project.ThumbnailURL != created.Project.Images[1].URL {
		t.Fatalf("thumbnail = %q, second image = %q", created.Project.ThumbnailURL, created.Project.Images[1].URL)
	}
	if created.Project.ThumbnailImage == nil || created.Project.ThumbnailImage.Title != "second title" || created.Project.ThumbnailImage.Description != "second frame" {
		t.Fatalf("thumbnail metadata = %#v", created.Project.ThumbnailImage)
	}

	existing, _ := json.Marshal([]map[string]string{
		{"id": created.Project.Images[1].ID, "title": "revised title", "description": "revised second", "date": "aug 3"},
		{"id": created.Project.Images[0].ID, "title": "first title", "description": "first frame", "date": "aug 1"},
	})
	updateBody, updateKind := multipartBody(t, map[string][]string{
		"slug": {"field-study"}, "title": {"Untitled Collection"}, "date_year": {"2026"},
		"description": {"A collection."}, "text": {"Collection text."},
		"type": {"Photographic"}, "lifecycle": {"published"}, "visibility": {"public"},
		"existing_images": {string(existing)}, "new_image_metadata": {"[]"},
		"thumbnail_existing_url": {created.Project.Images[0].URL},
	}, nil)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/projects/untitled-collection", updateBody)
	req.Header.Set("Content-Type", updateKind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update collection = %d", res.StatusCode)
	}
	var updated struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Project.LinkURL != "/projects/field-study" || updated.Project.Images[0].Title != "revised title" || updated.Project.Images[0].Description != "revised second" {
		t.Fatalf("updated project = %#v", updated.Project)
	}
	if updated.Project.ThumbnailURL != created.Project.Images[0].URL {
		t.Fatalf("updated thumbnail = %q", updated.Project.ThumbnailURL)
	}
}

func TestMediaLibraryUsageAndStableReplacement(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	body, kind := multipartBody(t, map[string][]string{
		"title": {"Media project"}, "description": {"Uses library media."}, "text": {"Body."},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"},
	}, []multipartTestFile{{Field: "images", Filename: "source.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create media project = %d", res.StatusCode)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listing.Media) != 1 || listing.Media[0].UsageCount < 1 || len(listing.Media[0].ProjectIDs) != 1 || listing.Media[0].ProjectIDs[0] != created.Project.ID {
		t.Fatalf("media usage = %#v", listing.Media)
	}
	originalPath := listing.Media[0].Path

	replacementBody, replacementType := multipartBody(t, nil, []multipartTestFile{{Field: "image", Filename: "replacement.png", Contents: tinyPNG()}})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/media/"+strconv.FormatInt(listing.Media[0].ID, 10)+"/replace", replacementBody)
	req.Header.Set("Content-Type", replacementType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("replace media = %d", res.StatusCode)
	}
	var replaced struct {
		Media store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&replaced); err != nil {
		t.Fatal(err)
	}
	if replaced.Media.Path != originalPath || replaced.Media.OriginalName != "replacement.png" {
		t.Fatalf("replaced media = %#v", replaced.Media)
	}
}

func TestMediaCanBePromotedToPhotographResource(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	mediaBody, mediaType := multipartBody(t, nil, []multipartTestFile{{Field: "images", Filename: "study.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/media", mediaBody)
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload media = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listing.Media) != 1 {
		t.Fatalf("media listing = %#v", listing.Media)
	}
	mediaID := listing.Media[0].ID

	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/media/"+strconv.FormatInt(mediaID, 10)+"/photograph", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create photograph = %d", res.StatusCode)
	}
	var created struct {
		Photograph store.Photograph `json:"photograph"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Photograph.MediaID != mediaID || created.Photograph.ResourceID == "" {
		t.Fatalf("photograph = %#v", created.Photograph)
	}

	res, err = client.Get(server.URL + "/api/account/resources")
	if err != nil {
		t.Fatal(err)
	}
	var ontology struct {
		Resources []store.Resource `json:"resources"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ontology); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	found := false
	for _, resource := range ontology.Resources {
		if resource.ID == created.Photograph.ResourceID && resource.Kind == store.ResourceKindPhotograph {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ontology resources = %#v", ontology.Resources)
	}

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if listing.Media[0].PhotographID != created.Photograph.ID || listing.Media[0].UsageCount != 1 {
		t.Fatalf("promoted media = %#v", listing.Media[0])
	}

	req, _ = http.NewRequest(http.MethodDelete, server.URL+"/api/photographs/"+strconv.FormatInt(created.Photograph.ID, 10), nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("delete photograph = %d", res.StatusCode)
	}
	res.Body.Close()
}

func TestPublishedPhotographicProjectCanUsePhotographContentsWithoutLegacyImages(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	mediaBody, mediaType := multipartBody(t, nil, []multipartTestFile{{Field: "images", Filename: "study.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/media", mediaBody)
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload media = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var mediaListing struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&mediaListing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(mediaListing.Media) != 1 {
		t.Fatalf("media listing = %#v", mediaListing.Media)
	}

	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/media/"+strconv.FormatInt(mediaListing.Media[0].ID, 10)+"/photograph", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("promote media = %d", res.StatusCode)
	}
	var promoted struct {
		Photograph store.Photograph `json:"photograph"`
	}
	if err := json.NewDecoder(res.Body).Decode(&promoted); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	contentsJSON, _ := json.Marshal([]map[string]any{{
		"member_resource_id": promoted.Photograph.ResourceID,
		"position":           1,
	}})
	projectBody, projectType := multipartBody(t, map[string][]string{
		"slug":        {"photo-study"},
		"title":       {"Photo Study"},
		"date_year":   {"2026"},
		"description": {"An authored photograph study."},
		"text":        {""},
		"type":        {"Photographic"},
		"lifecycle":   {"published"}, "visibility": {"public"},
		"presentation_profile": {"contact_sheet"},
		"resource_contents":    {string(contentsJSON)},
	}, nil)
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", projectBody)
	req.Header.Set("Content-Type", projectType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		var message map[string]any
		_ = json.NewDecoder(res.Body).Decode(&message)
		res.Body.Close()
		t.Fatalf("create photograph project = %d %#v", res.StatusCode, message)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/projects/photo-study")
	if err != nil {
		t.Fatal(err)
	}
	var ownerView struct {
		Project  store.PublicProject        `json:"project"`
		Contents []store.ProjectContentItem `json:"contents"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ownerView); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(ownerView.Project.Images) != 0 || len(ownerView.Contents) != 1 {
		t.Fatalf("owner photograph project = %#v contents=%#v", ownerView.Project, ownerView.Contents)
	}
	if ownerView.Contents[0].Kind != store.ResourceKindPhotograph || ownerView.Contents[0].Media == nil || ownerView.Contents[0].Media.ID != mediaListing.Media[0].ID {
		t.Fatalf("owner contents = %#v", ownerView.Contents)
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/projects/photo-study")
	if err != nil {
		t.Fatal(err)
	}
	var publicView struct {
		Contents []store.ProjectContentItem `json:"contents"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicView); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(publicView.Contents) != 1 || publicView.Contents[0].ResourceID != promoted.Photograph.ResourceID {
		t.Fatalf("public contents = %#v", publicView.Contents)
	}

	res, err = publicClient.Get(server.URL + "/api/house")
	if err != nil {
		t.Fatal(err)
	}
	var house topologyResponse
	if err := json.NewDecoder(res.Body).Decode(&house); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	foundPhotograph := false
	foundContainment := false
	for _, node := range house.Nodes {
		if node.ID == promoted.Photograph.ResourceID && node.Kind == "photograph" {
			foundPhotograph = true
		}
	}
	for _, edge := range house.Edges {
		if edge.Source == ownerView.Project.ResourceID && edge.Target == promoted.Photograph.ResourceID && edge.Kind == "contains" {
			foundContainment = true
		}
	}
	if !foundPhotograph || !foundContainment {
		t.Fatalf("house photograph projection missing: node=%v containment=%v topology=%#v", foundPhotograph, foundContainment, house)
	}
}

func TestPhotographicFieldPresentationAcceptedByProjectForm(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	body, contentType := multipartBody(t, map[string][]string{
		"slug": {"field-study"}, "title": {"Field Study"}, "type": {"Photographic"},
		"lifecycle": {"draft"}, "visibility": {"private"}, "presentation_profile": {"field"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		var payload map[string]any
		_ = json.NewDecoder(res.Body).Decode(&payload)
		t.Fatalf("create field photographic project = %d %#v", res.StatusCode, payload)
	}
	var payload struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Project.PresentationProfile != store.PresentationField {
		t.Fatalf("presentation = %q, want %q", payload.Project.PresentationProfile, store.PresentationField)
	}
}

func TestProjectImageCanBeAuthoredAsPhotographDuringSave(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]any{{
		"title": "Grandma's house", "description": "Study frame", "alt_text": "Interior study",
	}})
	composition, _ := json.Marshal(map[string]map[string]string{
		"1": {"spread_id": "spread-greenhouse", "spread_note": "First contextual paragraph.\n\nSecond contextual paragraph.", "display_width": "medium"},
	})
	body, contentType := multipartBody(t, map[string][]string{
		"slug":      {"authored-on-save"},
		"title":     {"Authored on save"},
		"type":      {"Photographic"},
		"lifecycle": {"published"}, "visibility": {"public"},
		"presentation_profile":   {"slideshow"},
		"new_image_metadata":     {string(metadata)},
		"author_image_positions": {"[1]"},
		"author_image_metadata":  {string(composition)},
	}, []multipartTestFile{{Field: "images", Filename: "study.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		var message map[string]any
		_ = json.NewDecoder(res.Body).Decode(&message)
		res.Body.Close()
		t.Fatalf("create photographic project = %d %#v", res.StatusCode, message)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/projects/authored-on-save")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Project  store.PublicProject        `json:"project"`
		Contents []store.ProjectContentItem `json:"contents"`
	}
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if data.Project.Type != store.ProjectTypePhotographic || data.Project.PresentationProfile != store.PresentationSlideshow {
		t.Fatalf("photographic project = %#v", data.Project)
	}
	if len(data.Project.Images) != 1 || len(data.Contents) != 1 || data.Contents[0].Kind != store.ResourceKindPhotograph || data.Contents[0].Media == nil {
		t.Fatalf("authored save project = images %#v contents %#v", data.Project.Images, data.Contents)
	}
	if data.Contents[0].Title != "Grandma's house" || data.Contents[0].AltText != "Interior study" {
		t.Fatalf("authored photograph metadata = %#v", data.Contents[0])
	}
	if data.Contents[0].Metadata["spread_id"] != "spread-greenhouse" || data.Contents[0].Metadata["display_width"] != "medium" || data.Contents[0].Metadata["spread_note"] != "First contextual paragraph.\n\nSecond contextual paragraph." {
		t.Fatalf("authored photograph composition metadata = %#v", data.Contents[0].Metadata)
	}
}

func TestMediaLibraryAssetCanBeSelectedAsDedicatedThumbnail(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	mediaBody, mediaType := multipartBody(t, nil, []multipartTestFile{{Field: "image", Filename: "thumbnail.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/media", mediaBody)
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("upload media = %d", res.StatusCode)
	}
	var uploaded struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&uploaded); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(uploaded.Media) != 1 {
		t.Fatalf("uploaded media = %#v", uploaded.Media)
	}

	projectBody, projectType := multipartBody(t, map[string][]string{
		"title":     {"Thumbnail only"},
		"type":      {"Article"},
		"lifecycle": {"draft"}, "visibility": {"private"},
		"thumbnail_media_id": {strconv.FormatInt(uploaded.Media[0].ID, 10)},
	}, nil)
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", projectBody)
	req.Header.Set("Content-Type", projectType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create project = %d: %s", res.StatusCode, body)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Project.ThumbnailURL != uploaded.Media[0].URL {
		t.Fatalf("thumbnail = %q, media = %q", created.Project.ThumbnailURL, uploaded.Media[0].URL)
	}
	if created.Project.ThumbnailImage == nil || created.Project.ThumbnailImage.ID != "thumbnail" || len(created.Project.Images) != 0 {
		t.Fatalf("media thumbnail should remain a dedicated thumbnail: %#v", created.Project)
	}

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listing.Media) != 1 || listing.Media[0].UsageCount != 1 || len(listing.Media[0].ProjectIDs) != 1 || listing.Media[0].ProjectIDs[0] != created.Project.ID {
		t.Fatalf("thumbnail media usage = %#v", listing.Media)
	}
}

func TestProjectUploadExceedsLegacyTenMegabyteLimit(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	largeImage := make([]byte, (10<<20)+1)
	copy(largeImage, tinyPNG())
	body, kind := multipartBody(t, map[string][]string{
		"title": {"Large photograph"}, "date_year": {"2026"},
		"description": {"Upload limit regression."}, "text": {"Large image body."},
		"type": {"Article"}, "lifecycle": {"draft"}, "visibility": {"private"},
	}, []multipartTestFile{{Field: "images", Filename: "large.png", Contents: largeImage}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("large project upload = %d", res.StatusCode)
	}
}

func TestProjectFormValidation(t *testing.T) {
	values := url.Values{"slug": {"field-notes"}, "title": {"Field Notes"}, "date_year": {""}, "description": {"Summary"}, "type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}}
	r := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewBufferString(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p, err := projectFromForm(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateProjectContent(p, nil, nil, 0); err == nil || err.Error() != "content is required before publishing" {
		t.Fatalf("missing content = %v", err)
	}
	values.Set("text", "Full text")
	r = httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewBufferString(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p, err = projectFromForm(r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Slug != "field-notes" || p.DateYear != "" || p.Publication.Lifecycle != store.LifecyclePublished || p.Publication.Visibility != store.VisibilityPublic {
		t.Fatalf("project = %#v", p)
	}
}

func csrfCookie(t *testing.T, jar http.CookieJar, rawURL string) string {
	t.Helper()
	parsed, _ := url.Parse(rawURL)
	for _, item := range jar.Cookies(parsed) {
		if item.Name == auth.CSRFCookieName {
			return item.Value
		}
	}
	t.Fatal("CSRF cookie not found")
	return ""
}
func multipartBody(t *testing.T, fields map[string][]string, files []multipartTestFile) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, values := range fields {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, file := range files {
		part, err := writer.CreateFormFile(file.Field, file.Filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file.Contents); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}
func tinyPNG() []byte {
	return []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, 0, 0, 0, 1, 0, 0, 0, 1, 8, 4, 0, 0, 0, 181, 28, 12, 2, 0, 0, 0, 11, 73, 68, 65, 84, 120, 218, 99, 252, 255, 31, 0, 3, 3, 2, 0, 238, 254, 95, 245, 0, 0, 0, 0, 73, 69, 78, 68, 174, 66, 96, 130}
}

func TestAdvancedArchiveStudioFeatures(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	// A protected unlisted project remains addressable but does not expose its body.
	createBody, createType := multipartBody(t, map[string][]string{
		"slug": {"first-address"}, "title": {"Protected Study"}, "description": {"A private study."},
		"text": {"Protected body."}, "type": {"Article"}, "lifecycle": {"published"}, "visibility": {"unlisted"},
		"project_password": {"correct-horse"}, "password_hint": {"two words"},
	}, []multipartTestFile{{Field: "images", Filename: "protected.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", createBody)
	req.Header.Set("Content-Type", createType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("create protected project = %d: %s", res.StatusCode, payload)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !created.Project.PasswordProtected {
		t.Fatal("project should report password protection")
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/projects/first-address")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusLocked {
		t.Fatalf("protected project = %d", res.StatusCode)
	}
	var locked map[string]any
	if err := json.NewDecoder(res.Body).Decode(&locked); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if required, _ := locked["password_required"].(bool); !required {
		t.Fatalf("locked response = %#v", locked)
	}

	// Unlock uses a CSRF-bearing anonymous client and returns the complete project.
	publicJar, _ := cookiejar.New(nil)
	unlockClient := &http.Client{Transport: server.Client().Transport, Jar: publicJar}
	if _, err := unlockClient.Get(server.URL + "/api/session"); err != nil {
		t.Fatal(err)
	}
	publicCSRF := csrfCookie(t, publicJar, server.URL)
	unlockPayload, _ := json.Marshal(map[string]string{"password": "correct-horse"})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects/first-address/unlock", bytes.NewReader(unlockPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", publicCSRF)
	res, err = unlockClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("unlock project = %d", res.StatusCode)
	}
	res.Body.Close()

	// Changing a slug retains the previous address as canonical URL history.
	updateBody, updateType := multipartBody(t, map[string][]string{
		"slug": {"second-address"}, "title": {"Protected Study"}, "description": {"A private study."},
		"text": {"Protected body."}, "type": {"Article"}, "lifecycle": {"published"}, "visibility": {"unlisted"},
		"password_hint": {"two words"}, "new_image_metadata": {"[]"},
	}, nil)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/projects/first-address", updateBody)
	req.Header.Set("Content-Type", updateType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("update slug = %d: %s", res.StatusCode, payload)
	}
	res.Body.Close()
	res, err = client.Get(server.URL + "/api/projects/first-address")
	if err != nil {
		t.Fatal(err)
	}
	var alias struct {
		Project    store.PublicProject `json:"project"`
		Redirected bool                `json:"redirected"`
	}
	if err := json.NewDecoder(res.Body).Decode(&alias); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !alias.Redirected || alias.Project.LinkURL != "/articles/second-address" {
		t.Fatalf("URL history = %#v", alias)
	}

	// Private review links bypass both publication and password gates while active.
	reviewPayload, _ := json.Marshal(map[string]any{"label": "curator", "expires_in": 4, "expires_unit": "hours"})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects/second-address/review-links", bytes.NewReader(reviewPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create review link = %d", res.StatusCode)
	}
	var review struct {
		URL        string                 `json:"url"`
		ReviewLink store.PublicReviewLink `json:"review_link"`
	}
	if err := json.NewDecoder(res.Body).Decode(&review); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if review.URL == "" {
		t.Fatal("missing review URL")
	}
	if review.ReviewLink.ExpiresAt == nil {
		t.Fatal("missing duration-based review expiration")
	}
	remaining := time.Until(*review.ReviewLink.ExpiresAt)
	if remaining < 3*time.Hour+50*time.Minute || remaining > 4*time.Hour+time.Minute {
		t.Fatalf("unexpected review expiration: %v", remaining)
	}
	if review.ReviewLink.RevokedAt != nil || review.ReviewLink.LastUsed != nil {
		t.Fatalf("new review link includes zero-value activity fields: %#v", review.ReviewLink)
	}
	res, err = publicClient.Get(server.URL + "/api" + review.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("review access = %d", res.StatusCode)
	}
	res.Body.Close()

	// Revoked review URLs fail closed instead of falling back to a project's
	// normal visibility. This also prevents stale public review URLs from
	// remaining usable after revocation.
	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/projects/second-address/review-links/%d", server.URL, review.ReviewLink.ID), nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("revoke review link = %d", res.StatusCode)
	}
	res.Body.Close()
	res, err = publicClient.Get(server.URL + "/api" + review.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked review access = %d, want %d", res.StatusCode, http.StatusNotFound)
	}
	res.Body.Close()

	// Even after the project becomes public, the explicitly revoked review URL
	// remains invalid rather than falling back to the public route.
	publishBody, publishType := multipartBody(t, map[string][]string{
		"slug": {"second-address"}, "title": {"Protected Study"}, "description": {"A public study."},
		"text": {"Public body."}, "type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"},
		"clear_project_password": {"true"}, "new_image_metadata": {"[]"},
	}, nil)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/projects/second-address", publishBody)
	req.Header.Set("Content-Type", publishType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("publish project after review revocation = %d: %s", res.StatusCode, payload)
	}
	res.Body.Close()
	res, err = publicClient.Get(server.URL + "/api/projects/second-address")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public project access = %d", res.StatusCode)
	}
	res.Body.Close()
	res, err = publicClient.Get(server.URL + "/api" + review.URL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked public review URL = %d, want %d", res.StatusCode, http.StatusNotFound)
	}
	res.Body.Close()

	// Repeated binary uploads reuse the same media asset by content hash.
	duplicateBytes := append(append([]byte(nil), tinyPNG()...), 0x01)
	mediaBody, mediaType := multipartBody(t, nil, []multipartTestFile{
		{Field: "images", Filename: "one.png", Contents: duplicateBytes},
		{Field: "images", Filename: "duplicate.png", Contents: duplicateBytes},
	})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/media", mediaBody)
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("deduplicated media upload = %d", res.StatusCode)
	}
	var mediaResult struct {
		Media        []store.PublicMediaAsset `json:"media"`
		Deduplicated int                      `json:"deduplicated"`
	}
	if err := json.NewDecoder(res.Body).Decode(&mediaResult); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if mediaResult.Deduplicated != 1 || len(mediaResult.Media) != 2 || mediaResult.Media[0].ID != mediaResult.Media[1].ID {
		t.Fatalf("media dedup = %#v", mediaResult)
	}

	// Exhibitions can reference the existing project and are publicly readable when published.
	exhibitionPayload, _ := json.Marshal(map[string]any{
		"title": "Night Studies", "slug": "night-studies", "text": "A sequence.", "lifecycle": "published", "visibility": "public",
		"items": []map[string]any{{"project_id": created.Project.ID, "caption": "opening"}},
	})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/exhibitions", bytes.NewReader(exhibitionPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create exhibition = %d", res.StatusCode)
	}
	res.Body.Close()
	res, err = publicClient.Get(server.URL + "/api/exhibitions/night-studies")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public exhibition = %d", res.StatusCode)
	}
	res.Body.Close()

	for _, path := range []string{"/api/account/health", "/api/account/deployment", "/api/account/audit"} {
		res, err = client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s = %d", path, res.StatusCode)
		}
		res.Body.Close()
	}
}

func TestProjectImageMetadataRoundTrip(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, err := json.Marshal([]map[string]any{{
		"title": "windowtiles", "date": "03 03", "description": "winter window study",
		"alt_text": "A window set into a brick wall", "focal_x": 50, "focal_y": 50,
	}})
	if err != nil {
		t.Fatal(err)
	}
	body, contentType := multipartBody(t, map[string][]string{
		"title": {"Lightbox Metadata"}, "text": {"Body"}, "description": {"Study"},
		"type": {"Photographic"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_image_metadata": {string(metadata)},
	}, []multipartTestFile{{Field: "images", Filename: "window.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("create project = %d: %s", res.StatusCode, payload)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(created.Project.Images) != 1 {
		t.Fatalf("image count = %d", len(created.Project.Images))
	}
	image := created.Project.Images[0]
	if image.Title != "windowtiles" || image.Date != "03 03" || image.Description != "winter window study" {
		t.Fatalf("image metadata = %#v", image)
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api" + created.Project.LinkURL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("public project = %d", res.StatusCode)
	}
	var public struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&public); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	image = public.Project.Images[0]
	if image.Title != "windowtiles" || image.Date != "03 03" || image.Description != "winter window study" {
		t.Fatalf("public image metadata = %#v", image)
	}
}

func TestAboutImagePresentationRoundTrip(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	body, contentType := multipartBody(t, map[string][]string{
		"text": {"About text"}, "action": {"publish"}, "contact_links": {"[]"},
		"image_title": {""}, "image_date": {"aug 4"}, "image_description": {"about image note"},
		"image_alt_text": {"A test image"}, "image_display_size": {"medium"},
	}, []multipartTestFile{{Field: "image", Filename: "about.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/admin/about", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("publish about = %d: %s", res.StatusCode, payload)
	}
	res.Body.Close()

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/about")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get about = %d", res.StatusCode)
	}
	var payload struct {
		About store.PublicAboutPage `json:"about"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if payload.About.Image == nil {
		t.Fatal("about image missing")
	}
	if payload.About.Image.Title != "untitled" || payload.About.Image.Date != "aug 4" || payload.About.Image.Description != "about image note" {
		t.Fatalf("about image metadata = %#v", payload.About.Image)
	}
	if payload.About.ImageDisplaySize != store.AboutImageSizeMedium {
		t.Fatalf("about image size = %q", payload.About.ImageDisplaySize)
	}
}

func TestProjectAssetsAndPublishedWorkingCopyIsolation(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	assetMetadata, _ := json.Marshal([]map[string]any{{
		"title": "published notes", "display_mode": "inline", "download_enabled": true,
	}})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {"asset-work"}, "title": {"Asset Work"}, "description": {"Files."}, "text": {"Files."},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_asset_metadata": {string(assetMetadata)},
	}, []multipartTestFile{
		{Field: "images", Filename: "cover.png", Contents: tinyPNG()},
		{Field: "assets", Filename: "notes.txt", Contents: []byte("published text\n")},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create asset project = %d: %s", res.StatusCode, contents)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(created.Project.Assets) != 1 || created.Project.Assets[0].Format != "txt" {
		t.Fatalf("created assets = %#v", created.Project.Assets)
	}
	publishedAsset := created.Project.Assets[0]

	public := &http.Client{Transport: server.Client().Transport}
	res, err = public.Get(server.URL + publishedAsset.ContentURL)
	if err != nil {
		t.Fatal(err)
	}
	contents, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || string(contents) != "published text\n" {
		t.Fatalf("published content = %d %q", res.StatusCode, contents)
	}

	existingImages, _ := json.Marshal(created.Project.Images)
	workingMetadata, _ := json.Marshal([]map[string]any{{
		"title": "working notes", "display_mode": "inline", "download_enabled": true,
	}})
	update, updateKind := multipartBody(t, map[string][]string{
		"slug": {"asset-work-revised"}, "title": {"Asset Work (working)"}, "description": {"Files."}, "text": {"Working copy."},
		"type": {"Article"}, "lifecycle": {"draft"}, "visibility": {"private"}, "working_copy": {"true"},
		"existing_images": {string(existingImages)}, "existing_assets": {"[]"}, "new_asset_metadata": {string(workingMetadata)},
	}, []multipartTestFile{{Field: "assets", Filename: "working.txt", Contents: []byte("working text\n")}})
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/projects/asset-work", update)
	req.Header.Set("Content-Type", updateKind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("save working copy = %d: %s", res.StatusCode, contents)
	}
	var updated struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(updated.Project.Assets) != 1 || !updated.Project.WorkingChanges {
		t.Fatalf("working project = %#v", updated.Project)
	}
	workingAsset := updated.Project.Assets[0]

	res, err = public.Get(server.URL + "/api/projects/asset-work")
	if err != nil {
		t.Fatal(err)
	}
	var publicProject struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&publicProject); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if publicProject.Project.Title != "Asset Work" || len(publicProject.Project.Assets) != 1 || publicProject.Project.Assets[0].ID != publishedAsset.ID {
		t.Fatalf("public working snapshot leaked: %#v", publicProject.Project)
	}
	res, err = public.Get(server.URL + "/api/projects/asset-work-revised")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unpublished working route status = %d", res.StatusCode)
	}

	res, err = public.Get(server.URL + workingAsset.ContentURL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("working asset public status = %d", res.StatusCode)
	}
	res, err = public.Get(server.URL + publishedAsset.ContentURL)
	if err != nil {
		t.Fatal(err)
	}
	contents, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || string(contents) != "published text\n" {
		t.Fatalf("published asset after working edit = %d %q", res.StatusCode, contents)
	}

	res, err = public.Get(server.URL + "/uploads/assets/guessed.txt")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("direct project asset path = %d", res.StatusCode)
	}
}

func TestProjectDocumentFormatsAndDownloadOnlyODT(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	var odt bytes.Buffer
	zw := zip.NewWriter(&odt)
	entry, _ := zw.Create("mimetype")
	_, _ = entry.Write([]byte("application/vnd.oasis.opendocument.text"))
	_ = zw.Close()
	metadata, _ := json.Marshal([]map[string]any{
		{"title": "", "display_mode": "viewer", "download_enabled": true},
		{"title": "manuscript", "display_mode": "downloads", "download_enabled": true},
	})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {"documents"}, "title": {"Documents"}, "description": {"Documents."}, "text": {"Documents."},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_asset_metadata": {string(metadata)},
	}, []multipartTestFile{
		{Field: "images", Filename: "cover.png", Contents: tinyPNG()},
		{Field: "assets", Filename: "document.pdf", Contents: []byte("%PDF-1.4\n%%EOF\n")},
		{Field: "assets", Filename: "manuscript.odt", Contents: odt.Bytes()},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create document project = %d: %s", res.StatusCode, contents)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(created.Project.Assets) != 2 {
		t.Fatalf("document assets = %#v", created.Project.Assets)
	}
	var odtAsset, pdfAsset store.PublicProjectAsset
	for _, asset := range created.Project.Assets {
		if asset.Format == "odt" {
			odtAsset = asset
		} else if asset.Format == "pdf" {
			pdfAsset = asset
		}
	}
	if pdfAsset.Title != "document.pdf" {
		t.Fatalf("blank uploaded asset title = %q, want original filename", pdfAsset.Title)
	}
	public := &http.Client{Transport: server.Client().Transport}
	res, err = public.Get(server.URL + pdfAsset.ContentURL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("X-Frame-Options") != "SAMEORIGIN" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatalf("PDF viewer headers = %d %q %q", res.StatusCode, res.Header.Get("X-Frame-Options"), res.Header.Get("Content-Security-Policy"))
	}
	res, err = public.Get(server.URL + odtAsset.ContentURL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("ODT content status = %d", res.StatusCode)
	}
	res, err = public.Get(server.URL + odtAsset.DownloadURL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Disposition"), "manuscript.odt") {
		t.Fatalf("ODT download = %d %q", res.StatusCode, res.Header.Get("Content-Disposition"))
	}
}

func TestWriteJPEGAsPDF(t *testing.T) {
	var out bytes.Buffer
	if err := writeJPEGAsPDF(&out, []byte{0xff, 0xd8, 0xff, 0xd9}, 10, 10); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-1.4")) || !bytes.Contains(out.Bytes(), []byte("/DCTDecode")) || !bytes.Contains(out.Bytes(), []byte("%%EOF")) {
		t.Fatalf("unexpected PDF output: %q", out.Bytes()[:min(out.Len(), 80)])
	}
}

func TestMergeProjectAssetReplacementPreservesVersion(t *testing.T) {
	created := time.Now().UTC().Add(-time.Hour)
	old := store.ProjectAsset{ID: "asset-1", Kind: store.AssetKindText, Format: "txt", Title: "notes", OriginalName: "notes.txt", Path: "assets/old.txt", MIMEType: "text/plain", SizeBytes: 3, SHA256: "old", DisplayMode: store.AssetDisplayInline, DownloadEnabled: true, CreatedAt: created, UpdatedAt: created}
	retained := old
	retained.Title = "renamed notes"
	replacement := store.ProjectAsset{ID: "temporary", ReplacementFor: old.ID, Kind: store.AssetKindText, Format: "txt", OriginalName: "new.txt", Path: "assets/new.txt", MIMEType: "text/plain", SizeBytes: 4, SHA256: "new", DisplayMode: store.AssetDisplayDownloads, DownloadEnabled: false, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	merged, err := mergeProjectAssets([]store.ProjectAsset{old}, []store.ProjectAsset{retained}, []store.ProjectAsset{replacement})
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 || merged[0].ID != old.ID || merged[0].Path != "assets/new.txt" || merged[0].Title != "renamed notes" || len(merged[0].Versions) != 1 || merged[0].Versions[0].Path != old.Path || !merged[0].CreatedAt.Equal(created) {
		t.Fatalf("merged replacement = %#v", merged)
	}
}

func TestStaticExportIncludesPublishedFilesAndScopedManifest(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]any{{
		"title": "download notes", "display_mode": "downloads", "download_enabled": true,
	}})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {"static-work"}, "title": {"Static Work"}, "description": {"Exported."}, "text": {"Static body."},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_asset_metadata": {string(metadata)},
	}, []multipartTestFile{
		{Field: "images", Filename: "cover.png", Contents: tinyPNG()},
		{Field: "assets", Filename: "notes.txt", Contents: []byte("static notes\n")},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create static project = %d: %s", res.StatusCode, contents)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/account/static-export")
	if err != nil {
		t.Fatal(err)
	}
	archive, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || len(archive) == 0 {
		t.Fatalf("static export = %d (%d bytes)", res.StatusCode, len(archive))
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		contents, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[file.Name] = contents
	}
	for _, required := range []string{"index.html", "about.html", "projects/static-work.html", "style.css", "manifest.json"} {
		if _, exists := entries[required]; !exists {
			t.Fatalf("static export missing %s; entries=%v", required, entries)
		}
	}
	if !strings.Contains(string(entries["projects/static-work.html"]), "download notes") {
		t.Fatal("static project page omitted project asset")
	}
	var manifest struct {
		ProjectCount int               `json:"project_count"`
		Files        map[string]string `json:"files"`
	}
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ProjectCount != 1 || manifest.Files["projects/static-work.html"] == "" {
		t.Fatalf("static manifest = %#v", manifest)
	}
	for path := range manifest.Files {
		if strings.Contains(path, "database") || strings.Contains(path, "backups") {
			t.Fatalf("static manifest leaked private path %q", path)
		}
	}
}

func TestBulkProjectDeletion(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	for _, slug := range []string{"bulk-one", "bulk-two"} {
		body, kind := multipartBody(t, map[string][]string{
			"slug": {slug}, "title": {slug}, "description": {"bulk project"}, "text": {"body"},
			"type": {"Article"}, "lifecycle": {"draft"}, "visibility": {"private"},
		}, []multipartTestFile{{Field: "images", Filename: slug + ".png", Contents: tinyPNG()}})
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
		req.Header.Set("Content-Type", kind)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusCreated {
			contents, _ := io.ReadAll(res.Body)
			res.Body.Close()
			t.Fatalf("create %s = %d: %s", slug, res.StatusCode, contents)
		}
		res.Body.Close()
	}

	res, err := client.Get(server.URL + "/api/projects?admin=1&limit=100")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Projects []store.PublicProject `json:"projects"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listing.Projects) != 2 {
		t.Fatalf("projects before delete = %d", len(listing.Projects))
	}

	payload, _ := json.Marshal(map[string]any{"ids": []int64{listing.Projects[0].ID}, "delete": true})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects/bulk", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("bulk delete = %d: %s", res.StatusCode, contents)
	}
	var deleted struct {
		Deleted int `json:"deleted"`
	}
	if err := json.NewDecoder(res.Body).Decode(&deleted); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if deleted.Deleted != 1 {
		t.Fatalf("deleted = %d", deleted.Deleted)
	}

	res, err = client.Get(server.URL + "/api/projects?admin=1&limit=100")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listing.Projects) != 1 {
		t.Fatalf("projects after delete = %d", len(listing.Projects))
	}
}

func TestAccountAssetStatsAndAssetIndex(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	var archive bytes.Buffer
	archiveWriter := zip.NewWriter(&archive)
	archiveEntry, _ := archiveWriter.Create("readme.txt")
	_, _ = archiveEntry.Write([]byte("archive"))
	_ = archiveWriter.Close()

	var odt bytes.Buffer
	odtWriter := zip.NewWriter(&odt)
	mimetype, _ := odtWriter.Create("mimetype")
	_, _ = mimetype.Write([]byte("application/vnd.oasis.opendocument.text"))
	_ = odtWriter.Close()

	metadata, _ := json.Marshal([]map[string]any{
		{"title": "audio", "display_mode": "viewer", "download_enabled": true},
		{"title": "pdf", "display_mode": "viewer", "download_enabled": true},
		{"title": "odt", "display_mode": "downloads", "download_enabled": true},
		{"title": "text", "display_mode": "inline", "download_enabled": true},
		{"title": "archive", "display_mode": "downloads", "download_enabled": true},
	})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {"asset-counts"}, "title": {"Asset Counts"}, "description": {"assets"}, "text": {"body"},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_asset_metadata": {string(metadata)},
	}, []multipartTestFile{
		{Field: "images", Filename: "cover.png", Contents: tinyPNG()},
		{Field: "assets", Filename: "audio.mp3", Contents: append([]byte("ID3"), make([]byte, 64)...)},
		{Field: "assets", Filename: "document.pdf", Contents: []byte("%PDF-1.4\n%%EOF\n")},
		{Field: "assets", Filename: "manuscript.odt", Contents: odt.Bytes()},
		{Field: "assets", Filename: "notes.txt", Contents: []byte("notes\n")},
		{Field: "assets", Filename: "source.zip", Contents: archive.Bytes()},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create assets project = %d: %s", res.StatusCode, contents)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/account")
	if err != nil {
		t.Fatal(err)
	}
	var account struct {
		Stats map[string]int `json:"stats"`
	}
	if err := json.NewDecoder(res.Body).Decode(&account); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if account.Stats["uploaded_audio"] != 1 || account.Stats["uploaded_documents"] != 3 || account.Stats["uploaded_zips"] != 1 {
		t.Fatalf("asset stats = %#v", account.Stats)
	}

	res, err = client.Get(server.URL + "/api/account/assets")
	if err != nil {
		t.Fatal(err)
	}
	var assetIndex struct {
		Assets []store.PublicProjectAsset `json:"assets"`
	}
	if err := json.NewDecoder(res.Body).Decode(&assetIndex); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(assetIndex.Assets) != 5 {
		t.Fatalf("account asset index = %d", len(assetIndex.Assets))
	}
	for _, asset := range assetIndex.Assets {
		if asset.Kind == store.AssetKindAudio && asset.DisplayMode != store.AssetDisplayInline {
			t.Fatalf("audio display mode = %q", asset.DisplayMode)
		}
	}
}

func TestUserPhotoBecomesDefaultAboutImage(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	body, kind := multipartBody(t, nil, []multipartTestFile{{Field: "photo", Filename: "owner.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/photo", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	contents, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("upload user photo = %d: %s", res.StatusCode, contents)
	}

	res, err = client.Get(server.URL + "/api/about")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var response struct {
		About store.PublicAboutPage `json:"about"`
	}
	if err := json.NewDecoder(res.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.About.Image == nil || response.About.ImageURL != "/flowerpress-default.jpg" {
		t.Fatalf("about user-photo fallback = %#v", response.About)
	}
	if response.About.Image.Title != "untitled" || response.About.Image.AltText != "Flowerpress default image" {
		t.Fatalf("about user-photo metadata = %#v", response.About.Image)
	}
}

func TestAuthenticatedFaviconUpload(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	icon := []byte{0x00, 0x00, 0x01, 0x00, 0x01, 0x00}
	body, kind := multipartBody(t, nil, []multipartTestFile{{Field: "favicon", Filename: "favicon.ico", Contents: icon}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/favicon", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	contents, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("upload favicon = %d: %s", res.StatusCode, contents)
	}

	res, err = client.Get(server.URL + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, icon) {
		t.Fatalf("favicon response = %d %v", res.StatusCode, got)
	}
}

func TestRegistrationFaviconAndLocalBackup(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	icon := []byte{0x00, 0x00, 0x01, 0x00, 0x01, 0x00}
	body, kind := multipartBody(t, map[string][]string{
		"username": {"archive"}, "password": {"password1234"}, "password_confirmation": {"password1234"},
		"uniqkey": {"invite"}, "license_accepted": {"true"},
	}, []multipartTestFile{{Field: "favicon", Filename: "favicon.ico", Contents: icon}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/register", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("register with favicon = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, icon) {
		t.Fatalf("favicon response = %d %v", res.StatusCode, got)
	}

	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/account/local-backup", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create local backup = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/account/local-backup")
	if err != nil {
		t.Fatal(err)
	}
	var status struct {
		Backup struct {
			Exists bool  `json:"exists"`
			Size   int64 `json:"size_bytes"`
		} `json:"backup"`
	}
	if err := json.NewDecoder(res.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !status.Backup.Exists || status.Backup.Size < 1 {
		t.Fatalf("local backup status = %#v", status.Backup)
	}

	res, err = client.Get(server.URL + "/api/account/deployment")
	if err != nil {
		t.Fatal(err)
	}
	var deployment struct {
		Deployment struct {
			LastBackup string `json:"last_backup"`
		} `json:"deployment"`
	}
	if err := json.NewDecoder(res.Body).Decode(&deployment); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if deployment.Deployment.LastBackup != "local-site-archive.zip" {
		t.Fatalf("deployment last backup = %q", deployment.Deployment.LastBackup)
	}

	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/account/local-backup/restore", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		contents, _ := io.ReadAll(res.Body)
		t.Fatalf("restore local backup = %d %s", res.StatusCode, contents)
	}
	res.Body.Close()
}

func TestProjectImageSequenceSupportsNewUploads(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]string{{"title": "first"}, {"title": "second"}})
	sequence, _ := json.Marshal([]string{"new:1", "new:0"})
	body, kind := multipartBody(t, map[string][]string{
		"title": {"Sequenced collection"}, "description": {"Order test."}, "text": {"Body."},
		"type": {"Photographic"}, "lifecycle": {"draft"}, "visibility": {"private"},
		"new_image_metadata": {string(metadata)}, "image_sequence": {string(sequence)},
	}, []multipartTestFile{
		{Field: "images", Filename: "first.png", Contents: tinyPNG()},
		{Field: "images", Filename: "second.png", Contents: tinyPNG()},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("create sequenced project = %d: %s", res.StatusCode, payload)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if len(created.Project.Images) != 2 || created.Project.Images[0].Title != "second" || created.Project.Images[1].Title != "first" {
		t.Fatalf("project image order = %#v", created.Project.Images)
	}
}

func TestAccountExportIsZIPAttachment(t *testing.T) {
	server, client, _ := newAuthenticatedTestServer(t)
	defer server.Close()

	res, err := client.Get(server.URL + "/api/account/export")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); !strings.Contains(got, "application/zip") {
		t.Fatalf("export content type = %q", got)
	}
	if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, "flowerpress-") || !strings.Contains(got, ".zip") {
		t.Fatalf("export disposition = %q", got)
	}
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatalf("export is not a valid ZIP: %v", err)
	}
	found := false
	var manifest store.ContentExport
	for _, file := range archive.File {
		if file.Name != "content.json" {
			continue
		}
		found = true
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(reader).Decode(&manifest); err != nil {
			_ = reader.Close()
			t.Fatal(err)
		}
		_ = reader.Close()
		break
	}
	if !found {
		t.Fatal("export ZIP is missing content.json")
	}
	if manifest.Version != store.ContentExportVersion {
		t.Fatalf("export manifest version = %d, want %d", manifest.Version, store.ContentExportVersion)
	}
	if !manifest.HouseOrbitGlobals.Initialized {
		t.Fatal("export manifest is missing House orbital defaults")
	}
	if manifest.ProjectIndexLayout != "classic" {
		t.Fatalf("export manifest project layout = %q, want classic", manifest.ProjectIndexLayout)
	}
}

func TestAccountV7ArchiveRoundTripRestore(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	res, err := client.Get(server.URL + "/api/account/export")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", res.StatusCode)
	}

	body, kind := multipartBody(t, nil, []multipartTestFile{{Field: "archive", Filename: "v7-site-archive.zip", Contents: payload}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/restore", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		contents, _ := io.ReadAll(res.Body)
		t.Fatalf("v7 round-trip restore = %d: %s", res.StatusCode, contents)
	}
}

func TestAccountRestoreRejectsTamperedOntologyManifest(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	res, err := client.Get(server.URL + "/api/account/export")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	var manifest store.ContentExport
	for _, file := range archive.File {
		if file.Name != "content.json" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		err = json.NewDecoder(reader).Decode(&manifest)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if manifest.Version != store.ContentExportVersion || manifest.Integrity.OntologySHA256 == "" {
		t.Fatalf("unexpected exported manifest = %#v", manifest.Integrity)
	}
	manifest.Integrity.OntologySHA256 = strings.Repeat("0", 64)
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var tampered bytes.Buffer
	writer := zip.NewWriter(&tampered)
	entry, err := writer.Create("content.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(manifestJSON); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	body, kind := multipartBody(t, nil, []multipartTestFile{{Field: "archive", Filename: "tampered.zip", Contents: tampered.Bytes()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/restore", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnprocessableEntity {
		contents, _ := io.ReadAll(res.Body)
		t.Fatalf("tampered restore status = %d: %s", res.StatusCode, contents)
	}
	contents, _ := io.ReadAll(res.Body)
	if !bytes.Contains(contents, []byte("integrity")) {
		t.Fatalf("tampered restore response = %s", contents)
	}
}

func TestHouseWordCountUsesWholeWords(t *testing.T) {
	if got := houseWordCount("house HOUSE houseboat", "a house, beside the house."); got != 4 {
		t.Fatalf("houseWordCount = %d, want 4", got)
	}
}

func TestProjectCanReuseExistingAsset(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	metadata, _ := json.Marshal([]map[string]any{{
		"title": "source notes", "display_mode": "inline", "download_enabled": true,
	}})
	body, kind := multipartBody(t, map[string][]string{
		"slug": {"asset-source"}, "title": {"Asset Source"}, "text": {"source"},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "new_asset_metadata": {string(metadata)},
	}, []multipartTestFile{{Field: "assets", Filename: "source.txt", Contents: []byte("shared file\n")}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create source project = %d: %s", res.StatusCode, contents)
	}
	var source struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&source); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(source.Project.Assets) != 1 {
		t.Fatalf("source assets = %d", len(source.Project.Assets))
	}

	reused, _ := json.Marshal([]map[string]any{{
		"project_id":       source.Project.ID,
		"asset_id":         source.Project.Assets[0].ID,
		"title":            "reused notes",
		"display_mode":     "inline",
		"download_enabled": true,
	}})
	body, kind = multipartBody(t, map[string][]string{
		"slug": {"asset-target"}, "title": {"Asset Target"}, "text": {"target"},
		"type": {"Article"}, "lifecycle": {"published"}, "visibility": {"public"}, "library_assets": {string(reused)},
	}, nil)
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create target project = %d: %s", res.StatusCode, contents)
	}
	var target struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&target); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(target.Project.Assets) != 1 || target.Project.Assets[0].Title != "reused notes" {
		t.Fatalf("target assets = %#v", target.Project.Assets)
	}
	if target.Project.Assets[0].ID == source.Project.Assets[0].ID {
		t.Fatal("reused asset should receive a project-local ID")
	}
}

func TestPrivateExhibitionReviewLinks(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	publicClient := &http.Client{}

	payload, _ := json.Marshal(map[string]any{
		"title": "Private Arrangement", "slug": "private-arrangement", "lifecycle": "draft", "visibility": "private",
		"curated_project_ids": []int64{77},
	})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/exhibitions", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create private exhibition = %d", res.StatusCode)
	}
	var created struct {
		Exhibition store.PublicExhibition `json:"exhibition"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(created.Exhibition.CuratedProjectIDs) != 1 || created.Exhibition.CuratedProjectIDs[0] != 77 {
		t.Fatalf("curated ids = %#v", created.Exhibition.CuratedProjectIDs)
	}

	res, err = publicClient.Get(server.URL + "/api/exhibitions/private-arrangement")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("private exhibition without review = %d", res.StatusCode)
	}
	res.Body.Close()

	reviewPayload, _ := json.Marshal(map[string]any{"label": "curator", "expires_in": 1, "expires_unit": "days"})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/exhibitions/private-arrangement/review-links", bytes.NewReader(reviewPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create exhibition review = %d", res.StatusCode)
	}
	var review struct {
		ReviewLink store.PublicExhibitionReviewLink `json:"review_link"`
		URL        string                           `json:"url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&review); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if review.URL == "" {
		t.Fatal("missing exhibition review URL")
	}

	reviewAPIURL := strings.Replace(review.URL, "/exhibitions/", "/api/exhibitions/", 1)
	res, err = publicClient.Get(server.URL + reviewAPIURL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("private exhibition with review = %d", res.StatusCode)
	}
	res.Body.Close()

	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/exhibitions/private-arrangement/review-links/%d", server.URL, review.ReviewLink.ID), nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("revoke exhibition review = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = publicClient.Get(server.URL + reviewAPIURL)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked exhibition review = %d", res.StatusCode)
	}
	res.Body.Close()
}

func TestAccountResourceRelationshipCRUD(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	createProject := func(title string) store.PublicProject {
		t.Helper()
		body, kind := multipartBody(t, map[string][]string{
			"title":     {title},
			"type":      {"Document"},
			"lifecycle": {"draft"}, "visibility": {"private"},
		}, nil)
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
		req.Header.Set("Content-Type", kind)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create project %q = %d", title, res.StatusCode)
		}
		var response struct {
			Project store.PublicProject `json:"project"`
		}
		if err := json.NewDecoder(res.Body).Decode(&response); err != nil {
			t.Fatal(err)
		}
		return response.Project
	}

	first := createProject("First resource")
	second := createProject("Second resource")
	payload := fmt.Sprintf(`{"source_resource_id":%q,"target_resource_id":%q,"type":"documents","role":"study"}`, first.ResourceID, second.ResourceID)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/resource-relationships", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		defer res.Body.Close()
		t.Fatalf("create relationship = %d", res.StatusCode)
	}
	var created struct {
		Relationship store.ResourceRelationship `json:"relationship"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Relationship.ID == 0 || created.Relationship.Type != store.RelationshipDocuments || created.Relationship.ManagedBy != "" {
		t.Fatalf("created relationship = %#v", created.Relationship)
	}

	res, err = client.Get(server.URL + "/api/account/resources")
	if err != nil {
		t.Fatal(err)
	}
	var ontology struct {
		RelationshipTypes []string                     `json:"relationship_types"`
		Relationships     []store.ResourceRelationship `json:"relationships"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ontology); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(ontology.RelationshipTypes) == 0 || len(ontology.Relationships) == 0 {
		t.Fatalf("ontology relationship payload = %#v", ontology)
	}

	payload = fmt.Sprintf(`{"source_resource_id":%q,"target_resource_id":%q,"type":"derived_from","position":2}`, first.ResourceID, second.ResourceID)
	req, _ = http.NewRequest(http.MethodPut, server.URL+"/api/account/resource-relationships/"+strconv.FormatInt(created.Relationship.ID, 10), strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("update relationship = %d", res.StatusCode)
	}
	var updated struct {
		Relationship store.ResourceRelationship `json:"relationship"`
	}
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if updated.Relationship.ID != created.Relationship.ID || updated.Relationship.Type != store.RelationshipDerivedFrom || updated.Relationship.Position != 2 {
		t.Fatalf("updated relationship = %#v", updated.Relationship)
	}

	req, _ = http.NewRequest(http.MethodDelete, server.URL+"/api/account/resource-relationships/"+strconv.FormatInt(created.Relationship.ID, 10), nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("delete relationship = %d", res.StatusCode)
	}
}

func TestOwnerResourceCollectionsCRUDAndMembership(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	body, kind := multipartBody(t, map[string][]string{
		"slug": {"collection-source"}, "title": {"Collection Source"}, "text": {"body"},
		"type": {"Document"}, "lifecycle": {"draft"}, "visibility": {"private"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create source project = %d", res.StatusCode)
	}
	var projectPayload struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&projectPayload); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if projectPayload.Project.ResourceID == "" {
		t.Fatal("project missing resource id")
	}

	payload, _ := json.Marshal(map[string]any{
		"title": "Working Set", "description": "Internal only", "purpose": "working_set",
		"members": []map[string]any{{"resource_id": projectPayload.Project.ResourceID, "position": 1}},
	})
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/api/account/collections", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		contents, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("create collection = %d: %s", res.StatusCode, contents)
	}
	var created struct {
		Collection store.Collection             `json:"collection"`
		Members    []store.CollectionMemberItem `json:"members"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if created.Collection.ResourceID == "" || len(created.Members) != 1 || created.Members[0].ResourceID != projectPayload.Project.ResourceID {
		t.Fatalf("created collection = %#v members=%#v", created.Collection, created.Members)
	}

	res, err = client.Get(server.URL + "/api/account/collections?include_members=1")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list collections = %d", res.StatusCode)
	}
	var listed struct {
		Collections []struct {
			Collection store.CollectionSummary      `json:"collection"`
			Members    []store.CollectionMemberItem `json:"members"`
		} `json:"collections"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(listed.Collections) != 1 || listed.Collections[0].Collection.MemberCount != 1 || len(listed.Collections[0].Members) != 1 {
		t.Fatalf("listed collections = %#v", listed.Collections)
	}

	updatePayload, _ := json.Marshal(map[string]any{
		"title": "Working Set Revised", "description": "Still internal", "purpose": "selection", "archived": true,
		"members": []map[string]any{{"resource_id": projectPayload.Project.ResourceID, "position": 1}},
	})
	req, _ = http.NewRequest(http.MethodPut, fmt.Sprintf("%s/api/account/collections/%d", server.URL, created.Collection.ID), bytes.NewReader(updatePayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update collection = %d", res.StatusCode)
	}
	var updated struct {
		Collection store.Collection `json:"collection"`
	}
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if updated.Collection.Title != "Working Set Revised" || !updated.Collection.Archived() || updated.Collection.Purpose != store.CollectionPurposeSelection {
		t.Fatalf("updated collection = %#v", updated.Collection)
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	res, err = publicClient.Get(server.URL + "/api/account/collections")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("public collection API = %d, want 401", res.StatusCode)
	}
	res.Body.Close()

	req, _ = http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/account/collections/%d", server.URL, created.Collection.ID), nil)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("delete collection = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err = client.Get(server.URL + "/api/projects/collection-source")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("collection deletion affected member project = %d", res.StatusCode)
	}
	res.Body.Close()
}

func TestRequestPersistsDuePublicationTransitions(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().UTC()
	past := now.Add(-time.Minute)
	scheduled, err := st.CreateProject(store.Project{Title: "Timed", Slug: "timed", Text: "body", Type: store.ProjectTypeDocument, Publication: store.PublicationState{Lifecycle: store.LifecycleDraft, Visibility: store.VisibilityPublic, PublishAt: &past}})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewSessionManager("01234567890123456789012345678901", false)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{DataDir: dataDir, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, st, sessions).Handler())
	defer server.Close()

	res, err := server.Client().Get(server.URL + "/api/projects/timed")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("scheduled project request = %d", res.StatusCode)
	}
	persisted, err := st.ProjectByID(scheduled.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Publication.Lifecycle != store.LifecyclePublished || persisted.PublishedVersion == nil {
		t.Fatalf("request did not persist scheduled publish: %#v", persisted.Publication)
	}

	unpublishPast := time.Now().UTC().Add(-time.Second)
	persisted.Publication.UnpublishAt = &unpublishPast
	if _, err := st.UpdateProject(persisted.ID, persisted); err != nil {
		t.Fatal(err)
	}
	res, err = server.Client().Get(server.URL + "/api/projects/timed")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("scheduled unpublish request = %d", res.StatusCode)
	}
	persisted, err = st.ProjectByID(scheduled.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Publication.Lifecycle != store.LifecycleArchived {
		t.Fatalf("request did not persist scheduled archive: %#v", persisted.Publication)
	}
}

func TestAboutVisibilitySeparatesPublicUnlistedAndPrivate(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	publish := func(visibility string) {
		body, contentType := multipartBody(t, map[string][]string{
			"text": {"About visibility test"}, "action": {"publish"}, "contact_links": {"[]"}, "visibility": {visibility},
		}, nil)
		req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/admin/about", body)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("X-CSRF-Token", csrf)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("publish about %s = %d: %s", visibility, res.StatusCode, payload)
		}
	}

	publicClient := &http.Client{Transport: server.Client().Transport}
	publish(store.VisibilityUnlisted)
	res, err := publicClient.Get(server.URL + "/api/about")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("unlisted about = %d", res.StatusCode)
	}
	var payload struct {
		About store.PublicAboutPage `json:"about"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if payload.About.Visibility != store.VisibilityUnlisted {
		t.Fatalf("unlisted visibility = %q", payload.About.Visibility)
	}

	publish(store.VisibilityPrivate)
	res, err = publicClient.Get(server.URL + "/api/about")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("private public about = %d", res.StatusCode)
	}
	res, err = client.Get(server.URL + "/api/about")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("private owner about = %d", res.StatusCode)
	}
}
