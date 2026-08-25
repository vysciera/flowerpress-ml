package httpapi

import (
	"mime/multipart"
	"net/http"
	"testing"

	"neworigami/internal/store"
)

func TestCurrentProjectAPIRejectsRemovedRuntimeVocabulary(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	for name, fields := range map[string]map[string][]string{
		"collection project type": {
			"title": {"Old collection"}, "type": {"Collection"},
			"lifecycle": {"draft"}, "visibility": {"private"},
		},
		"sequence presentation": {
			"title": {"Old sequence"}, "type": {"Photographic"},
			"lifecycle": {"draft"}, "visibility": {"private"}, "presentation_profile": {"sequence"},
		},
		"removed status field": {
			"title": {"Old status"}, "type": {"Document"},
			"lifecycle": {"draft"}, "visibility": {"private"}, "status": {"Draft"},
		},
		"removed group field": {
			"title": {"Old group"}, "type": {"Document"},
			"lifecycle": {"draft"}, "visibility": {"private"}, "group": {"Field studies"},
		},
		"removed collection view field": {
			"title": {"Old view"}, "type": {"Photographic"},
			"lifecycle": {"draft"}, "visibility": {"private"}, "collection_view": {"Slideshow"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			body, contentType := multipartBody(t, fields, nil)
			req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
			req.Header.Set("Content-Type", contentType)
			req.Header.Set("X-CSRF-Token", csrf)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusUnprocessableEntity)
			}
		})
	}

	body, contentType := multipartBody(t, map[string][]string{
		"title": {"Canonical route"}, "type": {"Document"}, "lifecycle": {"draft"}, "visibility": {"private"},
	}, nil)
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/projects", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-CSRF-Token", csrf)
	created, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create canonical project = %d", created.StatusCode)
	}
	res, err := client.Get(server.URL + "/api/projects/1")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("removed numeric project lookup = %d, want %d", res.StatusCode, http.StatusNotFound)
	}

	res, err = client.Get(server.URL + "/api/projects?status=Draft")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("legacy status query = %d, want %d", res.StatusCode, http.StatusBadRequest)
	}

	for _, removed := range []string{"/api/healthz", "/api/readyz"} {
		res, err = client.Get(server.URL + removed)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("removed compatibility route %s = %d, want %d", removed, res.StatusCode, http.StatusNotFound)
		}
	}

	res, err = client.Get(server.URL + "/api/internal-topology")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("removed topology alias = %d, want %d", res.StatusCode, http.StatusNotFound)
	}
}

func TestRetainedProjectImagesRequireCurrentStableIDShape(t *testing.T) {
	existing := []store.ProjectImage{{ID: "image-current", Path: "projects/current.jpg"}}
	form := &multipart.Form{Value: map[string][]string{
		"existing_images": {`[{"url":"/uploads/projects/current.jpg"}]`},
	}}
	if _, err := retainedProjectImages(form, existing); err == nil {
		t.Fatal("retained image without a stable image id was accepted")
	}
}
