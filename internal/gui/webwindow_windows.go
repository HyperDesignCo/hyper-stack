//go:build windows

package gui

import (
	"context"
	"encoding/json"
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
	panel    *panel         // what a click on the tray icon opens
	ready    bool           // the page has drawn itself
	review   string         // a project folder to show once it has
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
		Visible:  false,
		MinSize:  Size{Width: 880, Height: 600},
		Size:     Size{Width: 1240, Height: 760},
		Layout:   VBox{MarginsZero: true},
	}.Create()
	if err != nil {
		return err
	}
	w.setDark(systemDark())
	hideToolBar(w.mw)
	w.mw.SetExitOnClose(false)
	ni, err := newTray(w.mw, w.show, w.openWeb, w.stopAll, w.quit)
	if err != nil {
		return err
	}
	w.panel = &panel{w: w}
	// On release: pressing the button takes the focus from the panel, which closes it.
	ni.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			w.panel.toggle(int32(x), int32(y)) //nolint:gosec // screen coordinates
		}
	})
	if err := ni.SetVisible(true); err != nil {
		return err
	}
	hideOnClose(w.mw, &w.quitting, func() {
		if w.web != nil {
			_ = w.web.Hide() // the page stops asking for the state while hidden
		}
	})
	w.mw.BoundsChanged().Attach(func() {
		if w.web != nil && !win32Minimized(w.mw) {
			resizePage(w.web, w.mw)
			_ = w.web.NotifyParentWindowPositionChanged() // keeps menus and tooltips in place
		}
	})
	w.mw.Activating().Attach(func() {
		if w.web != nil {
			focusPage(w.web)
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
	if w.panel.web != nil {
		w.panel.web.ShuttingDown()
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
		if win32Minimized(w.mw) {
			win.ShowWindow(w.mw.Handle(), win.SW_RESTORE)
		}
		if w.web == nil {
			w.load()
		}
		if w.web.GetController() != nil {
			_ = w.web.Show()
			resizePage(w.web, w.mw)
		}
		_ = w.mw.Activate()
	})
}

// load opens the page in the window.
func (w *webWindow) load() {
	w.web = edge.NewChromium()
	embedPage(w.web, w.mw, w.b.WindowURL, w.message, w.openWeb)
}

// embedPage creates the browser component web inside mw and opens url. failed
// runs when it cannot be created.
func embedPage(web *edge.Chromium, mw *walk.MainWindow, url string, message func(string), failed func()) {
	if p, err := config.Default(); err == nil {
		web.DataPath = filepath.Join(p.Home, "webview")
	}
	web.SetErrorCallback(func(err error) {
		fmt.Fprintln(os.Stderr, "window:", err)
		if web.GetController() == nil {
			failed()
		}
	})
	web.MessageCallback = func(msg string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		message(msg)
	}
	web.Embed(uintptr(mw.AsContainerBase().Handle())) // the area below the title bar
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
	resizePage(web, mw)
	web.Navigate(url)
}

// hideToolBar hides the empty toolbar every window has, which would cover the top
// of the page. Its SetVisible does nothing while the window itself is hidden.
func hideToolBar(mw *walk.MainWindow) {
	win.ShowWindow(mw.ToolBar().Handle(), win.SW_HIDE)
}

// focusPage and resizePage do what Chromium's Focus and Resize do, except that
// those end the whole program on any error. Moving the focus is refused while the
// window is minimized or disabled, and a minimized window can be activated.
func focusPage(web *edge.Chromium) {
	if c := web.GetController(); c != nil {
		_ = c.MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
	}
}

func resizePage(web *edge.Chromium, mw *walk.MainWindow) {
	c := web.GetController()
	var r win.RECT
	if c == nil || !win.GetClientRect(mw.AsContainerBase().Handle(), &r) {
		return
	}
	if err := c.PutBounds(edge.Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom}); err != nil {
		fmt.Fprintln(os.Stderr, "window: size:", err)
	}
}

// message handles what the page tells the window.
func (w *webWindow) message(msg string) {
	kind, arg, _ := strings.Cut(msg, ":")
	switch kind {
	case "theme":
		w.setDark(strings.HasPrefix(arg, "dark"))
	case "ready":
		fmt.Fprintln(os.Stderr, "window ready:", arg)
		w.ready = true
		w.showReview()
	}
}

// reviewProject opens the window on a project whose first start has commands to
// agree to.
func (w *webWindow) reviewProject(root string) {
	w.review = root
	w.show()
	w.showReview()
}

func (w *webWindow) showReview() {
	if !w.ready || w.review == "" {
		return
	}
	root, _ := json.Marshal(w.review)
	w.review = ""
	w.web.Eval("review(" + string(root) + ")")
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
