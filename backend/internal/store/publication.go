package store

import (
	"strings"
	"time"
)

const (
	LifecycleDraft     = "draft"
	LifecyclePublished = "published"
	LifecycleArchived  = "archived"

	VisibilityPublic   = "public"
	VisibilityUnlisted = "unlisted"
	VisibilityPrivate  = "private"

	AvailabilityOnline  = "online"
	AvailabilityOffline = "offline"
)

// PublicationState is the canonical publication/access state shared by
// publishable Flowerpress resources.
type PublicationState struct {
	Lifecycle    string     `json:"lifecycle"`
	Visibility   string     `json:"visibility"`
	Availability string     `json:"availability,omitempty"`
	PublishAt    *time.Time `json:"publish_at,omitempty"`
	UnpublishAt  *time.Time `json:"unpublish_at,omitempty"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`
	ArchivedAt   *time.Time `json:"archived_at,omitempty"`
}

type AccessContext struct {
	Owner    bool
	Reviewer bool
}

func normalizeLifecycle(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case LifecycleDraft:
		return LifecycleDraft
	case LifecycleArchived:
		return LifecycleArchived
	default:
		return LifecyclePublished
	}
}

func normalizeVisibility(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case VisibilityUnlisted:
		return VisibilityUnlisted
	case VisibilityPrivate:
		return VisibilityPrivate
	default:
		return VisibilityPublic
	}
}

func normalizeAvailability(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case AvailabilityOnline:
		return AvailabilityOnline
	case AvailabilityOffline:
		return AvailabilityOffline
	default:
		return ""
	}
}

func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	copy := value.UTC()
	return &copy
}

func normalizePublicationState(state PublicationState) PublicationState {
	state.Lifecycle = normalizeLifecycle(state.Lifecycle)
	state.Visibility = normalizeVisibility(state.Visibility)
	state.Availability = normalizeAvailability(state.Availability)
	if state.PublishAt != nil {
		value := state.PublishAt.UTC()
		state.PublishAt = &value
	}
	if state.UnpublishAt != nil {
		value := state.UnpublishAt.UTC()
		state.UnpublishAt = &value
	}
	if state.PublishedAt != nil {
		value := state.PublishedAt.UTC()
		state.PublishedAt = &value
	}
	if state.ArchivedAt != nil {
		value := state.ArchivedAt.UTC()
		state.ArchivedAt = &value
	}
	return state
}

func publicationStatePresent(state PublicationState) bool {
	return strings.TrimSpace(state.Lifecycle) != "" || strings.TrimSpace(state.Visibility) != "" || state.PublishAt != nil || state.UnpublishAt != nil || state.PublishedAt != nil || state.ArchivedAt != nil
}

func preparePublicationTransition(state, previous PublicationState, now time.Time) PublicationState {
	state = normalizePublicationState(state)
	previous = normalizePublicationState(previous)
	now = now.UTC()
	switch state.Lifecycle {
	case LifecycleDraft:
		// A draft can queue publication, but it cannot queue unpublication.
		state.UnpublishAt = nil
	case LifecyclePublished:
		// publish_at is a one-shot transition instruction. Once the resource is
		// published, published_at records the durable historical timestamp.
		state.PublishAt = nil
		if state.PublishedAt == nil {
			if previous.PublishedAt != nil {
				state.PublishedAt = previous.PublishedAt
			} else {
				state.PublishedAt = timePtr(now)
			}
		}
		state.ArchivedAt = nil
	case LifecycleArchived:
		// Both schedule fields are transition instructions and are consumed once
		// the resource is archived. archived_at is the durable record.
		state.PublishAt = nil
		state.UnpublishAt = nil
		if state.PublishedAt == nil && previous.PublishedAt != nil {
			state.PublishedAt = previous.PublishedAt
		}
		if state.ArchivedAt == nil {
			state.ArchivedAt = timePtr(now)
		}
	}
	return state
}

// IsScheduledPublication reports whether a draft has a future publication
// transition queued. Due transitions are persisted by the store scheduler; they
// are deliberately not inferred here so access decisions only reflect stored
// canonical state.
func IsScheduledPublication(state PublicationState, now time.Time) bool {
	state = normalizePublicationState(state)
	return state.Lifecycle == LifecycleDraft && state.PublishAt != nil && state.PublishAt.After(now.UTC())
}

// PublicationBucket provides owner-facing dashboard categories derived from
// canonical publication state.
func PublicationBucket(state PublicationState, now time.Time) string {
	state = normalizePublicationState(state)
	switch state.Lifecycle {
	case LifecycleArchived:
		return "archived"
	case LifecycleDraft:
		if IsScheduledPublication(state, now) {
			return "scheduled"
		}
		return "draft"
	case LifecyclePublished:
		if state.Visibility == VisibilityUnlisted {
			return "unlisted"
		}
		if state.Visibility == VisibilityPrivate {
			return "private"
		}
		return "published"
	default:
		return "draft"
	}
}

// MatchesPublicationFilter applies canonical lifecycle/visibility/scheduling
// filters used by owner indexes. Empty lifecycle/visibility filters are ignored.
// scheduled=nil means no scheduling filter; true means future scheduled drafts;
// false means drafts without a future publication transition.
func MatchesPublicationFilter(state PublicationState, now time.Time, lifecycle, visibility string, scheduled *bool) bool {
	state = normalizePublicationState(state)
	if lifecycle = strings.ToLower(strings.TrimSpace(lifecycle)); lifecycle != "" && state.Lifecycle != lifecycle {
		return false
	}
	if visibility = strings.ToLower(strings.TrimSpace(visibility)); visibility != "" && state.Visibility != visibility {
		return false
	}
	if scheduled != nil && IsScheduledPublication(state, now) != *scheduled {
		return false
	}
	return true
}

// CanViewPublication answers whether the caller may open the resource. Owner
// and capability-token reviewers may inspect working copies; ordinary visitors
// only receive resources whose persisted canonical lifecycle is published.
func CanViewPublication(state PublicationState, now time.Time, access AccessContext) bool {
	_ = now // retained in the API for callers that already provide a clock.
	if access.Owner || access.Reviewer {
		return true
	}
	state = normalizePublicationState(state)
	return state.Lifecycle == LifecyclePublished && state.Visibility != VisibilityPrivate
}

// CanDiscoverPublication is deliberately narrower than viewability: unlisted
// resources remain directly reachable but do not participate in indexes/search.
func CanDiscoverPublication(state PublicationState, now time.Time, access AccessContext) bool {
	_ = now
	if access.Owner {
		return true
	}
	state = normalizePublicationState(state)
	return state.Lifecycle == LifecyclePublished && state.Visibility == VisibilityPublic
}

func CanLaunchPublication(state PublicationState, now time.Time, access AccessContext) bool {
	if !CanViewPublication(state, now, access) {
		return false
	}
	state = normalizePublicationState(state)
	return state.Availability == "" || state.Availability == AvailabilityOnline
}
