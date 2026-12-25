package direct

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// oldBodyLimit matches the upload limit older versions wrote in nginx site files.
var oldBodyLimit = regexp.MustCompile(`(?m)^[ \t]*client_max_body_size [^;\n]*;\r?\n`)

// rewriteSites applies change to every site file of the web server.
func (r *Runtime) rewriteSites(change func(name, conf string) string) error {
	files, _ := filepath.Glob(filepath.Join(r.webSitesDir(), "*"+r.webSiteExt()))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if next := change(strings.TrimSuffix(filepath.Base(f), r.webSiteExt()), string(b)); next != string(b) {
			if err := os.WriteFile(f, []byte(next), 0o644); err != nil { //nolint:gosec // config inside our own data directory
				return err
			}
		}
	}
	return nil
}

// phpTimeout is how long nginx waits for PHP, in seconds: longer than PHP's own
// limit, so PHP reports the problem, and long enough to sit at a breakpoint.
func (r *Runtime) phpTimeout() int {
	if r.S.PHP.MaxSeconds == 0 {
		return 86400
	}
	t := max(r.S.PHP.MaxSeconds+30, 60)
	if r.S.PHP.XdebugOn() {
		t = max(t, 3600)
	}
	return t
}

// InstalledPHP lists the PHP versions on this machine.
func (r *Runtime) InstalledPHP() []string {
	var out []string
	entries, _ := os.ReadDir(filepath.Join(r.P.Bin, "php"))
	for _, e := range entries {
		if e.IsDir() && r.isInstalled(r.phpDir(e.Name())) && !strings.HasSuffix(e.Name(), ".tmp") {
			out = append(out, e.Name())
		}
	}
	return out
}

// XdebugAvailable reports whether Xdebug can be used on this OS. The static PHP
// builds used on macOS have no Xdebug to go with them.
func (r *Runtime) XdebugAvailable() bool { return !isMac() }

func (r *Runtime) xdebugFile(version string) string {
	a, ok := XdebugWindows(version)
	if !ok {
		return ""
	}
	return filepath.Join(r.P.Bin, "xdebug", filepath.Base(a.URL))
}

// EnsureXdebug downloads Xdebug for a PHP version (once).
func (r *Runtime) EnsureXdebug(_ context.Context, version string) error {
	if !r.XdebugAvailable() {
		return fmt.Errorf("xdebug is not available on macOS yet")
	}
	a, ok := XdebugWindows(version)
	if !ok {
		return fmt.Errorf("there is no Xdebug for PHP %s", version)
	}
	if fileExists(r.xdebugFile(version)) {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(r.P.Bin, "xdebug"), 0o755); err != nil {
		return err
	}
	return r.installFile(a, r.xdebugFile(version))
}

// xdebugLoaded is the Xdebug file php.ini must load, or "".
func (r *Runtime) xdebugLoaded(version string) string {
	if !r.S.PHP.XdebugOn() || !r.XdebugAvailable() {
		return ""
	}
	if f := r.xdebugFile(version); f != "" && fileExists(f) {
		return f
	}
	return ""
}

// ExtraExtensions reads back the extensions php.ini enables beyond the base
// ones (they came from a project's hyper.json).
func (r *Runtime) ExtraExtensions(version string) []string {
	base := map[string]bool{"gd2": true} // PHP 7's name for gd
	for _, e := range r.defaultExtensions(version) {
		base[e] = true
	}
	b, _ := os.ReadFile(filepath.Join(r.phpDir(version), "php.ini"))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if e, ok := strings.CutPrefix(strings.TrimSpace(l), "extension="); ok && !base[e] {
			out = append(out, e)
		}
	}
	return out
}

// RewritePHPIni writes php.ini again with the current settings, keeping the
// extensions that are enabled now.
func (r *Runtime) RewritePHPIni(version string) error {
	return r.writePHPIni(version, r.ExtraExtensions(version))
}
