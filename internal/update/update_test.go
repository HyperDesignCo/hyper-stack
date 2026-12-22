package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.9.1", "0.9.0", true},
		{"v0.10.0", "0.9.9", true},
		{"v1.0.0", "0.99.99", true},
		{"v0.9.0", "0.9.0", false},
		{"v0.8.9", "0.9.0", false},
		{"v0.9.1", "0.0.1-dev", false}, // a dev build is never "older"
		{"latest", "0.9.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	sums := sum + "  hyper-windows-amd64.zip\n" + strings.Repeat("cd", 32) + "  install.ps1\n"
	if got, err := checksumFor(sums, "hyper-windows-amd64.zip"); err != nil || got != sum {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := checksumFor(sums, "HyperStack-mac.dmg"); err == nil {
		t.Fatal("a file missing from checksums.txt was accepted")
	}
}

// release serves a fake GitHub release v0.9.1 holding one file.
func release(t *testing.T, name string, body, listed []byte) {
	t.Helper()
	sum := sha256.Sum256(listed)
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v0.9.1", http.StatusFound)
	})
	mux.HandleFunc("/releases/download/v0.9.1/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(hex.EncodeToString(sum[:]) + "  " + name + "\n"))
	})
	mux.HandleFunc("/releases/download/v0.9.1/"+name, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old, oldCur := base, Current
	base, Current = srv.URL, "0.9.0"
	t.Cleanup(func() { base, Current = old, oldCur })
}

func TestCheckFindsTheLatestRelease(t *testing.T) {
	release(t, "x", nil, nil)
	in, err := Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if in.Latest != "v0.9.1" || !in.Available || in.Dev || !strings.HasSuffix(in.Notes, "/releases/tag/v0.9.1") {
		t.Fatalf("got %+v", in)
	}
	Current = "0.0.1-dev"
	if in, _ := Check(context.Background()); in.Available || !in.Dev {
		t.Fatalf("a development build was offered an update: %+v", in)
	}
}

func TestFetchChecksTheDownload(t *testing.T) {
	release(t, "hyper.zip", []byte("the real program"), []byte("the real program"))
	dir := t.TempDir()
	p, err := fetch(context.Background(), "v0.9.1", "hyper.zip", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "the real program" {
		t.Fatalf("got %q", b)
	}
}

func TestFetchRefusesATamperedDownload(t *testing.T) {
	release(t, "hyper.zip", []byte("something else"), []byte("the real program"))
	dir := t.TempDir()
	if _, err := fetch(context.Background(), "v0.9.1", "hyper.zip", dir, nil); err == nil {
		t.Fatal("a download that does not match checksums.txt was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "hyper.zip")); err == nil {
		t.Fatal("the tampered file was kept")
	}
	if _, err := fetch(context.Background(), "../../evil", "hyper.zip", dir, nil); err == nil {
		t.Fatal("a made-up release name was accepted")
	}
}

func TestCachedAsksAgainOnlyWhenOld(t *testing.T) {
	release(t, "x", nil, nil)
	cacheMu.Lock()
	cached, cacheAt = Info{Latest: "v0.1.0"}, time.Now()
	cacheMu.Unlock()
	t.Cleanup(func() { cacheMu.Lock(); cached, cacheAt = Info{}, time.Time{}; cacheMu.Unlock() })
	if in, _ := Cached(context.Background(), time.Hour); in.Latest != "v0.1.0" {
		t.Fatalf("a fresh answer was not reused: %+v", in)
	}
	if in, _ := Cached(context.Background(), 0); in.Latest != "v0.9.1" {
		t.Fatalf("force did not ask again: %+v", in)
	}
	if in, ok := Known(); !ok || in.Latest != "v0.9.1" {
		t.Fatalf("Known = %+v, %v", in, ok)
	}
}
