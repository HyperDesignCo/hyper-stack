package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/envfile"
	"github.com/hyperdesign/hyper-stack/internal/project"
)

// NewProject says where a project to add comes from.
type NewProject struct {
	Kind   string `json:"kind"`   // "git", "laravel" (a new one) or "folder" (already on this computer)
	URL    string `json:"url"`    // git: the repository
	Folder string `json:"folder"` // git, laravel: the name of the new folder in www
	Path   string `json:"path"`   // folder: the project's folder
	Tables bool   `json:"tables"` // create the tables when the database is empty
}

var (
	folderName   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9_-])?$`)
	reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`) // not possible on Windows
	scpAddress   = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^:\s]+$`)       // git@github.com:team/shop.git
)

// checkRepository accepts the usual addresses of a remote repository only: git
// also has transports that run programs, and options that look like an address.
func checkRepository(address string) error {
	if scpAddress.MatchString(address) {
		return nil
	}
	u, err := url.Parse(address)
	if err != nil || !slices.Contains([]string{"https", "http", "ssh"}, u.Scheme) || u.Hostname() == "" || strings.HasPrefix(u.Hostname(), "-") || strings.Trim(u.Path, "/") == "" {
		return fmt.Errorf("that is not the address of a repository. It looks like https://github.com/team/shop.git or git@github.com:team/shop.git")
	}
	return nil
}

// CheckNewProject validates n before anything is downloaded and returns the
// folder the project will be in.
func (a *App) CheckNewProject(n NewProject) (string, error) {
	if err := a.requireInstalled(); err != nil {
		return "", err
	}
	switch n.Kind {
	case "folder":
		ins, err := a.Inspect(n.Path)
		if err != nil {
			return "", err
		}
		return ins.Root, nil
	case "git":
		if err := checkRepository(n.URL); err != nil {
			return "", err
		}
		if err := gitReady(); err != nil {
			return "", err
		}
	case "laravel":
	default:
		return "", fmt.Errorf("unknown kind of project %q", n.Kind)
	}
	if !folderName.MatchString(n.Folder) || reservedName.MatchString(n.Folder) {
		return "", fmt.Errorf("%q cannot be a folder name here. Use English letters, digits and dashes", n.Folder)
	}
	root := filepath.Join(a.P.WWW, n.Folder)
	if _, err := os.Lstat(root); err == nil {
		return "", fmt.Errorf("there is already a folder named %s in %s. Choose another name", n.Folder, a.P.WWW)
	}
	// Two folders that give the same address: say so before a long download.
	slug := project.Slug(n.Folder)
	for _, s := range a.sites() {
		if s.Name == slug && dirExists(s.Root) {
			return "", fmt.Errorf("%s.test is already the project in %s. Choose another name", slug, s.Root)
		}
	}
	return root, nil
}

func gitReady() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is not installed on this computer. Install it from https://git-scm.com, then open Hyper Stack again")
	}
	// macOS has a git that only offers to install the real one.
	if runtime.GOOS == "darwin" && exec.Command("xcode-select", "-p").Run() != nil {
		if p, _ := exec.LookPath("git"); p == "/usr/bin/git" {
			return fmt.Errorf("git is not installed on this Mac. Open Terminal, run: xcode-select --install, then try again")
		}
	}
	return nil
}

// AddProject gets the project and starts it.
func (a *App) AddProject(ctx context.Context, n NewProject) error {
	root, err := a.CheckNewProject(n)
	if err != nil {
		return err
	}
	if n.Kind != "folder" {
		if err := os.MkdirAll(a.P.WWW, 0o755); err != nil {
			return err
		}
	}
	switch n.Kind {
	case "git":
		err = a.clone(ctx, n.URL, root)
	case "laravel":
		err = a.newLaravel(ctx, root)
		n.Tables = true // a new Laravel keeps its sessions in the database
	}
	if err != nil {
		return err
	}
	return a.Prepare(ctx, root, n.Tables)
}

// clone downloads a repository. Nothing can answer a question here, so git and
// ssh must not ask one. A sign-in window of git's own still opens.
func (a *App) clone(ctx context.Context, address, root string) error {
	a.say("Downloading %s", withoutPassword(address))
	cmd := exec.CommandContext(ctx, "git", "clone", "--progress", "--", address, root) //nolint:gosec // checked by checkRepository
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH") == "" && os.Getenv("GIT_SSH_COMMAND") == "" && exec.Command("git", "config", "--global", "core.sshCommand").Run() != nil {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	var last lastOutput
	if err := a.runQuiet(cmd, &last); err != nil {
		return fmt.Errorf("the repository was not downloaded. %s", cloneHint(last.String()))
	}
	return nil
}

// cloneHint puts git's usual complaints in words that say what to do.
func cloneHint(out string) string {
	for _, c := range []struct{ has, say string }{
		{"Host key verification failed", "This computer has not connected to that server before. Connect once in a terminal (for GitHub: ssh -T git@github.com), then try again"},
		{"Permission denied (publickey", "The server did not accept this computer's SSH key. Add the key to your account, or use the https address"},
		{"could not read Username", "It is private and git is not signed in on this computer. Clone any private repository once in a terminal to sign in, then try again"},
		{"Authentication failed", "The sign-in saved on this computer was refused"},
		{"not found", "Check the address, and that your account can open it"},
		{"Could not resolve host", "Check the address and the internet connection"},
	} {
		if strings.Contains(out, c.has) {
			return c.say
		}
	}
	return "See the details"
}

func withoutPassword(address string) string {
	if u, err := url.Parse(address); err == nil && u.User != nil && u.Scheme != "ssh" {
		u.User = nil
		return u.String()
	}
	return address
}

func (a *App) newLaravel(ctx context.Context, root string) error {
	a.say("Creating a new Laravel project")
	if err := a.preparePHP(ctx, project.DefaultPHP, nil); err != nil {
		return err
	}
	in := Site{PHP: project.DefaultPHP, Root: filepath.Dir(root)}
	// The folder name holds letters, digits, dots and dashes only.
	if err := a.runShell(ctx, in, "composer create-project --no-interaction --no-ansi --no-progress --prefer-dist laravel/laravel "+filepath.Base(root)); err != nil {
		return composerError("the new project was not created", err)
	}
	return nil
}

// composerError explains a failed Composer command. Composer ends with 100 when
// it could not download something.
func composerError(what string, err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 100 {
		return fmt.Errorf("%s: a download failed. Check the internet connection and try again: %w", what, err)
	}
	return fmt.Errorf("%s: %w. See the details", what, err)
}

func (a *App) preparePHP(ctx context.Context, version string, extensions []string) error {
	a.RT.Log = a.logf
	a.say("  preparing PHP %s", version)
	_, err := a.RT.EnsurePHP(ctx, version, extensions)
	return err
}

// NeedsPackages reports whether the project's PHP packages were never installed,
// as in a fresh clone.
func NeedsPackages(root string) bool {
	return fileExists(filepath.Join(root, "composer.json")) && !fileExists(filepath.Join(root, "vendor", "autoload.php"))
}

// needsBuild reports whether the project's pages need files that Vite never built.
func needsBuild(root string) bool {
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	b, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil || json.Unmarshal(b, &pkg) != nil || !strings.Contains(pkg.Scripts["build"], "vite") {
		return false
	}
	return !fileExists(filepath.Join(root, "public", "build", "manifest.json")) && !fileExists(filepath.Join(root, "public", "hot"))
}

// Prepare does what a fresh copy of a project needs once (packages, .env, key,
// and tables if asked for) and starts it. What is already there is left alone.
func (a *App) Prepare(ctx context.Context, root string, tables bool) error {
	ins, err := a.Inspect(root)
	if err != nil {
		return err
	}
	if err := a.setRemoved(root, false); err != nil {
		return err
	}
	if ins.NeedsConfirm {
		a.say("%s has its own first-time setup commands. Start it to review them.", ins.Name)
		return nil
	}
	site := Site{Name: ins.Name, PHP: ins.PHP, Root: root}
	if NeedsPackages(root) {
		if err := a.preparePHP(ctx, ins.PHP, ins.Extensions); err != nil {
			return err
		}
		a.say("Installing the PHP packages")
		if err := a.runShell(ctx, site, "composer install --no-interaction --no-ansi --no-progress --prefer-dist"); err != nil {
			return composerError("the PHP packages were not installed", err)
		}
	}
	var later []string // what went wrong without stopping the project
	if needsBuild(root) {
		install := "npm install"
		if fileExists(filepath.Join(root, "package-lock.json")) {
			install = "npm ci"
		}
		a.say("Building the pages' styles and scripts")
		if err := a.runShell(ctx, site, install+" --no-audit --no-fund && npm run build"); err != nil {
			later = append(later, "its styles and scripts were not built (npm run build)")
		}
	}
	if err := a.Up(ctx, root); err != nil {
		return err
	}
	if fileExists(filepath.Join(root, "artisan")) {
		if key, ok := envfile.Read(root)["APP_KEY"]; ok && key == "" {
			if err := a.runShell(ctx, site, "php artisan key:generate --force --no-ansi"); err != nil {
				later = append(later, "it has no key (php artisan key:generate)")
			}
		}
		if _, err := os.Lstat(filepath.Join(root, "public", "storage")); os.IsNotExist(err) && dirExists(filepath.Join(root, "storage", "app", "public")) {
			_ = a.runShell(ctx, site, "php artisan storage:link --no-ansi") // only uploaded files need it
		}
		if tables {
			if n, err := a.RT.TableCount(ctx, ins.Database); err != nil {
				return err
			} else if n > 0 {
				a.say("The database %s already has tables, so it is left as it is", ins.Database)
			} else if err := a.runShell(ctx, site, "php artisan migrate --force --no-ansi"); err != nil {
				later = append(later, "its tables were not all created (php artisan migrate)")
			}
		}
	}
	if len(later) > 0 {
		return fmt.Errorf("%s runs, but %s. See the details", ins.Name, strings.Join(later, ", and "))
	}
	return nil
}

// runQuiet runs cmd without a console window, showing its output and keeping
// the end of it in also.
func (a *App) runQuiet(cmd *exec.Cmd, also io.Writer) error {
	out := io.MultiWriter(a.Out, also)
	cmd.Stdout, cmd.Stderr = out, out
	hideWindow(cmd)
	cmd.WaitDelay = 5 * time.Second // a program left behind may keep the output open
	return cmd.Run()
}

// lastOutput keeps the last part of what is written to it.
type lastOutput struct{ b []byte }

func (t *lastOutput) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 8192 {
		t.b = slices.Clone(t.b[len(t.b)-4096:])
	}
	return len(p), nil
}
func (t *lastOutput) String() string { return string(t.b) }
