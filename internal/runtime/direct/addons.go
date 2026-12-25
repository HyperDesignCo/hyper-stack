package direct

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hyperdesign/hyper-stack/internal/download"
)

// laravelExtensions are enabled on top of BaseExtensions for the PHP versions
// that have them: what Laravel and its usual packages can make use of. The macOS
// builds have the same ones compiled in, except pdo_pgsql.
var laravelExtensions = map[string][]string{
	"8.5": {"bz2", "ftp", "gmp", "pdo_pgsql", "pgsql", "soap", "sockets", "xsl", "redis", "apcu", "imagick"},
}

type addon struct{ name, version, sha256 string }

// addonBuilds are the extensions php.net builds apart from PHP (64-bit, not
// thread safe, as our PHP is). php.net publishes no checksums for them, so each
// file is pinned here, taken from the download over HTTPS.
var addonBuilds = map[string][]addon{
	"8.5": {
		{"redis", "6.4.0", "908b31727f26911354dde0c773f9b5f2388d49ad6caded236f34d3b4dd87cc26"},
		{"apcu", "5.2.0", "cde946b0feec5fc96a2b16c8c6c0aa4e7d0a377ad44962f3429979378f97cbe6"},
		{"imagick", "3.8.1", "67ab8675e59cbbbefd3462c91be662670592f5d02d862f5ee480d9e4707b1fc0"},
	},
}

func (a addon) artifact(php string) Artifact {
	return Artifact{
		Name: a.name + " for PHP " + php,
		URL: fmt.Sprintf("https://downloads.php.net/~windows/pecl/releases/%s/%s/php_%s-%s-%s-nts-vs17-x64.zip",
			a.name, a.version, a.name, a.version, php),
		Algo: download.SHA256, Checksum: a.sha256,
	}
}

// defaultExtensions are the ones a PHP version gets without being asked.
func (r *Runtime) defaultExtensions(version string) []string {
	out := slices.Clone(BaseExtensions)
	if !isMac() {
		out = append(out, laravelExtensions[version]...)
	}
	return out
}

// ensureAddons adds the separately built extensions to an installed PHP (once).
func (r *Runtime) ensureAddons(version string) error {
	for _, a := range addonBuilds[version] {
		marker := filepath.Join(r.phpDir(version), "ext", ".hyper-"+a.name)
		if b, _ := os.ReadFile(marker); string(b) == a.sha256 {
			continue
		}
		if err := r.installAddon(a, version); err != nil {
			return fmt.Errorf("%s: %w", a.name, err)
		}
		if err := os.WriteFile(marker, []byte(a.sha256), 0o644); err != nil { //nolint:gosec // inside our own data directory
			return err
		}
	}
	return nil
}

func (r *Runtime) installAddon(a addon, version string) error {
	art := a.artifact(version)
	archive := filepath.Join(r.P.Root, "cache", filepath.Base(art.URL))
	if err := r.fetch(art, archive); err != nil {
		return err
	}
	tmp := filepath.Join(r.P.Bin, "php", version+"-"+a.name+".tmp")
	_ = os.RemoveAll(tmp)
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := download.Unpack(archive, tmp, false); err != nil {
		return err
	}
	return placeAddon(tmp, r.phpDir(version), a.name)
}

// placeAddon moves an unpacked extension into a PHP folder. The libraries it
// brings go next to php.exe, where Windows looks for them; the extension itself
// goes last, so php.ini never enables one whose libraries are missing.
func placeAddon(from, phpDir, name string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	main := "php_" + name + ".dll"
	for _, e := range entries {
		if e.IsDir() || e.Name() == main || !strings.EqualFold(filepath.Ext(e.Name()), ".dll") {
			continue
		}
		if err := os.Rename(filepath.Join(from, e.Name()), filepath.Join(phpDir, e.Name())); err != nil {
			return err
		}
	}
	return os.Rename(filepath.Join(from, main), filepath.Join(phpDir, "ext", main))
}
