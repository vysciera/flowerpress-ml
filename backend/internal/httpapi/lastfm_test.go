package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func TestLastFMListeningWorkspaceAndPublicSnapshot(t *testing.T) {
	lastFM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("method") != "user.getRecentTracks" || r.URL.Query().Get("user") != "archive-listener" || r.URL.Query().Get("api_key") != "test-key" {
			t.Fatalf("unexpected Last.fm query: %s", r.URL.RawQuery)
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "neworigami-test") {
			t.Fatalf("user agent = %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"recenttracks": {
				"track": [
					{"artist":{"#text":"Portishead","mbid":""},"name":"The Rip","album":{"#text":"Third","mbid":""},"mbid":"track-mbid","url":"https://www.last.fm/music/Portishead/_/The+Rip","date":{"uts":"1770000000","#text":""}},
					{"artist":{"#text":"TOPS","mbid":""},"name":"Petals","album":{"#text":"Sugar at the Bottom","mbid":""},"mbid":"","url":"www.last.fm/music/TOPS/_/Petals","@attr":{"nowplaying":"true"}}
				],
				"@attr":{"user":"archive-listener","total":"2","totalPages":"1"}
			}
		}`))
	}))
	defer lastFM.Close()

	dataDir := t.TempDir()
	st, err := store.Open(filepath.Join(dataDir, "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sessions, err := auth.NewSessionManager("01234567890123456789012345678901", false)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := st.CreateInitialUser("archive", "test-only-password-hash", "test-only-recovery-hash")
	if err != nil {
		t.Fatal(err)
	}
	app := httptest.NewServer(New(Config{
		SetupToken: "invite", DataDir: dataDir,
		Logger:       slog.New(slog.NewTextHandler(os.Stderr, nil)),
		LastFMAPIKey: "test-key", LastFMAPIURL: lastFM.URL,
		LastFMUserAgent: "neworigami-test/1.0",
	}, st, sessions).Handler())
	defer app.Close()
	jar, _ := cookiejar.New(nil)
	client := app.Client()
	client.Jar = jar
	appURL, err := url.Parse(app.URL)
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	if err := sessions.SetVersionedSession(recorder, owner.ID, owner.SessionVersion); err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(appURL, recorder.Result().Cookies())
	if _, err := client.Get(app.URL + "/api/session"); err != nil {
		t.Fatal(err)
	}
	csrf := csrfCookie(t, jar, app.URL)

	requestJSON := func(method, path string, body any) *http.Response {
		t.Helper()
		var reader *bytes.Reader
		if body == nil {
			reader = bytes.NewReader(nil)
		} else {
			payload, marshalErr := json.Marshal(body)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			reader = bytes.NewReader(payload)
		}
		req, _ := http.NewRequest(method, app.URL+path, reader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", csrf)
		res, requestErr := client.Do(req)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		return res
	}

	res := requestJSON(http.MethodGet, "/api/account/listening", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("initial workspace = %d", res.StatusCode)
	}
	var initialWorkspace struct {
		State struct {
			History    []store.ListeningPublication   `json:"history"`
			Weekly     []store.ListeningTrack         `json:"weekly"`
			MOTDs      []store.TransmissionMOTD       `json:"motds"`
			Laboratory store.ScrollLaboratorySettings `json:"laboratory"`
		} `json:"state"`
	}
	if err := json.NewDecoder(res.Body).Decode(&initialWorkspace); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if initialWorkspace.State.History == nil || initialWorkspace.State.Weekly == nil || initialWorkspace.State.MOTDs == nil {
		t.Fatalf("initial transmission collections must be arrays: history=%#v weekly=%#v motds=%#v", initialWorkspace.State.History, initialWorkspace.State.Weekly, initialWorkspace.State.MOTDs)
	}
	if len(initialWorkspace.State.Laboratory.Fields) == 0 || initialWorkspace.State.Laboratory.HoverEffect != "invert" {
		t.Fatalf("initial laboratory defaults = %#v", initialWorkspace.State.Laboratory)
	}

	res = requestJSON(http.MethodPut, "/api/account/listening/settings", map[string]string{"username": "archive-listener"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("save settings = %d", res.StatusCode)
	}
	res.Body.Close()

	res = requestJSON(http.MethodPost, "/api/account/listening/refresh", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("refresh = %d", res.StatusCode)
	}
	var refreshed struct {
		Tracks []store.ListeningTrack `json:"tracks"`
	}
	if err := json.NewDecoder(res.Body).Decode(&refreshed); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(refreshed.Tracks) != 2 || refreshed.Tracks[0].Key == "" || refreshed.Tracks[1].LastFMURL != "https://www.last.fm/music/TOPS/_/Petals" {
		t.Fatalf("tracks = %#v", refreshed.Tracks)
	}

	res = requestJSON(http.MethodPost, "/api/account/listening/publish", map[string]string{"key": refreshed.Tracks[0].Key})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("publish = %d", res.StatusCode)
	}
	res.Body.Close()

	publicClient := app.Client()
	res, err = publicClient.Get(app.URL + "/api/listening")
	if err != nil {
		t.Fatal(err)
	}
	var public map[string]any
	if err := json.NewDecoder(res.Body).Decode(&public); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	listening, ok := public["listening"].(map[string]any)
	if !ok || listening["track_name"] != "The Rip" || listening["source"] != "last.fm" {
		t.Fatalf("public listening = %#v", public)
	}
	if _, exposed := listening["played_at"]; exposed {
		t.Fatal("public response exposed played_at")
	}
	if _, exposed := listening["published_at"]; exposed {
		t.Fatal("public response exposed published_at")
	}

	res = requestJSON(http.MethodPut, "/api/account/listening/visibility", map[string]bool{"visible": false})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("hide = %d", res.StatusCode)
	}
	res.Body.Close()
	res, err = publicClient.Get(app.URL + "/api/listening")
	if err != nil {
		t.Fatal(err)
	}
	public = map[string]any{}
	if err := json.NewDecoder(res.Body).Decode(&public); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if public["listening"] != nil {
		t.Fatalf("hidden public listening = %#v", public)
	}
}

func TestFetchLastFMWeeklyUsesRollingSevenDayTopTracks(t *testing.T) {
	lastFM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s", r.Method)
		}
		if query.Get("method") != "user.getTopTracks" || query.Get("period") != "7day" || query.Get("limit") != "17" || query.Get("page") != "1" {
			t.Fatalf("unexpected Last.fm top-tracks query: %s", r.URL.RawQuery)
		}
		if query.Get("user") != "archive-listener" || query.Get("api_key") != "test-key" || query.Get("format") != "json" {
			t.Fatalf("unexpected Last.fm credentials/query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"toptracks": {
				"track": [
					{"name":"I've Been Thinking","playcount":"6","mbid":"track-one","url":"https://www.last.fm/music/Handsome+Boy+Modeling+School/_/I%27ve+Been+Thinking","artist":{"name":"Handsome Boy Modeling School","mbid":"artist-one"},"@attr":{"rank":"1"}},
					{"name":"No Tears","playcount":"2","mbid":"track-two","url":"https://www.last.fm/music/Scarface/_/No+Tears","artist":{"name":"Scarface","mbid":"artist-two"},"@attr":{"rank":"2"}}
				],
				"@attr":{"user":"archive-listener","page":"1","perPage":"17","total":"75"}
			}
		}`))
	}))
	defer lastFM.Close()

	s := &Server{
		config:     Config{LastFMAPIKey: "test-key", LastFMAPIURL: lastFM.URL, LastFMUserAgent: "neworigami-test/1.0"},
		httpClient: lastFM.Client(),
	}
	tracks, from, to, err := s.fetchLastFMWeekly(context.Background(), "archive-listener")
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 2 {
		t.Fatalf("tracks = %#v", tracks)
	}
	if tracks[0].TrackName != "I've Been Thinking" || tracks[0].Artist != "Handsome Boy Modeling School" || tracks[0].Rank != 1 || tracks[0].PlayCount != 6 {
		t.Fatalf("first track = %#v", tracks[0])
	}
	if tracks[1].Rank != 2 || tracks[1].PlayCount != 2 {
		t.Fatalf("second track = %#v", tracks[1])
	}
	if from.IsZero() || to.IsZero() || to.Sub(from) < (7*24*time.Hour-time.Minute) || to.Sub(from) > (7*24*time.Hour+time.Minute) {
		t.Fatalf("rolling range = %s to %s", from, to)
	}
}
