// Package lan makes a project findable by the other devices on the local
// network: it announces a name such as shop.local through the system's own
// multicast DNS service, so no router, DNS server or hosts file is involved.
package lan

import (
	"errors"
	"net"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Unreachable reports whether err means this computer cannot send to the
// multicast group at all, because the network carries no multicast. The name
// cannot be looked up or announced there, but the server still runs.
func Unreachable(err error) bool {
	return errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH)
}

// Host is the name of a project on the network: shop.test is shop.local. A name
// with more parts is joined, because .local names have only one.
func Host(domain string) string {
	return strings.ReplaceAll(strings.TrimSuffix(domain, ".test"), ".", "-") + ".local"
}

// Address is this computer's address on the local network, or "".
func Address() string {
	// Connecting a UDP socket sends nothing: it only asks which address the
	// computer would use to reach others.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		defer func() { _ = c.Close() }()
		if ip := c.LocalAddr().(*net.UDPAddr).IP; usable(ip) && !tunnel(ip) {
			return ip.String()
		}
	}
	// A VPN may own that route: take the first ordinary network.
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || i.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && usable(n.IP) {
				return n.IP.String()
			}
		}
	}
	return ""
}

func usable(ip net.IP) bool {
	return ip.To4() != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified()
}

// tunnel reports whether ip belongs to a point-to-point connection (a VPN).
func tunnel(ip net.IP) bool {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagPointToPoint == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return true
			}
		}
	}
	return false
}

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Lookup asks the network who has the name host, and returns the addresses that
// answer until wait is over. No answer is not an error.
func Lookup(host string, wait time.Duration) ([]string, error) {
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return nil, err
	}
	msg := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}
	q, err := msg.Pack()
	if err != nil {
		return nil, err
	}
	local := Address()
	if local == "" {
		return nil, errors.New("this computer is not connected to a network")
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(local)})
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()
	end := time.Now().Add(wait)
	seen := map[string]bool{}
	var out []string
	buf := make([]byte, 9000)
	for again := time.Now(); time.Now().Before(end); {
		if !time.Now().Before(again) { // packets get lost on Wi-Fi: ask more than once
			if _, err := c.WriteToUDP(q, group); err != nil {
				return nil, err
			}
			again = time.Now().Add(wait / 3)
		}
		stop := again
		if end.Before(stop) {
			stop = end
		}
		_ = c.SetReadDeadline(stop)
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		for _, ip := range answers(buf[:n], host) {
			if !seen[ip] {
				seen[ip] = true
				out = append(out, ip)
			}
		}
	}
	return out, nil
}

// answers are the addresses a DNS reply gives for host.
func answers(packet []byte, host string) []string {
	var m dnsmessage.Message
	if m.Unpack(packet) != nil || !m.Response {
		return nil
	}
	var out []string
	for _, r := range append(m.Answers, m.Additionals...) {
		if a, ok := r.Body.(*dnsmessage.AResource); ok && strings.EqualFold(r.Header.Name.String(), host+".") {
			out = append(out, net.IP(a.A[:]).String())
		}
	}
	return out
}
