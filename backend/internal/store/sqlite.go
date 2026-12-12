package store

/*
#cgo LDFLAGS: -lsqlite3
#include <stdlib.h>
#include <sqlite3.h>

static int bind_blob_transient(sqlite3_stmt *stmt, int index, const void *data, int length) {
	return sqlite3_bind_blob(stmt, index, data, length, SQLITE_TRANSIENT);
}

static int bind_text_transient(sqlite3_stmt *stmt, int index, const char *data) {
	return sqlite3_bind_text(stmt, index, data, -1, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

type sqliteState struct {
	db   *C.sqlite3
	path string

	// Counters and timings make the persistence boundary observable without
	// introducing a second metrics subsystem. Store access serializes these
	// fields alongside SQLite mutations.
	fullSaveCount            int64
	incrementalSaveCount     int64
	lastIncrementalDuration  time.Duration
	maxIncrementalDuration   time.Duration
	totalIncrementalDuration time.Duration
	lastCheckpointAt         time.Time
	lastMaintenanceAt        time.Time
	lastMaintenanceOperation string

	// testFailAfter is a one-shot failure injector used only by store-package
	// regression tests. Zero disables it. The field is deliberately unexported.
	testFailAfter int64
}

func openSQLiteConnection(path string) (*sqliteState, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var db *C.sqlite3
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE | C.SQLITE_OPEN_FULLMUTEX)
	if rc := C.sqlite3_open_v2(cpath, &db, flags, nil); rc != C.SQLITE_OK {
		message := "open sqlite database"
		if db != nil {
			message = C.GoString(C.sqlite3_errmsg(db))
			C.sqlite3_close_v2(db)
		}
		return nil, fmt.Errorf("open sqlite database: %s", message)
	}
	state := &sqliteState{db: db, path: path}
	if err := os.Chmod(path, 0o600); err != nil {
		state.close()
		return nil, fmt.Errorf("secure sqlite database: %w", err)
	}
	for _, statement := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA synchronous=FULL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA wal_autocheckpoint=1000",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA cache_size=-8192",
	} {
		if err := state.exec(statement); err != nil {
			state.close()
			return nil, err
		}
	}
	return state, nil
}

// openSQLiteState opens a database connection and ensures only the current
// canonical schema. Runtime Store.Open performs the storage-format guard before
// calling this initializer so opening an old Flowerpress database never mutates
// it into a partially upgraded state.
func openSQLiteState(path string) (*sqliteState, error) {
	state, err := openSQLiteConnection(path)
	if err != nil {
		return nil, err
	}
	if err := state.ensureRelationalSchema(); err != nil {
		state.close()
		return nil, err
	}
	return state, nil
}

func (s *sqliteState) maybeInjectStatementFailure() error {
	if s == nil || s.testFailAfter <= 0 {
		return nil
	}
	s.testFailAfter--
	if s.testFailAfter == 0 {
		return errors.New("injected sqlite statement failure")
	}
	return nil
}

func (s *sqliteState) exec(statement string) error {
	if err := s.maybeInjectStatementFailure(); err != nil {
		return err
	}
	cstatement := C.CString(statement)
	defer C.free(unsafe.Pointer(cstatement))
	var message *C.char
	if rc := C.sqlite3_exec(s.db, cstatement, nil, nil, &message); rc != C.SQLITE_OK {
		text := C.GoString(message)
		C.sqlite3_free(unsafe.Pointer(message))
		return fmt.Errorf("sqlite statement failed: %s", text)
	}
	return nil
}

func bindSQLiteValue(stmt *C.sqlite3_stmt, index int, value any) error {
	var rc C.int
	switch typed := value.(type) {
	case nil:
		rc = C.sqlite3_bind_null(stmt, C.int(index))
	case string:
		text := C.CString(typed)
		defer C.free(unsafe.Pointer(text))
		rc = C.bind_text_transient(stmt, C.int(index), text)
	case []byte:
		var pointer unsafe.Pointer
		if len(typed) > 0 {
			pointer = unsafe.Pointer(&typed[0])
		}
		rc = C.bind_blob_transient(stmt, C.int(index), pointer, C.int(len(typed)))
	case int:
		rc = C.sqlite3_bind_int64(stmt, C.int(index), C.sqlite3_int64(typed))
	case int64:
		rc = C.sqlite3_bind_int64(stmt, C.int(index), C.sqlite3_int64(typed))
	case float64:
		rc = C.sqlite3_bind_double(stmt, C.int(index), C.double(typed))
	case float32:
		rc = C.sqlite3_bind_double(stmt, C.int(index), C.double(typed))
	case bool:
		if typed {
			rc = C.sqlite3_bind_int(stmt, C.int(index), 1)
		} else {
			rc = C.sqlite3_bind_int(stmt, C.int(index), 0)
		}
	case time.Time:
		text := C.CString(sqliteTime(typed))
		defer C.free(unsafe.Pointer(text))
		rc = C.bind_text_transient(stmt, C.int(index), text)
	case *time.Time:
		if typed == nil {
			rc = C.sqlite3_bind_null(stmt, C.int(index))
		} else {
			text := C.CString(sqliteTime(*typed))
			defer C.free(unsafe.Pointer(text))
			rc = C.bind_text_transient(stmt, C.int(index), text)
		}
	default:
		return fmt.Errorf("unsupported sqlite bind type %T", value)
	}
	if rc != C.SQLITE_OK {
		return fmt.Errorf("bind sqlite value %d: %s", index, C.GoString(C.sqlite3_errmsg(C.sqlite3_db_handle(stmt))))
	}
	return nil
}

func (s *sqliteState) execArgs(statement string, args ...any) error {
	if err := s.maybeInjectStatementFailure(); err != nil {
		return err
	}
	query := C.CString(statement)
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(s.db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return fmt.Errorf("prepare sqlite statement: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)
	for index, value := range args {
		if err := bindSQLiteValue(stmt, index+1, value); err != nil {
			return err
		}
	}
	if rc := C.sqlite3_step(stmt); rc != C.SQLITE_DONE {
		return fmt.Errorf("execute sqlite statement: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	return nil
}

func (s *sqliteState) queryTextRows(statement string, args ...any) ([][]*string, error) {
	query := C.CString(statement)
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(s.db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return nil, fmt.Errorf("prepare sqlite query: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)
	for index, value := range args {
		if err := bindSQLiteValue(stmt, index+1, value); err != nil {
			return nil, err
		}
	}
	columns := int(C.sqlite3_column_count(stmt))
	rows := make([][]*string, 0)
	for {
		rc := C.sqlite3_step(stmt)
		switch rc {
		case C.SQLITE_ROW:
			row := make([]*string, columns)
			for index := 0; index < columns; index++ {
				if C.sqlite3_column_type(stmt, C.int(index)) == C.SQLITE_NULL {
					continue
				}
				value := C.GoString((*C.char)(unsafe.Pointer(C.sqlite3_column_text(stmt, C.int(index)))))
				copy := value
				row[index] = &copy
			}
			rows = append(rows, row)
		case C.SQLITE_DONE:
			return rows, nil
		default:
			return nil, fmt.Errorf("query sqlite rows: %s", C.GoString(C.sqlite3_errmsg(s.db)))
		}
	}
}

func sqliteTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func parseSQLiteTime(value *string) time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*value))
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func parseSQLiteTimePtr(value *string) *time.Time {
	parsed := parseSQLiteTime(value)
	if parsed.IsZero() {
		return nil
	}
	return &parsed
}

func sqliteString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sqliteInt64(value *string) int64 {
	if value == nil {
		return 0
	}
	parsed, _ := strconv.ParseInt(*value, 10, 64)
	return parsed
}

func sqliteInt(value *string) int {
	return int(sqliteInt64(value))
}

func sqliteBool(value *string) bool {
	return sqliteInt64(value) != 0
}

func quickCheckSQLiteDB(db *C.sqlite3) error {
	query := C.CString("PRAGMA quick_check")
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return fmt.Errorf("prepare sqlite integrity check: %s", C.GoString(C.sqlite3_errmsg(db)))
	}
	defer C.sqlite3_finalize(stmt)
	if rc := C.sqlite3_step(stmt); rc != C.SQLITE_ROW {
		return fmt.Errorf("run sqlite integrity check: %s", C.GoString(C.sqlite3_errmsg(db)))
	}
	result := strings.TrimSpace(C.GoString((*C.char)(unsafe.Pointer(C.sqlite3_column_text(stmt, 0)))))
	if result != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", result)
	}
	return nil
}

func (s *sqliteState) quickCheck() error {
	return quickCheckSQLiteDB(s.db)
}

func verifySQLiteFile(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve sqlite snapshot path: %w", err)
	}
	// A SQLite online backup is a complete, immutable main-database image. Open
	// it through SQLite's immutable URI mode so verification never needs to
	// create -wal/-shm sidecars beside the staging file. This matters in the
	// production read-only container and also makes rehearsal verification
	// independent of the destination directory's journaling permissions.
	u := &url.URL{Scheme: "file", Path: absolute}
	query := u.Query()
	query.Set("immutable", "1")
	u.RawQuery = query.Encode()
	cpath := C.CString(u.String())
	defer C.free(unsafe.Pointer(cpath))
	var db *C.sqlite3
	flags := C.int(C.SQLITE_OPEN_READONLY | C.SQLITE_OPEN_FULLMUTEX | C.SQLITE_OPEN_URI)
	if rc := C.sqlite3_open_v2(cpath, &db, flags, nil); rc != C.SQLITE_OK {
		if db != nil {
			message := C.GoString(C.sqlite3_errmsg(db))
			C.sqlite3_close_v2(db)
			return fmt.Errorf("open sqlite snapshot: %s", message)
		}
		return errors.New("open sqlite snapshot")
	}
	defer C.sqlite3_close_v2(db)
	return quickCheckSQLiteDB(db)
}

func (s *sqliteState) backup(destination string) error {
	if destination == "" {
		return errors.New("backup destination is required")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	cdestination := C.CString(destination)
	defer C.free(unsafe.Pointer(cdestination))
	var target *C.sqlite3
	if rc := C.sqlite3_open_v2(cdestination, &target, C.int(C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE), nil); rc != C.SQLITE_OK {
		if target != nil {
			C.sqlite3_close_v2(target)
		}
		return errors.New("open sqlite backup destination")
	}
	defer C.sqlite3_close_v2(target)
	main := C.CString("main")
	defer C.free(unsafe.Pointer(main))
	backup := C.sqlite3_backup_init(target, main, s.db, main)
	if backup == nil {
		return fmt.Errorf("initialize sqlite backup: %s", C.GoString(C.sqlite3_errmsg(target)))
	}
	rc := C.sqlite3_backup_step(backup, -1)
	finish := C.sqlite3_backup_finish(backup)
	if rc != C.SQLITE_DONE || finish != C.SQLITE_OK {
		return fmt.Errorf("write sqlite backup: %s", C.GoString(C.sqlite3_errmsg(target)))
	}
	// Verify while the writable destination connection is still open, before
	// the file is published. Store.Backup performs a second immutable reopen
	// after this function returns to verify the bytes on disk as well.
	if err := quickCheckSQLiteDB(target); err != nil {
		return fmt.Errorf("verify sqlite backup destination: %w", err)
	}
	return nil
}

func (s *sqliteState) close() error {
	if s == nil || s.db == nil {
		return nil
	}
	if rc := C.sqlite3_close_v2(s.db); rc != C.SQLITE_OK {
		return fmt.Errorf("close sqlite database: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	s.db = nil
	return nil
}

type sqliteForeignKeyViolation struct {
	Table  string
	RowID  string
	Parent string
	FKID   string
}

func (s *sqliteState) foreignKeyViolations() ([]sqliteForeignKeyViolation, error) {
	rows, err := s.queryTextRows(`PRAGMA foreign_key_check`)
	if err != nil {
		return nil, err
	}
	out := make([]sqliteForeignKeyViolation, 0, len(rows))
	for _, row := range rows {
		if len(row) < 4 {
			continue
		}
		out = append(out, sqliteForeignKeyViolation{
			Table: sqliteString(row[0]), RowID: sqliteString(row[1]), Parent: sqliteString(row[2]), FKID: sqliteString(row[3]),
		})
	}
	return out, nil
}
