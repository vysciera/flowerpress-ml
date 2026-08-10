package store

import "testing"

func TestCanonicalResourceRules(t *testing.T) {
	if got, ok := CanonicalProjectType(" application "); !ok || got != ProjectTypeApplication {
		t.Fatalf("CanonicalProjectType(application) = %q, %v", got, ok)
	}
	if got, ok := CanonicalProjectStatus("UNLISTED"); !ok || got != ProjectStatusUnlisted {
		t.Fatalf("CanonicalProjectStatus(UNLISTED) = %q, %v", got, ok)
	}
	if got, ok := CanonicalApplicationStatus("OFFLINE"); !ok || got != ApplicationStatusOffline {
		t.Fatalf("CanonicalApplicationStatus(OFFLINE) = %q, %v", got, ok)
	}
	if IsProjectStatus("hidden") || IsProjectType("gallery") || IsApplicationStatus("paused") {
		t.Fatal("invalid resource values accepted")
	}
}

func TestPublicProjectRedactLockedContent(t *testing.T) {
	p := PublicProject{
		Title:             "Protected",
		Description:       "Public summary",
		Text:              "secret body",
		ImageURLs:         []string{"/uploads/secret.jpg"},
		Images:            []PublicProjectImage{{URL: "/uploads/secret.jpg"}},
		ApplicationID:     "app-secret",
		ApplicationURL:    "https://secret.example",
		ApplicationStatus: ApplicationStatusOnline,
		ThumbnailURL:      "/uploads/cover.jpg",
	}
	p.RedactLockedContent()
	if p.Text != "" || p.Images != nil || p.ImageURLs != nil || p.ApplicationID != "" || p.ApplicationURL != "" || p.ApplicationStatus != "" {
		t.Fatalf("locked content not fully redacted: %#v", p)
	}
	if p.Title != "Protected" || p.Description != "Public summary" || p.ThumbnailURL != "/uploads/cover.jpg" {
		t.Fatalf("public lock-screen metadata changed: %#v", p)
	}
}
