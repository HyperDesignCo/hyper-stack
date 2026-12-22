package ui

import (
	"context"
	"net/http"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/update"
)

// checkEvery is how long a "newest version" answer is reused.
const checkEvery = 6 * time.Hour

func (s *Server) updateRoutes(mux *http.ServeMux) {
	// GET: is a newer version out? ?force=1 asks GitHub again.
	mux.HandleFunc("/api/update", s.read(func(_ *app.App, r *http.Request) (any, error) {
		age := checkEvery
		if r.URL.Query().Get("force") == "1" {
			age = 0
		}
		return update.Cached(r.Context(), age)
	}))
	mux.HandleFunc("/api/update-install", s.post(func(w http.ResponseWriter, r *http.Request, _ *app.App) {
		s.startJob(w, "Update Hyper Stack", func(ctx context.Context, a *app.App) error {
			return update.InstallNewest(ctx, a.Out)
		})
	}))
}
