package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckNewPorts(t *testing.T) {
	a := pageApp(t)
	free := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	good := Ports{HTTP: free(), HTTPS: free(), MySQL: free()}
	if err := a.checkNewPorts(good); err != nil {
		t.Fatalf("free ports were refused: %v", err)
	}
	for name, c := range map[string]struct {
		change func(*Ports)
		says   string
	}{
		"zero":     {func(p *Ports) { p.HTTP = 0 }, "between"},
		"too big":  {func(p *Ports) { p.HTTPS = 70000 }, "between"},
		"twice":    {func(p *Ports) { p.HTTPS = p.HTTP }, "cannot both"},
		"redis":    {func(p *Ports) { p.MySQL = a.S.RedisPort }, "Redis"},
		"occupied": {func(p *Ports) { p.HTTP = taken.Addr().(*net.TCPAddr).Port }, "is used by"},
	} {
		p := good
		c.change(&p)
		if err := a.checkNewPorts(p); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v, want %q", name, err, c.says)
		}
	}
}

func TestFreePortsStepAside(t *testing.T) {
	a := pageApp(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	a.S.MySQLPort = l.Addr().(*net.TCPAddr).Port
	p, taken := a.FreePorts()
	if p.MySQL == a.S.MySQLPort || p.MySQL < 3307 || p.MySQL > 3316 {
		t.Errorf("proposed port %d for MySQL", p.MySQL)
	}
	if !strings.Contains(strings.Join(taken, "\n"), fmt.Sprintf("uses port %d", a.S.MySQLPort)) {
		t.Errorf("does not say who uses the port: %q", taken)
	}
	if _, err := a.CheckInstall("", Ports{HTTP: 1, HTTPS: 2}); err == nil || !strings.Contains(err.Error(), "is used by") {
		t.Errorf("a used port was accepted: %v", err)
	}
}

func TestAnInstallThatStoppedHalfwayIsNotInstalled(t *testing.T) {
	a := pageApp(t)
	web := filepath.Join(a.P.Bin, a.RT.WebName())
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(web, ".hyper-installed"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.requireInstalled(); err != nil {
		t.Fatalf("an install from an older version stopped counting: %v", err)
	}
	if err := os.WriteFile(a.unfinished(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if a.State(t.Context()).Installed {
		t.Error("only the web server is there, but it counts as installed")
	}
}
