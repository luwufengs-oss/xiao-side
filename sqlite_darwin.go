package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>

static int openMain(const char *path, sqlite3 **db) {
    int rc = sqlite3_open_v2(path, db, SQLITE_OPEN_READONLY, NULL);
    if (rc != SQLITE_OK || sqlite3_db_readonly(*db, "main") != 1) return SQLITE_CANTOPEN;
    return sqlite3_busy_timeout(*db, 250);
}

static int bindValue(sqlite3_stmt *s, int index, const char *v, int length) {
    return sqlite3_bind_text(s, index, v, length, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

type readDB struct{ handle *C.sqlite3 }

var errSQLite = errors.New("无法只读访问本机记录")

// Keep a single, short-lived read snapshot for one refresh.
func openRead(path string) (*readDB, error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return nil, errSQLite
	}
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	d := &readDB{}
	if C.openMain(p, &d.handle) != C.SQLITE_OK {
		d.close()
		return nil, errSQLite
	}
	for _, sql := range []string{"PRAGMA query_only=ON", "BEGIN"} {
		if _, err := d.query(sql); err != nil {
			d.close()
			return nil, errSQLite
		}
	}
	return d, nil
}

func (d *readDB) close() {
	if d != nil && d.handle != nil {
		C.sqlite3_close(d.handle)
		d.handle = nil
	}
}

func (d *readDB) query(sql string, args ...string) ([][]string, error) {
	if d == nil || d.handle == nil || strings.IndexByte(sql, 0) >= 0 {
		return nil, errSQLite
	}
	cmd := C.CString(sql)
	defer C.free(unsafe.Pointer(cmd))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(d.handle, cmd, -1, &stmt, nil) != C.SQLITE_OK || stmt == nil {
		return nil, errSQLite
	}
	defer C.sqlite3_finalize(stmt)
	if C.sqlite3_stmt_readonly(stmt) == 0 || int(C.sqlite3_bind_parameter_count(stmt)) != len(args) {
		return nil, errSQLite
	}
	for i, value := range args {
		v := C.CString(value)
		rc := C.bindValue(stmt, C.int(i+1), v, C.int(len(value)))
		C.free(unsafe.Pointer(v))
		if rc != C.SQLITE_OK {
			return nil, errSQLite
		}
	}

	cols := int(C.sqlite3_column_count(stmt))
	var rows [][]string
	for {
		switch C.sqlite3_step(stmt) {
		case C.SQLITE_DONE:
			return rows, nil
		case C.SQLITE_ROW:
			row := make([]string, cols)
			for i := range row {
				text := C.sqlite3_column_text(stmt, C.int(i))
				if text != nil {
					row[i] = C.GoStringN((*C.char)(unsafe.Pointer(text)), C.sqlite3_column_bytes(stmt, C.int(i)))
				}
			}
			rows = append(rows, row)
		default:
			return nil, errSQLite
		}
	}
}
