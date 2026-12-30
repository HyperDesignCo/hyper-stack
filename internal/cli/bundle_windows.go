//go:build windows

package cli

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetConsoleProcessList = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// doubleClicked reports whether Explorer started the program (a double-click),
// which gives it a fresh console it alone owns, rather than an existing terminal
// with a shell already attached. GetConsoleProcessList returns how many
// processes share the console: one is us alone.
func doubleClicked() bool {
	var pids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids))) //nolint:gosec // writes into our own fixed array
	return n == 1
}
