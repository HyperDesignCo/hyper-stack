package ui

import (
	"net/http"
	"strings"
	"testing"
)

func TestThemeIsRemembered(t *testing.T) {
	s := testServer(t)
	h := s.Handler()
	hdr := cookieFor(s)
	hdr["X-Hyper"] = "1"
	saved := func(want string) {
		t.Helper()
		w := do(h, "GET", "/window/choice.js", "127.0.0.1:7480", cookieFor(s), "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `savedTheme = "`+want+`";`) {
			t.Errorf("got %d %s, want %q", w.Code, w.Body, want)
		}
	}
	saved("")
	if w := do(h, "POST", "/api/appearance", "127.0.0.1:7480", hdr, `{"theme":"dark"}`); w.Code != http.StatusOK {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	saved("dark")
	if w := do(h, "POST", "/api/appearance", "127.0.0.1:7480", hdr, `{"theme":"pink"}`); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown theme: got %d", w.Code)
	}
	saved("dark")
	if w := do(h, "GET", "/window/choice.js", "127.0.0.1:7480", nil, ""); w.Code != http.StatusForbidden {
		t.Errorf("without a token: got %d", w.Code)
	}
}
