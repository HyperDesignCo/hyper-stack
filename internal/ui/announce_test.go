package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestAnnouncerFollowsWhatIsShared(t *testing.T) {
	var log []string
	broken := false
	n := &announcer{names: map[string]func(){}, announce: func(host, ip string, port int) (func(), error) {
		if broken {
			return nil, errors.New("no")
		}
		log = append(log, fmt.Sprint("+", host, " ", ip))
		return func() { log = append(log, "-"+host) }, nil
	}}
	check := func(want ...string) {
		t.Helper()
		if !slices.Equal(log, want) {
			t.Errorf("got %q, want %q", log, want)
		}
		log = nil
	}
	n.want([]string{"a.local"}, "10.0.0.1", 443)
	check("+a.local 10.0.0.1")
	n.want([]string{"a.local"}, "10.0.0.1", 443)
	check()
	n.want([]string{"a.local", "b.local"}, "10.0.0.1", 443)
	check("+b.local 10.0.0.1")
	n.want([]string{"b.local"}, "10.0.0.2", 443) // another network
	slices.Sort(log[:2])
	check("-a.local", "-b.local", "+b.local 10.0.0.2")
	n.want(nil, "", 443)
	check("-b.local")
	broken = true
	n.want([]string{"a.local"}, "10.0.0.2", 443)
	broken = false
	n.want([]string{"a.local"}, "10.0.0.2", 443) // tried again
	check("+a.local 10.0.0.2")
}
