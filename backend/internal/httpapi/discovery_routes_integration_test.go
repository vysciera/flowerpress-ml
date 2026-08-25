package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestDiscoveryRoutesAreMountedOnServerHandler(t *testing.T) {
	server, client, _ := newAuthenticatedTestServer(t)
	defer server.Close()

	for _, path := range []string{"/robots.txt", "/sitemap.xml", "/feed.xml", "/site.webmanifest"} {
		res, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, res.StatusCode)
		}
	}

	res, err := client.Get(server.URL + "/api/account/settings/site")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/account/settings/site = %d, want 200", res.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["settings"] == nil {
		t.Fatalf("settings response missing settings: %#v", payload)
	}

	res, err = client.Get(server.URL + "/api/account/discovery-diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/account/discovery-diagnostics = %d, want 200", res.StatusCode)
	}
}
