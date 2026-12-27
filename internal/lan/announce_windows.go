package lan

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/sys/windows"
)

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

// Windows can announce a service (DnsServiceRegister) but not a name of our
// own, so on Windows this program answers for it itself. Port 5353 is shared:
// Windows, browsers and this program all listen on it.

const ipMulticastLoop = 11 // IP_MULTICAST_LOOP in ws2ipdef.h

// Announce makes host lead to ip for every device on the network, until stop is
// called or this program ends.
func Announce(host, ip string, _ int) (stop func(), err error) {
	v4 := net.ParseIP(ip).To4()
	if v4 == nil {
		return nil, fmt.Errorf("%q is not an IPv4 address", ip)
	}
	ifi := interfaceOf(v4)
	if ifi == nil {
		return nil, fmt.Errorf("no network has the address %s", ip)
	}
	c, err := net.ListenMulticastUDP("udp4", ifi, group)
	if err != nil {
		return nil, err
	}
	// Go leaves out what this computer sends; its own browser may ask too.
	if raw, err := c.SyscallConn(); err == nil {
		_ = raw.Control(func(fd uintptr) {
			_ = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipMulticastLoop, 1)
		})
	}
	tell := func(ttl uint32) {
		if b, err := reply(dnsmessage.Message{}, host, v4, ttl); err == nil {
			_, _ = c.WriteToUDP(b, group)
		}
	}
	go func() {
		buf := make([]byte, 9000)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				if isClosed(err) {
					return
				}
				time.Sleep(50 * time.Millisecond) // e.g. a packet larger than the buffer
				continue
			}
			if b, to := answer(buf[:n], from, host, v4); b != nil {
				_, _ = c.WriteToUDP(b, to)
			}
		}
	}()
	tell(ttl)
	again := time.AfterFunc(time.Second, func() { tell(ttl) })
	return sync.OnceFunc(func() {
		again.Stop()
		tell(0) // devices forget the name now, not in two minutes
		_ = c.Close()
	}), nil
}
