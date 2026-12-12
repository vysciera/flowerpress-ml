package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/media"
	"neworigami/internal/store"
)

// Witness views. These are what crosses the membrane: shaped for the
// frontend's presentation, carrying nothing the owner hasn't published.

// WImage is an image as the Witness sees it: renditions only, never the original.
type WImage struct {
	ID          string            `json:"id"`
	Title       string            `json:"title,omitempty"`
	Date        string            `json:"date,omitempty"`
	Caption     string            `json:"caption,omitempty"`
	Alt         string            `json:"alt,omitempty"`
	FocalX      float64           `json:"focal_x"`
	FocalY      float64           `json:"focal_y"`
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	URL         string            `json:"url"`
	FullURL     string            `json:"full_url,omitempty"`
	SrcSet      string            `json:"srcset,omitempty"`
	Sources     []WSource         `json:"sources,omitempty"`
	Animated    bool              `json:"animated,omitempty"`
	PosterURL   string            `json:"poster_url,omitempty"`
	EXIF        map[string]string `json:"exif,omitempty"`
	Pending     bool              `json:"pending,omitempty"`
	Joined      bool              `json:"joined,omitempty"`
	Note        string            `json:"note,omitempty"`
	Width_      string            `json:"display_width,omitempty"`
	Layout      string            `json:"layout,omitempty"`
	HideInfo    bool              `json:"hide_info,omitempty"`
	DeepLink    string            `json:"deep_link,omitempty"`
	Description string            `json:"description,omitempty"`
}

// WSource is one sized rendition.
type WSource struct {
	Width  int    `json:"width"`
	Height int    `json:"height,omitempty"`
	URL    string `json:"url"`
}

// WAsset is a file or audio item.
type WAsset struct {
	ID          string `json:"id"`
	Role        string `json:"role"`
	Title       string `json:"title,omitempty"`
	Caption     string `json:"caption,omitempty"`
	Date        string `json:"date,omitempty"`
	MIME        string `json:"mime"`
	Format      string `json:"format"`
	Size        int64  `json:"size"`
	DurationMS  int64  `json:"duration_ms,omitempty"`
	Pages       int    `json:"pages,omitempty"`
	URL         string `json:"url"`
	PlaybackURL string `json:"playback_url,omitempty"`
	Display     string `json:"display"` // audio, pdf, text, download
	Name        string `json:"name,omitempty"`
}

// WSummary is a node as a card or a link target.
type WSummary struct {
	Hidden  bool    `json:"hidden,omitempty"` // a placeholder: something is there
	Key     string  `json:"key,omitempty"`
	Kind    string  `json:"kind,omitempty"`
	Form    string  `json:"form,omitempty"`
	Title   string  `json:"title,omitempty"`
	Summary string  `json:"summary,omitempty"`
	Date    string  `json:"date,omitempty"`
	URL     string  `json:"url,omitempty"`
	Cover   *WImage `json:"cover,omitempty"`
	Locked  bool    `json:"locked,omitempty"`
}

// WItem is one contained, non-photograph item (exhibitions, documents).
type WItem struct {
	Node    WSummary `json:"node"`
	Caption string   `json:"caption,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// WStep places one contents entry: images[Index] or items[Index].
type WStep struct {
	Image *int `json:"image,omitempty"`
	Item  *int `json:"item,omitempty"`
}

// WRelation is a graph edge seen from the node being viewed.
type WRelation struct {
	Kind      string   `json:"kind"`
	Label     string   `json:"label,omitempty"`
	Direction string   `json:"direction"` // out, in or both
	Node      WSummary `json:"node"`
}

// WNode is a full node page.
type WNode struct {
	WSummary
	Body         string           `json:"body,omitempty"`
	PasswordHint string           `json:"password_hint,omitempty"`
	Attributes   map[string]any   `json:"attributes,omitempty"`
	Images       []WImage         `json:"images,omitempty"`
	Items        []WItem          `json:"items,omitempty"`
	Sequence     []WStep          `json:"sequence,omitempty"` // contents order across images and items
	Assets       []WAsset         `json:"assets,omitempty"`
	Relations    []WRelation      `json:"relations,omitempty"`
	Backlinks    []WSummary       `json:"backlinks,omitempty"`
	References   map[string]WLink `json:"references,omitempty"`
	Discovery    *store.Discovery `json:"discovery,omitempty"`
	PublishedAt  *time.Time       `json:"published_at,omitempty"`
	UpdatedAt    time.Time        `json:"updated_at"`
	Review       bool             `json:"review,omitempty"`
}

// WLink resolves a [[kind:key]] reference in the text for the renderer.
type WLink struct {
	URL    string  `json:"url,omitempty"`
	Title  string  `json:"title,omitempty"`
	Hidden bool    `json:"hidden,omitempty"`
	Image  *WImage `json:"image,omitempty"`
}

func (s *Server) renditionURL(sha, name string) string { return "/m/" + sha + "/" + name }

// image projects a material (plus the photograph or link context giving it
// meaning) into a WImage.
func (s *Server) image(id string, m store.Material, title, date, caption, alt string, ctx store.ItemContext, showEXIF bool) WImage {
	img := WImage{ID: id, Title: title, Date: date, Caption: caption, Alt: alt, FocalX: 50, FocalY: 50,
		Width: m.Width, Height: m.Height}
	if ctx.Title != "" {
		img.Title = ctx.Title
	}
	if ctx.Date != "" {
		img.Date = ctx.Date
	}
	if ctx.Caption != "" {
		img.Caption = ctx.Caption
	}
	if ctx.Alt != "" {
		img.Alt = ctx.Alt
	}
	if ctx.FocalX != 0 || ctx.FocalY != 0 {
		img.FocalX, img.FocalY = ctx.FocalX, ctx.FocalY
	}
	img.Note, img.Width_, img.Layout, img.HideInfo = ctx.Note, ctx.Width, ctx.Layout, ctx.HideInfo
	img.Animated = m.Frames > 1
	ready := map[string]store.Rendition{}
	for _, r := range m.Renditions {
		if r.Status == "ready" {
			ready[r.Name] = r
		}
	}
	var srcset []string
	for _, w := range media.Widths {
		name := "w" + strconv.Itoa(w)
		if r, ok := ready[name]; ok {
			url := s.renditionURL(m.SHA, name)
			img.Sources = append(img.Sources, WSource{Width: r.Width, Height: r.Height, URL: url})
			srcset = append(srcset, url+" "+strconv.Itoa(r.Width)+"w")
		}
	}
	img.SrcSet = strings.Join(srcset, ", ")
	if _, ok := ready["full"]; ok {
		img.FullURL = s.renditionURL(m.SHA, "full")
	}
	switch {
	case ready["w1280"].Name != "":
		img.URL = s.renditionURL(m.SHA, "w1280")
	case len(img.Sources) > 0:
		img.URL = img.Sources[len(img.Sources)-1].URL
	default:
		img.URL = img.FullURL
	}
	if img.URL == "" {
		img.Pending = true
	}
	if _, ok := ready["poster"]; ok {
		img.PosterURL = s.renditionURL(m.SHA, "poster")
	}
	if showEXIF && len(m.EXIF) > 0 {
		img.EXIF = m.EXIF
	}
	return img
}

// photographImage projects a photograph node in a given use.
func (s *Server) photographImage(p store.Node, ctx store.ItemContext, showEXIF bool) (WImage, bool) {
	links, err := s.store.Links(p.ID)
	if err != nil || len(links) == 0 {
		return WImage{}, false
	}
	m, err := s.store.GetMaterial(links[0].SHA)
	if err != nil {
		return WImage{}, false
	}
	return s.image(p.Key, m, p.Title, p.Date, p.Attributes.Caption, p.Attributes.Alt, ctx, showEXIF), true
}

func decodeContext(raw json.RawMessage) store.ItemContext {
	var c store.ItemContext
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &c)
	}
	return c
}

// summary projects a node as a card, applying the membrane. A hidden node
// becomes a placeholder that reveals nothing about it.
func (s *Server) summary(n store.Node, v viewer) WSummary {
	a := s.access(n, v)
	if a == hidden {
		return WSummary{Hidden: true}
	}
	c, err := s.content(n, v)
	if err != nil {
		return WSummary{Hidden: true}
	}
	out := WSummary{Key: n.Key, Kind: n.Kind, Form: c.Form, Title: c.Title, Summary: c.Summary, Date: c.Date,
		URL: routeFor(n), Locked: a == locked}
	if c.Cover != "" {
		if p, err := s.store.GetNode(c.Cover); err == nil {
			if img, ok := s.photographImage(p, store.ItemContext{}, false); ok {
				out.Cover = &img
			}
		}
	}
	if out.Cover == nil && a == open {
		out.Cover = s.firstImage(n, c)
	}
	return out
}

// firstImage is the fallback card image: the first photograph shown, or an
// image artifact's first subject.
func (s *Server) firstImage(n store.Node, c store.Content) *WImage {
	for _, item := range c.Items {
		if p, err := s.store.GetNode(item.Target); err == nil && p.Kind == "photograph" {
			if img, ok := s.photographImage(p, decodeContext(item.Context), false); ok {
				return &img
			}
		}
	}
	for _, l := range c.Links {
		if l.Role == "subject" {
			if m, err := s.store.GetMaterial(l.SHA); err == nil {
				img := s.image(n.Key+"-"+strconv.Itoa(l.Position), m, c.Title, c.Date, "", "", decodeContext(l.Context), false)
				return &img
			}
		}
	}
	return nil
}

func (s *Server) showEXIF() bool { return s.siteSettings().ShowEXIF }

// node projects a full page. Locked nodes carry only the lock screen.
func (s *Server) node(n store.Node, v viewer) (WNode, error) {
	a := s.access(n, v)
	if a == hidden {
		return WNode{}, store.ErrNotFound
	}
	out := WNode{WSummary: s.summary(n, v), UpdatedAt: n.UpdatedAt, PublishedAt: n.PublishedAt, Review: v.reviewNode == n.ID}
	if a == locked {
		out.PasswordHint = n.PasswordHint
		return out, nil
	}
	c, err := s.content(n, v)
	if err != nil {
		return WNode{}, err
	}
	out.Body = c.Body
	out.Attributes = publicAttributes(n.Kind, c.Form, c.Attributes)
	out.Discovery = c.Attributes.Discovery
	exif := s.showEXIF()
	for i, item := range c.Items {
		target, err := s.store.GetNode(item.Target)
		if err != nil {
			continue
		}
		ctx := decodeContext(item.Context)
		if item.Visibility == "private" {
			if target.Kind != "photograph" {
				out.Items = append(out.Items, WItem{Node: WSummary{Hidden: true}})
				out.Sequence = append(out.Sequence, WStep{Item: ptrInt(len(out.Items) - 1)})
			}
			continue
		}
		if target.Kind == "photograph" {
			img, ok := s.photographImage(target, ctx, exif)
			if !ok {
				continue
			}
			img.Joined = item.Joined
			img.DeepLink = routeFor(n) + "?image=" + target.Key
			if i == 0 {
				img.Joined = false
			}
			out.Images = append(out.Images, img)
			out.Sequence = append(out.Sequence, WStep{Image: ptrInt(len(out.Images) - 1)})
			continue
		}
		out.Items = append(out.Items, WItem{Node: s.summary(target, v), Caption: ctx.Caption, Note: ctx.Note})
		out.Sequence = append(out.Sequence, WStep{Item: ptrInt(len(out.Items) - 1)})
	}
	for _, l := range c.Links {
		m, err := s.store.GetMaterial(l.SHA)
		if err != nil {
			continue
		}
		ctx := decodeContext(l.Context)
		id := l.Role + "-" + strconv.Itoa(l.Position)
		if l.Role == "subject" {
			img := s.image(id, m, c.Title, c.Date, "", "", ctx, exif && !c.Attributes.HideImageInfo)
			img.DeepLink = routeFor(n) + "?image=" + id
			out.Images = append(out.Images, img)
			continue
		}
		out.Assets = append(out.Assets, s.asset(id, l.Role, m, ctx))
	}
	out.References = s.references(c.Body, v, exif)
	if out.Relations, err = s.relations(n, v); err != nil {
		return WNode{}, err
	}
	if !c.Attributes.HideBacklinks {
		if out.Backlinks, err = s.backlinks(n, v); err != nil {
			return WNode{}, err
		}
	}
	return out, nil
}

func ptrInt(n int) *int { return &n }

func (s *Server) asset(id, role string, m store.Material, ctx store.ItemContext) WAsset {
	a := WAsset{ID: id, Role: role, Title: ctx.Title, Caption: ctx.Caption, Date: ctx.Date, MIME: m.MIME,
		Format: media.ExtFor(m.MIME), Size: m.Size, DurationMS: m.DurationMS, Pages: m.Pages, Name: m.OriginalName,
		URL: s.renditionURL(m.SHA, "original")}
	if a.Title == "" {
		a.Title = m.Title
	}
	switch {
	case role == "audio" || strings.HasPrefix(m.MIME, "audio/"):
		a.Display = "audio"
		for _, r := range m.Renditions {
			if r.Name == "playback" && r.Status == "ready" {
				a.PlaybackURL = s.renditionURL(m.SHA, "playback")
			}
		}
	case m.MIME == "application/pdf":
		a.Display = "pdf"
	case strings.HasPrefix(m.MIME, "text/plain"):
		a.Display = "text"
	default:
		a.Display = "download"
	}
	return a
}

// publicAttributes is the part of a node's attributes the Witness needs.
func publicAttributes(kind, form string, a store.Attributes) map[string]any {
	out := map[string]any{}
	switch kind {
	case "project":
		if form == "photographic" && a.Views != nil {
			out["views"] = a.Views
			if a.GridColumns > 0 {
				out["grid_columns"] = a.GridColumns
			}
		}
	case "artifact":
		if a.Layout != "" {
			out["layout"] = a.Layout
		}
		out["hide_image_info"] = a.HideImageInfo
	case "exhibition":
		for k, v := range map[string]string{"starts_at": a.StartsAt, "ends_at": a.EndsAt, "venue": a.Venue} {
			if v != "" {
				out[k] = v
			}
		}
	case "application":
		if a.URL != "" {
			out["url"] = a.URL
		}
		if a.Status != nil {
			out["status"] = a.Status
		}
	}
	out["hide_backlinks"] = a.HideBacklinks
	return out
}

// references resolves the [[kind:key]] links in a text for the renderer:
// visible targets get a URL (and photographs an image); hidden ones a
// placeholder.
func (s *Server) references(body string, v viewer, exif bool) map[string]WLink {
	keys := store.ReferencedKeys(body)
	if len(keys) == 0 {
		return nil
	}
	out := map[string]WLink{}
	for _, key := range keys {
		n, err := s.store.ResolveNode(key)
		if err != nil {
			out[key] = WLink{Hidden: true}
			continue
		}
		if n.Kind == "photograph" {
			// A photograph is visible where a visible page shows it — this one.
			if img, ok := s.photographImage(n, store.ItemContext{}, exif); ok {
				out[key] = WLink{Title: n.Title, Image: &img}
			}
			continue
		}
		sum := s.summary(n, v)
		if sum.Hidden {
			out[key] = WLink{Hidden: true}
			continue
		}
		out[key] = WLink{URL: sum.URL, Title: sum.Title}
	}
	return out
}

// relations: authored graph edges touching the node that the Witness may
// see. An edge to a hidden node shows as a placeholder.
func (s *Server) relations(n store.Node, v viewer) ([]WRelation, error) {
	edges, err := s.store.EdgesOf(n.ID)
	if err != nil {
		return nil, err
	}
	var out []WRelation
	for _, e := range edges {
		if e.Kind == "contains" || e.Kind == "references" || e.Visibility != "public" {
			continue
		}
		otherID, direction := e.Target, "out"
		if e.Target == n.ID {
			otherID, direction = e.Source, "in"
		}
		if e.Kind == "relates" && !e.Directed {
			direction = "both"
		}
		other, err := s.store.GetNode(otherID)
		if err != nil {
			continue
		}
		out = append(out, WRelation{Kind: e.Kind, Label: e.Label, Direction: direction, Node: s.summary(other, v)})
	}
	return out, nil
}

// backlinks: visible published nodes whose published text references this one.
func (s *Server) backlinks(n store.Node, v viewer) ([]WSummary, error) {
	ids, err := s.store.Showing(n.ID, "references")
	if err != nil {
		return nil, err
	}
	var out []WSummary
	for _, id := range ids {
		other, err := s.store.GetNode(id)
		if err != nil || !s.listed(other) {
			continue
		}
		if sum := s.summary(other, v); !sum.Hidden {
			out = append(out, sum)
		}
	}
	return out, nil
}

// --- endpoints -----------------------------------------------------------------

func (s *Server) witnessList(w http.ResponseWriter, r *http.Request) (any, error) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && !slices.Contains(store.Kinds(), kind) {
		return nil, fail(http.StatusBadRequest, "unknown kind")
	}
	if kind == "photograph" {
		return nil, fail(http.StatusBadRequest, "photographs are shown through the resources that use them")
	}
	all, err := s.store.ListPublished(kind)
	if err != nil {
		return nil, err
	}
	v := s.viewer(r)
	out := []WSummary{}
	for _, p := range all {
		if !s.listed(p.Node) {
			continue
		}
		if sum := s.summary(p.Node, v); !sum.Hidden {
			out = append(out, sum)
		}
	}
	return map[string]any{"nodes": out}, nil
}

func (s *Server) witnessNode(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := s.store.ResolveNode(cleanRef(r.PathValue("ref")))
	if err != nil || n.Kind == "photograph" {
		return nil, store.ErrNotFound
	}
	page, err := s.node(n, s.viewer(r))
	if err != nil {
		return nil, err
	}
	return page, nil
}

type unlockRequest struct {
	Password string `json:"password"`
}

func (s *Server) witnessUnlock(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := s.store.ResolveNode(cleanRef(r.PathValue("ref")))
	if err != nil || !s.published(n) || !n.Protected {
		return nil, store.ErrNotFound
	}
	if !s.allow("unlock", s.clientIP(r)+"|"+n.ID, 10, 15*time.Minute) {
		return nil, fail(http.StatusTooManyRequests, "too many attempts; try again later")
	}
	var in unlockRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !auth.CheckPassword(n.PasswordHash(), in.Password) {
		return nil, fail(http.StatusForbidden, "that password isn't right")
	}
	s.cookies.SetUnlock(w, n.ID, n.PasswordHash())
	return map[string]bool{"unlocked": true}, nil
}
