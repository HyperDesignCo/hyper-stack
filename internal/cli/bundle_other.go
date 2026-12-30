//go:build !windows

package cli

// doubleClicked is a Windows idea; elsewhere a double-click arrives differently
// (macOS through the app bundle, handled by launchArgs with the exe path).
func doubleClicked() bool { return false }
