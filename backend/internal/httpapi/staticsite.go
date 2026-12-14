package httpapi

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/markdown"
	"neworigami/internal/media"
	"neworigami/internal/store"
)

// The static-site export is a ZIP of plain HTML pages: the site exactly as
// an anonymous visitor sees it, built from the same Witness views, so the
// membrane holds. Drafts, private nodes and anything behind a password stay
// out; images are renditions only; files and audio only where the Witness
// may have them. No JavaScript: the pages open from a folder, any web
// server, or file://.

// StaticReport summarises an export.
type StaticReport struct {
	GeneratedAt time.Time         `json:"generated_at"`
	Site        string            `json:"site"`
	Pages       []string          `json:"pages"`
	Locked      []string          `json:"locked"`
	Pending     int               `json:"images_not_ready"`
	Files       map[string]string `json:"files"` // path -> SHA-256
}

type staticSite struct {
	s       *Server
	v       viewer
	zw      *zip.Writer
	report  StaticReport
	routes  map[string]string // site route -> page path
	media   map[string]string // /m/… URL -> file path in the ZIP ("" when unavailable)
	site    siteSettings
	written map[string]bool
	groups  map[string]bool // index sections that have entries
}

// WriteStaticSite writes the export to w.
func (s *Server) WriteStaticSite(w io.Writer) (StaticReport, error) {
	anon := &http.Request{Header: http.Header{}}
	x := &staticSite{s: s, v: viewer{r: anon}, zw: zip.NewWriter(w), routes: map[string]string{},
		media: map[string]string{}, site: s.siteSettings(), written: map[string]bool{}, groups: map[string]bool{}}
	x.report = StaticReport{GeneratedAt: s.store.Now(), Site: x.site.Title, Pages: []string{}, Locked: []string{}, Files: map[string]string{}}
	if err := x.build(); err != nil {
		x.zw.Close()
		return x.report, err
	}
	raw, _ := json.MarshalIndent(x.report, "", "  ")
	if err := x.put("manifest.json", raw); err != nil {
		return x.report, err
	}
	return x.report, x.zw.Close()
}

// put writes one ZIP entry and records its checksum.
func (x *staticSite) put(name string, data []byte) error {
	if x.written[name] {
		return nil
	}
	x.written[name] = true
	f, err := x.zw.Create(name)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if name != "manifest.json" {
		sum := sha256.Sum256(data)
		x.report.Files[name] = hex.EncodeToString(sum[:])
	}
	return nil
}

// pagePath turns a site route into a file path: /projects/x -> projects/x.html.
func pagePath(route string) string {
	return strings.TrimPrefix(route, "/") + ".html"
}

type pageInfo struct {
	node store.Node
	path string
}

func (x *staticSite) build() error {
	all, err := x.s.store.ListPublished("")
	if err != nil {
		return err
	}
	var pages []pageInfo
	var listed []store.Node
	for _, p := range all {
		n := p.Node
		if n.Kind == "photograph" {
			continue
		}
		switch x.s.access(n, x.v) {
		case open:
			route := routeFor(n)
			x.routes[route] = pagePath(route)
			pages = append(pages, pageInfo{n, pagePath(route)})
			if x.s.listed(n) {
				listed = append(listed, n)
			}
		case locked:
			x.report.Locked = append(x.report.Locked, n.Key)
			if x.s.listed(n) {
				listed = append(listed, n)
			}
		}
	}
	for _, n := range listed {
		x.groups[indexGroup(n.Kind)] = true
	}
	about := x.s.aboutSettings()
	if about.Visibility == "public" {
		x.routes["/about"] = "about.html"
	}
	if err := x.put("style.css", []byte(staticCSS)); err != nil {
		return err
	}
	for _, p := range pages {
		w, err := x.s.node(p.node, x.v)
		if err != nil {
			return fmt.Errorf("%s: %w", p.node.Key, err)
		}
		if err := x.put(p.path, []byte(x.nodePage(w, p.path))); err != nil {
			return err
		}
		x.report.Pages = append(x.report.Pages, p.path)
	}
	if about.Visibility == "public" {
		if err := x.put("about.html", []byte(x.aboutPage(about.aboutPage))); err != nil {
			return err
		}
		x.report.Pages = append(x.report.Pages, "about.html")
	}
	if err := x.put("index.html", []byte(x.indexPage(listed))); err != nil {
		return err
	}
	x.report.Pages = append(x.report.Pages, "index.html")
	sort.Strings(x.report.Pages)
	return nil
}

// --- links and media -----------------------------------------------------------

// rel makes target (a path in the ZIP) relative to the page at from.
func rel(from, target string) string {
	depth := strings.Count(from, "/")
	return strings.Repeat("../", depth) + target
}

// link maps a site URL to a relative link from the page at from: pages,
// deep links to images, and media. Anything that isn't in the export goes
// to the index.
func (x *staticSite) link(from, u string) string {
	if strings.HasPrefix(u, "/m/") {
		if p := x.mediaFile(u); p != "" {
			return rel(from, p)
		}
		return "#"
	}
	route, query, _ := strings.Cut(u, "?")
	route, frag, _ := strings.Cut(route, "#")
	if route == "/" || route == "" {
		return rel(from, "index.html")
	}
	p, ok := x.routes[strings.TrimRight(route, "/")]
	if !ok {
		return rel(from, "index.html")
	}
	out := rel(from, p)
	if strings.HasPrefix(query, "image=") {
		out += "#image-" + strings.TrimPrefix(query, "image=")
	} else if frag != "" {
		out += "#" + frag
	}
	return out
}

// mediaFile copies the bytes behind a /m/<sha>/<name> URL into the export
// once and returns their path, or "" when they can't be had. Image originals
// never leave; only renditions do.
func (x *staticSite) mediaFile(u string) string {
	if p, seen := x.media[u]; seen {
		return p
	}
	x.media[u] = ""
	parts := strings.Split(strings.TrimPrefix(u, "/m/"), "/")
	if len(parts) != 2 || len(parts[0]) != 64 {
		return ""
	}
	sha, name := parts[0], parts[1]
	m, err := x.s.store.GetMaterial(sha)
	if err != nil {
		return ""
	}
	var src, ext string
	if name == "original" {
		if strings.HasPrefix(m.MIME, "image/") {
			return ""
		}
		f, err := x.s.lib.Open(sha)
		if err != nil {
			return ""
		}
		src = f.Name()
		f.Close()
		ext = media.ExtFor(m.MIME)
	} else {
		r, err := x.s.store.GetRendition(sha, name)
		if err != nil || r.Status != "ready" {
			return ""
		}
		src, ext = x.s.lib.RenditionPath(sha, name, r.Ext), r.Ext
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return ""
	}
	target := "media/" + sha[:16] + "-" + name + "." + strings.TrimPrefix(ext, ".")
	if err := x.put(target, data); err != nil {
		return ""
	}
	x.media[u] = target
	return target
}

// --- pages -------------------------------------------------------------------------

func esc(s string) string { return html.EscapeString(s) }

func (x *staticSite) frame(from, title, body string) string {
	var b strings.Builder
	pageTitle := x.site.Title
	if title != "" {
		pageTitle = title + " — " + x.site.Title
	}
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	fmt.Fprintf(&b, `<title>%s</title><link rel="stylesheet" href="%s">`, esc(pageTitle), rel(from, "style.css"))
	if x.site.SearchVisibility == "noindex" {
		b.WriteString(`<meta name="robots" content="noindex">`)
	}
	if x.site.Description != "" {
		fmt.Fprintf(&b, `<meta name="description" content="%s">`, esc(x.site.Description))
	}
	fmt.Fprintf(&b, `</head><body><header class="site"><a class="site-title" href="%s">%s</a><nav>`, rel(from, "index.html"), esc(x.site.Title))
	for _, g := range []string{"projects", "articles", "exhibitions"} {
		if x.groups[g] {
			fmt.Fprintf(&b, `<a href="%s#%s">%s</a>`, rel(from, "index.html"), g, g)
		}
	}
	if _, ok := x.routes["/about"]; ok {
		fmt.Fprintf(&b, `<a href="%s">about</a>`, rel(from, "about.html"))
	}
	b.WriteString(`</nav></header><main>`)
	b.WriteString(body)
	fmt.Fprintf(&b, `</main><footer>%s · exported %s`, esc(x.site.Title), x.report.GeneratedAt.Format("2 January 2006"))
	if x.s.cfg.BaseURL != "" {
		fmt.Fprintf(&b, ` from <a href="%s">%s</a>`, esc(x.s.cfg.BaseURL), esc(strings.TrimPrefix(strings.TrimPrefix(x.s.cfg.BaseURL, "https://"), "http://")))
	}
	b.WriteString(`</footer></body></html>`)
	return b.String()
}

func (x *staticSite) md(from, text string, images []WImage, refs map[string]WLink) string {
	opts := markdown.Options{Images: map[string]markdown.Image{}, References: map[string]markdown.Reference{},
		URL: func(u string) string { return x.link(from, u) }}
	for _, img := range images {
		src := x.link(from, img.URL)
		if src == "#" {
			continue
		}
		opts.Images[img.ID] = markdown.Image{Src: src, SrcSet: x.srcset(from, img), Alt: img.Alt, Caption: img.Caption,
			Layout: img.Layout, FocalX: img.FocalX, FocalY: img.FocalY}
	}
	for key, r := range refs {
		opts.References[key] = markdown.Reference{URL: r.URL, Title: r.Title, Hidden: r.Hidden || x.link(from, r.URL) == rel(from, "index.html")}
	}
	return markdown.Render(text, opts)
}

func (x *staticSite) srcset(from string, img WImage) string {
	var parts []string
	for _, src := range img.Sources {
		if p := x.link(from, src.URL); p != "#" {
			parts = append(parts, p+" "+strconv.Itoa(src.Width)+"w")
		}
	}
	return strings.Join(parts, ", ")
}

func (x *staticSite) figure(from string, img WImage) string {
	src := x.link(from, img.URL)
	if img.Pending || src == "#" {
		x.report.Pending++
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<figure id="image-%s"><img src="%s"`, esc(img.ID), esc(src))
	if set := x.srcset(from, img); set != "" {
		fmt.Fprintf(&b, ` srcset="%s" sizes="(max-width: 1100px) 100vw, 1100px"`, esc(set))
	}
	if img.Width > 0 && img.Height > 0 {
		fmt.Fprintf(&b, ` width="%d" height="%d"`, img.Width, img.Height)
	}
	alt := img.Alt
	if alt == "" {
		alt = img.Title
	}
	fmt.Fprintf(&b, ` alt="%s" loading="lazy" style="object-position:%g%% %g%%">`, esc(alt), img.FocalX, img.FocalY)
	var cap []string
	if !img.HideInfo {
		if img.Title != "" {
			cap = append(cap, "<strong>"+esc(img.Title)+"</strong>")
		}
		if img.Date != "" {
			cap = append(cap, esc(img.Date))
		}
	}
	if len(cap) > 0 || img.Caption != "" {
		b.WriteString("<figcaption>" + strings.Join(cap, " · "))
		if img.Caption != "" {
			if len(cap) > 0 {
				b.WriteString("<br>")
			}
			b.WriteString(markdown.Render(img.Caption, markdown.Options{URL: func(u string) string { return x.link(from, u) }}))
		}
		b.WriteString("</figcaption>")
	}
	b.WriteString("</figure>")
	return b.String()
}

// card is a summary in a list or a sequence.
func (x *staticSite) card(from string, sum WSummary, caption string) string {
	if sum.Hidden {
		return `<div class="card card--placeholder" aria-label="not shown">◌</div>`
	}
	var b strings.Builder
	href, linked := x.routes[sum.URL]
	b.WriteString(`<div class="card">`)
	if linked {
		fmt.Fprintf(&b, `<a href="%s">`, esc(rel(from, href)))
	}
	if sum.Cover != nil && !sum.Locked {
		if src := x.link(from, sum.Cover.URL); src != "#" {
			fmt.Fprintf(&b, `<img src="%s" alt="" loading="lazy">`, esc(src))
		}
	}
	fmt.Fprintf(&b, `<span class="card-title">%s</span>`, esc(sum.Title))
	if linked {
		b.WriteString(`</a>`)
	}
	var meta []string
	if sum.Date != "" {
		meta = append(meta, esc(sum.Date))
	}
	if sum.Locked {
		meta = append(meta, "password protected; not in this export")
	}
	if len(meta) > 0 {
		b.WriteString(`<span class="card-meta">` + strings.Join(meta, " · ") + `</span>`)
	}
	if sum.Summary != "" {
		b.WriteString(`<p>` + esc(sum.Summary) + `</p>`)
	}
	if caption != "" {
		b.WriteString(`<p class="card-caption">` + esc(caption) + `</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func indexGroup(kind string) string {
	switch kind {
	case "article":
		return "articles"
	case "exhibition":
		return "exhibitions"
	}
	return "projects"
}

func kindLabel(kind, form string) string {
	switch {
	case kind == "project" && form != "":
		return form + " project"
	case form != "" && kind != "exhibition" && kind != "article":
		return form + " " + kind
	}
	return kind
}

func (x *staticSite) nodePage(w WNode, from string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<article class="node node--%s">`, esc(w.Kind))
	fmt.Fprintf(&b, `<header><p class="kind">%s</p><h1>%s</h1>`, esc(kindLabel(w.Kind, w.Form)), esc(w.Title))
	if w.Date != "" {
		fmt.Fprintf(&b, `<p class="date">%s</p>`, esc(w.Date))
	}
	if w.Summary != "" {
		fmt.Fprintf(&b, `<p class="summary">%s</p>`, esc(w.Summary))
	}
	b.WriteString(`</header>`)
	if w.Body != "" {
		b.WriteString(`<div class="body">` + x.md(from, w.Body, w.Images, w.References) + `</div>`)
	}
	// Articles place their images in the text; everything else shows its
	// contents in order.
	if w.Kind != "article" {
		var seq strings.Builder
		shown := map[int]bool{}
		for _, step := range w.Sequence {
			switch {
			case step.Image != nil && *step.Image < len(w.Images):
				shown[*step.Image] = true
				seq.WriteString(x.figure(from, w.Images[*step.Image]))
			case step.Item != nil && *step.Item < len(w.Items):
				it := w.Items[*step.Item]
				seq.WriteString(x.card(from, it.Node, it.Caption))
			}
		}
		for i, img := range w.Images { // subject images of artifacts have no step
			if !shown[i] {
				seq.WriteString(x.figure(from, img))
			}
		}
		if seq.Len() > 0 {
			b.WriteString(`<section class="sequence">` + seq.String() + `</section>`)
		}
	}
	if len(w.Assets) > 0 {
		b.WriteString(`<section class="assets"><h2>files</h2>`)
		for _, a := range w.Assets {
			b.WriteString(x.asset(from, a))
		}
		b.WriteString(`</section>`)
	}
	var related []string
	for _, r := range w.Relations {
		label := r.Label
		if label == "" {
			label = r.Kind
		}
		related = append(related, `<li><span class="relation">`+esc(label)+`</span> `+x.inlineLink(from, r.Node)+`</li>`)
	}
	if len(related) > 0 {
		b.WriteString(`<section class="relations"><h2>related</h2><ul>` + strings.Join(related, "") + `</ul></section>`)
	}
	var back []string
	for _, s := range w.Backlinks {
		back = append(back, `<li>`+x.inlineLink(from, s)+`</li>`)
	}
	if len(back) > 0 {
		b.WriteString(`<section class="backlinks"><h2>referenced by</h2><ul>` + strings.Join(back, "") + `</ul></section>`)
	}
	b.WriteString(`</article>`)
	return x.frame(from, w.Title, b.String())
}

func (x *staticSite) inlineLink(from string, s WSummary) string {
	if s.Hidden {
		return `<span class="placeholder">◌</span>`
	}
	if p, ok := x.routes[s.URL]; ok {
		return `<a href="` + esc(rel(from, p)) + `">` + esc(s.Title) + `</a>`
	}
	return esc(s.Title)
}

func (x *staticSite) asset(from string, a WAsset) string {
	var b strings.Builder
	title := a.Title
	if title == "" {
		title = a.Name
	}
	fmt.Fprintf(&b, `<div class="asset"><h3>%s</h3>`, esc(title))
	if a.Caption != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, esc(a.Caption))
	}
	original := x.link(from, a.URL)
	if a.Display == "audio" {
		play := original
		if a.PlaybackURL != "" {
			if p := x.link(from, a.PlaybackURL); p != "#" {
				play = p
			}
		}
		if play != "#" {
			fmt.Fprintf(&b, `<audio controls preload="metadata" src="%s"></audio>`, esc(play))
		}
	}
	if original != "#" {
		name := a.Name
		if name == "" {
			name = title + "." + a.Format
		}
		fmt.Fprintf(&b, `<p><a href="%s" download="%s">%s</a> <span class="size">%s · %s</span></p>`,
			esc(original), esc(name), esc(name), esc(strings.ToUpper(a.Format)), humanSize(a.Size))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}

func (x *staticSite) indexPage(listed []store.Node) string {
	from := "index.html"
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="intro"><h1>%s</h1>`, esc(x.site.Title))
	if x.site.Description != "" {
		fmt.Fprintf(&b, `<p class="summary">%s</p>`, esc(x.site.Description))
	}
	if x.site.Intro != "" {
		b.WriteString(x.md(from, x.site.Intro, nil, x.s.references(x.site.Intro, x.v, false)))
	}
	b.WriteString(`</section>`)
	var featured []string
	for _, key := range x.site.Featured {
		if n, err := x.s.store.ResolveNode(key); err == nil && x.s.listed(n) {
			featured = append(featured, x.card(from, x.s.summary(n, x.v), ""))
		}
	}
	if len(featured) > 0 {
		b.WriteString(`<section id="featured"><h2>featured</h2><div class="cards">` + strings.Join(featured, "") + `</div></section>`)
	}
	groups := []struct {
		id, title string
		kinds     []string
	}{
		{"projects", "projects", []string{"project", "artifact", "application"}},
		{"articles", "articles", []string{"article"}},
		{"exhibitions", "exhibitions", []string{"exhibition"}},
	}
	for _, g := range groups {
		var cards []string
		for _, n := range listed {
			for _, k := range g.kinds {
				if n.Kind == k {
					cards = append(cards, x.card(from, x.s.summary(n, x.v), ""))
				}
			}
		}
		if len(cards) > 0 {
			fmt.Fprintf(&b, `<section id="%s"><h2>%s</h2><div class="cards">%s</div></section>`, g.id, g.title, strings.Join(cards, ""))
		}
	}
	return x.frame(from, "", b.String())
}

func (x *staticSite) aboutPage(a aboutPage) string {
	from := "about.html"
	var b strings.Builder
	b.WriteString(`<article class="node node--about"><header><h1>about</h1></header>`)
	var images []WImage
	if a.Image != "" {
		if n, err := x.s.store.ResolveNode(a.Image); err == nil {
			if img, ok := x.s.photographImage(n, store.ItemContext{}, false); ok {
				images = append(images, img)
				b.WriteString(x.figure(from, img))
			}
		}
	}
	b.WriteString(`<div class="body">` + x.md(from, a.Text, images, x.s.references(a.Text, x.v, false)) + `</div>`)
	if len(a.Links) > 0 {
		b.WriteString(`<ul class="contact">`)
		for _, l := range a.Links {
			href := l.URL
			if !strings.HasPrefix(href, "https://") && !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "mailto:") {
				continue
			}
			fmt.Fprintf(&b, `<li><a href="%s" rel="noopener">%s</a></li>`, esc(href), esc(l.Label))
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</article>`)
	return x.frame(from, "about", b.String())
}

// staticExport streams the static site to the owner.
func (s *Server) staticExport(w http.ResponseWriter, r *http.Request) {
	if !s.isOwner(r) {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	name := fmt.Sprintf("%s-site-%s.zip", staticName(s.siteSettings().Title), s.store.Now().Format("20060102"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	rep, err := s.WriteStaticSite(w)
	if err != nil {
		s.log.Error("static export", "error", err)
		return
	}
	s.store.Audit("archive.static-export", name, fmt.Sprintf("%d pages", len(rep.Pages)), s.clientIP(r))
}

func staticName(title string) string {
	n := store.Slugify(title)
	if n == "" {
		return "flowerpress"
	}
	return path.Base(n)
}

const staticCSS = `:root{color-scheme:light dark;--ink:#161616;--paper:#fbfaf7;--muted:#6b6b6b;--rule:#ddd8cf}
@media (prefers-color-scheme:dark){:root{--ink:#ecebe7;--paper:#141414;--muted:#9a9a9a;--rule:#2d2d2d}}
*{box-sizing:border-box}html{background:var(--paper);color:var(--ink)}
body{margin:0 auto;max-width:1100px;padding:24px 20px 64px;font:17px/1.6 Georgia,"Iowan Old Style",serif}
a{color:inherit;text-underline-offset:3px}
header.site{display:flex;flex-wrap:wrap;gap:12px 24px;align-items:baseline;justify-content:space-between;border-bottom:1px solid var(--rule);padding-bottom:12px;margin-bottom:32px;font-family:ui-monospace,Menlo,monospace;font-size:14px}
header.site nav{display:flex;gap:16px}.site-title{font-weight:700;text-decoration:none}
h1{font-size:2.2rem;line-height:1.15;margin:.2em 0}h2{font-size:1.1rem;font-family:ui-monospace,Menlo,monospace;font-weight:400;text-transform:lowercase;border-top:1px solid var(--rule);padding-top:12px;margin-top:48px}
.kind,.date,.card-meta,.size,footer,.relation{font-family:ui-monospace,Menlo,monospace;font-size:13px;color:var(--muted)}
.summary{font-size:1.15rem;color:var(--muted)}
.body{max-width:720px}.body img{max-width:100%;height:auto}
figure{margin:32px 0}figure img{display:block;max-width:100%;height:auto;margin:0 auto}
figcaption{font-size:14px;color:var(--muted);margin-top:8px;max-width:720px}figcaption p{margin:.2em 0}
.sequence figure img{max-height:88vh;width:auto}
.article-inline-image--left{float:left;max-width:45%;margin:8px 24px 16px 0}.article-inline-image--right{float:right;max-width:45%;margin:8px 0 16px 24px}
.article-inline-spread-stage{display:flex;gap:12px}.article-inline-spread-stage figure{flex:1;margin:0}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:24px}
.card a{text-decoration:none}.card img{display:block;width:100%;aspect-ratio:4/3;object-fit:cover;margin-bottom:8px}
.card-title{display:block;font-weight:700}.card p{margin:.3em 0;font-size:15px}
.card--placeholder,.placeholder{color:var(--muted);font-size:1.5rem}
.sequence .card{margin:32px 0;max-width:420px}
.asset{border-top:1px solid var(--rule);padding:12px 0}.asset h3{margin:0 0 6px;font-size:1rem}audio{width:100%;max-width:520px}
blockquote{margin:1em 0;padding-left:1em;border-left:3px solid var(--rule);color:var(--muted)}
pre{overflow:auto;padding:12px;border:1px solid var(--rule)}code{font-size:.9em}
table{border-collapse:collapse}td,th{border:1px solid var(--rule);padding:4px 8px}
.heading-anchor{margin-left:.3em;text-decoration:none;color:var(--muted);font-size:.7em}
.markdown-align--center{text-align:center}.markdown-align--right{text-align:right}
footer{border-top:1px solid var(--rule);margin-top:64px;padding-top:12px}
`
