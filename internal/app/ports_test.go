package app

import (
	"net"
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
