package app

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/project"
)

// A snapshot is a compressed copy of a project's database, kept in
// <install>/snapshots/<database>/<date>-<time>[-<label>].sql.gz, to restore in
// one step (for example before trying a migration).

// Snapshot describes one saved copy.
type Snapshot struct {
	Name    string    `json:"name"` // file name without .sql.gz
	Label   string    `json:"label"`
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
}

const snapExt = ".sql.gz"

var (
	snapName  = regexp.MustCompile(`^(\d{8}-\d{6})(?:-([a-z0-9-]+))?$`)
	labelJunk = regexp.MustCompile(`[^a-z0-9]+`)
)

func (a *App) snapDir(db string) string { return filepath.Join(a.P.Root, "snapshots", db) }

// ProjectDB is the database of the project in dir.
func (a *App) ProjectDB(dir string) (string, error) {
	cfg, _, err := project.Resolve(dir)
	if err != nil {
		return "", err
	}
	return cfg.Database.Name, nil
}

// Snapshots lists a database's snapshots, newest first.
func (a *App) Snapshots(db string) []Snapshot {
	entries, _ := os.ReadDir(a.snapDir(db))
	out := []Snapshot{}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), snapExt)
		m := snapName.FindStringSubmatch(name)
		if e.IsDir() || name == e.Name() || m == nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		t, _ := time.ParseInLocation("20060102-150405", m[1], time.Local)
		out = append(out, Snapshot{Name: name, Label: m[2], Created: t, Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// TakeSnapshot saves a copy of db. label is optional ("before migration").
func (a *App) TakeSnapshot(ctx context.Context, db, label string) (Snapshot, error) {
	if err := a.requireInstalled(); err != nil {
		return Snapshot{}, err
	}
	a.RT.Log = a.logf
	if err := a.RT.EnsureMySQL(ctx); err != nil {
		return Snapshot{}, err
	}
	name := time.Now().Format("20060102-150405")
	if l := strings.Trim(labelJunk.ReplaceAllString(strings.ToLower(label), "-"), "-"); l != "" {
		if len(l) > 40 {
			l = strings.Trim(l[:40], "-")
		}
		name += "-" + l
	}
	dir := a.snapDir(db)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Snapshot{}, err
	}
	final := filepath.Join(dir, name+snapExt)
	for i := 2; fileExists(final); i++ { // two in the same second
		final = filepath.Join(dir, fmt.Sprintf("%s-%d%s", name, i, snapExt))
	}
	name = strings.TrimSuffix(filepath.Base(final), snapExt)
	tmp := final + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return Snapshot{}, err
	}
	a.say("Saving a snapshot of %s", db)
	gz := gzip.NewWriter(f)
	err = a.RT.DumpDatabase(ctx, db, gz)
	if cerr := gz.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return Snapshot{}, err
	}
	for _, s := range a.Snapshots(db) {
		if s.Name == name {
			a.say("Snapshot saved: %s (%s)", name, humanSize(s.Size))
			return s, nil
		}
	}
	return Snapshot{}, fmt.Errorf("the snapshot was written but cannot be read back: %s", final)
}

// snapshotFile checks a snapshot name and returns its file.
func (a *App) snapshotFile(db, name string) (string, error) {
	name = strings.TrimSuffix(name, snapExt)
	if !snapName.MatchString(name) {
		return "", fmt.Errorf("%q is not a snapshot name. List them with: hyper db:snapshots", name)
	}
	f := filepath.Join(a.snapDir(db), name+snapExt)
	if _, err := os.Stat(f); err != nil {
		return "", fmt.Errorf("no snapshot %q for database %s. List them with: hyper db:snapshots", name, db)
	}
	return f, nil
}

// RestoreSnapshot replaces db with a snapshot. The current contents are saved
// as a snapshot first, so a restore can itself be undone.
func (a *App) RestoreSnapshot(ctx context.Context, db, name string) error {
	file, err := a.snapshotFile(db, name)
	if err != nil {
		return err
	}
	if err := a.requireInstalled(); err != nil {
		return err
	}
	a.RT.Log = a.logf
	if err := a.RT.EnsureMySQL(ctx); err != nil {
		return err
	}
	if n, err := a.RT.TableCount(ctx, db); err == nil && n > 0 {
		if _, err := a.TakeSnapshot(ctx, db, "before-restore"); err != nil {
			return fmt.Errorf("not restoring, because saving the current contents first failed: %w", err)
		}
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	// Said before the gzip reader opens: reading its header already prints progress.
	a.say("Restoring %s into %s", name, db)
	gz, err := gzip.NewReader(&progressReader{r: f, total: st.Size(), out: a.Out})
	if err != nil {
		return fmt.Errorf("%s is damaged: %w", file, err)
	}
	defer gz.Close()
	if err := a.RT.ResetDatabase(ctx, db); err != nil {
		return err
	}
	if err := a.RT.ImportSQL(ctx, db, io.Reader(gz)); err != nil {
		return fmt.Errorf("%w\nThe contents from before the restore are in the newest \"before-restore\" snapshot", err)
	}
	fmt.Fprintln(a.Out)
	a.say("Restored %s", name)
	return nil
}

// DeleteSnapshot removes one snapshot file.
func (a *App) DeleteSnapshot(db, name string) error {
	file, err := a.snapshotFile(db, name)
	if err != nil {
		return err
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	a.say("Deleted snapshot %s", strings.TrimSuffix(name, snapExt))
	return nil
}

// PrintSnapshots writes the list for the command line.
func (a *App) PrintSnapshots(db string) {
	list := a.Snapshots(db)
	if len(list) == 0 {
		a.say("No snapshots of %s yet. Save one with: hyper db:snapshot [label]", db)
		return
	}
	a.say("Snapshots of %s (newest first):", db)
	for _, s := range list {
		a.say("  %-45s %s  %8s", s.Name, s.Created.Format("2006-01-02 15:04"), humanSize(s.Size))
	}
	a.say("Restore one with: hyper db:restore <name>")
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
