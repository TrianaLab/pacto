package catalog

import (
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestDNSRecordClosedAndTiered: the dns-record offering closes its name
// against the installation's allowed domains, its record type is an enum,
// and the type and gateway are contract while the name (an environment may
// set its own) and the target are tunable.
func TestDNSRecordClosedAndTiered(t *testing.T) {
	doc := offeringSchema(t, offering(t, "dns-record"))
	props := doc["properties"].(map[string]any)
	if l, ok := schemax.Allowed(props["name"].(map[string]any)); !ok || l != schemax.AllowedDomains {
		t.Errorf("name is closed against %q", l)
	}
	if got := props["type"].(map[string]any)["enum"]; !slices.Equal(got.([]any), []any{"A", "AAAA", "CNAME", "TXT"}) {
		t.Errorf("type enum %v", got)
	}
	for field, tier := range map[string]string{"name": schemax.TierTunable, "type": schemax.TierContract, "gateway": schemax.TierContract, "target": schemax.TierTunable} {
		if got, declared := schemax.TierAt(doc, []string{field}); !declared || got != tier {
			t.Errorf("%s is %s (declared %v), want %s", field, got, declared, tier)
		}
	}
	if open := schemax.OpenPaths(doc); len(open) > 0 {
		t.Errorf("open at %v", open)
	}
}

func dnsRecordXR(name string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: DNSRecord\nmetadata: {name: invoices-dns-staging, namespace: team-a}\n" +
		"spec: {name: '" + name + "', type: CNAME, target: lb.example.net, crossplane: {compositionRef: {name: external-dns}}}"
}

// dnsEndpointAPI is external-dns's DNSEndpoint CRD, served.
const dnsEndpointAPI = "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata: {name: dnsendpoints.externaldns.k8s.io}"

// TestDNSRecordHostNotAllowed: a name outside the allowed domains is
// HostNotAllowed from the Go checker, and the composition judges every
// domains case of the A-12 table as the checker does: a refusal composes
// nothing, a pass composes the DNSEndpoint.
func TestDNSRecordHostNotAllowed(t *testing.T) {
	t.Parallel()
	doc := offeringSchema(t, offering(t, "dns-record"))
	acme := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}
	values := func(name string) map[string]any {
		return map[string]any{"name": name, "type": "CNAME", "target": "lb.example.net"}
	}
	if f := validation.BlockFindings(doc, values("shop.example.com"), nil, nil, acme); len(f) != 1 || string(f[0].Code) != string(refusal.HostNotAllowed) {
		t.Errorf("outside the domains: %v", f)
	}
	if f := validation.BlockFindings(doc, values("shop.apps.acme.io"), nil, nil, acme); len(f) != 0 {
		t.Errorf("inside the domains: %v", f)
	}

	data, err := os.ReadFile("../../pkg/validation/testdata/allowed-lists.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var table struct{ Cases []allowedCase }
	if err := contract.DecodeYAML(data, &table); err != nil {
		t.Fatal(err)
	}
	for _, c := range table.Cases {
		if c.List != schemax.AllowedDomains {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			required := []string{dnsEndpointAPI}
			if c.Allowed != nil {
				required = append(required, lists(*c.Allowed, []string{"e2e-ca"}, []string{"corp"}))
			}
			r := render(t, renderCase{pkg: "dns-record", composition: "external-dns", xr: dnsRecordXR(c.Value), required: required})
			if c.Want != "pass" {
				if len(r.composed) > 0 || r.condition("Composed")["status"] != "False" {
					t.Fatalf("%s composed %v", c.Want, r.composed)
				}
				return
			}
			ep := r.composed["DNSEndpoint"]
			if ep == nil {
				t.Fatalf("a pass composed no DNSEndpoint: %v", r.xr["status"])
			}
			e := ep["spec"].(map[string]any)["endpoints"].([]any)[0].(map[string]any)
			if e["recordType"] != "CNAME" || !slices.Equal(e["targets"].([]any), []any{"lb.example.net"}) {
				t.Errorf("endpoint %v", e)
			}
		})
	}
}

// TestDNSRecordWithoutExternalDNSNotReady: with no DNSEndpoint API served
// the reference composition composes nothing and says so.
func TestDNSRecordWithoutExternalDNSNotReady(t *testing.T) {
	t.Parallel()
	r := render(t, renderCase{pkg: "dns-record", composition: "external-dns", xr: dnsRecordXR("shop.apps.acme.io"), required: []string{acmeLists}})
	r.refused(t, "DNSEndpointNotServed")
}

// TestDNSRecordWithGatewayAndTargetIsRefused: a record names a gateway to
// point at, or a target, never both; either alone passes.
func TestDNSRecordWithGatewayAndTargetIsRefused(t *testing.T) {
	doc := offeringSchema(t, offering(t, "dns-record"))
	lists := &validation.AllowedLists{Domains: []string{"obs.example.io"}}
	codes := func(values map[string]any) []refusal.Code {
		var out []refusal.Code
		for _, f := range validation.BlockFindings(doc, values, nil, nil, lists) {
			out = append(out, refusal.Code(f.Code))
		}
		return out
	}
	both := map[string]any{"name": "grafana.obs.example.io", "type": "A", "gateway": "edge-gw", "target": "10.0.0.5"}
	if got := codes(both); !slices.Equal(got, []refusal.Code{refusal.ParameterOutOfRange}) {
		t.Errorf("both: %v", got)
	}
	delete(both, "target")
	if got := codes(both); got != nil {
		t.Errorf("gateway alone: %v", got)
	}
	if got := codes(map[string]any{"name": "grafana.obs.example.io", "type": "A", "target": "10.0.0.5"}); got != nil {
		t.Errorf("target alone: %v", got)
	}
}
