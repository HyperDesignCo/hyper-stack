package app

import (
	"context"

	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// SetLANSites lets other devices on the network open the projects, or closes
// them to this computer. phpMyAdmin never answers other devices.
func (a *App) SetLANSites(ctx context.Context, on bool) error {
	if err := a.requireInstalled(); err != nil {
		return err
	}
	a.RT.Log = a.logf
	next := a.S
	next.LANSites = on
	if err := a.P.SaveSettings(next); err != nil {
		return err
	}
	a.S, a.RT.S = next, next
	if err := a.RefreshWebAccess(ctx); err != nil {
		return err
	}
	a.PrintLANSites()
	return nil
}

// RefreshWebAccess applies the network rule to a running web server that still
// has another one (a changed setting, or a server an older version started).
func (a *App) RefreshWebAccess(ctx context.Context) error {
	if !a.P.Configured || !a.RT.WebAccessStale() {
		return nil
	}
	if st, _ := a.RT.ServiceStatus(ctx, rt.Nginx); !st.Running {
		return nil // written when it starts
	}
	return a.RT.ReloadWeb(ctx)
}

// PrintLANSites shows who can open the projects.
func (a *App) PrintLANSites() {
	if a.S.LANSites {
		a.say("Other devices on your network can open your projects. phpMyAdmin stays on this computer.")
		return
	}
	a.say("Only this computer can open your projects and phpMyAdmin.")
}
