package cli

import "strings"

// bundleArgs returns the arguments to use when the program was opened as a macOS
// application (double-click on Hyper Stack.app), or nil to keep the real ones.
// Finder passes no arguments (very old systems pass -psn_...), which would only
// print the command line help.
func bundleArgs(goos, exe string, args []string) []string {
	if goos != "darwin" || !inAppBundle(exe) {
		return nil
	}
	if len(args) == 0 || len(args) == 1 && strings.HasPrefix(args[0], "-psn_") {
		return []string{"ui"}
	}
	return nil
}

func inAppBundle(exe string) bool { return strings.Contains(exe, ".app/Contents/MacOS/") }
