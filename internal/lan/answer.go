package lan

import (
	"errors"
	"net"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	ttl       = 120    // seconds a device remembers the name (RFC 6762, 10)
	typeNSEC  = 47     // "these are all the records there are"
	flushBit  = 0x8000 // on an answer: forget older ones. On a question: a direct reply will do
	classMask = 0x7fff
)

// answer is the reply to a multicast DNS packet and where to send it, or nil if
// the packet does not ask for host.
func answer(packet []byte, from *net.UDPAddr, host string, ip net.IP) ([]byte, *net.UDPAddr) {
	var m dnsmessage.Message
	if m.Unpack(packet) != nil || m.Response {
		return nil, nil
	}
	for _, q := range m.Questions {
		if !strings.EqualFold(q.Name.String(), host+".") || q.Class&classMask != dnsmessage.ClassINET {
			continue
		}
		if q.Type != dnsmessage.TypeA && q.Type != dnsmessage.TypeAAAA && q.Type != dnsmessage.TypeALL {
			continue
		}
		if from.Port == group.Port {
			b, err := reply(dnsmessage.Message{}, host, ip, ttl)
			if err != nil {
				return nil, nil
			}
			return b, group
		}
		// A plain DNS client: it wants its own question back, sent to itself.
		b, err := reply(dnsmessage.Message{Header: dnsmessage.Header{ID: m.ID}, Questions: []dnsmessage.Question{q}}, host, ip, 10)
		if err != nil {
			return nil, nil
		}
		return b, from
	}
	return nil, nil
}

// reply adds to m the address of host, and that it has no other kind of address:
// without that a phone keeps waiting for an IPv6 one.
func reply(m dnsmessage.Message, host string, ip net.IP, ttl uint32) ([]byte, error) {
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return nil, err
	}
	class := dnsmessage.ClassINET
	if len(m.Questions) == 0 {
		class |= flushBit
	}
	m.Response, m.Authoritative = true, true
	var next []byte
	for _, l := range strings.Split(host, ".") {
		next = append(append(next, byte(len(l))), l...) //nolint:gosec // a DNS label is at most 63 bytes
	}
	next = append(next, 0, 0, 1, 0x40) // the name itself, then a map with only type A
	m.Answers = []dnsmessage.Resource{{
		Header: dnsmessage.ResourceHeader{Name: name, Class: class, TTL: ttl}, Body: &dnsmessage.AResource{A: [4]byte(ip.To4())},
	}}
	m.Additionals = []dnsmessage.Resource{{
		Header: dnsmessage.ResourceHeader{Name: name, Class: class, TTL: ttl}, Body: &dnsmessage.UnknownResource{Type: typeNSEC, Data: next},
	}}
	return m.Pack()
}

func isClosed(err error) bool { return errors.Is(err, net.ErrClosed) }

// interfaceOf is the network interface that has the address ip.
func interfaceOf(ip net.IP) *net.Interface {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return &i
			}
		}
	}
	return nil
}
