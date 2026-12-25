//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveIntoKeepsWhatIsThere(t *testing.T) {
	trash, base := t.TempDir(), t.TempDir()
	for range 2 {
		write(t, filepath.Join(base, "shop", "a.txt"), "x")
		if err := moveInto(trash, filepath.Join(base, "shop")); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadDir(trash); len(got) != 2 {
		t.Errorf("%v", got)
	}
}
