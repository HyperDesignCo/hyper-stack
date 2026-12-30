package cli

import (
	"slices"
	"testing"
)

func TestLaunchArgs(t *testing.T) {
	app := "/Applications/Hyper Stack.app/Contents/MacOS/hyper"
	win := `C:\Users\me\Downloads\hyper-windows-amd64.exe`
	for _, c := range []struct {
		name      string
		goos, exe string
		args      []string
		clicked   bool
		want      []string
	}{
		{"mac bundle, no args", "darwin", app, nil, false, []string{"ui"}},
		{"mac bundle, psn", "darwin", app, []string{"-psn_0_12345"}, false, []string{"ui"}},
		{"mac bundle, a command", "darwin", app, []string{"status"}, false, nil},
		{"mac cli binary", "darwin", "/usr/local/bin/hyper", nil, false, nil},
		{"windows double-click", "windows", win, nil, true, []string{"self-install", "--show"}},
		{"windows from a terminal", "windows", win, nil, false, nil},
		{"windows double-click, a command", "windows", win, []string{"status"}, true, nil},
	} {
		if got := launchArgs(c.goos, c.exe, c.args, c.clicked); !slices.Equal(got, c.want) {
			t.Errorf("%s: launchArgs = %v, want %v", c.name, got, c.want)
		}
	}
}
