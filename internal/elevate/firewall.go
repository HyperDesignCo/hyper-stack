package elevate

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// FirewallRule is the name of our rules in the Windows firewall.
const FirewallRule = "Hyper Stack on the local network"

// Network is what sharing on the local network needs from the system: a way
// through the Windows firewall (macOS asks by itself, if its firewall is on at
// all), and this computer's own trust in the certificate of the .local names.
type Network struct {
	Web   string // the web server program
	Hyper string // this program, which answers for the .local names
	CA    string // the certificate
}

// Open reports whether other devices already get through the firewall.
func (f Network) Open() bool {
	if runtime.GOOS != "windows" {
		return true
	}
	out, err := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name="+FirewallRule, "verbose").CombinedOutput()
	if err != nil {
		return false
	}
	text := strings.ToLower(string(out))
	return strings.Contains(text, strings.ToLower(f.Web)) && strings.Contains(text, strings.ToLower(f.Hyper))
}

// Trusted reports whether this computer trusts the certificate.
func (f Network) Trusted() bool { return CATrusted(f.CA) }

// Allow does both, with one question of the system.
func (f Network) Allow() error {
	if runtime.GOOS == "darwin" {
		return macTrustNetwork(f.CA)
	}
	return runElevated(fmt.Sprintf(`_elevated network "%s" "%s" "%s"`, f.Web, f.Hyper, f.CA))
}

// allowFirewall runs elevated. Only devices of the same network get through.
func allowFirewall(web, hyper string) error {
	for _, p := range []string{web, hyper} {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%q is not a full path", p)
		}
	}
	closeFirewall()
	for _, a := range [][]string{{"protocol=TCP", "program=" + web}, {"protocol=UDP", "localport=5353", "program=" + hyper}} {
		// A question of Windows that was once answered with Cancel left a rule
		// that blocks the program, and a block always wins.
		_ = exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name=all", "dir=in", a[len(a)-1]).Run() //nolint:gosec // one of our own two programs
		args := append([]string{"advfirewall", "firewall", "add", "rule", "name=" + FirewallRule, "dir=in", "action=allow", "profile=any", "remoteip=localsubnet"}, a...)
		if out, err := exec.Command("netsh", args...).CombinedOutput(); err != nil { //nolint:gosec // fixed arguments and our own two programs
			return fmt.Errorf("netsh failed: %w\n%s", err, out)
		}
	}
	return nil
}

func closeFirewall() {
	_ = exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+FirewallRule).Run()
}
