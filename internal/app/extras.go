package app

import (
	"context"
	"fmt"

	"github.com/hyperdesign/hyper-stack/internal/doctor"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// extraServices are the optional shared services, downloaded on first use.
var extraServices = []rt.Service{rt.Redis, rt.Mailpit}

// installedExtras lists the optional services that have been downloaded.
func (a *App) installedExtras() []rt.Service {
	var out []rt.Service
	for _, s := range extraServices {
		if a.RT.ExtraInstalled(s) {
			out = append(out, s)
		}
	}
	return out
}

// extraPort is the port another program must not hold for svc to start.
func (a *App) extraPort(svc rt.Service) (int, string) {
	if svc == rt.Redis {
		return a.S.RedisPort, "redis_port"
	}
	return a.S.MailSMTP, "mail_smtp_port"
}

// startExtra downloads (first time) and starts Redis or Mailpit.
func (a *App) startExtra(ctx context.Context, svc rt.Service) error {
	if st, _ := a.RT.ServiceStatus(ctx, svc); st.Running {
		return nil
	}
	type need struct {
		port int
		key  string
	}
	p, k := a.extraPort(svc)
	ports := []need{{p, k}}
	if svc == rt.Mailpit {
		ports = append(ports, need{a.S.MailUI, "mail_ui_port"})
	}
	for _, c := range ports {
		if o, busy := doctor.PortOwner(c.port); busy && !a.ownsProcess(o) {
			return fmt.Errorf("%s needs port %d, which is used by %s (pid %d, %s).\n  Stop that program, or pick another port: hyper config set %s <port>",
				svc, c.port, o.Name, o.PID, o.Path, c.key)
		}
	}
	if !a.RT.ExtraInstalled(svc) {
		a.say("  downloading %s (first time only)", svc)
	} else {
		a.say("  starting %s", svc)
	}
	if err := a.RT.EnsureExtra(ctx, svc); err != nil {
		return err
	}
	return a.RT.StartService(ctx, svc)
}

// MailInbox starts Mailpit if needed and opens its inbox in the browser.
func (a *App) MailInbox(ctx context.Context) error {
	if err := a.requireInstalled(); err != nil {
		return err
	}
	a.RT.Log = a.logf
	if err := a.startExtra(ctx, rt.Mailpit); err != nil {
		return err
	}
	a.say("Mail inbox: %s  (projects send to SMTP 127.0.0.1:%d)", a.S.MailURL(), a.S.MailSMTP)
	return openBrowser(a.S.MailURL())
}
