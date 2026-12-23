//go:build !windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// editorApps are looked for in the Applications folders; the first one found is used.
var editorApps = []struct{ name, app string }{
	{"VS Code", "Visual Studio Code.app"},
	{"Cursor", "Cursor.app"},
	{"PhpStorm", "PhpStorm.app"},
	{"Antigravity", "Antigravity.app"},
	{"Sublime Text", "Sublime Text.app"},
}

func findEditor() *editor {
	home, _ := os.UserHomeDir()
	for _, e := range editorApps {
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			app := filepath.Join(dir, e.app)
			if dirExists(app) {
				return &editor{e.name, func(dir string) *exec.Cmd { return exec.Command("open", "-a", app, dir) }} //nolint:gosec // an installed editor and a known project folder
			}
		}
	}
	return nil
}

// openTerminal writes a small script and lets Terminal run it, because a new
// Terminal window cannot be given a folder and a PATH any other way.
func (a *App) openTerminal(s Site) error {
	dir := filepath.Join(a.P.Run, "terminal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := filepath.Join(dir, s.Name+".command")
	if err := os.WriteFile(file, []byte(terminalScript(s.Root, envDelta(a.shellEnv(s)))), 0o755); err != nil { //nolint:gosec // an executable script in our own data directory
		return err
	}
	return startAndForget(exec.Command("open", "-a", "Terminal", file)) //nolint:gosec // our own script
}

func terminalScript(root string, env []string) string {
	b := strings.Builder{}
	b.WriteString("#!/bin/sh\nclear\ncd " + shellQuote(root) + " || exit 1\n")
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			b.WriteString("export " + k + "=" + shellQuote(v) + "\n")
		}
	}
	// Not a login shell: that one puts the system's folders first on PATH again.
	b.WriteString("php -v\nexec \"${SHELL:-/bin/zsh}\" -i\n")
	return b.String()
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
