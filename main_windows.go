package main

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

func main() {
	runtime.LockOSThread()
	runUI()
}

// The only destinations are the fixed application schemes in taskLink.
func activate(t Task) string {
	hint := "无法打开对话，请在 " + t.Source + " 搜索标题。"
	if t.Link == "" {
		return hint
	}
	dest, _ := syscall.UTF16PtrFromString(t.Link)
	verb, _ := syscall.UTF16PtrFromString("open")
	dll := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "shell32.dll"))
	open := dll.NewProc("ShellExecuteW")
	if open.Find() != nil {
		return hint
	}
	r, _, _ := open.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(dest)), 0, 0, 1)
	if r <= 32 {
		return hint
	}
	return ""
}
