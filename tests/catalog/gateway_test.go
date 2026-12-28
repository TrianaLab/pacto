package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const (
	httpRoutePkg = "adapters/http-route/gateway-api/crossplane"
	grpcRoutePkg = "adapters/grpc-route/gateway-api/crossplane"
	gatewayPkg   = "adapters/gateway/gateway-api/crossplane"
)

// adapterRouteXR is a route XR of kind on the adapter Composition comp,
// for service invoices in staging, with extra spec fields.
func adapterRouteXR(kind, comp, extra string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: " + kind + "\nmetadata: {name: invoices-route-staging, namespace: team-a, labels: {pacto.trianalab.io/service: invoices, pacto.trianalab.io/environment: staging}}\n" +
		"spec: {host: invoices.apps.acme.io, visibility: public, port: 9090" + extra + ", crossplane: {compositionRef: {name: " + comp + "}}}"
}

// sharedGatewayXR is the Gateway resource of gateway service edge-gw in
// staging, in namespace edge, with a certificate.
const sharedGatewayXR = "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Gateway\nmetadata: {name: edge-gw-gateway-staging, namespace: edge, labels: {pacto.trianalab.io/service: edge-gw, pacto.trianalab.io/environment: staging}}\n" +
	"spec: {listeners: [{protocol: https, port: 443, hostname: '*.apps.acme.io'}], tls: {certificate: edge-tls}}"

// TestGatewayInterfaceServesGatewayToAny: the gateway interface 1.1.0
// writes as data that it serves gateway to any service.
func TestGatewayInterfaceServesGatewayToAny(t *testing.T) {
	for _, e := range entries(source(t), catalogpack.KindInterface) {
		if e.Name != "gateway" {
			continue
		}
		f, err := os.Open(filepath.Join(tree, e.Path, "pacto.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close() //nolint:errcheck // read-only
		c, err := contract.Parse(f)
		if err != nil {
			t.Fatal(err)
		}
		want := []contract.InterfaceServe{{Name: "gateway", Protocol: "http", Port: 443, Allow: contract.ServeAllowAny}}
		if e.Version != "1.1.0" || c.Service.Version != "1.1.0" || !reflect.DeepEqual(c.Interface.Serves, want) {
			t.Fatalf("gateway %s (%s): serves %+v", e.Version, c.Service.Version, c.Interface.Serves)
		}
		return
	}
	t.Fatal("no gateway interface")
}

// TestRouteRuleTakesTheGatewayCertificate: a public route that names a
// gateway passes the route's own rule, since it takes the gateway's
// certificate (the kernel checks the gateway has one); one that names
// neither a certificate nor a gateway is PublicRouteWithoutTLS, on
// http-route and grpc-route alike.
func TestRouteRuleTakesTheGatewayCertificate(t *testing.T) {
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}
	for _, name := range []string{"http-route", "grpc-route"} {
		doc := offeringSchema(t, offering(t, name))
		codes := func(values map[string]any) []refusal.Code {
			var out []refusal.Code
			for _, f := range validation.BlockFindings(doc, values, nil, nil, lists) {
				out = append(out, refusal.Code(f.Code))
			}
			return out
		}
		if got := codes(map[string]any{"host": "a.apps.acme.io", "visibility": "public", "gateway": "edge-gw", "interface": "api"}); got != nil {
			t.Errorf("%s: a public route through a gateway: %v", name, got)
		}
		if got := codes(map[string]any{"host": "a.apps.acme.io", "visibility": "public"}); !slices.Equal(got, []refusal.Code{refusal.PublicRouteWithoutTLS}) {
			t.Errorf("%s: a public route with neither: %v", name, got)
		}
	}
}

// TestGatewayRuleRefusesPublicWithoutTLS: a public gateway with no
// certificate is PublicGatewayWithoutTLS; an internal one or a public one
// with a certificate passes.
func TestGatewayRuleRefusesPublicWithoutTLS(t *testing.T) {
	doc := offeringSchema(t, offering(t, "gateway"))
	listeners := []any{map[string]any{"protocol": "http", "port": 80, "hostname": "edge.apps.acme.io"}}
	codes := func(values map[string]any) []refusal.Code {
		var out []refusal.Code
		for _, f := range validation.BlockFindings(doc, values, nil, nil, nil) {
			if refusal.Code(f.Code) != refusal.DependencyOfferingUnchecked { // no sibling configuration resolves here
				out = append(out, refusal.Code(f.Code))
			}
		}
		return out
	}
	if got := codes(map[string]any{"class": "public", "listeners": listeners}); !slices.Equal(got, []refusal.Code{refusal.PublicGatewayWithoutTLS}) {
		t.Errorf("a public gateway with no tls: %v", got)
	}
	if got := codes(map[string]any{"class": "internal", "listeners": listeners}); got != nil {
		t.Errorf("an internal gateway: %v", got)
	}
	if got := codes(map[string]any{"class": "public", "listeners": listeners, "tls": map[string]any{"certificate": "edge-tls"}}); got != nil {
		t.Errorf("a public gateway with tls: %v", got)
	}
}

// TestRouteCompositionKeepsItsOwnGateway: with gateway unset the
// http-route and grpc-route adapters compose a Gateway of their own and a
// route whose parentRef is that Gateway, as before shared gateways.
func TestRouteCompositionKeepsItsOwnGateway(t *testing.T) {
	t.Parallel()
	for kind, c := range map[string]struct{ pkg, comp, route string }{
		"Route":     {httpRoutePkg, "http-route-gateway-api", "HTTPRoute"},
		"GRPCRoute": {grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: adapterRouteXR(kind, c.comp, ", tls: {certificate: invoices-tls}"), required: []string{acmeLists}})
		gw, route := r.composed["Gateway"], r.composed[c.route]
		if gw == nil || route == nil || gw["spec"].(map[string]any)["gatewayClassName"] != "pacto" {
			t.Fatalf("%s composed %v", kind, r.composed)
		}
		if refs := route["spec"].(map[string]any)["parentRefs"].([]any); len(refs) != 1 || refs[0].(map[string]any)["name"] != "invoices-route-staging" || refs[0].(map[string]any)["namespace"] != nil {
			t.Errorf("%s parentRefs %v", kind, refs)
		}
	}
}

// TestRouteCompositionAttachesToTheSharedGateway: with gateway set the
// adapters compose only the route, whose parentRef is the shared Gateway
// of the gateway service in the same environment, in its namespace, and
// whose URL is HTTPS because that gateway has a certificate; with no such
// Gateway resource they compose nothing and say why.
func TestRouteCompositionAttachesToTheSharedGateway(t *testing.T) {
	t.Parallel()
	for kind, c := range map[string]struct{ pkg, comp, route string }{
		"Route":     {httpRoutePkg, "http-route-gateway-api", "HTTPRoute"},
		"GRPCRoute": {grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		xr := adapterRouteXR(kind, c.comp, ", gateway: edge-gw, interface: api")
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists, sharedGatewayXR}})
		route := r.composed[c.route]
		if r.composed["Gateway"] != nil || route == nil {
			t.Fatalf("%s composed %v", kind, r.composed)
		}
		refs := route["spec"].(map[string]any)["parentRefs"].([]any)
		if ref := refs[0].(map[string]any); len(refs) != 1 || ref["name"] != "edge-gw-gateway-staging" || ref["namespace"] != "edge" {
			t.Errorf("%s parentRefs %v", kind, refs)
		}
		if url, _ := r.xr["status"].(map[string]any)["url"].(string); !strings.HasPrefix(url, "https://") {
			t.Errorf("%s url %s", kind, url)
		}
		render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists}}).refused(t, "GatewayMissing")
	}
}

// claimingRoute is a route of kind Pacto wrote for billing in production,
// in namespace team-b, created at created, with spec.
func claimingRoute(kind, created, spec string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: " + kind + "\nmetadata: {name: billing-route-production, namespace: team-b, creationTimestamp: '" + created + "', " +
		"labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/service: billing, pacto.trianalab.io/environment: production}}\nspec: {" + spec + "}"
}

// TestRouteCompositionRefusesAClaimedHost: every Gateway of a class shares
// one proxy, so a route of its own Gateway whose host, visibility and
// listener a route of its kind created before it already serves composes
// nothing and reads Ready False with reason HostClaimed, naming that route,
// on the legacy and the adapter http-route Composition and the grpc-route
// one alike; so does a route that serves the host through a shared gateway,
// whose traffic the listener would capture. A route created after it, one
// with another listener (no tls) or one Pacto did not write leaves it
// composing its own Gateway.
func TestRouteCompositionRefusesAClaimedHost(t *testing.T) {
	t.Parallel()
	const same = "host: Invoices.apps.acme.io., visibility: public, tls: {certificate: billing-tls}"
	for _, c := range []struct{ pkg, comp, kind, route string }{
		{"http-route", "gateway", "Route", "HTTPRoute"},
		{httpRoutePkg, "http-route-gateway-api", "Route", "HTTPRoute"},
		{grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute", "GRPCRoute"},
	} {
		claiming := func(created, spec string) string { return claimingRoute(c.kind, created, spec) }
		xr := strings.Replace(adapterRouteXR(c.kind, c.comp, ", tls: {certificate: invoices-tls}"), "namespace: team-a,", "namespace: team-a, creationTimestamp: '2026-06-01T00:00:00Z',", 1)
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists, claiming("2026-01-01T00:00:00Z", same)}})
		r.refused(t, "HostClaimed")
		if cond := r.condition("Composed"); cond == nil || !strings.Contains(cond["message"].(string), c.kind+" team-b/billing-route-production") {
			t.Errorf("%s: the reason does not name the %s that holds the host: %v", c.comp, c.kind, cond)
		}
		render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists, claiming("2026-01-01T00:00:00Z", "host: invoices.apps.acme.io, visibility: public, gateway: edge-gw")}}).refused(t, "HostClaimed")
		unlabelled := strings.Replace(claiming("2026-01-01T00:00:00Z", same), "app.kubernetes.io/managed-by: pacto, ", "", 1)
		for name, other := range map[string]string{
			"created later":    claiming("2026-12-01T00:00:00Z", same),
			"another listener": claiming("2026-01-01T00:00:00Z", "host: invoices.apps.acme.io, visibility: public"),
			"another class":    claiming("2026-01-01T00:00:00Z", "host: invoices.apps.acme.io, visibility: internal, tls: {certificate: billing-tls}"),
			"not Pacto's":      unlabelled,
		} {
			r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists, other}})
			if r.composed["Gateway"] == nil || r.composed[c.route] == nil {
				t.Errorf("%s, a %s %s: composed %v, %v", c.comp, c.kind, name, r.composed, r.condition("Composed"))
			}
		}
	}
}

// gatewayXR is a Gateway resource of edge-gw on the gatewayApi Composition
// comp, with extra spec fields.
func gatewayXR(comp, extra string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Gateway\nmetadata: {name: edge-gw-gateway-staging, namespace: edge, labels: {pacto.trianalab.io/service: edge-gw, pacto.trianalab.io/environment: staging}}\n" +
		"spec: {listeners: [{protocol: https, port: 443, hostname: '*.apps.acme.io'}, {protocol: http, port: 80, hostname: edge.apps.acme.io}], tls: {certificate: edge-tls}" + extra +
		", crossplane: {compositionRef: {name: " + comp + "}}}"
}

// programmedGateway is the observed Gateway, Programmed at address.
const programmedGateway = "apiVersion: gateway.networking.k8s.io/v1\nkind: Gateway\nmetadata: {name: edge-gw-gateway-staging, namespace: edge, annotations: {crossplane.io/composition-resource-name: gateway}}\n" +
	"status: {addresses: [{type: Hostname, value: lb.example.net}], conditions: [{type: Programmed, status: 'True', reason: Programmed}]}"

// composedRecord is the DNSRecord edge-dns with no target, composed.
const composedRecord = "apiVersion: catalog.pacto.trianalab.io/v1\nkind: DNSRecord\nmetadata: {name: edge-dns, namespace: edge}\n" +
	"spec: {name: edge.apps.acme.io, type: CNAME, target: ''}\nstatus: {conditions: [{type: Composed, status: 'True', reason: Composed}]}"

// TestGatewayCompositionComposesOneSharedGateway: each class composes one
// Gateway on its GatewayClass with a listener per entry, accepting routes
// from every namespace, the HTTPS ones serving the certificate; with
// dns.record, once the Gateway reports an address, a DNSEndpoint pointing
// the record's name at it; a record not composed holds the gateway, and a
// listener host outside the allowed domains composes nothing.
func TestGatewayCompositionComposesOneSharedGateway(t *testing.T) {
	t.Parallel()
	for class, gatewayClass := range map[string]string{"public": "pacto", "internal": "pacto-internal"} {
		comp := "gateway-gateway-api-" + class
		r := render(t, renderCase{pkg: gatewayPkg, composition: comp, xr: gatewayXR(comp, ""), required: []string{acmeLists}})
		spec := r.composed["Gateway"]["spec"].(map[string]any)
		listeners := spec["listeners"].([]any)
		https := listeners[0].(map[string]any)
		if spec["gatewayClassName"] != gatewayClass || len(listeners) != 2 || https["name"] != "https-443" ||
			https["tls"].(map[string]any)["certificateRefs"].([]any)[0].(map[string]any)["name"] != "edge-tls-tls" ||
			https["allowedRoutes"].(map[string]any)["namespaces"].(map[string]any)["from"] != "All" {
			t.Errorf("%s: Gateway %v", class, spec)
		}
		// Programmed with no dns: the gateway reports its address and composes no endpoint.
		r = render(t, renderCase{pkg: gatewayPkg, composition: comp, xr: gatewayXR(comp, ""), required: []string{acmeLists}, observed: programmedGateway})
		if r.composed["DNSEndpoint"] != nil || r.xr["status"].(map[string]any)["address"] != "lb.example.net" {
			t.Fatalf("%s: no dns: composed %v, status %v", class, r.composed, r.xr["status"])
		}
		r = render(t, renderCase{pkg: gatewayPkg, composition: comp, xr: gatewayXR(comp, ", dns: {record: edge-dns}"), required: []string{acmeLists, composedRecord}, observed: programmedGateway})
		ep := r.composed["DNSEndpoint"]
		if ep == nil || r.xr["status"].(map[string]any)["address"] != "lb.example.net" {
			t.Fatalf("%s: composed %v, status %v", class, r.composed, r.xr["status"])
		}
		e := ep["spec"].(map[string]any)["endpoints"].([]any)[0].(map[string]any)
		if e["dnsName"] != "edge.apps.acme.io" || e["recordType"] != "CNAME" || !slices.Equal(e["targets"].([]any), []any{"lb.example.net"}) {
			t.Errorf("%s: endpoint %v", class, e)
		}
		r = render(t, renderCase{pkg: gatewayPkg, composition: comp, xr: gatewayXR(comp, ", dns: {record: edge-dns}"), required: []string{acmeLists}, observed: programmedGateway})
		if c := r.condition("Composed"); r.composed["DNSEndpoint"] != nil || c == nil || c["reason"] != "DNSRecordMissing" {
			t.Errorf("%s: a record not composed: %v %v", class, r.composed, c)
		}
		outside := lists([]string{"example.com"}, nil, nil)
		render(t, renderCase{pkg: gatewayPkg, composition: comp, xr: gatewayXR(comp, ""), required: []string{outside}}).refused(t, "HostNotAllowed")
	}
}

// TestDNSRecordWithoutTargetComposesNoEndpoint: a record with an empty
// target composes no DNSEndpoint and reads Composed True, for the gateway
// that names it to point at its address.
func TestDNSRecordWithoutTargetComposesNoEndpoint(t *testing.T) {
	t.Parallel()
	xr := "apiVersion: catalog.pacto.trianalab.io/v1\nkind: DNSRecord\nmetadata: {name: edge-dns, namespace: edge}\n" +
		"spec: {name: edge.apps.acme.io, type: CNAME, target: '', crossplane: {compositionRef: {name: dns-record-external-dns}}}"
	r := render(t, renderCase{pkg: "adapters/dns-record/external-dns/crossplane", composition: "dns-record-external-dns", xr: xr, required: []string{acmeLists, dnsEndpointAPI}})
	if c := r.condition("Composed"); len(r.composed) != 0 || c == nil || c["status"] != "True" || r.xr["status"].(map[string]any)["record"] != "edge.apps.acme.io CNAME" {
		t.Fatalf("composed %v, Composed %v, status %v", r.composed, c, r.xr["status"])
	}
}

// treeContract is the contract of the tree entry at path.
func treeContract(t *testing.T, path string) *contract.Contract {
	t.Helper()
	f, err := os.Open(filepath.Join(tree, path, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // read-only
	c, err := contract.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestRouteInterfaceVersions: the route interfaces that carry backend are
// new versions, and the gatewayApi adapters and the offerings implement
// them.
func TestRouteInterfaceVersions(t *testing.T) {
	want := map[string]string{"interface/http-route": "1.2.0", "interface/grpc-route": "1.1.0",
		"adapter/http-route-gateway-api": "1.2.0", "adapter/grpc-route-gateway-api": "1.1.0",
		"offering/http-route": "2.2.0", "offering/grpc-route": "1.1.0"}
	implements := map[string]string{"http-route": "1.2.0", "grpc-route": "1.1.0"}
	seen := 0
	for _, e := range source(t).Entries {
		v, ok := want[e.Kind+"/"+e.Name]
		if !ok {
			continue
		}
		seen++
		c := treeContract(t, e.Path)
		if e.Version != v || c.Service.Version != v {
			t.Errorf("%s %s: catalog %s, contract %s, want %s", e.Kind, e.Name, e.Version, c.Service.Version, v)
		}
		if im := c.Service.Implements; e.Kind != catalogpack.KindInterface {
			iface := strings.TrimSuffix(e.Name, "-gateway-api")
			if im == nil || !strings.HasSuffix(im.Ref, "/interfaces/"+iface+":"+implements[iface]) {
				t.Errorf("%s %s implements %+v, want %s %s", e.Kind, e.Name, im, iface, implements[iface])
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("found %d of %d route entries", seen, len(want))
	}
}

// headService is the Kubernetes Service lgtm's adapter composes for what
// it serves as otlp, labelled with its claim and served name.
const headService = "apiVersion: v1\nkind: Service\nmetadata: {name: obs-lgtm-staging-otlp, namespace: team-a, labels: {pacto.trianalab.io/claim: obs-lgtm-staging, pacto.trianalab.io/serves: otlp}}"

// TestRouteCompositionSelectsTheHeadServiceByLabels: a route with backend
// sends to the Service its head's adapter labelled with the claim and the
// served name, on backend's port; with no such Service it composes nothing
// and says why.
func TestRouteCompositionSelectsTheHeadServiceByLabels(t *testing.T) {
	t.Parallel()
	for kind, c := range map[string]struct{ pkg, comp, route string }{
		"Route":     {httpRoutePkg, "http-route-gateway-api", "HTTPRoute"},
		"GRPCRoute": {grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		xr := adapterRouteXR(kind, c.comp, ", tls: {certificate: invoices-tls}, backend: {claim: obs-lgtm-staging, serves: otlp, port: 4317}")
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists, headService}})
		rules, _ := r.composed[c.route]["spec"].(map[string]any)["rules"].([]any)
		if len(rules) != 1 {
			t.Fatalf("%s composed %v", kind, r.composed)
		}
		refs := rules[0].(map[string]any)["backendRefs"].([]any)
		if ref := refs[0].(map[string]any); ref["name"] != "obs-lgtm-staging-otlp" || ref["port"] != 4317 {
			t.Errorf("%s backendRefs %v", kind, refs)
		}
		render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: xr, required: []string{acmeLists}}).refused(t, "BackendMissing")
	}
}

// TestRouteCompositionWithoutBackendSelectsByService: with no backend the
// route sends to the Service named after its service, on port.
func TestRouteCompositionWithoutBackendSelectsByService(t *testing.T) {
	t.Parallel()
	for kind, c := range map[string]struct{ pkg, comp, route string }{
		"Route":     {httpRoutePkg, "http-route-gateway-api", "HTTPRoute"},
		"GRPCRoute": {grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: adapterRouteXR(kind, c.comp, ", tls: {certificate: invoices-tls}"), required: []string{acmeLists, headService}})
		rules, _ := r.composed[c.route]["spec"].(map[string]any)["rules"].([]any)
		if len(rules) != 1 {
			t.Fatalf("%s composed %v", kind, r.composed)
		}
		refs := rules[0].(map[string]any)["backendRefs"].([]any)
		if ref := refs[0].(map[string]any); ref["name"] != "invoices" || ref["port"] != 9090 {
			t.Errorf("%s backendRefs %v", kind, refs)
		}
	}
}

// perHostXR is a route of kind on comp on the shared gateway edge-gw with
// its own certificate.
func perHostXR(kind, comp string) string {
	return strings.Replace(adapterRouteXR(kind, comp, ", gateway: edge-gw, tls: {certificate: invoices-cert}"), "namespace: team-a,", "namespace: team-a, creationTimestamp: '2026-06-01T00:00:00Z',", 1)
}

// TestRouteCompositionComposesAPerHostListener: a route on a shared gateway
// that names its own certificate composes a Gateway on its visibility's
// GatewayClass with one HTTPS listener for its host serving
// <certificate>-tls from its own namespace, which Envoy Gateway merges
// into the shared proxy, and parents the route on it; it still waits for
// the shared Gateway resource.
func TestRouteCompositionComposesAPerHostListener(t *testing.T) {
	t.Parallel()
	for kind, c := range map[string]struct{ pkg, comp, route string }{
		"Route":     {httpRoutePkg, "http-route-gateway-api", "HTTPRoute"},
		"GRPCRoute": {grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: perHostXR(kind, c.comp), required: []string{acmeLists, sharedGatewayXR}})
		gw, route := r.composed["Gateway"], r.composed[c.route]
		if gw == nil || route == nil {
			t.Fatalf("%s composed %v", kind, r.composed)
		}
		spec := gw["spec"].(map[string]any)
		listeners := spec["listeners"].([]any)
		l := listeners[0].(map[string]any)
		refs := l["tls"].(map[string]any)["certificateRefs"].([]any)
		if spec["gatewayClassName"] != "pacto" || len(listeners) != 1 || l["protocol"] != "HTTPS" || l["hostname"] != "invoices.apps.acme.io" ||
			len(refs) != 1 || refs[0].(map[string]any)["name"] != "invoices-cert-tls" || refs[0].(map[string]any)["namespace"] != nil {
			t.Errorf("%s Gateway %v", kind, spec)
		}
		parents := route["spec"].(map[string]any)["parentRefs"].([]any)
		if p := parents[0].(map[string]any); len(parents) != 1 || p["name"] != "invoices-route-staging" || p["namespace"] != nil {
			t.Errorf("%s parentRefs %v", kind, parents)
		}
		render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: perHostXR(kind, c.comp), required: []string{acmeLists}}).refused(t, "GatewayMissing")
	}
}

// TestPerHostListenerRefusesAClaimedHost: a per-host listener on a host a
// route of its kind created before it holds, through its own listener or
// through a shared gateway, composes nothing and reads HostClaimed; a route
// through a shared gateway refuses a host an earlier per-host listener
// holds. Two routes through shared gateways share the host as before.
func TestPerHostListenerRefusesAClaimedHost(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ pkg, comp, kind string }{
		{httpRoutePkg, "http-route-gateway-api", "Route"},
		{grpcRoutePkg, "grpc-route-gateway-api", "GRPCRoute"},
	} {
		for _, held := range []string{"host: invoices.apps.acme.io, visibility: public, gateway: edge-gw, tls: {certificate: billing-cert}",
			"host: invoices.apps.acme.io, visibility: public, gateway: edge-gw", "host: invoices.apps.acme.io, visibility: public, tls: {certificate: billing-tls}"} {
			r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: perHostXR(c.kind, c.comp), required: []string{acmeLists, sharedGatewayXR, claimingRoute(c.kind, "2026-01-01T00:00:00Z", held)}})
			r.refused(t, "HostClaimed")
		}
		shared := strings.Replace(perHostXR(c.kind, c.comp), ", tls: {certificate: invoices-cert}", "", 1)
		perHost := claimingRoute(c.kind, "2026-01-01T00:00:00Z", "host: invoices.apps.acme.io, visibility: public, gateway: edge-gw, tls: {certificate: billing-cert}")
		render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: shared, required: []string{acmeLists, sharedGatewayXR, perHost}}).refused(t, "HostClaimed")
		alsoShared := claimingRoute(c.kind, "2026-01-01T00:00:00Z", "host: invoices.apps.acme.io, visibility: public, gateway: edge-gw")
		if r := render(t, renderCase{pkg: c.pkg, composition: c.comp, xr: shared, required: []string{acmeLists, sharedGatewayXR, alsoShared}}); r.composed["Gateway"] != nil || r.composed[map[string]string{"Route": "HTTPRoute", "GRPCRoute": "GRPCRoute"}[c.kind]] == nil {
			t.Errorf("%s: two routes through shared gateways: %v %v", c.comp, r.composed, r.condition("Composed"))
		}
	}
}
