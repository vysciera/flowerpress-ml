package store

import (
	"slices"
	"strings"
)

// Kinds and their forms. The frontend switches on kind; each keeps its own look.
var kindForms = map[string][]string{
	"project":     {"document", "photographic"},
	"article":     {"paged", "continuous"},
	"artifact":    {"image", "audio", "file"},
	"exhibition":  {""},
	"photograph":  {""},
	"application": {""},
}

// Kinds lists the node kinds.
func Kinds() []string {
	return []string{"project", "article", "artifact", "exhibition", "photograph", "application"}
}

func validKind(kind string) bool { _, ok := kindForms[kind]; return ok }

func defaultForm(kind string) string { return kindForms[kind][0] }

// Photographic views a visitor may see.
var photographicViews = []string{"slideshow", "contact-sheet", "vertical", "grid", "field"}

var artifactLayouts = []string{"single", "diptych", "diptych-stacked", "triptych"}

// Discovery is per-node search and sharing metadata.
type Discovery struct {
	Title             string `json:"title,omitempty"`
	Description       string `json:"description,omitempty"`
	CanonicalURL      string `json:"canonical_url,omitempty"`
	SocialTitle       string `json:"social_title,omitempty"`
	SocialDescription string `json:"social_description,omitempty"`
	SocialImage       string `json:"social_image,omitempty"` // photograph key
	Indexing          string `json:"indexing,omitempty"`     // "", "index" or "noindex"
}

// Views are the photographic presentations: the default and the alternates
// a visitor may switch to. Choosing them is the owner's call.
type Views struct {
	Default    string   `json:"default,omitempty"`
	Alternates []string `json:"alternates,omitempty"`
}

// AppStatus is a cached, timestamped status for an application. It is never
// typed in; until a source reports one it reads "unknown".
type AppStatus struct {
	State     string `json:"state"`
	CheckedAt string `json:"checked_at,omitempty"`
}

// Attributes are the kind-specific fields, stored as JSON on the node. Fields
// that don't belong to a node's kind must be left empty.
type Attributes struct {
	HideBacklinks bool       `json:"hide_backlinks,omitempty"`
	Discovery     *Discovery `json:"discovery,omitempty"`

	// project/photographic
	Views       *Views `json:"views,omitempty"`
	GridColumns int    `json:"grid_columns,omitempty"`

	// artifact
	Layout        string `json:"layout,omitempty"`
	HideImageInfo bool   `json:"hide_image_info,omitempty"`

	// exhibition
	StartsAt string `json:"starts_at,omitempty"`
	EndsAt   string `json:"ends_at,omitempty"`
	Venue    string `json:"venue,omitempty"`

	// photograph (defaults for every use; a use can override in context)
	Caption string `json:"caption,omitempty"`
	Alt     string `json:"alt,omitempty"`

	// application
	Deployment string     `json:"deployment,omitempty"`
	URL        string     `json:"url,omitempty"`
	Status     *AppStatus `json:"status,omitempty"`
}

func (a *Attributes) normalize(kind, form string) error {
	a.Layout = strings.TrimSpace(a.Layout)
	a.Caption = strings.TrimSpace(a.Caption)
	a.Alt = strings.TrimSpace(a.Alt)
	a.Deployment = strings.TrimSpace(a.Deployment)
	a.URL = strings.TrimSpace(a.URL)
	a.Venue = strings.TrimSpace(a.Venue)
	if d := a.Discovery; d != nil {
		if d.Indexing != "" && d.Indexing != "index" && d.Indexing != "noindex" {
			return invalid("indexing is index or noindex")
		}
		if *d == (Discovery{}) {
			a.Discovery = nil
		}
	}
	photographic := kind == "project" && form == "photographic"
	if !photographic && (a.Views != nil || a.GridColumns != 0) {
		return invalid("views and grid columns belong to photographic projects")
	}
	if photographic {
		if a.Views == nil {
			a.Views = &Views{}
		}
		if a.Views.Default == "" {
			a.Views.Default = "slideshow"
		}
		if !slices.Contains(photographicViews, a.Views.Default) {
			return invalid("unknown view %q", a.Views.Default)
		}
		seen := map[string]bool{a.Views.Default: true}
		alternates := a.Views.Alternates[:0]
		for _, v := range a.Views.Alternates {
			if !slices.Contains(photographicViews, v) {
				return invalid("unknown view %q", v)
			}
			if !seen[v] {
				seen[v] = true
				alternates = append(alternates, v)
			}
		}
		a.Views.Alternates = alternates
		if a.GridColumns < 0 || a.GridColumns > 8 {
			return invalid("grid columns are 0 (automatic) to 8")
		}
	}
	if kind != "artifact" && (a.Layout != "" || a.HideImageInfo) {
		return invalid("layout belongs to artifacts")
	}
	if kind == "artifact" {
		if form == "image" {
			if a.Layout == "" {
				a.Layout = "single"
			}
			if !slices.Contains(artifactLayouts, a.Layout) {
				return invalid("unknown layout %q", a.Layout)
			}
		} else if a.Layout != "" {
			return invalid("layout belongs to image artifacts")
		}
	}
	if kind != "exhibition" && (a.StartsAt != "" || a.EndsAt != "" || a.Venue != "") {
		return invalid("dates and venue belong to exhibitions")
	}
	if kind == "exhibition" {
		for _, d := range []string{a.StartsAt, a.EndsAt} {
			if d != "" && !validDate(d) {
				return invalid("exhibition dates are YYYY-MM-DD")
			}
		}
		if a.StartsAt != "" && a.EndsAt != "" && a.EndsAt < a.StartsAt {
			return invalid("an exhibition ends after it starts")
		}
	}
	if kind != "photograph" && (a.Caption != "" || a.Alt != "") {
		return invalid("caption and alt text belong to photographs")
	}
	if kind != "application" && (a.Deployment != "" || a.URL != "" || a.Status != nil) {
		return invalid("deployment and URL belong to applications")
	}
	if kind == "application" {
		if a.URL != "" && !strings.HasPrefix(a.URL, "https://") && !strings.HasPrefix(a.URL, "http://") {
			return invalid("the application URL must start with https://")
		}
		if a.Status == nil {
			a.Status = &AppStatus{State: "unknown"}
		}
	}
	return nil
}

func validDate(d string) bool {
	if len(d) != 10 || d[4] != '-' || d[7] != '-' {
		return false
	}
	for i, r := range d {
		if i != 4 && i != 7 && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// Rules for what a node may link to and contain.

// linkRoles lists the material roles each kind takes, with their limits.
func linkRules(kind, form string) map[string][2]int {
	switch {
	case kind == "photograph":
		return map[string][2]int{"subject": {1, 1}}
	case kind == "artifact" && form == "image":
		return map[string][2]int{"subject": {1, 3}}
	case kind == "artifact" && form == "audio":
		return map[string][2]int{"audio": {1, 1}}
	case kind == "artifact" && form == "file":
		return map[string][2]int{"file": {1, 1}}
	case kind == "project" || kind == "article":
		return map[string][2]int{"file": {0, 50}, "audio": {0, 50}}
	default:
		return map[string][2]int{}
	}
}

// containsKinds lists the kinds a node may contain.
func containsKinds(kind, form string) []string {
	switch {
	case kind == "project" && form == "photographic":
		return []string{"photograph"}
	case kind == "project" && form == "document":
		return []string{"photograph", "project", "article", "artifact", "application"}
	case kind == "article":
		return []string{"photograph"}
	case kind == "exhibition":
		return []string{"photograph", "project", "article", "artifact", "application"}
	default:
		return nil
	}
}

// spreadsAllowed: photographic sequences group up to three into spreads.
func spreadsAllowed(kind, form string) bool {
	return kind == "project" && form == "photographic"
}
