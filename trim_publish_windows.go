package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func publishTrim(src, dst string) error {
	a, b := wide(src), wide(dst)
	r, _, e := kernel.NewProc("MoveFileW").Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)))
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	if r != 0 {
		return nil
	}
	if e == syscall.Errno(80) || e == syscall.Errno(183) {
		return os.ErrExist
	}
	return e
}
