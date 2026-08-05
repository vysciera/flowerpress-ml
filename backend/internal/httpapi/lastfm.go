package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/store"
)

const lastFMRecentDashboardLimit = 20

func (s *Server) listeningRoutes() {
	s.mux.HandleFunc("GET /api/listening", s.publicListening)
	s.mux.HandleFunc("GET /api/transmissions", s.publicListening)
	s.mux.HandleFunc("GET /api/account/listening", s.requireUser(s.getListeningWorkspace))
	s.mux.HandleFunc("PUT /api/account/listening/settings", s.requireCSRF(s.requireUser(s.updateListeningSettings)))
	s.mux.HandleFunc("POST /api/account/listening/refresh", s.requireCSRF(s.requireUser(s.refreshListening)))
	s.mux.HandleFunc("POST /api/account/listening/publish-latest", s.requireCSRF(s.requireUser(s.publishLatestListening)))
	s.mux.HandleFunc("POST /api/account/listening/publish", s.requireCSRF(s.requireUser(s.publishSelectedListening)))
	s.mux.HandleFunc("PUT /api/account/listening/visibility", s.requireCSRF(s.requireUser(s.updateListeningVisibility)))
	s.mux.HandleFunc("DELETE /api/account/listening", s.requireCSRF(s.requireUser(s.clearListening)))
	s.mux.HandleFunc("POST /api/account/listening/history/{id}/publish", s.requireCSRF(s.requireUser(s.republishListening)))
	s.mux.HandleFunc("DELETE /api/account/listening/history/{id}", s.requireCSRF(s.requireUser(s.deleteListeningHistory)))
	s.mux.HandleFunc("POST /api/account/transmissions/diagnostics", s.requireCSRF(s.requireUser(s.runTransmissionDiagnostics)))
	s.mux.HandleFunc("POST /api/account/transmissions/weekly/preview", s.requireCSRF(s.requireUser(s.previewWeeklyShowcase)))
	s.mux.HandleFunc("POST /api/account/transmissions/weekly/replace", s.requireCSRF(s.requireUser(s.replaceWeeklyShowcase)))
	s.mux.HandleFunc("DELETE /api/account/transmissions/weekly", s.requireCSRF(s.requireUser(s.clearWeeklyShowcase)))
	s.mux.HandleFunc("PUT /api/account/transmissions/mode", s.requireCSRF(s.requireUser(s.updateTransmissionMode)))
	s.mux.HandleFunc("POST /api/account/transmissions/motds", s.requireCSRF(s.requireUser(s.addTransmissionMOTD)))
	s.mux.HandleFunc("PUT /api/account/transmissions/motds/{id}", s.requireCSRF(s.requireUser(s.updateTransmissionMOTD)))
	s.mux.HandleFunc("DELETE /api/account/transmissions/motds/{id}", s.requireCSRF(s.requireUser(s.deleteTransmissionMOTD)))
	s.mux.HandleFunc("DELETE /api/account/transmissions/motds", s.requireCSRF(s.requireUser(s.clearTransmissionMOTDs)))
	s.mux.HandleFunc("GET /api/account/scroll-laboratory", s.requireUser(s.getScrollLaboratory))
	s.mux.HandleFunc("PUT /api/account/scroll-laboratory", s.requireCSRF(s.requireUser(s.updateScrollLaboratory)))
}

type lastFMRecentResponse struct {
	RecentTracks struct {
		Tracks []lastFMTrack `json:"track"`
		Attr   struct {
			User       string `json:"user"`
			Total      string `json:"total"`
			TotalPages string `json:"totalPages"`
		} `json:"@attr"`
	} `json:"recenttracks"`
	Error   int    `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

type lastFMTrack struct {
	Name   string `json:"name"`
	MBID   string `json:"mbid"`
	URL    string `json:"url"`
	Artist struct {
		Name string `json:"#text"`
		MBID string `json:"mbid"`
	} `json:"artist"`
	Album struct {
		Name string `json:"#text"`
		MBID string `json:"mbid"`
	} `json:"album"`
	Date *struct {
		UTS  string `json:"uts"`
		Text string `json:"#text"`
	} `json:"date,omitempty"`
	Attr struct {
		NowPlaying string `json:"nowplaying"`
	} `json:"@attr"`
}

func (s *Server) fetchLastFMRecent(ctx context.Context, username string, limit int) ([]store.ListeningTrack, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("save a Last.fm username first")
	}
	apiKey := strings.TrimSpace(s.config.LastFMAPIKey)
	if apiKey == "" {
		return nil, errors.New("LASTFM_API_KEY is not configured on the server")
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 50 {
		limit = 50
	}
	endpoint, err := url.Parse(s.config.LastFMAPIURL)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, errors.New("Last.fm API endpoint is invalid")
	}
	query := endpoint.Query()
	query.Set("method", "user.getRecentTracks")
	query.Set("user", username)
	query.Set("api_key", apiKey)
	query.Set("format", "json")
	query.Set("limit", strconv.Itoa(limit))
	query.Set("extended", "0")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.config.LastFMUserAgent)
	response, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Last.fm request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("Last.fm returned HTTP %d", response.StatusCode)
	}
	var payload lastFMRecentResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, errors.New("Last.fm returned an invalid response")
	}
	if payload.Error != 0 {
		message := strings.TrimSpace(payload.Message)
		if message == "" {
			message = "Last.fm rejected the request"
		}
		return nil, fmt.Errorf("%s (Last.fm error %d)", message, payload.Error)
	}
	tracks := make([]store.ListeningTrack, 0, len(payload.RecentTracks.Tracks))
	for _, item := range payload.RecentTracks.Tracks {
		track := store.ListeningTrack{
			TrackName:  strings.TrimSpace(item.Name),
			Artist:     strings.TrimSpace(item.Artist.Name),
			Album:      strings.TrimSpace(item.Album.Name),
			LastFMURL:  normalizeLastFMTrackURL(item.URL),
			MBID:       strings.TrimSpace(item.MBID),
			NowPlaying: strings.EqualFold(strings.TrimSpace(item.Attr.NowPlaying), "true"),
		}
		if item.Date != nil {
			if unix, parseErr := strconv.ParseInt(strings.TrimSpace(item.Date.UTS), 10, 64); parseErr == nil && unix > 0 {
				track.PlayedAt = time.Unix(unix, 0).UTC()
			}
		}
		if track.TrackName == "" || track.Artist == "" || track.LastFMURL == "" {
			continue
		}
		track.Key = track.SelectorKey()
		tracks = append(tracks, track)
	}
	return tracks, nil
}

func normalizeLastFMTrackURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(raw), "www.last.fm/") || strings.HasPrefix(strings.ToLower(raw), "last.fm/") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "last.fm" && !strings.HasSuffix(host, ".last.fm") {
		return ""
	}
	parsed.Scheme = "https"
	return parsed.String()
}

func (s *Server) publicListening(w http.ResponseWriter, _ *http.Request) {
	transmission, ok := s.store.PublicTransmission()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"listening": nil, "transmission": nil})
		return
	}
	var listening any
	if len(transmission.Tracks) > 0 {
		listening = transmission.Tracks[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{"listening": listening, "transmission": transmission})
}

func (s *Server) getListeningWorkspace(w http.ResponseWriter, _ *http.Request, _ store.User) {
	state := s.store.ListeningState()
	writeJSON(w, http.StatusOK, map[string]any{
		"source":         "last.fm",
		"api_configured": strings.TrimSpace(s.config.LastFMAPIKey) != "",
		"state":          state,
	})
}

func (s *Server) updateListeningSettings(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid listening settings")
		return
	}
	settings, err := s.store.SaveLastFMUsername(input.Username)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "lastfm-settings", "", map[string]any{"username": settings.Username})
	writeJSON(w, http.StatusOK, map[string]any{"message": "Last.fm username saved", "settings": settings})
}

func (s *Server) refreshListening(w http.ResponseWriter, r *http.Request, user store.User) {
	state := s.store.ListeningState()
	tracks, err := s.fetchLastFMRecent(r.Context(), state.Settings.Username, lastFMRecentDashboardLimit)
	_ = s.store.RecordLastFMCheck(err)
	if err != nil {
		s.audit(user, "failure", "lastfm-refresh", "", map[string]any{"error": err.Error()})
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.audit(user, "refresh", "lastfm-recent-tracks", "", map[string]any{"count": len(tracks)})
	writeJSON(w, http.StatusOK, map[string]any{"message": "Recent scrobbles refreshed", "tracks": tracks, "checked_at": time.Now().UTC()})
}

func (s *Server) publishLatestListening(w http.ResponseWriter, r *http.Request, user store.User) {
	state := s.store.ListeningState()
	tracks, err := s.fetchLastFMRecent(r.Context(), state.Settings.Username, 1)
	_ = s.store.RecordLastFMCheck(err)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if len(tracks) == 0 {
		writeError(w, http.StatusNotFound, "Last.fm returned no recent scrobbles")
		return
	}
	s.publishListeningTrack(w, user, tracks[0])
}

func (s *Server) publishSelectedListening(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Key string `json:"key"`
	}
	if err := decodeJSON(r, &input); err != nil || strings.TrimSpace(input.Key) == "" {
		writeError(w, http.StatusBadRequest, "select a recent scrobble")
		return
	}
	state := s.store.ListeningState()
	tracks, err := s.fetchLastFMRecent(r.Context(), state.Settings.Username, 50)
	_ = s.store.RecordLastFMCheck(err)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	for _, track := range tracks {
		if track.SelectorKey() == strings.TrimSpace(input.Key) {
			s.publishListeningTrack(w, user, track)
			return
		}
	}
	writeError(w, http.StatusNotFound, "the selected scrobble is no longer in the recent feed")
}

func (s *Server) publishListeningTrack(w http.ResponseWriter, user store.User, track store.ListeningTrack) {
	publication, err := s.store.PublishListening(track)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "publish", "listening", strconv.FormatInt(publication.ID, 10), map[string]any{
		"track": publication.TrackName, "artist": publication.Artist,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Listening strip updated", "published": publication,
		"public": publication.Public(), "visible": true,
	})
}

func (s *Server) updateListeningVisibility(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Visible bool `json:"visible"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid visibility setting")
		return
	}
	state, err := s.store.SetListeningVisibility(input.Visible)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "listening-visibility", "", map[string]any{"visible": state.Visible})
	writeJSON(w, http.StatusOK, map[string]any{"message": map[bool]string{true: "Listening strip shown", false: "Listening strip hidden"}[state.Visible], "state": state})
}

func (s *Server) clearListening(w http.ResponseWriter, _ *http.Request, user store.User) {
	if err := s.store.ClearPublishedListening(); err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "delete", "listening", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "Public listening song cleared", "listening": nil})
}

func listeningHistoryID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid listening history ID")
		return 0, false
	}
	return id, true
}

func (s *Server) republishListening(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := listeningHistoryID(w, r)
	if !ok {
		return
	}
	publication, err := s.store.RepublishListening(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "listening history entry not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "republish", "listening", strconv.FormatInt(publication.ID, 10), map[string]any{"history_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"message": "Listening history entry republished", "published": publication, "public": publication.Public(), "visible": true})
}

func (s *Server) deleteListeningHistory(w http.ResponseWriter, r *http.Request, user store.User) {
	id, ok := listeningHistoryID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteListeningHistory(id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "listening history entry not found")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "delete", "listening-history", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Listening history entry deleted"})
}

type lastFMTopTracksResponse struct {
	TopTracks struct {
		Tracks []struct {
			Name      string `json:"name"`
			Playcount string `json:"playcount"`
			URL       string `json:"url"`
			MBID      string `json:"mbid"`
			Artist    struct {
				Name string `json:"name"`
				MBID string `json:"mbid"`
			} `json:"artist"`
			Attr struct {
				Rank string `json:"rank"`
			} `json:"@attr"`
		} `json:"track"`
		Attr struct {
			User    string `json:"user"`
			Page    string `json:"page"`
			PerPage string `json:"perPage"`
			Total   string `json:"total"`
		} `json:"@attr"`
	} `json:"toptracks"`
	Error   int    `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

func (s *Server) fetchLastFMWeekly(ctx context.Context, username string) ([]store.ListeningTrack, time.Time, time.Time, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, time.Time{}, time.Time{}, errors.New("save a Last.fm username first")
	}
	if strings.TrimSpace(s.config.LastFMAPIKey) == "" {
		return nil, time.Time{}, time.Time{}, errors.New("LASTFM_API_KEY is not configured on the server")
	}
	endpoint, err := url.Parse(s.config.LastFMAPIURL)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, time.Time{}, time.Time{}, errors.New("Last.fm API endpoint is invalid")
	}
	q := endpoint.Query()
	q.Set("method", "user.getTopTracks")
	q.Set("user", username)
	q.Set("api_key", s.config.LastFMAPIKey)
	q.Set("format", "json")
	q.Set("period", "7day")
	q.Set("limit", strconv.Itoa(store.MaxWeeklyShowcaseTracks))
	q.Set("page", "1")
	endpoint.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.config.LastFMUserAgent)
	response, err := s.httpClient.Do(req)
	if err != nil {
		return nil, time.Time{}, time.Time{}, fmt.Errorf("Last.fm request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, time.Time{}, time.Time{}, fmt.Errorf("Last.fm returned HTTP %d", response.StatusCode)
	}
	var payload lastFMTopTracksResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, time.Time{}, time.Time{}, errors.New("Last.fm returned an invalid seven-day top-tracks response")
	}
	if payload.Error != 0 {
		message := strings.TrimSpace(payload.Message)
		if message == "" {
			message = "Last.fm rejected the top-tracks request"
		}
		return nil, time.Time{}, time.Time{}, fmt.Errorf("%s (Last.fm error %d)", message, payload.Error)
	}

	tracks := make([]store.ListeningTrack, 0, store.MaxWeeklyShowcaseTracks)
	for i, item := range payload.TopTracks.Tracks {
		if len(tracks) >= store.MaxWeeklyShowcaseTracks {
			break
		}
		playCount, _ := strconv.Atoi(strings.TrimSpace(item.Playcount))
		rank, _ := strconv.Atoi(strings.TrimSpace(item.Attr.Rank))
		if rank < 1 {
			rank = i + 1
		}
		track := store.ListeningTrack{
			TrackName: strings.TrimSpace(item.Name),
			Artist:    strings.TrimSpace(item.Artist.Name),
			LastFMURL: normalizeLastFMTrackURL(item.URL),
			MBID:      strings.TrimSpace(item.MBID),
			Rank:      rank,
			PlayCount: playCount,
		}
		if track.TrackName == "" || track.Artist == "" || track.LastFMURL == "" {
			continue
		}
		track.Key = track.SelectorKey()
		tracks = append(tracks, track)
	}
	if len(tracks) == 0 {
		return nil, time.Time{}, time.Time{}, errors.New("Last.fm returned no top tracks for the last seven days")
	}

	to := time.Now().UTC()
	from := to.AddDate(0, 0, -7)
	return tracks, from, to, nil
}

func lastFMDiagnosticCode(err error) string {
	if err == nil {
		return "OK"
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "api_key") && strings.Contains(message, "not configured"):
		return "API_KEY_MISSING"
	case strings.Contains(message, "username") && (strings.Contains(message, "save") || strings.Contains(message, "required")):
		return "USERNAME_MISSING"
	case strings.Contains(message, "error 10") || strings.Contains(message, "invalid api key"):
		return "API_KEY_INVALID"
	case strings.Contains(message, "error 6") || strings.Contains(message, "user not found"):
		return "USERNAME_NOT_FOUND"
	case strings.Contains(message, "context deadline") || strings.Contains(message, "timeout"):
		return "OUTBOUND_TIMEOUT"
	case strings.Contains(message, "no such host") || strings.Contains(message, "dns"):
		return "OUTBOUND_DNS_FAILURE"
	case strings.Contains(message, "tls") || strings.Contains(message, "certificate"):
		return "OUTBOUND_TLS_FAILURE"
	case strings.Contains(message, "request failed"):
		return "OUTBOUND_CONNECTION_FAILURE"
	case strings.Contains(message, "invalid") || strings.Contains(message, "malformed"):
		return "MALFORMED_RESPONSE"
	default:
		return "LASTFM_ERROR"
	}
}

func (s *Server) runTransmissionDiagnostics(w http.ResponseWriter, r *http.Request, _ store.User) {
	start := time.Now()
	state := s.store.ListeningState()
	tracks, err := s.fetchLastFMRecent(r.Context(), state.Settings.Username, 1)
	duration := time.Since(start)
	_ = s.store.RecordLastFMDiagnostic(err, duration, len(tracks))
	state = s.store.ListeningState()
	code := lastFMDiagnosticCode(err)
	publicTransmission, publicReady := s.store.PublicTransmission()
	status := map[string]any{
		"diagnostic_code":         code,
		"api_key_configured":      strings.TrimSpace(s.config.LastFMAPIKey) != "",
		"username_configured":     strings.TrimSpace(state.Settings.Username) != "",
		"username":                state.Settings.Username,
		"request_completed":       err == nil,
		"duration_ms":             duration.Milliseconds(),
		"response_count":          len(tracks),
		"last_success_at":         state.Settings.LastSuccessAt,
		"last_checked_at":         state.Settings.LastCheckedAt,
		"stored_mode":             state.Mode,
		"recent_snapshot_present": state.Published != nil,
		"weekly_track_count":      len(state.Weekly),
		"motd_count":              len(state.MOTDs),
		"history_count":           len(state.History),
		"public_ready":            publicReady,
		"public_track_count":      len(publicTransmission.Tracks),
		"public_motd_count":       len(publicTransmission.MOTDs),
		"workspace_collections":   "history, weekly, and MOTDs normalized",
	}
	if err != nil {
		status["error"] = err.Error()
	} else {
		status["error"] = "none"
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "diagnostics": status})
}
func (s *Server) previewWeeklyShowcase(w http.ResponseWriter, r *http.Request, _ store.User) {
	st := s.store.ListeningState()
	start := time.Now()
	tracks, from, to, err := s.fetchLastFMWeekly(r.Context(), st.Settings.Username)
	_ = s.store.RecordLastFMDiagnostic(err, time.Since(start), len(tracks))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tracks": tracks, "from": from, "to": to})
}
func (s *Server) replaceWeeklyShowcase(w http.ResponseWriter, r *http.Request, _ store.User) {
	st := s.store.ListeningState()
	tracks, from, to, err := s.fetchLastFMWeekly(r.Context(), st.Settings.Username)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	state, err := s.store.ReplaceWeeklyShowcase(tracks, from, to)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Weekly showcase replaced", "state": state})
}
func (s *Server) clearWeeklyShowcase(w http.ResponseWriter, _ *http.Request, _ store.User) {
	if err := s.store.ClearWeeklyShowcase(); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Weekly showcase cleared"})
}
func (s *Server) updateTransmissionMode(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in struct {
		Mode string `json:"mode"`
	}
	if decodeJSON(r, &in) != nil {
		writeError(w, http.StatusBadRequest, "invalid mode")
		return
	}
	st, err := s.store.SetTransmissionMode(in.Mode)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Transmission mode updated", "state": st})
}
func motdID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid MOTD ID")
		return 0, false
	}
	return id, true
}
func (s *Server) addTransmissionMOTD(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in struct {
		Text string `json:"text"`
	}
	if decodeJSON(r, &in) != nil {
		writeError(w, http.StatusBadRequest, "invalid MOTD")
		return
	}
	m, e := s.store.AddMOTD(in.Text)
	if e != nil {
		writeError(w, http.StatusUnprocessableEntity, e.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"message": "MOTD added", "motd": m})
}
func (s *Server) updateTransmissionMOTD(w http.ResponseWriter, r *http.Request, _ store.User) {
	id, ok := motdID(w, r)
	if !ok {
		return
	}
	var in struct {
		Text    string `json:"text"`
		Enabled bool   `json:"enabled"`
	}
	if decodeJSON(r, &in) != nil {
		writeError(w, http.StatusBadRequest, "invalid MOTD")
		return
	}
	m, e := s.store.UpdateMOTD(id, in.Text, in.Enabled)
	if e != nil {
		writeError(w, http.StatusUnprocessableEntity, e.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "MOTD updated", "motd": m})
}
func (s *Server) deleteTransmissionMOTD(w http.ResponseWriter, r *http.Request, _ store.User) {
	id, ok := motdID(w, r)
	if !ok {
		return
	}
	if e := s.store.DeleteMOTD(id); e != nil {
		writeError(w, http.StatusNotFound, "MOTD not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "MOTD deleted"})
}
func (s *Server) clearTransmissionMOTDs(w http.ResponseWriter, _ *http.Request, _ store.User) {
	if e := s.store.ClearMOTDs(); e != nil {
		s.internalError(w, e)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "MOTDs cleared"})
}
func (s *Server) getScrollLaboratory(w http.ResponseWriter, _ *http.Request, _ store.User) {
	st := s.store.ListeningState()
	writeJSON(w, http.StatusOK, map[string]any{"laboratory": st.Laboratory, "transmission": st})
}
func (s *Server) updateScrollLaboratory(w http.ResponseWriter, r *http.Request, _ store.User) {
	var in store.ScrollLaboratorySettings
	if decodeJSON(r, &in) != nil {
		writeError(w, http.StatusBadRequest, "invalid laboratory settings")
		return
	}
	lab, e := s.store.SaveScrollLaboratory(in)
	if e != nil {
		writeError(w, http.StatusUnprocessableEntity, e.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Scroll composition saved", "laboratory": lab})
}
