package gui

import (
	"context"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative" //nolint:staticcheck // the declarative UI reads best dot-imported

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/config"
)

// xdebugChoices are the lines of the Xdebug list, in the order of xdebugModes.
var (
	xdebugChoices = []string{"Off", "When asked (browser extension)", "Every request"}
	xdebugModes   = []string{config.XdebugOff, config.XdebugTrigger, config.XdebugAlways}
)

// phpForm is the PHP part of the Settings tab.
type phpForm struct {
	memory, upload, seconds, vars *walk.NumberEdit
	xdebug                        *walk.ComboBox
	save                          *walk.PushButton
	shown                         config.PHPSettings
}

func (w *window) phpSettingsBox() Widget {
	d := config.DefaultPHPSettings()
	num := func(to **walk.NumberEdit, v, minV, maxV int) Widget {
		return NumberEdit{AssignTo: to, Value: float64(v), MinValue: float64(minV), MaxValue: float64(maxV), Decimals: 0, MinSize: Size{Width: 90}, MaxSize: Size{Width: 90}}
	}
	return GroupBox{
		Title:  "PHP (for every project; saving restarts PHP)",
		Layout: Grid{Columns: 5},
		Children: []Widget{
			Label{Text: "Memory limit (MB):"}, num(&w.php.memory, d.MemoryMB, 64, 65536),
			Label{Text: "Time limit (seconds, 0 for none):"}, num(&w.php.seconds, d.MaxSeconds, 0, 86400),
			HSpacer{},
			Label{Text: "Largest upload (MB):"}, num(&w.php.upload, d.UploadMB, 1, 16384),
			Label{Text: "Form fields (max_input_vars):"}, num(&w.php.vars, d.MaxInputVars, 1000, 1000000),
			HSpacer{},
			Label{Text: "Xdebug:"},
			ComboBox{AssignTo: &w.php.xdebug, Model: xdebugChoices, CurrentIndex: 0, ColumnSpan: 2, MinSize: Size{Width: 220},
				ToolTipText: "Your editor listens on port 9003. Turn Xdebug off when you are done: it slows PHP down."},
			PushButton{AssignTo: &w.php.save, Text: "Save PHP settings", Enabled: false, OnClicked: w.savePHP},
			HSpacer{},
		},
	}
}

// show fills the form, but only when the saved values changed: the window
// refreshes by itself and must not overwrite what is being typed.
func (f *phpForm) show(st app.State) {
	f.save.SetEnabled(st.Installed)
	s := st.Settings.PHP
	if s == f.shown {
		return
	}
	f.shown = s
	_ = f.memory.SetValue(float64(s.MemoryMB))
	_ = f.upload.SetValue(float64(s.UploadMB))
	_ = f.seconds.SetValue(float64(s.MaxSeconds))
	_ = f.vars.SetValue(float64(s.MaxInputVars))
	for i, m := range xdebugModes {
		if m == s.Xdebug {
			_ = f.xdebug.SetCurrentIndex(i)
		}
	}
}

func (w *window) savePHP() {
	f := &w.php
	s := config.PHPSettings{
		MemoryMB: int(f.memory.Value()), UploadMB: int(f.upload.Value()),
		MaxSeconds: int(f.seconds.Value()), MaxInputVars: int(f.vars.Value()), Xdebug: config.XdebugOff,
	}
	if i := f.xdebug.CurrentIndex(); i >= 0 && i < len(xdebugModes) {
		s.Xdebug = xdebugModes[i]
	}
	if err := s.Validate(); err != nil {
		msgBox(w.mw, "PHP settings", err.Error(), walk.MsgBoxIconWarning)
		return
	}
	w.runCtx("Change the PHP settings", func(ctx context.Context, a *app.App) error { return a.SetPHPSettings(ctx, s) })
}
