package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Native modal dialog template, with a Unicode EDIT control and OK/Cancel.
func renameDialog(owner uintptr, path string) (string, bool) {
	var b bytes.Buffer
	word := func(v uint16) { binary.Write(&b, binary.LittleEndian, v) }
	dword := func(v uint32) { binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) {
		v, _ := syscall.UTF16FromString(s)
		for _, x := range v {
			word(x)
		}
	}
	dword(0x80C808C0)
	dword(0)
	word(4)
	word(0)
	word(0)
	word(250)
	word(82)
	word(0)
	word(0)
	str(app.tr("Rename recording"))
	word(10)
	str("Segoe UI")
	item := func(style uint32, x, y, w, h, id, cls uint16, title string) {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
		dword(style)
		dword(0)
		word(x)
		word(y)
		word(w)
		word(h)
		word(id)
		word(0xffff)
		word(cls)
		str(title)
		word(0)
	}
	item(0x50000000, 10, 9, 230, 12, 100, 0x82, app.tr("New file name (WAV extension retained):"))
	item(0x50810080, 10, 24, 230, 16, 101, 0x81, "")
	item(0x50010001, 134, 53, 50, 16, 1, 0x80, app.tr("OK"))
	item(0x50010000, 190, 53, 50, 16, 2, 0x80, app.tr("Cancel"))
	initial := filepath.Base(path)
	initial = initial[:len(initial)-len(filepath.Ext(initial))]
	state := &renameState{path: path, initial: initial}
	activeRename = state
	defer func() { activeRename = nil }()
	template := b.Bytes()
	u("DialogBoxIndirectParamW", k("GetModuleHandleW", 0), uintptr(unsafe.Pointer(&template[0])), owner, renameCallback, 0)
	runtime.KeepAlive(template)
	return state.result, state.accepted
}
func renameFile(path, name string) (string, error) {
	target, e := renameTarget(path, name)
	if e != nil {
		return "", e
	}
	if path == target {
		return target, nil
	}
	src, dst := wide(path), wide(target)
	r, _, err := kernel.NewProc("MoveFileW").Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)))
	runtime.KeepAlive(src)
	runtime.KeepAlive(dst)
	if r == 0 {
		return "", fmt.Errorf("Rename failed (existing file is never overwritten): %v", err)
	}
	return target, nil
}

type renameState struct {
	path, initial, result string
	accepted              bool
}

var activeRename *renameState
var renameCallback = syscall.NewCallback(renameDialogProc)

func renameDialogProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	state := activeRename
	if state == nil {
		return 0
	}
	switch msg {
	case 0x110:
		edit := u("GetDlgItem", hwnd, 101)
		p := wide(state.initial)
		u("SetWindowTextW", edit, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
		u("SendMessageW", edit, 0x00c5, 240, 0)
		u("SendMessageW", edit, 0x00b1, 0, ^uintptr(0))
		u("SetFocus", edit)
		return 0
	case 0x111:
		switch wp & 0xffff {
		case 1:
			var buf [512]uint16
			u("GetDlgItemTextW", hwnd, 101, uintptr(unsafe.Pointer(&buf[0])), 512)
			name := syscall.UTF16ToString(buf[:])
			if _, e := renameTarget(state.path, name); e != nil {
				msg := wide(e.Error())
				title := wide("AYA Recorder")
				u("MessageBoxW", hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x30)
				runtime.KeepAlive(msg)
				runtime.KeepAlive(title)
				return 1
			}
			state.result = name
			state.accepted = true
			u("EndDialog", hwnd, 1)
			return 1
		case 2:
			u("EndDialog", hwnd, 0)
			return 1
		}
	case 0x10:
		u("EndDialog", hwnd, 0)
		return 1
	}
	return 0
}
