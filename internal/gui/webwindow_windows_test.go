package gui

import (
	"os"
	"runtime"
	"testing"

	"github.com/tailscale/win"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// The browser component refuses the focus while the window is minimized, and the
// library's own Focus ends the program for that. Needs a desktop: HYPER_WINDOW=1.
func TestAMinimizedWindowDoesNotEndTheProgram(t *testing.T) {
	how := os.Getenv("HYPER_WINDOW")
	if how == "" {
		t.Skip("set HYPER_WINDOW=1 to run this")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd := win.CreateWindowEx(0, class, nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 400, 300, 0, 0, 0, nil)
	if hwnd == 0 {
		t.Fatal("no window")
	}
	defer win.DestroyWindow(hwnd)
	web := edge.NewChromium()
	web.DataPath = os.Getenv("HYPER_WINDOW_DATA")
	web.SetErrorCallback(func(err error) { t.Log("the library ends the program now:", err) })
	web.Embed(uintptr(hwnd))
	win.ShowWindow(hwnd, win.SW_SHOWMINNOACTIVE)
	if err := web.GetController().MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC); err == nil {
		t.Error("the focus was accepted: this test no longer shows the problem")
	} else {
		t.Log("refused:", err)
	}
	if how == "library" { // shows what happened before
		web.Focus()
	}
	focusPage(web)
	web.ShuttingDown()
}
