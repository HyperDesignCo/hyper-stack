//go:build windows

package gui

import (
	"context"
	"io"
	"time"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative" //nolint:staticcheck // the declarative UI reads best dot-imported

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/update"
)

// ---------------------------------------------------------------- sharing

func (w *window) share() {
	s, ok := w.current()
	if !ok {
		return
	}
	if s.ShareURL != "" {
		w.runCtx("Stop sharing "+s.Name, func(ctx context.Context, a *app.App) error { return a.StopShare(ctx, s.Name) })
		return
	}
	msg := "Hyper Stack asks Cloudflare for a temporary public address (https://<words>.trycloudflare.com).\n\n" +
		"Anyone with that address can open " + s.Domain + " until you stop sharing or stop the project. " +
		"No account is needed. The first time downloads cloudflared (about 40 MB).\n\nShare it?"
	if msgBox(w.mw, "Share "+s.Name, msg, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	w.runCtx("Share "+s.Name, func(ctx context.Context, a *app.App) error {
		_, err := a.Share(ctx, s.Name)
		return err
	})
}

func (w *window) copyShare() {
	s, ok := w.current()
	if !ok || s.ShareURL == "" {
		return
	}
	if err := walk.Clipboard().SetText(s.ShareURL); err != nil {
		w.note("Copy public address (failed)", err.Error())
		return
	}
	w.note("Copy public address", "Copied "+s.ShareURL)
}

// ---------------------------------------------------------------- snapshots

type snapModel struct {
	walk.TableModelBase
	rows []app.Snapshot
}

func (m *snapModel) RowCount() int { return len(m.rows) }

func (m *snapModel) Value(row, col int) interface{} {
	s := m.rows[row]
	switch col {
	case 0:
		return s.Created.Format("2006-01-02 15:04:05")
	case 1:
		return s.Label
	case 2:
		return humanSize(s.Size)
	}
	return ""
}

func humanSize(n int64) string {
	if n >= 1<<20 {
		return walk.FormatFloat(float64(n)/(1<<20), 1) + " MB"
	}
	return walk.FormatFloat(float64(n)/(1<<10), 0) + " KB"
}

// snapshots shows a project's saved database copies: save a new one, restore
// or delete one.
func (w *window) snapshots() {
	s, ok := w.current()
	if !ok || s.Discovered {
		return
	}
	var (
		dlg   *walk.Dialog
		table *walk.TableView
		label *walk.LineEdit
	)
	model := &snapModel{}
	load := func() {
		a, err := w.b.NewApp(io.Discard)
		if err != nil {
			return
		}
		model.rows = a.Snapshots(s.Database)
		a.Close()
		model.PublishRowsReset()
	}
	selected := func() (app.Snapshot, bool) {
		i := table.CurrentIndex()
		if i < 0 || i >= len(model.rows) {
			return app.Snapshot{}, false
		}
		return model.rows[i], true
	}
	err := Dialog{
		AssignTo: &dlg, Title: "Snapshots of " + s.Database, MinSize: Size{Width: 560, Height: 380},
		Layout: VBox{},
		Children: []Widget{
			Label{Text: "A snapshot is a saved copy of the database. Take one before a migration or an import, and go back to it in one step."},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				Label{Text: "Label (optional):"},
				LineEdit{AssignTo: &label},
				PushButton{Text: "Save a snapshot now", OnClicked: func() {
					text := label.Text()
					dlg.Accept()
					w.runCtx("Save a snapshot of "+s.Database, func(ctx context.Context, a *app.App) error {
						_, err := a.TakeSnapshot(ctx, s.Database, text)
						return err
					})
				}},
			}},
			TableView{
				AssignTo: &table, Model: model, ColumnsOrderable: false,
				Columns: []TableViewColumn{{Title: "Saved", Width: 160}, {Title: "Label", Width: 220}, {Title: "Size", Width: 90}},
			},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "Restore selected...", OnClicked: func() {
					snap, ok := selected()
					if !ok {
						return
					}
					msg := "Replace " + s.Database + " with the copy from " + snap.Created.Format("2006-01-02 15:04:05") + "?\n\n" +
						"What is in it now is saved as a \"before-restore\" snapshot first, so you can go back."
					if msgBox(dlg, "Restore "+s.Database, msg, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
						return
					}
					dlg.Accept()
					w.runCtx("Restore "+snap.Name+" into "+s.Database, func(ctx context.Context, a *app.App) error {
						return a.RestoreSnapshot(ctx, s.Database, snap.Name)
					})
				}},
				PushButton{Text: "Delete selected", OnClicked: func() {
					snap, ok := selected()
					if !ok {
						return
					}
					if msgBox(dlg, "Delete snapshot", "Delete the snapshot from "+snap.Created.Format("2006-01-02 15:04:05")+"?", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
						return
					}
					if a, err := w.b.NewApp(io.Discard); err == nil {
						if err := a.DeleteSnapshot(s.Database, snap.Name); err != nil {
							msgBox(dlg, "Delete snapshot", err.Error(), walk.MsgBoxIconWarning)
						}
						a.Close()
					}
					load()
				}},
				HSpacer{},
				PushButton{Text: "Close", OnClicked: func() { dlg.Cancel() }},
			}},
		},
	}.Create(w.mw)
	if err != nil {
		return
	}
	fixControlIDs(dlg.Handle())
	load()
	dlg.Run()
}

// ---------------------------------------------------------------- updates

// checkUpdate asks GitHub (at most every few hours unless force) whether a
// newer version exists, and shows the Update button if so.
func (w *window) checkUpdate(force bool) {
	go func() {
		age := 6 * time.Hour
		if force {
			age = 0
		}
		in, err := update.Cached(context.Background(), age)
		walk.App().Synchronize(func() {
			if in.Current != "" {
				v := "Version " + in.Current
				if in.Dev {
					v = "Development build " + in.Current
				}
				_ = w.lblVersion.SetText(v)
			}
			if err == nil && in.Available {
				_ = w.btnUpdate.SetText("Update to " + in.Latest)
				w.btnUpdate.SetVisible(true)
			}
			if !force {
				return
			}
			switch {
			case err != nil:
				msgBox(w.mw, "Check for updates", err.Error(), walk.MsgBoxIconWarning)
			case in.Available:
				w.installUpdate()
			case in.Dev:
				msgBox(w.mw, "Check for updates", "This is a development build. The newest release is "+in.Latest+".", walk.MsgBoxIconInformation)
			default:
				msgBox(w.mw, "Check for updates", "You have the newest version ("+in.Current+").", walk.MsgBoxIconInformation)
			}
		})
	}()
	if !force {
		go func() { // look again later: Hyper Stack often stays open for days
			time.Sleep(6 * time.Hour)
			if !w.quitting.Load() {
				w.checkUpdate(false)
			}
		}()
	}
}

func (w *window) installUpdate() {
	in, err := update.Cached(context.Background(), 6*time.Hour)
	if err != nil || !in.Available {
		return
	}
	msg := "Install Hyper Stack " + in.Latest + "? You have " + in.Current + ".\n\n" +
		"It is downloaded from GitHub and checked before it is installed. Your projects, databases and settings are kept, and your sites keep running.\n\n" +
		"Hyper Stack closes and opens again by itself."
	if msgBox(w.mw, "Update Hyper Stack", msg, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	w.runCtx("Update Hyper Stack to "+in.Latest, func(ctx context.Context, a *app.App) error {
		return update.InstallNewest(ctx, a.Out)
	})
}
