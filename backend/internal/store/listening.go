package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const maxListeningHistory = 50
const MaxWeeklyShowcaseTracks = 17
const MaxMOTDs = 50

type LastFMSettings struct {
	Username          string    `json:"username,omitempty"`
	UpdatedAt         time.Time `json:"updated_at,omitempty"`
	LastCheckedAt     time.Time `json:"last_checked_at,omitempty"`
	LastError         string    `json:"last_error,omitempty"`
	LastSuccessAt     time.Time `json:"last_success_at,omitempty"`
	LastDurationMS    int64     `json:"last_duration_ms,omitempty"`
	LastResponseCount int       `json:"last_response_count,omitempty"`
	LastStatusCode    string    `json:"last_status_code,omitempty"`
}

type ListeningTrack struct {
	Key        string    `json:"key,omitempty"`
	TrackName  string    `json:"track_name"`
	Artist     string    `json:"artist"`
	Album      string    `json:"album,omitempty"`
	LastFMURL  string    `json:"lastfm_url"`
	MBID       string    `json:"mbid,omitempty"`
	PlayedAt   time.Time `json:"played_at,omitempty"`
	NowPlaying bool      `json:"now_playing,omitempty"`
	Rank       int       `json:"rank,omitempty"`
	PlayCount  int       `json:"play_count,omitempty"`
}

func (t ListeningTrack) SelectorKey() string {
	if strings.TrimSpace(t.Key) != "" {
		return strings.TrimSpace(t.Key)
	}
	parts := []string{strings.ToLower(strings.TrimSpace(t.TrackName)), strings.ToLower(strings.TrimSpace(t.Artist)), strings.ToLower(strings.TrimSpace(t.Album)), strings.TrimSpace(t.LastFMURL), t.PlayedAt.UTC().Format(time.RFC3339Nano)}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:12])
}
func (t ListeningTrack) normalized() (ListeningTrack, error) {
	t.TrackName = strings.TrimSpace(t.TrackName)
	t.Artist = strings.TrimSpace(t.Artist)
	t.Album = strings.TrimSpace(t.Album)
	t.LastFMURL = strings.TrimSpace(t.LastFMURL)
	t.MBID = strings.TrimSpace(t.MBID)
	if t.TrackName == "" || t.Artist == "" {
		return ListeningTrack{}, errors.New("track and artist are required")
	}
	p, err := url.Parse(t.LastFMURL)
	if err != nil || p.Scheme == "" || p.Host == "" || (!strings.EqualFold(p.Hostname(), "last.fm") && !strings.HasSuffix(strings.ToLower(p.Hostname()), ".last.fm")) {
		return ListeningTrack{}, errors.New("a valid Last.fm track URL is required")
	}
	p.Scheme = "https"
	t.LastFMURL = p.String()
	t.Key = t.SelectorKey()
	return t, nil
}

type ListeningPublication struct {
	ID          int64     `json:"id"`
	TrackName   string    `json:"track_name"`
	Artist      string    `json:"artist"`
	Album       string    `json:"album,omitempty"`
	LastFMURL   string    `json:"lastfm_url"`
	MBID        string    `json:"mbid,omitempty"`
	PlayedAt    time.Time `json:"played_at,omitempty"`
	PublishedAt time.Time `json:"published_at"`
}
type TransmissionMOTD struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type ScrollLaboratorySettings struct {
	Preset           string   `json:"preset"`
	Motion           string   `json:"motion"`
	Rules            string   `json:"rules"`
	Speed            string   `json:"speed"`
	RotationMinutes  int      `json:"rotation_minutes"`
	RotationStrategy string   `json:"rotation_strategy"`
	SegmentSeconds   int      `json:"segment_seconds"`
	MOTDPosition     string   `json:"motd_position"`
	MOTDChance       int      `json:"motd_chance"`
	ShowMOTDAlone    bool     `json:"show_motd_alone"`
	ShowRank         bool     `json:"show_rank"`
	Fields           []string `json:"fields"`
	Separator        string   `json:"separator"`
	LabelText        string   `json:"label_text,omitempty"`
	Prefix           string   `json:"prefix,omitempty"`
	Suffix           string   `json:"suffix,omitempty"`
	CaseMode         string   `json:"case_mode"`
	Direction        string   `json:"direction"`
	ScrollSeconds    int      `json:"scroll_seconds"`
	GapREM           int      `json:"gap_rem"`
	RuleWeight       int      `json:"rule_weight"`
	RuleInset        int      `json:"rule_inset"`
	StripPadding     int      `json:"strip_padding"`
	HoverEffect      string   `json:"hover_effect"`
	LinkStyle        string   `json:"link_style"`
	CustomTemplate   string   `json:"custom_template,omitempty"`
}

func DefaultScrollLaboratorySettings() ScrollLaboratorySettings {
	return ScrollLaboratorySettings{
		Preset: "minimal", Motion: "continuous", Rules: "solid", Speed: "slow",
		RotationMinutes: 60, RotationStrategy: "shuffle-bag", SegmentSeconds: 8,
		MOTDPosition: "after", MOTDChance: 100, Fields: []string{"title", "artist", "album"},
		Separator: "𖧷", CaseMode: "preserve", Direction: "left", ScrollSeconds: 48,
		GapREM: 6, RuleWeight: 1, RuleInset: 0, StripPadding: 12,
		HoverEffect: "invert", LinkStyle: "flower-label",
		CustomTemplate: "{title} — {artist} · {album} 𖧷 {motd}",
	}
}

func normalizeScrollLaboratorySettings(l ScrollLaboratorySettings) ScrollLaboratorySettings {
	d := DefaultScrollLaboratorySettings()
	if l.Preset == "" {
		l.Preset = d.Preset
	}
	if l.Motion == "" {
		l.Motion = d.Motion
	}
	if l.Rules == "" {
		l.Rules = d.Rules
	}
	if l.Speed == "" {
		l.Speed = d.Speed
	}
	if l.RotationMinutes == 0 {
		l.RotationMinutes = d.RotationMinutes
	}
	if l.RotationStrategy == "" {
		l.RotationStrategy = d.RotationStrategy
	}
	if l.SegmentSeconds == 0 {
		l.SegmentSeconds = d.SegmentSeconds
	}
	if l.MOTDPosition == "" {
		l.MOTDPosition = d.MOTDPosition
	}
	if l.MOTDChance == 0 {
		l.MOTDChance = d.MOTDChance
	}
	if len(l.Fields) == 0 {
		l.Fields = append([]string{}, d.Fields...)
	}
	if strings.TrimSpace(l.Separator) == "" {
		l.Separator = d.Separator
	}
	if l.CaseMode == "" {
		l.CaseMode = d.CaseMode
	}
	if l.Direction == "" {
		l.Direction = d.Direction
	}
	if l.ScrollSeconds == 0 {
		switch l.Speed {
		case "quick":
			l.ScrollSeconds = 16
		case "medium":
			l.ScrollSeconds = 28
		default:
			l.ScrollSeconds = d.ScrollSeconds
		}
	}
	if l.GapREM == 0 {
		l.GapREM = d.GapREM
	}
	if l.RuleWeight == 0 {
		l.RuleWeight = d.RuleWeight
	}
	if l.StripPadding == 0 {
		l.StripPadding = d.StripPadding
	}
	if l.HoverEffect == "" {
		l.HoverEffect = d.HoverEffect
	}
	if l.LinkStyle == "" {
		l.LinkStyle = d.LinkStyle
	}
	if l.CustomTemplate == "" {
		l.CustomTemplate = d.CustomTemplate
	}
	return l
}

type PublicListening struct {
	TrackName string `json:"track_name"`
	Artist    string `json:"artist"`
	Album     string `json:"album,omitempty"`
	LastFMURL string `json:"lastfm_url"`
	Source    string `json:"source"`
	Rank      int    `json:"rank,omitempty"`
}

func (p ListeningPublication) Public() PublicListening {
	return PublicListening{TrackName: p.TrackName, Artist: p.Artist, Album: p.Album, LastFMURL: p.LastFMURL, Source: "last.fm"}
}
func (t ListeningTrack) Public() PublicListening {
	return PublicListening{TrackName: t.TrackName, Artist: t.Artist, Album: t.Album, LastFMURL: t.LastFMURL, Source: "last.fm", Rank: t.Rank}
}

type PublicTransmission struct {
	Mode       string                   `json:"mode"`
	Visible    bool                     `json:"visible"`
	Tracks     []PublicListening        `json:"tracks"`
	MOTDs      []string                 `json:"motds"`
	Laboratory ScrollLaboratorySettings `json:"laboratory"`
}
type ListeningState struct {
	Settings      LastFMSettings           `json:"settings"`
	Mode          string                   `json:"mode"`
	Published     *ListeningPublication    `json:"published,omitempty"`
	Weekly        []ListeningTrack         `json:"weekly"`
	WeeklyFrom    time.Time                `json:"weekly_from,omitempty"`
	WeeklyTo      time.Time                `json:"weekly_to,omitempty"`
	WeeklySavedAt time.Time                `json:"weekly_saved_at,omitempty"`
	Visible       bool                     `json:"visible"`
	History       []ListeningPublication   `json:"history"`
	MOTDs         []TransmissionMOTD       `json:"motds"`
	Laboratory    ScrollLaboratorySettings `json:"laboratory"`
}

func normalizeLastFMUsername(v string) (string, error) {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > 64 {
		return "", errors.New("Last.fm username is too long")
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("Last.fm username contains invalid characters")
		}
	}
	return v, nil
}
func (s *Store) ListeningState() ListeningState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listeningStateLocked()
}
func (s *Store) listeningStateLocked() ListeningState {
	mode := s.database.TransmissionMode
	if mode == "" {
		if s.database.ListeningPublished != nil {
			mode = "recent"
		} else {
			mode = "hidden"
		}
	}
	lab := normalizeScrollLaboratorySettings(s.database.ScrollLaboratory)
	st := ListeningState{Settings: s.database.LastFMSettings, Mode: mode, Weekly: append([]ListeningTrack{}, s.database.WeeklyShowcase...), WeeklyFrom: s.database.WeeklyShowcaseFrom, WeeklyTo: s.database.WeeklyShowcaseTo, WeeklySavedAt: s.database.WeeklyShowcaseSavedAt, Visible: s.database.ListeningVisible, History: append([]ListeningPublication{}, s.database.ListeningHistory...), MOTDs: append([]TransmissionMOTD{}, s.database.TransmissionMOTDs...), Laboratory: lab}
	if s.database.ListeningPublished != nil {
		c := *s.database.ListeningPublished
		st.Published = &c
	}
	return st
}
func (s *Store) PublicTransmission() (PublicTransmission, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.database.ListeningVisible {
		return PublicTransmission{}, false
	}
	mode := s.database.TransmissionMode
	if mode == "" {
		mode = "recent"
	}
	tracks := []PublicListening{}
	if mode == "weekly" {
		for _, t := range s.database.WeeklyShowcase {
			tracks = append(tracks, t.Public())
		}
	} else if mode == "recent" && s.database.ListeningPublished != nil {
		tracks = append(tracks, s.database.ListeningPublished.Public())
	}
	motds := []string{}
	for _, m := range s.database.TransmissionMOTDs {
		if m.Enabled && strings.TrimSpace(m.Text) != "" {
			motds = append(motds, m.Text)
		}
	}
	if len(tracks) == 0 && len(motds) == 0 {
		return PublicTransmission{}, false
	}
	lab := normalizeScrollLaboratorySettings(s.database.ScrollLaboratory)
	return PublicTransmission{Mode: mode, Visible: true, Tracks: tracks, MOTDs: motds, Laboratory: lab}, true
}
func (s *Store) PublicListening() (PublicListening, bool) {
	t, ok := s.PublicTransmission()
	if !ok || len(t.Tracks) == 0 {
		return PublicListening{}, false
	}
	return t.Tracks[0], true
}
func (s *Store) SaveLastFMUsername(username string) (LastFMSettings, error) {
	u, e := normalizeLastFMUsername(username)
	if e != nil {
		return LastFMSettings{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.LastFMSettings.Username = u
	s.database.LastFMSettings.UpdatedAt = time.Now().UTC()
	s.database.LastFMSettings.LastError = ""
	e = s.persistListeningLocked()
	return s.database.LastFMSettings, e
}
func (s *Store) RecordLastFMCheck(checkErr error) error {
	return s.RecordLastFMDiagnostic(checkErr, 0, 0)
}
func (s *Store) RecordLastFMDiagnostic(checkErr error, d time.Duration, count int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := time.Now().UTC()
	s.database.LastFMSettings.LastCheckedAt = n
	s.database.LastFMSettings.LastDurationMS = d.Milliseconds()
	s.database.LastFMSettings.LastResponseCount = count
	if checkErr != nil {
		s.database.LastFMSettings.LastError = strings.TrimSpace(checkErr.Error())
		s.database.LastFMSettings.LastStatusCode = "error"
	} else {
		s.database.LastFMSettings.LastError = ""
		s.database.LastFMSettings.LastSuccessAt = n
		s.database.LastFMSettings.LastStatusCode = "ok"
	}
	return s.persistListeningLocked()
}
func (s *Store) PublishListening(track ListeningTrack) (ListeningPublication, error) {
	track, e := track.normalized()
	if e != nil {
		return ListeningPublication{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := ListeningPublication{ID: s.database.NextListeningPublicationID, TrackName: track.TrackName, Artist: track.Artist, Album: track.Album, LastFMURL: track.LastFMURL, MBID: track.MBID, PlayedAt: track.PlayedAt, PublishedAt: time.Now().UTC()}
	if p.ID < 1 {
		p.ID = 1
	}
	s.database.NextListeningPublicationID = p.ID + 1
	s.database.ListeningPublished = &p
	s.database.WeeklyShowcase = nil
	s.database.TransmissionMode = "recent"
	s.database.ListeningVisible = true
	s.database.ListeningHistory = append([]ListeningPublication{p}, s.database.ListeningHistory...)
	if len(s.database.ListeningHistory) > maxListeningHistory {
		s.database.ListeningHistory = s.database.ListeningHistory[:maxListeningHistory]
	}
	e = s.persistListeningLocked()
	return p, e
}
func (s *Store) ReplaceWeeklyShowcase(tracks []ListeningTrack, from, to time.Time) (ListeningState, error) {
	if len(tracks) > MaxWeeklyShowcaseTracks {
		tracks = tracks[:MaxWeeklyShowcaseTracks]
	}
	normalized := make([]ListeningTrack, 0, len(tracks))
	for i, t := range tracks {
		n, e := t.normalized()
		if e != nil {
			return ListeningState{}, e
		}
		n.Rank = i + 1
		normalized = append(normalized, n)
	}
	if len(normalized) == 0 {
		return ListeningState{}, errors.New("weekly showcase contains no tracks")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.WeeklyShowcase = normalized
	s.database.WeeklyShowcaseFrom = from
	s.database.WeeklyShowcaseTo = to
	s.database.WeeklyShowcaseSavedAt = time.Now().UTC()
	s.database.ListeningPublished = nil
	s.database.TransmissionMode = "weekly"
	s.database.ListeningVisible = true
	if e := s.persistListeningLocked(); e != nil {
		return ListeningState{}, e
	}
	return s.listeningStateLocked(), nil
}
func hasEnabledMOTD(items []TransmissionMOTD) bool {
	for _, item := range items {
		if item.Enabled && strings.TrimSpace(item.Text) != "" {
			return true
		}
	}
	return false
}

func (s *Store) SetTransmissionMode(mode string) (ListeningState, error) {
	mode = strings.TrimSpace(mode)
	if mode != "hidden" && mode != "recent" && mode != "weekly" && mode != "motd" {
		return ListeningState{}, errors.New("invalid transmission mode")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode == "recent" && s.database.ListeningPublished == nil {
		return ListeningState{}, errors.New("publish a recent scrobble first")
	}
	if mode == "weekly" && len(s.database.WeeklyShowcase) == 0 {
		return ListeningState{}, errors.New("save a weekly showcase first")
	}
	if mode == "motd" && !hasEnabledMOTD(s.database.TransmissionMOTDs) {
		return ListeningState{}, errors.New("enable at least one MOTD first")
	}
	s.database.TransmissionMode = mode
	s.database.ListeningVisible = mode != "hidden"
	if e := s.persistListeningLocked(); e != nil {
		return ListeningState{}, e
	}
	return s.listeningStateLocked(), nil
}
func (s *Store) ClearWeeklyShowcase() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.WeeklyShowcase = nil
	s.database.WeeklyShowcaseFrom = time.Time{}
	s.database.WeeklyShowcaseTo = time.Time{}
	s.database.WeeklyShowcaseSavedAt = time.Time{}
	if s.database.TransmissionMode == "weekly" {
		if normalizeScrollLaboratorySettings(s.database.ScrollLaboratory).ShowMOTDAlone && hasEnabledMOTD(s.database.TransmissionMOTDs) {
			s.database.TransmissionMode = "motd"
			s.database.ListeningVisible = true
		} else {
			s.database.TransmissionMode = "hidden"
			s.database.ListeningVisible = false
		}
	}
	return s.persistListeningLocked()
}
func (s *Store) SetListeningVisibility(v bool) (ListeningState, error) {
	if !v {
		return s.SetTransmissionMode("hidden")
	}
	s.mu.RLock()
	mode := s.database.TransmissionMode
	s.mu.RUnlock()
	if mode == "" || mode == "hidden" {
		state := s.ListeningState()
		switch {
		case state.Published != nil:
			mode = "recent"
		case len(state.Weekly) > 0:
			mode = "weekly"
		case hasEnabledMOTD(state.MOTDs):
			mode = "motd"
		default:
			mode = "recent"
		}
	}
	return s.SetTransmissionMode(mode)
}
func (s *Store) ClearPublishedListening() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.ListeningPublished = nil
	if s.database.TransmissionMode == "recent" {
		if normalizeScrollLaboratorySettings(s.database.ScrollLaboratory).ShowMOTDAlone && hasEnabledMOTD(s.database.TransmissionMOTDs) {
			s.database.TransmissionMode = "motd"
			s.database.ListeningVisible = true
		} else {
			s.database.TransmissionMode = "hidden"
			s.database.ListeningVisible = false
		}
	}
	return s.persistListeningLocked()
}
func (s *Store) SaveScrollLaboratory(l ScrollLaboratorySettings) (ScrollLaboratorySettings, error) {
	l = normalizeScrollLaboratorySettings(l)
	valid := map[string]map[string]bool{
		"preset":    {"minimal": true, "divided": true, "transmission": true, "motd-trailing": true, "motd-leading": true, "segmented": true, "signal": true, "weekly-train": true, "custom": true},
		"motion":    {"continuous": true, "station": true, "alternating": true, "train": true, "bidirectional": true, "static": true},
		"rules":     {"solid": true, "dashed": true, "broken": true, "offset": true, "double": true},
		"speed":     {"slow": true, "medium": true, "quick": true, "custom": true},
		"motd":      {"hidden": true, "before": true, "after": true, "alternate": true},
		"rotation":  {"shuffle-bag": true, "random": true, "sequence": true},
		"case":      {"preserve": true, "lowercase": true, "uppercase": true},
		"direction": {"left": true, "right": true, "alternate": true},
		"hover":     {"invert": true, "underline": true, "none": true},
		"link":      {"flower-label": true, "flower": true, "label": true},
	}
	if !valid["preset"][l.Preset] || !valid["motion"][l.Motion] || !valid["rules"][l.Rules] || !valid["speed"][l.Speed] || !valid["motd"][l.MOTDPosition] || !valid["rotation"][l.RotationStrategy] || !valid["case"][l.CaseMode] || !valid["direction"][l.Direction] || !valid["hover"][l.HoverEffect] || !valid["link"][l.LinkStyle] {
		return ScrollLaboratorySettings{}, errors.New("invalid scroll laboratory setting")
	}
	if l.RotationMinutes < 1 || l.RotationMinutes > 1440 {
		return ScrollLaboratorySettings{}, errors.New("rotation duration must be between 1 and 1440 minutes")
	}
	if l.SegmentSeconds < 2 || l.SegmentSeconds > 120 {
		return ScrollLaboratorySettings{}, errors.New("segment duration must be between 2 and 120 seconds")
	}
	if l.MOTDChance < 1 || l.MOTDChance > 100 {
		return ScrollLaboratorySettings{}, errors.New("MOTD chance must be between 1 and 100 percent")
	}
	if l.ScrollSeconds < 8 || l.ScrollSeconds > 180 {
		return ScrollLaboratorySettings{}, errors.New("scroll duration must be between 8 and 180 seconds")
	}
	if l.GapREM < 2 || l.GapREM > 24 {
		return ScrollLaboratorySettings{}, errors.New("scroll gap must be between 2 and 24 rem")
	}
	if l.RuleWeight < 1 || l.RuleWeight > 4 {
		return ScrollLaboratorySettings{}, errors.New("rule weight must be between 1 and 4 pixels")
	}
	if l.RuleInset < 0 || l.RuleInset > 20 {
		return ScrollLaboratorySettings{}, errors.New("rule inset must be between 0 and 20 percent")
	}
	if l.StripPadding < 6 || l.StripPadding > 32 {
		return ScrollLaboratorySettings{}, errors.New("strip padding must be between 6 and 32 pixels")
	}
	if len([]rune(l.Separator)) > 8 || len([]rune(l.LabelText)) > 40 || len([]rune(l.Prefix)) > 40 || len([]rune(l.Suffix)) > 40 || len([]rune(l.CustomTemplate)) > 240 {
		return ScrollLaboratorySettings{}, errors.New("scroll composition text is too long")
	}
	allowedFields := map[string]bool{"title": true, "artist": true, "album": true}
	seen := map[string]bool{}
	for _, field := range l.Fields {
		if !allowedFields[field] || seen[field] {
			return ScrollLaboratorySettings{}, errors.New("invalid scroll field order")
		}
		seen[field] = true
	}
	if len(l.Fields) == 0 {
		return ScrollLaboratorySettings{}, errors.New("at least one track field must be shown")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.ScrollLaboratory = l
	if e := s.persistListeningLocked(); e != nil {
		return ScrollLaboratorySettings{}, e
	}
	return l, nil
}
func (s *Store) AddMOTD(text string) (TransmissionMOTD, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return TransmissionMOTD{}, errors.New("MOTD cannot be empty")
	}
	if len([]rune(text)) > 160 {
		return TransmissionMOTD{}, errors.New("MOTD must be 160 characters or fewer")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.database.TransmissionMOTDs) >= MaxMOTDs {
		return TransmissionMOTD{}, errors.New("MOTD limit reached")
	}
	id := s.database.NextMOTDID
	if id < 1 {
		id = 1
	}
	m := TransmissionMOTD{ID: id, Text: text, Enabled: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	s.database.NextMOTDID = id + 1
	s.database.TransmissionMOTDs = append(s.database.TransmissionMOTDs, m)
	e := s.persistListeningLocked()
	return m, e
}
func (s *Store) UpdateMOTD(id int64, text string, enabled bool) (TransmissionMOTD, error) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > 160 {
		return TransmissionMOTD{}, errors.New("MOTD must contain 1 to 160 characters")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.database.TransmissionMOTDs {
		if s.database.TransmissionMOTDs[i].ID == id {
			s.database.TransmissionMOTDs[i].Text = text
			s.database.TransmissionMOTDs[i].Enabled = enabled
			s.database.TransmissionMOTDs[i].UpdatedAt = time.Now().UTC()
			if s.database.TransmissionMode == "motd" && !hasEnabledMOTD(s.database.TransmissionMOTDs) {
				s.database.TransmissionMode = "hidden"
				s.database.ListeningVisible = false
			}
			e := s.persistListeningLocked()
			return s.database.TransmissionMOTDs[i], e
		}
	}
	return TransmissionMOTD{}, ErrNotFound
}
func (s *Store) DeleteMOTD(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.database.TransmissionMOTDs[:0]
	found := false
	for _, m := range s.database.TransmissionMOTDs {
		if m.ID == id {
			found = true
			continue
		}
		out = append(out, m)
	}
	if !found {
		return ErrNotFound
	}
	s.database.TransmissionMOTDs = out
	if s.database.TransmissionMode == "motd" && !hasEnabledMOTD(out) {
		s.database.TransmissionMode = "hidden"
		s.database.ListeningVisible = false
	}
	return s.persistListeningLocked()
}
func (s *Store) ClearMOTDs() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.TransmissionMOTDs = nil
	if s.database.TransmissionMode == "motd" {
		s.database.TransmissionMode = "hidden"
		s.database.ListeningVisible = false
	}
	return s.persistListeningLocked()
}
func (s *Store) RepublishListening(id int64) (ListeningPublication, error) {
	s.mu.RLock()
	var x ListeningPublication
	ok := false
	for _, p := range s.database.ListeningHistory {
		if p.ID == id {
			x = p
			ok = true
			break
		}
	}
	s.mu.RUnlock()
	if !ok {
		return ListeningPublication{}, ErrNotFound
	}
	return s.PublishListening(ListeningTrack{TrackName: x.TrackName, Artist: x.Artist, Album: x.Album, LastFMURL: x.LastFMURL, MBID: x.MBID, PlayedAt: x.PlayedAt})
}
func (s *Store) DeleteListeningHistory(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.database.ListeningHistory[:0]
	found := false
	for _, p := range s.database.ListeningHistory {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return ErrNotFound
	}
	s.database.ListeningHistory = out
	return s.persistListeningLocked()
}
func (s ListeningState) Summary(api bool) map[string]any {
	return map[string]any{"source": "last.fm", "api_configured": api, "configured": strings.TrimSpace(s.Settings.Username) != "", "username": s.Settings.Username, "visible": s.Visible, "mode": s.Mode, "published": s.Published, "weekly_count": len(s.Weekly), "motd_count": len(s.MOTDs), "publication_count": len(s.History), "last_checked_at": s.Settings.LastCheckedAt, "last_error": s.Settings.LastError}
}
func (p ListeningPublication) String() string {
	if p.Album == "" {
		return fmt.Sprintf("%s — %s", p.TrackName, p.Artist)
	}
	return fmt.Sprintf("%s — %s · %s", p.TrackName, p.Artist, p.Album)
}
