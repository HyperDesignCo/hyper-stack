package lan

import (
	"errors"
	"net"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// unreachable reports whether err means this host cannot send to the multicast
// group at all: some CI runners (GitHub's hosted macOS) route no multicast, so
// the live test is skipped there rather than failed. A real network routes it.
func unreachable(err error) bool {
	return errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH)
}

func TestHost(t *testing.T) {
	for in, want := range map[string]string{"shop.test": "shop.local", "ackd12.test": "ackd12.local", "api.shop.test": "api-shop.local"} {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAnswers(t *testing.T) {
	reply := func(name string, response bool) []byte {
		m := dnsmessage.Message{Header: dnsmessage.Header{Response: response}, Answers: []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Class: dnsmessage.ClassINET},
			Body:   &dnsmessage.AResource{A: [4]byte{192, 168, 1, 7}},
		}}}
		b, err := m.Pack()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if got := answers(reply("Shop.local.", true), "shop.local"); !slices.Equal(got, []string{"192.168.1.7"}) {
		t.Errorf("got %v", got)
	}
	if got := append(answers(reply("other.local.", true), "shop.local"), answers(reply("shop.local.", false), "shop.local")...); len(got) != 0 {
		t.Errorf("another name or a question is no answer: %v", got)
	}
	if answers([]byte("junk"), "shop.local") != nil {
		t.Error("junk is no answer")
	}
}

// Uses the real network, so only when asked for (CI does, on macOS).
func TestAnnounce(t *testing.T) {
	if os.Getenv("HYPER_TEST_LAN") == "" {
		t.Skip("set HYPER_TEST_LAN=1 to announce a name on this network")
	}
	ip := Address()
	host := "hyper-stack-trial.local"
	stop, err := Announce(host, ip, 443)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Lookup(host, 3*time.Second)
	t.Logf("%s is %v, want %s (%v)", host, got, ip, err)
	if unreachable(err) {
		stop()
		t.Skip("this network routes no multicast:", err)
	}
	if !slices.Contains(got, ip) {
		t.Error("nobody answers for the name")
	}
	stop()
	time.Sleep(time.Second)
	if got, _ = Lookup(host, 2*time.Second); len(got) != 0 {
		t.Errorf("still announced after stopping: %v", got)
	}
}

func TestAnswer(t *testing.T) {
	ask := func(name string, typ dnsmessage.Type, class dnsmessage.Class) []byte {
		m := dnsmessage.Message{Header: dnsmessage.Header{ID: 7}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: typ, Class: class}}}
		b, err := m.Pack()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ip := net.IPv4(10, 0, 0, 5)
	phone := &net.UDPAddr{IP: net.IPv4(10, 0, 0, 9), Port: 5353}
	for _, typ := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA, dnsmessage.TypeALL} {
		b, to := answer(ask("Shop.local.", typ, dnsmessage.ClassINET|flushBit), phone, "shop.local", ip)
		if to != group || !slices.Equal(answers(b, "shop.local"), []string{"10.0.0.5"}) {
			t.Errorf("%v: wrong reply to %v", typ, to)
		}
	}
	plain := &net.UDPAddr{IP: phone.IP, Port: 40000}
	b, to := answer(ask("shop.local.", dnsmessage.TypeA, dnsmessage.ClassINET), plain, "shop.local", ip)
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil || to != plain || m.ID != 7 || len(m.Questions) != 1 {
		t.Errorf("a plain DNS client gets its question back: %v %v %v", m, to, err)
	}
	for _, p := range [][]byte{ask("other.local.", dnsmessage.TypeA, dnsmessage.ClassINET), ask("shop.local.", dnsmessage.TypeMX, dnsmessage.ClassINET), b, []byte("junk")} {
		if got, _ := answer(p, phone, "shop.local", ip); got != nil {
			t.Error("answered what it was not asked")
		}
	}
}

func TestCode(t *testing.T) {
	size, path, err := Code("http://atlas-store.local")
	if err != nil || size < 21 || len(path) == 0 {
		t.Errorf("%d %q %v", size, path, err)
	}
}
