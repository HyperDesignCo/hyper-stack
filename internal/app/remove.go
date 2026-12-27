package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Removal says what to remove together with a project's place in the list.
type Removal struct {
	Root     string // the project's folder
	Folder   bool   // move the folder to the Recycle Bin (the Trash on a Mac)
	Database bool   // delete the database, after saving a snapshot of it
}

// CheckRemoval validates r before anything changes and returns the project. A
// folder in www that was never started has a name and a root only.
func (a *App) CheckRemoval(r Removal) (Site, error) {
	if err := a.requireInstalled(); err != nil {
		return Site{}, err
	}
	site, known := Site{}, false
	for _, s := range a.sites() {
		if samePath(s.Root, r.Root) {
			site, known = s, true
		}
	}
	if !known {
		for _, d := range a.Discover() {
			if samePath(d.Root, r.Root) {
				site, known = Site{Name: d.Name, Root: d.Root}, true
			}
		}
	}
	if !known {
		return Site{}, fmt.Errorf("there is no project in %s", r.Root)
	}
	if r.Folder {
		if err := a.folderRemovable(site.Root); err != nil {
			return Site{}, err
		}
	}
	if r.Database {
		if err := a.databaseRemovable(site); err != nil {
			return Site{}, err
		}
	}
	return site, nil
}

// folderRemovable refuses a folder that holds more than the project.
func (a *App) folderRemovable(root string) error {
	home, _ := os.UserHomeDir()
	for _, keep := range []string{a.P.Root, a.P.WWW, home} {
		if keep != "" && inside(keep, root) {
			return fmt.Errorf("the folder %s holds more than this project, so it is not deleted", root)
		}
	}
	if inside(root, a.P.Root) && !inside(root, a.P.WWW) {
		return fmt.Errorf("the folder %s belongs to Hyper Stack, so it is not deleted", root)
	}
	for _, s := range a.sites() {
		if !samePath(s.Root, root) && inside(s.Root, root) {
			return fmt.Errorf("the project %s is inside %s, so that folder is not deleted", s.Name, root)
		}
	}
	return nil
}

// databaseRemovable refuses a database that something else needs.
func (a *App) databaseRemovable(site Site) error {
	if site.Database == "" {
		return fmt.Errorf("%s was never started, so it has no database here", site.Name)
	}
	if slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema", "phpmyadmin"}, strings.ToLower(site.Database)) {
		return fmt.Errorf("the database %s belongs to MySQL itself, so it is not deleted", site.Database)
	}
	used := func(root, db string) error {
		if samePath(root, site.Root) {
			return nil
		}
		// Its .env may name another database than the one known here, or more than one.
		if !slices.ContainsFunc(append(envDatabases(root), db), func(n string) bool { return strings.EqualFold(n, site.Database) }) {
			return nil
		}
		return fmt.Errorf("the project in %s uses the database %s too, so it is not deleted", root, site.Database)
	}
	for _, s := range a.sites() {
		if err := used(s.Root, s.Database); err != nil {
			return err
		}
	}
	for _, dir := range a.allFolders() { // also those that were never started, or removed from the list
		db := ""
		if cfg, _, err := a.resolve(dir); err == nil {
			db = cfg.Database.Name
		}
		if err := used(dir, db); err != nil {
			return err
		}
	}
	return nil
}

// RemoveProject stops a project and takes it off the list, with its folder and
// database if asked for. Each step that can fail comes before the project
// leaves the list, so it can be tried again.
func (a *App) RemoveProject(ctx context.Context, r Removal) error {
	site, err := a.CheckRemoval(r)
	if err != nil {
		return err
	}
	registered := site.Domain != ""
	if registered {
		if err := a.StopSite(ctx, site.Name); err != nil {
			return err
		}
	}
	if r.Database {
		a.RT.Log = a.logf
		if err := a.RT.EnsureMySQL(ctx); err != nil {
			return err
		}
		n, err := a.RT.TableCount(ctx, site.Database)
		if err != nil {
			return err
		}
		if n > 0 {
			if _, err := a.TakeSnapshot(ctx, site.Database, "before-removal"); err != nil {
				return fmt.Errorf("nothing was deleted, because saving a snapshot of the database first failed: %w", err)
			}
		}
	}
	if r.Folder && dirExists(site.Root) {
		a.say("Moving %s to the %s", site.Root, trashName)
		if err := moveToTrash(site.Root); err != nil {
			return fmt.Errorf("the folder was not moved to the %s. Close the programs that use it, then try again: %w", trashName, err)
		}
	}
	if r.Database {
		if err := a.RT.DropDatabase(ctx, site.Database); err != nil {
			return err
		}
		a.say("Deleted the database %s", site.Database)
	}
	if registered {
		if err := a.ForgetSite(ctx, site.Name); err != nil {
			return err
		}
	} else if err := a.setRemoved(site.Root, true); err != nil {
		return err
	}
	a.say("Removed %s", site.Name)
	return nil
}

// isRemoved reports whether a folder in www was taken off the list.
func (a *App) isRemoved(dir string) bool {
	return slices.ContainsFunc(a.S.Removed, func(p string) bool { return samePath(p, dir) })
}

// setRemoved takes a folder off the list, or puts it back. Folders in www are
// found by themselves, so the ones to leave out must be remembered. A folder
// off the list does not start at sign-in either.
func (a *App) setRemoved(dir string, removed bool) error {
	if !removed && !a.isRemoved(dir) {
		return nil
	}
	s, err := a.P.LoadSettings() // the saved ones: a copy may be stale
	if err != nil {
		return err
	}
	other := func(list []string) []string {
		return slices.DeleteFunc(slices.Clone(list), func(p string) bool { return samePath(p, dir) })
	}
	// A folder that is gone is forgotten: a new one of the same name is a new project.
	s.Removed = slices.DeleteFunc(other(s.Removed), func(p string) bool { return !dirExists(p) })
	if removed {
		s.Autostart = other(s.Autostart)
		if inside(dir, a.P.WWW) && dirExists(dir) {
			s.Removed = append(s.Removed, filepath.Clean(dir))
			sort.Strings(s.Removed)
		}
	}
	if err := a.P.SaveSettings(s); err != nil {
		return err
	}
	a.S.Removed, a.S.Autostart = s.Removed, s.Autostart
	return nil
}
