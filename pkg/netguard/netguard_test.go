package netguard

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

var errRefused = errors.New("internal address refused")

func TestControlRefusesInternalAddresses(t *testing.T) {
	for addr, refused := range map[string]bool{
		"127.0.0.1:443":               true, // loopback
		"[::1]:443":                   true,
		"[::ffff:127.0.0.1]:443":      true, // v4-mapped loopback
		"10.0.0.7:80":                 true, // RFC 1918
		"172.16.4.2:80":               true,
		"192.168.1.1:80":              true,
		"169.254.169.254:80":          true, // cloud metadata (link-local)
		"[fd00:ec2::254]:80":          true, // cloud metadata over IPv6 (unique local)
		"[fe80::1]:80":                true, // link-local
		"0.0.0.0:80":                  true, // unspecified
		"0.1.2.3:80":                  true, // 0.0.0.0/8 ("this network")
		"100.100.100.200:80":          true, // shared address space, a cloud metadata endpoint
		"100.64.0.1:80":               true,
		"100.128.0.1:80":              false, // just past 100.64.0.0/10
		"[::ffff:10.0.0.7]:80":        true,  // v4-mapped private
		"[::ffff:169.254.169.254]:80": true,
		"[64:ff9b::a9fe:a9fe]:80":     true,  // NAT64 of 169.254.169.254
		"[64:ff9b::7f00:1]:80":        true,  // NAT64 of 127.0.0.1
		"[64:ff9b::808:808]:80":       false, // NAT64 of 8.8.8.8
		"[64:ff9b:1::1]:80":           true,  // local-use NAT64
		"[2002:a9fe:a9fe::1]:80":      true,  // 6to4 of 169.254.169.254
		"[2002:a00:7::1]:80":          true,  // 6to4 of 10.0.0.7
		"[2002:808:808::1]:80":        false, // 6to4 of 8.8.8.8
		"[::a9fe:a9fe]:80":            true,  // IPv4-compatible 169.254.169.254
		"[::a00:7]:80":                true,  // IPv4-compatible 10.0.0.7
		"[::808:808]:80":              false, // IPv4-compatible 8.8.8.8
		"[fc00::1]:80":                true,  // unique local (fc00::/7)
		"[fdff::1]:80":                true,
		"8.8.8.8:443":                 false,
		"[2001:4860:4860::8888]:443":  false,
		"garbage":                     true,
		"not-an-ip:80":                true,
	} {
		if err := Control(errRefused)("tcp", addr, nil); (err != nil) != refused {
			t.Errorf("Control(%q) = %v, want refused %v", addr, err, refused)
		}
	}
}

// A name that resolves to an internal address is refused at dial time; a host
// the open list names is dialed as it is.
func TestTransportRefusesAResolvedInternalAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	named := "localhost:" + port

	get := func(rt http.RoundTripper) error {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+named+"/", nil)
		resp, err := rt.RoundTrip(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	if err := get(Transport(nil, errRefused, nil)); !errors.Is(err, errRefused) {
		t.Errorf("dial of a name resolving to loopback: error = %v, want %v", err, errRefused)
	}
	if err := get(Transport(nil, errRefused, []string{named})); err != nil {
		t.Errorf("dial of an open host:port: %v", err)
	}
	// A host listed alone opens ports 80 and 443 only, never the test
	// server's port; a proxy opens its own host:port only.
	if err := get(Transport(nil, errRefused, []string{"localhost"})); !errors.Is(err, errRefused) {
		t.Errorf("dial of an open host on another port: error = %v, want %v", err, errRefused)
	}
	// The proxy is localhost:80; the request bypasses it (NO_PROXY) to the
	// proxy's host on another port.
	bypass := func(r *http.Request) (*url.URL, error) {
		if r.URL.Host == "proxy.invalid" {
			return &url.URL{Scheme: "http", Host: "localhost"}, nil
		}
		return nil, nil
	}
	proxied := &http.Transport{Proxy: bypass}
	if err := get(Transport(proxied, errRefused, nil)); !errors.Is(err, errRefused) {
		t.Errorf("dial through a proxy host on another port: error = %v, want %v", err, errRefused)
	}
	proxied.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: named})
	if err := get(Transport(proxied, errRefused, nil)); err != nil {
		t.Errorf("dial of the proxy's own host:port: %v", err)
	}
}

func TestProxyHosts(t *testing.T) {
	proxy, _ := url.Parse("http://proxy.corp:3128")
	if got := proxyAddrs(http.ProxyURL(proxy)); !slices.Equal(got, []string{"proxy.corp:3128", "proxy.corp:3128"}) {
		t.Errorf("proxyAddrs = %v", got)
	}
	for raw, want := range map[string]string{"http://proxy.corp": "proxy.corp:80", "https://[fd00::1]": "[fd00::1]:443", "socks5://s.corp": "s.corp:1080"} {
		u, _ := url.Parse(raw)
		if got := proxyAddrs(http.ProxyURL(u)); got[0] != want {
			t.Errorf("proxyAddrs(%s) = %v, want %s", raw, got, want)
		}
	}
	if got := proxyAddrs(nil); got != nil {
		t.Errorf("proxyAddrs(nil) = %v", got)
	}
	none := func(*http.Request) (*url.URL, error) { return nil, nil }
	if got := proxyAddrs(none); got != nil {
		t.Errorf("proxyAddrs(no proxy) = %v", got)
	}
}

// TestGateProviderRedirectIsRechecked: a redirect is a new dial, checked as
// the first one is, so a provider that answers with a redirect to the cloud
// metadata address or another loopback port gets nothing from it. The
// first hop is open here only because a test has no public address.
func TestGateProviderRedirectIsRechecked(t *testing.T) {
	var hit atomic.Bool
	inner := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit.Store(true) }))
	t.Cleanup(inner.Close)
	for _, to := range []string{"http://169.254.169.254/latest/meta-data/", inner.URL, strings.Replace(inner.URL, "127.0.0.1", "localhost", 1)} {
		outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, to, http.StatusTemporaryRedirect)
		}))
		c := &http.Client{Transport: Transport(nil, errRefused, []string{strings.TrimPrefix(outer.URL, "http://")})}
		resp, err := c.Post(outer.URL, "application/json", strings.NewReader("{}"))
		if err == nil {
			_ = resp.Body.Close()
		}
		outer.Close()
		if !errors.Is(err, errRefused) {
			t.Errorf("redirect to %s: error = %v, want %v", to, err, errRefused)
		}
	}
	if hit.Load() {
		t.Fatal("a redirect reached an internal address")
	}
}
