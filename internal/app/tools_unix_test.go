//go:build !windows

package app

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"os"
)

func TestTerminalScriptUsesTheProjectsPHP(t *testing.T) {
	root := filepath.Join(t.TempDir(), "it's $HOME")
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "php"), []byte("#!/bin/sh\necho project php; pwd\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := terminalScript(root, []string{"PATH=" + bin + ":/usr/bin:/bin"})
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = []string{"SHELL=/usr/bin/true", "TERM=xterm", "PATH=/usr/bin:/bin"}
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "project php") || !strings.Contains(string(out), "it's $HOME") {
		t.Errorf("%v: %q\n%s", err, out, script)
	}
}
