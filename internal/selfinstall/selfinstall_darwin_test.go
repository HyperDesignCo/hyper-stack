//go:build darwin

package selfinstall

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkExeReplacesAnOldCopy(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Hyper Stack.app", "Contents", "MacOS", "hyper")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil { //nolint:gosec // test file
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "app", "hyper")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old copy"), 0o755); err != nil { //nolint:gosec // test file
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // running it again must also work
		if err := linkExe(src, dst); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.Readlink(dst); err != nil || got != src {
		t.Fatalf("link = %q, %v; want %q", got, err, src)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Fatalf("content through the link = %q", b)
	}
	if !inAppBundle(src) || inAppBundle(dst) {
		t.Fatal("inAppBundle is wrong")
	}
}
