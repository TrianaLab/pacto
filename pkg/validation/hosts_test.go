package validation

import (
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// hostSchemas are the schemas of a stack whose head ui names a route and a
// DNS record, and whose route names its certificate.
var hostSchemas = map[string]map[string]any{
	"lgtm": {"properties": map[string]any{"ui": map[string]any{"properties": map[string]any{
		"route":    map[string]any{"x-pacto-dependency": "http-route"},
		"hostname": map[string]any{"x-pacto-dependency": "dns-record"},
		"tls":      map[string]any{"x-pacto-dependency": "certificate"}}}}},
	"ui-route": {"properties": map[string]any{"gateway": map[string]any{"x-pacto-service": "gateway"}, "tls": map[string]any{"properties": map[string]any{"certificate": map[string]any{"x-pacto-dependency": "certificate"}}}}},
}

// hostStack is that stack with the hosts given and environment prod.
func hostStack(route, cert, dns string) *contract.Contract {
	return &contract.Contract{Environments: []contract.Environment{{Name: "prod", File: "prod.yaml"}}, Configurations: []contract.Configuration{
		{Name: "lgtm", Values: map[string]any{"ui": map[string]any{"route": "ui-route", "hostname": "ui-dns", "tls": "ui-cert"}}},
		{Name: "ui-route", Values: map[string]any{"host": route, "tls": map[string]any{"certificate": "ui-cert"}}},
		{Name: "ui-cert", Values: map[string]any{"host": cert}},
		{Name: "ui-dns", Values: map[string]any{"name": dns}},
		{Name: "unread"},
	}}
}

func hostRefusals(c *contract.Contract, prod map[string]any) []refusal.Refusal {
	return HostRefusals(c, func(name string) map[string]any { return hostSchemas[name] }, func(contract.Environment) map[string]any { return prod })
}

func TestHostsDisagreeRefusesDifferentHosts(t *testing.T) {
	got := hostRefusals(hostStack("grafana.obs.example.io", "graf.obs.example.io", "grafana.obs.example.io."), nil)
	want := []refusal.Refusal{*refusal.New(refusal.HostsDisagree, "configurations.ui-cert.values.host", "route ui-route serves grafana.obs.example.io, and ui-cert sets host graf.obs.example.io")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	got = hostRefusals(hostStack("grafana.obs.example.io", "GRAFANA.obs.example.io", "other.obs.example.io"), nil)
	if len(got) != 1 || got[0].Path != "configurations.ui-dns.values.name" || !strings.Contains(got[0].Message, "ui-dns sets name other.obs.example.io") {
		t.Fatalf("dns: %+v", got)
	}
}

func TestHostsAgreeAfterEnvironmentOverride(t *testing.T) {
	c := hostStack("grafana.obs.example.io", "grafana.obs.example.io", "grafana.obs.example.io")
	prod := map[string]any{"ui-route": map[string]any{"host": "grafana.prod.example.io"}, "ui-cert": map[string]any{"host": "grafana.prod.example.io"}, "ui-dns": map[string]any{"name": "grafana.prod.example.io"}}
	if got := hostRefusals(c, prod); got != nil {
		t.Fatalf("got %+v", got)
	}
	delete(prod, "ui-dns")
	if got := hostRefusals(c, prod); len(got) != 1 || got[0].Message != "Route ui-route serves grafana.prod.example.io in environment prod, and ui-dns sets name grafana.obs.example.io." {
		t.Fatalf("got %+v", got)
	}
	// A disagreement in the configurations' own values is reported once.
	if got := hostRefusals(hostStack("a.example.io", "b.example.io", "a.example.io"), nil); len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}
