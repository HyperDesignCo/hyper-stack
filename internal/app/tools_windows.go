//go:build windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// editorPaths are where the installers put each editor. The first one found is
// used; of several versions, the newest.
var editorPaths = []struct{ name, base, path string }{
	{"VS Code", "LOCALAPPDATA", `Programs\Microsoft VS Code\Code.exe`},
	{"VS Code", "ProgramFiles", `Microsoft VS Code\Code.exe`},
	{"Cursor", "LOCALAPPDATA", `Programs\cursor\Cursor.exe`},
	{"PhpStorm", "ProgramFiles", `JetBrains\PhpStorm*\bin\phpstorm64.exe`},
	{"PhpStorm", "LOCALAPPDATA", `Programs\PhpStorm*\bin\phpstorm64.exe`},
	{"Antigravity", "LOCALAPPDATA", `Programs\Antigravity\Antigravity.exe`},
	{"Sublime Text", "ProgramFiles", `Sublime Text\sublime_text.exe`},
}

func findEditor() *editor {
	for _, e := range editorPaths {
		base := os.Getenv(e.base)
		if base == "" {
			continue
		}
		if found, _ := filepath.Glob(filepath.Join(base, e.path)); len(found) > 0 {
			exe := found[len(found)-1]
			return &editor{e.name, func(dir string) *exec.Cmd { return exec.Command(exe, dir) }} //nolint:gosec // an installed editor and a known project folder
		}
	}
	return nil
}

// openTerminal goes through "start", which gives the new window its own input
// and output; a console opened directly would inherit ours, which has none.
func (a *App) openTerminal(s Site) error {
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd /C start "` + s.Name + `" cmd /K php -v`, // a project name is only a-z, 0-9 and -
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	cmd.Dir = s.Root
	cmd.Env = a.shellEnv(s)
	return startAndForget(cmd)
}
