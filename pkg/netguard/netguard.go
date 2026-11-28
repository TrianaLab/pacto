// Package netguard keeps an outbound request whose address comes from
// configuration or a contract off the internal network: loopback, private,
// shared, link-local (cloud metadata included) and unspecified addresses, in
// any IPv6 form that carries one. The check
// runs in the dialer, after name resolution, so a name that resolves to an
// internal address (DNS rebinding included) is refused as a literal IP is.
package netguard

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"syscall"
	"time"
)

// internalNets are the internal ranges the net.IP predicates do not name:
// 0.0.0.0/8, the shared address space (a cloud metadata endpoint lives
// there), unique local IPv6 and local-use NAT64.
var internalNets = cidrs("0.0.0.0/8", "100.64.0.0/10", "fc00::/7", "64:ff9b:1::/48")

// nat64 and sixToFour carry an IPv4 address inside an IPv6 one.
var nat64, sixToFour = cidrs("64:ff9b::/96")[0], cidrs("2002::/16")[0]

func cidrs(s ...string) []*net.IPNet {
	nets := make([]*net.IPNet, len(s))
	for i, c := range s {
		_, nets[i], _ = net.ParseCIDR(c) // ponytail: constant ranges always parse
	}
	return nets
}

// InternalIP reports whether ip is a loopback, private, shared, link-local or
// unspecified address, or an IPv6 form (v4-mapped, NAT64, 6to4) of one.
func InternalIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() ||
		slices.ContainsFunc(internalNets, func(n *net.IPNet) bool { return n.Contains(ip) }) {
		return true
	}
	switch {
	case nat64.Contains(ip):
		return InternalIP(ip[12:16])
	case sixToFour.Contains(ip):
		return InternalIP(ip[2:6])
	}
	return false
}

// Control is a [net.Dialer] Control func that answers refusal for an
// internal address, and for one it cannot read. It runs on the resolved
// address about to be dialed.
func Control(refusal error) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if ip := net.ParseIP(host); err != nil || ip == nil || InternalIP(ip) {
			return refusal
		}
		return nil
	}
}

// Transport is base (http.DefaultTransport when nil), cloned, dialing public
// addresses only and answering refusal for any other. It dials the hosts or
// host:port pairs open lists, and the proxy base's Proxy names, as they are.
func Transport(base *http.Transport, refusal error, open []string) *http.Transport {
	if base == nil {
		base = http.DefaultTransport.(*http.Transport)
	}
	open = append(slices.Clone(open), proxyHosts(base.Proxy)...)
	guarded := &net.Dialer{Timeout: 30 * time.Second, Control: Control(refusal)}
	plain := &net.Dialer{Timeout: 30 * time.Second}
	t := base.Clone()
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, err := net.SplitHostPort(addr); err == nil && (slices.Contains(open, addr) || slices.Contains(open, host)) {
			return plain.DialContext(ctx, network, addr)
		}
		return guarded.DialContext(ctx, network, addr)
	}
	return t
}

// proxyHosts are the hosts proxy sends requests through.
func proxyHosts(proxy func(*http.Request) (*url.URL, error)) []string {
	var hosts []string
	for _, scheme := range []string{"http", "https"} {
		if proxy == nil {
			break
		}
		u, err := proxy(&http.Request{URL: &url.URL{Scheme: scheme, Host: "proxy.invalid"}})
		if err == nil && u != nil {
			hosts = append(hosts, u.Hostname())
		}
	}
	return hosts
}
