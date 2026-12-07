package cli

import "testing"

func TestBundleArgs(t *testing.T) {
	app := "/Applications/Hyper Stack.app/Contents/MacOS/hyper"
	for _, c := range []struct {
		goos, exe string
		args      []string
		opens     bool
	}{
		{"darwin", app, nil, true},
		{"darwin", app, []string{"-psn_0_12345"}, true},
		{"darwin", app, []string{"status"}, false},
		{"darwin", "/usr/local/bin/hyper", nil, false},
		{"windows", app, nil, false},
	} {
		got := bundleArgs(c.goos, c.exe, c.args)
		if (len(got) == 1 && got[0] == "ui") != c.opens {
			t.Errorf("bundleArgs(%s, %s, %v) = %v", c.goos, c.exe, c.args, got)
		}
	}
}
