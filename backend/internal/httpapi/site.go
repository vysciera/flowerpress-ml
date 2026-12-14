package httpapi

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"neworigami/internal/store"
)

// siteSettings are the site-wide presentation choices.
type siteSettings struct {
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Intro            string   `json:"intro,omitempty"`
	ArticleIntro     string   `json:"article_intro,omitempty"`
	SearchVisibility string   `json:"search_visibility"` // index or noindex
	RobotsExtra      string   `json:"robots_extra,omitempty"`
	ShareImage       string   `json:"share_image,omitempty"` // photograph key
	FeedMode         string   `json:"feed_mode"`             // summary or full
	Featured         []string `json:"featured,omitempty"`    // node keys, in order
	ProjectLayout    string   `json:"project_layout,omitempty"`
	ShowEXIF         bool     `json:"show_exif"`
	Favicon          string   `json:"favicon,omitempty"` // material sha
}

func (s *Server) siteSettings() siteSettings {
	v := siteSettings{Title: "flowerpress", SearchVisibility: "index", FeedMode: "summary"}
	_ = s.store.GetSetting("site", &v)
	return v
}

func (in *siteSettings) clean() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" || len(in.Title) > 120 {
		return fail(http.StatusUnprocessableEntity, "the site title is 1-120 characters")
	}
	if len(in.Description) > 500 || len(in.Intro) > 20000 || len(in.ArticleIntro) > 20000 || len(in.RobotsExtra) > 4000 {
		return fail(http.StatusUnprocessableEntity, "a site setting is too long")
	}
	if in.SearchVisibility != "index" && in.SearchVisibility != "noindex" {
		return fail(http.StatusUnprocessableEntity, "search visibility is index or noindex")
	}
	if in.FeedMode != "summary" && in.FeedMode != "full" {
		return fail(http.StatusUnprocessableEntity, "the feed is summary or full")
	}
	if len(in.Featured) > 50 {
		return fail(http.StatusUnprocessableEntity, "feature at most 50 resources")
	}
	return nil
}

func (s *Server) getSiteSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.siteSettings(), nil
}

func (s *Server) putSiteSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in siteSettings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	if in.ShareImage != "" {
		if n, err := s.store.ResolveNode(in.ShareImage); err != nil || n.Kind != "photograph" {
			return nil, fail(http.StatusUnprocessableEntity, "the share image must be a photograph")
		}
	}
	if in.Favicon != "" {
		if m, err := s.store.GetMaterial(in.Favicon); err != nil || !strings.HasPrefix(m.MIME, "image/") {
			return nil, fail(http.StatusUnprocessableEntity, "the favicon must be an uploaded image")
		}
	}
	if err := s.store.PutSetting("site", in); err != nil {
		return nil, err
	}
	s.store.Audit("settings.site", "", "", s.clientIP(r))
	return in, nil
}

// witnessSite is the public part of the site settings, with the featured
// resources resolved through the membrane.
func (s *Server) witnessSite(w http.ResponseWriter, r *http.Request) (any, error) {
	site := s.siteSettings()
	v := s.viewer(r)
	featured := []WSummary{}
	for _, key := range site.Featured {
		if n, err := s.store.ResolveNode(key); err == nil && s.listed(n) {
			featured = append(featured, s.summary(n, v))
		}
	}
	out := map[string]any{"title": site.Title, "description": site.Description, "intro": site.Intro,
		"article_intro": site.ArticleIntro, "featured": featured, "project_layout": site.ProjectLayout,
		"search_visibility": site.SearchVisibility}
	if o, err := s.store.GetOwner(); err == nil {
		out["owner"] = s.ownerView(o)
	}
	return out, nil
}

// About.

type contactLink struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	NewTab bool   `json:"new_tab,omitempty"`
}

type aboutPage struct {
	Text        string        `json:"text"`
	Visibility  string        `json:"visibility"` // public or private
	Image       string        `json:"image,omitempty"`
	ImageSize   string        `json:"image_size,omitempty"` // small, medium, large, full
	Links       []contactLink `json:"links,omitempty"`
	PublishedAt *time.Time    `json:"published_at,omitempty"`
	UpdatedAt   *time.Time    `json:"updated_at,omitempty"`
}

type aboutSettings struct {
	aboutPage
	Draft *aboutPage `json:"draft,omitempty"`
}

func (s *Server) aboutSettings() aboutSettings {
	v := aboutSettings{aboutPage: aboutPage{Visibility: "public", ImageSize: "medium"}}
	_ = s.store.GetSetting("about", &v)
	return v
}

func (p *aboutPage) clean(s *Server) error {
	if len(p.Text) > 200_000 {
		return fail(http.StatusUnprocessableEntity, "the about text is too long")
	}
	if p.Visibility != "public" && p.Visibility != "private" {
		return fail(http.StatusUnprocessableEntity, "the about page is public or private")
	}
	if p.ImageSize == "" {
		p.ImageSize = "medium"
	}
	if !slices.Contains([]string{"small", "medium", "large", "full"}, p.ImageSize) {
		return fail(http.StatusUnprocessableEntity, "image size is small, medium, large or full")
	}
	if p.Image != "" {
		n, err := s.store.ResolveNode(p.Image)
		if err != nil || n.Kind != "photograph" {
			return fail(http.StatusUnprocessableEntity, "the about image must be a photograph")
		}
		p.Image = n.Key
	}
	if len(p.Links) > 30 {
		return fail(http.StatusUnprocessableEntity, "at most 30 links")
	}
	for _, l := range p.Links {
		if strings.TrimSpace(l.Label) == "" || !(strings.HasPrefix(l.URL, "https://") || strings.HasPrefix(l.URL, "http://") || strings.HasPrefix(l.URL, "mailto:")) {
			return fail(http.StatusUnprocessableEntity, "links need a label and an https://, http:// or mailto: address")
		}
	}
	return nil
}

func (s *Server) getAbout(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.aboutSettings(), nil
}

// putAbout saves the draft; publishAbout makes it what visitors see.
func (s *Server) putAbout(w http.ResponseWriter, r *http.Request) (any, error) {
	var in aboutPage
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := in.clean(s); err != nil {
		return nil, err
	}
	now := s.store.Now()
	in.UpdatedAt, in.PublishedAt = &now, nil
	about := s.aboutSettings()
	about.Draft = &in
	return about, s.store.PutSetting("about", about)
}

func (s *Server) publishAbout(w http.ResponseWriter, r *http.Request) (any, error) {
	about := s.aboutSettings()
	if about.Draft == nil {
		return about, nil
	}
	now := s.store.Now()
	about.aboutPage = *about.Draft
	about.PublishedAt, about.UpdatedAt = &now, &now
	about.Draft = nil
	if err := s.store.PutSetting("about", about); err != nil {
		return nil, err
	}
	s.store.Audit("about.publish", "", "", s.clientIP(r))
	return about, nil
}

func (s *Server) witnessAbout(w http.ResponseWriter, r *http.Request) (any, error) {
	about := s.aboutSettings()
	if about.Visibility != "public" {
		return nil, store.ErrNotFound
	}
	out := map[string]any{"text": about.Text, "image_size": about.ImageSize, "links": about.Links, "published_at": about.PublishedAt}
	if about.Image != "" {
		if n, err := s.store.ResolveNode(about.Image); err == nil {
			if img, ok := s.photographImage(n, store.ItemContext{}, false); ok {
				out["image"] = img
			}
		}
	}
	out["references"] = s.references(about.Text, s.viewer(r), false)
	return out, nil
}

// House.

func (s *Server) getHouseSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var v json.RawMessage = json.RawMessage(`{}`)
	_ = s.store.GetSetting("house", &v)
	return v, nil
}

func (s *Server) putHouseSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var v map[string]any
	if err := decode(r, &v); err != nil {
		return nil, err
	}
	if raw, _ := json.Marshal(v); len(raw) > 256<<10 {
		return nil, fail(http.StatusUnprocessableEntity, "the house settings are too large")
	}
	return v, s.store.PutSetting("house", v)
}

// witnessHouse is the relationship map: listed nodes, and the public edges
// between them. An edge into a node the Witness can't see is dropped from
// the map (the node page shows its placeholder instead).
func (s *Server) witnessHouse(w http.ResponseWriter, r *http.Request) (any, error) {
	v := s.viewer(r)
	all, err := s.store.ListPublished("")
	if err != nil {
		return nil, err
	}
	type houseNode struct {
		WSummary
		ID string `json:"id"`
	}
	nodes := []houseNode{}
	visible := map[string]string{} // id -> key
	for _, p := range all {
		if !s.listed(p.Node) {
			continue
		}
		sum := s.summary(p.Node, v)
		if sum.Hidden {
			continue
		}
		nodes = append(nodes, houseNode{WSummary: sum, ID: p.Node.Key})
		visible[p.Node.ID] = p.Node.Key
	}
	type houseEdge struct {
		Source   string `json:"source"`
		Target   string `json:"target"`
		Kind     string `json:"kind"`
		Label    string `json:"label,omitempty"`
		Directed bool   `json:"directed"`
	}
	edges := []houseEdge{}
	all2, err := s.store.AllEdges()
	if err != nil {
		return nil, err
	}
	for _, e := range all2 {
		src, okS := visible[e.Source]
		dst, okT := visible[e.Target]
		if !okS || !okT || e.Visibility != "public" {
			continue
		}
		edges = append(edges, houseEdge{Source: src, Target: dst, Kind: e.Kind, Label: e.Label, Directed: e.Directed})
	}
	var settings map[string]any
	_ = s.store.GetSetting("house", &settings)
	return map[string]any{"nodes": nodes, "edges": edges, "settings": publicHouseSettings(settings)}, nil
}

// publicHouseSettings drops owner-only notes ("private" keys) before the
// settings cross the membrane.
func publicHouseSettings(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		if k == "private" {
			continue
		}
		out[k] = v
	}
	return out
}

// Site files.

func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	site := s.siteSettings()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if site.SearchVisibility == "noindex" {
		fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
		return
	}
	fmt.Fprintf(w, "User-agent: *\nDisallow: /account\nDisallow: /api/\nDisallow: /house\nSitemap: %s/sitemap.xml\n", s.cfg.BaseURL)
	if site.RobotsExtra != "" {
		fmt.Fprintln(w, strings.TrimSpace(site.RobotsExtra))
	}
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	type url struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	type urlset struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []url    `xml:"url"`
	}
	set := urlset{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, path := range []string{"/", "/projects", "/articles", "/exhibitions", "/about/"} {
		set.URLs = append(set.URLs, url{Loc: s.cfg.BaseURL + path})
	}
	if s.siteSettings().SearchVisibility == "index" {
		all, _ := s.store.ListPublished("")
		for _, p := range all {
			if !s.listed(p.Node) || p.Node.Protected || p.Content.Attributes.Discovery != nil && p.Content.Attributes.Discovery.Indexing == "noindex" {
				continue
			}
			set.URLs = append(set.URLs, url{Loc: s.cfg.BaseURL + routeFor(p.Node), LastMod: p.At.Format("2006-01-02")})
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	fmt.Fprint(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(set)
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request) {
	site := s.siteSettings()
	type link struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr,omitempty"`
	}
	type content struct {
		Type string `xml:"type,attr"`
		Text string `xml:",chardata"`
	}
	type entry struct {
		Title   string   `xml:"title"`
		ID      string   `xml:"id"`
		Link    link     `xml:"link"`
		Updated string   `xml:"updated"`
		Summary string   `xml:"summary,omitempty"`
		Content *content `xml:"content,omitempty"`
	}
	type feed struct {
		XMLName xml.Name `xml:"feed"`
		NS      string   `xml:"xmlns,attr"`
		Title   string   `xml:"title"`
		ID      string   `xml:"id"`
		Links   []link   `xml:"link"`
		Updated string   `xml:"updated"`
		Entries []entry  `xml:"entry"`
	}
	f := feed{NS: "http://www.w3.org/2005/Atom", Title: site.Title, ID: s.cfg.BaseURL + "/",
		Links: []link{{Href: s.cfg.BaseURL + "/"}, {Href: s.cfg.BaseURL + "/feed.xml", Rel: "self"}}, Updated: s.store.Now().Format(time.RFC3339)}
	all, _ := s.store.ListPublished("")
	slices.SortFunc(all, func(a, b store.Published) int { return b.At.Compare(a.At) })
	for _, p := range all {
		if !s.listed(p.Node) || len(f.Entries) >= 50 {
			continue
		}
		e := entry{Title: p.Content.Title, ID: s.cfg.BaseURL + "/r/" + p.Node.ID, Link: link{Href: s.cfg.BaseURL + routeFor(p.Node)},
			Updated: p.At.Format(time.RFC3339), Summary: p.Content.Summary}
		if p.Node.Protected {
			e.Summary = ""
		} else if site.FeedMode == "full" && p.Content.Body != "" {
			e.Content = &content{Type: "text", Text: p.Content.Body}
		}
		f.Entries = append(f.Entries, e)
	}
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	fmt.Fprint(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(f)
}

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	site := s.siteSettings()
	writeJSON(w, http.StatusOK, map[string]any{"name": site.Title, "short_name": site.Title, "start_url": "/", "display": "browser",
		"icons": []map[string]string{{"src": "/favicon.ico", "sizes": "any"}}})
}

func (s *Server) favicon(w http.ResponseWriter, r *http.Request) {
	if sha := s.siteSettings().Favicon; sha != "" {
		if m, err := s.store.GetMaterial(sha); err == nil {
			if f, err := s.lib.Open(m.SHA); err == nil {
				defer f.Close()
				info, _ := f.Stat()
				w.Header().Set("Content-Type", m.MIME)
				w.Header().Set("Cache-Control", "public, max-age=86400")
				http.ServeContent(w, r, "", info.ModTime(), f)
				return
			}
		}
	}
	s.serveStatic(w, r, "favicon.ico")
}

// Contact sheet presets: the workstation's saved settings, owner only.

type contactSheetPreset struct {
	Name    string          `json:"name"`
	SavedAt time.Time       `json:"saved_at"`
	Options json.RawMessage `json:"options"`
}

func (s *Server) getContactSheetPresets(w http.ResponseWriter, r *http.Request) (any, error) {
	presets := []contactSheetPreset{}
	_ = s.store.GetSetting("contact_sheet_presets", &presets)
	return map[string]any{"presets": presets}, nil
}

func (s *Server) putContactSheetPresets(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Presets []contactSheetPreset `json:"presets"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Presets) > 12 {
		return nil, fail(http.StatusUnprocessableEntity, "keep at most 12 presets")
	}
	seen := map[string]bool{}
	for i := range in.Presets {
		p := &in.Presets[i]
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" || len(p.Name) > 60 {
			return nil, fail(http.StatusUnprocessableEntity, "a preset name is 1-60 characters")
		}
		if seen[strings.ToLower(p.Name)] {
			return nil, fail(http.StatusUnprocessableEntity, "preset names must differ")
		}
		seen[strings.ToLower(p.Name)] = true
		if len(p.Options) > 16<<10 || (len(p.Options) > 0 && !json.Valid(p.Options)) {
			return nil, fail(http.StatusUnprocessableEntity, "a preset's options are invalid")
		}
		if len(p.Options) == 0 {
			p.Options = json.RawMessage(`{}`)
		}
		if p.SavedAt.IsZero() {
			p.SavedAt = s.store.Now()
		}
	}
	if in.Presets == nil {
		in.Presets = []contactSheetPreset{}
	}
	if err := s.store.PutSetting("contact_sheet_presets", in.Presets); err != nil {
		return nil, err
	}
	return map[string]any{"presets": in.Presets}, nil
}
