package cli

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"testing"
)

// TestMain points KUBECONFIG at a file that does not exist, so no test reads
// the developer's cluster through the default deps (clusterConfig, served);
// a test that wants a cluster sets its own.
func TestMain(m *testing.M) {
	_ = os.Setenv("KUBECONFIG", os.DevNull+".pacto-test-missing")
	// No test reaches the internet: a registry named like a real host
	// (reg.io) is refused at once through a proxy nothing listens on,
	// instead of waiting on that host; loopback test servers go direct.
	// The proxy environment is read once, before TestMain, so the default
	// transport (which every client here clones) is pointed at it directly.
	http.DefaultTransport.(*http.Transport).Proxy = noInternet
	os.Exit(m.Run())
}

// noInternet sends every request to a host off this machine through a proxy
// nothing listens on, so it fails at once; loopback goes direct.
func noInternet(r *http.Request) (*url.URL, error) {
	if ip := net.ParseIP(r.URL.Hostname()); r.URL.Hostname() == "localhost" || ip != nil && ip.IsLoopback() {
		return nil, nil
	}
	return &url.URL{Scheme: "http", Host: "127.0.0.1:1"}, nil
}
