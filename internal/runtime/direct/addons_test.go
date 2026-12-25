package direct

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/templates"
)

func TestAddonsArePinnedAndEnabled(t *testing.T) {
	for v, list := range addonBuilds {
		for _, a := range list {
			art := a.artifact(v)
			if len(art.Checksum) != 64 || !strings.HasPrefix(art.URL, "https://") || !strings.Contains(art.URL, "-"+v+"-nts-") {
				t.Errorf("PHP %s: %+v", v, art)
			}
			if !slices.Contains(laravelExtensions[v], a.name) {
				t.Errorf("PHP %s downloads %s but never enables it", v, a.name)
			}
		}
	}
}

func TestPlaceAddon(t *testing.T) {
	from, php := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(php, "ext"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"php_imagick.dll", "CORE_RL_png_.dll", "CORE_RL_png_.pdb", "LICENSE"} {
		if err := os.WriteFile(filepath.Join(from, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := placeAddon(from, php, "imagick"); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[string]bool{"ext/php_imagick.dll": true, "CORE_RL_png_.dll": true, "CORE_RL_png_.pdb": false, "LICENSE": false} {
		if fileExists(filepath.Join(php, f)) != want {
			t.Errorf("%s: present is not %v", f, want)
		}
	}
	if placeAddon(t.TempDir(), php, "redis") == nil {
		t.Error("an archive without the extension must be refused")
	}
}

func TestOpcacheIsLoadedOnlyWhenItIsAFile(t *testing.T) {
	for file, want := range map[bool]bool{true: true, false: false} {
		ini, err := templates.Render("php.ini.tmpl", map[string]any{"PHP": config.DefaultPHPSettings(), "OpcacheFile": file})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(ini, "zend_extension=opcache") != want {
			t.Errorf("PHP 8.5 has OPcache built in, and loading it is an error; with a file %v:\n%s", file, ini)
		}
	}
}

// Downloads about 70 MB, so it runs only when asked: HYPER_DOWNLOAD=<folder>.
func TestInstallPHP85ForReal(t *testing.T) {
	root := os.Getenv("HYPER_DOWNLOAD")
	if root == "" || isMac() {
		t.Skip("set HYPER_DOWNLOAD to a folder to run this")
	}
	r := New(config.PathsFor(root), config.DefaultSettings(), t.Logf)
	if err := r.P.Ensure(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.EnsurePHP(t.Context(), "8.5", nil); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(r.PHPExe("8.5"), "-c", r.phpDir("8.5"), "-m").CombinedOutput()
	if err != nil || strings.Contains(string(out), "Warning") {
		t.Fatalf("%v\n%s", err, out)
	}
	have := strings.Fields(strings.ToLower(string(out)))
	for _, e := range r.defaultExtensions("8.5") {
		if !slices.Contains(have, e) {
			t.Errorf("%s is not loaded", e)
		}
	}
	if extra := r.ExtraExtensions("8.5"); len(extra) != 0 {
		t.Errorf("default extensions are taken for a project's own: %v", extra)
	}
}
