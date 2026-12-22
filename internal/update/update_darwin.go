//go:build darwin

package update

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Apply downloads release tag, checks it, and installs it. wait is true on the
// command line; from the window the install runs on its own and restarts it.
func Apply(ctx context.Context, tag string, out io.Writer, wait bool) error {
	if IsDev(Current) {
		return ErrDev
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir, err := workDir()
	if err != nil {
		return err
	}
	if app, ok := bundleOf(exe); ok {
		return applyBundle(ctx, tag, app, dir, out, wait)
	}
	// Installed from Terminal (install.sh): only the program.
	fmt.Fprintf(out, "Downloading Hyper Stack %s\n", tag)
	bin, err := fetch(ctx, tag, "hyper-darwin-"+runtime.GOARCH, dir, out)
	if err != nil {
		return err
	}
	if err := os.Chmod(bin, 0o755); err != nil { //nolint:gosec // a program must be executable
		return err
	}
	fmt.Fprintln(out, "Checked against the release's checksums. Installing it")
	return selfInstall(bin, dir, out, wait, !wait)
}

// bundleOf returns the .app a program runs from.
func bundleOf(exe string) (string, bool) {
	i := strings.Index(exe, ".app/Contents/MacOS/")
	if i < 0 {
		return "", false
	}
	return exe[:i+len(".app")], true
}

// applyBundle replaces Hyper Stack.app with the one in the release's DMG.
func applyBundle(ctx context.Context, tag, app, dir string, out io.Writer, wait bool) error {
	fmt.Fprintf(out, "Downloading Hyper Stack %s\n", tag)
	dmg, err := fetch(ctx, tag, "HyperStack-mac.dmg", dir, out)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Checked against the release's checksums. Installing it")
	mnt := filepath.Join(dir, "mnt")
	if b, err := exec.CommandContext(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mnt, dmg).CombinedOutput(); err != nil {
		return fmt.Errorf("cannot open the disk image: %w\n%s", err, b)
	}
	apps, _ := filepath.Glob(filepath.Join(mnt, "*.app"))
	if len(apps) != 1 {
		_ = exec.Command("hdiutil", "detach", mnt, "-quiet").Run()
		return fmt.Errorf("the disk image does not hold one app")
	}
	script := filepath.Join(dir, "finish.sh")
	if err := os.WriteFile(script, []byte(finishScript), 0o700); err != nil { //nolint:gosec // a script must be executable
		return err
	}
	keep := 0
	if wait {
		keep = os.Getpid() // the command line itself may run from the app: leave it be
	}
	return finish("/bin/bash", []string{script, apps[0], app, mnt, strconv.Itoa(keep)}, dir, out, wait)
}

// finishScript stops whatever runs from the installed app (the window), puts the
// new app in its place, and opens it again if it was open. The web server,
// PHP and MySQL are separate programs and keep running throughout.
const finishScript = `#!/bin/bash
# finish.sh <new.app> <installed.app> <mount point> <pid to leave running>
set -u
new="$1"; dst="$2"; mnt="$3"; keep="$4"
pids() { pgrep -f "$dst/Contents/MacOS/hyper" | grep -vx -e "$keep" -e "$$" || true; }
reopen=0
for p in $(pids); do kill -TERM "$p" 2>/dev/null && reopen=1; done
for _ in $(seq 1 60); do [ -z "$(pids)" ] && break; sleep 0.5; done
stage="$dst.new.$$"; old="$dst.old.$$"
rm -rf "$stage"
if ! ditto "$new" "$stage"; then
  hdiutil detach "$mnt" -quiet; rm -rf "$stage"
  echo "Could not copy the new app next to $dst" >&2; exit 1
fi
hdiutil detach "$mnt" -quiet || true
if ! mv "$dst" "$old"; then rm -rf "$stage"; echo "Could not replace $dst" >&2; exit 1; fi
if ! mv "$stage" "$dst"; then mv "$old" "$dst"; echo "Could not replace $dst" >&2; exit 1; fi
rm -rf "$old"
echo "Updated $dst"
if [ "$reopen" = 1 ]; then open "$dst"; fi
`
