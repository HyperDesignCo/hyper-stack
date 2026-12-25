package direct

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyperdesign/hyper-stack/internal/config"
)

// Site files of 0.9.1 and older answered every network, phpMyAdmin included.
func TestOldSiteFilesAreClosedToTheNetwork(t *testing.T) {
	for _, mac := range []bool{false, true} {
		r := asMac(t)
		old, closed := "https://x.test:8443 {\n    tls \"c\" \"k\"\n}\n", "abort @network"
		if !mac {
			goos = "windows"
			old, closed = "server {\n    listen 443 ssl;\n    root \"C:/x\";\n}\n", "listen 127.0.0.1:443 ssl;"
		}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(os.MkdirAll(r.webSitesDir(), 0o755))
		file := func(n string) string { return filepath.Join(r.webSitesDir(), n+r.webSiteExt()) }
		for _, n := range []string{"blog", PMASite} {
			must(os.WriteFile(file(n), []byte(old), 0o600))
		}
		apply := func() (blog, pma string) {
			must(r.rewriteSites(r.webAccess))
			b, _ := os.ReadFile(file("blog"))
			p, _ := os.ReadFile(file(PMASite))
			return string(b), string(p)
		}
		if !r.WebAccessStale() {
			t.Errorf("mac=%v: old files must be noticed", mac)
		}
		blog, pma := apply()
		must(r.markListening())
		if !strings.Contains(blog, closed) || !strings.Contains(pma, closed) || r.WebAccessStale() {
			t.Errorf("mac=%v: still open:\n%s%s", mac, blog, pma)
		}
		r.S.LANSites = true
		if !r.WebAccessStale() {
			t.Errorf("mac=%v: a changed setting must be noticed", mac)
		}
		blog, pma = apply()
		if blog != old {
			t.Errorf("mac=%v: the project must be open:\n%s", mac, blog)
		}
		if !strings.Contains(pma, "deny all;") && !strings.Contains(pma, "abort @network") {
			t.Errorf("mac=%v: phpMyAdmin must stay closed:\n%s", mac, pma)
		}
	}
	if config.DefaultSettings().LANSites {
		t.Error("closed must be the default")
	}
}
