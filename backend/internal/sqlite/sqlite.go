// Package sqlite is a small cgo binding to the system SQLite library: one
// connection, prepared statements, transactions and the online backup API.
// It is deliberately not a database/sql driver; the store owns its one
// connection and serialises access to it.
package sqlite

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>

static int bind_text(sqlite3_stmt *s, int i, const char *p, int n) {
	return sqlite3_bind_text(s, i, p, n, SQLITE_TRANSIENT);
}
static int bind_blob(sqlite3_stmt *s, int i, const void *p, int n) {
	return sqlite3_bind_blob(s, i, p, n, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// Error is an SQLite failure with its result code.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("sqlite: %s (%d)", e.Message, e.Code) }

// IsConstraint reports a constraint violation (unique, foreign key, check).
func IsConstraint(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code&0xff == C.SQLITE_CONSTRAINT
}

// ErrNoRows is returned by QueryRow when nothing matched.
var ErrNoRows = errors.New("sqlite: no rows")

// Conn is one SQLite connection. All methods are safe for concurrent use;
// calls are serialised.
type Conn struct {
	mu sync.Mutex
	db *C.sqlite3
}

// Open opens (creating if needed) the database at path with WAL, foreign
// keys, full synchronous writes and a busy timeout.
func Open(path string) (*Conn, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var db *C.sqlite3
	flags := C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE | C.SQLITE_OPEN_FULLMUTEX
	if rc := C.sqlite3_open_v2(cpath, &db, C.int(flags), nil); rc != C.SQLITE_OK {
		err := lastError(db, rc)
		C.sqlite3_close_v2(db)
		return nil, err
	}
	c := &Conn{db: db}
	C.sqlite3_busy_timeout(db, 5000)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA synchronous=FULL",
		"PRAGMA trusted_schema=OFF",
	} {
		if err := c.Exec(pragma); err != nil {
			c.Close()
			return nil, err
		}
	}
	return c, nil
}

// Close closes the connection.
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db == nil {
		return nil
	}
	rc := C.sqlite3_close_v2(c.db)
	c.db = nil
	if rc != C.SQLITE_OK {
		return &Error{Code: int(rc), Message: "close failed"}
	}
	return nil
}

func lastError(db *C.sqlite3, rc C.int) error {
	msg := C.GoString(C.sqlite3_errstr(rc))
	if db != nil {
		msg = C.GoString(C.sqlite3_errmsg(db))
	}
	return &Error{Code: int(rc), Message: msg}
}

// Exec runs one or more statements with optional arguments (arguments bind
// to the first statement only, so pass them only with a single statement).
func (c *Conn) Exec(sql string, args ...any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.exec(sql, args...)
}

func (c *Conn) exec(sql string, args ...any) error {
	if len(args) == 0 && strings.Count(sql, ";") > 0 {
		csql := C.CString(sql)
		defer C.free(unsafe.Pointer(csql))
		var errmsg *C.char
		if rc := C.sqlite3_exec(c.db, csql, nil, nil, &errmsg); rc != C.SQLITE_OK {
			msg := C.GoString(errmsg)
			C.sqlite3_free(unsafe.Pointer(errmsg))
			return &Error{Code: int(rc), Message: msg}
		}
		return nil
	}
	stmt, err := c.prepare(sql, args)
	if err != nil {
		return err
	}
	defer stmt.close()
	for {
		more, err := stmt.step()
		if err != nil {
			return err
		}
		if !more {
			return nil
		}
	}
}

// Changes reports the rows changed by the most recent statement.
func (c *Conn) Changes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int64(C.sqlite3_changes64(c.db))
}

// Rows is the full result of a query, read eagerly. Archives here are small
// enough that streaming would only add lifetime bugs.
type Rows struct {
	Columns []string
	Values  [][]any
}

// Query runs a query and returns all rows. Values are int64, float64,
// string, []byte or nil.
func (c *Conn) Query(sql string, args ...any) (*Rows, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.query(sql, args...)
}

func (c *Conn) query(sql string, args ...any) (*Rows, error) {
	stmt, err := c.prepare(sql, args)
	if err != nil {
		return nil, err
	}
	defer stmt.close()
	n := int(C.sqlite3_column_count(stmt.s))
	rows := &Rows{Columns: make([]string, n)}
	for i := range n {
		rows.Columns[i] = C.GoString(C.sqlite3_column_name(stmt.s, C.int(i)))
	}
	for {
		more, err := stmt.step()
		if err != nil {
			return nil, err
		}
		if !more {
			return rows, nil
		}
		row := make([]any, n)
		for i := range n {
			row[i] = stmt.column(i)
		}
		rows.Values = append(rows.Values, row)
	}
}

// Scan copies one query row into dest pointers (*string, *int64, *int,
// *float64, *bool, *[]byte, *time.Time from unix milliseconds, or *any).
// NULL leaves the zero value.
func Scan(row []any, dest ...any) error {
	if len(row) != len(dest) {
		return fmt.Errorf("sqlite: scan %d columns into %d values", len(row), len(dest))
	}
	for i, v := range row {
		if err := assign(dest[i], v); err != nil {
			return fmt.Errorf("sqlite: column %d: %w", i, err)
		}
	}
	return nil
}

func assign(dest, v any) error {
	switch d := dest.(type) {
	case *any:
		*d = v
		return nil
	case *string:
		switch x := v.(type) {
		case nil:
			*d = ""
		case string:
			*d = x
		case []byte:
			*d = string(x)
		case int64:
			*d = fmt.Sprint(x)
		case float64:
			*d = fmt.Sprint(x)
		}
		return nil
	case *[]byte:
		switch x := v.(type) {
		case nil:
			*d = nil
		case []byte:
			*d = x
		case string:
			*d = []byte(x)
		default:
			return fmt.Errorf("cannot scan %T into []byte", v)
		}
		return nil
	}
	var n int64
	var f float64
	switch x := v.(type) {
	case nil:
	case int64:
		n, f = x, float64(x)
	case float64:
		n, f = int64(x), x
	default:
		return fmt.Errorf("cannot scan %T into %T", v, dest)
	}
	switch d := dest.(type) {
	case *int64:
		*d = n
	case *int:
		*d = int(n)
	case *float64:
		*d = f
	case *bool:
		*d = n != 0
	case *time.Time:
		if v == nil {
			*d = time.Time{}
		} else {
			*d = time.UnixMilli(n).UTC()
		}
	default:
		return fmt.Errorf("unsupported destination %T", dest)
	}
	return nil
}

// Tx runs fn inside an IMMEDIATE transaction on this connection, holding the
// connection for its duration. fn's error rolls back.
func (c *Conn) Tx(fn func(tx *Tx) error) (err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	tx := &Tx{c: c}
	defer func() {
		if p := recover(); p != nil {
			_ = c.exec("ROLLBACK")
			panic(p)
		}
		if err != nil {
			_ = c.exec("ROLLBACK")
			return
		}
		err = c.exec("COMMIT")
		if err != nil {
			_ = c.exec("ROLLBACK")
		}
	}()
	return fn(tx)
}

// Tx is a transaction in progress. It must not be used after Tx returns.
type Tx struct{ c *Conn }

func (t *Tx) Exec(sql string, args ...any) error           { return t.c.exec(sql, args...) }
func (t *Tx) Query(sql string, args ...any) (*Rows, error) { return t.c.query(sql, args...) }
func (t *Tx) Changes() int64                               { return int64(C.sqlite3_changes64(t.c.db)) }

// QueryRow returns the first row of a query, or ErrNoRows.
func (t *Tx) QueryRow(sql string, args ...any) ([]any, error) {
	return firstRow(t.c.query(sql, args...))
}

// QueryRow returns the first row of a query, or ErrNoRows.
func (c *Conn) QueryRow(sql string, args ...any) ([]any, error) {
	return firstRow(c.Query(sql, args...))
}

func firstRow(rows *Rows, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	if len(rows.Values) == 0 {
		return nil, ErrNoRows
	}
	return rows.Values[0], nil
}

// Backup copies the live database into a new file at path, consistently,
// while other work continues between steps.
func (c *Conn) Backup(path string) error {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var dst *C.sqlite3
	if rc := C.sqlite3_open_v2(cpath, &dst, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_CREATE, nil); rc != C.SQLITE_OK {
		err := lastError(dst, rc)
		C.sqlite3_close_v2(dst)
		return err
	}
	defer C.sqlite3_close_v2(dst)
	main := C.CString("main")
	defer C.free(unsafe.Pointer(main))
	c.mu.Lock()
	b := C.sqlite3_backup_init(dst, main, c.db, main)
	c.mu.Unlock()
	if b == nil {
		return lastError(dst, C.sqlite3_errcode(dst))
	}
	for {
		c.mu.Lock()
		rc := C.sqlite3_backup_step(b, 256)
		c.mu.Unlock()
		if rc == C.SQLITE_DONE {
			break
		}
		if rc != C.SQLITE_OK && rc != C.SQLITE_BUSY && rc != C.SQLITE_LOCKED {
			C.sqlite3_backup_finish(b)
			return lastError(dst, rc)
		}
		if rc != C.SQLITE_OK {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if rc := C.sqlite3_backup_finish(b); rc != C.SQLITE_OK {
		return lastError(dst, rc)
	}
	return nil
}

type stmt struct {
	c *Conn
	s *C.sqlite3_stmt
}

func (c *Conn) prepare(sql string, args []any) (*stmt, error) {
	if c.db == nil {
		return nil, errors.New("sqlite: connection closed")
	}
	csql := C.CString(sql)
	defer C.free(unsafe.Pointer(csql))
	var s *C.sqlite3_stmt
	if rc := C.sqlite3_prepare_v2(c.db, csql, -1, &s, nil); rc != C.SQLITE_OK {
		return nil, lastError(c.db, rc)
	}
	st := &stmt{c: c, s: s}
	if want := int(C.sqlite3_bind_parameter_count(s)); want != len(args) {
		st.close()
		return nil, fmt.Errorf("sqlite: statement wants %d arguments, got %d: %s", want, len(args), sql)
	}
	for i, arg := range args {
		if err := st.bind(i+1, arg); err != nil {
			st.close()
			return nil, err
		}
	}
	return st, nil
}

func (st *stmt) close() { C.sqlite3_finalize(st.s) }

func (st *stmt) bind(i int, arg any) error {
	var rc C.int
	idx := C.int(i)
	switch v := arg.(type) {
	case nil:
		rc = C.sqlite3_bind_null(st.s, idx)
	case int:
		rc = C.sqlite3_bind_int64(st.s, idx, C.sqlite3_int64(v))
	case int64:
		rc = C.sqlite3_bind_int64(st.s, idx, C.sqlite3_int64(v))
	case bool:
		b := 0
		if v {
			b = 1
		}
		rc = C.sqlite3_bind_int64(st.s, idx, C.sqlite3_int64(b))
	case float64:
		rc = C.sqlite3_bind_double(st.s, idx, C.double(v))
	case string:
		cs := C.CString(v)
		rc = C.bind_text(st.s, idx, cs, C.int(len(v)))
		C.free(unsafe.Pointer(cs))
	case []byte:
		if len(v) == 0 {
			rc = C.sqlite3_bind_zeroblob(st.s, idx, 0)
		} else {
			rc = C.bind_blob(st.s, idx, unsafe.Pointer(&v[0]), C.int(len(v)))
		}
	case time.Time:
		if v.IsZero() {
			rc = C.sqlite3_bind_null(st.s, idx)
		} else {
			rc = C.sqlite3_bind_int64(st.s, idx, C.sqlite3_int64(v.UnixMilli()))
		}
	case *time.Time:
		if v == nil || v.IsZero() {
			rc = C.sqlite3_bind_null(st.s, idx)
		} else {
			rc = C.sqlite3_bind_int64(st.s, idx, C.sqlite3_int64(v.UnixMilli()))
		}
	default:
		return fmt.Errorf("sqlite: cannot bind %T", arg)
	}
	if rc != C.SQLITE_OK {
		return lastError(st.c.db, rc)
	}
	return nil
}

func (st *stmt) step() (bool, error) {
	rc := C.sqlite3_step(st.s)
	switch rc {
	case C.SQLITE_ROW:
		return true, nil
	case C.SQLITE_DONE:
		return false, nil
	default:
		return false, lastError(st.c.db, rc)
	}
}

func (st *stmt) column(i int) any {
	idx := C.int(i)
	switch C.sqlite3_column_type(st.s, idx) {
	case C.SQLITE_INTEGER:
		return int64(C.sqlite3_column_int64(st.s, idx))
	case C.SQLITE_FLOAT:
		return float64(C.sqlite3_column_double(st.s, idx))
	case C.SQLITE_TEXT:
		n := C.sqlite3_column_bytes(st.s, idx)
		return C.GoStringN((*C.char)(unsafe.Pointer(C.sqlite3_column_text(st.s, idx))), n)
	case C.SQLITE_BLOB:
		n := C.sqlite3_column_bytes(st.s, idx)
		return C.GoBytes(C.sqlite3_column_blob(st.s, idx), n)
	default:
		return nil
	}
}
