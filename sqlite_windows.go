package main

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

type readDB struct{ handle uintptr }

var errSQLite = errors.New("无法只读访问本机记录")

// Load only the OS copy. Resolve all exports up front so that an unsupported
// Windows installation reports the source as unavailable instead of panicking.
var winSQLite = sync.OnceValue(func() map[string]*syscall.Proc {
	const loadLibrarySearchSystem32 = 0x800
	name, _ := syscall.UTF16PtrFromString("winsqlite3.dll")
	kernel := syscall.NewLazyDLL("kernel32.dll")
	h, _, _ := kernel.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(name)), 0, loadLibrarySearchSystem32)
	if h == 0 {
		return nil
	}
	dll := &syscall.DLL{Name: "winsqlite3.dll", Handle: syscall.Handle(h)}
	procs := make(map[string]*syscall.Proc)
	for _, fn := range []string{
		"open_v2", "db_readonly", "close", "busy_timeout", "prepare_v2",
		"stmt_readonly", "bind_parameter_count", "bind_text", "finalize",
		"column_count", "column_text", "column_bytes", "step",
	} {
		proc, err := dll.FindProc("sqlite3_" + fn)
		if err != nil {
			dll.Release()
			return nil
		}
		procs[fn] = proc
	}
	return procs
})

var copySQLiteText = syscall.NewLazyDLL("kernel32.dll").NewProc("RtlMoveMemory")

func openRead(path string) (*readDB, error) {
	const sqliteOpenReadonly = 1
	api := winSQLite()
	p, err := syscall.BytePtrFromString(path)
	if api == nil || err != nil || path == "" {
		return nil, errSQLite
	}
	d := &readDB{}
	rc, _, _ := api["open_v2"].Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&d.handle)), sqliteOpenReadonly, 0)
	if rc != 0 || d.handle == 0 {
		d.close()
		return nil, errSQLite
	}
	schema, _ := syscall.BytePtrFromString("main")
	ro, _, _ := api["db_readonly"].Call(d.handle, uintptr(unsafe.Pointer(schema)))
	rc, _, _ = api["busy_timeout"].Call(d.handle, 250)
	if ro != 1 || rc != 0 {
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
	if d != nil && d.handle != 0 {
		winSQLite()["close"].Call(d.handle)
		d.handle = 0
	}
}

func (d *readDB) query(sql string, args ...string) ([][]string, error) {
	const sqliteTransient = ^uintptr(0)
	const sqliteRow, sqliteDone = 100, 101
	api := winSQLite()
	cmd, err := syscall.BytePtrFromString(sql)
	if err != nil || d == nil || d.handle == 0 {
		return nil, errSQLite
	}
	var stmt uintptr
	rc, _, _ := api["prepare_v2"].Call(d.handle, uintptr(unsafe.Pointer(cmd)), uintptr(len(sql)), uintptr(unsafe.Pointer(&stmt)), 0)
	if rc != 0 || stmt == 0 {
		return nil, errSQLite
	}
	defer api["finalize"].Call(stmt)
	ro, _, _ := api["stmt_readonly"].Call(stmt)
	n, _, _ := api["bind_parameter_count"].Call(stmt)
	if ro == 0 || int(n) != len(args) {
		return nil, errSQLite
	}
	for i, value := range args {
		// The sqliteTransient destructor copies bytes before Call returns.
		buf := append([]byte(value), 0)
		rc, _, _ := api["bind_text"].Call(stmt, uintptr(i+1), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(value)), sqliteTransient)
		if rc != 0 {
			return nil, errSQLite
		}
	}
	cols, _, _ := api["column_count"].Call(stmt)
	var rows [][]string
	for {
		rc, _, _ := api["step"].Call(stmt)
		switch rc {
		case sqliteDone:
			return rows, nil
		case sqliteRow:
			row := make([]string, cols)
			for i := range row {
				text, _, _ := api["column_text"].Call(stmt, uintptr(i))
				if text == 0 {
					continue
				}
				size, _, _ := api["column_bytes"].Call(stmt, uintptr(i))
				if size > 0 {
					// SQLite owns text only until the next step. Copy it now.
					buf := make([]byte, size)
					copySQLiteText.Call(uintptr(unsafe.Pointer(&buf[0])), text, size)
					row[i] = string(buf)
				}
			}
			rows = append(rows, row)
		default:
			return nil, errSQLite
		}
	}
}
