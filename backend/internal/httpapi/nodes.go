package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

// nodeRequest is the owner's create/edit body: the store input plus the
// fields that need translating (a typed password, nullable schedule times,
// the revision the edit was based on).
type nodeRequest struct {
	store.NodeInput
	Password    *string             `json:"password,omitempty"` // "" removes the password
	PublishAt   json.RawMessage     `json:"publish_at,omitempty"`
	UnpublishAt json.RawMessage     `json:"unpublish_at,omitempty"`
	Revision    int64               `json:"revision,omitempty"`
	Contents    []store.ContentItem `json:"contents,omitempty"`
	Links       []store.LinkInput   `json:"links,omitempty"`
	SetContents bool                `json:"set_contents,omitempty"`
	SetLinks    bool                `json:"set_links,omitempty"`
}

func parseTime(raw json.RawMessage) (**time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	var none *time.Time
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" {
		return &none, nil
	}
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return nil, fail(http.StatusUnprocessableEntity, "times are RFC 3339, e.g. 2026-12-24T09:00:00Z")
	}
	t = t.UTC()
	p := &t
	return &p, nil
}

func (req *nodeRequest) input() (store.NodeInput, error) {
	in := req.NodeInput
	var err error
	if in.PublishAt, err = parseTime(req.PublishAt); err != nil {
		return in, err
	}
	if in.UnpublishAt, err = parseTime(req.UnpublishAt); err != nil {
		return in, err
	}
	if req.Password != nil {
		hash := ""
		if *req.Password != "" {
			if len(*req.Password) < 4 || len(*req.Password) > 200 {
				return in, fail(http.StatusUnprocessableEntity, "a resource password is 4-200 characters")
			}
			if hash, err = auth.HashPassword(*req.Password); err != nil {
				return in, err
			}
		}
		in.PasswordHash = &hash
	}
	return in, nil
}

// editorView is everything the owner's editor needs for one node.
type editorView struct {
	Node        store.Node         `json:"node"`
	Items       []editorItem       `json:"items"`
	Links       []editorLink       `json:"links"`
	Relations   []editorRelation   `json:"relations"`
	ReviewLinks []store.ReviewLink `json:"review_links"`
	URL         string             `json:"url,omitempty"`
}

type editorItem struct {
	store.Edge
	Node  ownerSummary `json:"node"`
	Image *WImage      `json:"image,omitempty"`
}

type editorLink struct {
	store.Link
	Material store.Material `json:"material"`
	Image    *WImage        `json:"image,omitempty"`
}

type editorRelation struct {
	store.Edge
	Other ownerSummary `json:"other"`
}

// ownerSummary is a node as the owner sees it in lists: working copy, all states.
type ownerSummary struct {
	ID             string    `json:"id"`
	Key            string    `json:"key"`
	Kind           string    `json:"kind"`
	Form           string    `json:"form"`
	Title          string    `json:"title"`
	Date           string    `json:"date"`
	Lifecycle      string    `json:"lifecycle"`
	Visibility     string    `json:"visibility"`
	Protected      bool      `json:"protected"`
	WorkingChanges bool      `json:"working_changes"`
	Scheduled      bool      `json:"scheduled"`
	Cover          *WImage   `json:"cover,omitempty"`
	URL            string    `json:"url,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
	// Photographs only: their material and default caption and alt text.
	SHA     string `json:"sha,omitempty"`
	Caption string `json:"caption,omitempty"`
	Alt     string `json:"alt,omitempty"`
}

func (s *Server) ownerSummary(n store.Node) ownerSummary {
	out := ownerSummary{ID: n.ID, Key: n.Key, Kind: n.Kind, Form: n.Form, Title: n.Title, Date: n.Date,
		Lifecycle: n.Lifecycle, Visibility: n.Visibility, Protected: n.Protected, WorkingChanges: n.WorkingChanges,
		Scheduled: n.Lifecycle == "draft" && n.PublishAt != nil, URL: routeFor(n), UpdatedAt: n.UpdatedAt}
	cover := n.Cover
	if n.Kind == "photograph" {
		cover = n.ID
		out.Caption, out.Alt = n.Attributes.Caption, n.Attributes.Alt
		if links, err := s.store.Links(n.ID); err == nil && len(links) > 0 {
			out.SHA = links[0].SHA
		}
	}
	if cover != "" {
		if p, err := s.store.GetNode(cover); err == nil {
			if img, ok := s.photographImage(p, store.ItemContext{}, false); ok {
				out.Cover = &img
			}
		}
	}
	if out.Cover == nil && n.Kind != "photograph" {
		if items, err := s.store.Contents(n.ID); err == nil {
			for _, e := range items {
				if p, err := s.store.GetNode(e.Target); err == nil && p.Kind == "photograph" {
					if img, ok := s.photographImage(p, store.ItemContext{}, false); ok {
						out.Cover = &img
						break
					}
				}
			}
		}
	}
	return out
}

func (s *Server) editor(id string) (editorView, error) {
	n, err := s.store.GetNode(id)
	if err != nil {
		return editorView{}, err
	}
	v := editorView{Node: n, URL: routeFor(n), Items: []editorItem{}, Links: []editorLink{}, Relations: []editorRelation{}}
	items, err := s.store.Contents(id)
	if err != nil {
		return v, err
	}
	for _, e := range items {
		target, err := s.store.GetNode(e.Target)
		if err != nil {
			continue
		}
		item := editorItem{Edge: e, Node: s.ownerSummary(target)}
		if target.Kind == "photograph" {
			if img, ok := s.photographImage(target, decodeContext(e.Context), true); ok {
				item.Image = &img
			}
		}
		v.Items = append(v.Items, item)
	}
	links, err := s.store.Links(id)
	if err != nil {
		return v, err
	}
	for _, l := range links {
		m, err := s.store.GetMaterial(l.SHA)
		if err != nil {
			continue
		}
		el := editorLink{Link: l, Material: m}
		if strings.HasPrefix(m.MIME, "image/") {
			img := s.image(l.Role+"-"+strconv.Itoa(l.Position), m, "", "", "", "", decodeContext(l.Context), true)
			el.Image = &img
		}
		v.Links = append(v.Links, el)
	}
	edges, err := s.store.EdgesOf(id)
	if err != nil {
		return v, err
	}
	for _, e := range edges {
		if e.Kind == "contains" && e.Source == id {
			continue
		}
		otherID := e.Target
		if otherID == id {
			otherID = e.Source
		}
		other, err := s.store.GetNode(otherID)
		if err != nil {
			continue
		}
		v.Relations = append(v.Relations, editorRelation{Edge: e, Other: s.ownerSummary(other)})
	}
	if v.ReviewLinks, err = s.store.ReviewLinks(id); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) (any, error) {
	q := r.URL.Query()
	nodes, err := s.store.ListNodes(store.NodeFilter{Kind: q.Get("kind"), Form: q.Get("form"), Lifecycle: q.Get("lifecycle"), Search: q.Get("q")})
	if err != nil {
		return nil, err
	}
	out := make([]ownerSummary, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, s.ownerSummary(n))
	}
	return map[string]any{"nodes": out}, nil
}

func (s *Server) createNode(w http.ResponseWriter, r *http.Request) (any, error) {
	var req nodeRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	in, err := req.input()
	if err != nil {
		return nil, err
	}
	n, err := s.store.CreateNode(in)
	if err != nil {
		return nil, err
	}
	if req.SetContents {
		if _, err := s.store.SetContents(n.ID, req.Contents); err != nil {
			_ = s.store.DeleteNode(n.ID)
			return nil, err
		}
	}
	if req.SetLinks {
		if _, err := s.store.SetLinks(n.ID, req.Links); err != nil {
			_ = s.store.DeleteNode(n.ID)
			return nil, err
		}
	}
	s.store.Audit("node.create", n.ID, n.Kind+" "+n.Title, s.clientIP(r))
	v, err := s.editor(n.ID)
	return created{v}, err
}

func (s *Server) getNode(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := s.store.ResolveNode(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return s.editor(n.ID)
}

func (s *Server) updateNode(w http.ResponseWriter, r *http.Request) (any, error) {
	id := r.PathValue("id")
	var req nodeRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	in, err := req.input()
	if err != nil {
		return nil, err
	}
	expected := req.Revision
	if m := strings.Trim(r.Header.Get("If-Match"), `"`); m != "" {
		if expected, err = strconv.ParseInt(m, 10, 64); err != nil {
			return nil, fail(http.StatusBadRequest, "If-Match must be a revision number")
		}
	}
	if _, err := s.store.UpdateNode(id, in, expected); err != nil {
		return nil, err
	}
	if req.SetContents {
		if _, err := s.store.SetContents(id, req.Contents); err != nil {
			return nil, err
		}
	}
	if req.SetLinks {
		if _, err := s.store.SetLinks(id, req.Links); err != nil {
			return nil, err
		}
	}
	return s.editor(id)
}

func (s *Server) deleteNode(w http.ResponseWriter, r *http.Request) (any, error) {
	id := r.PathValue("id")
	n, err := s.store.GetNode(id)
	if err != nil {
		return nil, err
	}
	if err := s.store.DeleteNode(id); err != nil {
		return nil, err
	}
	s.store.Audit("node.delete", id, n.Kind+" "+n.Title, s.clientIP(r))
	return nil, nil
}

func (s *Server) lifecycle(action string) handler {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := r.PathValue("id")
		var err error
		switch action {
		case "publish":
			_, err = s.store.Publish(id)
		case "unpublish":
			_, err = s.store.Unpublish(id)
		case "archive":
			_, err = s.store.Archive(id)
		}
		if err != nil {
			return nil, err
		}
		s.store.Audit("node."+action, id, "", s.clientIP(r))
		return s.editor(id)
	}
}

func (s *Server) setContents(w http.ResponseWriter, r *http.Request) (any, error) {
	var items []store.ContentItem
	if err := decodeList(r, &items); err != nil {
		return nil, err
	}
	if _, err := s.store.SetContents(r.PathValue("id"), items); err != nil {
		return nil, err
	}
	return s.editor(r.PathValue("id"))
}

func (s *Server) setLinks(w http.ResponseWriter, r *http.Request) (any, error) {
	var links []store.LinkInput
	if err := decodeList(r, &links); err != nil {
		return nil, err
	}
	if _, err := s.store.SetLinks(r.PathValue("id"), links); err != nil {
		return nil, err
	}
	return s.editor(r.PathValue("id"))
}

func decodeList(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fail(http.StatusBadRequest, "invalid request: "+strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func (s *Server) listRevisions(w http.ResponseWriter, r *http.Request) (any, error) {
	revs, err := s.store.Revisions(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"revisions": revs}, nil
}

func (s *Server) getRevision(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil {
		return nil, store.ErrNotFound
	}
	return s.store.GetRevision(r.PathValue("id"), n)
}

func (s *Server) restoreRevision(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil {
		return nil, store.ErrNotFound
	}
	if _, err := s.store.RestoreRevision(r.PathValue("id"), n); err != nil {
		return nil, err
	}
	s.store.Audit("node.restore", r.PathValue("id"), strconv.FormatInt(n, 10), s.clientIP(r))
	return s.editor(r.PathValue("id"))
}

// preview is the Witness view of the working copy, for the owner.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) (any, error) {
	n, err := s.store.ResolveNode(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return s.node(n, viewer{r: r, reviewNode: n.ID})
}

type reviewLinkRequest struct {
	Label string `json:"label"`
	Days  int    `json:"days"`
}

func (s *Server) createReviewLink(w http.ResponseWriter, r *http.Request) (any, error) {
	var in reviewLinkRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Days <= 0 {
		in.Days = 7
	}
	if in.Days > 365 {
		return nil, fail(http.StatusUnprocessableEntity, "a review link lasts at most a year")
	}
	n, err := s.store.GetNode(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	token := auth.RandomToken(24)
	link, err := s.store.CreateReviewLink(n.ID, in.Label, auth.HashToken(token), s.store.Now().Add(time.Duration(in.Days)*24*time.Hour))
	if err != nil {
		return nil, err
	}
	s.store.Audit("review.create", n.ID, in.Label, s.clientIP(r))
	url := s.cfg.BaseURL + routeFor(n) + "?review=" + token
	return created{map[string]any{"review_link": link, "url": url, "token": token}}, nil
}

func (s *Server) listReviewLinks(w http.ResponseWriter, r *http.Request) (any, error) {
	links, err := s.store.ReviewLinks(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"review_links": links}, nil
}

func (s *Server) revokeReviewLink(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("link"), 10, 64)
	if err != nil {
		return nil, store.ErrNotFound
	}
	return nil, s.store.RevokeReviewLink(r.PathValue("id"), id)
}

// Edges and labels.

func (s *Server) listEdges(w http.ResponseWriter, r *http.Request) (any, error) {
	edges, err := s.store.AllEdges()
	if err != nil {
		return nil, err
	}
	return map[string]any{"edges": edges}, nil
}

func (s *Server) createEdge(w http.ResponseWriter, r *http.Request) (any, error) {
	var in store.EdgeInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	e, err := s.store.CreateEdge(in)
	if err != nil {
		return nil, err
	}
	return created{e}, nil
}

func (s *Server) updateEdge(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, store.ErrNotFound
	}
	var in store.EdgeInput
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.store.UpdateEdge(id, in)
}

func (s *Server) deleteEdge(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, store.ErrNotFound
	}
	return nil, s.store.DeleteEdge(id)
}

func (s *Server) listLabels(w http.ResponseWriter, r *http.Request) (any, error) {
	labels, err := s.store.Labels()
	if err != nil {
		return nil, err
	}
	return map[string]any{"labels": labels}, nil
}

type renameRequest struct {
	Kind string `json:"kind"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (s *Server) renameLabel(w http.ResponseWriter, r *http.Request) (any, error) {
	var in renameRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	n, err := s.store.RenameLabel(in.Kind, in.From, in.To)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"changed": n}, nil
}
