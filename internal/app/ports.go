package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/hyperdesign/hyper-stack/internal/config"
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

// FreePorts proposes ports for a new install: the saved ones, or the usual
// alternatives where another program (Laragon, XAMPP, another MySQL) already
// listens. taken says which programs those are.
func (a *App) FreePorts() (p Ports, taken []string) {
	picks := []struct {
		port, alt int
		out       *int
	}{{a.S.HTTPPort, 8080, &p.HTTP}, {a.S.HTTPSPort, 8443, &p.HTTPS}, {a.S.MySQLPort, 3307, &p.MySQL}}
	users := make([]string, len(picks))
	var wg sync.WaitGroup
	for i, c := range picks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*c.out = c.port
			o, busy := doctor.PortOwner(c.port)
			if !busy || a.ownsProcess(o) {
				return
			}
			name := o.Name
			if name == "" {
				name = "another program"
			}
			users[i] = name
			for alt := c.alt; alt < c.alt+10; alt++ {
				*c.out = alt
				if _, busy := doctor.PortOwner(alt); !busy {
					return
				}
			}
		}()
	}
	wg.Wait()
	by := map[string][]string{}
	var names []string
	for i, name := range users {
		if name == "" {
			continue
		}
		if by[name] == nil {
			names = append(names, name)
		}
		by[name] = append(by[name], strconv.Itoa(picks[i].port))
	}
	for _, name := range names {
		word := "port"
		if len(by[name]) > 1 {
			word = "ports"
		}
		taken = append(taken, fmt.Sprintf("%s uses %s %s", name, word, strings.Join(by[name], " and ")))
	}
	return p, taken
}

// CheckInstall says why a new install cannot go into dir with these ports, or
// returns the folder to use. A port of zero stands for the saved one.
func (a *App) CheckInstall(dir string, p Ports) (string, error) {
	if !a.P.Configured {
		abs, err := config.ValidateInstallDir(dir)
		if err != nil {
			return "", err
		}
		dir = abs
	}
	s := a.S
	for _, v := range []struct{ in, out *int }{{&p.HTTP, &s.HTTPPort}, {&p.HTTPS, &s.HTTPSPort}, {&p.MySQL, &s.MySQLPort}} {
		if *v.in == 0 {
			*v.in = *v.out
		}
	}
	return dir, a.portsUsable(p, Ports{})
}

// checkNewPorts says why the web and MySQL ports cannot be p, or nil.
func (a *App) checkNewPorts(p Ports) error {
	return a.portsUsable(p, Ports{HTTP: a.S.HTTPPort, HTTPS: a.S.HTTPSPort, MySQL: a.S.MySQLPort})
}

// portsUsable does not ask who listens on the ports that are the same as now.
func (a *App) portsUsable(p, now Ports) error {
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
