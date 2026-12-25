package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/hyperdesign/hyper-stack/internal/app"
)

// The window's look is kept in the user's own Hyper Stack folder, not by the
// page: a page's storage is lost when the dashboard gets another port.
type windowPrefs struct {
	Theme string `json:"theme"` // "light", "dark", or "" for the same as the system
}

func prefsFile(a *app.App) string { return filepath.Join(a.P.Home, "window.json") }

func readPrefs(a *app.App) windowPrefs {
	var p windowPrefs
	b, err := os.ReadFile(prefsFile(a))
	if err != nil || json.Unmarshal(b, &p) != nil || !validTheme(p.Theme) {
		return windowPrefs{}
	}
	return p
}

func validTheme(t string) bool { return t == "" || t == "light" || t == "dark" }

func (s *Server) themeRoutes(mux *http.ServeMux) {
	// A script, so the page knows its colors before anything is drawn.
	mux.HandleFunc("/window/choice.js", func(w http.ResponseWriter, r *http.Request) {
		if !s.authed(r) {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		var p windowPrefs
		if a, err := s.newApp(io.Discard); err == nil {
			p = readPrefs(a)
			a.Close()
		}
		w.Header().Set("Content-Type", "text/javascript")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "window.savedTheme = %q;\n", p.Theme)
	})
	mux.HandleFunc("/api/appearance", s.post(func(w http.ResponseWriter, r *http.Request, a *app.App) {
		var in windowPrefs
		if !decode(w, r, &in) {
			return
		}
		if !validTheme(in.Theme) {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown appearance %q", in.Theme))
			return
		}
		b, _ := json.Marshal(in)
		err := os.MkdirAll(a.P.Home, 0o755) //nolint:gosec // the user's own folder, like the rest of it
		if err == nil {
			err = os.WriteFile(prefsFile(a), b, 0o600)
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, in)
	}))
}
