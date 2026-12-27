package lan

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// Code is a QR code of text: how many squares each side has, and the SVG path
// that fills the dark ones.
func Code(text string) (size int, path string, err error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return 0, "", err
	}
	var b strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return c.Size, b.String(), nil
}
