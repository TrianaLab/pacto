package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

const otelComposition = "adapters/observability/otel-collector/crossplane/composition-observability-otel-collector.yaml"

// observabilityCodes are the codes the observability core gives values.
func observabilityCodes(t *testing.T, values map[string]any) []string {
	t.Helper()
	var codes []string
	for _, f := range validation.BlockFindings(readJSON(t, filepath.Join(tree, "interfaces/observability/configuration/provisioning.schema.json")), values, nil, nil, nil) {
		codes = append(codes, string(f.Code))
	}
	return codes
}

// TestObservabilityBackendIsAUseWithFills: backend names a stack by what it
// serves, and fills endpoint from the stack's endpoints.otlp; endpoint and
// backend are one or the other, and one of them is required.
func TestObservabilityBackendIsAUseWithFills(t *testing.T) {
	slots := schemax.Slots(readJSON(t, filepath.Join(tree, "interfaces/observability/configuration/provisioning.schema.json")))
	want := []schemax.Slot{{Path: "backend", Kind: schemax.SlotUse, Serves: "otlp", Fills: map[string]string{"endpoint": "endpoints.otlp"}}}
	if len(slots) != 1 || slots[0].Path != want[0].Path || slots[0].Kind != want[0].Kind || slots[0].Serves != want[0].Serves || !reflect.DeepEqual(slots[0].Fills, want[0].Fills) {
		t.Fatalf("slots %+v", slots)
	}
	if v := treeContract(t, "interfaces/observability").Service.Version; v != "1.1.0" {
		t.Fatalf("observability interface %s", v)
	}
	ok := map[string]any{"backend": "obs-platform@ops", "auth": map[string]any{"mode": "workloadIdentity"}, "samplingRatio": 0.2}
	if got := observabilityCodes(t, ok); got != nil {
		t.Fatalf("a backend: %v", got)
	}
	for name, values := range map[string]map[string]any{
		"both":       {"backend": "obs-platform", "endpoint": "https://otlp.example.io"},
		"a version":  {"backend": "obs-platform@1.2.0"},
		"a mode":     {"backend": "obs-platform", "auth": map[string]any{"mode": "anonymous"}},
		"a wildcard": {"backend": "obs-*"},
	} {
		if got := observabilityCodes(t, values); !slices.Equal(got, []string{string(refusal.ParameterOutOfRange)}) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := observabilityCodes(t, map[string]any{"samplingRatio": 0.2}); !slices.Equal(got, []string{string(refusal.ParameterRequired)}) {
		t.Errorf("neither endpoint nor backend: %v", got)
	}
}

// TestObservabilityEndpointStillWorks: values shaped for 1.0.0 validate on
// 1.1.0, and the offering vendors the core byte for byte.
func TestObservabilityEndpointStillWorks(t *testing.T) {
	for _, values := range []map[string]any{
		{"endpoint": "https://otlp.example.io"},
		{"exporter": "prometheusRemoteWrite", "endpoint": "https://prom.example.io/api/v1/write", "headersRef": "prom-auth", "samplingRatio": 0.5},
	} {
		if got := observabilityCodes(t, values); got != nil {
			t.Errorf("%v: %v", values, got)
		}
	}
	local, _ := os.ReadFile(filepath.Join(tree, "offerings/observability/configuration/provisioning.schema.json"))
	canonical, _ := os.ReadFile(filepath.Join(tree, "interfaces/observability/configuration/provisioning.schema.json"))
	if r := validation.CheckVendoredCore(local, canonical, "configuration/provisioning.schema.json"); r != nil || len(local) == 0 {
		t.Fatalf("vendored core: %v", r)
	}
	if c := treeContract(t, "offerings/observability"); c.Service.Version != "2.1.0" || c.Service.Implements.Ref != "oci://ghcr.io/trianalab/pacto/catalog/interfaces/observability:1.1.0" {
		t.Fatalf("offering %s implements %+v", c.Service.Version, c.Service.Implements)
	}
}

// TestOtelCollectorMountsProjectedToken: with workload identity the
// collector runs as the ServiceAccount Pacto names, mounts a projected
// token whose audience is the endpoint's host and sends it as a bearer
// token on its gRPC export.
func TestOtelCollectorMountsProjectedToken(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, otelComposition))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		`$identity := and (eq (toString $auth.mode) "workloadIdentity") $auth.serviceAccount`,
		`$audience := first (splitList ":" (urlParse (toString $spec.endpoint)).host)`,
		`serviceAccount: {{ $auth.serviceAccount }}`,
		`serviceAccountToken: {path: token, audience: {{ $audience | quote }}, expirationSeconds: 3600}`,
		`bearertokenauth: {filename: /var/run/secrets/pacto/ingest/token}`,
		`auth: {authenticator: bearertokenauth}`,
		`extensions: [bearertokenauth]`,
		// A backend behind a private CA: the exporter trusts the ca.crt of extensions.otelCollector.caConfigMap.
		`$ca := dig "extensions" "otelCollector" "caConfigMap" "" $spec`,
		`- {name: backend-ca, configMap: {name: {{ . }}, items: [{key: ca.crt, path: ca.crt}]}}`,
		`tls: {ca_file: /etc/pacto/backend-ca/ca.crt}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Composition lacks %s", want)
		}
	}
	if c := treeContract(t, "adapters/observability/otel-collector"); c.Service.Version != "1.1.0" || c.Service.Implements.Ref != "oci://ghcr.io/trianalab/pacto/catalog/interfaces/observability:1.1.0" {
		t.Fatalf("adapter %s implements %+v", c.Service.Version, c.Service.Implements)
	}
}

// svcAddress is an in-cluster Service address in a Composition.
var svcAddress = regexp.MustCompile(`\.svc[:"/]`)

// TestNoInClusterShortcutForSameClusterCollector: every environment kind
// is one case: the collector exports only to the endpoint the stack
// reports (its ingest route), never to an in-cluster address, and the
// stack trusts collectors by (cluster, subject) whatever cluster they run
// on.
func TestNoInClusterShortcutForSameClusterCollector(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(tree, otelComposition))
	if err != nil {
		t.Fatal(err)
	}
	exporters := string(raw)[strings.Index(string(raw), "exporters:"):strings.Index(string(raw), "service:\n")]
	if svcAddress.MatchString(exporters) || strings.Count(exporters, "endpoint: {{ $spec.endpoint | quote }}") != 2 {
		t.Errorf("the exporters send elsewhere than the endpoint:\n%s", exporters)
	}
	lgtm, _ := os.ReadFile(filepath.Join(tree, lgtmComposition))
	if strings.Contains(string(lgtm), "$ingestCluster") || strings.Contains(string(lgtm), "sameCluster") {
		t.Error("the ingest special-cases collectors on its own cluster")
	}
}
