package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func putSiteSettings(t *testing.T, serverURL string, client *http.Client, csrf string, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPut, serverURL+"/api/account/settings/site", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestShowcasesUseStableSiteSettingsRoute(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	res := putSiteSettings(t, server.URL, client, csrf, map[string]any{
		"site_title":           "archive",
		"intro":                "project intro",
		"article_intro":        "",
		"featured_project_ids": []int64{11, 12},
		"featured_article_ids": []int64{},
		"project_index_layout": "field",
	})
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("project showcase settings update = %d", res.StatusCode)
	}
	res.Body.Close()

	res = putSiteSettings(t, server.URL, client, csrf, map[string]any{
		"site_title":           "archive",
		"intro":                "project intro",
		"article_intro":        "article intro",
		"featured_project_ids": []int64{11, 12},
		"featured_article_ids": []int64{21, 22},
		"project_index_layout": "field",
	})
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		t.Fatalf("article showcase settings update = %d", res.StatusCode)
	}
	res.Body.Close()

	res, err := client.Get(server.URL + "/api/account/settings/site")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get site settings = %d", res.StatusCode)
	}
	var payload struct {
		Settings struct {
			Intro              string  `json:"intro"`
			ArticleIntro       string  `json:"article_intro"`
			FeaturedProjectIDs []int64 `json:"featured_project_ids"`
			FeaturedArticleIDs []int64 `json:"featured_article_ids"`
			ProjectIndexLayout string  `json:"project_index_layout"`
		} `json:"settings"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Settings.Intro != "project intro" || payload.Settings.ArticleIntro != "article intro" {
		t.Fatalf("showcase intros not preserved: %#v", payload.Settings)
	}
	if len(payload.Settings.FeaturedProjectIDs) != 2 || len(payload.Settings.FeaturedArticleIDs) != 2 {
		t.Fatalf("showcase ids not preserved: %#v", payload.Settings)
	}
	if payload.Settings.ProjectIndexLayout != "field" {
		t.Fatalf("project index layout not preserved: %#v", payload.Settings)
	}
}

func TestSiteSettingsRejectMalformedJSON(t *testing.T) {
	server, client, csrf := newAuthenticatedTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodPut, server.URL+"/api/account/settings/site", bytes.NewBufferString("{not-json"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed site settings = %d", res.StatusCode)
	}
	var payload map[string]string
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "invalid settings" {
		t.Fatalf("unexpected error: %#v", payload)
	}
}
