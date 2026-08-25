package store

import "time"

// ScheduledPublicationTransitions summarizes persisted lifecycle changes made
// by ApplyScheduledPublicationTransitions.
type ScheduledPublicationTransitions struct {
	ProjectsPublished    int `json:"projects_published"`
	ProjectsArchived     int `json:"projects_archived"`
	ExhibitionsPublished int `json:"exhibitions_published"`
	ExhibitionsArchived  int `json:"exhibitions_archived"`
}

func (r ScheduledPublicationTransitions) Changed() bool {
	return r.ProjectsPublished+r.ProjectsArchived+r.ExhibitionsPublished+r.ExhibitionsArchived > 0
}

// ApplyScheduledPublicationTransitions persists every publication/unpublication
// transition that is due at now. This is intentionally the only place where a
// wall-clock deadline changes canonical lifecycle state: access helpers do not
// simulate transitions at read time.
func (s *Store) ApplyScheduledPublicationTransitions(now time.Time) (ScheduledPublicationTransitions, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now = now.UTC()
	var result ScheduledPublicationTransitions
	projectsChanged := false
	changedProjectIDs := make([]int64, 0)
	changedExhibitionIDs := make([]int64, 0)

	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		project.normalize()
		previous := project.Publication

		if previous.Lifecycle == LifecycleDraft && previous.PublishAt != nil && !previous.PublishAt.After(now) {
			next := previous
			next.Lifecycle = LifecyclePublished
			next = preparePublicationTransition(next, previous, now)
			project.Publication = next
			project.PublishedVersion = PublicationFromProjectWithContents(*project, s.projectContentMembershipsLocked(project.ResourceID))
			project.WorkingCopy = false
			project.UpdatedAt = now
			result.ProjectsPublished++
			projectsChanged = true
			changedProjectIDs = append(changedProjectIDs, project.ID)
			continue
		}

		if previous.Lifecycle == LifecyclePublished && previous.UnpublishAt != nil && !previous.UnpublishAt.After(now) {
			next := previous
			next.Lifecycle = LifecycleArchived
			next = preparePublicationTransition(next, previous, now)
			project.Publication = next
			project.WorkingCopy = false
			project.UpdatedAt = now
			result.ProjectsArchived++
			projectsChanged = true
			changedProjectIDs = append(changedProjectIDs, project.ID)
		}
	}

	for index := range s.database.Exhibitions {
		exhibition := &s.database.Exhibitions[index]
		normalizeExhibition(exhibition)
		previous := exhibition.Publication

		if previous.Lifecycle == LifecycleDraft && previous.PublishAt != nil && !previous.PublishAt.After(now) {
			next := previous
			next.Lifecycle = LifecyclePublished
			next = preparePublicationTransition(next, previous, now)
			exhibition.Publication = next
			exhibition.UpdatedAt = now
			result.ExhibitionsPublished++
			changedExhibitionIDs = append(changedExhibitionIDs, exhibition.ID)
			continue
		}

		if previous.Lifecycle == LifecyclePublished && previous.UnpublishAt != nil && !previous.UnpublishAt.After(now) {
			next := previous
			next.Lifecycle = LifecycleArchived
			next = preparePublicationTransition(next, previous, now)
			exhibition.Publication = next
			exhibition.UpdatedAt = now
			result.ExhibitionsArchived++
			changedExhibitionIDs = append(changedExhibitionIDs, exhibition.ID)
		}
	}

	if !result.Changed() {
		return result, nil
	}
	if projectsChanged {
		s.syncAllProjectRelationshipsLocked()
	}
	if err := s.persistScheduledTransitionsLocked(changedProjectIDs, changedExhibitionIDs, projectsChanged); err != nil {
		return ScheduledPublicationTransitions{}, err
	}
	return result, nil
}
