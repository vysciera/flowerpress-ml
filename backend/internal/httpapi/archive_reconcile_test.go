package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"neworigami/internal/store"
)

func createAuthoredImageProject(t *testing.T, serverURL string, client *http.Client, csrf string) store.PublicProject {
	t.Helper()
	body, kind := multipartBody(t, map[string][]string{
		"title":                  {"Archive image"},
		"description":            {"damaged archive test"},
		"text":                   {"body"},
		"type":                   {"Document"},
		"lifecycle":              {"draft"},
		"visibility":             {"private"},
		"author_image_positions": {"[1]"},
	}, []multipartTestFile{{Field: "images", Filename: "archive-image.png", Contents: tinyPNG()}})
	req, _ := http.NewRequest(http.MethodPost, serverURL+"/api/projects", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(res.Body)
		t.Fatalf("create authored project = %d: %s", res.StatusCode, payload)
	}
	var created struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if len(created.Project.Images) != 1 {
		t.Fatalf("created project images = %#v", created.Project.Images)
	}
	return created.Project
}

func TestDeleteAllProjectsRemovesAuthoredPhotographsAndMedia(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)
	_ = createAuthoredImageProject(t, server.URL, client, csrf)

	res, err := client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var before struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&before); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(before.Media) != 1 || before.Media[0].UsageCount < 2 || before.Media[0].PhotographID == 0 {
		t.Fatalf("pre-delete media = %#v", before.Media)
	}

	req, _ := http.NewRequest(http.MethodDelete, server.URL+"/api/account/projects", bytes.NewBufferString(`{"current_password":"password1234"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("delete all projects = %d: %s", res.StatusCode, payload)
	}

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var after struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&after); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(after.Media) != 0 {
		t.Fatalf("media survived account project purge = %#v", after.Media)
	}

	res, err = client.Get(server.URL + "/api/photographs")
	if err != nil {
		t.Fatal(err)
	}
	var photographs struct {
		Photographs []store.PublicPhotograph `json:"photographs"`
	}
	if err := json.NewDecoder(res.Body).Decode(&photographs); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(photographs.Photographs) != 0 {
		t.Fatalf("photographs survived account project purge = %#v", photographs.Photographs)
	}
}

func TestRestoreDamagedArchiveReconcilesMissingImageAndDoesNotReuseStaleUpload(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)
	project := createAuthoredImageProject(t, server.URL, client, csrf)
	missingUpload := strings.TrimPrefix(project.Images[0].URL, "/uploads/")
	if missingUpload == project.Images[0].URL || missingUpload == "" {
		t.Fatalf("unexpected image URL %q", project.Images[0].URL)
	}

	res, err := client.Get(server.URL + "/api/account/export")
	if err != nil {
		t.Fatal(err)
	}
	archiveBytes, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("export archive = %d", res.StatusCode)
	}

	reader, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		t.Fatal(err)
	}
	var damaged bytes.Buffer
	writer := zip.NewWriter(&damaged)
	omitted := false
	for _, item := range reader.File {
		if item.Name == "uploads/"+missingUpload {
			omitted = true
			continue
		}
		in, err := item.Open()
		if err != nil {
			t.Fatal(err)
		}
		out, err := writer.CreateHeader(&item.FileHeader)
		if err != nil {
			in.Close()
			t.Fatal(err)
		}
		if _, err := io.Copy(out, in); err != nil {
			in.Close()
			t.Fatal(err)
		}
		in.Close()
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if !omitted {
		t.Fatalf("export did not contain original upload %q", missingUpload)
	}

	body, kind := multipartBody(t, nil, []multipartTestFile{{Field: "archive", Filename: "damaged.zip", Contents: damaged.Bytes()}})
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/account/restore", body)
	req.Header.Set("Content-Type", kind)
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("restore damaged archive = %d: %s", res.StatusCode, response)
	}
	var restored struct {
		Reconciled store.StorageReconcileReport `json:"reconciled"`
	}
	if err := json.Unmarshal(response, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Reconciled.RemovedProjectImages < 1 || restored.Reconciled.RemovedMediaAssets < 1 || restored.Reconciled.RemovedPhotographs < 1 {
		t.Fatalf("restore reconciliation = %#v, response=%s", restored.Reconciled, response)
	}

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var media struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&media); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(media.Media) != 0 {
		t.Fatalf("missing media survived damaged restore = %#v", media.Media)
	}

	res, err = client.Get(server.URL + "/api/projects/" + project.ResourceName)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("restored project = %d: %s", res.StatusCode, payload)
	}
	var projectResponse struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&projectResponse); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(projectResponse.Project.Images) != 0 {
		t.Fatalf("missing project image survived damaged restore = %#v", projectResponse.Project.Images)
	}
}

func TestArchiveExportRefusesMissingRequiredOriginal(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(dataDir + "/database.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	media, err := st.UpsertMediaAsset(store.MediaAsset{Path: "media/missing.jpg", OriginalName: "missing.jpg", Title: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProject(store.Project{
		Title: "Broken export", Type: store.ProjectTypeDocument,
		Images:      []store.ProjectImage{{ID: "image-1", Path: media.Path}},
		Publication: store.PublicationState{Lifecycle: store.LifecycleDraft, Visibility: store.VisibilityPrivate},
	}); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: Config{DataDir: dataDir}, store: st}
	var output bytes.Buffer
	err = s.writeAccountArchive(&output)
	if err == nil || !strings.Contains(err.Error(), "required upload media/missing.jpg is missing") {
		t.Fatalf("archive export error = %v", err)
	}
}

func TestArchiveRepairPrunesExistingMissingOriginalGhosts(t *testing.T) {
	dataDir := t.TempDir()
	st, err := store.Open(dataDir + "/database.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	media, err := st.UpsertMediaAsset(store.MediaAsset{Path: "media/missing.jpg", OriginalName: "missing.jpg", Title: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := st.CreatePhotographFromMedia(media.ID)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject(store.Project{
		Title: "Broken restore", Type: store.ProjectTypeDocument,
		Images:      []store.ProjectImage{{ID: "image-1", Path: media.Path}},
		Publication: store.PublicationState{Lifecycle: store.LifecycleDraft, Visibility: store.VisibilityPrivate},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectContents(project.ID, []store.ResourceMembership{{MemberResourceID: photo.ResourceID, Role: store.MembershipProjectContent, Position: 1}}); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: Config{DataDir: dataDir}, store: st}
	issues, summary := s.healthReport()
	if summary["repairable"] < 1 {
		t.Fatalf("missing-original health issue was not marked repairable: %#v", issues)
	}
	foundRepairableOriginal := false
	for _, issue := range issues {
		if issue.Code == "missing-original" && issue.Repairable {
			foundRepairableOriginal = true
			break
		}
	}
	if !foundRepairableOriginal {
		t.Fatalf("missing-original issue not repairable: %#v", issues)
	}
	repaired, failed := s.repairArchiveAssets()
	if failed != 0 || repaired < 1 {
		t.Fatalf("repair result repaired=%d failed=%d", repaired, failed)
	}
	if len(st.MediaAssets()) != 0 || len(st.Photographs()) != 0 {
		t.Fatal("repair left missing-original media ghosts")
	}
	got, err := st.ProjectByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != 0 {
		t.Fatalf("repair left missing project images = %#v", got.Images)
	}
	var archive bytes.Buffer
	if err := s.writeAccountArchive(&archive); err != nil {
		t.Fatalf("archive remained unusable after repair: %v", err)
	}
	if archive.Len() == 0 {
		t.Fatal("archive export after repair was empty")
	}
}

func TestBulkMediaDeleteReferencedRecoversStaleUsage(t *testing.T) {
	server, client, csrf := newTestServer(t)
	defer server.Close()
	registerTestUser(t, server, client, csrf)
	project := createAuthoredImageProject(t, server.URL, client, csrf)

	res, err := client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var before struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&before); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(before.Media) != 1 || before.Media[0].UsageCount == 0 {
		t.Fatalf("expected selected media to be in use before forced cleanup: %#v", before.Media)
	}

	body := bytes.NewBufferString(`{"ids":[` + strconv.FormatInt(before.Media[0].ID, 10) + `],"delete_referenced":true}`)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/media/bulk", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("forced media cleanup = %d: %s", res.StatusCode, payload)
	}
	var result struct {
		Deleted int `json:"deleted"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 1 {
		t.Fatalf("forced media cleanup deleted=%d response=%s", result.Deleted, payload)
	}

	res, err = client.Get(server.URL + "/api/media")
	if err != nil {
		t.Fatal(err)
	}
	var after struct {
		Media []store.PublicMediaAsset `json:"media"`
	}
	if err := json.NewDecoder(res.Body).Decode(&after); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(after.Media) != 0 {
		t.Fatalf("forced cleanup left media = %#v", after.Media)
	}

	res, err = client.Get(server.URL + "/api/photographs")
	if err != nil {
		t.Fatal(err)
	}
	var photos struct {
		Photographs []store.PublicPhotograph `json:"photographs"`
	}
	if err := json.NewDecoder(res.Body).Decode(&photos); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(photos.Photographs) != 0 {
		t.Fatalf("forced cleanup left Photograph identity = %#v", photos.Photographs)
	}

	res, err = client.Get(server.URL + "/api/projects/" + project.ResourceName)
	if err != nil {
		t.Fatal(err)
	}
	var projectResponse struct {
		Project store.PublicProject `json:"project"`
	}
	if err := json.NewDecoder(res.Body).Decode(&projectResponse); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if len(projectResponse.Project.Images) != 0 {
		t.Fatalf("forced cleanup left Project image reference = %#v", projectResponse.Project.Images)
	}
}
