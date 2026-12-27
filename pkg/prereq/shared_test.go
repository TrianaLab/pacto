package prereq

import "testing"

// TestHostFor: the host rule under a base domain, the environment named
// once.
func TestHostFor(t *testing.T) {
	for _, c := range [][4]string{{"pay", "test", "", ""}, {"pay", "test", "apps.io", "pay.test.apps.io"}, {"pay", "test", "test.apps.io", "pay.test.apps.io"}} {
		if got := HostFor(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("HostFor(%q, %q, %q) = %q", c[0], c[1], c[2], got)
		}
	}
}

// TestSharedFit (R15-fields): whether a shared gateway is offered to a
// service is the server's rule: unread, runs nowhere the service runs, no
// base domain, a certificate that leaves an address out, or none at all.
func TestSharedFit(t *testing.T) {
	gw := &Gateway{Delivered: []string{"test", "prod"}, Certs: []string{"*.test.apps.io", "*.prod.apps.io"}, Domains: map[string]string{"test": "test.apps.io", "prod": "prod.apps.io"}}
	for name, c := range map[string]struct {
		envs []string
		g    *Gateway
		want string
	}{
		"fits":      {[]string{"test", "prod"}, gw, ""},
		"unread":    {[]string{"test"}, &Gateway{}, "not offered yet: Pacto has not read its certificate and base domains"},
		"nil":       {[]string{"test"}, nil, "not offered yet: Pacto has not read its certificate and base domains"},
		"apart":     {[]string{"dev"}, gw, "not offered: it runs in none of the environments pay runs in"},
		"no domain": {[]string{"test"}, &Gateway{Certs: []string{}, Domains: map[string]string{}}, "not offered: it has no base domain where the service runs"},
		"left out":  {[]string{"test"}, &Gateway{Certs: []string{"web.test.apps.io"}, Domains: map[string]string{"test": "test.apps.io"}}, "not offered: its certificate covers only web.test.apps.io, not pay.test.apps.io"},
		"no cert":   {[]string{"test"}, &Gateway{Certs: []string{}, Domains: map[string]string{"test": "test.apps.io"}}, "not offered: it has no certificate, not pay.test.apps.io"},
	} {
		if got := SharedFit("pay", c.envs, c.g); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
