package netguard

import "testing"

// IsLoopback takes a host or a host:port, bracketed or not, as authn's Host
// check did; every other copy took a bare host only and missed the
// bracketed and host:port forms.
func TestIsLoopback(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "localhost:0": true, "127.0.0.1": true, "127.0.0.2": true, "::1": true, "[::1]": true, "[::1]:8080": true,
		"::ffff:127.0.0.1": true, "127.0.0.1:8080": true,
		"": false, "example.com": false, "10.0.0.1": false, "localhost.evil.com": false, "127.0.0.1.nip.io": false, "[::2]:80": false, "0.0.0.0": false,
	} {
		if got := IsLoopback(host); got != want {
			t.Errorf("IsLoopback(%q) = %v, want %v", host, got, want)
		}
	}
}
