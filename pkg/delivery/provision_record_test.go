package delivery

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	pgDigest = "sha256:4b2a000000000000000000000000000000000000000000000000000000000000"
	c1Digest = "sha256:7c1e000000000000000000000000000000000000000000000000000000000000"
)

// provisioned is a provision of invoices to the revision to that concluded
// outcome, its plan the one to asks for in staging over nothing.
func provisioned(t *testing.T, to Revision, outcome Outcome) OperationObject {
	t.Helper()
	plan := planProvision(Revision{}, to, nil)
	return OperationObject{Metadata: ObjectMeta{Name: "invoices-staging-provision-0123456789", Namespace: "team-billing"},
		Spec: OperationSpec{Type: TypeProvision, Stage: "invoices-staging", Facet: FacetProvision,
			Params: Params{To: to.ContractRef, PlanDigest: ProvisionPlanDigest(plan.Changes)}},
		Status: OperationStatus{Phase: PhaseConcluded, Outcome: outcome, Plan: &Plan{Provision: &plan}, Times: Times{Finished: "2026-11-26T10:00:00Z"}}}
}

func invoicesRevision() Revision {
	return consumer(c1Digest, "database:\n  storageGi: 20\n", offeringRef(pgDigest, pgSchema, true))
}

func TestProvisionIntentRoundTrip(t *testing.T) {
	svc := ServiceRef{Name: "invoices", Domain: "billing"}
	to := invoicesRevision()
	op := provisioned(t, to, Succeeded)
	p, err := ProvisionIntentOf("cid", svc, op, to, "")
	if err != nil {
		t.Fatal(err)
	}
	assertInvoicesIntent(t, p, svc, to, op)
	if err := p.Verify(); err != nil {
		t.Fatal(err)
	}
	p.Seq, p.Record = 3, "rec-id"
	assertIntentSignsAndOpens(t, p)
}

// assertInvoicesIntent checks p is the intent of op provisioning svc to to.
func assertInvoicesIntent(t *testing.T, p ProvisionIntent, svc ServiceRef, to Revision, op OperationObject) {
	t.Helper()
	if p.Cluster != "cid" || p.Stage != "invoices-staging" || p.Namespace != "team-billing" || p.Environment != "staging" || p.Service != svc ||
		p.Revision != to.ContractRef || p.Operation != op.Metadata.Name || p.At != "2026-11-26T10:00:00Z" || len(p.Changes) != 1 {
		t.Fatalf("intent %+v", p)
	}
	if c := p.Changes[0]; c.Action != ProvisionCreate || c.OfferingDigest != pgDigest || fmt.Sprint(c.Values["storageGi"]) != "20" || c.Values["class"] != "small" {
		t.Fatalf("change %+v", c)
	}
}

// assertIntentSignsAndOpens checks p (Seq 3, Record rec-id) signs into a
// statement that opens only when its signer is trusted.
func assertIntentSignsAndOpens(t *testing.T, p ProvisionIntent) {
	t.Helper()
	st := NewProvisionIntentStatement(p)
	if len(st.Subject) != 1 || st.Subject[0].Name != "contract" || st.Subject[0].Digest["sha256"] != strings.TrimPrefix(c1Digest, "sha256:") {
		t.Fatalf("statement %+v", st)
	}
	b, id, err := SignProvisionIntent(t.Context(), plainSigner{}, st)
	if err != nil {
		t.Fatal(err)
	}
	var stream string
	var seq int64
	got, gotID, err := OpenProvisionIntent(b, func(s string, n int64, _ []byte) error { stream, seq = s, n; return nil })
	if err != nil || gotID != id || got.Predicate.Record != "rec-id" || got.Predicate.Changes[0].Values["storageGi"] != float64(20) {
		t.Fatalf("open %+v %s %v", got, gotID, err)
	}
	if stream != "provisions/cid" || seq != 3 {
		t.Fatalf("verified as %s at %d", stream, seq)
	}
	if _, _, err := OpenProvisionIntent(b, func(string, int64, []byte) error { return errors.New("untrusted") }); err == nil {
		t.Fatal("an untrusted intent opened")
	}
	if _, _, err := OpenProvisionIntent([]byte("nope"), accept); err == nil {
		t.Fatal("garbage opened")
	}
}

func TestOpenProvisionIntentRejectsOtherPredicate(t *testing.T) {
	r := ProvisionRefusal{Service: ServiceRef{Name: "invoices"}, Codes: []refusal.Code{"x"}}
	b, _, _ := SignProvisionRefusal(t.Context(), plainSigner{}, NewProvisionRefusalStatement(r))
	if _, _, err := OpenProvisionIntent(b, accept); err == nil {
		t.Fatal("a provision refusal opened as an intent")
	}
	to := invoicesRevision()
	p, _ := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, provisioned(t, to, Succeeded), to, "")
	b, _, _ = SignProvisionIntent(t.Context(), plainSigner{}, NewProvisionIntentStatement(p))
	if _, _, err := OpenProvisionRefusal(b, func([]byte) error { return nil }); err == nil {
		t.Fatal("an intent opened as a provision refusal")
	}
}

func TestProvisionIntentVerifyRejectsChangedChanges(t *testing.T) {
	to := invoicesRevision()
	p, _ := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, provisioned(t, to, Succeeded), to, "")
	p.Changes[0].Class = "large"
	if err := p.Verify(); err == nil || !strings.Contains(err.Error(), "plan digest") {
		t.Fatalf("a changed class verified: %v", err)
	}
	b, _, _ := SignProvisionIntent(t.Context(), plainSigner{}, NewProvisionIntentStatement(p))
	if _, _, err := OpenProvisionIntent(b, accept); err == nil {
		t.Fatal("an intent whose changes miss its digest opened")
	}
	if err := (ProvisionIntent{}).Verify(); err == nil {
		t.Fatal("an empty intent verified")
	}
	p.Changes = make([]ProvisionIntentChange, MaxProvisionChanges+1)
	if err := p.Verify(); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("an oversized intent verified: %v", err)
	}
}

// TestProvisionIntentOfRefusesUnapprovedValues: no intent carries changes
// other than the approved ones, nor values the revision no longer renders
// as planned.
func TestProvisionIntentOfRefusesUnapprovedValues(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	to := invoicesRevision()
	op := provisioned(t, to, Succeeded)
	op.Spec.Params.PlanDigest = "sha256:other"
	if _, err := ProvisionIntentOf("cid", svc, op, to, ""); err == nil || !strings.Contains(err.Error(), "approved for") {
		t.Fatalf("another digest: %v", err)
	}
	op = provisioned(t, to, Succeeded)
	op.Status.Plan = nil
	if _, err := ProvisionIntentOf("cid", svc, op, to, ""); err == nil {
		t.Fatal("no plan made an intent")
	}
	op = provisioned(t, to, Succeeded)
	larger := consumer(c1Digest, "database:\n  class: large\n", offeringRef(pgDigest, pgSchema, true))
	if _, err := ProvisionIntentOf("cid", svc, op, larger, ""); err == nil || !strings.Contains(err.Error(), "as planned") {
		t.Fatalf("another class: %v", err)
	}
	if _, err := ProvisionIntentOf("cid", svc, op, Revision{Digest: c1Digest, Err: "unreadable"}, ""); err == nil {
		t.Fatal("an unreadable revision made an intent")
	}
	// A delete renders nothing: the retiring environment's intent needs no
	// revision.
	del := provisioned(t, to, Succeeded)
	plan := planProvision(to, Revision{}, nil)
	del.Spec.Params = Params{From: to.ContractRef, PlanDigest: ProvisionPlanDigest(plan.Changes)}
	del.Status.Plan.Provision = &plan
	p, err := ProvisionIntentOf("cid", svc, del, Revision{}, "")
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Action != ProvisionDelete || p.Changes[0].Values != nil || p.Revision != "" {
		t.Fatalf("delete intent %+v %v", p, err)
	}
	if st := NewProvisionIntentStatement(p); len(st.Subject) != 0 {
		t.Fatalf("no revision, no subject: %+v", st.Subject)
	}
}

// failedProvision is op rejected by pacto.parameters and pacto.offering.
func failedProvision(t *testing.T) OperationObject {
	t.Helper()
	op := provisioned(t, invoicesRevision(), Rejected)
	op.Status.Message = "a gate refused it"
	op.Status.Verdicts = []Verdict{
		{Gate: GateProvisionTarget, Result: Pass},
		{Gate: GateOffering, Result: Fail, Message: "postgresql is not accepted", Citation: map[string]string{"code": string(refusal.OfferingNotAccepted), "next": "pacto block plan offering/<name> --start inferred:<ref>"}},
		{Gate: GateParameters, Result: Fail, Message: "storageGi out of range", Citation: map[string]string{"code": "ParameterOutOfRange,TierNotTunable", "next": "pacto check"}},
		{Gate: GateDestructive, Result: Unknown, Citation: map[string]string{"code": string(refusal.DestructiveNeedsPerson)}},
	}
	return op
}

func TestProvisionRefusalOfRejected(t *testing.T) {
	svc := ServiceRef{Name: "invoices", Domain: "billing"}
	op := failedProvision(t)
	r, ok := ProvisionRefusalOf(svc, op)
	want := ProvisionRefusal{Service: svc, Stage: "invoices-staging", Namespace: "team-billing", Environment: "staging", Revision: op.Spec.Params.To,
		Codes:   []refusal.Code{refusal.OfferingNotAccepted, refusal.ParameterOutOfRange, refusal.TierNotTunable},
		Refused: []string{GateOffering + ": postgresql is not accepted", GateParameters + ": storageGi out of range"},
		Next:    "pacto block plan offering/<name> --start inferred:<ref>; pacto check", Message: "a gate refused it", Operation: op.Metadata.Name, At: "2026-11-26T10:00:00Z"}
	if !ok || !reflect.DeepEqual(r, want) {
		t.Fatalf("refusal %+v %v", r, ok)
	}
	r.Record = "rec"
	b, id, err := SignProvisionRefusal(t.Context(), plainSigner{}, NewProvisionRefusalStatement(r))
	if err != nil {
		t.Fatal(err)
	}
	got, gotID, err := OpenProvisionRefusal(b, func([]byte) error { return nil })
	if err != nil || gotID != id || !reflect.DeepEqual(got.Predicate, r) {
		t.Fatalf("open %+v %v", got, err)
	}
	if _, _, err := OpenProvisionRefusal(b, func([]byte) error { return errors.New("untrusted") }); err == nil {
		t.Fatal("an untrusted refusal opened")
	}
	if _, _, err := OpenProvisionRefusal([]byte("nope"), func([]byte) error { return nil }); err == nil {
		t.Fatal("garbage opened")
	}
	// With no plan, the environment is the Stage's.
	op.Status.Plan, op.Status.Policy = nil, &StageSpec{Environment: "staging"}
	if r, ok := ProvisionRefusalOf(svc, op); !ok || r.Environment != "staging" {
		t.Fatalf("no plan: %+v", r)
	}
}

func TestProvisionRefusalOfIgnoresHeld(t *testing.T) {
	svc := ServiceRef{Name: "invoices"}
	for name, edit := range map[string]func(*OperationObject){
		"held":            func(o *OperationObject) { o.Status.Outcome, o.Status.Phase = "", PhaseHeld },
		"succeeded":       func(o *OperationObject) { o.Status.Outcome = Succeeded },
		"a promote":       func(o *OperationObject) { o.Spec.Type = TypePromote },
		"a person reject": func(o *OperationObject) { o.Status.Verdicts = nil },
		"unknown only":    func(o *OperationObject) { o.Status.Verdicts = o.Status.Verdicts[3:] },
	} {
		o := failedProvision(t)
		edit(&o)
		if _, ok := ProvisionRefusalOf(svc, o); ok {
			t.Fatalf("%s: refused", name)
		}
	}
}

func TestProvisionStreams(t *testing.T) {
	if s := ProvisionIntentStream("a/b"); s != "provisions/a%2Fb" {
		t.Fatalf("intent stream %s", s)
	}
	if s := ProvisionRefusalStream(ServiceRef{Name: "invoices"}); s != "provision-refusals/-/invoices" {
		t.Fatalf("refusal stream %s", s)
	}
}

func TestProvisionTrust(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	key := quoteYAML(pubPEM(t, pub))
	own := []byte(pubPEM(t, pub))
	extra := []byte("keys:\n  - {name: scoped, publicKey: " + key + ", streams: [provisions/cid]}\n  - {name: every, publicKey: " + key + "}\n")
	tc, err := ProvisionTrust(own, extra, "cid")
	if err != nil || len(tc.Keys) != 2 || tc.Keys[1].Name != "scoped" {
		t.Fatalf("trust %+v %v", tc, err)
	}
	for _, k := range tc.Keys {
		if !reflect.DeepEqual(k.Streams, []string{"provisions/cid"}) {
			t.Fatalf("key %s scoped to %v", k.Name, k.Streams)
		}
	}
	if tc, _ := ProvisionTrust(own, append([]byte("requirePostQuantum: [record]\n"), extra...), "cid"); !reflect.DeepEqual(tc.RequirePostQuantum, []string{KindRecord}) {
		t.Fatalf("the record trust's requirePostQuantum is lost: %+v", tc)
	}
	if _, err := ProvisionTrust(nil, extra, "other"); err == nil {
		t.Fatal("no key for cluster other, still a trust")
	}
	if _, err := ProvisionTrust([]byte("keys: [{bogus: 1}]"), nil, "cid"); err == nil {
		t.Fatal("an unparsable signer was a trust")
	}
}

// TestProvisionIntentCarriesExpires: a sandbox change's expiry reaches the
// intent and its plan digest, and a change with none hashes as before.
func TestProvisionIntentCarriesExpires(t *testing.T) {
	to := invoicesRevision()
	op := provisioned(t, to, Succeeded)
	plain := ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	if b, _ := json.Marshal(op.Status.Plan.Provision.Changes[0]); strings.Contains(string(b), "expires") {
		t.Fatalf("an unexpiring change marshals expires: %s", b)
	}
	op.Status.Plan.Provision.Changes[0].Expires = "2026-11-28T12:00:00Z"
	op.Spec.Params.PlanDigest = ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	if op.Spec.Params.PlanDigest == plain {
		t.Fatal("the plan digest does not cover expires")
	}
	p, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, to, "")
	if err != nil || p.Changes[0].Expires != "2026-11-28T12:00:00Z" || p.Verify() != nil {
		t.Fatalf("intent %+v %v", p, err)
	}
}

// TestProvisionIntentCarriesWhereItRenders: the intent carries where each
// change renders; a change whose cluster Pacto could not tell, or a workload
// change naming another cluster, is never handed to any adapter.
func TestProvisionIntentCarriesWhereItRenders(t *testing.T) {
	to := invoicesRevision()
	op := provisioned(t, to, Succeeded)
	set := func(rendersOn, cluster string) {
		op.Status.Plan.Provision.Changes[0].RendersOn, op.Status.Plan.Provision.Changes[0].Cluster = rendersOn, cluster
		op.Spec.Params.PlanDigest = ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	}
	set("workload", "cid")
	p, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, to, "")
	if err != nil || p.Changes[0].RendersOn != "workload" || p.Changes[0].Cluster != "cid" || !slices.Equal(p.Destinations(), []string{"cid"}) {
		t.Fatalf("intent %+v %v", p, err)
	}
	for want, c := range map[string][2]string{`renders on the workload's cluster "other"`: {"workload", "other"},
		"could not tell which cluster": {"control-plane", ""}} {
		set(c[0], c[1])
		if _, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, to, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: got %v", c, err)
		}
	}
}

// TestProvisionControlPlaneStreamIsHub: a control-plane change a member
// plans is handed to the hub it renders on, on the member's own hand-off
// stream of that hub, which only that member writes; its other changes stay
// on the member's own intent stream, and each adapter applies only what
// renders on its cluster.
func TestProvisionControlPlaneStreamIsHub(t *testing.T) {
	to := invoicesRevision()
	op := provisioned(t, to, Succeeded)
	op.Status.Plan.Provision.Changes[0].RendersOn, op.Status.Plan.Provision.Changes[0].Cluster = "control-plane", "hub"
	op.Spec.Params.PlanDigest = ProvisionPlanDigest(op.Status.Plan.Provision.Changes)
	p, err := ProvisionIntentOf("member", ServiceRef{Name: "invoices"}, op, to, "")
	if err != nil || !slices.Equal(p.Destinations(), []string{"hub"}) {
		t.Fatalf("intent %+v %v", p, err)
	}
	if p.Stream() != "provisions/member" {
		t.Fatalf("own stream %s", p.Stream())
	}
	p.Hub = "hub"
	if p.Stream() != "provisions/hub/member" || ProvisionHandoffStream("hub", "a/b") != "provisions/hub/a%2Fb" {
		t.Fatalf("hand-off stream %s", p.Stream())
	}
	c := p.Changes[0].ProvisionChange
	if !p.RendersAt(c, "hub") || p.RendersAt(c, "member") {
		t.Fatal("a control-plane change renders on the hub only")
	}
	own := ProvisionIntentChange{ProvisionChange: ProvisionChange{Configuration: "cache"}}
	p.Changes = append(p.Changes, own)
	if !slices.Equal(p.Destinations(), []string{"member", "hub"}) || !p.RendersAt(own.ProvisionChange, "member") || p.RendersAt(own.ProvisionChange, "hub") {
		t.Fatalf("destinations %v", p.Destinations())
	}
}

// TestProvisionTrustScopesMemberHandoffKeys: a member recorder key verifies
// its own hand-off stream of the hub and nothing else; one with no stream,
// a pattern, a nested path or another hub's stream is left out.
func TestProvisionTrustScopesMemberHandoffKeys(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	key := quoteYAML(pubPEM(t, pub))
	extra := []byte("keys:\n" +
		"  - {name: m1, publicKey: " + key + ", streams: [pins/x, provisions/hub/m1]}\n" +
		"  - {name: every, publicKey: " + key + "}\n" +
		"  - {name: pattern, publicKey: " + key + ", streams: ['provisions/hub/*']}\n" +
		"  - {name: nested, publicKey: " + key + ", streams: [provisions/hub/m1/x]}\n" +
		"  - {name: empty, publicKey: " + key + ", streams: [provisions/hub/]}\n" +
		"  - {name: revoked, publicKey: " + key + ", streams: [provisions/hub/m2], untilSeq: 3, untilRecord: r3}\n" +
		"  - {name: other, publicKey: " + key + ", streams: [provisions/other/m3]}\n")
	tc, err := ProvisionTrust(nil, extra, "hub")
	if err != nil || len(tc.Keys) != 1 || tc.Keys[0].Name != "m1" || !slices.Equal(tc.Keys[0].Streams, []string{"provisions/hub/m1"}) {
		t.Fatalf("trust %+v %v", tc, err)
	}
	if got := tc.HandoffKeys("hub").HandoffStreams(); !slices.Equal(got, []string{"provisions/hub/m1"}) {
		t.Fatalf("streams %v", got)
	}
}

// TestMemberHandoffKeys: only approved members that advertise a recorder
// key hand anything, each scoped to its own hand-off stream with no role or
// revocation carried over.
func TestMemberHandoffKeys(t *testing.T) {
	k := &TrustedKey{Name: "x", PublicKey: "pem", Role: RoleTemplate, Streams: []string{"stages/*"}, UntilSeq: 4}
	got := MemberHandoffKeys("hub", []ClusterJoinState{
		{UID: "m1", Name: "eu-prod", State: JoinApproved, RecorderKey: k},
		{UID: "m2", State: JoinApproved, RecorderKey: k},
		{UID: "m3", State: JoinPending, RecorderKey: k},
		{UID: "m4", State: JoinApproved},
		{UID: "hub", State: JoinApproved, RecorderKey: k},
	})
	want := []TrustedKey{{Name: "member-recorder:eu-prod", PublicKey: "pem", Streams: []string{"provisions/hub/m1"}},
		{Name: "member-recorder:m2", PublicKey: "pem", Streams: []string{"provisions/hub/m2"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keys %+v", got)
	}
}

// TestProvisionedStatusDropsUndeclaredAndSecretPaths: the status an intent
// asks the adapter to report holds only the paths the interface declares,
// through the binding's projection, never one its core marks secret.
func TestProvisionedStatusDropsUndeclaredAndSecretPaths(t *testing.T) {
	ci := &contract.CanonicalInterface{Outputs: contract.InterfaceOutputs{Status: []contract.InterfaceStatus{
		{Path: "endpoints.otlp", Required: true}, {Path: "auth.token"}, {Path: "ready"}}}}
	b := &producer.Binding{Outputs: producer.Outputs{Status: map[string]string{"endpoints.otlp": "ingest.url", "password": "admin.password"}}}
	doc := map[string]any{"properties": map[string]any{"auth": map[string]any{"type": "object", "writeOnly": true}}}
	got := intentStatus(ci, b, doc)
	if want := map[string]string{"endpoints.otlp": "ingest.url", "ready": "ready"}; !maps.Equal(got, want) {
		t.Errorf("status = %v, want %v", got, want)
	}
	if intentStatus(nil, b, doc) != nil {
		t.Error("an offering that implements no interface reports no status")
	}
}
