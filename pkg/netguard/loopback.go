package netguard

import (
	"net"
	"strings"
)

// IsLoopback reports whether hostOrHostPort names this machine: localhost
// or a loopback address, with or without a port and IPv6 brackets. A Host
// header that says so is one a DNS rebinding page cannot fake.
func IsLoopback(hostOrHostPort string) bool {
	host := hostOrHostPort
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
