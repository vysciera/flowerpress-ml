package sqlite

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTripTxAndBackup(t *testing.T) {
	dir := t.TempDir()
	c, err := Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT UNIQUE, at INTEGER, data BLOB, f REAL); CREATE TABLE u (t_id INTEGER REFERENCES t(id));`); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(time.Now().UnixMilli()).UTC()
	if err := c.Exec(`INSERT INTO t(name, at, data, f) VALUES (?, ?, ?, ?)`, "a'b", now, []byte{0, 1, 2}, 1.5); err != nil {
		t.Fatal(err)
	}
	row, err := c.QueryRow(`SELECT id, name, at, data, f FROM t WHERE name = ?`, "a'b")
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	var name string
	var at time.Time
	var data []byte
	var f float64
	if err := Scan(row, &id, &name, &at, &data, &f); err != nil {
		t.Fatal(err)
	}
	if id != 1 || name != "a'b" || !at.Equal(now) || len(data) != 3 || f != 1.5 {
		t.Fatalf("%v %q %v %v %v", id, name, at, data, f)
	}
	err = c.Tx(func(tx *Tx) error {
		if err := tx.Exec(`INSERT INTO t(name) VALUES ('b')`); err != nil {
			return err
		}
		return errors.New("stop")
	})
	if err == nil {
		t.Fatal("tx error lost")
	}
	if row, _ := c.QueryRow(`SELECT count(*) FROM t`); row[0].(int64) != 1 {
		t.Fatal("rollback failed")
	}
	if err := c.Exec(`INSERT INTO t(name) VALUES ('a''b')`); !IsConstraint(err) {
		t.Fatalf("want constraint, got %v", err)
	}
	if err := c.Exec(`INSERT INTO u(t_id) VALUES (99)`); !IsConstraint(err) {
		t.Fatalf("foreign keys off: %v", err)
	}
	if _, err := c.QueryRow(`SELECT 1 FROM t WHERE 0`); err != ErrNoRows {
		t.Fatal(err)
	}
	if err := c.Backup(filepath.Join(dir, "b.db")); err != nil {
		t.Fatal(err)
	}
	b, err := Open(filepath.Join(dir, "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if row, _ := b.QueryRow(`SELECT name FROM t`); row[0] != "a'b" {
		t.Fatal("backup content")
	}
}
