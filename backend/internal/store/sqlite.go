package store

/*
#cgo LDFLAGS: -lsqlite3
#include <stdlib.h>
#include <sqlite3.h>

static int bind_blob_transient(sqlite3_stmt *stmt, int index, const void *data, int length) {
	return sqlite3_bind_blob(stmt, index, data, length, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

type sqliteState struct {
	db   *C.sqlite3
	path string
}

func openSQLiteState(path string) (*sqliteState, error) {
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
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS app_state (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			payload BLOB NOT NULL,
			updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		"INSERT OR IGNORE INTO schema_migrations(version) VALUES (1)",
	} {
		if err := state.exec(statement); err != nil {
			state.close()
			return nil, err
		}
	}
	return state, nil
}

func (s *sqliteState) exec(statement string) error {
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

func (s *sqliteState) load() ([]byte, error) {
	query := C.CString("SELECT payload FROM app_state WHERE id = 1")
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(s.db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return nil, fmt.Errorf("prepare sqlite load: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)
	switch rc := C.sqlite3_step(stmt); rc {
	case C.SQLITE_ROW:
		length := C.sqlite3_column_bytes(stmt, 0)
		if length == 0 {
			return []byte{}, nil
		}
		return C.GoBytes(C.sqlite3_column_blob(stmt, 0), length), nil
	case C.SQLITE_DONE:
		return nil, nil
	default:
		return nil, fmt.Errorf("read sqlite state: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
}

func (s *sqliteState) save(payload []byte) (err error) {
	if err = s.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = s.exec("ROLLBACK")
		}
	}()
	query := C.CString(`INSERT INTO app_state(id, payload, updated_at)
		VALUES (1, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(id) DO UPDATE SET payload = excluded.payload, updated_at = CURRENT_TIMESTAMP`)
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(s.db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return fmt.Errorf("prepare sqlite save: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)
	var pointer unsafe.Pointer
	if len(payload) > 0 {
		pointer = unsafe.Pointer(&payload[0])
	}
	if rc := C.bind_blob_transient(stmt, 1, pointer, C.int(len(payload))); rc != C.SQLITE_OK {
		return fmt.Errorf("bind sqlite state: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	if rc := C.sqlite3_step(stmt); rc != C.SQLITE_DONE {
		return fmt.Errorf("write sqlite state: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	if err = s.exec("COMMIT"); err != nil {
		return err
	}
	return nil
}

func (s *sqliteState) quickCheck() error {
	query := C.CString("PRAGMA quick_check")
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(s.db, query, -1, &stmt, nil); rc != C.SQLITE_OK {
		return fmt.Errorf("prepare sqlite integrity check: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)
	if rc := C.sqlite3_step(stmt); rc != C.SQLITE_ROW {
		return fmt.Errorf("run sqlite integrity check: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	result := strings.TrimSpace(C.GoString((*C.char)(unsafe.Pointer(C.sqlite3_column_text(stmt, 0)))))
	if result != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", result)
	}
	return nil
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
