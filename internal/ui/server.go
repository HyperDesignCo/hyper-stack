// Package ui serves the local Hyper Stack dashboard on 127.0.0.1.
package ui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/internal/lan"
	"github.com/hyperdesign/hyper-stack/internal/project"
	"github.com/hyperdesign/hyper-stack/internal/update"
)

//go:embed web
var webFS embed.FS

const cookieName = "hyper_stack_ui"

// Factory builds a fresh App writing its output to out.
type Factory func(out io.Writer) (*app.App, error)

// Server is the dashboard.
type Server struct {
	newApp Factory
	token  string
	port   int
	jobs   *jobManager

	openURL func(string) error
}

// New creates a Server with a fresh random token.
func New(f Factory) *Server {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return &Server{newApp: f, token: hex.EncodeToString(b), jobs: newJobManager(), openURL: OpenBrowser}
}

// Token is the access token.
func (s *Server) Token() string { return s.token }

// Listen binds 127.0.0.1 on the preferred port, or any free port if taken.
func (s *Server) Listen(preferred int) (net.Listener, error) {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(preferred))
	if err != nil {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, err
	}
	s.port = l.Addr().(*net.TCPAddr).Port
	return l, nil
}

// Port is the bound port.
func (s *Server) Port() int { return s.port }

// URL is the address that logs the browser in (sets the cookie, then redirects).
func (s *Server) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/?t=%s", s.port, s.token)
}

// WindowURL is like URL, for the page shown inside the native window.
func (s *Server) WindowURL() string { return s.URL() + "&window=1" }

// PanelURL is like URL, for the panel of the tray icon.
func (s *Server) PanelURL() string { return s.URL() + "&panel=1" }

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if t := r.URL.Query().Get("t"); t != "" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1 {
				http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode}) //nolint:gosec // plain http on 127.0.0.1, where a Secure cookie would never be sent
				to := "/"
				if r.URL.Query().Has("window") {
					to = "/window/" // the page shown inside the native window
				}
				if r.URL.Query().Has("panel") {
					to = "/window/panel.html"
				}
				http.Redirect(w, r, to, http.StatusFound)
				return
			}
			http.Error(w, "invalid token", http.StatusForbidden)
			return
		}
		if !s.authed(r) {
			http.Error(w, "Open the dashboard from the Hyper Stack tray icon or run: hyper ui", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		static.ServeHTTP(w, r)
	})
	s.routes(mux)
	return s.guard(mux)
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.token)) == 1
}

// guard blocks DNS-rebinding (Host check) and cross-site calls (Origin and
// custom-header checks) before anything reaches a handler.
func (s *Server) guard(next http.Handler) http.Handler {
	hostOK := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", s.port): true,
		fmt.Sprintf("localhost:%d", s.port): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostOK[r.Host] {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if !s.authed(r) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if r.Method != http.MethodGet {
				if o := r.Header.Get("Origin"); o != "" {
					u, err := url.Parse(o)
					if err != nil || !hostOK[u.Host] {
						http.Error(w, "bad origin", http.StatusForbidden)
						return
					}
				}
				if r.Header.Get("X-Hyper") != "1" {
					http.Error(w, "missing X-Hyper header", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("/api/state", s.read(func(a *app.App, r *http.Request) (any, error) {
		st := a.State(r.Context())
		st.HyperVerStr = update.Current
		return st, nil
	}))
	mux.HandleFunc("/api/doctor", s.read(func(a *app.App, r *http.Request) (any, error) {
		return a.Checks(r.Context()), nil
	}))
	mux.HandleFunc("/api/logs", s.read(func(a *app.App, r *http.Request) (any, error) {
		txt, err := a.TailLog(r.URL.Query().Get("file"), 300)
		return map[string]string{"text": txt}, err
	}))
	mux.HandleFunc("/api/project-logs", s.read(func(a *app.App, r *http.Request) (any, error) {
		return a.ProjectLogs(r.URL.Query().Get("root"))
	}))
	mux.HandleFunc("/api/project-log", s.read(func(a *app.App, r *http.Request) (any, error) {
		return a.ProjectLog(r.URL.Query().Get("root"), r.URL.Query().Get("id"))
	}))
	mux.HandleFunc("/api/job", func(w http.ResponseWriter, r *http.Request) {
		j, ok := s.jobs.get(r.URL.Query().Get("id"))
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Errorf("unknown job"))
			return
		}
		writeJSON(w, j.snapshot())
	})
	mux.HandleFunc("/api/jobs/current", func(w http.ResponseWriter, r *http.Request) {
		if j := s.jobs.current(); j != nil {
			writeJSON(w, j.snapshot())
			return
		}
		writeJSON(w, nil)
	})

	mux.HandleFunc("/api/install", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Dir                string
			HTTP, HTTPS, MySQL int
		}
		if !decode(w, r, &in) {
			return
		}
		ports := app.Ports{HTTP: in.HTTP, HTTPS: in.HTTPS, MySQL: in.MySQL}
		dir, err := a.CheckInstall(in.Dir, ports)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.startJob(w, "Install Hyper Stack", func(ctx context.Context, a *app.App) error { return a.InstallTo(ctx, dir, ports) })
	}))
	mux.HandleFunc("/api/install-ports", s.read(func(a *app.App, _ *http.Request) (any, error) {
		p, taken := a.FreePorts()
		return map[string]any{"http": p.HTTP, "https": p.HTTPS, "mysql": p.MySQL, "taken": taken}, nil
	}))
	mux.HandleFunc("/api/install-folder", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		p, err := pickFolder(r.Context())
		if err == nil && p != "" {
			p, err = config.InstallDirIn(p)
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]string{"path": p})
	}))
	mux.HandleFunc("/api/php", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Path, Version string }
		if !decode(w, r, &in) {
			return
		}
		if !project.IsSupportedPHP(in.Version) {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("PHP %s is not available", in.Version))
			return
		}
		s.startJob(w, "Switch to PHP "+in.Version, func(ctx context.Context, a *app.App) error { return a.SetProjectPHP(ctx, in.Path, in.Version) })
	}))
	mux.HandleFunc("/api/php-settings", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		in := a.S.PHP // what the request leaves out stays as it is
		if !decode(w, r, &in) {
			return
		}
		if err := in.Validate(); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.startJob(w, "Change the PHP settings", func(ctx context.Context, a *app.App) error { return a.SetPHPSettings(ctx, in) })
	}))
	mux.HandleFunc("/api/autostart", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Enabled bool }
		if !decode(w, r, &in) {
			return
		}
		if err := a.SetLoginAutostart(in.Enabled); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"enabled": a.LoginAutostart()})
	}))
	mux.HandleFunc("/api/project-autostart", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Path    string
			Enabled bool
		}
		if !decode(w, r, &in) {
			return
		}
		if err := a.SetProjectAutostart(in.Path, in.Enabled); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"enabled": in.Enabled})
	}))
	mux.HandleFunc("/api/open-www", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		if err := a.OpenWWW(); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// The native window has no tabs: pages open in the user's own browser. Only
	// addresses this program knows can be opened, never one sent by the page.
	mux.HandleFunc("/api/open", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Name      string
			Dashboard bool
		}
		if !decode(w, r, &in) {
			return
		}
		u := s.URL()
		if !in.Dashboard {
			var ok bool
			if u, ok = a.SiteAddress(in.Name); !ok {
				writeErr(w, http.StatusNotFound, fmt.Errorf("unknown project %q", in.Name))
				return
			}
		}
		if err := s.openURL(u); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// Opens a known project's folder, never a path or program chosen by the page.
	mux.HandleFunc("/api/project-tool", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Root, Tool string }
		if !decode(w, r, &in) {
			return
		}
		if err := a.OpenTool(in.Root, in.Tool); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/background", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		var in struct {
			Name, Task string
			Enabled    bool
		}
		if !decode(w, r, &in) {
			return
		}
		s.startJob(w, "Change what "+in.Name+" runs in the background", func(ctx context.Context, a *app.App) error {
			return a.SetBackground(ctx, in.Name, in.Task, in.Enabled)
		})
	}))
	mux.HandleFunc("/api/up-all", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		s.startJob(w, "Start all projects", func(ctx context.Context, a *app.App) error { return a.UpAll(ctx) })
	}))
	mux.HandleFunc("/api/pick-folder", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		p, err := pickFolder(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, map[string]string{"path": p})
	}))
	mux.HandleFunc("/api/inspect", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Path string }
		if !decode(w, r, &in) {
			return
		}
		ins, err := a.Inspect(in.Path)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, ins)
	}))
	mux.HandleFunc("/api/add", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in app.NewProject
		if !decode(w, r, &in) {
			return
		}
		root, err := a.CheckNewProject(in)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.startJob(w, "Add "+filepath.Base(root), func(ctx context.Context, a *app.App) error { return a.AddProject(ctx, in) })
	}))
	mux.HandleFunc("/api/up", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Path    string
			Name    string
			Confirm bool
		}
		if !decode(w, r, &in) {
			return
		}
		path := in.Path
		if path == "" && in.Name != "" {
			root, ok := a.SiteRoot(in.Name)
			if !ok {
				writeErr(w, http.StatusNotFound, fmt.Errorf("unknown project %q", in.Name))
				return
			}
			path = root
		}
		ins, err := a.Inspect(path)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if ins.NeedsConfirm && !in.Confirm {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(ins) // the UI shows the setup commands and asks again with confirm=true
			return
		}
		s.startJob(w, "Start "+ins.Name, func(ctx context.Context, a *app.App) error { return a.Up(ctx, ins.Root) })
	}))
	mux.HandleFunc("/api/stop", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		var in struct{ Name string }
		if !decode(w, r, &in) {
			return
		}
		s.startJob(w, "Stop "+in.Name, func(ctx context.Context, a *app.App) error { return a.StopSite(ctx, in.Name) })
	}))
	mux.HandleFunc("/api/stop-all", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		s.startJob(w, "Stop all services", func(ctx context.Context, a *app.App) error { return a.Down(ctx, "", true) })
	}))
	mux.HandleFunc("/api/forget", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		var in struct{ Name string }
		if !decode(w, r, &in) {
			return
		}
		s.startJob(w, "Remove "+in.Name, func(ctx context.Context, a *app.App) error { return a.ForgetSite(ctx, in.Name) })
	}))
	mux.HandleFunc("/api/remove", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in app.Removal
		if !decode(w, r, &in) {
			return
		}
		site, err := a.CheckRemoval(in)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.startJob(w, "Remove "+site.Name, func(ctx context.Context, a *app.App) error { return a.RemoveProject(ctx, in) })
	}))
	mux.HandleFunc("/api/db-open", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Name string }
		if !decode(w, r, &in) {
			return
		}
		root, ok := a.SiteRoot(in.Name)
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Errorf("unknown project %q", in.Name))
			return
		}
		s.startJob(w, "Open phpMyAdmin for "+in.Name, func(ctx context.Context, a *app.App) error { return a.DBOpen(ctx, root) })
	}))
	mux.HandleFunc("/api/import", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Name, Path string
			Fresh      bool
		}
		if !decode(w, r, &in) {
			return
		}
		root, ok := a.SiteRoot(in.Name)
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Errorf("unknown project %q", in.Name))
			return
		}
		low := strings.ToLower(in.Path)
		if !strings.HasSuffix(low, ".sql") && !strings.HasSuffix(low, ".sql.gz") && !strings.HasSuffix(low, ".gz") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("choose a .sql or .sql.gz file"))
			return
		}
		if st, err := os.Stat(in.Path); err != nil || st.IsDir() {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("file not found: %s", in.Path))
			return
		}
		s.startJob(w, "Import "+filepath.Base(in.Path)+" into "+in.Name, func(ctx context.Context, a *app.App) error {
			return a.DBImport(ctx, root, in.Path, in.Fresh)
		})
	}))
	s.updateRoutes(mux)
	s.themeRoutes(mux)
	mux.HandleFunc("/api/mail", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		s.startJob(w, "Open the mail inbox", func(ctx context.Context, a *app.App) error { return a.MailInbox(ctx) })
	}))
	// The code a phone scans to open a shared project.
	mux.HandleFunc("/api/share-code", s.read(func(a *app.App, r *http.Request) (any, error) {
		u, ok := a.NetworkPageURL(r.URL.Query().Get("name"))
		if !ok {
			return nil, fmt.Errorf("this project is not shared on the network")
		}
		size, path, err := lan.Code(u)
		return map[string]any{"url": u, "size": size, "path": path}, err
	}))
	mux.HandleFunc("/api/share", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		var in struct {
			Name string
			Stop bool
			// Network means the local network, not the internet.
			Network bool
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Network {
			if in.Stop {
				s.startJob(w, "Stop sharing "+in.Name, func(ctx context.Context, a *app.App) error { return a.StopNetwork(ctx, in.Name) })
				return
			}
			s.startJob(w, "Share "+in.Name+" on this network", func(ctx context.Context, a *app.App) error { return a.ShareOnNetwork(ctx, in.Name) })
			return
		}
		if in.Stop {
			s.startJob(w, "Stop sharing "+in.Name, func(ctx context.Context, a *app.App) error { return a.StopShare(ctx, in.Name) })
			return
		}
		s.startJob(w, "Share "+in.Name, func(ctx context.Context, a *app.App) error {
			_, err := a.Share(ctx, in.Name)
			return err
		})
	}))
	mux.HandleFunc("/api/snapshots", s.read(func(a *app.App, r *http.Request) (any, error) {
		db, ok := a.SiteDB(r.URL.Query().Get("name"))
		if !ok {
			return nil, fmt.Errorf("unknown project %q", r.URL.Query().Get("name"))
		}
		return a.Snapshots(db), nil
	}))
	mux.HandleFunc("/api/snapshot", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct {
			Name, Label, Restore, Delete string
		}
		if !decode(w, r, &in) {
			return
		}
		db, ok := a.SiteDB(in.Name)
		if !ok {
			writeErr(w, http.StatusNotFound, fmt.Errorf("unknown project %q", in.Name))
			return
		}
		switch {
		case in.Delete != "":
			if err := a.DeleteSnapshot(db, in.Delete); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		case in.Restore != "":
			s.startJob(w, "Restore "+in.Restore+" into "+db, func(ctx context.Context, a *app.App) error {
				return a.RestoreSnapshot(ctx, db, in.Restore)
			})
		default:
			s.startJob(w, "Save a snapshot of "+db, func(ctx context.Context, a *app.App) error {
				_, err := a.TakeSnapshot(ctx, db, in.Label)
				return err
			})
		}
	}))
	mux.HandleFunc("/api/pick-file", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		p, err := pickFile(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, map[string]string{"path": p})
	}))
	mux.HandleFunc("/api/doctor-fix", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		s.startJob(w, "Apply safe fixes", func(ctx context.Context, a *app.App) error { return a.Doctor(ctx, true) })
	}))
	mux.HandleFunc("/api/ports", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		var in app.Ports
		if !decode(w, r, &in) {
			return
		}
		s.startJob(w, "Change the ports", func(ctx context.Context, a *app.App) error { return a.SetPorts(ctx, in) })
	}))
	mux.HandleFunc("/api/config", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in struct{ Key, Value string }
		if !decode(w, r, &in) {
			return
		}
		if err := a.SetConfig(in.Key, in.Value); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
}

// read wraps a GET handler that needs an App.
func (s *Server) read(f func(*app.App, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, err := s.newApp(io.Discard)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		defer a.Close()
		v, err := f(a, r)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, v)
	}
}

// post wraps a POST handler that needs an App for validation.
func (s *Server) post(f func(http.ResponseWriter, *http.Request, *app.App)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		a, err := s.newApp(io.Discard)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		defer a.Close()
		f(w, r, a)
	}
}

func (s *Server) startJob(w http.ResponseWriter, title string, run func(context.Context, *app.App) error) {
	j, err := s.jobs.start(title, func(ctx context.Context, out io.Writer) error {
		a, err := s.newApp(out)
		if err != nil {
			return err
		}
		defer a.Close()
		return run(ctx, a)
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, map[string]string{"job": j.ID})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("bad request: %w", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// OpenBrowser opens url in the default browser.
func OpenBrowser(u string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	}
	return exec.Command("open", u).Start()
}
