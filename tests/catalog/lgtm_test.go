package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const (
	lgtmAdapter     = "adapters/lgtm/helm"
	lgtmComposition = lgtmAdapter + "/crossplane/composition-lgtm-helm.yaml"
)

// lgtmBase is the smallest values the lgtm core accepts.
func lgtmBase() map[string]any {
	return map[string]any{"database": "grafana-db", "storage": "telemetry", "ingest": map[string]any{"route": "ingest"}}
}

// lgtmCodes are the codes the lgtm core gives values, without the notes a
// slot gives when its offering is not checked here.
func lgtmCodes(t *testing.T, values map[string]any) []string {
	t.Helper()
	var codes []string
	for _, f := range validation.BlockFindings(readJSON(t, filepath.Join(tree, "interfaces/lgtm/configuration/provisioning.schema.json")), values, nil, nil, nil) {
		if string(f.Code) != string(refusal.DependencyOfferingUnchecked) {
			codes = append(codes, string(f.Code))
		}
	}
	return codes
}

// TestLGTMInterfaceSlots: the core's needs, read by the one slot reader:
// the database and the bucket are required, and so is the ingest route.
func TestLGTMInterfaceSlots(t *testing.T) {
	type slot struct {
		Offering string
		Required bool
	}
	want := map[string]slot{
		"database": {"postgresql", true}, "storage": {"bucket", true},
		"ui.route": {"http-route", false}, "ui.tls": {"certificate", false}, "ui.hostname": {"dns-record", false}, "ui.login": {"oidc-auth", false},
		"ingest.route": {"grpc-route", true}, "ingest.tls": {"certificate", false}, "ingest.hostname": {"dns-record", false},
	}
	got := map[string]slot{}
	for _, s := range schemax.Slots(readJSON(t, filepath.Join(tree, "interfaces/lgtm/configuration/provisioning.schema.json"))) {
		if s.Kind != schemax.SlotNeed {
			t.Errorf("%s is a %s, want a need", s.Path, s.Kind)
		}
		got[s.Path] = slot{s.Offering, s.Required}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("slots %v, want %v", got, want)
	}
}

// TestLGTMInterfaceServes: the stack serves otlp over gRPC through its
// ingest route to the services ingest.allow admits, and ui over HTTP
// through its UI route to its own service.
func TestLGTMInterfaceServes(t *testing.T) {
	c := treeContract(t, "interfaces/lgtm")
	want := []contract.InterfaceServe{
		{Name: "otlp", Protocol: "grpc", Port: 4317, Route: "ingest.route", Allow: "ingest.allow"},
		{Name: "ui", Protocol: "http", Port: 3000, Route: "ui.route"},
	}
	if c.Service.Version != "1.0.0" || !reflect.DeepEqual(c.Interface.Serves, want) {
		t.Fatalf("lgtm %s serves %+v", c.Service.Version, c.Interface.Serves)
	}
}

// TestLGTMAllowRefusesWildcard: an allow entry names one service; a
// wildcard is ParameterOutOfRange.
func TestLGTMAllowRefusesWildcard(t *testing.T) {
	values := lgtmBase()
	values["ingest"].(map[string]any)["allow"] = []any{"payments/checkout", "payments/checkout@prod"}
	if got := lgtmCodes(t, values); got != nil {
		t.Fatalf("named services: %v", got)
	}
	values["ingest"].(map[string]any)["allow"] = []any{"payments/*"}
	if got := lgtmCodes(t, values); !slices.Equal(got, []string{string(refusal.ParameterOutOfRange)}) {
		t.Fatalf("a wildcard entry: %v", got)
	}
}

// TestLGTMUIWithoutLoginIsRefused: an exposed Grafana with no login is
// UIExposedWithoutLogin, the pacto offering's rule copied.
func TestLGTMUIWithoutLoginIsRefused(t *testing.T) {
	values := lgtmBase()
	values["ui"] = map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}
	if got := lgtmCodes(t, values); !slices.Equal(got, []string{string(refusal.UIExposedWithoutLogin)}) {
		t.Fatalf("an exposed UI with no login: %v", got)
	}
	values["ui"].(map[string]any)["login"] = "web-login"
	if got := lgtmCodes(t, values); got != nil {
		t.Fatalf("an exposed UI with a login: %v", got)
	}
}

// TestLGTMOfferingVendorsTheCore: the offering is an ordinary implementing
// offering: its core is a byte copy of the interface's, it binds the helm
// adapter and its configuration references nothing.
func TestLGTMOfferingVendorsTheCore(t *testing.T) {
	local, _ := os.ReadFile(filepath.Join(tree, "offerings/lgtm/configuration/provisioning.schema.json"))
	canonical, _ := os.ReadFile(filepath.Join(tree, "interfaces/lgtm/configuration/provisioning.schema.json"))
	if r := validation.CheckVendoredCore(local, canonical, "configuration/provisioning.schema.json"); r != nil || len(local) == 0 {
		t.Fatalf("vendored core: %v", r)
	}
	c := treeContract(t, "offerings/lgtm")
	if c.Service.Implements == nil || c.Service.Implements.Ref != "oci://ghcr.io/trianalab/pacto/catalog/interfaces/lgtm:1.0.0" {
		t.Fatalf("implements %+v", c.Service.Implements)
	}
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			t.Errorf("configuration %s references %s", cfg.Name, cfg.Ref)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(tree, "offerings/lgtm", producer.OfferingFile))
	if !strings.Contains(string(raw), "adapter: oci://ghcr.io/trianalab/pacto/catalog/adapters/lgtm/helm:1.1.0") {
		t.Fatalf("producers.yaml binds %s", raw)
	}
}

// chartMirror is one entry of the catalog's chart mirror list.
type chartMirror struct {
	Name, Upstream, Version, Digest, Mirror string
}

func chartMirrors(t *testing.T) []chartMirror {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(tree, "charts.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Charts []chartMirror }
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Charts
}

// ociURL is an oci:// reference in a Composition.
var ociURL = regexp.MustCompile(`oci://[^"\s]+`)

// TestLGTMAdapterPinsEveryChartByDigest: every chart URL in the
// Composition is a charts.yaml mirror under the catalog's chart mirror, at
// its version and pinned to its digest, and every listed chart is used.
func TestLGTMAdapterPinsEveryChartByDigest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if err != nil {
		t.Fatal(err)
	}
	pinned := map[string]string{}
	for _, c := range chartMirrors(t) {
		if !strings.HasPrefix(c.Mirror, "oci://ghcr.io/trianalab/pacto/catalog/charts/") || !digestPin.MatchString(c.Digest) ||
			!strings.HasPrefix(c.Upstream, "oci://") || c.Version == "" || !strings.HasSuffix(c.Mirror, "/"+c.Name) {
			t.Errorf("charts.yaml entry %+v", c)
		}
		pinned[c.Mirror+":"+c.Version+"@"+c.Digest] = c.Name
	}
	used := map[string]bool{}
	for _, u := range ociURL.FindAllString(string(raw), -1) {
		name, ok := pinned[u]
		if !ok {
			t.Errorf("the Composition names %s, which is no charts.yaml mirror pinned by digest", u)
		}
		used[name] = true
	}
	if len(used) != len(pinned) {
		t.Errorf("the Composition uses %v of the charts %v", used, pinned)
	}
	if strings.Contains(string(raw), "repository:") {
		t.Error("a Release names its chart by repository and name")
	}
}

// templateKind is a kind: line of a Composition's template.
var templateKind = regexp.MustCompile(`(?m)^\s*apiVersion: (\S+)\n\s*kind: (\S+)$`)

// TestLGTMAdapterCreatesStayInsideInterface: every kind the Composition
// composes is in the adapter's creates, which stays inside the
// interface's; none grants access or is a Secret; and every Release
// creates no ServiceAccount and no RBAC object.
func TestLGTMAdapterCreatesStayInsideInterface(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if err != nil {
		t.Fatal(err)
	}
	b := adapterBinding(t, source(t), "oci://ghcr.io/trianalab/pacto/catalog/adapters/lgtm/helm:1.1.0")
	iface := treeContract(t, "interfaces/lgtm").Interface
	in := func(g producer.GVK, list []producer.GVK) bool {
		return slices.ContainsFunc(list, func(c producer.GVK) bool { return c.Group == g.Group && (c.Kind == "" || c.Kind == g.Kind) })
	}
	var ceiling []producer.GVK
	for _, r := range iface.Creates {
		ceiling = append(ceiling, producer.GVK{Group: r.Group, Kind: r.Kind})
	}
	composed := 0
	for _, m := range templateKind.FindAllStringSubmatch(string(raw), -1) {
		group, _, _ := strings.Cut(m[1], "/")
		if !strings.Contains(m[1], "/") {
			group = ""
		}
		g := producer.GVK{Group: group, Kind: m[2]}
		if strings.HasSuffix(group, "gotemplating.fn.crossplane.io") || strings.HasPrefix(group, "apiextensions.crossplane.io") || g == (producer.GVK{Group: "catalog.pacto.trianalab.io", Kind: "LGTM"}) {
			continue
		}
		composed++
		if !in(g, b.Creates) {
			t.Errorf("the Composition composes %s, which creates does not list", producer.KindName(g))
		}
	}
	if composed == 0 {
		t.Fatal("no composed kind read")
	}
	for _, g := range b.Creates {
		if why := producer.Denied(g).String(); why != "" {
			t.Errorf("creates lists %s: %s", producer.KindName(g), why)
		}
		if !in(g, ceiling) {
			t.Errorf("creates lists %s, outside the interface's creates", producer.KindName(g))
		}
	}
	text := string(raw)
	if n := strings.Count(text, `"serviceAccount" (dict "create" false)`); n != 5 {
		t.Errorf("%d of the 5 Releases create no ServiceAccount", n)
	}
	for _, off := range []string{`"rbac" (dict "create" false "namespaced" true)`, `"rbac" (dict "namespaced" true)`, `"rbac" (dict "create" false)`, `"clusterRole" (dict "create" false)`} {
		if !strings.Contains(text, off) {
			t.Errorf("no Release sets %s", off)
		}
	}
}

// TestLGTMAdapterLabelsServicesWithClaimAndServes: for every entry of the
// interface's serves the Composition composes a Service on its port,
// labelled with the claim and the served name, the labels a part route
// selects its backend by.
func TestLGTMAdapterLabelsServicesWithClaimAndServes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `merge (dict "pacto.trianalab.io/claim" $name "pacto.trianalab.io/serves" $serves.name) $pactoLabels`) {
		t.Error("the Services carry no claim and serves labels")
	}
	for _, s := range treeContract(t, "interfaces/lgtm").Interface.Serves {
		if !regexp.MustCompile(`\(dict "name" "` + s.Name + `" "port" ` + strconv.Itoa(s.Port) + ` `).MatchString(text) {
			t.Errorf("no Service for %s on port %d", s.Name, s.Port)
		}
	}
}

// TestLGTMAdapterReportsEndpoints: the signed report carries both status
// values the interface declares, from where the Composition writes them.
func TestLGTMAdapterReportsEndpoints(t *testing.T) {
	b := adapterBinding(t, source(t), "oci://ghcr.io/trianalab/pacto/catalog/adapters/lgtm/helm:1.1.0")
	want := map[string]string{"endpoints.otlp": "endpoints.otlp", "endpoints.ui": "endpoints.ui"}
	if !reflect.DeepEqual(b.Outputs.Status, want) {
		t.Fatalf("outputs.status %v", b.Outputs.Status)
	}
	raw, _ := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if !regexp.MustCompile(`endpoints:\n\s+otlp: \{\{ printf "https://%s:443" \$ingestHost`).Match(raw) {
		t.Error("the Composition writes no endpoints.otlp of https://<ingest host>:443")
	}
}

// TestLGTMAdapterPrivilegedFieldsAreGuarded: a Release's RBAC and
// ServiceAccount values are privileged fields.
func TestLGTMAdapterPrivilegedFieldsAreGuarded(t *testing.T) {
	extra := producer.Privileged()
	for _, p := range []string{"*.values.rbac*", "*.values.serviceAccount*"} {
		if !slices.Contains(extra, p) {
			t.Errorf("producer.Privileged lists no %s", p)
		}
	}
	for _, path := range []string{"spec.forProvider.values.rbac.create", "spec.forProvider.values.serviceAccount.create"} {
		if !schemax.Privileged(path, extra) {
			t.Errorf("%s is not privileged", path)
		}
	}
}

// lgtmText is the lgtm Composition's text.
func lgtmText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// containsAll reports each of want text lacks.
func containsAll(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("the Composition lacks %s", w)
		}
	}
}

// TestLGTMIngestStripsClientTenantHeader: the receiver keeps no client
// metadata, so a client-sent X-Scope-OrgID never reaches a backend; each
// exporter sets X-Scope-OrgID to the tenant of the validated pair, and the
// identity attributes a client sent are deleted before they are written
// from the authenticated context, and deleted again before export.
func TestLGTMIngestStripsClientTenantHeader(t *testing.T) {
	text := lgtmText(t)
	containsAll(t, text,
		`"grpc" (dict "endpoint" "${env:MY_POD_IP}:4317" "include_metadata" false)`,
		`$headers := dict "X-Scope-OrgID" $tenant`,
		`(dict "key" "pacto.ingest.issuer" "action" "delete")
                      (dict "key" "pacto.ingest.subject" "action" "delete")
                      (dict "key" "pacto.ingest.issuer" "from_context" "auth.membership" "action" "upsert")`,
		`(dict "key" "pacto.ingest.subject" "from_context" "auth.subject" "action" "upsert")`,
		`(dict "key" "pacto.ingest.subject" "action" "delete")`)
	for _, never := range []string{"headers_setter", `"from_context" "metadata.`, `"include_metadata" true`} {
		if strings.Contains(text, never) {
			t.Errorf("the ingest forwards client metadata: %s", never)
		}
	}
	if n := strings.Count(text, `"headers" $headers`); n != 3 {
		t.Errorf("%d of the 3 tenant exporters set X-Scope-OrgID", n)
	}
}

// TestLGTMIngestMapsEachPairToItsTenant: each trust entry's cluster is
// resolved to its issuer from the operator's member issuers, the token is
// validated against that issuer with the ingest host as audience, and the
// pair routes to its tenant only when both issuer and subject match; a
// cluster with no issuer is named in IngestTrusted False, and with no pair
// the ingest runs no pod. Each provider names its JWKS URL, so the ingest
// starts with no discovery request and an unreachable issuer fails only
// its own tokens; each issuer is verified over TLS with the certificate
// authority the same ConfigMap lists for its cluster.
func TestLGTMIngestMapsEachPairToItsTenant(t *testing.T) {
	containsAll(t, lgtmText(t),
		`members: {apiVersion: v1, kind: ConfigMap, matchName: pacto-operator-idp-members, namespace: pacto-operator-system}`,
		`$issuer := toString (get $issuers (toString .cluster))`,
		`dict "issuer_url" .issuer "audience" $ingestHost "username_claim" "sub" "groups_claim" "iss" "jwks_url" (printf "%s/openid/v1/jwks" (trimSuffix "/" .issuer))`,
		`$issuerCAs = default (dict) (fromYaml (dig "resource" "data" "issuerCAs" "{}" (index . 0)))`,
		`$_ := set $p "issuer_ca_path" (printf "/etc/pacto/issuer-ca/%s.crt" .cluster)`,
		`attributes[\"pacto.ingest.issuer\"] == %q and attributes[\"pacto.ingest.subject\"] == %q" .issuer .subject`,
		`$_ := set (get $receiver "protocols").grpc "auth" (dict "authenticator" "oidc")`,
		`"replicaCount" (ternary 1 0 (gt (len $pairs) 0))`,
		`type: IngestTrusted, status: "False", reason: IssuerUnknown`)
	core := readJSON(t, filepath.Join(tree, "interfaces/lgtm/configuration/provisioning.schema.json"))
	trust := core["properties"].(map[string]any)["ingest"].(map[string]any)["properties"].(map[string]any)["trust"].(map[string]any)
	if trust["maxItems"] != float64(delivery.MaxIngestTrust) {
		t.Errorf("ingest.trust maxItems %v, the planner writes at most %d", trust["maxItems"], delivery.MaxIngestTrust)
	}
}

// TestLGTMIngestRefusesUnmatchedPairs: a valid token no pair matches
// goes to each routing connector's default pipeline, which exports with no
// processor (so the answer stays synchronous), no queue, no retry and no
// credentials to a loopback receiver that requires a token; its
// Unauthenticated answer is the client's. The loopback receiver runs in
// one sink pipeline per signal, so it serves every signal.
func TestLGTMIngestRefusesUnmatchedPairs(t *testing.T) {
	text := lgtmText(t)
	containsAll(t, text,
		`"default_pipelines" (list (printf "%s/refused" $signal))`,
		`$_ := set $pipelines (printf "%s/refused" $signal) (dict "receivers" (list (printf "routing/%s" $signal)) "exporters" (list "otlp_grpc/refuse"))`,
		`$_ := set $pipelines (printf "%s/refuse-sink" $signal) (dict "receivers" (list "otlp/refuse") "exporters" (list "nop"))`,
		`$_ := set $exporters "otlp_grpc/refuse" (dict "endpoint" "127.0.0.1:4319" "tls" (dict "insecure" true) "sending_queue" (dict "enabled" false) "retry_on_failure" (dict "enabled" false))`,
		`$_ := set $receivers "otlp/refuse" (dict "protocols" (dict "grpc" (dict "endpoint" "127.0.0.1:4319" "auth" (dict "authenticator" "oidc"))))`,
		`"receivers" $receivers`)
	if regexp.MustCompile(`"%s/refused" \$signal\) \(dict[^\n]*"processors"`).MatchString(text) {
		t.Error("the refused pipelines run a processor: a batch makes the refusal asynchronous")
	}
	if regexp.MustCompile(`"otlp_grpc/refuse" \(dict[^\n]*"headers"`).MatchString(text) {
		t.Error("the refuse exporter sends credentials")
	}
}

// TestLGTMNetworkPolicyIsDefaultDeny: every stack pod denies ingress but
// what the policies allow: the gateway's pods reach the ingest on 4317 and
// Grafana on 3000, and only the stack's own pods reach Loki, Tempo and
// Mimir.
func TestLGTMNetworkPolicyIsDefaultDeny(t *testing.T) {
	containsAll(t, lgtmText(t),
		`(dict "name" "deny" "pods" $stack "from" (list))`,
		`(dict "name" "ingest" "pods" (list (printf "%s-ingest" $base)) "from" (list $gateway) "port" 4317)`,
		`(dict "name" "ui" "pods" (list (printf "%s-grafana" $base)) "from" (list $gateway) "port" 3000)`,
		`"from" (list (dict "podSelector" (dict "matchExpressions" (list (dict "key" "app.kubernetes.io/instance" "operator" "In" "values" $stack))))))`,
		"policyTypes: [Ingress]")
	if strings.Contains(lgtmText(t), "ingress: []") {
		t.Error("the deny policy writes an empty ingress list, which the API server drops, so every reconcile rewrites it")
	}
	iface := treeContract(t, "interfaces/lgtm").Interface
	if !slices.ContainsFunc(iface.Creates, func(r contract.InterfaceResource) bool { return r.Kind == "NetworkPolicy" }) {
		t.Error("the interface's creates lists no NetworkPolicy")
	}
}

// TestLGTMGrafanaOrganisationPerTenant: Grafana keeps one organisation per
// tenant, each with Loki, Tempo and Mimir data sources pinned to it by
// X-Scope-OrgID, maps the ID token group pacto:<tenant> to it and writes
// each organisation before Grafana provisions its data sources.
func TestLGTMGrafanaOrganisationPerTenant(t *testing.T) {
	text := lgtmText(t)
	containsAll(t, text,
		`$org := add $i 2`,
		`$pin := dict "httpHeaderName1" "X-Scope-OrgID"`,
		`$secure := dict "httpHeaderValue1" $tenant`,
		`"org_attribute_path" "groups" "org_mapping" (join " " $orgMapping)`,
		`"datasources" $datasources`,
		// Grafana provisions no organisation and refuses a data source of a
		// missing one: a native sidecar writes them into its database.
		`insert into org (id, version, name, created, updated) values %s on conflict do nothing`,
		`(printf "(%d, 0, '%s', now(), now())" (add $i 2) $tenant)`,
		`"restartPolicy" "Always"`,
		`"extraInitContainers" $orgInit`,
		// Grafana fetches a privately signed provider's keys trusting its CA.
		`$jwt = set $jwt "tls_client_ca" "/etc/grafana/idp-ca/ca.crt"`,
		`"configMap" $idpCA`,
		// Envoy strips its ID token cookie: Grafana reads the token the
		// login forwards as Authorization: Bearer.
		`"header_name" "Authorization"`)
	for _, p := range []string{"adapters/oidc-auth/envoy-gateway/crossplane/composition-oidc-auth-envoy-gateway.yaml", "crossplane/oidc-auth/composition-oidc.yaml"} {
		oidc, err := os.ReadFile(filepath.Join(tree, p))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(oidc), "forwardAccessToken: true") {
			t.Errorf("%s: a claims login forwards no access token, so Grafana never sees who signed in", p)
		}
	}
	if n := strings.Count(text, `"orgId" $org`); n != 3 {
		t.Errorf("%d of the 3 data sources of a tenant name its organisation", n)
	}
}

// TestLGTMFindsPartsByTheResourceNameTheSlotHolds: Pacto writes each slot
// as the resource name of the configuration it names, so the stack finds a
// part by that name (crossplane.io/composite) among its service's
// resources, never by the configuration name a slot no longer holds.
func TestLGTMFindsPartsByTheResourceNameTheSlotHolds(t *testing.T) {
	text := lgtmText(t)
	containsAll(t, text,
		`kind: PostgreSQL, matchLabels: { {{ $sel }}, crossplane.io/composite: {{ $spec.database }} }`,
		`kind: Bucket, matchLabels: { {{ $sel }}, crossplane.io/composite: {{ $spec.storage }} }`,
		`kind: GRPCRoute, matchLabels: { {{ $sel }}, crossplane.io/composite: {{ $ingest.route }} }`,
		`kind: Route, matchLabels: { {{ $sel }}, crossplane.io/composite: {{ $ui.route }} }`,
		`kind: OIDCAuth, matchLabels: { {{ $sel }}, crossplane.io/composite: {{ . }} }`)
	if strings.Contains(text, "pacto.trianalab.io/configuration: {{") {
		t.Error("the Composition still finds a part by its configuration name")
	}
}

// TestLGTMIngestRunsHealthCheck: the collector chart refuses a service with
// no health_check extension, which its probes read.
func TestLGTMIngestRunsHealthCheck(t *testing.T) {
	containsAll(t, lgtmText(t), `$extensions := dict "health_check" (dict "endpoint" "${env:MY_POD_IP}:13133")`,
		`"service" (dict "extensions" (keys $extensions | sortAlpha)`)
}

// TestLGTMMimirReachesTheBucketByItsServiceIP: Loki and Mimir refuse an endpoint
// whose first label is the bucket's name, so a bucket behind a Service of
// that name (<bucket>.<namespace>.svc) is reached by its cluster IP.
func TestLGTMMimirReachesTheBucketByItsServiceIP(t *testing.T) {
	containsAll(t, lgtmText(t),
		`s3Service: {apiVersion: v1, kind: Service, matchName: {{ .name }}, namespace: {{ .namespace }}}`,
		`{{ with dig "resource" "spec" "clusterIP" "" (index . 0) }}{{ $s3Direct = printf "%s%s" . $s3Port }}{{ end }}`,
		`"bucket_name" "${BUCKET}" "endpoint" $s3Direct`, `"s3" (dict "endpoint" $s3Direct "insecure" $s3Insecure`)
}
