package cli

import "strings"

// launchArgs returns the arguments to use when the program was opened by a
// double-click instead of from a terminal, or nil to keep the real ones. The
// bare command line would only print help, so a double-click opens the dashboard
// — and on Windows installs first, so a downloaded exe sets itself up when run.
//
// macOS passes no arguments from the app bundle (very old systems pass -psn_...).
// Windows gives a double-clicked exe its own console, which clicked reports.
func launchArgs(goos, exe string, args []string, clicked bool) []string {
	switch goos {
	case "darwin":
		if inAppBundle(exe) && (len(args) == 0 || len(args) == 1 && strings.HasPrefix(args[0], "-psn_")) {
			return []string{"ui"}
		}
	case "windows":
		if clicked && len(args) == 0 {
			return []string{"self-install", "--show"}
		}
	}
	return nil
}

func inAppBundle(exe string) bool { return strings.Contains(exe, ".app/Contents/MacOS/") }
