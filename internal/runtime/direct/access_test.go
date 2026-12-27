package direct

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		must(os.WriteFile(file(networkSite("shop")), []byte(old), 0o600))
		if !mac && !r.WebAccessStale() { // on a Mac the other files stay as they are
			t.Errorf("mac=%v: a newly shared project must be noticed", mac)
		}
		blog, pma = apply()
		shop, _ := os.ReadFile(file(networkSite("shop")))
		if string(shop) != old {
			t.Errorf("mac=%v: the shared project must be open:\n%s", mac, shop)
		}
		if !strings.Contains(blog, "deny all;") && !strings.Contains(blog, "abort @network") {
			t.Errorf("mac=%v: the other projects must stay closed:\n%s", mac, blog)
		}
		if !strings.Contains(pma, "deny all;") && !strings.Contains(pma, "abort @network") {
			t.Errorf("mac=%v: phpMyAdmin must stay closed:\n%s", mac, pma)
		}
	}
}
