// Package elevate runs the few operations that need Administrator rights
// (trusting the local CA, letting the user edit the hosts file) in a short-lived
// elevated copy of hyper, so the tool itself never runs as admin.
package elevate

import (
	"crypto/sha1" //nolint:gosec // see Thumbprint
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// AdminPrompt describes, for messages, the one-time permission request on this OS.
func AdminPrompt() string {
	if runtime.GOOS == "darwin" {
		return "macOS will ask for your password"
	}
	return "Windows will ask for administrator permission"
}

// CAName is the CA's common name, used to find it in the trust store.
const CAName = "Hyper Stack Local CA"

// NetworkCAName is the common name of the CA other devices install. It names the
// computer, because a phone may have one of each colleague.
func NetworkCAName() string {
	h, _ := os.Hostname()
	h, _, _ = strings.Cut(h, ".")
	return "Hyper Stack on " + h
}

// HostsPath is the system hosts file.
func HostsPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	}
	return "/etc/hosts"
}

// HostsWritable reports whether the current user can modify the hosts file.
func HostsWritable() bool {
	f, err := os.OpenFile(HostsPath(), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// Thumbprint returns the SHA-1 fingerprint of the first certificate in a PEM
// file, the same identifier Windows uses to find it in the trust store.
func Thumbprint(pemPath string) (string, error) {
	b, err := os.ReadFile(pemPath)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return "", fmt.Errorf("%s is not a PEM certificate", pemPath)
	}
	sum := sha1.Sum(block.Bytes) //nolint:gosec // SHA-1 is Windows' certificate identifier here, not a security check
	return hex.EncodeToString(sum[:]), nil
}

// CATrusted reports whether THIS CA certificate (not just one with the same
// name) is in the machine trust store. A new install folder creates a new CA,
// which must be trusted again.
func CATrusted(caPath string) bool {
	if runtime.GOOS == "darwin" {
		return macTrusted(caPath)
	}
	if runtime.GOOS != "windows" {
		return false
	}
	tp, err := Thumbprint(caPath)
	if err != nil {
		return false
	}
	return exec.Command("certutil", "-verifystore", "Root", tp).Run() == nil
}

// CATrustedByName reports whether any CA with our name is trusted (used by uninstall).
func CATrustedByName() bool {
	if runtime.GOOS == "darwin" {
		return len(macSHA1s(CAName))+len(macSHA1s(NetworkCAName())) > 0
	}
	if runtime.GOOS != "windows" {
		return false
	}
	return exec.Command("certutil", "-store", "Root", CAName).Run() == nil ||
		exec.Command("certutil", "-store", "Root", NetworkCAName()).Run() == nil //nolint:gosec // our own name
}

// SetupNeeded reports whether hyper install must request elevation for this CA.
func SetupNeeded(caPath string) bool { return !HostsWritable() || !CATrusted(caPath) }

// RunSetup relaunches this executable elevated (one UAC prompt) to run Do("setup", ...).
func RunSetup(caPath string) error {
	if runtime.GOOS == "darwin" {
		return macRunSetup(caPath)
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("elevation is only implemented for Windows and macOS")
	}
	return runElevated(fmt.Sprintf(`_elevated setup "%s" "%s"`, caPath, os.Getenv("USERDOMAIN")+`\`+os.Getenv("USERNAME")))
}

// runElevated runs this program again as Administrator (one UAC prompt).
func runElevated(args string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	script := fmt.Sprintf("$p = Start-Process -FilePath %s -ArgumentList %s -Verb RunAs -Wait -PassThru; exit $p.ExitCode", q(exe), q(args))
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput() //nolint:gosec // this exe and its own arguments, quoted for PowerShell
	if err != nil {
		return fmt.Errorf("the elevated step did not complete (was the UAC prompt declined?): %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Do performs an elevated operation. Called from the hidden _elevated command.
func Do(op string, args []string) error {
	switch op {
	case "setup": // setup <caPath> <user>
		if len(args) != 2 {
			return fmt.Errorf("setup needs <caPath> <user>")
		}
		if out, err := exec.Command("certutil", "-addstore", "-f", "Root", args[0]).CombinedOutput(); err != nil {
			return fmt.Errorf("certutil failed: %w\n%s", err, out)
		}
		if out, err := exec.Command("icacls", HostsPath(), "/grant", args[1]+":(M)").CombinedOutput(); err != nil {
			return fmt.Errorf("icacls failed: %w\n%s", err, out)
		}
		return nil
	case "network": // network <web server> <this program> <caPath>
		if len(args) != 3 {
			return fmt.Errorf("network needs <web server> <hyper> <caPath>")
		}
		if err := allowFirewall(args[0], args[1]); err != nil {
			return err
		}
		if out, err := exec.Command("certutil", "-addstore", "-f", "Root", args[2]).CombinedOutput(); err != nil {
			return fmt.Errorf("certutil failed: %w\n%s", err, out)
		}
		return nil
	case "teardown": // teardown <user>
		closeFirewall()
		// Each call removes one certificate with this name; earlier installs and
		// test folders may each have left one, so repeat until none is left.
		for _, name := range []string{CAName, NetworkCAName()} {
			for i := 0; i < 20; i++ {
				if exec.Command("certutil", "-delstore", "Root", name).Run() != nil { //nolint:gosec // our own names
					break
				}
			}
		}
		if len(args) == 1 {
			_ = exec.Command("icacls", HostsPath(), "/remove:g", args[0]).Run()
		}
		return nil
	}
	return fmt.Errorf("unknown elevated operation %q", op)
}

// RunTeardown removes the CA and the hosts permission (one UAC prompt).
func RunTeardown() error {
	if runtime.GOOS == "darwin" {
		return macRunTeardown()
	}
	return runElevated(fmt.Sprintf(`_elevated teardown "%s"`, os.Getenv("USERDOMAIN")+`\`+os.Getenv("USERNAME")))
}
