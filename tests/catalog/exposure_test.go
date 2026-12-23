package catalog

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestRouteRuleRefusesPublicWithoutTLS: the declared http-route schema
// refuses a public route with no certificate with PublicRouteWithoutTLS,
// and admits an internal route or a public one that names its certificate.
func TestRouteRuleRefusesPublicWithoutTLS(t *testing.T) {
	doc := offeringSchema(t, offering(t, "http-route"))
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io"}}
	codes := func(values map[string]any) []string {
		var out []string
		for _, f := range validation.BlockFindings(doc, values, nil, nil, lists) {
			out = append(out, string(f.Code))
		}
		return out
	}
	base := func(visibility string) map[string]any {
		return map[string]any{"host": "invoices.apps.acme.io", "visibility": visibility}
	}
	if got := codes(base("public")); !slices.Equal(got, []string{string(refusal.PublicRouteWithoutTLS)}) {
		t.Errorf("a public route with no tls: %v", got)
	}
	if got := codes(base("internal")); got != nil {
		t.Errorf("an internal route with no tls: %v", got)
	}
	public := base("public")
	public["tls"] = map[string]any{"certificate": "certificate"}
	if got := codes(public); slices.Contains(got, string(refusal.PublicRouteWithoutTLS)) {
		t.Errorf("a public route with tls: %v", got)
	}
}

// TestUIRuleRefusesExposedWithoutLogin: a web UI stays cluster-internal
// by default; exposed, it needs its route, TLS and hostname slots, and with
// no login slot it is refused with UIExposedWithoutLogin, the code check,
// MCP, the form and the plan all answer.
func TestUIRuleRefusesExposedWithoutLogin(t *testing.T) {
	doc := offeringSchema(t, offering(t, "pacto"))
	codes := func(ui map[string]any) []string {
		values := map[string]any{"registry": "ghcr.io/acme/b", "cluster": map[string]any{"kubeconfigRef": "cluster-b-kubeconfig"}}
		if ui != nil {
			values["ui"] = ui
		}
		var out []string
		for _, f := range validation.BlockFindings(doc, values, nil, nil, nil) {
			if string(f.Code) != string(refusal.DependencyOfferingUnchecked) {
				out = append(out, string(f.Code))
			}
		}
		return out
	}
	slots := map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}
	if got := codes(slots); !slices.Equal(got, []string{string(refusal.UIExposedWithoutLogin)}) {
		t.Errorf("an exposed UI with no login: %v", got)
	}
	for name, ui := range map[string]map[string]any{"no ui": nil, "ui off": {"expose": false}} {
		if got := codes(ui); got != nil {
			t.Errorf("%s: %v", name, got)
		}
	}
	slots["login"] = "web-login"
	if got := codes(slots); got != nil {
		t.Errorf("an exposed UI with every slot: %v", got)
	}
}

// TestExposureOfferingsUseAllowedLists: each value the installation bounds
// is closed against its list, each sibling configuration is named by
// offering, and the route's identity fields are contract while its host
// (one per environment on a shared proxy) and shaping fields are tunable.
func TestExposureOfferingsUseAllowedLists(t *testing.T) {
	keywords := map[string]map[string]string{
		"http-route":  {"host": schemax.AllowedDomains, "tls.certificate": "dependency:certificate", "auth.policy": "dependency:oidc-auth"},
		"grpc-route":  {"host": schemax.AllowedDomains, "tls.certificate": "dependency:certificate"},
		"certificate": {"host": schemax.AllowedDomains, "issuer": schemax.AllowedIssuers},
		"oidc-auth":   {"identityProvider": schemax.AllowedIdentityProviders, "route": "dependency:http-route"},
		"backup":      {"storageLocation": schemax.AllowedStorageLocations},
	}
	for name, want := range keywords {
		doc := offeringSchema(t, offering(t, name))
		for path, kw := range want {
			node := doc
			for _, k := range strings.Split(path, ".") {
				node, _ = node["properties"].(map[string]any)[k].(map[string]any)
			}
			got := ""
			if l, ok := schemax.Allowed(node); ok {
				got = l
			}
			if s, ok := schemax.Dependency(node); ok {
				got = "dependency:" + s
			}
			if got != kw {
				t.Errorf("%s.%s: %q, want %q", name, path, got, kw)
			}
		}
	}
	tiers := map[string]map[string]string{
		"http-route":  {"host": schemax.TierTunable, "visibility": schemax.TierContract, "tls": schemax.TierContract, "auth": schemax.TierContract, "path": schemax.TierTunable, "rewrite": schemax.TierTunable, "timeoutSeconds": schemax.TierTunable},
		"grpc-route":  {"host": schemax.TierTunable, "visibility": schemax.TierContract, "tls": schemax.TierContract, "gateway": schemax.TierContract, "interface": schemax.TierContract, "port": schemax.TierTunable},
		"certificate": {"host": schemax.TierTunable, "issuer": schemax.TierContract, "durationDays": schemax.TierTunable, "renewBeforeDays": schemax.TierTunable},
		"oidc-auth":   {"identityProvider": schemax.TierContract, "route": schemax.TierContract, "claims": schemax.TierContract},
	}
	for name, want := range tiers {
		doc := offeringSchema(t, offering(t, name))
		for field, tier := range want {
			if got, declared := schemax.TierAt(doc, []string{field}); !declared || got != tier {
				t.Errorf("%s.%s is %s (declared %v), want %s", name, field, got, declared, tier)
			}
		}
	}
}

// TestRouteAndCertificateHostSetPerEnvironment: every Gateway of a class
// shares one proxy, so environments on one cluster each serve a host of
// their own: an environment sets the host of an http or gRPC route and of
// its certificate over the contract's default, still closed against the
// installation's domains.
func TestRouteAndCertificateHostSetPerEnvironment(t *testing.T) {
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"letsencrypt"}}
	for name, values := range map[string]map[string]any{
		"http-route":  {"host": "orders.apps.acme.io", "visibility": "internal"},
		"grpc-route":  {"host": "orders.apps.acme.io", "visibility": "internal"},
		"certificate": {"host": "orders.apps.acme.io", "issuer": "letsencrypt"},
	} {
		doc := offeringSchema(t, offering(t, name))
		if got := validation.BlockFindings(doc, values, map[string]map[string]any{"staging": {"host": "orders-staging.apps.acme.io"}}, nil, lists); len(got) != 0 {
			t.Errorf("%s: a host per environment: %v", name, got)
		}
		got := validation.BlockFindings(doc, values, map[string]map[string]any{"staging": {"host": "orders.example.com"}}, nil, lists)
		if len(got) != 1 || got[0].Code != finding.Code(refusal.HostNotAllowed) || got[0].Field != "environments[staging].values.host" {
			t.Errorf("%s: an environment's host outside the domains: %v", name, got)
		}
	}
}

// offering is the tree's offering entry name.
func offering(t *testing.T, name string) catalogsrc.Entry {
	t.Helper()
	for _, e := range entries(source(t), catalogpack.KindOffering) {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no offering %s", name)
	return catalogsrc.Entry{}
}

// The fixed coordinates the reference compositions read the installation's
// lists from.
const allowedNS, allowedName = "pacto-operator-system", "pacto-operator-idp-allowed"

// rendered is what crossplane render printed: the XR, the composed objects
// by kind (the last of each kind) and every composed object in order.
type rendered struct {
	xr       map[string]any
	composed map[string]map[string]any
	all      []map[string]any
}

// condition is the XR's status condition of type, nil when it has none.
func (r rendered) condition(typ string) map[string]any {
	list, _ := r.xr["status"].(map[string]any)["conditions"].([]any)
	for _, c := range list {
		if m, _ := c.(map[string]any); m["type"] == typ {
			return m
		}
	}
	return nil
}

// refused fails t unless r composed nothing, reads Ready False and says
// why in condition Composed with reason.
func (r rendered) refused(t *testing.T, reason string) {
	t.Helper()
	if len(r.composed) > 0 {
		t.Errorf("composed %v", slices.Sorted(maps.Keys(r.composed)))
	}
	if c := r.condition("Ready"); c == nil || c["status"] != "False" {
		t.Errorf("Ready %v", c)
	}
	if c := r.condition("Composed"); c == nil || c["status"] != "False" || c["reason"] != reason || c["message"] == "" {
		t.Errorf("Composed %v, want reason %s", c, reason)
	}
}

// renderSlots bounds the renders running at once: each starts the function
// containers.
var renderSlots = make(chan struct{}, 4)

// crossplaneCLI is the crossplane CLI the render tests run. Without it they
// skip with the reason, except under CI, where a missing CLI fails.
func crossplaneCLI(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("crossplane")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("the crossplane CLI is not on PATH: the ci-gates job installs it")
		}
		t.Skip("the crossplane CLI is not on PATH; CI runs these renders")
	}
	return bin
}

// pkgDir is the directory of the package pkg: crossplane/<pkg> for an
// interface or standalone package, the path itself (relative to the tree)
// for an adapter's (adapters/<x>/<adapter>/crossplane).
func pkgDir(pkg string) string {
	if strings.Contains(pkg, "/") {
		return filepath.Join(tree, pkg)
	}
	return filepath.Join(tree, "crossplane", pkg)
}

// functions writes the Function objects of package pkg's dependsOn, named
// as Crossplane names a dependency, and returns the file.
func functions(t *testing.T, dir, pkg string) string {
	t.Helper()
	meta := yamlDoc(t, filepath.Join(pkgDir(pkg), "crossplane.yaml"))
	var b strings.Builder
	for _, d := range meta["spec"].(map[string]any)["dependsOn"].([]any) {
		dep := d.(map[string]any)
		fn, _ := dep["function"].(string)
		if fn == "" {
			continue // a configuration or a provider: render runs no package
		}
		parts := strings.Split(fn, "/")
		name := parts[len(parts)-2] + "-" + parts[len(parts)-1]
		b.WriteString("---\napiVersion: pkg.crossplane.io/v1\nkind: Function\nmetadata: {name: " + name + "}\nspec: {package: " + fn + "@" + dep["version"].(string) + "}\n")
	}
	return writeFile(t, dir, "functions.yaml", b.String())
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// renderCase is one crossplane render of a package's Composition.
type renderCase struct {
	pkg, composition string   // pkg: see pkgDir
	xr               string   // the XR, YAML
	required         []string // required resources, YAML documents
	observed         string   // observed composed resources, YAML
}

// render runs crossplane render for c.
func render(t *testing.T, c renderCase) rendered {
	t.Helper()
	crossplaneCLI(t)
	dir := t.TempDir()
	args := []string{"render", writeFile(t, dir, "xr.yaml", c.xr),
		filepath.Join(pkgDir(c.pkg), "composition-"+c.composition+".yaml"), functions(t, dir, c.pkg)}
	if len(c.required) > 0 {
		args = append(args, "-e", writeFile(t, dir, "required.yaml", strings.Join(c.required, "\n---\n")))
	}
	if c.observed != "" {
		args = append(args, "-o", writeFile(t, dir, "observed.yaml", c.observed))
	}
	renderSlots <- struct{}{}
	out, err := catalogsrc.CrossplaneCLI(t.Context(), args...) // retries what a later attempt clears
	<-renderSlots
	if err != nil {
		t.Fatalf("crossplane %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	var r rendered
	r.composed = map[string]map[string]any{}
	dec := yaml.NewDecoder(bytes.NewReader(out))
	for {
		var m map[string]any
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("render output: %v\n%s", err, out)
		}
		if m == nil {
			continue
		}
		if r.xr == nil {
			r.xr = m
			continue
		}
		r.composed[m["kind"].(string)] = m
		r.all = append(r.all, m)
	}
	return r
}

// lists is the ConfigMap the operator chart renders for the installation
// lists, with no model allowed; identity providers get the client Secret
// <name>-oidc and namespace team-a.
func lists(domains, issuers, idps []string) string {
	return listsWithModels(domains, issuers, idps, nil)
}

// listsWithModels is lists with the models list, and backups the one
// storage location allowed.
func listsWithModels(domains, issuers, idps, models []string) string {
	return listsWith(domains, issuers, idps, models, []string{"backups"})
}

// listsWith is the installation's lists with every list named.
func listsWith(domains, issuers, idps, models, locations []string) string {
	var p strings.Builder
	for _, n := range idps {
		p.WriteString("    - {name: " + n + ", issuer: 'https://idp.acme.io', clientID: pacto, clientSecretName: " + n + "-oidc, clientSecretKey: secret, namespaces: [team-a]}\n")
	}
	list := func(vs []string) string {
		if len(vs) == 0 {
			return "    []\n"
		}
		return "    - " + strings.Join(vs, "\n    - ") + "\n"
	}
	return "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: " + allowedName + ", namespace: " + allowedNS + "}\ndata:\n" +
		"  domains: |\n" + list(domains) + "  issuers: |\n" + list(issuers) + "  identityProviders: |\n" + cmp.Or(p.String(), "    []\n") +
		"  models: |\n" + list(models) + "  storageLocations: |\n" + list(locations)
}

// backupAtXR is a Backup into storage location loc, composed by velero.
func backupAtXR(loc string) string {
	return backupXR("team-a-orders-backups-prod-1a2b3c4d", "team-a", "velero", "method: csiSnapshot, schedule: \"0 2 * * *\", retentionDays: 30, storageLocation: "+loc)
}

func modelXR(class string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Model\nmetadata: {name: agent-model-staging, namespace: team-a}\n" +
		"spec: {requestsPerMinute: 60, maxContextTokens: 8192, providerAuthRef: anthropic, crossplane: {compositionRef: {name: " + class + "}}}"
}

// clientSecret is identity provider name's client Secret.
func clientSecret(name string) string {
	return "apiVersion: v1\nkind: Secret\nmetadata: {name: " + name + "-oidc, namespace: " + allowedNS + "}\ndata: {secret: czNjcjN0}"
}

// securityPolicyAPI is Envoy Gateway's SecurityPolicy CRD, served.
const securityPolicyAPI = "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata: {name: securitypolicies.gateway.envoyproxy.io}"

func routeXR(host, visibility string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: Route\nmetadata: {name: invoices-route-staging, namespace: team-a, labels: {pacto.trianalab.io/service: invoices}}\n" +
		"spec: {host: '" + host + "', visibility: " + visibility + ", crossplane: {compositionRef: {name: gateway}}}"
}

func certificateXR(host, issuer string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: TLSCertificate\nmetadata: {name: invoices-certificate-staging, namespace: team-a}\n" +
		"spec: {host: '" + host + "', issuer: '" + issuer + "', crossplane: {compositionRef: {name: issued}}}"
}

func oidcXR(namespace, idp string) string {
	return "apiVersion: catalog.pacto.trianalab.io/v1\nkind: OIDCAuth\nmetadata: {name: invoices-login-staging, namespace: " + namespace + "}\n" +
		"spec: {identityProvider: '" + idp + "', route: invoices-route-staging, crossplane: {compositionRef: {name: oidc}}}"
}

var acmeLists = lists([]string{"apps.acme.io"}, []string{"e2e-ca"}, []string{"corp"})

// TestRouteCompositionInternalUsesInternalClass: an internal route lands on
// GatewayClass pacto-internal, a public one on pacto, so an internal route
// is never served by the public proxy; external-dns reads the route's host
// from its hostname annotation.
func TestRouteCompositionInternalUsesInternalClass(t *testing.T) {
	t.Parallel()
	for visibility, class := range map[string]string{"internal": "pacto-internal", "public": "pacto"} {
		r := render(t, renderCase{pkg: "http-route", composition: "gateway", xr: routeXR("invoices.apps.acme.io", visibility), required: []string{acmeLists}})
		gw := r.composed["Gateway"]
		if got := gw["spec"].(map[string]any)["gatewayClassName"]; got != class {
			t.Errorf("%s route on class %v", visibility, got)
		}
		route := r.composed["HTTPRoute"]
		if route == nil {
			t.Fatalf("%s route composed no HTTPRoute", visibility)
		}
		if got := route["metadata"].(map[string]any)["annotations"].(map[string]any)["external-dns.alpha.kubernetes.io/hostname"]; got != "invoices.apps.acme.io" {
			t.Errorf("%s route publishes DNS name %v", visibility, got)
		}
	}
}

// TestCertificatePublishesExpiry: the XR status carries the certificate's
// notAfter as expiresAt, and a certificate cert-manager cannot issue sets
// condition Issued False with its message, the reason the adapter reports.
func TestCertificatePublishesExpiry(t *testing.T) {
	t.Parallel()
	observed := "apiVersion: cert-manager.io/v1\nkind: Certificate\nmetadata: {name: invoices-certificate-staging, namespace: team-a, annotations: {crossplane.io/composition-resource-name: certificate}}\n" +
		"status: {notAfter: '2027-01-01T00:00:00Z', conditions: [{type: Ready, status: 'False', reason: Failed, message: 'ACME order failed: rate limited'}]}"
	r := render(t, renderCase{pkg: "certificate", composition: "issued", xr: certificateXR("invoices.apps.acme.io", "e2e-ca"), required: []string{acmeLists}, observed: observed})
	status := r.xr["status"].(map[string]any)
	if status["expiresAt"] != "2027-01-01T00:00:00Z" || status["secretName"] != "invoices-certificate-staging-tls" {
		t.Errorf("status %v", status)
	}
	if c := r.condition("Issued"); c == nil || c["status"] != "False" || c["message"] != "ACME order failed: rate limited" {
		t.Errorf("Issued %v", c)
	}
	cert := r.composed["Certificate"]["spec"].(map[string]any)
	if cert["duration"] != "2160h" || cert["renewBefore"] != "720h" || cert["issuerRef"].(map[string]any)["name"] != "e2e-ca" {
		t.Errorf("certificate %v", cert)
	}
}

// TestCertificateDurationRendered: durationDays and renewBeforeDays become
// the Certificate's duration and renewBefore, and a raw XR whose
// renewBeforeDays is not below its durationDays composes nothing and reads
// Composed False with ParameterNotBelow, as cert-manager would refuse it.
func TestCertificateDurationRendered(t *testing.T) {
	t.Parallel()
	xr := func(days string) string {
		return strings.Replace(certificateXR("invoices.apps.acme.io", "e2e-ca"), "crossplane:", days+", crossplane:", 1)
	}
	r := render(t, renderCase{pkg: "certificate", composition: "issued", xr: xr("durationDays: 7, renewBeforeDays: 2"), required: []string{acmeLists}})
	if cert := r.composed["Certificate"]["spec"].(map[string]any); cert["duration"] != "168h" || cert["renewBefore"] != "48h" {
		t.Errorf("certificate %v", cert)
	}
	render(t, renderCase{pkg: "certificate", composition: "issued", xr: xr("durationDays: 7, renewBeforeDays: 7"), required: []string{acmeLists}}).refused(t, "ParameterNotBelow")
	render(t, renderCase{pkg: "certificate", composition: "issued", xr: xr("durationDays: 20"), required: []string{acmeLists}}).refused(t, "ParameterNotBelow")
}

// TestCertificateDurationValidated: durationDays is bounded like every
// parameter, and renewBeforeDays must stay below it with both defaults
// read, on values alone and merged with an environment's.
func TestCertificateDurationValidated(t *testing.T) {
	doc := offeringSchema(t, offering(t, "certificate"))
	lists := &validation.AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"e2e-ca"}}
	codes := func(values map[string]any, perEnv map[string]map[string]any) []string {
		base := map[string]any{"host": "invoices.apps.acme.io", "issuer": "e2e-ca"}
		maps.Copy(base, values)
		var out []string
		for _, f := range validation.BlockFindings(doc, base, perEnv, nil, lists) {
			out = append(out, string(f.Code)+" "+f.Field)
		}
		return out
	}
	for name, tc := range map[string]struct {
		values map[string]any
		perEnv map[string]map[string]any
		want   []string
	}{
		"defaults":                  {nil, nil, nil},
		"short with its renewal":    {map[string]any{"durationDays": 7, "renewBeforeDays": 2}, nil, nil},
		"too short":                 {map[string]any{"durationDays": 1}, nil, []string{"ParameterOutOfRange values.durationDays"}},
		"too long":                  {map[string]any{"durationDays": 398}, nil, []string{"ParameterOutOfRange values.durationDays"}},
		"short under the default":   {map[string]any{"durationDays": 20}, nil, []string{"ParameterNotBelow values.durationDays"}},
		"renewal equal to duration": {map[string]any{"durationDays": 7, "renewBeforeDays": 7}, nil, []string{"ParameterNotBelow values.renewBeforeDays"}},
		"split across environment":  {map[string]any{"renewBeforeDays": 1}, map[string]map[string]any{"staging": {"durationDays": 3}}, nil},
		"environment too short":     {nil, map[string]map[string]any{"staging": {"durationDays": 3}}, []string{"ParameterNotBelow environments[staging].values.durationDays"}},
	} {
		if got := codes(tc.values, tc.perEnv); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// TestCompositionsEnforceAllowedLists: a raw XR outside the installation's
// lists composes nothing and reads Ready False with the code as reason:
// the compositions never trust their input.
func TestCompositionsEnforceAllowedLists(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, reason string
		c            renderCase
	}{
		{"host", "HostNotAllowed", renderCase{pkg: "http-route", composition: "gateway", xr: routeXR("invoices.example.com", "internal"), required: []string{acmeLists}}},
		{"certificate host", "HostNotAllowed", renderCase{pkg: "certificate", composition: "issued", xr: certificateXR("invoices.example.com", "e2e-ca"), required: []string{acmeLists}}},
		{"issuer", "IssuerNotAllowed", renderCase{pkg: "certificate", composition: "issued", xr: certificateXR("invoices.apps.acme.io", "self-signed"), required: []string{acmeLists}}},
		{"model", "ClassNotOffered", renderCase{pkg: "model", composition: "claude-sonnet-4-5", xr: modelXR("claude-sonnet-4-5"), required: []string{acmeLists}}},
		{"storage location", "StorageLocationNotAllowed", renderCase{pkg: "backup", composition: "velero", xr: backupAtXR("offsite"), required: []string{acmeLists}}},
		{"unread storage locations", "AllowedListsUnread", renderCase{pkg: "backup", composition: "velero", xr: backupAtXR("backups")}},
		{"identity provider", "IdentityProviderNotAllowed", renderCase{pkg: "oidc-auth", composition: "oidc", xr: oidcXR("team-a", "github"), required: []string{acmeLists, clientSecret("corp"), securityPolicyAPI}}},
		{"unread lists", "AllowedListsUnread", renderCase{pkg: "http-route", composition: "gateway", xr: routeXR("invoices.apps.acme.io", "internal")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			render(t, tc.c).refused(t, tc.reason)
		})
	}
}

// TestCertificateInClusterHostNeedsAnInternalIssuer (cold test r15 B1): an
// issuer trusted only inside the platform may name the Service the app
// reaches, which needs no DNS record; a public issuer keeps the allowed
// domains, as pkg/validation HostAllowedFor judges at plan.
func TestCertificateInClusterHostNeedsAnInternalIssuer(t *testing.T) {
	t.Parallel()
	l := lists([]string{"apps.acme.io"}, []string{"internal-ca", "public-ca"}, []string{"corp"})
	for _, host := range []string{"postgresql", "postgresql.team-a.svc"} {
		r := render(t, renderCase{pkg: "certificate", composition: "issued", xr: certificateXR(host, "internal-ca"), required: []string{l}})
		cert := r.composed["Certificate"]
		if cert == nil || cert["spec"].(map[string]any)["dnsNames"].([]any)[0] != host {
			t.Fatalf("internal-ca %s composed %v", host, r.composed)
		}
		render(t, renderCase{pkg: "certificate", composition: "issued", xr: certificateXR(host, "public-ca"), required: []string{l}}).refused(t, "HostNotAllowed")
	}
}

// TestOIDCSecretCopyRestrictedToAllowedNamespaces: the client secret is
// copied only into a namespace the identity provider's entry lists, so a
// raw OIDCAuth elsewhere cannot use Crossplane's access to read it.
func TestOIDCSecretCopyRestrictedToAllowedNamespaces(t *testing.T) {
	t.Parallel()
	required := []string{acmeLists, clientSecret("corp"), securityPolicyAPI}
	render(t, renderCase{pkg: "oidc-auth", composition: "oidc", xr: oidcXR("team-b", "corp"), required: required}).refused(t, "NamespaceNotAllowed")
	r := render(t, renderCase{pkg: "oidc-auth", composition: "oidc", xr: oidcXR("team-a", "corp"), required: required})
	secret := r.composed["Secret"]
	if secret == nil || secret["data"].(map[string]any)["client-secret"] != "czNjcjN0" || r.composed["SecurityPolicy"] == nil {
		t.Fatalf("composed %v", r.composed)
	}
	if target := r.composed["SecurityPolicy"]["spec"].(map[string]any)["targetRefs"].([]any)[0].(map[string]any); target["name"] != "invoices-route-staging" || target["kind"] != "HTTPRoute" {
		t.Errorf("targets %v", target)
	}
}

// TestOIDCAuthWithoutEnvoyGatewayNotReady: on a gateway implementation
// with no SecurityPolicy API the reference composition composes nothing and
// says so.
func TestOIDCAuthWithoutEnvoyGatewayNotReady(t *testing.T) {
	t.Parallel()
	r := render(t, renderCase{pkg: "oidc-auth", composition: "oidc", xr: oidcXR("team-a", "corp"), required: []string{acmeLists, clientSecret("corp")}})
	r.refused(t, "SecurityPolicyNotServed")
	if msg := r.condition("Composed")["message"]; msg != "Envoy Gateway SecurityPolicy API not served" {
		t.Errorf("message %v", msg)
	}
}

// allowedCase is one row of pkg/validation/testdata/allowed-lists.yaml.
type allowedCase struct {
	Name, List, Value, Want string
	Allowed                 *[]string
}

// TestAllowedListsGoAndCompositionAgree: the Go checker and the reference
// compositions judge every case of the one table alike: a case the checker
// refuses (or cannot check) composes nothing, a pass composes the object.
func TestAllowedListsGoAndCompositionAgree(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../pkg/validation/testdata/allowed-lists.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Cases []allowedCase }
	if err := contract.DecodeYAML(data, &doc); err != nil || len(doc.Cases) == 0 {
		t.Fatalf("table: %v %d", err, len(doc.Cases))
	}
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if got := goAnswer(c); got != c.Want {
				t.Fatalf("the checker answers %s, the table %s", got, c.Want)
			}
			rc, object := compositionCase(c)
			r := render(t, rc)
			if c.Want == "pass" {
				if r.composed[object] == nil {
					t.Fatalf("a pass composed no %s: %v", object, r.xr["status"])
				}
				return
			}
			if len(r.composed) > 0 || r.condition("Composed")["status"] != "False" {
				t.Fatalf("%s composed %v", c.Want, slices.Sorted(maps.Keys(r.composed)))
			}
		})
	}
}

// goAnswer is what the Go checker says of c: pass or the one code.
func goAnswer(c allowedCase) string {
	schema := map[string]any{"type": "object", "additionalProperties": false,
		"properties": map[string]any{"f": map[string]any{"type": "string", "x-pacto-allowed": c.List}}}
	var l *validation.AllowedLists
	if c.Allowed != nil {
		l = &validation.AllowedLists{Domains: []string{}, Issuers: []string{}, IdentityProviders: []string{}, Models: []string{}, StorageLocations: []string{}}
		switch c.List {
		case schemax.AllowedDomains:
			l.Domains = *c.Allowed
		case schemax.AllowedIssuers:
			l.Issuers = *c.Allowed
		case schemax.AllowedIdentityProviders:
			l.IdentityProviders = *c.Allowed
		case schemax.AllowedModels:
			l.Models = *c.Allowed
		case schemax.AllowedStorageLocations:
			l.StorageLocations = *c.Allowed
		}
	}
	var codes []string
	for _, f := range validation.BlockFindings(schema, map[string]any{"f": c.Value}, nil, nil, l) {
		codes = append(codes, string(f.Code))
	}
	if len(codes) == 0 {
		return "pass"
	}
	return strings.Join(codes, ",")
}

// compositionCase is the render that judges c's value through the
// composition reading c's list, and the kind a pass composes.
func compositionCase(c allowedCase) (renderCase, string) {
	var required []string
	allowed := func(list string) []string {
		if c.List == list {
			return *c.Allowed
		}
		return map[string][]string{schemax.AllowedDomains: {"apps.acme.io"}, schemax.AllowedIssuers: {"e2e-ca"}, schemax.AllowedIdentityProviders: {"corp"}, schemax.AllowedModels: {"granite-3-1-8b"}, schemax.AllowedStorageLocations: {"backups"}}[list]
	}
	if c.Allowed != nil {
		required = append(required, listsWith(allowed(schemax.AllowedDomains), allowed(schemax.AllowedIssuers), allowed(schemax.AllowedIdentityProviders), allowed(schemax.AllowedModels), allowed(schemax.AllowedStorageLocations)))
	}
	switch c.List {
	case schemax.AllowedIssuers:
		return renderCase{pkg: "certificate", composition: "issued", xr: certificateXR("invoices.apps.acme.io", c.Value), required: required}, "Certificate"
	case schemax.AllowedIdentityProviders:
		required = append(required, securityPolicyAPI)
		if c.Allowed != nil {
			for _, n := range *c.Allowed {
				required = append(required, clientSecret(n))
			}
		}
		return renderCase{pkg: "oidc-auth", composition: "oidc", xr: oidcXR("team-a", c.Value), required: required}, "SecurityPolicy"
	case schemax.AllowedModels:
		// The value is the class, so the composition named after it, on a
		// cluster running the proxy of its own Gateway.
		return renderCase{pkg: "model", composition: c.Value, xr: modelXR(c.Value), required: append(required, modelProxy("team-a", "agent-model-staging"))}, "AIGatewayRoute"
	case schemax.AllowedStorageLocations:
		return renderCase{pkg: "backup", composition: "velero", xr: backupAtXR(c.Value), required: required}, "Schedule"
	}
	return renderCase{pkg: "http-route", composition: "gateway", xr: routeXR(c.Value, "internal"), required: required}, "HTTPRoute"
}

// TestOIDCClaimsReadTheJWKSThroughTheTrustedBackend: with a provider behind
// a private CA, the ID token's JWKS is fetched through the same Backend
// that trusts that CA, as the sign-in is; without it Envoy cannot verify
// the token and every claims check answers 401. The sign-in asks for each
// claim as a scope, which a provider such as Dex needs to put it in the
// ID token.
func TestOIDCClaimsReadTheJWKSThroughTheTrustedBackend(t *testing.T) {
	for _, p := range []string{"adapters/oidc-auth/envoy-gateway/crossplane/composition-oidc-auth-envoy-gateway.yaml", "crossplane/oidc-auth/composition-oidc.yaml"} {
		raw, err := os.ReadFile(filepath.Join(tree, p))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `                    remoteJWKS:
                      uri: {{ $idp.jwksURI | quote }}
                      {{- if $ca }}`) {
			t.Errorf("%s: remoteJWKS does not go through the trusted Backend", p)
		}
		if !strings.Contains(string(raw), `{{- range $spec.claims }}{{ $scopes = append $scopes (toString .name) }}{{ end }}`) {
			t.Errorf("%s: the sign-in does not ask for the claims as scopes", p)
		}
		if !strings.Contains(string(raw), `{{- range $type := list "String" "StringArray" }}`) {
			t.Errorf("%s: a list claim such as groups never matches", p)
		}
	}
}
