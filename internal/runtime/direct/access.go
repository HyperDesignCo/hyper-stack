package direct

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/caddy"
	"github.com/hyperdesign/hyper-stack/internal/nginx"
	"github.com/hyperdesign/hyper-stack/internal/process"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// PMASite is the name of phpMyAdmin's site file. It signs in as root without a
// password, so it never answers another device.
const PMASite = "phpmyadmin"

// networkSite is the name of the file of a project shared on the network. "@"
// cannot be part of a project's name.
func networkSite(name string) string { return name + networkSuffix }

const networkSuffix = "@network"

// networkOpen reports whether any project is shared on the network.
func (r *Runtime) networkOpen() bool {
	files, _ := filepath.Glob(filepath.Join(r.webSitesDir(), "*"+networkSuffix+r.webSiteExt()))
	return len(files) > 0
}

// webAccess writes who may connect into a site's web server configuration.
func (r *Runtime) webAccess(name, conf string) string {
	shared := strings.HasSuffix(name, networkSuffix)
	if isMac() {
		return caddy.SetAccess(conf, shared)
	}
	open := r.networkOpen()
	return nginx.SetAccess(conf, open, !shared && (open || name == PMASite))
}

// WebAccessStale reports whether a site file still has another network rule.
func (r *Runtime) WebAccessStale() bool {
	files, _ := filepath.Glob(filepath.Join(r.webSitesDir(), "*"+r.webSiteExt()))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err == nil && r.webAccess(strings.TrimSuffix(filepath.Base(f), r.webSiteExt()), string(b)) != string(b) {
			return true
		}
	}
	return len(files) > 0 && r.listensElsewhere()
}

// nginx keeps its old sockets for a while after a reload, so a changed address
// needs a restart. listenFile records the address the running nginx started with.
func (r *Runtime) listenFile() string { return filepath.Join(r.nginxRun(), "listen") }

func (r *Runtime) listenAddress() string {
	if r.networkOpen() {
		return "*"
	}
	return "127.0.0.1"
}

func (r *Runtime) markListening() error {
	if isMac() {
		return nil
	}
	return os.WriteFile(r.listenFile(), []byte(r.listenAddress()), 0o644) //nolint:gosec // inside our own data directory
}

// listensElsewhere reports whether nginx was started on another address than it
// needs now. Older versions left no record: they used every network.
func (r *Runtime) listensElsewhere() bool {
	if isMac() {
		return false
	}
	b, _ := os.ReadFile(r.listenFile())
	return string(b) != r.listenAddress()
}

func (r *Runtime) restartNginx(ctx context.Context) error {
	// A broken configuration must not take the running sites down.
	if out, err := r.testWeb(); err != nil {
		return fmt.Errorf("the web server rejected its configuration: %w\n%s", err, strings.TrimSpace(out))
	}
	if err := process.Stop(r.nginxSpec()); err != nil {
		return err
	}
	return r.StartService(ctx, rt.Nginx)
}
