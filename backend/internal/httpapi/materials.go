package httpapi

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"neworigami/internal/media"
	"neworigami/internal/store"
)

// upload receives one or more files (multipart field "file" or "files"),
// stores each content-addressed, records its facts and queues renditions.
// With photograph=1, each image also becomes a photograph node.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) (any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, fail(http.StatusBadRequest, "send the files as multipart/form-data")
	}
	asPhotographs := r.URL.Query().Get("photograph") == "1"
	type uploaded struct {
		Material   store.Material `json:"material"`
		New        bool           `json:"new"`
		Photograph *store.Node    `json:"photograph,omitempty"`
	}
	var out []uploaded
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() != "file" && part.FormName() != "files" || part.FileName() == "" {
			part.Close()
			continue
		}
		m, isNew, err := s.storePart(part)
		part.Close()
		if err != nil {
			return nil, err
		}
		item := uploaded{Material: m, New: isNew}
		if asPhotographs && strings.HasPrefix(m.MIME, "image/") {
			p, err := s.photographFor(m)
			if err != nil {
				return nil, err
			}
			item.Photograph = &p
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil, fail(http.StatusBadRequest, "choose at least one file")
	}
	s.nudge()
	s.store.Audit("media.upload", "", strings.Join(func() []string {
		var shas []string
		for _, u := range out {
			shas = append(shas, u.Material.SHA[:12])
		}
		return shas
	}(), ","), s.clientIP(r))
	return created{map[string]any{"uploads": out}}, nil
}

func (s *Server) storePart(part *multipart.Part) (store.Material, bool, error) {
	name := filepath.Base(part.FileName())
	if len(name) > 200 {
		name = name[len(name)-200:]
	}
	st, err := s.lib.Put(part, s.cfg.MaxUploadBytes, name)
	if err != nil {
		return store.Material{}, false, err
	}
	f, err := s.lib.Open(st.SHA)
	if err != nil {
		return store.Material{}, false, err
	}
	path := f.Name()
	f.Close()
	facts := media.Inspect(path, st.MIME)
	title := strings.TrimSuffix(name, filepath.Ext(name))
	isNew, err := s.store.PutMaterial(store.Material{SHA: st.SHA, MIME: st.MIME, Size: st.Size, Width: facts.Width, Height: facts.Height,
		DurationMS: facts.DurationMS, Frames: facts.Frames, Pages: facts.Pages, Orientation: facts.Orientation, EXIF: facts.EXIF,
		OriginalName: name, Title: title})
	if err != nil {
		return store.Material{}, false, err
	}
	if isNew && needsRenditions(st.MIME) {
		if err := s.store.Enqueue("render", st.SHA); err != nil {
			return store.Material{}, false, err
		}
	}
	m, err := s.store.GetMaterial(st.SHA)
	return m, isNew, err
}

func needsRenditions(mime string) bool {
	return strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "audio/")
}

// photographFor returns the photograph authored for an image, making one
// (titled from the file name, dated from EXIF) when none exists yet.
func (s *Server) photographFor(m store.Material) (store.Node, error) {
	users, err := s.store.MaterialUsers(m.SHA)
	if err != nil {
		return store.Node{}, err
	}
	for _, id := range users {
		if n, err := s.store.GetNode(id); err == nil && n.Kind == "photograph" {
			return n, nil
		}
	}
	title := m.Title
	date := ""
	if captured := m.EXIF["captured_at"]; len(captured) >= 10 {
		date = strings.ReplaceAll(captured[:10], ":", "-")
	}
	n, err := s.store.CreateNode(store.NodeInput{Kind: "photograph", Title: &title, Date: &date})
	if err != nil {
		return store.Node{}, err
	}
	if _, err := s.store.SetLinks(n.ID, []store.LinkInput{{Role: "subject", SHA: m.SHA}}); err != nil {
		_ = s.store.DeleteNode(n.ID)
		return store.Node{}, err
	}
	return s.store.GetNode(n.ID)
}

func (s *Server) listMaterials(w http.ResponseWriter, r *http.Request) (any, error) {
	list, err := s.store.ListMaterials()
	if err != nil {
		return nil, err
	}
	return map[string]any{"materials": list}, nil
}

func (s *Server) getMaterial(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.store.GetMaterial(r.PathValue("sha"))
	if err != nil {
		return nil, err
	}
	users, err := s.store.MaterialUsers(m.SHA)
	if err != nil {
		return nil, err
	}
	nodes, err := s.store.ListNodes(store.NodeFilter{IDs: users})
	if len(users) == 0 {
		nodes = nil
	}
	return map[string]any{"material": m, "used_by": nodes}, err
}

type materialPatch struct {
	Title string `json:"title"`
}

func (s *Server) patchMaterial(w http.ResponseWriter, r *http.Request) (any, error) {
	var in materialPatch
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.store.SetMaterialTitle(r.PathValue("sha"), in.Title); err != nil {
		return nil, err
	}
	return s.store.GetMaterial(r.PathValue("sha"))
}

func (s *Server) deleteMaterial(w http.ResponseWriter, r *http.Request) (any, error) {
	sha := r.PathValue("sha")
	if err := s.store.DeleteMaterial(sha); err != nil {
		return nil, err
	}
	if err := s.lib.Remove(sha); err != nil {
		s.log.Warn("media files left behind", "sha", sha, "error", err)
	}
	s.store.Audit("media.delete", sha, "", s.clientIP(r))
	return nil, nil
}

// rerender queues a material's renditions again (after installing a tool, say).
func (s *Server) rerender(w http.ResponseWriter, r *http.Request) (any, error) {
	m, err := s.store.GetMaterial(r.PathValue("sha"))
	if err != nil {
		return nil, err
	}
	if err := s.store.Enqueue("render", m.SHA); err != nil {
		return nil, err
	}
	s.nudge()
	return map[string]bool{"queued": true}, nil
}

// serveBytes is the only way bytes leave: GET /m/{sha}/{name}. The owner may
// fetch anything; the Witness only renditions of materials a node it can
// see shows, and originals only of files and audio.
func (s *Server) serveBytes(w http.ResponseWriter, r *http.Request) {
	sha, name := strings.ToLower(r.PathValue("sha")), r.PathValue("name")
	m, err := s.store.GetMaterial(sha)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	owner := s.isOwner(r)
	cache := "private, no-store"
	if !owner {
		reach := s.materialReach(sha, s.viewer(r))
		if !reach.allowed || (name == "original" && (!reach.original || strings.HasPrefix(m.MIME, "image/"))) {
			http.NotFound(w, r)
			return
		}
		if reach.public {
			cache = "public, max-age=31536000, immutable"
		} else {
			cache = "private, max-age=3600"
		}
	}
	var f *os.File
	contentType := m.MIME
	if name == "original" {
		f, err = s.lib.Open(sha)
	} else {
		rend, rerr := s.store.GetRendition(sha, name)
		if rerr != nil || rend.Status != "ready" {
			http.NotFound(w, r)
			return
		}
		contentType = rend.MIME
		f, err = os.Open(s.lib.RenditionPath(sha, name, rend.Ext))
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", cache)
	h.Set("ETag", `"`+sha[:16]+"-"+name+`"`)
	h.Set("X-Content-Type-Options", "nosniff")
	if name == "original" || r.URL.Query().Get("download") == "1" {
		disposition := "inline"
		if r.URL.Query().Get("download") == "1" || !inlineSafe(m.MIME) {
			disposition = "attachment"
		}
		filename := m.OriginalName
		if filename == "" {
			filename = sha[:12] + "." + media.ExtFor(m.MIME)
		}
		h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": filename}))
	}
	if m.MIME == "application/pdf" && name == "original" {
		// The PDF viewer embeds it from this origin.
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'")
	}
	http.ServeContent(w, r, "", info.ModTime(), f)
}

func inlineSafe(mime string) bool {
	return strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "audio/") || mime == "application/pdf" || strings.HasPrefix(mime, "text/plain")
}
