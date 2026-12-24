package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/config"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	p := config.PathsFor(filepath.Join(t.TempDir(), "hs"))
	s := New(func(out io.Writer) (*app.App, error) { return app.NewAt(p, out, false) })
	s.port = 7480
	return s
}

func do(h http.Handler, method, target, host string, hdr map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = host
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func cookieFor(s *Server) map[string]string {
	return map[string]string{"Cookie": cookieName + "=" + s.token}
}

func TestRejectsWrongHost(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	for _, host := range []string{"evil.example:7480", "127.0.0.1:9999", "127.0.0.1"} {
		if w := do(h, "GET", "/api/state", host, cookieFor(s), ""); w.Code != http.StatusForbidden {
			t.Errorf("host %q: got %d, want 403 (DNS rebinding guard)", host, w.Code)
		}
	}
}

func TestAPIRequiresToken(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	if w := do(h, "GET", "/api/state", "127.0.0.1:7480", nil, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: got %d", w.Code)
	}
	if w := do(h, "GET", "/api/state", "127.0.0.1:7480", map[string]string{"Cookie": cookieName + "=wrong"}, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong cookie: got %d", w.Code)
	}
	if w := do(h, "GET", "/api/state", "127.0.0.1:7480", cookieFor(s), ""); w.Code != http.StatusOK {
		t.Fatalf("valid cookie: got %d: %s", w.Code, w.Body.String())
	}
}

func TestTokenURLSetsCookieThenRedirects(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	w := do(h, "GET", "/?t="+s.token, "127.0.0.1:7480", nil, "")
	if w.Code != http.StatusFound {
		t.Fatalf("got %d", w.Code)
	}
	c := w.Result().Cookies()
	if len(c) != 1 || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie must be HttpOnly + SameSite=Strict: %+v", c)
	}
	if w := do(h, "GET", "/?t=nope", "127.0.0.1:7480", nil, ""); w.Code != http.StatusForbidden {
		t.Fatalf("bad token: got %d", w.Code)
	}
	if w := do(h, "GET", "/", "127.0.0.1:7480", nil, ""); w.Code != http.StatusForbidden {
		t.Fatalf("page without cookie: got %d", w.Code)
	}
}

func TestPostNeedsCustomHeaderAndSameOrigin(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	ok := cookieFor(s)

	if w := do(h, "POST", "/api/config", "127.0.0.1:7480", ok, `{"key":"http_port","value":"8080"}`); w.Code != http.StatusForbidden {
		t.Errorf("missing X-Hyper: got %d, want 403", w.Code)
	}
	cross := map[string]string{"Cookie": ok["Cookie"], "X-Hyper": "1", "Origin": "https://evil.example"}
	if w := do(h, "POST", "/api/config", "127.0.0.1:7480", cross, `{"key":"http_port","value":"8080"}`); w.Code != http.StatusForbidden {
		t.Errorf("cross-site Origin: got %d, want 403", w.Code)
	}
	good := map[string]string{"Cookie": ok["Cookie"], "X-Hyper": "1", "Origin": "http://127.0.0.1:7480"}
	if w := do(h, "POST", "/api/config", "127.0.0.1:7480", good, `{"key":"http_port","value":"8080"}`); w.Code != http.StatusOK {
		t.Errorf("legit POST: got %d: %s", w.Code, w.Body.String())
	}
}

func TestLogNameCannotEscapeLogsFolder(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	for _, name := range []string{"..%5C..%5Csettings.json", "../x.log", "a%2Fb.log", "hosts"} {
		w := do(h, "GET", "/api/logs?file="+name, "127.0.0.1:7480", cookieFor(s), "")
		if w.Code == http.StatusOK {
			t.Errorf("log name %q must be rejected", name)
		}
	}
}

func TestJobWriteHandlesCarriageReturnAndArabic(t *testing.T) {
	j := &job{status: "running", started: time.Now()}
	io.WriteString(j, "Importing\n  10%\r  50%\r 100%\nمرحبا بالعالم\n")
	got := j.snapshot().Log
	if strings.Contains(got, "10%") || !strings.Contains(got, "100%") {
		t.Errorf("progress should collapse to the last value: %q", got)
	}
	if !strings.Contains(got, "مرحبا بالعالم") {
		t.Errorf("UTF-8 text corrupted: %q", got)
	}
}

func TestProjectAutostartAPI(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	// the test server's install folder is configured, so projects live in its www
	a, err := s.newApp(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	good := filepath.Join(a.P.WWW, "blog")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	hdr := map[string]string{"Cookie": cookieName + "=" + s.token, "X-Hyper": "1", "Origin": "http://127.0.0.1:7480"}

	body := func(path string, on bool) string {
		b, _ := json.Marshal(map[string]any{"path": path, "enabled": on})
		return string(b)
	}
	if w := do(h, "POST", "/api/project-autostart", "127.0.0.1:7480", hdr, body(filepath.Join(a.P.WWW, "missing"), true)); w.Code != http.StatusBadRequest {
		t.Errorf("a folder that does not exist must be refused: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "POST", "/api/project-autostart", "127.0.0.1:7480", hdr, body(good, true)); w.Code != http.StatusOK {
		t.Fatalf("a real project must be accepted: %d %s", w.Code, w.Body.String())
	}
	saved, _ := os.ReadFile(filepath.Join(a.P.Root, "settings.json"))
	if !strings.Contains(strings.ToLower(string(saved)), "blog") {
		t.Errorf("the flag was not saved: %s", saved)
	}
	if w := do(h, "POST", "/api/project-autostart", "127.0.0.1:7480", hdr, body(good, false)); w.Code != http.StatusOK {
		t.Fatalf("turning it off: %d", w.Code)
	}
	saved, _ = os.ReadFile(filepath.Join(a.P.Root, "settings.json"))
	if strings.Contains(strings.ToLower(string(saved)), "blog") {
		t.Errorf("the flag was not removed: %s", saved)
	}

	// like every state-changing call, it needs the token and the header
	if w := do(h, "POST", "/api/project-autostart", "127.0.0.1:7480", map[string]string{"Cookie": hdr["Cookie"]}, body(good, true)); w.Code != http.StatusForbidden {
		t.Errorf("missing X-Hyper must be refused: %d", w.Code)
	}
}

func TestWindowPageAndOpen(t *testing.T) {
	s := testServer(t)
	var opened []string
	s.openURL = func(u string) error { opened = append(opened, u); return nil }
	h := s.Handler()
	w := do(h, "GET", "/?t="+s.token+"&window=1", "127.0.0.1:7480", nil, "")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/window/" {
		t.Fatalf("got %d to %q", w.Code, w.Header().Get("Location"))
	}
	if w := do(h, "GET", "/?t="+s.token+"&panel=1", "127.0.0.1:7480", nil, ""); w.Header().Get("Location") != "/window/panel.html" {
		t.Errorf("the panel leads to %q", w.Header().Get("Location"))
	}
	if w := do(h, "GET", "/window/panel.html", "127.0.0.1:7480", cookieFor(s), ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "panel.js") {
		t.Errorf("the panel page: got %d", w.Code)
	}
	if w := do(h, "GET", "/window/", "127.0.0.1:7480", nil, ""); w.Code != http.StatusForbidden {
		t.Errorf("the window page without a token: got %d", w.Code)
	}
	if w := do(h, "GET", "/window/", "127.0.0.1:7480", cookieFor(s), ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "window.js") {
		t.Errorf("the window page: got %d", w.Code)
	}
	a, _ := s.newApp(io.Discard)
	sites := a.P.Sites
	a.Close()
	if err := os.MkdirAll(sites, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sites, "shop.json"), []byte(`{"name":"shop","domain":"shop.test"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hdr := cookieFor(s)
	hdr["X-Hyper"] = "1"
	for body, code := range map[string]int{`{"name":"nope"}`: 404, `{"name":"https://evil.example"}`: 404, `{"name":"shop"}`: 200} {
		if w := do(h, "POST", "/api/open", "127.0.0.1:7480", hdr, body); w.Code != code {
			t.Errorf("%s: got %d, want %d (%s)", body, w.Code, code, w.Body)
		}
	}
	if len(opened) != 1 || !strings.Contains(opened[0], "shop.test") {
		t.Errorf("opened %v", opened)
	}
}

func TestProjectPageRefusesOtherFolders(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	hdr := cookieFor(s)
	hdr["X-Hyper"] = "1"
	other, _ := json.Marshal(t.TempDir())
	if w := do(h, "POST", "/api/project-tool", "127.0.0.1:7480", hdr, `{"root":`+string(other)+`,"tool":"folder"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a folder that is not a project was opened: %d", w.Code)
	}
	if w := do(h, "GET", "/api/project-tool", "127.0.0.1:7480", hdr, ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET opens a program: %d", w.Code)
	}
	if w := do(h, "GET", "/api/project-log?root=C%3A%5C&id=app", "127.0.0.1:7480", hdr, ""); w.Code != http.StatusBadRequest {
		t.Errorf("the logs of any folder can be read: %d", w.Code)
	}
}

func TestJobWriteKeepsWindowsLines(t *testing.T) {
	j := &job{}
	for _, part := range []string{"Downloading\r\n", "10%\r", "90%\r", "\nerror 7\r", "\n"} { // split anywhere
		_, _ = j.Write([]byte(part))
	}
	if got := j.snapshot().Log; got != "Downloading\n90%\nerror 7" {
		t.Errorf("log: %q", got)
	}
}
