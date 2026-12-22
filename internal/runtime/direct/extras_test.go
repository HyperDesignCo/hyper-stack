package direct

import (
	"strings"
	"testing"
)

func TestMailpitArtifactPerPlatform(t *testing.T) {
	defer func(o, a string) { goos, goarch = o, a }(goos, goarch)
	for _, p := range [][2]string{{"windows", "amd64"}, {"darwin", "arm64"}, {"darwin", "amd64"}} {
		goos, goarch = p[0], p[1]
		a, err := MailpitArtifact()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(a.URL, "/v"+MailpitVersion+"/mailpit-"+p[0]+"-"+p[1]) || len(a.Checksum) != 64 {
			t.Fatalf("%v: %+v", p, a)
		}
	}
	goos, goarch = "linux", "amd64"
	if _, err := MailpitArtifact(); err == nil {
		t.Fatal("linux must be refused")
	}
}

func TestReleaseBase(t *testing.T) {
	defer func(o string) { ReleaseTag = o }(ReleaseTag)
	ReleaseTag = ""
	if got := releaseBase(); !strings.HasSuffix(got, "/releases/latest/download/") {
		t.Fatal(got)
	}
	ReleaseTag = "v0.9.0"
	if got := releaseBase(); !strings.HasSuffix(got, "/releases/download/v0.9.0/") {
		t.Fatal(got)
	}
}

func TestTunnelURL(t *testing.T) {
	log := "INF Requesting new quick Tunnel on trycloudflare.com...\n" +
		"INF |  https://rhythm-lawyer-columnists-ones.trycloudflare.com   |\n"
	if got := TunnelURL(log); got != "https://rhythm-lawyer-columnists-ones.trycloudflare.com" {
		t.Fatalf("got %q", got)
	}
	if got := TunnelURL("ERR failed to request quick Tunnel: Post \"https://api.trycloudflare.com/tunnel\""); got != "" {
		t.Fatalf("the API address is not a tunnel: %q", got)
	}
}

func TestCloudflaredArtifactPerPlatform(t *testing.T) {
	defer func(o, a string) { goos, goarch = o, a }(goos, goarch)
	for _, p := range [][2]string{{"windows", "amd64"}, {"darwin", "arm64"}, {"darwin", "amd64"}} {
		goos, goarch = p[0], p[1]
		if a, err := CloudflaredArtifact(); err != nil || len(a.Checksum) != 64 || !strings.Contains(a.URL, p[0]+"-"+p[1]) {
			t.Fatalf("%v: %+v %v", p, a, err)
		}
	}
}
