//go:build !windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const trashName = "Trash"

// moveToTrash moves a folder to the Trash. macOS 15 has a command for it; before
// that the folder is moved there directly.
func moveToTrash(dir string) error {
	if _, err := os.Stat("/usr/bin/trash"); err == nil {
		if out, err := exec.Command("/usr/bin/trash", dir).CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return moveInto(filepath.Join(home, ".Trash"), dir)
}

// moveInto moves dir into trash under a name that is free there.
func moveInto(trash, dir string) error {
	to := filepath.Join(trash, filepath.Base(dir))
	if _, err := os.Lstat(to); err == nil {
		to += time.Now().Format(" 2006-01-02 15.04.05.000")
	}
	return os.Rename(dir, to)
}
