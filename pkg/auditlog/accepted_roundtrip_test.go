package auditlog

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

type dsseSigner struct{}

func (dsseSigner) Sign(_ context.Context, payloadType string, payload []byte) ([]byte, error) {
	return json.Marshal(map[string]any{"mediaType": delivery.BundleMediaType, "dsseEnvelope": map[string]any{
		"payload": payload, "payloadType": payloadType, "signatures": []map[string]any{{"sig": "c2ln"}}}})
}

// TestAcceptedUnknownsRoundTrip: what a person accepted is carried, the same list, from the decision (ApprovalSpec)
// through the signed approval record, its index annotations and the Audit log's event, and into the operation
// record History reads (RecordApproval). What it approved past (a known error budget below its minimum) is carried
// the same way, beside it.
func TestAcceptedUnknownsRoundTrip(t *testing.T) {
	accepts := []delivery.UnknownCheck{{Gate: delivery.StepGateVuln, Check: delivery.GateVulnerabilities}, {Gate: delivery.StepGateBudget, Check: delivery.GateErrorBudget}}
	names := []string{"vuln/" + delivery.GateVulnerabilities, "budget/" + delivery.GateErrorBudget}
	to := "sha256:" + strings.Repeat("b", 64)
	op := delivery.OperationObject{Metadata: delivery.ObjectMeta{Name: "ship", UID: "3b1e"}, Spec: delivery.OperationSpec{IntentDigest: "sha256:aa", Params: delivery.Params{To: to}}}
	op.Status.Plan = &delivery.Plan{Verdicts: []delivery.Verdict{{Gate: delivery.GateErrorBudget, Result: delivery.Fail, Citation: map[string]string{"code": "ErrorBudgetLow"}}}}
	past := []delivery.UnknownCheck{{Gate: delivery.StepGateBudget, Check: delivery.GateErrorBudget}}
	a := delivery.ApprovalSpec{Operation: "ship", OperationUID: "3b1e", IntentDigest: "sha256:aa", Decision: delivery.AcceptUnknown, By: "dana", Accepts: accepts, Note: "the scan lands tomorrow"}
	stage := delivery.RecordStage{Cluster: "6c0d", Namespace: "billing", Name: "payments-prod", UID: "88f1"}
	b, _, err := delivery.SignApproval(t.Context(), dsseSigner{}, delivery.NewApprovalRecord(stage, "sha256:"+strings.Repeat("a", 64), op, a, delivery.ApprovalSigner{Kind: delivery.SignerPerson}, "2026-10-19T10:01:50Z"))
	if err != nil {
		t.Fatal(err)
	}
	opened, _, err := delivery.OpenApproval(b, func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opened.Predicate.Accepted, accepts) || !slices.Equal(opened.Predicate.ApprovedPast, past) {
		t.Fatalf("signed record accepted %v, approved past %v", opened.Predicate.Accepted, opened.Predicate.ApprovedPast)
	}
	d := desc("a1", ociindex.KindDecision, "", "dana", "payments", "", now.Add(-time.Hour))
	for k, v := range deliveryrecord.ApprovalAnnotations(opened) {
		d.Annotations[k] = v
	}
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/approvals": {"a1": d}}}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.Sync(t.Context(), "ghcr.io/acme/approvals"); err != nil {
		t.Fatal(err)
	}
	p, err := Reader{Index: ix, Paths: []string{"ghcr.io/acme/approvals"}}.Read(Filter{}, nil)
	if err != nil || len(p.Events) != 1 {
		t.Fatalf("events %+v %v", p.Events, err)
	}
	e := p.Events[0]
	want := "accepting the unknowns of the vulnerability check gate and of the progressive rollout gate"
	if e.Action != "accept-unknown" || !slices.Equal(e.Accepted, names) || e.AcceptedSaid != want {
		t.Fatalf("event action %q accepted %v said %q", e.Action, e.Accepted, e.AcceptedSaid)
	}
	if !slices.Equal(e.ApprovedPast, []string{"budget/" + delivery.GateErrorBudget}) || e.ApprovedPastSaid != "approving past the failure of the progressive rollout gate" {
		t.Fatalf("event approved past %v said %q", e.ApprovedPast, e.ApprovedPastSaid)
	}
	// W9 cold approver B2: what the person signed reaches the Audit log row whole: the reason, the version digest and
	// each gate as the promoter judged it when they signed
	if e.Note != a.Note || e.To != to || !slices.Equal(e.Gates, []string{"budget/" + delivery.GateErrorBudget + "=Fail"}) ||
		!slices.Equal(e.GatesSaid, []string{"The progressive rollout gate: Fail", "The approval gate: this record is the decision"}) {
		t.Fatalf("event note %q to %q gates %v said %v", e.Note, e.To, e.Gates, e.GatesSaid)
	}
	in := delivery.RecordInput{Operation: op, Approvals: map[string]delivery.ApprovalSpec{"ok": a}}
	in.Operation.Status.Approvals = []delivery.ApprovalRecord{{Name: "ok", By: a.By, Decision: a.Decision, Accepted: a.Accepts, ApprovedPast: delivery.ApprovedPastFor(op.Status, a.Decision)}}
	if got := delivery.NewOperationRecord(in).Predicate.Approvals; len(got) != 1 || !slices.Equal(got[0].Accepted, accepts) || !slices.Equal(got[0].ApprovedPast, past) {
		t.Fatalf("operation record approvals %+v", got)
	}
}

// TestAcceptedWords: a decision that accepted nothing says nothing more; one unknown reads by its gate's one label.
func TestAcceptedWords(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "",
		"vuln/prod-vulns":   "accepting the unknown of the vulnerability check gate (prod-vulns)",
		"waves/pacto.waves": "accepting the unknown of the progressive rollout gate",
		`["impact/pacto.impact","vuln/pacto.advisory"]`: "accepting the unknowns of the impact check gate and of the open vulnerabilities, which no gate judges here",
		"pacto.something":              "accepting the unknown pacto.something",
		`["verify/a","window/freeze"]`: "accepting the unknowns of the verification gate (a) and of the change window gate (freeze)",
	} {
		if got := AcceptedWords(acceptedOf(in)); got != want {
			t.Errorf("AcceptedWords(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestAcceptedSurvivesItsCodecs: a check whose name holds a comma reads back whole from the index annotation
// (delivery.AcceptedAnnotation) and from both export formats, so every surface names the same unknowns the signed
// record names.
func TestAcceptedSurvivesItsCodecs(t *testing.T) {
	accepts := []delivery.UnknownCheck{{Gate: delivery.StepGateVuln, Check: "scan,nightly"}, {Check: "pacto.something"}}
	names := delivery.UnknownNames(accepts)
	if got := acceptedOf(delivery.AcceptedAnnotation(accepts)); !slices.Equal(got, names) {
		t.Fatalf("annotation reads back %q, want %q", got, names)
	}
	for _, format := range []string{FormatNDJSON, FormatCSV} {
		var b strings.Builder
		if err := Write(&b, format, []Event{{Digest: "sha256:a", Verdict: VerdictVerified, Accepted: names, ApprovedPast: names}}); err != nil {
			t.Fatal(err)
		}
		got, err := ReadExport(strings.NewReader(b.String()))
		if err != nil || len(got) != 1 || !slices.Equal(got[0].Accepted, names) || !slices.Equal(got[0].ApprovedPast, names) {
			t.Fatalf("%s export reads back %+v %v, want %q", format, got, err, names)
		}
	}
}

// TestGatesWordsOneRowPerGate (W9 cold approver): the gates an approval names as signed read one row per step gate, as
// the decision page lists them: two checks filed under one gate are one row with the worst result and each check's own,
// never two rows of one label, and a pre-gate no step draws is no row.
func TestGatesWordsOneRowPerGate(t *testing.T) {
	got := GatesWords([]string{"pacto.published=Pass", "pacto.applier=Pass", "impact/pacto.diff=Pass", "impact/pacto.impact=Unknown", "readiness/pacto.readiness=Pass", "verify/smoke=Fail"}, "approved")
	want := []string{"The impact check gate: Unknown", "The readiness minimum gate: Pass", "The verification gate: Fail (smoke Fail)", "The approval gate: this record is the decision"}
	if !slices.Equal(got, want) {
		t.Fatalf("GatesWords = %q, want %q", got, want)
	}
	labels := map[string]bool{}
	for _, g := range got {
		label, _, _ := strings.Cut(g, ":")
		label, _, _ = strings.Cut(label, " (")
		if labels[label] {
			t.Fatalf("two rows read %q", label)
		}
		labels[label] = true
	}
}

// TestRecordWordsNameNoBuiltInCheck (W9 cold approver, the class): no record row says a built-in pacto.* check id, for
// every built-in check under every step gate, accepted, approved past or signed: a person reads the gate's one label.
func TestRecordWordsNameNoBuiltInCheck(t *testing.T) {
	checks := []string{delivery.GateImpact, delivery.GateDiff, delivery.GateReadiness, delivery.GateVulnerabilities, delivery.GateErrorBudget, delivery.GateWaves, delivery.GateContract, delivery.CheckAdvisory}
	gates := []string{delivery.StepGateCheck, delivery.StepGateImpact, delivery.StepGateReadiness, delivery.StepGateVuln, delivery.StepGateBudget, delivery.StepGateWaves, delivery.StepGatePerson, delivery.StepGateVerify}
	for _, c := range checks {
		for _, g := range gates {
			name := g + "/" + c
			said := []string{AcceptedWords([]string{name}), ApprovedPastWords([]string{name})}
			said = append(said, GatesWords([]string{name + "=Pass"}, "approved")...)
			for _, w := range said {
				if strings.Contains(w, "pacto.") {
					t.Errorf("%s reads %q", name, w)
				}
			}
		}
	}
}
