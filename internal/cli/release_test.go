package cli

import "testing"

func TestReleaseTag(t *testing.T) {
	for in, want := range map[string]string{"0.9.0": "v0.9.0", "v0.9.0": "v0.9.0", "0.0.1-dev": "", "0.0.0-dev": "", "": ""} {
		if got := releaseTag(in); got != want {
			t.Errorf("releaseTag(%q) = %q, want %q", in, got, want)
		}
	}
}
