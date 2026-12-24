package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installedApp looks installed. Nothing here may remove a registered project:
// that writes this computer's hosts file.
func installedApp(t *testing.T) *App {
	t.Helper()
	a, _ := newTestApp(t)
	write(t, filepath.Join(a.P.Bin, a.RT.WebName(), ".hyper-installed"), "1")
	for _, d := range []string{a.P.Sites, a.P.WWW} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func listed(a *App, root string) bool {
	for _, d := range a.Discover() {
		if samePath(d.Root, root) {
			return true
		}
	}
	return false
}

func TestRemovedFolderStaysOffTheList(t *testing.T) {
	a := installedApp(t)
	blog, shop := mkProject(t, a, "blog", ""), mkProject(t, a, "shop", "")
	if err := a.SetProjectAutostart(blog, true); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveProject(t.Context(), Removal{Root: blog}); err != nil {
		t.Fatal(err)
	}
	if listed(a, blog) || !listed(a, shop) || a.IsProjectAutostart(blog) {
		t.Errorf("only blog must leave the list: %+v", a.S)
	}
	if !fileExists(filepath.Join(blog, "index.php")) {
		t.Error("the files must stay")
	}
	b, err := NewAt(a.P, a.Out, false) // the next start of Hyper Stack
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if listed(b, blog) {
		t.Error("blog came back after a restart")
	}
	if err := b.setRemoved(blog, false); err != nil || !listed(b, blog) {
		t.Errorf("adding it again must bring it back: %v", err)
	}
}

func TestANewFolderWithTheNameOfARemovedOneIsListed(t *testing.T) {
	a := installedApp(t)
	blog, shop := mkProject(t, a, "blog", ""), mkProject(t, a, "shop", "")
	if err := a.setRemoved(blog, true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(blog); err != nil {
		t.Fatal(err)
	}
	if err := a.setRemoved(shop, true); err != nil {
		t.Fatal(err)
	}
	mkProject(t, a, "blog", "")
	if !listed(a, blog) || listed(a, shop) {
		t.Errorf("removed: %v", a.S.Removed)
	}
}

func TestCheckRemovalRefusesWhatOthersNeed(t *testing.T) {
	a := installedApp(t)
	outside := filepath.Join(t.TempDir(), "work")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	mkProject(t, a, "reports", `{"name":"reports","php":"8.3","database":{"engine":"mysql","name":"shared"}}`)
	free := mkProject(t, a, "free", "")
	for _, s := range []Site{
		{Name: "work", Root: outside, Database: "work"},
		{Name: "inner", Root: filepath.Join(outside, "inner"), Database: "Shared"},
		{Name: "home", Root: home, Database: "mysql"},
		{Name: "www", Root: a.P.WWW, Database: "www"},
		{Name: "bin", Root: a.P.Bin, Database: "bin"},
		{Name: "free", Root: free, Database: "free"},
	} {
		s.Domain = s.Name + ".test"
		if err := a.saveSite(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		r    Removal
		want string // part of the refusal, "" if it is allowed
	}{
		{Removal{Root: filepath.Join(outside, "none")}, "no project"},
		{Removal{Root: outside}, ""},
		{Removal{Root: outside, Database: true}, ""},
		{Removal{Root: outside, Folder: true}, "inner is inside"},
		{Removal{Root: filepath.Join(outside, "inner"), Folder: true}, ""},
		{Removal{Root: filepath.Join(outside, "inner"), Database: true}, "uses the database"},
		{Removal{Root: home, Folder: true}, "holds more"},
		{Removal{Root: home, Database: true}, "belongs to MySQL"},
		{Removal{Root: a.P.WWW, Folder: true}, "holds more"},
		{Removal{Root: a.P.Bin, Folder: true}, "belongs to Hyper Stack"},
		{Removal{Root: free, Folder: true, Database: true}, ""},
		{Removal{Root: filepath.Join(a.P.WWW, "reports"), Database: true}, "never started"},
	} {
		_, err := a.CheckRemoval(c.r)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: %v, want %q", c.r, err, c.want)
		}
	}
}

// Puts a folder in this computer's real Recycle Bin or Trash: HYPER_TRASH=1 go test -run Trash
func TestMoveToTrash(t *testing.T) {
	if os.Getenv("HYPER_TRASH") == "" {
		t.Skip("HYPER_TRASH is not set")
	}
	dir := filepath.Join(t.TempDir(), "hyper trash trial")
	deep := dir // as deep as node_modules gets, past the old 260 characters of Windows
	for range 12 {
		deep = filepath.Join(deep, "a-folder-with-a-long-name")
	}
	write(t, filepath.Join(deep, "file.txt"), "x")
	if err := moveToTrash(dir); err != nil || dirExists(dir) {
		t.Error(err)
	}
	if moveToTrash(dir) == nil {
		t.Error("a folder that is not there")
	}
}
