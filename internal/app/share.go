package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/certs"
	"github.com/hyperdesign/hyper-stack/internal/process"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
	"github.com/hyperdesign/hyper-stack/internal/runtime/direct"
)

// ProjectName is the name of the project in dir.
func (a *App) ProjectName(dir string) (string, error) {
	cfg, _, err := a.resolve(dir)
	if err != nil {
		return "", err
	}
	return cfg.Name, nil
}

func (a *App) caFile() string { return filepath.Join(a.P.Certs, "ca", "rootCA.pem") }

func (a *App) shareSpec(s Site) process.Spec {
	return a.RT.ShareSpec(s.Name, s.Domain, a.caFile())
}

// sharing reports whether a project's tunnel is running.
func (a *App) sharing(s Site) bool {
	return s.ShareHost != "" && process.Running(a.shareSpec(s))
}

// aliases are the extra names a project answers to: its public address while shared.
func (a *App) aliases(s Site) []string {
	if a.sharing(s) {
		return []string{s.ShareHost}
	}
	return nil
}

// ShareURL is the public address of a shared project, or "".
func (a *App) ShareURL(name string) string {
	if s, ok := a.loadSite(name); ok && a.sharing(s) {
		return "https://" + s.ShareHost
	}
	return ""
}

// registerSite writes the project's web server file again (with its aliases, and what other devices get).
func (a *App) registerSite(ctx context.Context, s Site) error {
	cert, key, err := certs.EnsureLeaf(filepath.Join(a.P.Certs, "ca"), filepath.Join(a.P.Certs, "sites"), s.Domain)
	if err != nil {
		return err
	}
	network, err := a.network(s)
	if err != nil {
		return err
	}
	return a.RT.RegisterSite(ctx, rt.Site{Name: s.Name, Domain: s.Domain, Aliases: a.aliases(s), Root: s.Root,
		WebRoot: s.WebRoot, PHP: s.PHP, CertPEM: cert, KeyPEM: key, Network: network})
}

// Share puts a running project on a public https://<words>.trycloudflare.com
// address, until StopShare. Anyone with the address can open the site.
func (a *App) Share(ctx context.Context, name string) (string, error) {
	s, ok := a.loadSite(name)
	if !ok {
		return "", fmt.Errorf("unknown project %q", name)
	}
	if url := a.ShareURL(name); url != "" {
		a.say("%s is already shared: %s", name, url)
		return url, nil
	}
	web, _ := a.RT.ServiceStatus(ctx, rt.Nginx)
	if !web.Running || !a.RT.SiteRegistered(name) {
		return "", fmt.Errorf("start %s first, then share it", name)
	}
	a.RT.Log = a.logf
	a.say("Sharing %s", name)
	a.say("  preparing the tunnel (the first time downloads cloudflared, about 40 MB)")
	if err := a.RT.EnsureCloudflared(); err != nil {
		return "", err
	}
	if _, err := certs.EnsureCA(filepath.Join(a.P.Certs, "ca")); err != nil {
		return "", err
	}
	spec := a.shareSpec(s)
	_ = process.Stop(spec)
	_ = os.Remove(spec.LogFile)
	if err := process.Start(spec); err != nil {
		return "", err
	}
	a.say("  asking Cloudflare for an address")
	url, err := waitTunnel(ctx, spec, 60*time.Second)
	if err != nil {
		_ = process.Stop(spec)
		return "", err
	}
	s.ShareHost = strings.TrimPrefix(url, "https://")
	if err := a.saveSite(s); err != nil {
		return "", err
	}
	if err := a.registerSite(ctx, s); err != nil {
		_ = a.StopShare(ctx, name)
		return "", err
	}
	if err := a.RT.ReloadWeb(ctx); err != nil {
		return "", err
	}
	// Opening the address before Cloudflare's DNS knows it makes the computer
	// remember "no such site" for a while, so it is not tried from here: wait
	// for the tunnel to connect, then give the new name a few seconds.
	a.say("  connecting")
	if err := waitRegistered(ctx, spec, 30*time.Second); err != nil {
		_ = a.StopShare(ctx, name)
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(10 * time.Second):
	}
	a.say("Shared: %s", url)
	a.say("Anyone with this address can open %s while it is shared. Stop with: hyper share --stop", s.Domain)
	return url, nil
}

// StopShare takes a project off its public address.
func (a *App) StopShare(ctx context.Context, name string) error {
	s, ok := a.loadSite(name)
	if !ok {
		return fmt.Errorf("unknown project %q", name)
	}
	if err := process.Stop(a.shareSpec(s)); err != nil {
		return err
	}
	if s.ShareHost == "" {
		return nil
	}
	s.ShareHost = ""
	if err := a.saveSite(s); err != nil {
		return err
	}
	if a.RT.SiteRegistered(name) {
		if err := a.registerSite(ctx, s); err != nil {
			return err
		}
		if web, _ := a.RT.ServiceStatus(ctx, rt.Nginx); web.Running {
			if err := a.RT.ReloadWeb(ctx); err != nil {
				return err
			}
		}
	}
	a.say("Stopped sharing %s", name)
	return nil
}

// stopAllShares ends every tunnel (hyper down --all).
func (a *App) stopAllShares() {
	for _, s := range a.sites() {
		_ = process.Stop(a.shareSpec(s))
	}
}

// waitTunnel waits for cloudflared to print its address.
func waitTunnel(ctx context.Context, spec process.Spec, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(spec.LogFile)
		if url := direct.TunnelURL(string(b)); url != "" {
			return url, nil
		}
		if !process.Running(spec) {
			return "", fmt.Errorf("the tunnel stopped before it got an address:\n%s", tail(string(b), 12))
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	b, _ := os.ReadFile(spec.LogFile)
	return "", fmt.Errorf("no address from Cloudflare within %s. Check the internet connection. Last lines:\n%s", timeout, tail(string(b), 12))
}

// waitRegistered waits until the tunnel has a connection to Cloudflare.
func waitRegistered(ctx context.Context, spec process.Spec, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(spec.LogFile)
		if strings.Contains(string(b), "Registered tunnel connection") {
			return nil
		}
		if !process.Running(spec) {
			return fmt.Errorf("the tunnel stopped:\n%s", tail(string(b), 12))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	b, _ := os.ReadFile(spec.LogFile)
	return fmt.Errorf("the tunnel did not connect to Cloudflare within %s. A firewall may block it. Last lines:\n%s", timeout, tail(string(b), 12))
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
