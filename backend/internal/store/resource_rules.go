package store

import "strings"

var projectTypeCanonical = map[string]string{
	"article":     ProjectTypeArticle,
	"document":    ProjectTypeDocument,
	"collection":  ProjectTypeCollection,
	"artifact":    ProjectTypeArtifact,
	"application": ProjectTypeApplication,
}

var projectStatusCanonical = map[string]string{
	"draft":     ProjectStatusDraft,
	"published": ProjectStatusPublished,
	"unlisted":  ProjectStatusUnlisted,
	"scheduled": ProjectStatusScheduled,
	"archived":  ProjectStatusArchived,
}

var applicationStatusCanonical = map[string]string{
	ApplicationStatusOnline:      ApplicationStatusOnline,
	ApplicationStatusStarting:    ApplicationStatusStarting,
	ApplicationStatusOffline:     ApplicationStatusOffline,
	ApplicationStatusUnavailable: ApplicationStatusUnavailable,
}

// CanonicalProjectType normalizes a user- or archive-supplied project type.
// The empty value is intentionally not assigned a default here; callers choose
// the context-appropriate default themselves.
func CanonicalProjectType(value string) (string, bool) {
	canonical, ok := projectTypeCanonical[strings.ToLower(strings.TrimSpace(value))]
	return canonical, ok
}

func IsProjectType(value string) bool {
	_, ok := CanonicalProjectType(value)
	return ok
}

func CanonicalProjectStatus(value string) (string, bool) {
	canonical, ok := projectStatusCanonical[strings.ToLower(strings.TrimSpace(value))]
	return canonical, ok
}

func IsProjectStatus(value string) bool {
	_, ok := CanonicalProjectStatus(value)
	return ok
}

func CanonicalApplicationStatus(value string) (string, bool) {
	canonical, ok := applicationStatusCanonical[strings.ToLower(strings.TrimSpace(value))]
	return canonical, ok
}

func IsApplicationStatus(value string) bool {
	_, ok := CanonicalApplicationStatus(value)
	return ok
}

// RedactLockedContent removes fields that must not be disclosed before a
// password-protected resource has been unlocked. Public metadata such as title,
// description, thumbnail and route remain available for the lock screen.
func (p *PublicProject) RedactLockedContent() {
	if p == nil {
		return
	}
	p.Text = ""
	p.Images = nil
	p.ImageURLs = nil
	p.ApplicationID = ""
	p.ApplicationURL = ""
	p.ApplicationStatus = ""
}
