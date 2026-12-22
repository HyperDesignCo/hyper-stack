package direct

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/hyperdesign/hyper-stack/internal/download"
	"github.com/hyperdesign/hyper-stack/internal/process"
)

// Sharing a site uses a Cloudflare quick tunnel: cloudflared connects out to
// Cloudflare, which gives a random https://<words>.trycloudflare.com address
// for as long as it runs. No account and no open port are needed.

// CloudflaredVersion is pinned; the SHA-256 of each file is the digest GitHub
// shows for the release asset.
const CloudflaredVersion = "2026.12.2"

var cloudflaredSHA256 = map[string]string{
	"windows-amd64.exe": "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264",
	"darwin-arm64.tgz":  "9a01239dc2fbdb1af4b7ea7230db612069ae2e6a2ca4466ee70e18b04b7156e3",
	"darwin-amd64.tgz":  "f64432dc7b116f78f70853900cc2bb2fd8bc2d9b38acd704b23dcdce2cacfa97",
}

// CloudflaredArtifact returns the cloudflared download for this platform.
func CloudflaredArtifact() (Artifact, error) {
	key := goos + "-" + goarch + ".tgz"
	if goos == "windows" {
		key = "windows-" + goarch + ".exe"
	}
	sum, ok := cloudflaredSHA256[key]
	if !ok {
		return Artifact{}, fmt.Errorf("cloudflared has no build for %s/%s", goos, goarch)
	}
	return Artifact{
		Name: "cloudflared-" + CloudflaredVersion,
		URL:  "https://github.com/cloudflare/cloudflared/releases/download/" + CloudflaredVersion + "/cloudflared-" + key,
		Algo: download.SHA256, Checksum: sum,
	}, nil
}

func (r *Runtime) cloudflaredDir() string { return filepath.Join(r.P.Bin, "cloudflared") }

// EnsureCloudflared downloads cloudflared the first time a site is shared.
func (r *Runtime) EnsureCloudflared() error {
	if err := r.requireSupported(); err != nil {
		return err
	}
	a, err := CloudflaredArtifact()
	if err != nil {
		return err
	}
	if goos != "windows" {
		return r.installArtifact(a, r.cloudflaredDir())
	}
	// Windows: a bare .exe, not an archive.
	marker := filepath.Join(r.cloudflaredDir(), installedMarker)
	if b, _ := os.ReadFile(marker); string(b) == a.Checksum {
		return nil
	}
	if err := os.MkdirAll(r.cloudflaredDir(), 0o755); err != nil {
		return err
	}
	if err := r.installFile(a, filepath.Join(r.cloudflaredDir(), "cloudflared.exe")); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte(a.Checksum), 0o644) //nolint:gosec // marker inside our own data directory
}

// ShareSpec is the tunnel process for a site. It reaches the site the way a
// browser does (HTTPS on this machine, with the site's name for the
// certificate), and checks that certificate against the Hyper Stack CA.
func (r *Runtime) ShareSpec(site, domain, caFile string) process.Spec {
	return process.Spec{
		Name: "share-" + site, Bin: filepath.Join(r.cloudflaredDir(), binName("cloudflared")),
		Args: []string{
			"tunnel", "--no-autoupdate",
			"--url", fmt.Sprintf("https://127.0.0.1:%d", r.S.HTTPSPort),
			"--origin-server-name", domain, "--origin-ca-pool", caFile,
		},
		RunDir: r.P.Run, LogFile: r.ShareLog(site),
	}
}

// ShareLog is where a site's tunnel writes its output (and its address).
func (r *Runtime) ShareLog(site string) string {
	return filepath.Join(r.P.Logs, "share-"+site+".log")
}

var tunnelURL = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// TunnelURL finds the public address cloudflared printed, or "".
func TunnelURL(log string) string {
	all := tunnelURL.FindAllString(log, -1)
	for i := len(all) - 1; i >= 0; i-- {
		if all[i] != "https://api.trycloudflare.com" {
			return all[i]
		}
	}
	return ""
}
