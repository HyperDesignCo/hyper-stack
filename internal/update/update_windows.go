//go:build windows

package update

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/hyperdesign/hyper-stack/internal/download"
)

// Apply downloads release tag, checks it, and installs it. wait is true on the
// command line; from the window the install runs on its own and restarts it.
func Apply(ctx context.Context, tag string, out io.Writer, wait bool) error {
	if IsDev(Current) {
		return ErrDev
	}
	dir, err := workDir()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Downloading Hyper Stack %s\n", tag)
	zip, err := fetch(ctx, tag, "hyper-windows-amd64.zip", dir, out)
	if err != nil {
		return err
	}
	if err := download.Unpack(zip, filepath.Join(dir, "new"), false); err != nil {
		return err
	}
	fmt.Fprintln(out, "Checked against the release's checksums. Installing it")
	return selfInstall(filepath.Join(dir, "new", "hyper.exe"), dir, out, wait, !wait)
}
