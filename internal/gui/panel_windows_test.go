//go:build windows

package gui

import (
	"testing"

	"github.com/tailscale/win"
)

func TestPanelStaysOnTheScreen(t *testing.T) {
	const w, h, gap = 360, 480, 12
	for name, c := range map[string]struct {
		at   win.POINT
		area win.RECT
		x, y int32
	}{
		"taskbar below":       {win.POINT{X: 1700, Y: 1060}, win.RECT{Right: 1920, Bottom: 1032}, 1520, 540},
		"in the corner":       {win.POINT{X: 1900, Y: 1060}, win.RECT{Right: 1920, Bottom: 1032}, 1548, 540},
		"taskbar above":       {win.POINT{X: 1700, Y: 20}, win.RECT{Top: 48, Right: 1920, Bottom: 1080}, 1520, 60},
		"taskbar on the left": {win.POINT{X: 20, Y: 1000}, win.RECT{Left: 60, Right: 1920, Bottom: 1080}, 72, 508},
		"screen on the left":  {win.POINT{X: -200, Y: 1060}, win.RECT{Left: -1920, Bottom: 1032}, -380, 540},
	} {
		x, y, got := panelSpot(c.at, c.area, w, h, gap)
		if x != c.x || y != c.y || got != h {
			t.Errorf("%s: %d, %d, height %d; want %d, %d", name, x, y, got, c.x, c.y)
		}
	}
	if _, y, got := panelSpot(win.POINT{X: 500, Y: 500}, win.RECT{Right: 800, Bottom: 400}, w, h, gap); y != gap || got != 400-2*gap {
		t.Errorf("a low screen: y %d, height %d", y, got)
	}
}
