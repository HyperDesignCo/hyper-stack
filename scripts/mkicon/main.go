// Command mkicon writes the macOS .iconset folder for the Hyper Stack icon.
// Turn it into an .icns file with: iconutil -c icns <folder>
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/hyperdesign/hyper-stack/internal/brand"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mkicon <folder.iconset>")
		os.Exit(2)
	}
	dir := filepath.Clean(os.Args[1])
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the build script chooses this folder
		fail(err)
	}
	for _, s := range []int{16, 32, 128, 256, 512} {
		write(filepath.Join(dir, fmt.Sprintf("icon_%dx%d.png", s, s)), s)
		write(filepath.Join(dir, fmt.Sprintf("icon_%dx%d@2x.png", s, s)), s*2)
	}
}

func write(path string, size int) {
	if err := os.WriteFile(path, brand.PNG(size), 0o644); err != nil { //nolint:gosec // a public icon at a path the build chose
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkicon:", err)
	os.Exit(1)
}
