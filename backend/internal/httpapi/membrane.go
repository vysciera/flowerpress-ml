package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

// access is what the membrane lets a viewer see of a node.
type access int

const (
	hidden access = iota // not there, as far as the Witness can tell
	locked               // there, but behind a password: title, summary and cover only
	open                 // the published copy (or, under review, the working copy)
)

// viewer is who is looking: the request carries unlock cookies and possibly
// a review token. The owner sees the Witness view like anyone else; their
// working copies come through the owner API.
type viewer struct {
	r          *http.Request
	reviewNode string // node a valid review token opens
}

func (s *Server) viewer(r *http.Request) viewer {
	v := viewer{r: r}
	token := r.URL.Query().Get("review")
	if token == "" {
		token = r.Header.Get("X-Review-Token")
	}
	if token != "" && len(token) <= 128 {
		if id, err := s.store.ReviewTokenNode(auth.HashToken(token)); err == nil {
			v.reviewNode = id
		}
	}
	return v
}

// published reports a node the Witness may see at all: published, inside its
// schedule, and not private.
func (s *Server) published(n store.Node) bool {
	now := s.store.Now()
	return n.Lifecycle == "published" && n.PublishedRevision != 0 && n.Visibility != "private" &&
		(n.PublishAt == nil || !n.PublishAt.After(now)) &&
		(n.UnpublishAt == nil || n.UnpublishAt.After(now))
}

// listed reports a node that may appear in lists, feeds, the sitemap and
// House: published and public (unlisted nodes open only by their URL).
func (s *Server) listed(n store.Node) bool {
	return s.published(n) && n.Visibility == "public"
}

func (s *Server) access(n store.Node, v viewer) access {
	if v.reviewNode == n.ID {
		return open
	}
	if !s.published(n) {
		return hidden
	}
	if n.Protected && !s.cookies.Unlocked(v.r, n.ID, n.PasswordHash()) {
		return locked
	}
	return open
}

// content returns what the viewer sees of a node: the published copy, or
// for a review token the working copy.
func (s *Server) content(n store.Node, v viewer) (store.Content, error) {
	if v.reviewNode == n.ID {
		rev, err := s.store.Revisions(n.ID)
		if err != nil || len(rev) == 0 {
			return store.Content{}, errors.Join(err, store.ErrNotFound)
		}
		full, err := s.store.GetRevision(n.ID, rev[0].Number)
		if err != nil {
			return store.Content{}, err
		}
		return *full.Content, nil
	}
	p, err := s.store.GetPublished(n.ID)
	if err != nil {
		return store.Content{}, err
	}
	return p.Content, nil
}

// materialReach decides whether a viewer may receive a material's bytes,
// and whether shared caches may keep them (only when some public, unlocked
// node shows it).
type reach struct {
	allowed  bool
	public   bool
	original bool // reached as a file or audio link, so the original may go out
}

func (s *Server) materialReach(sha string, v viewer) reach {
	var out reach
	consider := func(n store.Node, viaLinkRole string) {
		switch s.access(n, v) {
		case open:
			out.allowed = true
			if s.published(n) && !n.Protected && n.Visibility == "public" && v.reviewNode != n.ID {
				out.public = true
			}
			if viaLinkRole == "file" || viaLinkRole == "audio" {
				out.original = true
			}
		}
	}
	showers, err := s.store.MaterialShowers(sha)
	if err == nil {
		for _, id := range showers {
			n, err := s.store.GetNode(id)
			if err != nil {
				continue
			}
			role := ""
			if p, err := s.store.GetPublished(id); err == nil {
				for _, l := range p.Content.Links {
					if l.SHA == sha && (l.Role == "file" || l.Role == "audio") {
						role = l.Role
					}
				}
			}
			consider(n, role)
		}
	}
	// A review token opens its node's working copy, materials included.
	if v.reviewNode != "" && !out.original {
		if n, err := s.store.GetNode(v.reviewNode); err == nil {
			if c, err := s.content(n, v); err == nil {
				for _, l := range c.Links {
					if l.SHA == sha {
						consider(n, l.Role)
					}
				}
				for _, item := range c.Items {
					if links, err := s.store.Links(item.Target); err == nil {
						for _, l := range links {
							if l.SHA == sha && l.Role == "subject" {
								consider(n, "")
							}
						}
					}
				}
			}
		}
	}
	// Site-wide images: the owner's avatar and the About and share images.
	if !out.allowed && s.siteMaterial(sha) {
		out.allowed, out.public = true, true
	}
	return out
}

// siteMaterial reports materials the site itself shows outside any node.
func (s *Server) siteMaterial(sha string) bool {
	if o, err := s.store.GetOwner(); err == nil && o.Avatar == sha {
		return true
	}
	about := s.aboutSettings()
	for _, ref := range []string{about.Image, s.siteSettings().ShareImage} {
		if ref == "" {
			continue
		}
		if n, err := s.store.ResolveNode(ref); err == nil && n.Kind == "photograph" {
			if ref == about.Image && about.Visibility != "public" {
				continue
			}
			if links, err := s.store.Links(n.ID); err == nil {
				for _, l := range links {
					if l.SHA == sha {
						return true
					}
				}
			}
		}
	}
	return false
}

// routeFor is the Witness URL of a node.
func routeFor(n store.Node) string {
	name := n.Key
	if n.Slug != "" {
		name = n.Slug
	}
	switch n.Kind {
	case "exhibition":
		return "/exhibitions/" + name
	case "article":
		return "/articles/" + name
	case "photograph":
		return ""
	default:
		return "/projects/" + name
	}
}

func cleanRef(ref string) string {
	return strings.Trim(strings.TrimSpace(ref), "/")
}
