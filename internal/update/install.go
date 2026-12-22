//go:build windows || darwin

package update

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/process"
)

// workDir is a fresh folder for the download. Folders left by earlier updates
// (the new program ran from there) are removed once they are a day old.
func workDir() (string, error) {
	if old, _ := filepath.Glob(filepath.Join(os.TempDir(), "hyper-update-*")); len(old) > 0 {
		for _, d := range old {
			if st, err := os.Stat(d); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(d)
			}
		}
	}
	return os.MkdirTemp("", "hyper-update-")
}

// finish runs the step that replaces the program. From the command line it
// runs while we wait, its output going to out. From the window it runs on its
// own, because it stops this very process; its output goes to dir/update.log.
func finish(bin string, args []string, dir string, out io.Writer, wait bool) error {
	if wait {
		cmd := exec.Command(bin, args...)
		cmd.Stdout, cmd.Stderr = out, out
		return cmd.Run()
	}
	return process.Start(process.Spec{Name: "update", Bin: bin, Args: args, Dir: dir, RunDir: dir,
		LogFile: filepath.Join(dir, "update.log"), NoTree: true})
}

// selfInstall installs a downloaded program the way install.ps1 and install.sh
// do: its "self-install" stops the running dashboard, replaces the program and
// starts the dashboard again (with its window showing when show is set).
func selfInstall(exe, dir string, out io.Writer, wait, show bool) error {
	args := []string{"self-install"}
	if show {
		args = append(args, "--show")
	}
	return finish(exe, args, dir, out, wait)
}
