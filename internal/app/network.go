package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"html/template"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/certs"
	"github.com/hyperdesign/hyper-stack/internal/elevate"
	"github.com/hyperdesign/hyper-stack/internal/lan"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// A project shared on the local network is opened by the other devices at
// https://<name>.local. That name is separate from <name>.test: it has its own
// certificate, from a CA the other devices can install safely.

//go:embed network_page.html
var networkPageHTML string

var networkPage = template.Must(template.New("page").Parse(networkPageHTML))

func (a *App) networkCADir() string { return filepath.Join(a.P.Certs, "network-ca") }

// NetworkURL is the address other devices use for a project.
func (a *App) NetworkURL(domain string) string { return a.S.SiteURL(lan.Host(domain)) }

// NetworkPageURL is the address of the page that helps a new device: it is
// plain HTTP, because the device does not have the certificate yet.
func (a *App) NetworkPageURL(name string) (string, bool) {
	s, ok := a.loadSite(name)
	if !ok || !s.Network {
		return "", false
	}
	host := lan.Host(s.Domain)
	if a.S.HTTPPort != 80 {
		host = net.JoinHostPort(host, strconv.Itoa(a.S.HTTPPort))
	}
	return "http://" + host, true
}

// network prepares what the web server needs to answer other devices, or nil
// for a project that is not shared with them.
func (a *App) network(s Site) (*rt.Network, error) {
	if !s.Network {
		return nil, nil
	}
	ca, err := certs.EnsureNetworkCA(a.networkCADir(), elevate.NetworkCAName())
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(ca)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, fmt.Errorf("%s is not a certificate. Delete the folder %s and share again", ca, a.networkCADir())
	}
	host := lan.Host(s.Domain)
	// A certificate of an earlier CA would be refused by the devices.
	sum := sha256.Sum256(block.Bytes)
	cert, key, err := certs.EnsureLeaf(a.networkCADir(), filepath.Join(a.P.Certs, "network", fmt.Sprintf("%x", sum[:4])), host)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(a.P.Run, "network", s.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // public files, served to the network
		return nil, err
	}
	var page bytes.Buffer
	if err := networkPage.Execute(&page, map[string]string{"Name": s.Name, "URL": a.S.SiteURL(host), "Certificate": elevate.NetworkCAName()}); err != nil {
		return nil, err
	}
	for f, b := range map[string][]byte{"index.html": page.Bytes(), "hyper-stack.crt": block.Bytes} {
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil { //nolint:gosec // public files, served to the network
			return nil, err
		}
	}
	return &rt.Network{Host: host, CertPEM: cert, KeyPEM: key, PageDir: dir, Env: networkEnv(readEnv(s.Root), s.Domain, host)}, nil
}

var (
	envKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// These characters mean something in a web server's configuration.
	unquotable = regexp.MustCompile(`["\\${}\x00-\x1f]`)
)

// networkEnv lists the .env values that contain the project's own address, with
// the one other devices use. Laravel prefers what the web server passes, so
// links to uploads, cookies and the like work there, and .env stays as it is.
func networkEnv(env map[string]string, domain, host string) [][2]string {
	own := regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(domain) + `\b`)
	var out [][2]string
	for k, v := range env {
		if !strings.Contains(v, domain) || !envKey.MatchString(k) || unquotable.MatchString(v) {
			continue
		}
		if !own.MatchString(v) {
			continue
		}
		next := own.ReplaceAllString(v, "${1}"+host)
		out = append(out, [2]string{k, strings.ReplaceAll(next, "http://"+host, "https://"+host)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// ShareOnNetwork lets the other devices on the local network open a running
// project, until StopNetwork.
func (a *App) ShareOnNetwork(ctx context.Context, name string) error {
	s, ok := a.loadSite(name)
	if !ok {
		return fmt.Errorf("unknown project %q", name)
	}
	web, _ := a.RT.ServiceStatus(ctx, rt.Nginx)
	if !web.Running || !a.RT.SiteRegistered(name) {
		return fmt.Errorf("start %s first, then share it", name)
	}
	a.RT.Log = a.logf
	host, url := lan.Host(s.Domain), a.NetworkURL(s.Domain)
	if s.Network {
		a.say("%s is already shared on this network: %s", name, url)
		return a.allowNetwork()
	}
	for _, o := range a.sites() {
		if o.Name != name && o.Network && lan.Host(o.Domain) == host {
			return fmt.Errorf("%s already uses the address %s", o.Name, host)
		}
	}
	a.say("Sharing %s on this network", name)
	ip := lan.Address()
	if ip == "" {
		return errors.New("this computer is not connected to a network")
	}
	a.say("  checking that nobody else uses %s", host)
	others, err := lan.Lookup(host, 1500*time.Millisecond)
	if lan.Unreachable(err) {
		a.say("  this network carries no multicast, so the name may not reach other devices")
		err = nil
	}
	if err != nil {
		return err
	}
	for _, o := range others {
		if o != ip {
			return fmt.Errorf("another computer on this network (%s) already uses the address %s. Stop sharing it there first", o, host)
		}
	}
	if err := a.allowNetwork(); err != nil {
		return err
	}
	s.Network = true
	if err := a.applyNetwork(ctx, s); err != nil {
		s.Network = false
		_ = a.applyNetwork(ctx, s)
		return err
	}
	a.say("Shared: %s", url)
	a.say("Devices on this network can open it while Hyper Stack is open. Stop with: hyper share --stop")
	return nil
}

// allowNetwork lets the other devices reach the web server and ask for names,
// and makes this computer trust the .local addresses, so its owner can open them
// without a warning too.
func (a *App) allowNetwork() error {
	ca, err := certs.EnsureNetworkCA(a.networkCADir(), elevate.NetworkCAName())
	if err != nil {
		return err
	}
	n := elevate.Network{Web: a.RT.WebProgram(), Hyper: hyperProgram(), CA: ca}
	open := n.Open()
	if open && n.Trusted() {
		return nil
	}
	a.say("  %s, once", elevate.AdminPrompt())
	err = n.Allow()
	if err != nil && !open {
		return fmt.Errorf("other devices cannot get through the firewall without this permission: %w", err)
	}
	if err != nil { // the other devices do not need it
		a.logf("trust the network certificate: %v", err)
		a.say("  this computer does not trust the .local addresses, so its browsers warn. Use https://<name>.test here")
	}
	return nil
}

func hyperProgram() string {
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		return p
	}
	return exe
}

// StopNetwork closes a project to the other devices.
func (a *App) StopNetwork(ctx context.Context, name string) error {
	s, ok := a.loadSite(name)
	if !ok {
		return fmt.Errorf("unknown project %q", name)
	}
	if !s.Network {
		return nil
	}
	s.Network = false
	if err := a.applyNetwork(ctx, s); err != nil {
		return err
	}
	_ = os.RemoveAll(filepath.Join(a.P.Run, "network", s.Name))
	a.say("Only this computer can open %s now", name)
	return nil
}

// applyNetwork saves whether a project is shared and tells the web server.
func (a *App) applyNetwork(ctx context.Context, s Site) error {
	if err := a.saveSite(s); err != nil {
		return err
	}
	if !a.RT.SiteRegistered(s.Name) {
		return nil
	}
	if err := a.registerSite(ctx, s); err != nil {
		return err
	}
	if web, _ := a.RT.ServiceStatus(ctx, rt.Nginx); !web.Running {
		return nil
	}
	return a.RT.ReloadWeb(ctx)
}

// NetworkHosts are the names to announce now: those of the shared projects that
// the web server is answering for.
func (a *App) NetworkHosts(ctx context.Context) []string {
	var out []string
	for _, s := range a.sites() {
		if s.Network && a.RT.SiteRegistered(s.Name) {
			out = append(out, lan.Host(s.Domain))
		}
	}
	if len(out) > 0 {
		if web, _ := a.RT.ServiceStatus(ctx, rt.Nginx); !web.Running {
			return nil
		}
	}
	return out
}

// RefreshWebAccess applies who may connect to a running web server that still
// has another rule (one that an older version started).
func (a *App) RefreshWebAccess(ctx context.Context) error {
	if !a.P.Configured || !a.RT.WebAccessStale() {
		return nil
	}
	if st, _ := a.RT.ServiceStatus(ctx, rt.Nginx); !st.Running {
		return nil // written when it starts
	}
	return a.RT.ReloadWeb(ctx)
}
