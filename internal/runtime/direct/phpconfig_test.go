package direct

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hyperdesign/hyper-stack/internal/config"
	"github.com/hyperdesign/hyper-stack/templates"
)

func renderIni(t *testing.T, s config.PHPSettings, xdebug string) string {
	t.Helper()
	out, err := templates.Render("php.ini.tmpl", map[string]any{
		"LogFile": "log", "ExtDir": "ext", "CABundle": "", "Extensions": []string{"curl"}, "OpcacheDir": "oc",
		"PHP": s, "Xdebug": xdebug, "XdebugPort": config.XdebugPort, "Static": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(out, "\r\n", "\n") // a Windows checkout has CRLF templates
}

func TestIniCarriesTheSettings(t *testing.T) {
	s := config.PHPSettings{MemoryMB: 1024, UploadMB: 200, MaxSeconds: 0, MaxInputVars: 9000, Xdebug: config.XdebugOff}
	ini := renderIni(t, s, "")
	for _, want := range []string{"memory_limit = 1024M\n", "upload_max_filesize = 200M\n", "post_max_size = 208M\n", "max_execution_time = 0\n", "max_input_vars = 9000\n"} {
		if !strings.Contains(ini, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(ini, "xdebug") {
		t.Error("xdebug must not be mentioned while it is off")
	}
}

func TestIniLoadsXdebug(t *testing.T) {
	for mode, start := range map[string]string{config.XdebugTrigger: "trigger", config.XdebugAlways: "yes"} {
		s := config.DefaultPHPSettings()
		s.Xdebug = mode
		ini := renderIni(t, s, "C:/x y/php_xdebug.dll")
		for _, want := range []string{`zend_extension="C:/x y/php_xdebug.dll"` + "\n", "xdebug.start_with_request = " + start + "\n", "xdebug.client_port = 9003\n"} {
			if !strings.Contains(ini, want) {
				t.Errorf("%s: missing %q", mode, want)
			}
		}
	}
}

func TestEveryWindowsPHPHasAnXdebug(t *testing.T) {
	for _, v := range []string{"7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5"} {
		a, ok := XdebugWindows(v)
		if !ok || len(a.Checksum) != 64 || !strings.Contains(a.URL, "-"+v+"-") || !strings.Contains(a.URL, "nts") {
			t.Errorf("PHP %s: %+v", v, a)
		}
	}
}

// PHP 8.0's workers use 9000 to 9003, and editors listen for Xdebug on 9003.
func TestWorkersLeaveTheXdebugPortFree(t *testing.T) {
	r := &Runtime{S: config.DefaultSettings()}
	if r.FPMPort("8.0", 0) != 9000 {
		t.Fatal("without Xdebug the ports stay as they were")
	}
	r.S.PHP.Xdebug = config.XdebugTrigger
	seen := map[int]bool{config.XdebugPort: true}
	for _, v := range []string{"7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5"} {
		for i := 0; i < FPMWorkers; i++ {
			p := r.FPMPort(v, i)
			if seen[p] {
				t.Errorf("PHP %s worker %d: port %d is taken", v, i, p)
			}
			seen[p] = true
		}
	}
}

func TestPHPTimeout(t *testing.T) {
	r := &Runtime{S: config.DefaultSettings()}
	if got := r.phpTimeout(); got <= r.S.PHP.MaxSeconds {
		t.Errorf("nginx gives up after %ds, before PHP's own limit", got)
	}
	r.S.PHP.Xdebug = config.XdebugAlways
	if got := r.phpTimeout(); got < 3600 {
		t.Errorf("only %ds to sit at a breakpoint", got)
	}
}

func TestOldSiteFilesLoseTheirFixedLimit(t *testing.T) {
	old := "    error_log \"x\";\r\n\r\n    client_max_body_size 64M;\r\n\r\n    location / {\r\n"
	if got := oldBodyLimit.ReplaceAllString(old, ""); strings.Contains(got, "client_max_body_size") || !strings.Contains(got, "location / {") || !strings.Contains(got, "error_log") {
		t.Errorf("got %q", got)
	}
}

func TestMacSiteFilesFollowTheUploadLimit(t *testing.T) {
	r := asMac(t)
	if err := os.MkdirAll(r.webSitesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(r.webSitesDir(), "a.caddy")
	if err := os.WriteFile(f, []byte("    request_body {\n        max_size 64MB\n    }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.S.PHP.UploadMB = 200
	if err := r.writeWebConf(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if string(b) != "    request_body {\n        max_size 208MiB\n    }\n" {
		t.Errorf("got %q", b)
	}
	if r.XdebugAvailable() || r.EnsureXdebug(t.Context(), "8.3") == nil {
		t.Error("there is no Xdebug for the static macOS PHP")
	}
}

func TestExtraExtensionsAreReadBack(t *testing.T) {
	r := New(config.PathsFor(t.TempDir()), config.DefaultSettings(), nil)
	if err := os.MkdirAll(r.phpDir("7.4"), 0o755); err != nil {
		t.Fatal(err)
	}
	ini := "extension_dir = \"x\"\nextension=curl\nextension=gd2\nextension=soap\nzend_extension=opcache\n"
	if err := os.WriteFile(filepath.Join(r.phpDir("7.4"), "php.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := r.ExtraExtensions("7.4"); !reflect.DeepEqual(got, []string{"soap"}) {
		t.Errorf("got %v", got)
	}
}
