//go:build !windows && !darwin

package update

import (
	"context"
	"errors"
	"io"
)

// Apply is not available on this system.
func Apply(context.Context, string, io.Writer, bool) error {
	return errors.New("updating is only available on Windows and macOS")
}
