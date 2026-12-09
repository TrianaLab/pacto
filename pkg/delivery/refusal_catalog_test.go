package delivery

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestOpenRefusalAcceptsPreCatalogRecord: refusal records signed before the
// catalog still open, and read as catalog refusals.
func TestOpenRefusalAcceptsPreCatalogRecord(t *testing.T) {
	b, err := os.ReadFile("testdata/publish-refusal-v1.bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	st, _, err := OpenRefusal(b, func([]byte) error { return nil })
	if err != nil || st.Predicate.Service != "payments" || st.Predicate.RequiredBump != "major" {
		t.Fatalf("publish refusal: %+v %v", st, err)
	}
	b, err = os.ReadFile("testdata/apply-refusal-v1-precatalog.bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	ast, _, err := OpenApplyRefusal(b, func([]byte) error { return nil })
	if r := ast.Predicate.Refusal(); err != nil || ast.Predicate.Code != "" || r.Code != refusal.ManifestRefused || r.Path != "prod/prod" {
		t.Fatalf("apply refusal: %+v %v", ast, err)
	}
}

// TestApplyRefusalWireUnchanged: the retyped code marshals as before.
func TestApplyRefusalWireUnchanged(t *testing.T) {
	a := ApplyRefusal{Service: ServiceRef{Name: "payments", Domain: "pay"}, Stage: "prod", Namespace: "prod", Version: "2.4.3", Digest: "sha256:to",
		Refused: []string{"Bucket x is raw infrastructure"}, Code: refusal.RawInfraInArtifact, Message: "the version carries raw infrastructure",
		Record: "rec", Operation: "p1", At: "2026-11-22T10:00:00Z"}
	got, _ := json.Marshal(a)
	want := `{"service":{"domain":"pay","name":"payments"},"stage":"prod","namespace":"prod","version":"2.4.3","digest":"sha256:to",` +
		`"refused":["Bucket x is raw infrastructure"],"code":"RawInfraInArtifact","message":"the version carries raw infrastructure",` +
		`"record":"rec","operation":"p1","at":"2026-11-22T10:00:00Z"}`
	if string(got) != want {
		t.Fatalf("wire:\n%s\nwant\n%s", got, want)
	}
}

// TestApplyRefusalEmptyCodeIsManifestRefused: a record citing no code reads
// as ManifestRefused, a catalog code as itself and an unknown one verbatim.
func TestApplyRefusalEmptyCodeIsManifestRefused(t *testing.T) {
	a := ApplyRefusal{Service: ServiceRef{Name: "payments"}, Stage: "prod", Namespace: "team", Version: "2.4.3", Message: "refused"}
	if r := a.Refusal(); r.Code != refusal.ManifestRefused || r.Path != "team/prod" || r.Subject != "payments 2.4.3" || r.CLI == "" {
		t.Fatalf("empty code: %+v", r)
	}
	a.Code = refusal.RawInfraInArtifact
	if r := a.Refusal(); r.Code != refusal.RawInfraInArtifact {
		t.Fatalf("catalog code: %+v", r)
	}
	op := manifestsRejected("Namespace x is cluster-scoped")
	op.Status.Verdicts[1].Citation["code"] = "NamespaceNotOwnedV9"
	got, _ := ApplyRefusalOf(ServiceRef{Name: "payments"}, op)
	if r := got.Refusal(); r.Code != "NamespaceNotOwnedV9" || !strings.Contains(r.Message, refusal.CatalogVersion) {
		t.Fatalf("uncatalogued code: %+v", r)
	}
}

// TestManifestsGateCitesCatalogCode: a manifests refusal cites
// ManifestRefused, raw infrastructure RawInfraInArtifact.
func TestManifestsGateCitesCatalogCode(t *testing.T) {
	v := ManifestInspection{Total: 1, Refused: []string{"Namespace x is cluster-scoped"}}.Verdict()
	if v.Result != Fail || v.Citation["code"] != string(refusal.ManifestRefused) {
		t.Fatalf("refused: %+v", v)
	}
	v = ManifestInspection{Total: 1, Infra: []string{"Bucket b"}, RefuseInfra: true}.Verdict()
	if v.Result != Fail || v.Citation["code"] != string(refusal.RawInfraInArtifact) {
		t.Fatalf("raw infrastructure: %+v", v)
	}
	if v := (ManifestInspection{Total: 1}).Verdict(); v.Citation["code"] != "" {
		t.Fatalf("a pass cites a code: %+v", v)
	}
}

// TestParameterRefusalCitesCatalogCode: each parameter-space code is the
// catalog's, with its next step; other codes refuse nothing.
func TestParameterRefusalCitesCatalogCode(t *testing.T) {
	for _, c := range []refusal.Code{refusal.TierNotTunable, refusal.ParameterOutOfRange, refusal.ParameterNotDeclared, refusal.ClassNotOffered,
		refusal.ParameterRequired, refusal.ParameterSensitive} {
		e, _ := refusal.Lookup(c)
		if got, next, ok := parameterRefusal([]string{"ENVIRONMENT_VALUES_INVALID", string(c)}); !ok || got != string(c) || next != e.Next {
			t.Errorf("%s: %q %q %v", c, got, next, ok)
		}
	}
	if got, _, ok := parameterRefusal([]string{"ENVIRONMENT_VALUES_INVALID", string(refusal.OfferingAcceptanceUnknown)}); ok || got != "" {
		t.Errorf("a code outside the parameter space refused it: %q", got)
	}
	// Every code is cited once, in order, with every next step.
	in := []string{string(refusal.ParameterOutOfRange), string(refusal.TierNotTunable), string(refusal.ParameterOutOfRange)}
	out, _ := refusal.Lookup(refusal.ParameterOutOfRange)
	tier, _ := refusal.Lookup(refusal.TierNotTunable)
	if got, next, ok := parameterRefusal(in); !ok || got != "ParameterOutOfRange,TierNotTunable" || next != out.Next+"; "+tier.Next {
		t.Errorf("got %q %q %v", got, next, ok)
	}
}

// TestProvisionRefusalCodesAreCatalog: a provision refusal reads its cited
// codes as catalog codes (an unknown one verbatim), one refusal each, with
// its next step.
func TestProvisionRefusalCodesAreCatalog(t *testing.T) {
	op := OperationObject{Metadata: ObjectMeta{Name: "prov", Namespace: "team"}, Spec: OperationSpec{Type: TypeProvision, Stage: "s"},
		Status: OperationStatus{Outcome: Rejected, Verdicts: []Verdict{
			{Gate: GateParameters, Result: Fail, Message: "too big", Citation: map[string]string{"code": "ParameterOutOfRange,FutureCode", "next": "lower it"}},
			{Gate: GateOffering, Result: Fail, Message: "not accepted", Citation: map[string]string{"code": string(refusal.ParameterOutOfRange)}}}}}
	r, ok := ProvisionRefusalOf(ServiceRef{Name: "invoices"}, op)
	if !ok || !slices.Equal(r.Codes, []refusal.Code{refusal.ParameterOutOfRange, "FutureCode"}) {
		t.Fatalf("codes: %+v", r.Codes)
	}
	rs := r.Refusals()
	if len(rs) != 2 || rs[0].Code != refusal.ParameterOutOfRange || rs[0].Path != "team/s" || rs[0].CLI != "lower it" ||
		rs[1].Code != "FutureCode" || !strings.Contains(rs[1].Message, refusal.CatalogVersion) {
		t.Fatalf("refusals: %+v", rs)
	}
	r.Next = ""
	if rs := r.Refusals(); rs[0].CLI != refusal.New(refusal.ParameterOutOfRange, "x", "").CLI {
		t.Fatalf("catalog next step: %+v", rs[0])
	}
}

// TestRefusalOfVersionRule: the version rule's refusal names the smallest
// version the bump allows and its publish as the next step.
func TestRefusalOfVersionRule(t *testing.T) {
	r := PublishRefusal{Service: "payments", Version: "1.4.3", Baseline: "1.4.2", RequiredBump: "major", Message: "needs a major bump"}.Refusal()
	if r.Code != refusal.VersionBumpRequired || r.Path != "service.version" || r.Closest != "2.0.0" || r.Subject != "payments 1.4.3" ||
		r.CLI != "pacto publish --set service.version=2.0.0" || r.MCP != "pacto_publish_plan" {
		t.Fatalf("refusal: %+v", r)
	}
	// A baseline that is no semver names no closest version.
	if r := (PublishRefusal{Baseline: "latest", RequiredBump: "major"}).Refusal(); r.Closest != "" || r.CLI == "" {
		t.Fatalf("no semver baseline: %+v", r)
	}
}
