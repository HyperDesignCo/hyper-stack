//go:build windows

package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const trashName = "Recycle Bin"

// shFileOp is SHFILEOPSTRUCTW as 64-bit Windows lays it out.
type shFileOp struct {
	hwnd     uintptr
	wFunc    uint32
	from, to *uint16
	flags    uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

var procFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// moveToTrash moves a folder to the Recycle Bin. Where that is not possible
// (a drive without one), Windows asks before it deletes for good.
func moveToTrash(dir string) error {
	const (
		deleteOp                                          = 3
		silent, noConfirm, allowUndo, noErrorUI, warnNuke = 0x4, 0x10, 0x40, 0x400, 0x4000
	)
	from, err := windows.UTF16FromString(filepath.Clean(dir))
	if err != nil {
		return err
	}
	from = append(from, 0) // the list of names ends with an empty one
	op := shFileOp{wFunc: deleteOp, from: &from[0], flags: silent | noConfirm | allowUndo | noErrorUI | warnNuke}
	code, _, _ := procFileOperation.Call(uintptr(unsafe.Pointer(&op))) //nolint:gosec // the documented way to call it
	runtime.KeepAlive(from)
	if code != 0 {
		return fmt.Errorf("Windows could not move it (code 0x%x)", code) //nolint:staticcheck // a name
	}
	if op.aborted != 0 || dirExists(dir) {
		return fmt.Errorf("it is still in its place")
	}
	return nil
}
