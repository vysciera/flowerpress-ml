// Package archive writes and reads export ZIPs, rehearses restores, and
// imports an export into an archive that has no owner yet.
//
// An export ZIP holds flowerpress.db, objects/ab/cdef… (every original, named
// by its SHA-256) and manifest.json. Renditions are never exported; they are
// rebuilt from the originals.
package archive

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"neworigami/internal/backup"
	"neworigami/internal/media"
	"neworigami/internal/sqlite"
	"neworigami/internal/store"
)

// Report is what a rehearsal or an import found.
type Report struct {
	Source         string        `json:"source"`
	Kind           string        `json:"kind"` // snapshot or export
	CreatedAt      *time.Time    `json:"created_at,omitempty"`
	SchemaFrom     int           `json:"schema_from"`
	Schema         int           `json:"schema"`
	Summary        store.Summary `json:"summary"`
	Objects        int           `json:"objects"`
	ObjectBytes    int64         `json:"object_bytes"`
	MissingObjects []string      `json:"missing_objects"`
	DamagedObjects []string      `json:"damaged_objects"`
	Problems       []string      `json:"problems"`
	Seconds        float64       `json:"seconds"`
	Restorable     bool          `json:"restorable"`
}

func newReport(source, kind string) Report {
	return Report{Source: source, Kind: kind, MissingObjects: []string{}, DamagedObjects: []string{}, Problems: []string{}}
}

func (r *Report) problem(format string, args ...any) {
	if len(r.Problems) < 50 {
		r.Problems = append(r.Problems, fmt.Sprintf(format, args...))
	}
}

// Step reports progress; nil is allowed.
type Step func(string)

func (s Step) say(format string, args ...any) {
	if s != nil {
		s(fmt.Sprintf(format, args...))
	}
}

// --- writing -----------------------------------------------------------------

// WriteExport writes an export ZIP of st and lib to w. scratch is a directory
// for the database copy.
func WriteExport(w io.Writer, st *store.Store, lib *media.Library, scratch string) error {
	tmp, err := os.MkdirTemp(scratch, ".export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	db := filepath.Join(tmp, "flowerpress.db")
	if err := st.DB().Backup(db); err != nil {
		return err
	}
	dbSum, _, err := media.HashFile(db)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	add := func(name, path string, method uint16) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		out, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: info.ModTime()})
		if err != nil {
			return err
		}
		_, err = io.Copy(out, f)
		return err
	}
	if err := add("flowerpress.db", db, zip.Deflate); err != nil {
		return err
	}
	objects, err := lib.Objects()
	if err != nil {
		return err
	}
	sort.Strings(objects)
	for _, sha := range objects {
		f, err := lib.Open(sha)
		if err != nil {
			return err
		}
		path := f.Name()
		f.Close()
		if err := add("objects/"+sha[:2]+"/"+sha[2:], path, zip.Store); err != nil {
			return err
		}
	}
	m := backup.Manifest{Format: 1, CreatedAt: st.Now(), Schema: st.SchemaVersion(), Database: dbSum, Objects: objects}
	raw, _ := json.MarshalIndent(m, "", "  ")
	out, err := zw.Create("manifest.json")
	if err != nil {
		return err
	}
	if _, err := out.Write(raw); err != nil {
		return err
	}
	return zw.Close()
}

// --- reading -----------------------------------------------------------------

var objectEntry = regexp.MustCompile(`^objects/([0-9a-f]{2})/([0-9a-f]{62})$`)

// FreeBytes reports the space available to unprivileged writers at path.
func FreeBytes(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// Unpack extracts an export ZIP into dest (dest/flowerpress.db and
// dest/objects/…), hashing every object against its name. Damaged objects
// aren't kept; objects the manifest names but the ZIP lacks are missing.
func Unpack(zipPath, dest string, rep *Report, step Step) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("this isn't a ZIP file: %w", err)
	}
	defer zr.Close()
	var need int64
	var db, manifest *zip.File
	var objects []*zip.File
	for _, f := range zr.File {
		switch {
		case strings.HasSuffix(f.Name, "/"):
			continue
		case f.Name == "flowerpress.db":
			db = f
		case f.Name == "manifest.json":
			manifest = f
		case objectEntry.MatchString(f.Name):
			objects = append(objects, f)
		default:
			return fmt.Errorf("unexpected entry %q: this isn't a Flowerpress export", f.Name)
		}
		need += int64(f.UncompressedSize64)
	}
	if db == nil {
		return errors.New("the ZIP has no flowerpress.db: this isn't a Flowerpress export (v81 site archives can't be imported)")
	}
	if free, err := FreeBytes(dest); err == nil && free < need+need/20 {
		return fmt.Errorf("not enough disk space: the export needs %d MB, %d MB are free", need>>20, free>>20)
	}
	var m backup.Manifest
	if manifest != nil {
		raw, err := readAll(manifest, 1<<26)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("manifest: %w", err)
		}
		rep.CreatedAt = &m.CreatedAt
	} else {
		rep.problem("the export has no manifest (made before manifests were added); its completeness can't be checked against one")
	}
	step.say("database")
	sum, err := extract(db, filepath.Join(dest, "flowerpress.db"))
	if err != nil {
		return err
	}
	if manifest != nil && sum != m.Database {
		return errors.New("the database in the export doesn't match its checksum")
	}
	present := map[string]bool{}
	for i, f := range objects {
		if i%25 == 0 {
			step.say("originals %d of %d", i+1, len(objects))
		}
		parts := objectEntry.FindStringSubmatch(f.Name)
		sha := parts[1] + parts[2]
		target := filepath.Join(dest, "objects", parts[1], parts[2])
		got, err := extract(f, target)
		if err != nil {
			return err
		}
		if got != sha {
			os.Remove(target)
			rep.DamagedObjects = append(rep.DamagedObjects, sha)
			continue
		}
		present[sha] = true
		rep.Objects++
		rep.ObjectBytes += int64(f.UncompressedSize64)
	}
	for _, sha := range m.Objects {
		if !present[sha] && !contains(rep.DamagedObjects, sha) {
			rep.MissingObjects = append(rep.MissingObjects, sha)
		}
	}
	return nil
}

func readAll(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

// extract writes one entry and returns its SHA-256.
func extract(f *zip.File, target string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), rc)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", f.Name, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// --- checking ------------------------------------------------------------------

// Inspect opens the database at dbPath (a scratch copy: it is migrated in
// place) and checks it against the originals in objectsDir: integrity,
// foreign keys, an owner, and an original for every material.
func Inspect(dbPath, objectsDir string, rep *Report, step Step) error {
	step.say("database checks")
	raw, err := sqlite.Open(dbPath)
	if err != nil {
		return err
	}
	if row, err := raw.QueryRow(`PRAGMA user_version`); err == nil {
		v, _ := row[0].(int64)
		rep.SchemaFrom = int(v)
	}
	raw.Close()
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("this version can't open the database: %w", err)
	}
	defer st.Close()
	rep.Schema = st.SchemaVersion()
	check, err := st.Maintain("check")
	if err != nil {
		return err
	}
	for _, p := range check.Problems {
		rep.problem("database: %s", p)
	}
	if rep.Summary, err = st.Summary(); err != nil {
		return err
	}
	if rep.Summary.Owner == "" {
		rep.problem("the archive has no owner")
	}
	shas, err := st.MaterialSHAs()
	if err != nil {
		return err
	}
	step.say("originals for %d materials", len(shas))
	for _, sha := range shas {
		if _, err := os.Stat(filepath.Join(objectsDir, sha[:2], sha[2:])); err != nil && !contains(rep.MissingObjects, sha) && !contains(rep.DamagedObjects, sha) {
			rep.MissingObjects = append(rep.MissingObjects, sha)
		}
	}
	if n := len(rep.MissingObjects); n > 0 {
		rep.problem("%d original(s) are missing", n)
	}
	if n := len(rep.DamagedObjects); n > 0 {
		rep.problem("%d original(s) are damaged", n)
	}
	return nil
}

func finish(rep *Report, started time.Time, err error) (Report, error) {
	rep.Seconds = time.Since(started).Round(10 * time.Millisecond).Seconds()
	if err != nil {
		rep.problem("%s", err.Error())
	}
	// A missing manifest is worth saying but doesn't stop a restore.
	rep.Restorable = err == nil && rep.Summary.Owner != "" && len(rep.MissingObjects) == 0 &&
		len(rep.DamagedObjects) == 0 && onlyManifestNote(rep.Problems)
	return *rep, err
}

func onlyManifestNote(problems []string) bool {
	for _, p := range problems {
		if !strings.Contains(p, "has no manifest") {
			return false
		}
	}
	return true
}

// --- rehearsals ----------------------------------------------------------------

// RehearseSnapshot restores a snapshot into scratch without touching the
// live archive: verify every checksum, open a copy of its database with this
// version, and check it against its originals.
func RehearseSnapshot(snapshot, scratch string, step Step) (Report, error) {
	started := time.Now()
	rep := newReport(filepath.Base(snapshot), "snapshot")
	step.say("checksums")
	m, err := backup.Verify(snapshot)
	if err != nil {
		return finish(&rep, started, fmt.Errorf("verify: %w", err))
	}
	rep.CreatedAt, rep.Objects = &m.CreatedAt, len(m.Objects)
	for _, sha := range m.Objects {
		if info, err := os.Stat(filepath.Join(snapshot, "objects", sha[:2], sha[2:])); err == nil {
			rep.ObjectBytes += info.Size()
		}
	}
	dir, err := os.MkdirTemp(scratch, "rehearsal-*")
	if err != nil {
		return finish(&rep, started, err)
	}
	defer os.RemoveAll(dir)
	db := filepath.Join(dir, "flowerpress.db")
	if err := copyFile(filepath.Join(snapshot, "flowerpress.db"), db); err != nil {
		return finish(&rep, started, err)
	}
	return finish(&rep, started, Inspect(db, filepath.Join(snapshot, "objects"), &rep, step))
}

// RehearseExport unpacks an export ZIP into scratch and checks it as an
// import would, then throws the copy away.
func RehearseExport(zipPath, name, scratch string, step Step) (Report, error) {
	started := time.Now()
	rep := newReport(name, "export")
	dir, err := os.MkdirTemp(scratch, "rehearsal-*")
	if err != nil {
		return finish(&rep, started, err)
	}
	defer os.RemoveAll(dir)
	if err := Unpack(zipPath, dir, &rep, step); err != nil {
		return finish(&rep, started, err)
	}
	return finish(&rep, started, Inspect(filepath.Join(dir, "flowerpress.db"), filepath.Join(dir, "objects"), &rep, step))
}

// --- import --------------------------------------------------------------------

// ErrNotRestorable means the export failed its checks; the report says why.
var ErrNotRestorable = errors.New("the export failed its checks; nothing was imported")

// Import fills an archive that has no owner yet from an export ZIP: unpack
// and check it in scratch (on the same disk as the library, so originals move
// by hard link), then copy the database in and adopt the originals. The
// owner, with their password, comes from the export.
func Import(st *store.Store, lib *media.Library, zipPath, name, scratch string, step Step) (Report, error) {
	started := time.Now()
	rep := newReport(name, "export")
	if st.HasOwner() {
		return finish(&rep, started, store.ErrHasOwner)
	}
	dir, err := os.MkdirTemp(scratch, "import-*")
	if err != nil {
		return finish(&rep, started, err)
	}
	defer os.RemoveAll(dir)
	if err := Unpack(zipPath, dir, &rep, step); err != nil {
		return finish(&rep, started, err)
	}
	db := filepath.Join(dir, "flowerpress.db")
	if err := Inspect(db, filepath.Join(dir, "objects"), &rep, step); err != nil {
		return finish(&rep, started, err)
	}
	if r, _ := finish(&rep, started, nil); !r.Restorable {
		return r, ErrNotRestorable
	}
	step.say("originals into the library")
	for i, sha := range listObjects(filepath.Join(dir, "objects")) {
		if i%25 == 0 {
			step.say("originals into the library: %d", i+1)
		}
		if err := lib.AdoptChecked(filepath.Join(dir, "objects", sha[:2], sha[2:]), sha); err != nil {
			return finish(&rep, started, fmt.Errorf("original %s: %w", sha[:12], err))
		}
	}
	step.say("database")
	if err := st.ImportFrom(db); err != nil {
		return finish(&rep, started, err)
	}
	return finish(&rep, started, nil)
}

func listObjects(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		sha := strings.ReplaceAll(rel, string(filepath.Separator), "")
		if len(sha) == 64 {
			out = append(out, sha)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
