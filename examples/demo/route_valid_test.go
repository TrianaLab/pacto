package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestDemoRouteThroughSharedGatewayIsValid (cold test 11 B2): a route
// through the shared gateway, as the builder writes it, plans and publishes
// a revision whose contract the status calls valid. The same route with a
// visibility of its own in prod (http-route marks visibility contract-tier;
// host is tunable, so environments that share a cluster each serve their
// own) is refused at the review with the validator's code, path and words,
// the ones the status would have shown after the delivery: the review, the
// publish and the status read one validator.
func TestDemoRouteThroughSharedGatewayIsValid(t *testing.T) {
	const svc, name = "payments-webhooks", "http-route-edge-gateway-api"
	h, w := reachDemo(t)
	route := map[string]any{"name": name, "ref": routeRef(t, w.fold.cur.Load()), "required": true,
		"values": map[string]any{"host": svc + ".apps.example.io", "visibility": "public", "gateway": "edge-gateway", "interface": "api"}}
	perEnv := dashboard.BlockChangeInput{Kind: "service", Name: svc, Origin: "canvas", Edit: map[string]any{
		"add_configuration_refs": []any{route},
		"add_environments":       []any{map[string]any{"name": "prod", "file": "environments/prod.yaml"}},
		"set_environment_values": []any{map[string]any{"environment": "prod", "configuration": name, "values": map[string]any{"visibility": "internal"}}},
	}}
	body, _ := json.Marshal(perEnv)
	req := httptest.NewRequest(http.MethodPost, "/api/block/plan", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "browser-demo")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var refused struct{ Code, Path, Message string }
	_ = json.Unmarshal(rec.Body.Bytes(), &refused)
	if rec.Code == http.StatusOK || refused.Code != "TierNotTunable" || refused.Path != "environments[0].file" ||
		!strings.HasPrefix(refused.Message, "T"+validation.InvalidAt(svc, refused.Path, "environment prod: "+name+".visibility is contract-tier")[1:]) {
		t.Fatalf("a visibility of its own in prod: %d %s", rec.Code, rec.Body)
	}

	// test and prod share a cluster: the host is written once and prod sets its own (R16-08)
	once := dashboard.BlockChangeInput{Kind: "service", Name: svc, Origin: "canvas", Edit: withHostPerEnvironment(map[string]any{"add_configuration_refs": []any{route}}, name, svc+".apps.example.io", svc+"-prod.apps.example.io")}
	publishChange(t, h, once)
	d := serviceDetail(t, h, svc)
	q := w.fold.cur.Load()
	st := q.StatusOf(fleet.KindRevision, d.PublishedRevision.Key)
	if p := st.Parts[0]; p.Name != fleet.PartContract || p.State != "ok" {
		t.Fatalf("the published route's contract: %+v", p)
	}
}

// TestDemoContractGateReadsTheFleetsValidity (cold test 11 B2): the Pacto
// evaluation the contract gate reads carries each error the fleet recorded
// on the revision, in the status's words, so a revision the status calls
// invalid never passes the gate; a valid one or one Pacto does not hold
// carries none.
func TestDemoContractGateReadsTheFleetsValidity(t *testing.T) {
	A, B := strings.Repeat("a", 64), strings.Repeat("b", 64)
	ref := "oci://reg.io/pay@sha256:" + A
	bad := &fleet.ContractRevision{ResolvedRef: ref, Contract: &contract.Contract{Service: contract.Service{Name: "pay"}},
		Validation: []finding.Finding{{Severity: finding.SeverityWarning, Message: "w"}, {Code: "TierNotTunable", Severity: finding.SeverityError, ContractPath: "environments[0].file", Message: "environment prod: web.host is contract-tier"}}}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{fleet.RevisionKey("pay@sha256:" + A): bad,
		fleet.RevisionKey("ok@sha256:" + B): {ResolvedRef: "oci://reg.io/ok@sha256:" + B, Valid: true}}})
	got := invalidAt(q, ref)
	if len(got) != 1 || got[0].Code != "TierNotTunable" || got[0].Message != validation.InvalidAt("pay", "environments[0].file", "environment prod: web.host is contract-tier") {
		t.Fatalf("invalid = %+v", got)
	}
	if invalidAt(q, "oci://reg.io/ok@sha256:"+B) != nil || invalidAt(nil, ref) != nil || invalidAt(q, "") != nil {
		t.Fatal("a valid revision, no fleet or no ref carries an error")
	}
}
