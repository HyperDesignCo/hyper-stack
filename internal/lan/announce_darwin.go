package lan

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Announce makes host lead to ip for every device on the network, until stop is
// called or this program ends. macOS answers multicast DNS itself; dns-sd, which
// is part of it, hands over the name for as long as it runs.
func Announce(host, ip string, port int) (stop func(), err error) {
	if net.ParseIP(ip).To4() == nil {
		return nil, fmt.Errorf("%q is not an IPv4 address", ip)
	}
	// The shell ends dns-sd when its input closes, which also happens when this
	// program is killed, so no name is left behind.
	cmd := exec.Command("/bin/sh", "-c", `/usr/bin/dns-sd -P "$1" _https._tcp local "$2" "$3" "$4" >/dev/null 2>&1 & p=$!; cat >/dev/null; kill $p`,
		"sh", strings.TrimSuffix(host, ".local"), strconv.Itoa(port), host, ip)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	time.Sleep(300 * time.Millisecond)
	return func() { _ = in.Close(); _ = cmd.Wait() }, nil
}
