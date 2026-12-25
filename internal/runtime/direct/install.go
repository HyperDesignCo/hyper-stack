package direct

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/internal/download"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
	"github.com/hyperdesign/hyper-stack/templates"
)

// BaseExtensions are enabled for every PHP version (what Laravel needs).
var BaseExtensions = []string{"curl", "fileinfo", "gd", "intl", "mbstring", "exif", "mysqli", "openssl", "pdo_mysql", "pdo_sqlite", "sodium", "sqlite3", "zip"}

// Runtime manages official binaries under the Hyper Stack data directory.
type Runtime struct {
	P   config.Paths
	S   config.Settings
	Log func(format string, args ...any)
}

// New creates a Runtime. log may be nil.
func New(p config.Paths, s config.Settings, log func(string, ...any)) *Runtime {
	if log == nil {
		log = func(string, ...any) {}
	}
	return &Runtime{P: p, S: s, Log: log}
}

var _ rt.Runtime = (*Runtime)(nil)

// Name implements runtime.Runtime.
func (r *Runtime) Name() string { return "direct" }

// Paths implements runtime.Runtime.
func (r *Runtime) Paths() rt.RuntimePaths {
	return rt.RuntimePaths{Data: r.P.Root, Logs: r.P.Logs, Config: r.P.Run}
}

// Directory helpers.
func (r *Runtime) nginxDir() string       { return filepath.Join(r.P.Bin, "nginx") }
func (r *Runtime) mysqlDir() string       { return filepath.Join(r.P.Bin, "mysql") }
func (r *Runtime) phpDir(v string) string { return filepath.Join(r.P.Bin, "php", v) }
func (r *Runtime) nodeDir() string        { return filepath.Join(r.P.Bin, "node") }
func (r *Runtime) pmaDir() string         { return filepath.Join(r.P.Bin, "phpmyadmin") }
func (r *Runtime) composerPhar() string   { return filepath.Join(r.P.Bin, "composer", "composer.phar") }
func (r *Runtime) caBundle() string       { return filepath.Join(r.P.Bin, "cacert.pem") }
func (r *Runtime) mysqlData() string      { return filepath.Join(r.P.Root, "data", "mysql") }
func (r *Runtime) nginxRun() string       { return filepath.Join(r.P.Run, "nginx") }

// PHPExe and PHPCgi return php binaries for a version.
func (r *Runtime) PHPExe(v string) string { return filepath.Join(r.phpDir(v), binName("php")) }
func (r *Runtime) phpCgi(v string) string { return filepath.Join(r.phpDir(v), "php-cgi.exe") }

// NodeDir returns the Node install directory (contains node.exe and npm.cmd on Windows).
func (r *Runtime) NodeDir() string { return r.nodeDir() }

// NodeBinDir is the folder to put on PATH to run node and npm: the install
// folder itself on Windows, its bin/ on macOS.
func (r *Runtime) NodeBinDir() string {
	if isMac() {
		return filepath.Join(r.nodeDir(), "bin")
	}
	return r.nodeDir()
}

// ComposerPhar returns the composer.phar path.
func (r *Runtime) ComposerPhar() string { return r.composerPhar() }

// PMADir returns the phpMyAdmin directory.
func (r *Runtime) PMADir() string { return r.pmaDir() }

// FPMPort returns the port of worker i of a PHP version ("8.3" -> base+30+i).
func (r *Runtime) FPMPort(version string, i int) int {
	major, minor := 8, 0
	if parts := strings.Split(version, "."); len(parts) == 2 {
		_, _ = fmt.Sscanf(parts[0], "%d", &major)
		_, _ = fmt.Sscanf(parts[1], "%d", &minor)
	}
	slot := minor * 10 // 8.2 -> +20, 8.3 -> +30, 8.4 -> +40: unchanged for existing installs
	if major < 8 {
		slot += 100 // 7.4 -> +140, so it never shares ports with 8.4
	}
	// Editors listen for Xdebug on 9003, which is also PHP 8.0's fourth worker.
	// Its workers step aside while Xdebug is on.
	if first := r.S.FPMBasePort + slot; r.S.PHP.XdebugOn() && first <= config.XdebugPort && config.XdebugPort < first+FPMWorkers {
		slot += 200
	}
	return r.S.FPMBasePort + slot + i
}

// FPMWorkers is the number of php-cgi processes per version (php-cgi on
// Windows handles one request at a time, so several run behind an upstream).
const FPMWorkers = 4

// UpstreamName is the nginx upstream for a PHP version.
func UpstreamName(version string) string { return "php" + strings.ReplaceAll(version, ".", "") }

// EnsureInstalled downloads and configures everything in spec.
func (r *Runtime) EnsureInstalled(ctx context.Context, spec rt.StackSpec) error {
	if err := r.requireSupported(); err != nil {
		return err
	}
	if err := r.P.Ensure(); err != nil {
		return err
	}
	if isMac() {
		if err := r.ensureMacTools(ctx, spec); err != nil {
			return err
		}
	} else {
		if err := r.installArtifact(Nginx(), r.nginxDir()); err != nil {
			return err
		}
		if err := r.installArtifact(MySQLWindows(), r.mysqlDir()); err != nil {
			return err
		}
	}
	if !fileExists(r.caBundle()) {
		ca, err := CABundle(ctx)
		if err != nil {
			return err
		}
		if err := r.installFile(ca, r.caBundle()); err != nil {
			return err
		}
	}
	if !fileExists(r.composerPhar()) {
		comp, err := Composer(ctx)
		if err != nil {
			return err
		}
		if err := r.installFile(comp, r.composerPhar()); err != nil {
			return err
		}
	}
	if !isMac() && !r.isInstalled(r.nodeDir()) {
		node, err := NodeWindows(ctx, spec.NodeVersion)
		if err != nil {
			return err
		}
		if err := r.installArtifact(node, r.nodeDir()); err != nil {
			return err
		}
	}
	if !r.isInstalled(r.pmaDir()) {
		pma, err := PHPMyAdmin(ctx)
		if err != nil {
			return err
		}
		if err := r.installArtifact(pma, r.pmaDir()); err != nil {
			return err
		}
	}
	for _, v := range spec.PHPVersions {
		if _, err := r.EnsurePHP(ctx, v, nil); err != nil {
			return err
		}
	}
	return nil
}

// EnsurePHP installs a PHP version and (re)writes its php.ini with the base
// extensions plus extra ones. Extra extensions must be bundled with PHP.
func (r *Runtime) EnsurePHP(ctx context.Context, version string, extra []string) (rt.PHPInstall, error) {
	if err := r.requireSupported(); err != nil {
		return rt.PHPInstall{}, err
	}
	if isMac() {
		return r.ensurePHPMac(version, extra)
	}
	if !r.isInstalled(r.phpDir(version)) {
		art, err := PHPWindows(ctx, version)
		if err != nil {
			return rt.PHPInstall{}, err
		}
		if err := r.installArtifact(art, r.phpDir(version)); err != nil {
			return rt.PHPInstall{}, err
		}
	}
	if err := r.ensureAddons(version); err != nil {
		// A project should still start: the next start tries again.
		r.Log("Some extensions of PHP %s are not ready: %v", version, err)
	}
	if r.S.PHP.XdebugOn() {
		// Offline, a project should still start: it just has no debugger yet.
		if err := r.EnsureXdebug(ctx, version); err != nil {
			r.Log("Xdebug for PHP %s is not ready: %v", version, err)
		}
	}
	if err := r.writePHPIni(version, extra); err != nil {
		return rt.PHPInstall{}, err
	}
	return rt.PHPInstall{Version: version, Binary: r.PHPExe(version), FPMAddr: UpstreamName(version)}, nil
}

func (r *Runtime) writePHPIni(version string, extra []string) error {
	dir := r.phpDir(version)
	ext := filepath.Join(dir, "ext")
	builtin, err := r.builtinExtensions(version)
	if err != nil {
		return err
	}
	isExtra := map[string]bool{}
	for _, e := range extra {
		isExtra[e] = true
	}
	seen := map[string]bool{}
	var enable []string
	for _, e := range append(r.defaultExtensions(version), extra...) {
		if seen[e] {
			continue
		}
		seen[e] = true
		if _, err := os.Stat(filepath.Join(ext, "php_"+e+".dll")); err == nil {
			enable = append(enable, e)
			continue
		}
		// PHP 7 calls the GD extension "gd2".
		if e == "gd" {
			if _, err := os.Stat(filepath.Join(ext, "php_gd2.dll")); err == nil {
				enable = append(enable, "gd2")
				continue
			}
		}
		if builtin[strings.ToLower(e)] {
			continue
		}
		if !isExtra[e] {
			// Something we enable by default that this build lacks (the macOS
			// static build has no pdo_sqlite). Not worth blocking the install for.
			r.Log("PHP %s has no %s extension; carrying on without it", version, e)
			continue
		}
		if isMac() {
			return fmt.Errorf("PHP %s extension %q is not included in the static PHP build for macOS. "+
				"Remove it from \"extensions\" in hyper.json or ask the platform team to add support", version, e)
		}
		return fmt.Errorf("PHP %s extension %q is not bundled with the official Windows build. "+
			"Remove it from \"extensions\" in hyper.json or ask the platform team to add support", version, e)
	}
	xdebug := r.xdebugLoaded(version)
	opcacheDir := filepath.Join(r.P.Run, "opcache", version)
	if xdebug != "" {
		opcacheDir += "-xdebug" // files compiled without Xdebug have no places to stop at
	}
	if err := os.MkdirAll(opcacheDir, 0o755); err != nil {
		return err
	}
	ini, err := templates.Render("php.ini.tmpl", map[string]any{
		"LogFile":    filepath.ToSlash(filepath.Join(r.P.Logs, "php-"+version+".log")),
		"ExtDir":     ext,
		"CABundle":   r.caBundle(),
		"Extensions": enable,
		"OpcacheDir": filepath.ToSlash(opcacheDir),
		"PHP":        r.S.PHP,
		"Xdebug":     filepath.ToSlash(xdebug),
		"XdebugPort": config.XdebugPort,
		"Static":     isMac(), // a static PHP has its extensions built in
		// From PHP 8.5 on OPcache is part of PHP itself, and loading it is an error.
		"OpcacheFile": fileExists(filepath.Join(ext, "php_opcache.dll")),
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "php.ini"), []byte(ini), 0o644) //nolint:gosec // config inside our own data directory
}

// builtinExtensions lists extensions compiled into php.exe.
func (r *Runtime) builtinExtensions(version string) (map[string]bool, error) {
	out, err := exec.Command(r.PHPExe(version), "-n", "-m").Output()
	if err != nil {
		return nil, fmt.Errorf("cannot run %s: %w", r.PHPExe(version), err)
	}
	m := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(strings.ToLower(l)); l != "" && !strings.HasPrefix(l, "[") {
			m[l] = true
		}
	}
	return m, nil
}

const installedMarker = ".hyper-installed"

// installArtifact downloads, verifies and unpacks into dest atomically.
func (r *Runtime) installArtifact(a Artifact, dest string) error {
	if b, _ := os.ReadFile(filepath.Join(dest, installedMarker)); string(b) == a.Checksum {
		return nil
	}
	cache := filepath.Join(r.P.Root, "cache", filepath.Base(a.URL))
	if err := r.fetch(a, cache); err != nil {
		return err
	}
	r.Log("Unpacking %s", a.Name)
	tmp := dest + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := download.Unpack(cache, tmp, a.StripTop); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, installedMarker), []byte(a.Checksum), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return fmt.Errorf("cannot replace %s (is a service using it?): %w", dest, err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// installFile downloads a single (non-archive) file.
func (r *Runtime) installFile(a Artifact, dest string) error {
	return r.fetch(a, dest)
}

func (r *Runtime) fetch(a Artifact, dest string) error {
	r.Log("Downloading %s", a.Name)
	last := -1
	return download.File(context.Background(), a.URL, dest, a.Algo, a.Checksum, func(done, total int64) {
		if total <= 0 {
			return
		}
		if pct := int(done * 100 / total); last < 0 || pct/10 != last/10 {
			last = pct
			r.Log("  %s: %d%%", a.Name, pct)
		}
	})
}

// isInstalled reports whether a component finished unpacking (no network needed).
func (r *Runtime) isInstalled(dest string) bool {
	return fileExists(filepath.Join(dest, installedMarker))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
