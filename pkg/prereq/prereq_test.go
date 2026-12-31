package prereq

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func cfg(name, ref string, values map[string]any) contract.Configuration {
	return contract.Configuration{Name: name, Ref: ref, Values: values}
}

// svc is bookings with cfgs, owned by owner ("" none), its environments
// test and prod reading test.yaml and prod.yaml.
func svc(owner string, cfgs ...contract.Configuration) *contract.Contract {
	c := &contract.Contract{Service: contract.Service{Name: "bookings"}, Configurations: cfgs,
		Environments: []contract.Environment{{Name: "test", File: "test.yaml"}, {Name: "prod", File: "prod.yaml"}}}
	if owner != "" {
		c.Service.Owner = contract.Owner{Team: owner}
	}
	return c
}

func byCode(fs []Finding, code refusal.Code) []Finding {
	return slices.DeleteFunc(slices.Clone(fs), func(f Finding) bool { return f.Code != code })
}

// TestCertificatePrerequisites: a certificate on a block the app connects
// to is the workload change its team owns; its host, unless the cluster
// resolves it, needs a DNS record, with the in-cluster name as the fix
// Pacto makes when the issuer is internal and the version is not
// delivered yet. A certificate on a route is the gateway's DNS.
func TestCertificatePrerequisites(t *testing.T) {
	c := svc("Team Bookings",
		cfg("postgresql", "oci://reg.io/acme/postgresql:1.0.0", map[string]any{"tls": "db-cert"}),
		cfg("db-cert", "oci://reg.io/acme/certificate:1.0.0", map[string]any{"host": "db.acme.io", "issuer": "internal-ca"}),
		cfg("cluster-cert", "oci://reg.io/acme/certificate:1.0.0", map[string]any{"host": "postgresql.svc", "issuer": "internal-ca"}),
		contract.Configuration{Name: "plain", Values: map[string]any{"host": "x.acme.io", "issuer": "y"}})
	checkClientCertificate(t, c)
	checkDeliveredCertificate(t, c)
	checkCertificateTargets(t)
}

// checkClientCertificate: a certificate on a block the app connects to,
// before delivery, is the workload change its team owns and a DNS record
// with the in-cluster name as the fix Pacto makes.
func checkClientCertificate(t *testing.T, c *contract.Contract) {
	t.Helper()
	got := Of(c, nil, Input{Service: "bookings", Owner: "Team Bookings", Environments: []string{"test", "prod"}})
	w := byCode(got, refusal.WorkloadNeedsTls)
	if len(w) != 1 || w[0].ID != "WorkloadNeedsTls:db-cert::" || w[0].Who != "team bookings" || w[0].TeamKind != "team" ||
		w[0].Request != "Change the workload of bookings mounts ca.crt from the Secret of db-cert at /etc/tls/db-cert/ca.crt and reads POSTGRESQL_SSLROOTCERT and POSTGRESQL_TLS_URI: "+
			"POSTGRESQL_SSLROOTCERT=/etc/tls/db-cert/ca.crt, POSTGRESQL_TLS_URI=postgresql://app@db.acme.io:5432/postgresql?sslmode=verify-full&sslrootcert=/etc/tls/db-cert/ca.crt. "+
			"The snippet for each environment is under What the app receives on bookings uses postgresql." {
		t.Errorf("workload: %+v", w)
	}
	d := byCode(got, refusal.HostNeedsDnsRecord)
	if len(d) != 1 || d[0].Host != "db.acme.io" || d[0].Use == nil || *d[0].Use != (Use{Block: "db-cert", Host: "postgresql"}) || d[0].Who != "team platform" ||
		d[0].Request != "Please add a DNS record for db.acme.io that points at postgresql, the block of bookings in test and prod: its certificate db-cert is valid for that name, and Pacto creates no DNS record." ||
		!strings.Contains(d[0].Fix, "(deliver once it exists), or use postgresql,") {
		t.Errorf("dns: %+v", d)
	}
}

// checkDeliveredCertificate: delivered, no fix Pacto makes, the words say
// what fails now; no owner, the service's owner.
func checkDeliveredCertificate(t *testing.T, c *contract.Contract) {
	t.Helper()
	got := Of(c, nil, Input{Service: "bookings", Delivered: true})
	if d := byCode(got, refusal.HostNeedsDnsRecord); len(d) != 1 || d[0].Use != nil || d[0].Fix != "Request the DNS record from platform: TLS fails until it exists." || strings.Contains(d[0].Request, " in ") {
		t.Errorf("delivered: %+v", d)
	}
	if w := byCode(got, refusal.WorkloadNeedsTls); w[0].Who != "the owner of bookings" || w[0].TeamKind != "service" {
		t.Errorf("no owner: %+v", w)
	}
}

// checkCertificateTargets: a certificate on the service itself, and one on
// a route or a block the app does not connect to.
func checkCertificateTargets(t *testing.T) {
	t.Helper()
	c := svc("", cfg("own-cert", "r", map[string]any{"host": "bookings.acme.io", "issuer": "letsencrypt"}),
		cfg("route", "r", map[string]any{"gateway": "", "visibility": "public", "tls": "route-cert"}),
		cfg("route-cert", "r", map[string]any{"host": "r.acme.io", "issuer": "letsencrypt"}),
		cfg("model", "oci://reg.io/acme/model:1", map[string]any{"tls": "m-cert"}),
		cfg("m-cert", "r", map[string]any{"host": "m.acme.io", "issuer": "letsencrypt"}),
		cfg("cache", "oci://reg.io/acme/valkey:1", map[string]any{"tls": "c-cert"}),
		cfg("c-cert", "r", map[string]any{"host": "c.acme.io", "issuer": "letsencrypt"}),
		cfg("queue", "oci://reg.io/acme/nats:1", map[string]any{"tls": "q-cert"}),
		cfg("q-cert", "r", map[string]any{"host": "q.acme.io", "issuer": "letsencrypt"}))
	got := Of(c, nil, Input{Service: "bookings"})
	if d := byCode(got, refusal.HostNeedsDnsRecord); len(d) != 4 || d[0].Use != nil || !strings.Contains(d[0].Request, "points at bookings, the service of bookings:") {
		t.Errorf("own and other hosts: %+v", d)
	}
	w := byCode(got, refusal.WorkloadNeedsTls)
	if len(w) != 2 || !strings.Contains(w[0].Request, "CACHE_TLS_URI=rediss://c.acme.io:6379") || strings.Contains(w[1].Request, "TLS_URI") || !strings.Contains(w[1].Request, "QUEUE_SSLROOTCERT=") {
		t.Errorf("cache and queue: %+v", w)
	}
}

// TestRoutePrerequisites: an address through a shared gateway, in each
// environment with its own host: a certificate of the gateway covers it, it
// is under the gateway's base domain there, and the gateway runs there.
func TestRoutePrerequisites(t *testing.T) {
	route := cfg("http-route-edge", "oci://reg.io/acme/http-route:1", map[string]any{"gateway": "edge", "visibility": "public", "host": "bookings.test.acme.io"})
	c := svc("", route)
	fsys := fstest.MapFS{"test.yaml": {Data: []byte("{}")}, "prod.yaml": {Data: []byte("http-route-edge: {host: bookings.acme.io}")}}
	checkRouteGatewayGaps(t, c, fsys)
	checkRouteUnreadGateway(t, c, fsys)
	checkRouteNothingOpen(t, c, fsys)
}

// checkRouteGatewayGaps: a gateway whose certificates miss the test host,
// whose base domain misses the prod host, and that runs only in prod.
func checkRouteGatewayGaps(t *testing.T, c *contract.Contract, fsys fstest.MapFS) {
	t.Helper()
	gw := &Gateway{Owner: "edge-team", Delivered: []string{"test", "prod"}, Running: []string{"prod"}, Certs: []string{"*.acme.io"}, Domains: map[string]string{"test": "test.acme.io", "prod": "other.io"}}
	got := Of(c, fsys, Input{Service: "bookings", Environments: []string{"test", "prod"}, Gateways: map[string]*Gateway{"edge": gw}})
	cm := byCode(got, refusal.GatewayCertMissing)
	if len(cm) != 1 || cm[0].ID != "GatewayCertMissing:http-route-edge:test:bookings.test.acme.io" || cm[0].Who != "team edge" || cm[0].Fix != "Ask team edge for a certificate that covers bookings.test.acme.io." {
		t.Errorf("cert: %+v", cm)
	}
	dns := byCode(got, refusal.HostNeedsDnsRecord)
	if len(dns) != 1 || dns[0].ID != "HostNeedsDnsRecord:http-route-edge:prod:bookings.acme.io" || dns[0].Fix != "Request the DNS record from platform, or use an address under other.io." {
		t.Errorf("dns: %+v", dns)
	}
	nr := byCode(got, refusal.GatewayNotRunning)
	if len(nr) != 1 || !slices.Equal(nr[0].Envs, []string{"test"}) || nr[0].Request != "Please start edge in test: bookings' address https://bookings.test.acme.io/ answers there only once edge runs there." ||
		!strings.HasSuffix(nr[0].Text, "edge is delivered to test, but no target reports it running there yet.") {
		t.Errorf("not running: %+v", nr)
	}
}

// checkRouteUnreadGateway: unread owner and runs, no certificate at all,
// delivered only: deliver it.
func checkRouteUnreadGateway(t *testing.T, c *contract.Contract, fsys fstest.MapFS) {
	t.Helper()
	gw := &Gateway{Delivered: []string{"prod"}, Certs: []string{}}
	got := Of(c, fsys, Input{Service: "bookings", Environments: []string{"test", "prod"}, Gateways: map[string]*Gateway{"edge": gw}})
	if cm := byCode(got, refusal.GatewayCertMissing); len(cm) != 2 || cm[0].Who != "the owner of edge" || !strings.Contains(cm[0].Text, "edge has no certificate") || !strings.HasSuffix(cm[0].Request, "which has no certificate.") {
		t.Errorf("no certificate: %+v", cm)
	}
	if nr := byCode(got, refusal.GatewayNotRunning); len(nr) != 1 || !strings.HasPrefix(nr[0].Request, "Please deliver edge in test:") || !strings.HasSuffix(nr[0].Text, "edge does not run in test yet.") {
		t.Errorf("deliver: %+v", nr)
	}
}

// checkRouteNothingOpen: running everywhere, nothing read, a gateway not
// read, no environment, a wildcard host.
func checkRouteNothingOpen(t *testing.T, c *contract.Contract, fsys fstest.MapFS) {
	t.Helper()
	// running everywhere, nothing read, a gateway not read, no environment, a wildcard host
	for name, in := range map[string]Input{
		"runs everywhere": {Service: "bookings", Environments: []string{"prod"}, Gateways: map[string]*Gateway{"edge": {Running: []string{"prod"}}}},
		"nothing read":    {Service: "bookings", Environments: []string{"prod"}, Gateways: map[string]*Gateway{"edge": {}}},
		"gateway unread":  {Service: "bookings", Environments: []string{"prod"}},
	} {
		if got := Of(c, fsys, in); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	got := Of(c, nil, Input{Service: "bookings", Gateways: map[string]*Gateway{"edge": {Certs: []string{"other.io"}, Domains: map[string]string{}, Running: []string{}}}})
	if len(got) != 1 || got[0].ID != "GatewayCertMissing:http-route-edge::bookings.test.acme.io" || strings.Contains(got[0].Text, " in ") {
		t.Errorf("no environment: %+v", got)
	}
	wild := svc("", cfg("r", "x", map[string]any{"gateway": "edge", "host": "*.acme.io"}), cfg("s", "x", map[string]any{"gateway": "edge"}))
	got = Of(wild, nil, Input{Service: "bookings", Environments: []string{"prod"}, Gateways: map[string]*Gateway{"edge": {Running: []string{}, Certs: []string{}}}})
	if len(got) != 2 || got[0].Text != "bookings' address answers in prod only once edge runs there: edge does not run in prod yet." {
		t.Errorf("no host: %+v", got)
	}
}

// TestGatewayOf: a gateway's certificates are the hosts its certificate
// configurations name, and its base domain in an environment the first
// wildcard host it serves there, at any depth.
func TestGatewayOf(t *testing.T) {
	c := &contract.Contract{Service: contract.Service{Name: "edge", Owner: contract.Owner{Team: "edge"}},
		Environments: []contract.Environment{{Name: "prod", File: "prod.yaml"}},
		Configurations: []contract.Configuration{
			cfg("gateway", "g", map[string]any{"listeners": []any{map[string]any{"port": 443, "hostname": "*.test.acme.io"}}}),
			cfg("edge-tls", "c", map[string]any{"host": "*.acme.io", "issuer": "letsencrypt"}),
			cfg("other", "c", map[string]any{"host": "x.acme.io"}),
		}}
	fsys := fstest.MapFS{"prod.yaml": {Data: []byte("gateway: {listeners: [{hostname: \"*.acme.io\"}]}")}}
	g := GatewayOf(c, fsys, []string{"test", "prod", "dev"})
	if g.Owner != "edge" || !slices.Equal(g.Certs, []string{"*.acme.io"}) || g.Domains["test"] != "test.acme.io" || g.Domains["prod"] != "acme.io" || g.Domains["dev"] != "test.acme.io" {
		t.Errorf("%+v", g)
	}
	// files that do not read leave each environment its own values
	if got := CertificatesOf(c); !slices.Equal(got, []string{"edge-tls"}) {
		t.Errorf("certificates: %v", got)
	}
	if g := GatewayOf(c, fstest.MapFS{}, []string{"prod"}); g.Domains["prod"] != "test.acme.io" {
		t.Errorf("unread: %+v", g)
	}
	if wildcard(map[string]any{"a": []any{"x"}, "host": "plain"}) != "" {
		t.Error("no wildcard")
	}
}

// TestParts: Covers, the ref's offering, the values' strings, the backup
// rule and the words.
func TestParts(t *testing.T) {
	checkCovers(t)
	if OfferingOfRef("oci://reg.io/acme/postgresql:1.0.0@sha256:x") != "postgresql" || OfferingOfRef("pg") != "pg" {
		t.Error("OfferingOfRef")
	}
	if got := ValueStrings(map[string]any{"b": []any{"x", 1}, "a": "y"}); !slices.Equal(got, []string{"y", "x"}) {
		t.Errorf("ValueStrings: %v", got)
	}
	restores := map[string]any{"x-pacto-restore": []any{"snapshot"}}
	if !KeepsNoBackup(restores, "relational", []string{"other"}) || KeepsNoBackup(restores, BackupFamily, nil) || KeepsNoBackup(restores, "", []string{ObjectFamily}) ||
		KeepsNoBackup(restores, "", []string{BackupFamily}) || KeepsNoBackup(map[string]any{}, "", nil) {
		t.Error("KeepsNoBackup")
	}
	if AndList([]string{"a"}) != "a" || AndList([]string{"a", "b", "c"}) != "a, b and c" || Possessive("orders") != "orders'" || Possessive("pay") != "pay's" {
		t.Error("words")
	}
	if v := ValuesIn(svc(""), nil)("missing", "prod"); len(v) != 0 {
		t.Errorf("ValuesIn: %v", v)
	}
}

// checkCovers: a certificate covers its own host, any case, and a wildcard
// one label under it.
func checkCovers(t *testing.T) {
	t.Helper()
	for _, x := range []struct {
		cert, host string
		want       bool
	}{{"a.io", "A.io", true}, {"*.acme.io", "x.acme.io", true}, {"*.acme.io", "x.y.acme.io", false}, {"*.acme.io", "acme.io", false}, {"", "x", false}, {"x.io", "y.io", false}} {
		if Covers(x.cert, x.host) != x.want {
			t.Errorf("Covers(%q, %q)", x.cert, x.host)
		}
	}
}

// TestTLSAndExamples (R15-fields): the TLS record and the example values What
// the app receives draws are served from here, the record the same one the
// WorkloadNeedsTls finding names.
func TestTLSAndExamples(t *testing.T) {
	x := TLSOf("pg-cert", "pg.acme.io", "orders-db", "postgresql")
	if x.Mount != "/etc/tls/pg-cert/ca.crt" || x.Prefix != "ORDERS_DB_" || len(x.Variables) != 2 || x.Variables[0] != (EnvVar{"ORDERS_DB_SSLROOTCERT", x.Mount}) ||
		x.Variables[1].Value != "postgresql://app@pg.acme.io:5432/orders_db?sslmode=verify-full&sslrootcert=/etc/tls/pg-cert/ca.crt" {
		t.Errorf("relational: %+v", x)
	}
	if x := TLSOf("c", "c.io", "cache", "valkey"); x.Variables[1] != (EnvVar{"CACHE_TLS_URI", "rediss://c.io:6379"}) {
		t.Errorf("keyValue: %+v", x)
	}
	if x := TLSOf("m", "m.io", "-model-", "model"); x.Prefix != "MODEL_" || len(x.Variables) != 1 {
		t.Errorf("other: %+v", x)
	}
	for _, c := range [][4]string{
		{"host", "postgresql", "orders-db", "orders-db"}, {"PORT", "postgresql", "x", "5432"}, {"dbname", "postgresql", "orders-db", "orders_db"},
		{"username", "redis", "x", "app"}, {"api_token", "redis", "x", "<generated, hidden>"}, {"uri", "postgresql", "db", "postgresql://app:<password>@db:5432/db"},
		{"url", "redis", "c", "redis://app:<password>@c:6379"}, {"dsn", "model", "m", "model://app:<password>@m"}, {"region", "redis", "c", ""},
	} {
		if got := Example(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("Example(%q, %q, %q) = %q", c[0], c[1], c[2], got)
		}
	}
}

// TestRoutesOf (cold test 16 C1 and 17 B2, R15-fields): each route's
// address per environment, whether it answers there and its one combined
// status are the server's.
func TestRoutesOf(t *testing.T) {
	c := svc("", cfg("http-route-edge", "oci://reg.io/acme/http-route:1", map[string]any{"gateway": "edge", "host": "bookings.test.acme.io"}),
		cfg("wild", "x", map[string]any{"gateway": "edge", "host": "*.acme.io"}), cfg("db", "oci://reg.io/acme/postgresql:1", nil))
	fsys := fstest.MapFS{"test.yaml": {Data: []byte("{}")}, "prod.yaml": {Data: []byte("http-route-edge: {host: bookings.acme.io}")}}
	in := Input{Service: "bookings", Environments: []string{"test", "prod"}, Gateways: map[string]*Gateway{"edge": {Running: []string{"prod"}, Certs: []string{"*.acme.io"}}}}
	rs := RoutesOf(c, fsys, in, Of(c, fsys, in))
	if len(rs) != 2 || rs[0].Block != "http-route-edge" || rs[0].Gateway != "edge" || rs[0].Said != "route configured, no certificate of edge covers bookings.test.acme.io, edge not running in test yet, address does not answer" {
		t.Fatalf("routes: %+v", rs)
	}
	checkRouteAddresses(t, rs)
}

// checkRouteAddresses: the test address waits on the certificate and the
// gateway, the prod one answers, and a wildcard route has no host.
func checkRouteAddresses(t *testing.T, rs []Route) {
	t.Helper()
	test, prod := rs[0].Addresses[0], rs[0].Addresses[1]
	if test.Host != "bookings.test.acme.io" || test.Answers || len(test.WaitsOn) != 2 || test.Said != "does not answer yet: no certificate of edge covers bookings.test.acme.io, edge not running in test yet" {
		t.Errorf("test: %+v", test)
	}
	if prod.Env != "prod" || prod.Host != "bookings.acme.io" || !prod.Answers || prod.WaitsOn != nil || prod.Said != "" {
		t.Errorf("prod: %+v", prod)
	}
	if rs[1].Addresses[0].Host != "" || rs[1].Said == "" {
		t.Errorf("wildcard: %+v", rs[1])
	}
}

// TestAddressesOf: each environment's address by the host rule, and the one
// address of a host set once.
func TestAddressesOf(t *testing.T) {
	per, once := AddressesOf("pay", []string{"dev", "test", "prod"}, map[string]string{"test": "test.apps.io", "prod": "apps.io"})
	if !slices.Equal(per, []Address{{"dev", ""}, {"test", "pay.test.apps.io"}, {"prod", "pay.prod.apps.io"}}) || once != "pay.test.apps.io" {
		t.Errorf("%v %q", per, once)
	}
	if per, once := AddressesOf("pay", nil, nil); len(per) != 0 || per == nil || once != "" {
		t.Errorf("none: %v %q", per, once)
	}
}

// TestGatewayServes: a host a gateway serves is a route's own or a
// certificate's on a route; a certificate on a block the app connects to (a
// database), or on none, names a host no gateway serves.
func TestGatewayServes(t *testing.T) {
	ct := &contract.Contract{Configurations: []contract.Configuration{
		cfg("web", "oci://r/acme/route:1.0.0", map[string]any{"gateway": "edge", "host": "shop.example", "certificate": "web-tls"}),
		cfg("web-tls", "oci://r/acme/certificate:1.0.0", map[string]any{"host": "shop.example", "issuer": "le"}),
		cfg("db", "oci://r/acme/postgresql:1.0.0", map[string]any{"certificate": "db-tls"}),
		cfg("db-tls", "oci://r/acme/certificate:1.0.0", map[string]any{"host": "db.internal", "issuer": "le"}),
		cfg("lone-tls", "oci://r/acme/certificate:1.0.0", map[string]any{"host": "x.internal", "issuer": "le"}),
		cfg("bare", "oci://r/acme/certificate:1.0.0", map[string]any{"issuer": "le"}),
	}}
	for name, want := range map[string]bool{"web": true, "web-tls": true, "db-tls": false, "lone-tls": false, "bare": true, "nope": true} {
		if got := GatewayServes(ct, name); got != want {
			t.Errorf("%s: GatewayServes = %v, want %v", name, got, want)
		}
	}
}
