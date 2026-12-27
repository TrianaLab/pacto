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

// TestCertHost (cold test 15 B1, R15-fields): the certificate host the
// builder suggests is the server's: the in-cluster name for an internal
// issuer, else the host rule under the first domain named outright.
func TestCertHost(t *testing.T) {
	ds := []string{"*.apps.io", "apps.io"}
	for _, c := range []struct {
		target, issuer string
		onService      bool
		domains        []string
		want           string
	}{
		{"postgresql", "internal-ca", false, ds, "postgresql"},
		{"postgresql", "letsencrypt", false, ds, "postgresql.pay.apps.io"},
		{"pay", "letsencrypt", true, ds, "pay.apps.io"},
		{"postgresql", "letsencrypt", false, []string{"pay.apps.io"}, "postgresql.pay.apps.io"},
		{"postgresql", "", false, []string{"*.apps.io"}, ""},
		{"postgresql", "", false, nil, ""},
		{"", "internal-ca", false, ds, ""},
	} {
		if got := CertHost(c.target, "pay", c.onService, c.issuer, c.domains); got != c.want {
			t.Errorf("CertHost(%q, %q, %v, %v) = %q, want %q", c.target, c.issuer, c.onService, c.domains, got, c.want)
		}
	}
}

// TestIssuers (cold test 3 C4, R15-fields): an issuer's kind, its words and
// the one a certificate is given are the server's.
func TestIssuers(t *testing.T) {
	got := IssuersOf([]string{"internal-ca", "letsencrypt", "corp"})
	if len(got) != 3 || !got[0].Internal || got[1].Internal || got[0].Hint == got[1].Hint || got[2].Hint != "an issuer your platform team allows: ask it which one fits" {
		t.Fatalf("%+v", got)
	}
	for _, c := range []struct {
		names     []string
		inCluster bool
		want      string
	}{{[]string{"corp"}, true, "corp"}, {[]string{"letsencrypt", "internal-ca"}, true, "internal-ca"}, {[]string{"letsencrypt", "internal-ca"}, false, "letsencrypt"}, {[]string{"a", "b"}, false, ""}, {nil, true, ""}} {
		if got := DefaultIssuer(c.names, c.inCluster); got != c.want {
			t.Errorf("DefaultIssuer(%v, %v) = %q", c.names, c.inCluster, got)
		}
	}
}
