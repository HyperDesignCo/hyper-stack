//go:build !windows && !darwin

package lan

import "errors"

// Announce is only implemented for Windows and macOS.
func Announce(string, string, int) (func(), error) {
	return nil, errors.New("sharing on the local network works on Windows and macOS")
}
