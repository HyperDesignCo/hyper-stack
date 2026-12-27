package nginx

import (
	"strings"
	"testing"
)

func site() Site {
	return Site{Domain: "bazooka.test", Root: "C:/work/bazooka", FPMAddr: "127.0.0.1:9083",
		CertFile: "C:/hs/certs/bazooka.test.pem", KeyFile: "C:/hs/certs/bazooka.test-key.pem", LogDir: "C:/hs/logs"}
}

func TestRender(t *testing.T) {
	out, err := Render(site())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"server_name bazooka.test;",
		`root "C:/work/bazooka/public";`,
		"fastcgi_pass 127.0.0.1:9083;",
		`ssl_certificate "C:/hs/certs/bazooka.test.pem";`,
		"try_files $uri $uri/ /index.php?$query_string;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestRenderRejectsEmptyField(t *testing.T) {
	s := site()
	s.FPMAddr = ""
	if _, err := Render(s); err == nil {
		t.Fatal("expected error")
	}
}

func TestAliasesAreServedOverHTTPS(t *testing.T) {
	s := site()
	s.Aliases = []string{"bold-words-here.trycloudflare.com"}
	out, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "server_name bazooka.test bold-words-here.trycloudflare.com;") {
		t.Fatalf("the HTTPS server must answer to the alias:\n%s", out)
	}
	if strings.Count(out, "trycloudflare") != 1 {
		t.Fatal("only the HTTPS server gets the alias")
	}
}

func TestSetAccess(t *testing.T) {
	conf, err := Render(Site{Domain: "a.test", Root: "C:/w/a", FPMAddr: "php83", CertFile: "c", KeyFile: "k", LogDir: "l", HTTPPort: 80, HTTPSPort: 443})
	if err != nil {
		t.Fatal(err)
	}
	guard := "allow 127.0.0.1;\n    deny all;"
	local := SetAccess(conf, false, false)
	if !strings.Contains(local, "listen 127.0.0.1:80;") || !strings.Contains(local, "listen 127.0.0.1:443 ssl;") || strings.Contains(local, guard) {
		t.Errorf("local:\n%s", local)
	}
	if got := SetAccess(local, true, false); got != conf {
		t.Errorf("opening must give the original file back:\n%s", got)
	}
	private := SetAccess(conf, true, true)
	if !strings.Contains(private, "listen 443 ssl;") || strings.Count(private, guard) != 1 {
		t.Errorf("private:\n%s", private)
	}
	for _, lan := range []bool{true, false} {
		once := SetAccess(private, lan, true)
		if SetAccess(once, lan, true) != once || strings.Count(once, guard) != 1 {
			t.Errorf("lan=%v: not stable:\n%s", lan, once)
		}
	}
}

func TestRenderNetwork(t *testing.T) {
	s := site()
	s.Domain, s.HTTPSPort = "bazooka.local", 8443
	out, err := RenderNetwork(Network{Site: s, PageDir: "C:/hs/run/network/bazooka", Env: [][2]string{{"APP_URL", "https://bazooka.local:8443"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`root "C:/hs/run/network/bazooka";`, "return 302 https://$host:8443$request_uri;", "listen 8443 ssl;", `fastcgi_param APP_URL "https://bazooka.local:8443";`} {
		if strings.Count(out, want) != 1 {
			t.Errorf("want %q once:\n%s", want, out)
		}
	}
	if strings.Count(out, "server {") != 2 || strings.Contains(out, "return 301") {
		t.Errorf("the page replaces the redirect:\n%s", out)
	}
}
