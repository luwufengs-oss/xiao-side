package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "包含 空格.sqlite")
	if d, err := openRead(path); err == nil {
		d.close()
		t.Fatal("opened a nonexistent database")
	} else if strings.Contains(err.Error(), path) {
		t.Fatal("leaked local path")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing database was created")
	}

	// SQLite treats a zero-length file as an empty database.
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := openRead(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	guard, err := d.query("PRAGMA query_only")
	if err != nil || len(guard) != 1 || len(guard[0]) != 1 || guard[0][0] != "1" {
		t.Fatal("read guard unavailable")
	}
	for _, value := range []string{"中文 ' ?", "", "a\x00b", "📚"} {
		rows, err := d.query("SELECT ?, NULL, 123, ? WHERE ? = '1'", value, "ok", "1")
		if err != nil || len(rows) != 1 || len(rows[0]) != 4 || rows[0][0] != value ||
			rows[0][1] != "" || rows[0][2] != "123" || rows[0][3] != "ok" {
			t.Fatalf("unexpected result: %q (%v)", rows, err)
		}
	}
	for _, q := range []string{"CREATE TABLE test (id INTEGER)", "SELECT ?", "SELECT 1 FROM missing_table", ""} {
		if _, err := d.query(q); err == nil {
			t.Fatalf("accepted invalid or mutating query %q", q)
		}
	}
	d.close()
	if _, err := d.query("SELECT 1"); err == nil {
		t.Fatal("query on closed database succeeded")
	}
	if stat, err := os.Stat(path); err != nil || stat.Size() != 0 {
		t.Fatal("database changed")
	}
}
