package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/doctor"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
	"github.com/hyperdesign/hyper-stack/internal/runtime/direct"
)

// served lists the projects the web server has a file for and whose folder is
// there. They are the ones that need new files when an address or path changes,
// also those that do not work now because their PHP is stopped.
func (a *App) served() []Site {
	var out []Site
	for _, s := range a.sites() {
		if dirExists(s.Root) && a.RT.SiteRegistered(s.Name) {
			out = append(out, s)
		}
	}
	return out
}

// checkNewPorts says why the web and MySQL ports cannot be p, or nil.
func (a *App) checkNewPorts(p Ports) error {
	now := Ports{HTTP: a.S.HTTPPort, HTTPS: a.S.HTTPSPort, MySQL: a.S.MySQLPort}
	used := map[int]string{a.S.RedisPort: "Redis", a.S.MailSMTP: "Mailpit", a.S.MailUI: "Mailpit"}
	for _, c := range []struct {
		name     string
		port, is int
	}{{"HTTP", p.HTTP, now.HTTP}, {"HTTPS", p.HTTPS, now.HTTPS}, {"MySQL", p.MySQL, now.MySQL}} {
		if c.port < 1 || c.port > 65535 {
			return fmt.Errorf("the %s port must be between 1 and 65535, not %d", c.name, c.port)
		}
		if by := used[c.port]; by != "" {
			return fmt.Errorf("%s and %s cannot both use port %d", by, c.name, c.port)
		}
		used[c.port] = c.name
		if c.port == c.is {
			continue
		}
		if o, busy := doctor.PortOwner(c.port); busy && !a.ownsProcess(o) {
			return fmt.Errorf("port %d is used by %s (pid %d). Choose another one for %s", c.port, o.Name, o.PID, c.name)
		}
	}
	return nil
}

// SetPorts changes the web and MySQL ports. Everything stops, and the projects
// that were running start again on the new ports.
func (a *App) SetPorts(ctx context.Context, p Ports) error {
	if err := a.requireInstalled(); err != nil {
		return err
	}
	if p == (Ports{HTTP: a.S.HTTPPort, HTTPS: a.S.HTTPSPort, MySQL: a.S.MySQLPort}) {
		a.say("These are the ports already in use.")
		return nil
	}
	if err := a.checkNewPorts(p); err != nil {
		return err
	}
	a.RT.Log = a.logf
	web, _ := a.RT.ServiceStatus(ctx, rt.Nginx)
	sites := a.served()
	a.say("Stopping everything")
	if err := a.Down(ctx, "", true); err != nil {
		return err
	}
	// Their web server files hold the old ports. Starting writes them again.
	for _, name := range append([]string{direct.PMASite}, siteNames(sites)...) {
		if err := a.RT.UnregisterSite(ctx, name); err != nil {
			return err
		}
	}
	if err := a.applyPorts(p); err != nil {
		return err
	}
	a.RT.Log = a.logf
	a.say("Saved: HTTP %d, HTTPS %d, MySQL %d", p.HTTP, p.HTTPS, p.MySQL)
	if !web.Running {
		return nil // nothing was running
	}
	var failed []string
	for _, s := range sites {
		if ins, err := a.Inspect(s.Root); err == nil && ins.NeedsConfirm {
			a.say("  - %s has first-time setup commands. Start it yourself to review them.", s.Name)
			continue
		}
		if err := a.Up(ctx, s.Root); err != nil {
			a.say("  ! %s: %v", s.Name, err)
			failed = append(failed, s.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("the ports are changed, but %d project(s) did not start again: %s", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

func siteNames(sites []Site) []string {
	var out []string
	for _, s := range sites {
		out = append(out, s.Name)
	}
	return out
}
