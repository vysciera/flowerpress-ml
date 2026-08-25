package httpapi

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"neworigami/internal/store"
)

var (
	titleTagPattern       = regexp.MustCompile(`(?is)<title>.*?</title>`)
	descriptionTagPattern = regexp.MustCompile(`(?is)<meta\s+name=["']description["'][^>]*>`)
	markupPattern         = regexp.MustCompile(`<[^>]+>`)
)

type discoveryPageMeta struct {
	Title             string
	Description       string
	SocialTitle       string
	SocialDescription string
	Canonical         string
	Image             string
	Type              string
	Robots            string
	JSONLD            any
}

func (s *Server) discoveryRoutes() {
	s.mux.HandleFunc("GET /robots.txt", s.robotsTXT)
	s.mux.HandleFunc("GET /sitemap.xml", s.sitemapXML)
	s.mux.HandleFunc("GET /feed.xml", s.feedXML)
	s.mux.HandleFunc("GET /site.webmanifest", s.webManifest)
	s.mux.HandleFunc("GET /api/account/discovery-diagnostics", s.requireUser(s.discoveryDiagnostics))
}

func (s *Server) siteBaseURL() string {
	return strings.TrimRight(strings.TrimSpace(s.config.BaseURL), "/")
}

func (s *Server) absoluteSiteURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return s.siteBaseURL() + raw
	}
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") {
		return parsed.String()
	}
	return ""
}

func plainDiscoveryText(raw string, limit int) string {
	raw = markupPattern.ReplaceAllString(raw, " ")
	replacer := strings.NewReplacer("#", " ", "*", " ", "_", " ", "`", " ", "[", " ", "]", " ", "(", " ", ")", " ", ">", " ", "~", " ")
	raw = replacer.Replace(raw)
	raw = strings.Join(strings.Fields(raw), " ")
	if limit > 0 && len([]rune(raw)) > limit {
		runes := []rune(raw)
		raw = strings.TrimSpace(string(runes[:limit-1])) + "…"
	}
	return raw
}

func (s *Server) defaultDescription(settings store.SiteSettings) string {
	if value := plainDiscoveryText(settings.SiteDescription, 320); value != "" {
		return value
	}
	if value := plainDiscoveryText(settings.Intro, 320); value != "" {
		return value
	}
	return settings.SiteTitle
}

func (s *Server) defaultShareImage(settings store.SiteSettings) string {
	if value := s.absoluteSiteURL(settings.DefaultShareImageURL); value != "" {
		return value
	}
	return s.absoluteSiteURL("/favicon.ico")
}

func (s *Server) pageMetaForRequest(r *http.Request) discoveryPageMeta {
	settings := s.store.Settings()
	siteTitle := strings.TrimSpace(settings.SiteTitle)
	if siteTitle == "" {
		siteTitle = "new origami."
	}
	meta := discoveryPageMeta{
		Title:             siteTitle,
		Description:       s.defaultDescription(settings),
		SocialTitle:       siteTitle,
		SocialDescription: s.defaultDescription(settings),
		Canonical:         s.absoluteSiteURL(r.URL.Path),
		Image:             s.defaultShareImage(settings),
		Type:              "website",
		Robots:            "index,follow",
		JSONLD: map[string]any{
			"@context": "https://schema.org",
			"@type":    "WebSite",
			"name":     siteTitle,
			"url":      s.siteBaseURL() + "/",
		},
	}
	if settings.SearchVisibility == store.SearchVisibilityHidden {
		meta.Robots = "noindex,nofollow"
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	staticTitle := func(label string) {
		meta.Title = label + " — " + siteTitle
		meta.SocialTitle = label
	}
	switch path {
	case "/projects":
		staticTitle("projects")
	case "/articles":
		staticTitle("articles")
	case "/exhibitions":
		staticTitle("exhibitions")
	case "/about":
		staticTitle("about")
		about := s.store.About()
		meta.Description = firstNonBlank(plainDiscoveryText(about.Text, 320), s.defaultDescription(settings))
		meta.SocialDescription = meta.Description
		aboutVisibility := store.NormalizeAboutVisibility(about.Visibility)
		if aboutVisibility != store.VisibilityPublic {
			meta.Robots = "noindex,nofollow"
		}
	}

	if project, ok := s.discoveryProjectForPath(path); ok {
		public := project.Public()
		resource := project.Discovery
		meta.Title = firstNonBlank(resource.Title, project.Title) + " — " + siteTitle
		meta.Description = firstNonBlank(plainDiscoveryText(resource.Description, 320), plainDiscoveryText(project.Description, 320), s.defaultDescription(settings))
		meta.Canonical = firstNonBlank(s.absoluteSiteURL(resource.CanonicalURL), s.absoluteSiteURL(public.LinkURL))
		meta.Image = firstNonBlank(s.absoluteSiteURL(resource.SocialImageURL), s.absoluteSiteURL(public.ThumbnailURL), s.defaultShareImage(settings))
		meta.Type = "website"
		if project.Type == store.ProjectTypeArticle {
			meta.Type = "article"
		}
		meta.SocialTitle = firstNonBlank(resource.SocialTitle, resource.Title, project.Title)
		meta.SocialDescription = firstNonBlank(plainDiscoveryText(resource.SocialDescription, 320), meta.Description)
		indexable := settings.SearchVisibility != store.SearchVisibilityHidden &&
			project.Publication.Visibility == store.VisibilityPublic &&
			project.Publication.Lifecycle == store.LifecyclePublished &&
			resource.Indexing != store.DiscoveryIndexDeny && strings.TrimSpace(project.PasswordHash) == ""
		if !indexable {
			meta.Robots = "noindex,nofollow"
		}
		if strings.TrimSpace(project.PasswordHash) != "" {
			meta.Description = s.defaultDescription(settings)
		}
		kind := "CreativeWork"
		if project.Type == store.ProjectTypeArticle {
			kind = "Article"
		} else if project.Type == store.ProjectTypeApplication {
			kind = "SoftwareApplication"
		}
		meta.JSONLD = map[string]any{
			"@context":     "https://schema.org",
			"@type":        kind,
			"name":         firstNonBlank(resource.Title, project.Title),
			"description":  meta.Description,
			"url":          meta.Canonical,
			"image":        meta.Image,
			"dateCreated":  project.CreatedAt.Format(time.RFC3339),
			"dateModified": project.UpdatedAt.Format(time.RFC3339),
		}
		if project.Type == store.ProjectTypeArticle && project.Publication.PublishedAt != nil {
			meta.JSONLD.(map[string]any)["datePublished"] = project.Publication.PublishedAt.Format(time.RFC3339)
		}
		return meta
	}

	if exhibition, ok := s.discoveryExhibitionForPath(path); ok {
		meta.Title = exhibition.Title + " — " + siteTitle
		meta.Description = firstNonBlank(plainDiscoveryText(exhibition.Text, 320), s.defaultDescription(settings))
		meta.SocialTitle = exhibition.Title
		meta.SocialDescription = meta.Description
		meta.Canonical = s.absoluteSiteURL(exhibition.LinkURL)
		for _, item := range exhibition.Items {
			if item.Image != nil && item.Image.URL != "" {
				meta.Image = s.absoluteSiteURL(item.Image.URL)
				break
			}
			if item.Project.ThumbnailURL != "" {
				meta.Image = s.absoluteSiteURL(item.Project.ThumbnailURL)
				break
			}
		}
		if settings.SearchVisibility == store.SearchVisibilityHidden || exhibition.Publication.Visibility != store.VisibilityPublic || exhibition.Publication.Lifecycle != store.LifecyclePublished {
			meta.Robots = "noindex,nofollow"
		}
		meta.JSONLD = map[string]any{
			"@context":     "https://schema.org",
			"@type":        "CollectionPage",
			"name":         exhibition.Title,
			"description":  meta.Description,
			"url":          meta.Canonical,
			"image":        meta.Image,
			"dateModified": exhibition.UpdatedAt.Format(time.RFC3339),
		}
	}
	return meta
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (s *Server) discoveryProjectForPath(path string) (store.Project, bool) {
	var prefix string
	switch {
	case strings.HasPrefix(path, "/projects/"):
		prefix = "/projects/"
	case strings.HasPrefix(path, "/articles/"):
		prefix = "/articles/"
	default:
		return store.Project{}, false
	}
	slug := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	if slug == "" || strings.Contains(slug, "/") {
		return store.Project{}, false
	}
	project, _, err := s.store.ProjectBySlug(slug)
	if err != nil {
		return store.Project{}, false
	}
	project = project.PublishedCopy()
	if !store.CanViewPublication(project.Publication, time.Now().UTC(), store.AccessContext{}) {
		return store.Project{}, false
	}
	if prefix == "/articles/" && project.Type != store.ProjectTypeArticle {
		return store.Project{}, false
	}
	return project, true
}

func (s *Server) discoveryExhibitionForPath(path string) (store.PublicExhibition, bool) {
	if !strings.HasPrefix(path, "/exhibitions/") {
		return store.PublicExhibition{}, false
	}
	slug := strings.Trim(strings.TrimPrefix(path, "/exhibitions/"), "/")
	if slug == "" || strings.Contains(slug, "/") {
		return store.PublicExhibition{}, false
	}
	item, err := s.store.ExhibitionBySlug(slug, false)
	return item, err == nil
}

func (s *Server) frontendHTML(r *http.Request, contents []byte) []byte {
	meta := s.pageMetaForRequest(r)
	title := "<title>" + html.EscapeString(meta.Title) + "</title>"
	description := `<meta name="description" content="` + html.EscapeString(meta.Description) + `">`
	contents = titleTagPattern.ReplaceAll(contents, []byte(title))
	contents = descriptionTagPattern.ReplaceAll(contents, []byte(description))
	if meta.SocialTitle == "" {
		meta.SocialTitle = meta.Title
	}
	if meta.SocialDescription == "" {
		meta.SocialDescription = meta.Description
	}
	jsonLD, _ := json.Marshal(meta.JSONLD)
	extra := strings.Join([]string{
		`<meta name="robots" content="` + html.EscapeString(meta.Robots) + `">`,
		`<link rel="canonical" href="` + html.EscapeString(meta.Canonical) + `">`,
		`<meta property="og:site_name" content="` + html.EscapeString(s.store.Settings().SiteTitle) + `">`,
		`<meta property="og:title" content="` + html.EscapeString(meta.SocialTitle) + `">`,
		`<meta property="og:description" content="` + html.EscapeString(meta.SocialDescription) + `">`,
		`<meta property="og:type" content="` + html.EscapeString(meta.Type) + `">`,
		`<meta property="og:url" content="` + html.EscapeString(meta.Canonical) + `">`,
		`<meta property="og:image" content="` + html.EscapeString(meta.Image) + `">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<meta name="twitter:title" content="` + html.EscapeString(meta.SocialTitle) + `">`,
		`<meta name="twitter:description" content="` + html.EscapeString(meta.SocialDescription) + `">`,
		`<meta name="twitter:image" content="` + html.EscapeString(meta.Image) + `">`,
		`<link rel="alternate" type="application/rss+xml" title="` + html.EscapeString(s.store.Settings().SiteTitle) + ` feed" href="/feed.xml">`,
		`<link rel="manifest" href="/site.webmanifest">`,
		`<script type="application/ld+json">` + string(jsonLD) + `</script>`,
	}, "\n  ")
	return []byte(strings.Replace(string(contents), "</head>", "  "+extra+"\n</head>", 1))
}

func (s *Server) robotsTXT(w http.ResponseWriter, _ *http.Request) {
	settings := s.store.Settings()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if settings.SearchVisibility == store.SearchVisibilityHidden {
		_, _ = fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
		return
	}
	var out strings.Builder
	out.WriteString("User-agent: *\n")
	out.WriteString("Disallow: /account/\nDisallow: /api/\nDisallow: /uploads/assets/\nDisallow: /uploads/audio/\n")
	out.WriteString("Sitemap: " + s.absoluteSiteURL("/sitemap.xml") + "\n")
	if strings.TrimSpace(settings.RobotsExtra) != "" {
		out.WriteString("\n")
		out.WriteString(strings.TrimSpace(settings.RobotsExtra))
		out.WriteString("\n")
	}
	_, _ = fmt.Fprint(w, out.String())
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}
type sitemapSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (s *Server) sitemapXML(w http.ResponseWriter, _ *http.Request) {
	settings := s.store.Settings()
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	set := sitemapSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	if settings.SearchVisibility != store.SearchVisibilityHidden {
		for _, path := range []string{"/", "/projects", "/articles", "/exhibitions"} {
			set.URLs = append(set.URLs, sitemapURL{Loc: s.absoluteSiteURL(path)})
		}
		if store.NormalizeAboutVisibility(s.store.About().Visibility) == store.VisibilityPublic {
			set.URLs = append(set.URLs, sitemapURL{Loc: s.absoluteSiteURL("/about")})
		}
		for _, raw := range s.store.Projects(false) {
			project := raw.PublishedCopy()
			if project.Discovery.Indexing == store.DiscoveryIndexDeny || strings.TrimSpace(project.PasswordHash) != "" {
				continue
			}
			public := project.Public()
			set.URLs = append(set.URLs, sitemapURL{Loc: s.absoluteSiteURL(public.LinkURL), LastMod: project.UpdatedAt.Format("2006-01-02")})
		}
		for _, exhibition := range s.store.Exhibitions(false) {
			set.URLs = append(set.URLs, sitemapURL{Loc: s.absoluteSiteURL(exhibition.LinkURL), LastMod: exhibition.UpdatedAt.Format("2006-01-02")})
		}
	}
	encoded, _ := xml.MarshalIndent(set, "", "  ")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(encoded)
}

type rss struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}
type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}
type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	Description string `xml:"description,omitempty"`
	PubDate     string `xml:"pubDate,omitempty"`
}

func (s *Server) feedXML(w http.ResponseWriter, _ *http.Request) {
	settings := s.store.Settings()
	if settings.FeedMode == store.FeedModeDisabled {
		http.Error(w, "feed disabled", http.StatusNotFound)
		return
	}
	items := make([]store.Project, 0)
	for _, raw := range s.store.Projects(false) {
		project := raw.PublishedCopy()
		if project.Discovery.Indexing == store.DiscoveryIndexDeny || strings.TrimSpace(project.PasswordHash) != "" {
			continue
		}
		items = append(items, project)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	if len(items) > 50 {
		items = items[:50]
	}
	feed := rss{Version: "2.0", Channel: rssChannel{Title: settings.SiteTitle, Link: s.siteBaseURL() + "/", Description: s.defaultDescription(settings)}}
	for _, project := range items {
		link := s.absoluteSiteURL(project.Public().LinkURL)
		feed.Channel.Items = append(feed.Channel.Items, rssItem{Title: project.Title, Link: link, GUID: link, Description: plainDiscoveryText(project.Description, 500), PubDate: project.UpdatedAt.Format(time.RFC1123Z)})
	}
	encoded, _ := xml.MarshalIndent(feed, "", "  ")
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(encoded)
}

func (s *Server) webManifest(w http.ResponseWriter, _ *http.Request) {
	settings := s.store.Settings()
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name": settings.SiteTitle, "short_name": settings.SiteTitle, "start_url": "/", "display": "standalone",
		"icons": []map[string]string{{"src": "/favicon.ico", "sizes": "any", "type": "image/x-icon"}},
	})
}

func (s *Server) discoveryDiagnostics(w http.ResponseWriter, _ *http.Request, _ store.User) {
	settings := s.store.Settings()
	projects := s.store.Projects(true)
	result := map[string]any{
		"search_visibility": settings.SearchVisibility,
		"feed_mode":         settings.FeedMode,
		"robots_url":        "/robots.txt", "sitemap_url": "/sitemap.xml", "feed_url": "/feed.xml", "manifest_url": "/site.webmanifest",
		"public_resources": 0, "noindex_overrides": 0, "missing_descriptions": 0, "missing_thumbnails": 0, "missing_alt_text": 0,
	}
	for _, raw := range projects {
		project := raw.PublishedCopy()
		if project.Publication.Lifecycle != store.LifecyclePublished || project.Publication.Visibility != store.VisibilityPublic {
			continue
		}
		result["public_resources"] = result["public_resources"].(int) + 1
		if project.Discovery.Indexing == store.DiscoveryIndexDeny {
			result["noindex_overrides"] = result["noindex_overrides"].(int) + 1
		}
		if strings.TrimSpace(project.Discovery.Description) == "" && strings.TrimSpace(project.Description) == "" {
			result["missing_descriptions"] = result["missing_descriptions"].(int) + 1
		}
		if strings.TrimSpace(project.ThumbnailPath) == "" && len(project.Images) == 0 {
			result["missing_thumbnails"] = result["missing_thumbnails"].(int) + 1
		}
		for _, image := range project.Images {
			if strings.TrimSpace(image.AltText) == "" {
				result["missing_alt_text"] = result["missing_alt_text"].(int) + 1
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}
