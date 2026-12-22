// Package update finds a newer Hyper Stack release and installs it.
//
// Every file comes from the project's GitHub releases and is checked against the
// release's checksums.txt before anything runs from it, exactly like install.ps1
// and install.sh. Projects, databases and settings are never touched.
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/download"
	"github.com/hyperdesign/hyper-stack/internal/process"
)

// Current is the running version ("0.9.0", or a "-dev" version for a local
// build). The cli package sets it at startup.
var Current = ""

// Repo is the GitHub repository the releases come from.
const Repo = "HyperDesignCo/hyper-stack"

// base is the repository's web address; tests point it at a local server.
var base = "https://github.com/" + Repo

var tagRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// Info says whether a newer release exists.
type Info struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"` // "v0.9.1"
	Available bool   `json:"available"`
	Dev       bool   `json:"dev"`   // a local build: never offered an update
	Notes     string `json:"notes"` // the release page
}

// IsDev reports whether v is a development build.
func IsDev(v string) bool { return v == "" || strings.Contains(v, "dev") }

// Check asks GitHub for the latest release. It reads the redirect of
// /releases/latest instead of calling the API, which has a low rate limit.
func Check(ctx context.Context) (Info, error) {
	in := Info{Current: Current, Dev: IsDev(Current)}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, base+"/releases/latest", nil)
	if err != nil {
		return in, err
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return in, fmt.Errorf("cannot reach GitHub to check for updates: %w", err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	tag := path.Base(loc)
	if resp.StatusCode/100 != 3 || !tagRe.MatchString(tag) {
		return in, fmt.Errorf("GitHub did not name the latest release (status %d)", resp.StatusCode)
	}
	in.Latest = tag
	in.Notes = base + "/releases/tag/" + tag
	in.Available = !in.Dev && Newer(tag, Current)
	return in, nil
}

var (
	cacheMu sync.Mutex
	cached  Info
	cacheAt time.Time
)

// Cached is Check, answered from memory when the last successful check is
// younger than maxAge (the window and the dashboard ask every few seconds).
func Cached(ctx context.Context, maxAge time.Duration) (Info, error) {
	cacheMu.Lock()
	if !cacheAt.IsZero() && time.Since(cacheAt) < maxAge {
		in := cached
		cacheMu.Unlock()
		return in, nil
	}
	cacheMu.Unlock()
	in, err := Check(ctx)
	if err != nil {
		return in, err
	}
	cacheMu.Lock()
	cached, cacheAt = in, time.Now()
	cacheMu.Unlock()
	return in, nil
}

// Known returns the last successful check, without asking GitHub.
func Known() (Info, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cached, !cacheAt.IsZero()
}

// InstallNewest installs the newest release from the dashboard or the window.
// The install then runs on its own: it stops this process and starts the new one.
func InstallNewest(ctx context.Context, out io.Writer) error {
	in, err := Check(ctx)
	if err != nil {
		return err
	}
	if !in.Available {
		fmt.Fprintf(out, "Hyper Stack %s is the newest version.\n", in.Current)
		return nil
	}
	if err := Apply(ctx, in.Latest, out, false); err != nil {
		return err
	}
	fmt.Fprintf(out, "Installing %s. Hyper Stack closes and opens again in a few seconds; your sites keep running.\n", in.Latest)
	return nil
}

// Newer reports whether release tag a is newer than version b ("v0.9.1" > "0.9.0").
func Newer(a, b string) bool {
	pa, okA := parse(a)
	pb, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	m := tagRe.FindStringSubmatch("v" + strings.TrimPrefix(v, "v"))
	if m == nil {
		return out, false
	}
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

// fetch downloads asset of release tag into dir after checking it against the
// release's checksums.txt, and returns its path.
func fetch(ctx context.Context, tag, asset, dir string, out io.Writer) (string, error) {
	if !tagRe.MatchString(tag) {
		return "", fmt.Errorf("%q is not a release", tag)
	}
	rel := base + "/releases/download/" + tag + "/"
	b, err := get(ctx, rel+"checksums.txt")
	if err != nil {
		return "", err
	}
	want, err := checksumFor(string(b), asset)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, asset)
	last := -1
	err = download.File(ctx, rel+asset, dst, download.SHA256, want, func(done, total int64) {
		if total > 0 && out != nil {
			if pct := int(done * 100 / total); pct/10 != last/10 {
				last = pct
				fmt.Fprintf(out, "  %d%%\n", pct)
			}
		}
	})
	if err != nil {
		return "", err
	}
	return dst, nil
}

// get reads a small file.
func get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s failed: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s failed: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// checksumFor finds name's sha256 in a checksums.txt ("<hash>  <name>" lines).
func checksumFor(sums, name string) (string, error) {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("%s is not in the release's checksums.txt", name)
}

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

// ErrDev is returned when a development build is asked to update itself.
var ErrDev = errors.New("this is a development build; install a release with install.ps1 or install.sh instead")
