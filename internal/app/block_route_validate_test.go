package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// routeOfferingYAML is an http-route offering whose gateway names a
// service (x-pacto-service).
const routeOfferingYAML = `pactoVersion: "2.6"
service: {name: http-route, version: 1.0.0, offering: http-route}
configurations:
  - {name: provisioning, schema: p.json}
`

// TestValidateFlagsAMissingGateway (cold test r13 B2): pacto validate runs
// the plan's gateway check: a route through a gateway the registry does not
// hold fails the configuration-refs stage with ParameterOutOfRange.
func TestValidateFlagsAMissingGateway(t *testing.T) {
	e := newCatEnv(t, false)
	digest := e.pushFiles(t, e.registry+"/http-route", "1.0.0", map[string][]byte{"pacto.yaml": []byte(routeOfferingYAML),
		"p.json": []byte(`{"type":"object","properties":{"gateway":{"type":"string","x-pacto-service":"gateway"},"host":{"type":"string","x-pacto-allowed":"domains"}}}`)}, e.vendor)
	dir := t.TempDir()
	raw := `pactoVersion: "2.6"
service: {name: pay, version: 1.0.0, owner: {team: payments}}
configurations:
  - {name: web, ref: "oci://` + e.registry + `/http-route:1.0.0@` + digest + `", configuration: provisioning, required: true, values: {gateway: nowhere, host: pay.apps.example.io}}
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
`
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Validate(t.Context(), ValidateOptions{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, st := range r.Stages {
		for _, v := range st.Errors {
			found = found || st.Name == "configuration-refs" && v.Code == "ParameterOutOfRange" && strings.Contains(v.Message, "nowhere")
		}
	}
	if !found {
		t.Fatalf("%+v", r.Stages)
	}
	// The same route added by a plan, with no installation list read, is
	// noted unread at its host (cold test r13 M16).
	c, _ := contract.Parse(strings.NewReader(raw))
	d := revisionDraft{repo: e.registry + "/pay", from: &contract.Bundle{Contract: &contract.Contract{}}, to: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}}
	if n := e.svc.unreadListNotes(t.Context(), d); len(n) != 1 || n[0].Path != "configurations.web.values.host" {
		t.Fatalf("%+v", n)
	}
	// A contract with no route reads no gateway.
	st := []validation.Stage{{Name: "configuration-refs"}}
	e.svc.withRouteGateways(t.Context(), st, &contract.Contract{}, nil, validation.ConfigRefs{})
	if len(st[0].Errors) != 0 {
		t.Fatal(st)
	}
}

// TestRouteGatewaysNeedARoute: a contract with no route reads no gateway.
func TestRouteGatewaysNeedARoute(t *testing.T) {
	st := []validation.Stage{{Name: "configuration-refs"}}
	(&Service{BundleStore: nil}).withRouteGateways(t.Context(), st, &contract.Contract{}, nil, validation.ConfigRefs{})
	NewService(nil, nil).withRouteGateways(t.Context(), st, &contract.Contract{}, nil, validation.ConfigRefs{})
	if len(st[0].Errors) != 0 {
		t.Fatal(st)
	}
}

// TestCheckoutDraftEdges: the drafts folder falls back to the temporary
// directory with no cache directory, a draft that cannot be written is
// refused, and no unread-list note is added once lists were read.
func TestCheckoutDraftEdges(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if !strings.HasPrefix(CheckoutDraftsDir(), os.TempDir()) {
		t.Fatal(CheckoutDraftsDir())
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", file)
	t.Setenv("HOME", file)
	d := revisionDraft{checkout: "./x", files: map[string][]byte{"pacto.yaml": nil}, to: &contract.Bundle{Contract: &contract.Contract{}}}
	if _, err := writeCheckoutDraft(d, block.Plan{IntentDigest: "sha256:0123456789abcdef"}); err == nil {
		t.Fatal("a draft written under a file")
	}
	read := WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Allowed: &validation.AllowedLists{}}})
	if n := NewService(nil, nil).unreadListNotes(read, revisionDraft{}); n != nil {
		t.Fatal(n)
	}
}
