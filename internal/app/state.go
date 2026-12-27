package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/internal/elevate"
	"github.com/hyperdesign/hyper-stack/internal/process"
	"github.com/hyperdesign/hyper-stack/internal/project"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
	"github.com/hyperdesign/hyper-stack/internal/runtime/direct"
)

// ServiceInfo is a shared service's state.
type ServiceInfo struct {
	Name    string `json:"name"`
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
}

// WorkerInfo is one background worker of a project.
type WorkerInfo struct {
	Command string `json:"command"`
	Running bool   `json:"running"`
	Own     bool   `json:"own"` // from the project's hyper.json
}

// SiteInfo is a registered project's state.
type SiteInfo struct {
	Name       string           `json:"name"`
	Domain     string           `json:"domain"`
	URL        string           `json:"url"`
	Root       string           `json:"root"`
	PHP        string           `json:"php"`
	Database   string           `json:"database"`
	Online     bool             `json:"online"` // vhost registered, nginx and its PHP running
	RootExists bool             `json:"root_exists"`
	SetupDone  bool             `json:"setup_done"`
	Workers    []WorkerInfo     `json:"workers"`
	Services   []string         `json:"services"` // redis, mailpit
	Background []BackgroundInfo `json:"background"`
	Autostart  bool             `json:"autostart"`  // starts when Hyper Stack starts at login
	Discovered bool             `json:"discovered"` // a www folder that was never started
	Auto       bool             `json:"auto"`       // configured from the folder (no hyper.json)
	Error      string           `json:"error,omitempty"`
	Packages   bool             `json:"needs_packages"`        // composer install never ran
	ShareURL   string           `json:"share_url,omitempty"`   // public address while shared
	NetworkURL string           `json:"network_url,omitempty"` // address for the other devices on the local network
	Network    bool             `json:"network"`               // they can open it (while it runs)
}

// State is everything the dashboard shows.
type State struct {
	Installed   bool            `json:"installed"`
	PHPVersions []string        `json:"php_versions"`
	LoginStart  bool            `json:"login_autostart"` // Hyper Stack starts when you sign in to Windows
	Configured  bool            `json:"configured"`      // an install folder has been chosen
	DefaultDir  string          `json:"default_dir"`
	WWW         string          `json:"www"`
	DataDir     string          `json:"data_dir"`
	Settings    config.Settings `json:"settings"`
	HostsWrite  bool            `json:"hosts_writable"`
	Services    []ServiceInfo   `json:"services"`
	Sites       []SiteInfo      `json:"sites"`
	PMAURL      string          `json:"phpmyadmin_url"`
	MailURL     string          `json:"mail_url"`
	XdebugOK    bool            `json:"xdebug_available"`
	AnyRunning  bool            `json:"any_running"`
	LogFiles    []string        `json:"log_files"`
	HyperVerStr string          `json:"version,omitempty"`
	Editor      string          `json:"editor"` // the code editor projects open in, or ""
}

// State gathers the current state. It has no side effects.
func (a *App) State(ctx context.Context) State {
	st := State{
		DataDir: a.P.Root, Settings: a.S, HostsWrite: elevate.HostsWritable(),
		PMAURL:    a.S.SiteURL(pmaDomain),
		MailURL:   a.S.MailURL(),
		XdebugOK:  a.RT.XdebugAvailable(),
		Services:  []ServiceInfo{},
		Sites:     []SiteInfo{},
		LogFiles:  a.logFiles(),
		Installed: a.requireInstalled() == nil, Configured: a.P.Configured,
		DefaultDir: config.DefaultInstallDir(), LoginStart: a.LoginAutostart(), PHPVersions: a.availablePHP(), Editor: EditorName(),
	}
	if a.P.Configured {
		st.WWW = a.P.WWW
	}
	svcs := []rt.Service{rt.Nginx, rt.MySQL}
	entries, _ := os.ReadDir(filepath.Join(a.P.Bin, "php"))
	for _, e := range entries {
		if e.IsDir() && !strings.HasSuffix(e.Name(), ".tmp") {
			svcs = append(svcs, direct.PHPService(e.Name()))
		}
	}
	svcs = append(svcs, a.installedExtras()...)
	up := map[rt.Service]bool{}
	for _, s := range svcs {
		if info, err := a.RT.ServiceStatus(ctx, s); err == nil {
			name := string(s)
			if s == rt.Nginx {
				name = a.RT.WebName()
			}
			st.Services = append(st.Services, ServiceInfo{Name: name, Running: info.Running, Port: info.Port, PID: info.PID})
			if info.Running {
				st.AnyRunning, up[s] = true, true
			}
		}
	}
	for _, s := range a.sites() {
		si := SiteInfo{Name: s.Name, Domain: s.Domain, URL: a.S.SiteURL(s.Domain), Root: s.Root, PHP: s.PHP,
			Database: s.Database, SetupDone: s.SetupDone, Workers: []WorkerInfo{}, Auto: s.Auto,
			Services: orEmpty(s.Services), Background: a.background(s),
			Autostart: a.IsProjectAutostart(s.Root)}
		_, err := os.Stat(s.Root)
		si.RootExists = err == nil
		// Without its PHP the web server only answers "502 Bad Gateway".
		si.Online = up[rt.Nginx] && up[direct.PHPService(s.PHP)] && a.RT.SiteRegistered(s.Name)
		if a.sharing(s) {
			si.ShareURL = "https://" + s.ShareHost
		}
		si.Network, si.NetworkURL = s.Network, a.NetworkURL(s.Domain)
		for _, w := range a.workers(s) {
			si.Workers = append(si.Workers, WorkerInfo{Command: w.command, Running: a.workerRunning(s, w), Own: w.title == w.command})
		}
		st.Sites = append(st.Sites, si)
	}
	if st.Installed {
		for _, d := range a.Discover() {
			st.Sites = append(st.Sites, SiteInfo{
				Name: d.Name, Domain: d.Domain, Root: d.Root, PHP: d.PHP, Database: d.Database,
				URL: a.S.SiteURL(d.Domain), RootExists: true, Workers: []WorkerInfo{},
				Services: orEmpty(d.Services), Background: a.background(Site{Name: d.Name, Root: d.Root}),
				Discovered: true, Auto: d.Auto, Error: d.Error, Autostart: a.IsProjectAutostart(d.Root),
			})
		}
		sort.Slice(st.Sites, func(i, j int) bool { return st.Sites[i].Name < st.Sites[j].Name })
	}
	for i := range st.Sites {
		st.Sites[i].Packages = NeedsPackages(st.Sites[i].Root)
	}
	return st
}

// logFiles lists viewable log files (names only).
func (a *App) logFiles() []string {
	entries, _ := os.ReadDir(a.P.Logs)
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

var safeLogName = regexp.MustCompile(`^[A-Za-z0-9._-]+\.log$`)

// TailLog returns the last n lines of a log file in the logs directory.
func (a *App) TailLog(name string, n int) (string, error) {
	if !safeLogName.MatchString(name) {
		return "", fmt.Errorf("invalid log name")
	}
	text, err := readTail(filepath.Join(a.P.Logs, name), 512*1024)
	if err != nil {
		return "", err
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), nil
}

// Inspection describes what bringing a folder up would do.
type Inspection struct {
	Root         string          `json:"root"`
	Name         string          `json:"name"`
	Domain       string          `json:"domain"`
	PHP          string          `json:"php"`
	Database     string          `json:"database"`
	Extensions   []string        `json:"extensions"`
	Setup        []string        `json:"setup"`
	Workers      []string        `json:"workers"`
	Registered   bool            `json:"registered"`
	Auto         bool            `json:"auto"`
	NeedsConfirm bool            `json:"needs_confirm"` // first-run setup commands must be reviewed
	Config       *project.Config `json:"-"`
}

// Inspect validates dir/hyper.json and reports what up would run.
func (a *App) Inspect(dir string) (*Inspection, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	cfg, auto, err := a.resolve(root)
	if err != nil {
		return nil, err
	}
	prev, registered := a.loadSite(cfg.Name)
	return &Inspection{Auto: auto,
		Root: root, Name: cfg.Name, Domain: cfg.Domain, PHP: cfg.PHP, Database: cfg.Database.Name,
		Extensions: orEmpty(cfg.Extensions), Setup: orEmpty(cfg.Setup), Workers: orEmpty(cfg.Workers),
		Registered: registered, NeedsConfirm: len(cfg.Setup) > 0 && !prev.SetupDone, Config: cfg,
	}, nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// StopSite takes a project offline: stops its workers and removes its vhost.
// The hosts entry and database stay, so Up brings it back.
func (a *App) StopSite(ctx context.Context, name string) error {
	s, ok := a.loadSite(name)
	if !ok {
		return fmt.Errorf("unknown project %q", name)
	}
	if err := a.stopWorkers(s); err != nil {
		return err
	}
	if err := process.Stop(a.shareSpec(s)); err != nil {
		return err
	}
	if s.ShareHost != "" {
		s.ShareHost = ""
		if err := a.saveSite(s); err != nil {
			return err
		}
	}
	if err := a.RT.UnregisterSite(ctx, name); err != nil {
		return err
	}
	if st, _ := a.RT.ServiceStatus(ctx, rt.Nginx); st.Running {
		if err := a.RT.ReloadWeb(ctx); err != nil {
			return err
		}
	}
	a.say("Stopped %s", name)
	return nil
}

// SiteRoot returns the folder of a registered project.
func (a *App) SiteRoot(name string) (string, bool) {
	s, ok := a.loadSite(name)
	return s.Root, ok
}

// SiteDB returns the database of a registered project.
func (a *App) SiteDB(name string) (string, bool) {
	s, ok := a.loadSite(name)
	return s.Database, ok
}

// ForgetSite stops a project and takes it off the list. Its folder and database stay.
func (a *App) ForgetSite(ctx context.Context, name string) error {
	root, _ := a.SiteRoot(name)
	if err := a.StopSite(ctx, name); err != nil {
		return err
	}
	if err := os.Remove(a.siteFile(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := a.setRemoved(root, true); err != nil {
		return err
	}
	return a.syncHosts()
}

// SiteAddress is the address of a known project.
func (a *App) SiteAddress(name string) (string, bool) {
	s, ok := a.loadSite(name)
	return a.S.SiteURL(s.Domain), ok
}
