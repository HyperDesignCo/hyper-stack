package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBundleOf(t *testing.T) {
	if app, ok := bundleOf("/Applications/Hyper Stack.app/Contents/MacOS/hyper"); !ok || app != "/Applications/Hyper Stack.app" {
		t.Fatalf("got %q, %v", app, ok)
	}
	if _, ok := bundleOf("/Users/me/Library/Application Support/HyperStack/app/hyper"); ok {
		t.Fatal("a plain program was taken for an app")
	}
}

// The finish script puts the new app in place of the old one.
func TestFinishScriptReplacesTheApp(t *testing.T) {
	d := t.TempDir()
	mk := func(app, marker string) {
		if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(app, "Contents", marker), []byte(marker), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	newApp, dst := filepath.Join(d, "mnt", "Hyper Stack.app"), filepath.Join(d, "Applications", "Hyper Stack.app")
	mk(newApp, "new")
	mk(dst, "old")
	script := filepath.Join(d, "finish.sh")
	if err := os.WriteFile(script, []byte(finishScript), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("/bin/bash", script, newApp, dst, filepath.Join(d, "mnt"), "0").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dst, "Contents", "new")); err != nil {
		t.Fatalf("the new app is not in place: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dst, "Contents", "old")); err == nil {
		t.Fatal("the old app is still there")
	}
	if left, _ := filepath.Glob(dst + ".*"); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
}
