package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func envWith(a *App, db string) string {
	return "DB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_PORT=" + a.mysqlPort() + "\nDB_DATABASE=" + db + "\n"
}

func started(t *testing.T, a *App, name string) string {
	t.Helper()
	dir := mkProject(t, a, name, "")
	if err := a.saveSite(Site{Name: name, Domain: name + ".test", Root: dir, PHP: "8.3", Database: name, Auto: true, SetupDone: true}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAStartedProjectKeepsTheDatabaseInItsEnv(t *testing.T) {
	a := installedApp(t)
	dir := started(t, a, "shop")
	env := filepath.Join(dir, ".env")
	for _, c := range []struct{ env, want string }{
		{"", "shop"},
		{envWith(a, "old_shop"), "old_shop"},
		{envWith(a, `"Old-Shop"`), "old-shop"},
		{envWith(a, "laravel"), "shop"}, // a fresh copy of .env.example
		{envWith(a, "${APP_NAME}"), "shop"},
		{envWith(a, "x`; DROP"), "shop"},
		{strings.Replace(envWith(a, "live"), "127.0.0.1", "db.example.com", 1), "shop"},
		{strings.Replace(envWith(a, "live"), a.mysqlPort(), "1", 1), "shop"},
		{strings.Replace(envWith(a, "live"), "=mysql", "=sqlite", 1), "shop"},
	} {
		write(t, env, c.env)
		cfg, _, err := a.resolve(dir)
		if err != nil || cfg.Database.Name != c.want {
			t.Errorf("resolve with %q: %v %v, want %s", c.env, cfg.Database.Name, err, c.want)
		}
		if s, _ := a.loadSite("shop"); s.Database != c.want {
			t.Errorf("site with %q: %s, want %s", c.env, s.Database, c.want)
		}
	}
}

func TestANewProjectGetsItsOwnDatabase(t *testing.T) {
	a := installedApp(t)
	dir := mkProject(t, a, "copy", "")
	write(t, filepath.Join(dir, ".env"), envWith(a, "original"))
	check := func(when string) {
		t.Helper()
		if cfg, _, err := a.resolve(dir); err != nil || cfg.Database.Name != "copy" {
			t.Errorf("%s: %v %v", when, cfg.Database.Name, err)
		}
	}
	check("never started")
	// Its first start stopped before .env was written.
	if err := a.saveSite(Site{Name: "copy", Root: dir, PHP: "8.3", Database: "copy", Auto: true}); err != nil {
		t.Fatal(err)
	}
	check("first start not finished")
}

func TestChangingTheMySQLPortKeepsTheDatabase(t *testing.T) {
	a := installedApp(t)
	dir := started(t, a, "shop")
	write(t, filepath.Join(dir, ".env"), envWith(a, "old_shop"))
	if err := a.SetConfig("mysql_port", "3399"); err != nil {
		t.Fatal(err)
	}
	if cfg, _, err := a.resolve(dir); err != nil || cfg.Database.Name != "old_shop" {
		t.Errorf("%v %v", cfg.Database.Name, err)
	}
}

func TestADatabaseNamedInAnotherEnvIsNotDeleted(t *testing.T) {
	a := installedApp(t)
	old, shop := started(t, a, "ackd"), started(t, a, "ackd12")
	check := func(want string) {
		t.Helper()
		_, err := a.CheckRemoval(Removal{Root: old, Database: true})
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%v, want %q", err, want)
		}
	}
	check("")
	write(t, filepath.Join(shop, ".env"), envWith(a, "ackd"))
	check("ackd12 uses the database ackd too")
	write(t, filepath.Join(shop, ".env"), envWith(a, "ackd12")+"DB_DATABASE_GEN=ACKD\n")
	check("ackd12 uses the database ackd too")
	write(t, filepath.Join(shop, ".env"), envWith(a, "ackd12"))
	check("")
	never := mkProject(t, a, "never", "")
	write(t, filepath.Join(never, ".env"), "DB_DATABASE=ackd\n")
	check("never uses the database ackd too")
}
