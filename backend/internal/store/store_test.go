package store

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "flowerpress.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func ptr[T any](v T) *T { return &v }

func mustNode(t *testing.T, s *Store, in NodeInput) Node {
	t.Helper()
	n, err := s.CreateNode(in)
	if err != nil {
		t.Fatalf("create %+v: %v", in, err)
	}
	return n
}

func material(t *testing.T, s *Store, sha, mime string) {
	t.Helper()
	if _, err := s.PutMaterial(Material{SHA: sha, MIME: mime, Size: 10, Width: 100, Height: 80}); err != nil {
		t.Fatal(err)
	}
}

func photo(t *testing.T, s *Store, title, sha string) Node {
	t.Helper()
	material(t, s, sha, "image/jpeg")
	p := mustNode(t, s, NodeInput{Kind: "photograph", Title: ptr(title)})
	if _, err := s.SetLinks(p.ID, []LinkInput{{Role: "subject", SHA: sha}}); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOwnerSetupOnce(t *testing.T) {
	s := open(t)
	if s.HasOwner() {
		t.Fatal("owner before setup")
	}
	if _, err := s.CreateOwner("bad name!", "h", "r"); !IsValidation(err) {
		t.Fatalf("bad username accepted: %v", err)
	}
	o, err := s.CreateOwner("dirac", "hash", "rec")
	if err != nil || o.SessionVersion != 1 {
		t.Fatal(o, err)
	}
	if _, err := s.CreateOwner("other", "h", "r"); !errors.Is(err, ErrConflict) {
		t.Fatalf("second owner: %v", err)
	}
	o, _ = s.UpdateOwner(OwnerChange{Revoke: true})
	if o.SessionVersion != 2 {
		t.Fatal("revoke did not bump the session version")
	}
}

func TestKeysSlugsAndAliases(t *testing.T) {
	s := open(t)
	a := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("Swans at Dusk!")})
	b := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("swans at dusk")})
	if a.Key != "swans-at-dusk" || b.Key != "swans-at-dusk-2" {
		t.Fatalf("keys %q %q", a.Key, b.Key)
	}
	if _, err := s.UpdateNode(b.ID, NodeInput{Slug: ptr("swans-at-dusk")}, 0); !IsValidation(err) {
		t.Fatalf("slug collided with a key: %v", err)
	}
	if _, err := s.UpdateNode(a.ID, NodeInput{Slug: ptr("projects")}, 0); !IsValidation(err) {
		t.Fatal("reserved slug accepted")
	}
	a, err := s.UpdateNode(a.ID, NodeInput{Slug: ptr("dusk")}, 0)
	if err != nil {
		t.Fatal(err)
	}
	a, err = s.UpdateNode(a.ID, NodeInput{Slug: ptr("evening")}, 0)
	if err != nil || len(a.Aliases) != 1 || a.Aliases[0] != "dusk" {
		t.Fatalf("aliases %v %v", a.Aliases, err)
	}
	for _, ref := range []string{a.ID, "swans-at-dusk", "evening", "dusk"} {
		got, err := s.ResolveNode(ref)
		if err != nil || got.ID != a.ID {
			t.Fatalf("resolve %q: %v %v", ref, got.ID, err)
		}
	}
	// An alias stays reserved for its node.
	if _, err := s.UpdateNode(b.ID, NodeInput{Slug: ptr("dusk")}, 0); !IsValidation(err) {
		t.Fatal("another node took an alias")
	}
	// The original node can take its alias back.
	if a, err = s.UpdateNode(a.ID, NodeInput{Slug: ptr("dusk")}, 0); err != nil || a.Slug != "dusk" {
		t.Fatal(err)
	}
}

func TestAttributesFollowKind(t *testing.T) {
	s := open(t)
	if _, err := s.CreateNode(NodeInput{Kind: "article", Attributes: &Attributes{Layout: "triptych"}}); !IsValidation(err) {
		t.Fatal("artifact layout accepted on an article")
	}
	p := mustNode(t, s, NodeInput{Kind: "project", Form: ptr("photographic"), Title: ptr("p")})
	if p.Attributes.Views == nil || p.Attributes.Views.Default != "slideshow" {
		t.Fatalf("default view %+v", p.Attributes.Views)
	}
	if _, err := s.UpdateNode(p.ID, NodeInput{Attributes: &Attributes{Views: &Views{Default: "carousel"}}}, 0); !IsValidation(err) {
		t.Fatal("unknown view accepted")
	}
	app := mustNode(t, s, NodeInput{Kind: "application", Title: ptr("a"), Attributes: &Attributes{URL: "https://x.example"}})
	if app.Attributes.Status == nil || app.Attributes.Status.State != "unknown" {
		t.Fatal("application status should start unknown")
	}
	if _, err := s.CreateNode(NodeInput{Kind: "exhibition", Attributes: &Attributes{StartsAt: "2026-05-01", EndsAt: "2026-04-01"}}); !IsValidation(err) {
		t.Fatal("backwards exhibition accepted")
	}
}

func TestContentsSpreadsAndCycles(t *testing.T) {
	s := open(t)
	seq := mustNode(t, s, NodeInput{Kind: "project", Form: ptr("photographic"), Title: ptr("seq")})
	var photos []Node
	for i, sha := range []string{"a1", "a2", "a3", "a4", "a5"} {
		photos = append(photos, photo(t, s, "p"+string(rune('1'+i)), strings.Repeat(sha, 32)))
	}
	items := []ContentItem{
		{Target: photos[0].ID, Context: json.RawMessage(`{"note":"pair"}`)},
		{Target: photos[1].Key, Joined: true},
		{Target: photos[2].ID},
		{Target: photos[3].ID, Joined: true},
		{Target: photos[4].ID, Joined: true},
	}
	edges, err := s.SetContents(seq.ID, items)
	if err != nil || len(edges) != 5 || !edges[1].Joined || edges[1].Target != photos[1].ID {
		t.Fatalf("contents %+v %v", edges, err)
	}
	if _, err := s.SetContents(seq.ID, []ContentItem{{Target: photos[0].ID, Joined: true}}); !IsValidation(err) {
		t.Fatal("first item joined")
	}
	four := append(items[:0:0], items...)
	four = append(four, ContentItem{Target: photos[0].ID, Joined: true})
	if _, err := s.SetContents(seq.ID, four); !IsValidation(err) {
		t.Fatal("a four-photograph spread was accepted")
	}
	if _, err := s.SetContents(seq.ID, []ContentItem{{Target: photos[0].ID, Context: json.RawMessage(`{"colour":"red"}`)}}); !IsValidation(err) {
		t.Fatal("unknown context key accepted")
	}
	doc := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("doc")})
	if _, err := s.SetContents(seq.ID, []ContentItem{{Target: doc.ID}}); !IsValidation(err) {
		t.Fatal("photographic project took a project")
	}
	inner := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("inner")})
	if _, err := s.SetContents(doc.ID, []ContentItem{{Target: inner.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetContents(inner.ID, []ContentItem{{Target: doc.ID}}); !IsValidation(err) {
		t.Fatal("cycle accepted")
	}
	// Changing form refuses what the new form can't hold.
	if _, err := s.UpdateNode(doc.ID, NodeInput{Form: ptr("photographic")}, 0); !IsValidation(err) {
		t.Fatal("form change kept a contained project")
	}
}

func TestEdgesLabelsAndReferences(t *testing.T) {
	s := open(t)
	a := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("alpha")})
	b := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("beta")})
	if _, err := s.CreateEdge(EdgeInput{Source: a.ID, Target: b.ID, Kind: "references"}); !IsValidation(err) {
		t.Fatal("hand-authored reference accepted")
	}
	e, err := s.CreateEdge(EdgeInput{Source: a.Key, Target: b.Key, Kind: "relates", Label: "haunts", Directed: true})
	if err != nil || !e.Directed || e.Label != "haunts" {
		t.Fatal(e, err)
	}
	p, _ := s.CreateEdge(EdgeInput{Source: a.ID, Target: b.ID, Kind: "precedes"})
	if !p.Directed {
		t.Fatal("precedes must be directed")
	}
	if _, err := s.CreateEdge(EdgeInput{Source: a.ID, Target: b.ID, Kind: "relates", Label: "haunts"}); !IsValidation(err) {
		t.Fatal("duplicate edge accepted")
	}
	s.CreateEdge(EdgeInput{Source: b.ID, Target: a.ID, Kind: "relates", Label: "echoes"})
	if n, err := s.RenameLabel("relates", "echoes", "haunts"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	labels, _ := s.Labels()
	if len(labels) != 1 || labels[0].Count != 2 {
		t.Fatalf("labels %+v", labels)
	}
	// References follow the text and never replace authored edges.
	if _, err := s.UpdateNode(a.ID, NodeInput{Body: ptr("see [[project:beta|the other]] and [[project:missing]]")}, 0); err != nil {
		t.Fatal(err)
	}
	edges, _ := s.EdgesOf(a.ID)
	var refs, authored int
	for _, e := range edges {
		if e.Kind == "references" && e.Derived {
			refs++
		} else if e.Source == a.ID {
			authored++
		}
	}
	if refs != 1 || authored != 2 {
		t.Fatalf("refs %d authored %d: %+v", refs, authored, edges)
	}
	if err := s.DeleteEdge(edges[0].ID); err == nil && edges[0].Derived {
		t.Fatal("derived edge deleted by hand")
	}
	s.UpdateNode(a.ID, NodeInput{Body: ptr("no references now")}, 0)
	edges, _ = s.EdgesOf(a.ID)
	for _, e := range edges {
		if e.Kind == "references" {
			t.Fatal("stale reference kept")
		}
	}
}

func TestRevisionsPublishAndWorkingCopy(t *testing.T) {
	s := open(t)
	art := mustNode(t, s, NodeInput{Kind: "article", Title: ptr("Essay")})
	if _, err := s.Publish(art.ID); !IsValidation(err) {
		t.Fatal("empty article published")
	}
	art, _ = s.UpdateNode(art.ID, NodeInput{Body: ptr("first words")}, 0)
	if _, err := s.UpdateNode(art.ID, NodeInput{Body: ptr("x")}, art.Revision-1); !errors.Is(err, ErrConflict) {
		t.Fatal("stale revision accepted")
	}
	art, err := s.Publish(art.ID)
	if err != nil || art.Lifecycle != "published" || art.WorkingChanges || art.PublishedAt == nil {
		t.Fatal(art, err)
	}
	art, _ = s.UpdateNode(art.ID, NodeInput{Body: ptr("second thoughts")}, 0)
	if !art.WorkingChanges {
		t.Fatal("edit after publishing should be a working change")
	}
	pub, err := s.GetPublished(art.ID)
	if err != nil || pub.Content.Body != "first words" {
		t.Fatalf("witness copy moved: %q %v", pub.Content.Body, err)
	}
	// Saving the same content records no new revision.
	before := art.Revision
	art, _ = s.UpdateNode(art.ID, NodeInput{Body: ptr("second thoughts")}, 0)
	if art.Revision != before {
		t.Fatal("no-op save made a revision")
	}
	revs, _ := s.Revisions(art.ID)
	var published int64
	for _, r := range revs {
		if r.Published {
			published = r.Number
		}
	}
	if published == 0 {
		t.Fatal("published revision not marked")
	}
	art, err = s.RestoreRevision(art.ID, published)
	if err != nil || art.Body != "first words" || art.Revision <= before {
		t.Fatal(art.Body, err)
	}
	art, _ = s.Unpublish(art.ID)
	if art.Lifecycle != "draft" {
		t.Fatal("unpublish")
	}
	if _, err := s.GetPublished(art.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("witness copy kept after unpublishing")
	}
}

func TestPhotographsReachTheWitnessThroughPublishedNodes(t *testing.T) {
	s := open(t)
	sha := strings.Repeat("ab", 32)
	p := photo(t, s, "dusk", sha)
	if _, err := s.Publish(p.ID); !IsValidation(err) {
		t.Fatal("photograph published on its own")
	}
	seq := mustNode(t, s, NodeInput{Kind: "project", Form: ptr("photographic"), Title: ptr("seq")})
	s.SetContents(seq.ID, []ContentItem{{Target: p.ID}})
	if showers, _ := s.MaterialShowers(sha); len(showers) != 0 {
		t.Fatal("unpublished sequence shows its photograph")
	}
	s.Publish(seq.ID)
	if showers, _ := s.MaterialShowers(sha); len(showers) != 1 || showers[0] != seq.ID {
		t.Fatalf("showers %v", showers)
	}
	// Replacing the photograph's subject moves the reach with it (photographs are live).
	other := strings.Repeat("cd", 32)
	material(t, s, other, "image/png")
	s.SetLinks(p.ID, []LinkInput{{Role: "subject", SHA: other}})
	if showers, _ := s.MaterialShowers(other); len(showers) != 1 {
		t.Fatal("new subject not reachable")
	}
	if err := s.DeleteMaterial(other); !IsValidation(err) {
		t.Fatal("linked material deleted")
	}
	// Artifacts lock their own links in the snapshot.
	art := mustNode(t, s, NodeInput{Kind: "artifact", Form: ptr("audio"), Title: ptr("song")})
	material(t, s, strings.Repeat("ef", 32), "audio/mpeg")
	if _, err := s.SetLinks(art.ID, []LinkInput{{Role: "subject", SHA: sha}}); !IsValidation(err) {
		t.Fatal("audio artifact took a subject")
	}
	s.SetLinks(art.ID, []LinkInput{{Role: "audio", SHA: strings.Repeat("ef", 32)}})
	s.Publish(art.ID)
	s.SetLinks(art.ID, nil)
	if showers, _ := s.MaterialShowers(strings.Repeat("ef", 32)); len(showers) != 1 {
		t.Fatal("published snapshot lost its audio")
	}
	if err := s.DeleteMaterial(strings.Repeat("ef", 32)); !IsValidation(err) {
		t.Fatal("material of a published snapshot deleted")
	}
}

func TestSchedules(t *testing.T) {
	s := open(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	soon := now.Add(time.Hour)
	later := now.Add(48 * time.Hour)
	doc := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("timed")})
	s.UpdateNode(doc.ID, NodeInput{PublishAt: ptr(&soon), UnpublishAt: ptr(&later)}, 0)
	if changed, _ := s.ApplySchedules(); len(changed) != 0 {
		t.Fatal("published early")
	}
	now = now.Add(2 * time.Hour)
	if changed, _ := s.ApplySchedules(); len(changed) != 1 {
		t.Fatal("not published on time")
	}
	if n, _ := s.GetNode(doc.ID); n.Lifecycle != "published" || n.PublishAt != nil {
		t.Fatal(n.Lifecycle)
	}
	now = now.Add(72 * time.Hour)
	s.ApplySchedules()
	if n, _ := s.GetNode(doc.ID); n.Lifecycle != "archived" {
		t.Fatal("not archived on time")
	}
	// A schedule that can't publish is dropped, not retried forever.
	empty := mustNode(t, s, NodeInput{Kind: "article", Title: ptr("empty")})
	past := now.Add(-time.Minute)
	s.UpdateNode(empty.ID, NodeInput{PublishAt: ptr(&past)}, 0)
	s.ApplySchedules()
	if n, _ := s.GetNode(empty.ID); n.Lifecycle != "draft" || n.PublishAt != nil {
		t.Fatal("failed schedule kept")
	}
}

func TestReviewLinks(t *testing.T) {
	s := open(t)
	n := mustNode(t, s, NodeInput{Kind: "project", Title: ptr("secret")})
	l, err := s.CreateReviewLink(n.ID, "for k", "hash1", s.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if id, err := s.ReviewTokenNode("hash1"); err != nil || id != n.ID {
		t.Fatal(id, err)
	}
	s.RevokeReviewLink(n.ID, l.ID)
	if _, err := s.ReviewTokenNode("hash1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("revoked token still works")
	}
}
