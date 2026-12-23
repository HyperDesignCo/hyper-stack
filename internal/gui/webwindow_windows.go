//go:build windows

package gui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative" //nolint:staticcheck // as in window_windows.go
	"github.com/tailscale/win"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/hyperdesign/hyper-stack/internal/config"
)

// webWindow is the native window showing the page at Backend.WindowURL with
// WebView2, the browser component that is part of Windows.
type webWindow struct {
	b        Backend
	mw       *walk.MainWindow
	web      *edge.Chromium // created the first time the window is shown
	quitting atomic.Bool
}

// webViewReady reports whether this Windows has WebView2. Windows 11 always
// does; without it the window with native controls is used.
func webViewReady() bool {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	return err == nil && v != ""
}

func runWeb(b Backend, show bool, onQuit func()) error {
	w := &webWindow{b: b}
	err := MainWindow{
		AssignTo: &w.mw,
		Title:    "Hyper Stack",
		MinSize:  Size{Width: 880, Height: 600},
		Size:     Size{Width: 1240, Height: 760},
		Layout:   VBox{MarginsZero: true},
	}.Create()
	if err != nil {
		return err
	}
	w.setDark(systemDark())
	w.mw.ToolBar().SetVisible(false) // empty, but it would cover the top of the page
	w.mw.SetExitOnClose(false)
	ni, err := newTray(w.mw, w.show, w.openWeb, w.stopAll, w.quit)
	if err != nil {
		return err
	}
	hideOnClose(w.mw, &w.quitting, func() {
		if w.web != nil {
			_ = w.web.Hide() // the page stops asking for the state while hidden
		}
	})
	w.mw.BoundsChanged().Attach(func() {
		if w.web != nil && !win32Minimized(w.mw) {
			w.web.Resize()
			_ = w.web.NotifyParentWindowPositionChanged() // keeps menus and tooltips in place
		}
	})
	w.mw.Activating().Attach(func() {
		if w.web != nil {
			w.web.Focus()
		}
	})
	watchShowEvent(&w.quitting, w.show)
	if show {
		w.show()
	}
	walk.App().Run()
	if w.web != nil {
		w.web.ShuttingDown()
	}
	_ = ni.Dispose()
	if onQuit != nil {
		onQuit()
	}
	return nil
}

func (w *webWindow) show() {
	walk.App().Synchronize(func() {
		w.mw.Show()
		if w.web == nil {
			w.load()
		}
		if w.web.GetController() != nil {
			_ = w.web.Show()
			w.web.Resize()
		}
		_ = w.mw.Activate()
	})
}

// load creates the browser component inside the window and opens the page.
func (w *webWindow) load() {
	web := edge.NewChromium()
	w.web = web
	if p, err := config.Default(); err == nil {
		web.DataPath = filepath.Join(p.Home, "webview")
	}
	web.SetErrorCallback(func(err error) {
		fmt.Fprintln(os.Stderr, "window:", err)
		if web.GetController() == nil {
			w.openWeb() // the window cannot show anything: use the browser
		}
	})
	web.MessageCallback = func(msg string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		w.message(msg)
	}
	web.Embed(uintptr(w.mw.AsContainerBase().Handle())) // the area below the title bar
	if web.GetController() == nil {
		return
	}
	if c := web.GetController().GetICoreWebView2Controller3(); c != nil {
		_ = c.PutShouldDetectMonitorScaleChanges(true) // sharp text after moving to another screen
	}
	if s, err := web.GetSettings(); err == nil {
		_ = s.PutAreDefaultContextMenusEnabled(false)
		_ = s.PutAreDevToolsEnabled(web.Debug)
		_ = s.PutIsStatusBarEnabled(false)
	}
	if systemDark() {
		web.SetBackgroundColour(0x23, 0x24, 0x28, 255)
	}
	web.Resize()
	web.Navigate(w.b.WindowURL)
}

// message handles what the page tells the window.
func (w *webWindow) message(msg string) {
	kind, arg, _ := strings.Cut(msg, ":")
	switch kind {
	case "theme":
		w.setDark(strings.HasPrefix(arg, "dark"))
	case "ready":
		fmt.Fprintln(os.Stderr, "window ready:", arg)
	}
}

func (w *webWindow) openWeb() {
	if w.b.WebURL != nil && w.b.OpenURL != nil {
		_ = w.b.OpenURL(w.b.WebURL())
	}
}

func (w *webWindow) stopAll() {
	err := w.b.Jobs.Start("Stop all services", func(ctx context.Context, out io.Writer) error {
		a, err := w.b.NewApp(out)
		if err != nil {
			return err
		}
		defer a.Close()
		return a.Down(ctx, "", true)
	})
	if err != nil {
		msgBox(w.mw, "Hyper Stack", err.Error(), walk.MsgBoxIconInformation)
	}
}

func (w *webWindow) quit() {
	w.quitting.Store(true)
	walk.App().Synchronize(func() { walk.App().Exit(0) })
}

// setDark colors the title bar.
func (w *webWindow) setDark(dark bool) {
	var v int32
	if dark {
		v = 1
	}
	_ = windows.DwmSetWindowAttribute(windows.HWND(w.mw.Handle()), windows.DWMWA_USE_IMMERSIVE_DARK_MODE, unsafe.Pointer(&v), uint32(unsafe.Sizeof(v))) //nolint:gosec // the call takes a pointer to the value
}

// systemDark reports whether Windows shows apps in dark mode.
func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func win32Minimized(mw *walk.MainWindow) bool { return win.IsIconic(mw.Handle()) }
