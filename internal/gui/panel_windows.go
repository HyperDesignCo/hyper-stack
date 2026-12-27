//go:build windows

package gui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative" //nolint:staticcheck // as in window_windows.go
	"github.com/tailscale/win"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// The panel's size at 100% scaling. Its page asks for the height it needs.
const (
	panelWidth     = 360
	panelMinHeight = 160
	panelMaxHeight = 640
	panelGap       = 12 // between the panel and the taskbar
)

// panel is the small window that a click on the tray icon opens. It closes when
// the person clicks anywhere else.
type panel struct {
	w      *webWindow
	mw     *walk.MainWindow
	web    *edge.Chromium
	height int32     // what the page needs, once it said so
	at     win.POINT // where the icon was clicked
	wanted bool      // to be shown as soon as the page is drawn
	hidden time.Time // when it closed
}

func (p *panel) toggle(x, y int32) {
	// The click that closed it, by taking its focus, does not open it again.
	if time.Since(p.hidden) < 400*time.Millisecond {
		return
	}
	if p.mw != nil && p.mw.Visible() {
		p.hide()
		return
	}
	p.at, p.wanted = win.POINT{X: x, Y: y}, true
	if p.mw == nil {
		if err := p.create(); err != nil {
			fmt.Fprintln(os.Stderr, "panel:", err)
			p.fail()
			return
		}
	}
	if p.height > 0 {
		p.show()
	}
}

func (p *panel) create() error {
	err := MainWindow{AssignTo: &p.mw, Title: "Hyper Stack", Visible: false, Layout: VBox{MarginsZero: true}}.Create()
	if err != nil {
		p.mw = nil
		return err
	}
	p.mw.ToolBar().SetVisible(false)
	p.mw.SetExitOnClose(false)
	h := p.mw.Handle()
	// No title bar, on top, and not on the taskbar.
	win.SetWindowLong(h, win.GWL_STYLE, int32(-0x80000000)|win.WS_CLIPCHILDREN) // WS_POPUP
	win.SetWindowLong(h, win.GWL_EXSTYLE, win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST)
	round := int32(2)                                                                                                                                // DWMWCP_ROUND; Windows 10 does not know it and keeps the corners
	_ = windows.DwmSetWindowAttribute(windows.HWND(h), windows.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&round), uint32(unsafe.Sizeof(round))) //nolint:gosec // the call takes a pointer to the value
	p.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {                                                                                 // Alt+F4
		if !p.w.quitting.Load() {
			*canceled = true
			p.hide()
		}
	})
	p.mw.Deactivating().Attach(p.hide)
	p.web = edge.NewChromium()
	embedPage(p.web, p.mw, p.w.b.PanelURL, p.message, p.fail)
	return nil
}

// fail opens the window instead: the panel cannot be shown.
func (p *panel) fail() {
	p.wanted = false
	p.w.show()
}

func (p *panel) message(msg string) {
	kind, arg, _ := strings.Cut(msg, ":")
	switch kind {
	case "height":
		n, err := strconv.Atoi(arg)
		if err != nil {
			return
		}
		p.height = int32(min(max(n, panelMinHeight), panelMaxHeight)) //nolint:gosec // within these limits
		if p.wanted || p.mw.Visible() {
			p.place()
		}
	case "ready":
		fmt.Fprintln(os.Stderr, "panel ready:", arg)
		if p.wanted {
			p.show()
		}
	case "hide":
		p.hide()
	case "show":
		p.hide()
		p.w.show()
	case "review":
		p.hide()
		p.w.reviewProject(arg)
	case "quit":
		p.w.quit()
	}
}

func (p *panel) show() {
	p.wanted = false
	p.place()
	p.mw.Show()
	_ = p.web.Show()
	resizePage(p.web, p.mw)
	win.SetForegroundWindow(p.mw.Handle())
	focusPage(p.web)
}

func (p *panel) hide() {
	p.wanted = false
	if p.mw == nil || !p.mw.Visible() {
		return
	}
	p.hidden = time.Now()
	p.mw.Hide()
	_ = p.web.Hide() // the page stops asking for the state
}

// place puts the panel beside the icon, inside the part of that screen the
// taskbar leaves free.
func (p *panel) place() {
	h := p.mw.Handle()
	area := workArea(p.at)
	flags := uint32(win.SWP_NOACTIVATE | win.SWP_NOZORDER)
	win.SetWindowPos(h, 0, area.Left, area.Top, 0, 0, flags|win.SWP_NOSIZE)     // takes the scaling of that screen
	px := func(n int32) int32 { return n * int32(win.GetDpiForWindow(h)) / 96 } //nolint:gosec // 96 to 480
	width, gap := px(panelWidth), px(panelGap)
	x, y, height := panelSpot(p.at, area, width, px(p.height), gap)
	win.SetWindowPos(h, 0, x, y, width, height, flags)
	resizePage(p.web, p.mw)
	_ = p.web.NotifyParentWindowPositionChanged()
}

// panelSpot centers the panel over the icon and keeps it a gap away from the
// edges, wherever the taskbar is.
func panelSpot(at win.POINT, area win.RECT, width, height, gap int32) (x, y, h int32) {
	h = min(height, area.Bottom-area.Top-2*gap)
	x = max(min(at.X-width/2, area.Right-width-gap), area.Left+gap)
	y = max(min(at.Y-h-gap, area.Bottom-h-gap), area.Top+gap)
	return x, y, h
}

func workArea(at win.POINT) win.RECT {
	m := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
	pt := *(*uintptr)(unsafe.Pointer(&at)) //nolint:gosec // POINT is passed by value in one register
	r, _, _ := monitorFromPoint.Call(pt, win.MONITOR_DEFAULTTONEAREST)
	win.GetMonitorInfo(win.HMONITOR(r), &m)
	return m.RcWork
}

var monitorFromPoint = windows.NewLazySystemDLL("user32.dll").NewProc("MonitorFromPoint")
