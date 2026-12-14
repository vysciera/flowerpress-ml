package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"neworigami/internal/backup"
	"neworigami/internal/store"
)

// Operations are owner-started jobs that may take longer than a request:
// database maintenance, repair, restore rehearsals and imports. One runs at a
// time; the page polls GET /api/operations. The last result of each kind is
// kept in settings, so it survives a restart.

// Operation is one run.
type Operation struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Label      string     `json:"label,omitempty"`
	Status     string     `json:"status"` // running, ok, attention, failed
	Step       string     `json:"step,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Result     any        `json:"result,omitempty"`
	Error      string     `json:"error,omitempty"`
}

var operationKinds = []string{"maintenance", "repair", "rehearsal"}

type operations struct {
	mu         sync.Mutex
	current    *Operation
	lastImport *Operation // not kept in settings: an import replaces them
}

// opFunc does the work. It reports progress through step and returns its
// result, whether the result needs the owner's attention, and any failure.
type opFunc func(ctx context.Context, step func(string)) (result any, attention bool, err error)

var errBusy = fail(http.StatusConflict, "another operation is running; wait for it to finish")

// startOperation runs fn in the background unless another operation is
// running. cleanup, if any, runs when fn returns.
func (s *Server) startOperation(kind, label, ip string, fn opFunc, cleanup func()) (Operation, error) {
	s.ops.mu.Lock()
	defer s.ops.mu.Unlock()
	if s.ops.current != nil {
		if cleanup != nil {
			cleanup()
		}
		return Operation{}, errBusy
	}
	op := &Operation{ID: fmt.Sprintf("%s-%d", kind, time.Now().UnixMilli()), Kind: kind, Label: label, Status: "running", StartedAt: s.store.Now()}
	s.ops.current = op
	snapshot := *op
	go func() {
		step := func(text string) {
			s.ops.mu.Lock()
			op.Step = text
			s.ops.mu.Unlock()
		}
		var result any
		var attention bool
		var err error
		func() {
			defer func() {
				if v := recover(); v != nil {
					err = fmt.Errorf("the operation stopped unexpectedly: %v", v)
				}
			}()
			result, attention, err = fn(s.opCtx, step)
		}()
		if cleanup != nil {
			cleanup()
		}
		s.ops.mu.Lock()
		now := s.store.Now()
		op.FinishedAt, op.Result, op.Step = &now, result, ""
		switch {
		case err != nil:
			op.Status, op.Error = "failed", err.Error()
		case attention:
			op.Status = "attention"
		default:
			op.Status = "ok"
		}
		done := *op
		s.ops.mu.Unlock()
		// Saved before the operation stops being current, so a poll never
		// sees it finished without its result.
		if kind != "import" {
			_ = s.store.PutSetting("operation."+kind, done)
		}
		s.ops.mu.Lock()
		s.ops.current = nil
		if kind == "import" {
			s.ops.lastImport = &done
		}
		s.ops.mu.Unlock()
		s.store.Audit("operation."+kind, label, done.Status, ip)
		if err != nil {
			s.log.Warn("operation failed", "kind", kind, "label", label, "error", err)
		}
	}()
	return snapshot, nil
}

// listOperations returns the running operation and the last of each kind.
func (s *Server) listOperations(w http.ResponseWriter, r *http.Request) (any, error) {
	s.ops.mu.Lock()
	var current *Operation
	if s.ops.current != nil {
		c := *s.ops.current
		current = &c
	}
	s.ops.mu.Unlock()
	last := map[string]*Operation{}
	for _, kind := range operationKinds {
		var op Operation
		if err := s.store.GetSetting("operation."+kind, &op); err == nil && op.ID != "" {
			last[kind] = &op
		}
	}
	return map[string]any{"current": current, "last": last, "database": s.store.DatabaseStatus(),
		"maintenance_operations": store.MaintenanceOperations}, nil
}

func accepted(op Operation) any { return acceptedOp{op} }

type acceptedOp struct{ Operation }

// --- database maintenance ----------------------------------------------------

func (s *Server) startMaintenance(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Operation string `json:"operation"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains(store.MaintenanceOperations, in.Operation) {
		return nil, fail(http.StatusUnprocessableEntity, "unknown maintenance operation")
	}
	op, err := s.startOperation("maintenance", in.Operation, s.clientIP(r), func(ctx context.Context, step func(string)) (any, bool, error) {
		step(in.Operation)
		res, err := s.store.Maintain(in.Operation)
		return res, len(res.Problems) > 0, err
	}, nil)
	if err != nil {
		return nil, err
	}
	return accepted(op), nil
}

// --- repair ------------------------------------------------------------------

// RepairReport is what a repair found and did.
type RepairReport struct {
	Checked             int      `json:"checked"`
	Verified            bool     `json:"verified"` // originals were hashed, not only looked for
	RestoredOriginals   []string `json:"restored_originals"`
	DamagedOriginals    []string `json:"damaged_originals"`
	Unrecoverable       []string `json:"unrecoverable"`
	RenditionsRequeued  []string `json:"renditions_requeued"`
	ReferencesBefore    int      `json:"references_before"`
	ReferencesAfter     int      `json:"references_after"`
	TempRemoved         int      `json:"temp_removed"`
	SnapshotsConsulted  int      `json:"snapshots_consulted"`
	UnrecoverableTitles []string `json:"unrecoverable_titles,omitempty"`
}

func (s *Server) startRepair(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Verify bool `json:"verify"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	label := "quick"
	if in.Verify {
		label = "verify originals"
	}
	op, err := s.startOperation("repair", label, s.clientIP(r), func(ctx context.Context, step func(string)) (any, bool, error) {
		rep, err := s.repair(ctx, in.Verify, step)
		return rep, len(rep.Unrecoverable) > 0, err
	}, nil)
	if err != nil {
		return nil, err
	}
	return accepted(op), nil
}

// repair puts back what can be put back:
//   - missing (or, with verify, damaged) originals, from any snapshot that
//     still holds a good copy; damaged files are moved to damaged/;
//   - renditions whose files are gone, or that failed or stalled;
//   - the references edges derived from text;
//   - upload leftovers older than an hour.
func (s *Server) repair(ctx context.Context, verify bool, step func(string)) (RepairReport, error) {
	rep := RepairReport{Verified: verify, RestoredOriginals: []string{}, DamagedOriginals: []string{},
		Unrecoverable: []string{}, RenditionsRequeued: []string{}}
	materials, err := s.store.ListMaterials()
	if err != nil {
		return rep, err
	}
	snapshots, _ := backup.List(s.backupDir())
	rep.SnapshotsConsulted = len(snapshots)
	fromSnapshots := func(sha string) bool {
		for _, b := range snapshots {
			p := filepath.Join(s.backupDir(), b.Name, "objects", sha[:2], sha[2:])
			if _, err := os.Stat(p); err != nil {
				continue
			}
			if s.lib.Adopt(p, sha) == nil {
				return true
			}
		}
		return false
	}
	for i, m := range materials {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		step(fmt.Sprintf("originals %d of %d", i+1, len(materials)))
		rep.Checked++
		present := s.lib.Has(m.SHA)
		if present && verify {
			if ok, err := s.lib.Verify(m.SHA); err == nil && !ok {
				if _, err := s.lib.SetAside(m.SHA); err == nil {
					rep.DamagedOriginals = append(rep.DamagedOriginals, m.SHA)
					present = false
				}
			}
		}
		if present {
			continue
		}
		if fromSnapshots(m.SHA) {
			rep.RestoredOriginals = append(rep.RestoredOriginals, m.SHA)
			continue
		}
		rep.Unrecoverable = append(rep.Unrecoverable, m.SHA)
		title := m.Title
		if title == "" {
			title = m.OriginalName
		}
		rep.UnrecoverableTitles = append(rep.UnrecoverableTitles, title)
	}

	step("renditions")
	queued, err := s.store.QueuedRenders(3)
	if err != nil {
		return rep, err
	}
	for _, m := range materials {
		if !needsRenditions(m.MIME) || !s.lib.Has(m.SHA) || queued[m.SHA] {
			continue
		}
		need := len(m.Renditions) == 0 || slices.Contains(rep.DamagedOriginals, m.SHA)
		for _, rd := range m.Renditions {
			switch rd.Status {
			case "ready":
				if !s.lib.HasRendition(m.SHA, rd.Name, rd.Ext) {
					need = true
				}
			case "failed", "pending":
				need = true
			}
		}
		if need {
			rep.RenditionsRequeued = append(rep.RenditionsRequeued, m.SHA)
		}
	}
	if err := s.store.RequeueRenders(rep.RenditionsRequeued); err != nil {
		return rep, err
	}
	if len(rep.RenditionsRequeued) > 0 {
		s.nudge()
	}

	step("references")
	if rep.ReferencesBefore, rep.ReferencesAfter, err = s.store.RebuildReferences(); err != nil {
		return rep, err
	}
	step("leftovers")
	rep.TempRemoved = s.lib.CleanStaleTemp(time.Hour)
	return rep, nil
}
