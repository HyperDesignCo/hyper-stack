package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyperdesign/hyper-stack/internal/project"
)

func TestCheckRepository(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://github.com/team/shop.git":       true,
		"https://user:secret@example.com/a/shop": true,
		"git@github.com:team/shop.git":           true,
		"ssh://git@example.com:2222/team/shop":   true,
		"":                                       false,
		"https://github.com":                     false,
		"ext::sh -c calc":                        false,
		"--upload-pack=calc":                     false,
		"file:///C:/secret":                      false,
		"C:\\work\\shop":                         false,
		"ssh://-oProxyCommand=calc/x":            false,
		"-oProxyCommand=calc@host:x":             false,
	} {
		if err := checkRepository(address); (err == nil) != ok {
			t.Errorf("%q: %v", address, err)
		}
	}
	if got := withoutPassword("https://user:secret@example.com/a/shop"); strings.Contains(got, "secret") {
		t.Errorf("the password is shown: %s", got)
	}
}

func TestCheckNewProject(t *testing.T) {
	a := pageApp(t)
	if _, err := a.CheckNewProject(NewProject{Kind: "laravel", Folder: "shop"}); err == nil {
		t.Error("accepted before Hyper Stack is installed")
	}
	write(t, filepath.Join(a.P.Bin, a.RT.WebName(), ".hyper-installed"), "")
	write(t, filepath.Join(a.P.WWW, "taken", "index.php"), "<?php")
	elsewhere := filepath.Join(t.TempDir(), "old")
	write(t, filepath.Join(elsewhere, "index.php"), "<?php")
	if err := a.saveSite(Site{Name: "old-shop", Domain: "old-shop.test", Root: elsewhere}); err != nil {
		t.Fatal(err)
	}
	root, err := a.CheckNewProject(NewProject{Kind: "laravel", Folder: "shop"})
	if err != nil || root != filepath.Join(a.P.WWW, "shop") {
		t.Errorf("got %q, %v", root, err)
	}
	for _, folder := range []string{"", "..", "a/b", `a\b`, "a & calc", "-x", ".git", "nul", "Con.x", "dot.", "متجر", "taken", "Old_Shop"} {
		if _, err := a.CheckNewProject(NewProject{Kind: "laravel", Folder: folder}); err == nil {
			t.Errorf("the folder %q was accepted", folder)
		}
	}
	if _, err := a.CheckNewProject(NewProject{Kind: "zip", Folder: "x"}); err == nil {
		t.Error("an unknown kind was accepted")
	}
	if got, err := a.CheckNewProject(NewProject{Kind: "folder", Path: elsewhere}); err != nil || got != elsewhere {
		t.Errorf("an existing folder: got %q, %v", got, err)
	}
}

func TestWhatAFreshCopyNeeds(t *testing.T) {
	root := t.TempDir()
	if NeedsPackages(root) || needsBuild(root) {
		t.Error("a plain folder needs nothing")
	}
	write(t, filepath.Join(root, "composer.json"), "{}")
	write(t, filepath.Join(root, "package.json"), `{"scripts":{"build":"vite build"}}`)
	if !NeedsPackages(root) || !needsBuild(root) {
		t.Error("a fresh clone needs its packages and a build")
	}
	write(t, filepath.Join(root, "vendor", "autoload.php"), "")
	write(t, filepath.Join(root, "public", "build", "manifest.json"), "{}")
	if NeedsPackages(root) || needsBuild(root) {
		t.Error("they are there already")
	}
}

// The real thing, with real downloads: HYPER_LIVE=<an install's folder> go test -run Live
func TestLiveLaravelAndClone(t *testing.T) {
	from := os.Getenv("HYPER_LIVE")
	if from == "" {
		t.Skip("HYPER_LIVE is not set")
	}
	a := pageApp(t)
	a.Out = os.Stdout
	// Copies: preparing PHP writes its php.ini, which must not happen to a real install.
	for _, part := range []string{"php/" + project.DefaultPHP, "composer"} {
		if err := os.CopyFS(filepath.Join(a.P.Bin, part), os.DirFS(filepath.Join(from, "bin", part))); err != nil {
			t.Fatal(err)
		}
	}
	ca, err := os.ReadFile(filepath.Join(from, "bin", "cacert.pem"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a.P.Bin, "cacert.pem"), string(ca))
	t.Run("laravel", func(t *testing.T) {
		t.Parallel()
		root := filepath.Join(a.P.WWW, "fresh-one")
		if err := a.newLaravel(t.Context(), root); err != nil {
			t.Fatal(err)
		}
		if NeedsPackages(root) || !fileExists(filepath.Join(root, ".env")) {
			t.Error("the project is not complete")
		}
	})
	t.Run("clone", func(t *testing.T) {
		t.Parallel()
		if err := a.clone(t.Context(), "https://github.com/laravel/laravel.git", filepath.Join(a.P.WWW, "cloned")); err != nil {
			t.Error(err)
		}
		err := a.clone(t.Context(), "https://github.com/HyperDesignCo/there-is-no-such-repository.git", filepath.Join(a.P.WWW, "none"))
		if err == nil || dirExists(filepath.Join(a.P.WWW, "none")) {
			t.Error("a repository that does not exist")
		}
		t.Log(err)
	})
}

func TestComposerErrorNamesAFailedDownload(t *testing.T) {
	for code, download := range map[string]bool{"100": true, "2": false} {
		name, args := shellCommand("exit " + code)
		err := composerError("not created", exec.Command(name, args...).Run())
		if strings.Contains(err.Error(), "internet connection") != download {
			t.Errorf("exit %s: %v", code, err)
		}
	}
}
