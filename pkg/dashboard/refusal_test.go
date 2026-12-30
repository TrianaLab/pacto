package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// publishedEnum is the enum of component's code property in the exported
// OpenAPI.
func publishedEnum(t *testing.T, component string) []string {
	t.Helper()
	raw, err := ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	var s struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Enum        []string `json:"enum"`
			Description string   `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc.Components.Schemas[component], &s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Properties["code"].Description, refusal.CatalogVersion) {
		t.Errorf("%s.code does not name the catalog: %q", component, s.Properties["code"].Description)
	}
	if component == "AcceptRefusal" && !slices.Contains(s.Required, "command") {
		t.Errorf("AcceptRefusal.command is no longer required: %v", s.Required)
	}
	return s.Properties["code"].Enum
}

func TestOpenAPIRefusalEnumIsCatalog(t *testing.T) {
	var all []string
	for _, e := range refusal.Catalog() {
		if e.Family != refusal.FamilyInfo { // a note is never a refusal
			all = append(all, string(e.Code))
		}
	}
	for _, c := range []string{"AcceptRefusal", "CreateServiceRefusal", "PublishRefusal"} {
		if got := publishedEnum(t, c); !slices.Equal(got, all) {
			t.Errorf("%s.code enum has %d codes, the catalog %d", c, len(got), len(all))
		}
	}
	declare := slices.DeleteFunc(slices.Clone(all), func(c string) bool { return slices.Contains(pullRequestCodes, refusal.Code(c)) })
	if got := publishedEnum(t, "DeclareRefusal"); !slices.Equal(got, declare) || len(got) != len(all)-6 {
		t.Errorf("DeclareRefusal.code enum has %d codes, want the catalog minus the 6 pull request codes (%d)", len(got), len(declare))
	}
	// A host that registered none of them names every missing component.
	err := publishRefusalCatalog(humago.New(http.NewServeMux(), APIConfig()))
	if err == nil || !strings.Contains(err.Error(), "[AcceptRefusal CreateServiceRefusal DeclareRefusal PublishRefusal]") {
		t.Errorf("err = %v", err)
	}
}

// jsonKeys is v as JSON keys and values.
func jsonKeys(v any) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// TestDashboardRefusalKeepsCommandAndDetail: every dashboard refusal keeps
// its released key beside the catalog field it repeats.
func TestDashboardRefusalKeepsCommandAndDetail(t *testing.T) {
	d := jsonKeys(Refused(refusal.New(refusal.NotAllowed, RequestPath, "no").WithCLI("pacto block plan service --start workload:cart")))
	a := jsonKeys(AcceptRefused(refusal.New(refusal.AcceptNothingProposed, "service", "nothing")))
	c := jsonKeys(CreateRefused(refusal.New(refusal.ParameterOutOfRange, "configurations[db].values.storageGi", "too big").WithClosest("1000")))
	e := jsonKeys(RefuseAt(http.StatusConflict, refusal.PlanStale, "intentDigest", "moved"))
	for _, k := range []struct {
		name      string
		got, want any
	}{
		{"declare cli", d["cli"], "pacto block plan service --start workload:cart"}, {"declare command", d["command"], "pacto block plan service --start workload:cart"}, {"declare path", d["path"], RequestPath},
		{"accept command", a["command"], a["cli"]}, {"create path", c["path"], "configurations[db].values.storageGi"},
		{"create field", c["field"], c["path"]}, {"create closest", c["closest"], "1000"},
		{"delivery detail", e["detail"], "Moved."}, {"delivery message", e["message"], "Moved."},
		{"delivery status", e["status"], float64(http.StatusConflict)}, {"delivery path", e["path"], "intentDigest"},
	} {
		if k.got != k.want {
			t.Errorf("%s = %v, want %v", k.name, k.got, k.want)
		}
	}
	if a["cli"] == "" || e["cli"] == "" {
		t.Errorf("no next step: %v %v", a, e)
	}
}

func TestPublishRefusalRowsCarryNext(t *testing.T) {
	r := refusal.New(refusal.ManifestRefused, "prod/pay-agent", "cluster-scoped")
	row := PublishRefusal{Service: "pay-agent", Check: "manifests", Reason: "cluster-scoped"}.Next(r)
	if row.Code != refusal.ManifestRefused || row.CLI != r.CLI || row.MCP != r.MCP || row.CLI == "" || row.Reason != "cluster-scoped" {
		t.Errorf("row %+v", row)
	}
	// A code a newer Pacto recorded stays as written, with its family's next step.
	row = PublishRefusal{Check: "manifests"}.Next(refusal.Recorded("FutureCode", refusal.FamilyApply, "prod/x", "why"))
	if row.Code != "FutureCode" || row.CLI == "" {
		t.Errorf("uncatalogued row %+v", row)
	}
}

// TestMemberRefused: a promote the member's gates rejected is Refused and
// points at the member's own explain; any other answer keeps the member's code.
func TestMemberRefused(t *testing.T) {
	o := delivery.RequestOutcome{State: delivery.RequestConcluded, Outcome: delivery.Rejected,
		Operation: &delivery.RequestedOperation{Namespace: "billing", Name: "billing-prod-req-1"}}
	r := MemberRefused(o, "eu-1", "no signature")
	if r.Code != refusal.Refused || r.Message != "The member's Operation ended Rejected: no signature." || !strings.Contains(r.CLI, "on eu-1, read why: pacto delivery explain billing-prod-req-1 --namespace billing") {
		t.Errorf("concluded %+v", r)
	}
	o.Operation = nil
	if r := MemberRefused(o, "eu-1", "x"); r.Code != refusal.Refused || strings.Contains(r.CLI, "eu-1") {
		t.Errorf("no operation %+v", r)
	}
	if r := MemberRefused(delivery.RequestOutcome{State: delivery.RequestRefused, Code: string(refusal.ClusterRefused)}, "eu-1", "x"); r.Code != refusal.ClusterRefused {
		t.Errorf("refused %+v", r)
	}
}

// TestClosestRespectsRestrict: a restricted caller asking to declare a
// service hidden from them reads no name of it anywhere in the refusal.
func TestClosestRespectsRestrict(t *testing.T) {
	d := &fakeDeclarer{write: true}
	hideAll := func(_ context.Context, q *fleet.Query) (*fleet.Query, error) {
		return q.Restrict(func(_, _ string) bool { return false }, nil), nil
	}
	base := declareServer(t, viewerAuth(false, AuthState{SignedIn: true}), hideAll, d)
	// A near miss of the hidden cart.
	code, out := call(t, http.MethodPost, base+"/api/fleet/declare", map[string]string{"serviceKey": "crat"})
	raw, _ := json.Marshal(out)
	if code != http.StatusNotFound || strings.Contains(string(raw), cartName) || out["closest"] != nil {
		t.Errorf("%d %s", code, raw)
	}
}
