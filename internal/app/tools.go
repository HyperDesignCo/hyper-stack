package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
)

// knownProject finds the project in a folder: a registered one, or a folder in
// www that was never started. Any other folder is refused, so the dashboard page
// cannot open programs anywhere else.
func (a *App) knownProject(root string) (Site, bool) {
	for _, s := range a.sites() {
		if samePath(s.Root, root) {
			return s, true
		}
	}
	for _, d := range a.Discover() {
		if samePath(d.Root, root) {
			return Site{Name: d.Name, Domain: d.Domain, Root: d.Root, PHP: d.PHP, Database: d.Database}, true
		}
	}
	return Site{}, false
}

// editor is a code editor installed on this computer.
type editor struct {
	name string
	open func(dir string) *exec.Cmd
}

// EditorName is the code editor projects open in, or "".
func EditorName() string {
	if e := findEditor(); e != nil {
		return e.name
	}
	return ""
}

// OpenTool opens a project's folder in the file manager ("folder"), the code
// editor ("editor") or a terminal with the project's PHP, Composer and Node ("terminal").
func (a *App) OpenTool(root, tool string) error {
	s, ok := a.knownProject(root)
	if !ok {
		return fmt.Errorf("%s is not one of the projects", root)
	}
	if !dirExists(s.Root) {
		return fmt.Errorf("the folder %s no longer exists", s.Root)
	}
	switch tool {
	case "folder":
		return openFolder(s.Root)
	case "editor":
		e := findEditor()
		if e == nil {
			return fmt.Errorf("no code editor was found. Install VS Code, Cursor or PhpStorm")
		}
		return startAndForget(e.open(s.Root))
	case "terminal":
		if s.PHP == "" || !fileExists(a.RT.PHPExe(s.PHP)) {
			return fmt.Errorf("PHP %s is not downloaded yet. Start %s once, then open its terminal", s.PHP, s.Name)
		}
		return a.openTerminal(s)
	}
	return fmt.Errorf("unknown tool %q", tool)
}

func startAndForget(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot open %s: %w", filepath.Base(cmd.Path), err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
