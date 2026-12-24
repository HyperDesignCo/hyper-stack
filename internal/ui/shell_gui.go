//go:build windows || (darwin && cgo)

package ui

import (
	"context"
	"io"
	"os"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/gui"
)

type guiJobs struct{ m *jobManager }

func (g guiJobs) Start(title string, fn func(ctx context.Context, out io.Writer) error) error {
	_, err := g.m.start(title, fn)
	return err
}

func (g guiJobs) Cancel() bool { return g.m.cancelCurrent() }

func (g guiJobs) Snapshot() (title, status, errText, log string) {
	j := g.m.current()
	if j == nil {
		return "", "", "", ""
	}
	s := j.snapshot()
	return s.Title, s.Status, s.Error, s.Log
}

// newWindow is "1" in a build made to try the new window (go build -ldflags -X).
var newWindow = ""

// NewWindow reports whether to show the new window, which is being tried out.
// HYPER_NEW_UI=1 turns it on in any build, and HYPER_NEW_UI=0 off.
func NewWindow() bool {
	if v := os.Getenv("HYPER_NEW_UI"); v != "" {
		return v == "1"
	}
	return newWindow == "1"
}

// runShell shows the native window (with its tray icon) until the user quits.
func runShell(srv *Server, show bool, quit func()) error {
	b := gui.Backend{
		NewApp:  func(out io.Writer) (*app.App, error) { return app.New(out, false) },
		Jobs:    guiJobs{srv.jobs},
		OpenURL: OpenBrowser,
		WebURL:  srv.URL,
	}
	if NewWindow() {
		b.WindowURL = srv.WindowURL()
		b.PanelURL = srv.PanelURL()
	}
	return gui.Run(b, show, quit)
}
