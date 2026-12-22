package config

import "fmt"

// Xdebug modes.
const (
	XdebugOff     = "off"
	XdebugTrigger = "trigger" // debug a request only when it asks for it (browser extension, XDEBUG_TRIGGER)
	XdebugAlways  = "always"  // every request connects to the editor
)

// XdebugPort is where editors listen for Xdebug 3 (its standard port).
const XdebugPort = 9003

// PHPSettings are the php.ini values a person changes, shared by every project
// and PHP version on this machine.
type PHPSettings struct {
	MemoryMB     int    `json:"memory_mb"`
	UploadMB     int    `json:"upload_mb"`
	MaxSeconds   int    `json:"max_seconds"` // 0 means no limit
	MaxInputVars int    `json:"max_input_vars"`
	Xdebug       string `json:"xdebug"`
}

// DefaultPHPSettings are the values of a fresh install.
func DefaultPHPSettings() PHPSettings {
	return PHPSettings{MemoryMB: 512, UploadMB: 64, MaxSeconds: 120, MaxInputVars: 5000, Xdebug: XdebugOff}
}

// XdebugOn reports whether Xdebug is loaded at all.
func (s PHPSettings) XdebugOn() bool { return s.Xdebug == XdebugTrigger || s.Xdebug == XdebugAlways }

// PostMB is the largest request accepted: a file of the full upload size plus
// room for the rest of its form.
func (s PHPSettings) PostMB() int { return s.UploadMB + 8 }

// Validate says what is wrong with s in words for the user.
func (s PHPSettings) Validate() error {
	for _, c := range []struct {
		what        string
		v, min, max int
	}{
		{"The memory limit (MB)", s.MemoryMB, 64, 65536},
		{"The largest upload (MB)", s.UploadMB, 1, 16384},
		{"The time limit (seconds, 0 for none)", s.MaxSeconds, 0, 86400},
		{"The number of form fields (max_input_vars)", s.MaxInputVars, 1000, 1000000},
	} {
		if c.v < c.min || c.v > c.max {
			return fmt.Errorf("%s must be between %d and %d, not %d", c.what, c.min, c.max, c.v)
		}
	}
	switch s.Xdebug {
	case XdebugOff, XdebugTrigger, XdebugAlways:
		return nil
	}
	return fmt.Errorf("xdebug must be %s, %s or %s, not %q", XdebugOff, XdebugTrigger, XdebugAlways, s.Xdebug)
}
