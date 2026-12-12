package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The listening strip: Last.fm scrobbles the owner publishes by hand,
// a weekly top-tracks showcase, and messages of the day. Visitors read
// only the stored publication; their page loads never call Last.fm.

type track struct {
	Key       string    `json:"key"`
	Track     string    `json:"track"`
	Artist    string    `json:"artist"`
	Album     string    `json:"album,omitempty"`
	URL       string    `json:"url"`
	PlayedAt  time.Time `json:"played_at,omitempty"`
	Playing   bool      `json:"now_playing,omitempty"`
	Rank      int       `json:"rank,omitempty"`
	PlayCount int       `json:"play_count,omitempty"`
}

type motd struct {
	Text    string `json:"text"`
	Enabled bool   `json:"enabled"`
}

type listeningSettings struct {
	Username   string         `json:"username"`
	Mode       string         `json:"mode"` // latest, weekly or motd
	Visible    bool           `json:"visible"`
	MOTDs      []motd         `json:"motds,omitempty"`
	Laboratory map[string]any `json:"laboratory,omitempty"` // the strip's presentation, owned by the frontend
}

type listeningState struct {
	Recent        []track    `json:"recent"`
	Published     *track     `json:"published,omitempty"`
	Weekly        []track    `json:"weekly"`
	WeeklySavedAt *time.Time `json:"weekly_saved_at,omitempty"`
	CheckedAt     *time.Time `json:"checked_at,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
}

func (s *Server) listening() (listeningSettings, listeningState) {
	settings := listeningSettings{Mode: "latest"}
	state := listeningState{Recent: []track{}, Weekly: []track{}}
	_ = s.store.GetSetting("listening", &settings)
	_ = s.store.GetSetting("listening_state", &state)
	return settings, state
}

func (s *Server) getListening(w http.ResponseWriter, r *http.Request) (any, error) {
	settings, state := s.listening()
	history, err := s.store.ListeningHistory(50)
	if err != nil {
		return nil, err
	}
	return map[string]any{"settings": settings, "state": state, "history": history, "configured": s.cfg.LastFMAPIKey != ""}, nil
}

func (s *Server) putListening(w http.ResponseWriter, r *http.Request) (any, error) {
	var in listeningSettings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	in.Username = strings.TrimSpace(in.Username)
	if len(in.Username) > 64 || strings.ContainsAny(in.Username, "/?#&% ") {
		return nil, fail(http.StatusUnprocessableEntity, "that isn't a Last.fm username")
	}
	if in.Mode != "latest" && in.Mode != "weekly" && in.Mode != "motd" {
		return nil, fail(http.StatusUnprocessableEntity, "the mode is latest, weekly or motd")
	}
	if len(in.MOTDs) > 50 {
		return nil, fail(http.StatusUnprocessableEntity, "at most 50 messages")
	}
	for i := range in.MOTDs {
		in.MOTDs[i].Text = strings.TrimSpace(in.MOTDs[i].Text)
		if in.MOTDs[i].Text == "" || len(in.MOTDs[i].Text) > 280 {
			return nil, fail(http.StatusUnprocessableEntity, "messages are 1-280 characters")
		}
	}
	if raw, _ := json.Marshal(in.Laboratory); len(raw) > 16<<10 {
		return nil, fail(http.StatusUnprocessableEntity, "the strip settings are too large")
	}
	if err := s.store.PutSetting("listening", in); err != nil {
		return nil, err
	}
	return s.getListening(w, r)
}

type refreshRequest struct {
	Weekly bool `json:"weekly"`
}

func (s *Server) refreshListening(w http.ResponseWriter, r *http.Request) (any, error) {
	var in refreshRequest
	if r.ContentLength > 0 {
		if err := decode(r, &in); err != nil {
			return nil, err
		}
	}
	settings, state := s.listening()
	if s.cfg.LastFMAPIKey == "" {
		return nil, fail(http.StatusPreconditionFailed, "set LASTFM_API_KEY in the environment first")
	}
	if settings.Username == "" {
		return nil, fail(http.StatusPreconditionFailed, "save your Last.fm username first")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	now := s.store.Now()
	state.CheckedAt = &now
	recent, err := s.lastfm(ctx, "user.getrecenttracks", settings.Username, url.Values{"limit": {"30"}})
	if err == nil {
		state.Recent, state.LastError = recent, ""
		if in.Weekly {
			weekly, werr := s.lastfm(ctx, "user.gettoptracks", settings.Username, url.Values{"period": {"7day"}, "limit": {"17"}})
			if werr == nil {
				state.Weekly, state.WeeklySavedAt = weekly, &now
			}
			err = werr
		}
	}
	if err != nil {
		state.LastError = err.Error()
	}
	_ = s.store.PutSetting("listening_state", state)
	if err != nil {
		return nil, fail(http.StatusBadGateway, "Last.fm: "+err.Error())
	}
	return s.getListening(w, r)
}

type publishTrackRequest struct {
	Key string `json:"key"` // "" publishes the latest
}

func (s *Server) publishListening(w http.ResponseWriter, r *http.Request) (any, error) {
	var in publishTrackRequest
	if r.ContentLength > 0 {
		if err := decode(r, &in); err != nil {
			return nil, err
		}
	}
	_, state := s.listening()
	var chosen *track
	for i := range state.Recent {
		if in.Key == "" || state.Recent[i].Key == in.Key {
			chosen = &state.Recent[i]
			break
		}
	}
	if chosen == nil {
		return nil, fail(http.StatusUnprocessableEntity, "refresh and choose a track first")
	}
	state.Published = chosen
	if err := s.store.PutSetting("listening_state", state); err != nil {
		return nil, err
	}
	if err := s.store.AddListeningPublication("track", chosen); err != nil {
		return nil, err
	}
	return s.getListening(w, r)
}

func (s *Server) witnessListening(w http.ResponseWriter, r *http.Request) (any, error) {
	settings, state := s.listening()
	out := map[string]any{"visible": settings.Visible, "mode": settings.Mode, "tracks": []track{}, "motds": []string{}, "laboratory": settings.Laboratory}
	if !settings.Visible {
		return out, nil
	}
	var motds []string
	for _, m := range settings.MOTDs {
		if m.Enabled {
			motds = append(motds, m.Text)
		}
	}
	out["motds"] = nonNil(motds)
	switch settings.Mode {
	case "latest":
		if state.Published != nil {
			p := *state.Published
			p.PlayedAt, p.Playing = time.Time{}, false // when the owner listened stays private
			out["tracks"] = []track{p}
		}
	case "weekly":
		out["tracks"] = state.Weekly
	}
	if settings.Username != "" {
		out["profile_url"] = "https://www.last.fm/user/" + url.PathEscape(settings.Username)
	}
	return out, nil
}

// lastfm calls one Last.fm method and normalises the tracks it returns.
func (s *Server) lastfm(ctx context.Context, method, user string, extra url.Values) ([]track, error) {
	q := url.Values{"method": {method}, "user": {user}, "api_key": {s.cfg.LastFMAPIKey}, "format": {"json"}}
	for k, v := range extra {
		q[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://ws.audioscrobbler.com/2.0/?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "flowerpress/"+s.cfg.Version+" ("+s.cfg.BaseURL+")")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	type lfTrack struct {
		Name   string `json:"name"`
		URL    string `json:"url"`
		Artist struct {
			Text string `json:"#text"`
			Name string `json:"name"`
		} `json:"artist"`
		Album struct {
			Text string `json:"#text"`
		} `json:"album"`
		Date struct {
			UTS string `json:"uts"`
		} `json:"date"`
		Attr struct {
			NowPlaying string `json:"nowplaying"`
			Rank       string `json:"rank"`
		} `json:"@attr"`
		PlayCount string `json:"playcount"`
	}
	var body struct {
		Error   int    `json:"error"`
		Message string `json:"message"`
		Recent  struct {
			Track []lfTrack `json:"track"`
		} `json:"recenttracks"`
		Top struct {
			Track []lfTrack `json:"track"`
		} `json:"toptracks"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 2<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("unreadable response (%d)", resp.StatusCode)
	}
	if body.Error != 0 {
		return nil, fmt.Errorf("%s", body.Message)
	}
	raw := body.Recent.Track
	if method == "user.gettoptracks" {
		raw = body.Top.Track
	}
	out := []track{}
	for i, t := range raw {
		artist := t.Artist.Text
		if artist == "" {
			artist = t.Artist.Name
		}
		u, err := url.Parse(t.URL)
		if t.Name == "" || artist == "" || err != nil || !(u.Hostname() == "last.fm" || strings.HasSuffix(u.Hostname(), ".last.fm")) {
			continue
		}
		u.Scheme = "https"
		tr := track{Track: t.Name, Artist: artist, Album: t.Album.Text, URL: u.String(), Playing: t.Attr.NowPlaying == "true"}
		if uts, err := strconv.ParseInt(t.Date.UTS, 10, 64); err == nil {
			tr.PlayedAt = time.Unix(uts, 0).UTC()
		}
		tr.Rank, _ = strconv.Atoi(t.Attr.Rank)
		if tr.Rank == 0 && method == "user.gettoptracks" {
			tr.Rank = i + 1
		}
		tr.PlayCount, _ = strconv.Atoi(t.PlayCount)
		tr.Key = fmt.Sprintf("%s|%s|%d", strings.ToLower(tr.Artist), strings.ToLower(tr.Track), tr.PlayedAt.Unix())
		out = append(out, tr)
	}
	return out, nil
}
