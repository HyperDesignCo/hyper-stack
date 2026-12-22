package direct

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/download"
	"github.com/hyperdesign/hyper-stack/internal/process"
	rt "github.com/hyperdesign/hyper-stack/internal/runtime"
)

// Mailpit and Redis are optional: they are downloaded the first time a project
// (or the dashboard) needs them, not by hyper install.

// Pinned versions. The SHA-256 of each file is the digest GitHub shows for the
// release asset; bump deliberately.
const (
	MailpitVersion = "1.35.1"
	RedisVersion   = "8.12.2"
)

var mailpitSHA256 = map[string]string{
	"windows-amd64.zip":   "9d2c3cff5066130b4ec441a6d4e8bc53bc291ad9eaaab640ae120f912d708d27",
	"darwin-arm64.tar.gz": "b4a10f859ceaef30f19aa320571a4ea0c885d127e67dcede2bb4da66dd15443a",
	"darwin-amd64.tar.gz": "53ef44158d9219f17f6373f7f5abee0febe65f1affecff3808b2390e7932484b",
}

// redisWindowsSHA256 is the msys2 build from github.com/redis-windows/redis-windows
// (Redis publishes no Windows build of its own).
const redisWindowsSHA256 = "885bbe7c561448d65b7330a74b173a215a9003ef6299eaf765d6e0f9f775c16a"

// MailpitArtifact returns the Mailpit download for this platform.
func MailpitArtifact() (Artifact, error) {
	key := goos + "-" + goarch + ".tar.gz"
	if goos == "windows" {
		key = "windows-" + goarch + ".zip"
	}
	sum, ok := mailpitSHA256[key]
	if !ok {
		return Artifact{}, fmt.Errorf("mailpit has no build for %s/%s", goos, goarch)
	}
	return Artifact{
		Name: "mailpit-" + MailpitVersion,
		URL:  "https://github.com/axllent/mailpit/releases/download/v" + MailpitVersion + "/mailpit-" + key,
		Algo: download.SHA256, Checksum: sum,
	}, nil
}

// RedisArtifact returns the Redis download for this platform. Redis publishes
// no macOS build, so the Mac one is built and signed by our release workflow
// and attached to every Hyper Stack release (its checksum is in checksums.txt).
func RedisArtifact(ctx context.Context) (Artifact, error) {
	if goos == "windows" {
		name := "Redis-" + RedisVersion + "-Windows-x64-msys2.zip"
		return Artifact{
			Name: "redis-" + RedisVersion,
			URL:  "https://github.com/redis-windows/redis-windows/releases/download/" + RedisVersion + "/" + name,
			Algo: download.SHA256, Checksum: redisWindowsSHA256, StripTop: true,
		}, nil
	}
	base := releaseBase()
	sums, err := httpGet(ctx, base+"checksums.txt")
	if err != nil {
		return Artifact{}, err
	}
	sum, err := checksumFor(string(sums), redisMacAsset)
	if err != nil {
		return Artifact{}, fmt.Errorf("this Hyper Stack release has no Redis for macOS: %w", err)
	}
	return Artifact{Name: "redis-" + RedisVersion, URL: base + redisMacAsset, Algo: download.SHA256, Checksum: sum}, nil
}

// redisMacAsset is the release file holding redis-server for macOS (both processors).
const redisMacAsset = "redis-darwin.tar.gz"

// ReleaseTag is the Hyper Stack release this program came from ("v0.9.0"), set
// at startup. Empty for a development build, which then uses the latest release.
var ReleaseTag string

func releaseBase() string {
	const repo = "https://github.com/HyperDesignCo/hyper-stack/releases/"
	if ReleaseTag == "" {
		return repo + "latest/download/"
	}
	return repo + "download/" + ReleaseTag + "/"
}

func (r *Runtime) mailpitDir() string { return filepath.Join(r.P.Bin, "mailpit") }
func (r *Runtime) redisDir() string   { return filepath.Join(r.P.Bin, "redis") }

// ExtraInstalled reports whether an optional service has been downloaded.
func (r *Runtime) ExtraInstalled(svc rt.Service) bool {
	switch svc {
	case rt.Mailpit:
		return r.isInstalled(r.mailpitDir())
	case rt.Redis:
		return r.isInstalled(r.redisDir())
	}
	return false
}

// EnsureExtra downloads an optional service if it is missing.
func (r *Runtime) EnsureExtra(ctx context.Context, svc rt.Service) error {
	if err := r.requireSupported(); err != nil {
		return err
	}
	if r.ExtraInstalled(svc) {
		return nil
	}
	var (
		a   Artifact
		err error
	)
	switch svc {
	case rt.Mailpit:
		a, err = MailpitArtifact()
		if err == nil {
			err = r.installArtifact(a, r.mailpitDir())
		}
	case rt.Redis:
		a, err = RedisArtifact(ctx)
		if err == nil {
			err = r.installArtifact(a, r.redisDir())
		}
	default:
		return fmt.Errorf("service %q is not supported", svc)
	}
	return err
}

func (r *Runtime) mailpitSpec() process.Spec {
	data := filepath.Join(r.P.Root, "data", "mailpit")
	return process.Spec{
		Name: "mailpit", Bin: filepath.Join(r.mailpitDir(), binName("mailpit")),
		Args: []string{
			"--smtp", fmt.Sprintf("127.0.0.1:%d", r.S.MailSMTP),
			"--listen", fmt.Sprintf("127.0.0.1:%d", r.S.MailUI),
			"--database", filepath.Join(data, "mailpit.db"),
			"--disable-version-check",
		},
		RunDir: r.P.Run, LogFile: filepath.Join(r.P.Logs, "mailpit.log"),
	}
}

func (r *Runtime) redisSpec() process.Spec {
	data := filepath.Join(r.P.Root, "data", "redis")
	// The Windows build is an msys2 program: it understands C:/x/y, not C:\x\y.
	return process.Spec{
		Name: "redis", Bin: filepath.Join(r.redisDir(), binName("redis-server")),
		Args: []string{
			"--port", fmt.Sprint(r.S.RedisPort), "--bind", "127.0.0.1",
			"--dir", filepath.ToSlash(data), "--appendonly", "yes",
		},
		Dir:    data,
		RunDir: r.P.Run, LogFile: filepath.Join(r.P.Logs, "redis.log"),
	}
}

func (r *Runtime) extraSpec(svc rt.Service) (process.Spec, int, bool) {
	switch svc {
	case rt.Mailpit:
		return r.mailpitSpec(), r.S.MailSMTP, true
	case rt.Redis:
		return r.redisSpec(), r.S.RedisPort, true
	}
	return process.Spec{}, 0, false
}

func (r *Runtime) startExtra(ctx context.Context, svc rt.Service) error {
	s, port, _ := r.extraSpec(svc)
	if !r.ExtraInstalled(svc) {
		return fmt.Errorf("%s is not installed yet", svc)
	}
	sub := "mailpit"
	if svc == rt.Redis {
		sub = "redis"
	}
	if err := os.MkdirAll(filepath.Join(r.P.Root, "data", sub), 0o755); err != nil {
		return err
	}
	if process.Running(s) {
		return nil
	}
	if err := process.Start(s); err != nil {
		return err
	}
	return waitPort(ctx, port, 15*time.Second, string(svc))
}
