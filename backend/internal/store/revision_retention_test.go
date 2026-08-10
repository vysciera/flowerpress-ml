package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRevisionRetentionPrunesExpiredSnapshots(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().UTC()
	st.mu.Lock()
	st.database.ProjectRevisions = []ProjectRevision{
		{ID: 1, ProjectID: 1, CreatedAt: now.Add(-91 * 24 * time.Hour)},
		{ID: 2, ProjectID: 1, CreatedAt: now.Add(-2 * 24 * time.Hour)},
	}
	st.database.AboutRevisions = []AboutRevision{
		{ID: 1, CreatedAt: now.Add(-120 * 24 * time.Hour)},
		{ID: 2, CreatedAt: now.Add(-time.Hour)},
	}
	st.mu.Unlock()

	if _, err := st.SaveRevisionRetentionDays(90); err != nil {
		t.Fatal(err)
	}
	if got := st.RevisionRetentionDays(); got != 90 {
		t.Fatalf("retention days = %d, want 90", got)
	}

	st.mu.RLock()
	defer st.mu.RUnlock()
	if len(st.database.ProjectRevisions) != 1 || st.database.ProjectRevisions[0].ID != 2 {
		t.Fatalf("project revisions after prune = %#v", st.database.ProjectRevisions)
	}
	if len(st.database.AboutRevisions) != 1 || st.database.AboutRevisions[0].ID != 2 {
		t.Fatalf("about revisions after prune = %#v", st.database.AboutRevisions)
	}
}

func TestRevisionRetentionZeroDisablesAgeExpiry(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	old := ProjectRevision{ID: 1, ProjectID: 1, CreatedAt: time.Now().UTC().Add(-5 * 365 * 24 * time.Hour)}
	st.mu.Lock()
	st.database.ProjectRevisions = []ProjectRevision{old}
	st.mu.Unlock()

	if _, err := st.SaveRevisionRetentionDays(0); err != nil {
		t.Fatal(err)
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	if len(st.database.ProjectRevisions) != 1 {
		t.Fatalf("expected old revision to remain, got %d", len(st.database.ProjectRevisions))
	}
}

func TestRevisionRetentionRejectsInvalidDays(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "neworigami.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.SaveRevisionRetentionDays(-1); err == nil {
		t.Fatal("expected negative retention to fail")
	}
	if _, err := st.SaveRevisionRetentionDays(3651); err == nil {
		t.Fatal("expected overly large retention to fail")
	}
}
