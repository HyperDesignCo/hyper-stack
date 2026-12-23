package app

import (
	"context"
	"fmt"

	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/internal/process"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
	"github.com/hyperdesign/hyper-stack/internal/runtime/direct"
)

// SetPHPSettings saves the PHP settings and applies them: every installed PHP
// gets a new php.ini, and what is running is restarted on it.
func (a *App) SetPHPSettings(ctx context.Context, s config.PHPSettings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.XdebugOn() && !a.RT.XdebugAvailable() {
		return fmt.Errorf("xdebug is not available on macOS yet. The other PHP settings work")
	}
	if err := a.requireInstalled(); err != nil {
		return err
	}
	a.RT.Log = a.logf
	versions := a.RT.InstalledPHP()
	// Download first: without internet nothing has changed yet.
	if s.XdebugOn() {
		for _, v := range versions {
			a.say("  preparing Xdebug for PHP %s", v)
			if err := a.RT.EnsureXdebug(ctx, v); err != nil {
				return err
			}
		}
	}
	next := a.S
	next.PHP = s
	if err := a.P.SaveSettings(next); err != nil {
		return err
	}
	a.S, a.RT.S = next, next

	for _, v := range versions {
		svc := direct.PHPService(v)
		st, _ := a.RT.ServiceStatus(ctx, svc)
		if st.Running {
			a.say("  restarting PHP %s", v)
			if err := a.RT.StopService(ctx, svc); err != nil {
				return err
			}
		}
		if err := a.RT.RewritePHPIni(v); err != nil {
			return err
		}
		if st.Running {
			if err := a.RT.StartService(ctx, svc); err != nil {
				return err
			}
		}
	}
	if st, _ := a.RT.ServiceStatus(ctx, rt.Nginx); st.Running {
		if err := a.RT.ReloadWeb(ctx); err != nil {
			return err
		}
	}
	for _, site := range a.sites() {
		for _, w := range a.workers(site) {
			spec := a.workerSpec(site, w)
			if !process.Running(spec) {
				continue
			}
			a.say("  restarting the worker of %s: %s", site.Name, w.command)
			if err := process.Stop(spec); err != nil {
				return err
			}
			if err := process.Start(spec); err != nil {
				return err
			}
		}
	}
	a.say("Saved. All projects use these settings now.")
	a.PrintPHPSettings()
	return nil
}

// PrintPHPSettings shows the PHP settings.
func (a *App) PrintPHPSettings() {
	s := a.S.PHP
	limit := fmt.Sprintf("%d seconds", s.MaxSeconds)
	if s.MaxSeconds == 0 {
		limit = "none"
	}
	a.say("Memory limit:   %d MB", s.MemoryMB)
	a.say("Largest upload: %d MB", s.UploadMB)
	a.say("Time limit:     %s", limit)
	a.say("Form fields:    %d", s.MaxInputVars)
	switch {
	case !a.RT.XdebugAvailable():
		a.say("Xdebug:         not available on macOS yet")
	case s.Xdebug == config.XdebugTrigger:
		a.say("Xdebug:         when asked (browser extension or XDEBUG_TRIGGER), editor port %d", config.XdebugPort)
	case s.Xdebug == config.XdebugAlways:
		a.say("Xdebug:         every request, editor port %d", config.XdebugPort)
	default:
		a.say("Xdebug:         off")
	}
}
