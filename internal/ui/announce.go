package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hyperdesign/hyper-stack/internal/app"
	"github.com/hyperdesign/hyper-stack/internal/lan"
)

// announcer keeps the names of the shared projects known on the local network,
// for as long as Hyper Stack is open.
type announcer struct {
	announce func(host, ip string, port int) (func(), error)
	names    map[string]func() // host -> stop
	ip       string
	failed   string
}

// want makes the announced names exactly hosts, at ip.
func (n *announcer) want(hosts []string, ip string, port int) {
	if ip != n.ip {
		n.stop()
		n.ip = ip
	}
	keep := map[string]bool{}
	for _, h := range hosts {
		keep[h] = true
	}
	for h, stop := range n.names {
		if !keep[h] {
			stop()
			delete(n.names, h)
		}
	}
	if ip == "" {
		return
	}
	for _, h := range hosts {
		if n.names[h] != nil {
			continue
		}
		stop, err := n.announce(h, ip, port)
		if err != nil {
			if n.failed != err.Error() { // it is tried again, but said once
				fmt.Fprintf(os.Stderr, "could not announce %s on the network: %v\n", h, err)
				n.failed = err.Error()
			}
			continue
		}
		n.names[h], n.failed = stop, ""
	}
}

func (n *announcer) stop() {
	for h, stop := range n.names {
		stop()
		delete(n.names, h)
	}
}

// announceSites follows the shared projects until ctx ends.
func announceSites(ctx context.Context) {
	const every = 3 * time.Second
	n := &announcer{announce: lan.Announce, names: map[string]func(){}}
	defer n.stop()
	last := time.Now().Round(0)
	for {
		// After sleep the network forgot that we listen, even at the same address.
		if now := time.Now().Round(0); now.Sub(last) > 5*every {
			n.stop()
		}
		last = time.Now().Round(0)
		if a, err := app.New(io.Discard, false); err == nil {
			var hosts []string
			if a.P.Configured {
				hosts = a.NetworkHosts(ctx)
			}
			ip := ""
			if len(hosts) > 0 {
				ip = lan.Address()
			}
			n.want(hosts, ip, a.S.HTTPSPort)
			a.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
