package store

import (
	"errors"
	"net/url"
	"strings"
)

const (
	DiscoveryIndexInherit = "inherit"
	DiscoveryIndexAllow   = "index"
	DiscoveryIndexDeny    = "noindex"

	SearchVisibilityPublic = "public"
	SearchVisibilityHidden = "hidden"

	FeedModeEnabled  = "enabled"
	FeedModeDisabled = "disabled"
)

// DiscoveryMetadata contains optional per-resource overrides. Empty values are
// intentionally meaningful: Flowerpress derives useful metadata from the
// resource title, description, thumbnail, and publication state by default.
type DiscoveryMetadata struct {
	Title             string `json:"title,omitempty"`
	Description       string `json:"description,omitempty"`
	CanonicalURL      string `json:"canonical_url,omitempty"`
	SocialTitle       string `json:"social_title,omitempty"`
	SocialDescription string `json:"social_description,omitempty"`
	SocialImageURL    string `json:"social_image_url,omitempty"`
	Indexing          string `json:"indexing,omitempty"`
}

func NormalizeDiscoveryMetadata(value DiscoveryMetadata) (DiscoveryMetadata, error) {
	value.Title = strings.TrimSpace(value.Title)
	value.Description = strings.TrimSpace(value.Description)
	value.CanonicalURL = strings.TrimSpace(value.CanonicalURL)
	value.SocialTitle = strings.TrimSpace(value.SocialTitle)
	value.SocialDescription = strings.TrimSpace(value.SocialDescription)
	value.SocialImageURL = strings.TrimSpace(value.SocialImageURL)
	value.Indexing = strings.ToLower(strings.TrimSpace(value.Indexing))
	if value.Indexing == "" {
		value.Indexing = DiscoveryIndexInherit
	}
	switch value.Indexing {
	case DiscoveryIndexInherit, DiscoveryIndexAllow, DiscoveryIndexDeny:
	default:
		return DiscoveryMetadata{}, errors.New("indexing must be inherit, index, or noindex")
	}
	if len(value.Title) > 180 || len(value.SocialTitle) > 180 {
		return DiscoveryMetadata{}, errors.New("discovery title is too long")
	}
	if len(value.Description) > 1000 || len(value.SocialDescription) > 1000 {
		return DiscoveryMetadata{}, errors.New("discovery description is too long")
	}
	if len(value.CanonicalURL) > 2048 || len(value.SocialImageURL) > 2048 {
		return DiscoveryMetadata{}, errors.New("discovery URL is too long")
	}
	if value.CanonicalURL != "" && !validDiscoveryURL(value.CanonicalURL) {
		return DiscoveryMetadata{}, errors.New("canonical URL must be an absolute HTTP(S) URL or site-relative path")
	}
	if value.SocialImageURL != "" && !validDiscoveryURL(value.SocialImageURL) {
		return DiscoveryMetadata{}, errors.New("social image URL must be an absolute HTTP(S) URL or site-relative path")
	}
	return value, nil
}

func validDiscoveryURL(raw string) bool {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func NormalizeSearchVisibility(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), SearchVisibilityHidden) {
		return SearchVisibilityHidden
	}
	return SearchVisibilityPublic
}

func NormalizeFeedMode(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), FeedModeDisabled) {
		return FeedModeDisabled
	}
	return FeedModeEnabled
}
