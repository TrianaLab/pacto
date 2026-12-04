/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

func (e *env) reconcileStage(name string) error {
	_, err := e.st.Reconcile(context.Background(), reconcile.Request{NamespacedName: keyOf(name)})
	return err
}

func (e *env) ops() []dv1.Operation {
	e.t.Helper()
	list := &dv1.OperationList{}
	if err := e.c.List(context.Background(), list); err != nil {
		e.t.Fatal(err)
	}
	return list.Items
}

// TestAutoPromoteFromOCIRepository: the newest candidate is promoted by the
// controller, once, under a deterministic name.
func TestAutoPromoteFromOCIRepository(t *testing.T) {
	s := stageObj(dA)
	s.Status.Stream.ID = ""
	s.Spec.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: "payments-candidates"}
	s.Status.Published = nil
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB))
	must(t, e.reconcileStage("payments-prod"))
	if got := e.getStage().Status.Stream.ID; got != "cid/prod/payments-prod" {
		t.Fatalf("stream id %q", got)
	}
	for range 2 {
		must(t, e.reconcileStage("payments-prod"))
	}
	ops := e.ops()
	if len(ops) != 1 || ops[0].Spec.Type != delivery.TypePromote || ops[0].Spec.Params.From != dA || ops[0].Spec.Params.To != dB ||
		ops[0].Spec.Actor.User != promoterSA || !strings.HasPrefix(ops[0].Name, "payments-prod-auto-") ||
		ops[0].Spec.IntentDigest != delivery.IntentDigest(ops[0].Spec, s.Spec) || ops[0].Labels[StageLabel] != "payments-prod" {
		t.Fatalf("want one controller promote A->B, got %+v", ops)
	}
	if p := e.getStage().Status.Published; len(p) != 1 || p[0] != dB {
		t.Fatalf("B is remembered as published: %v", p)
	}
	// An operation in flight blocks the next automatic one.
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 1 {
		t.Fatalf("in flight: %v %d", err, len(e.ops()))
	}
}

// TestCandidateShownOnAManualStage: the stage reconciler writes the newest
// eligible candidate to status.candidate on a Stage that advises or
// observes, which is what the CLI and the dashboard offer to promote, and
// promotes nothing.
func TestCandidateShownOnAManualStage(t *testing.T) {
	up := stageObj(dB)
	up.Name = "up"
	up.Status.Verified, up.Status.Offered = []string{dB}, []string{dB}
	s := stageObj(dA)
	s.Status.Level = delivery.LevelAdvise
	s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "up"}}
	e := newEnv(t, s, up)
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatal(err)
	}
	if got := e.getStage().Status.Candidate; got != dB || len(e.ops()) != 0 {
		t.Fatalf("want candidate B and no operation, got %q %d", got, len(e.ops()))
	}
	e.setStage(func(st *delivery.StageStatus) { st.Level = delivery.LevelObserve })
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
		t.Fatalf("observe promotes nothing: %v %d", err, len(e.ops()))
	}
	e.fails["get/Stage/up"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed upstream read must surface")
	}
	e.fails = fails{}
	u := &dv1.Stage{}
	if err := e.c.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "up"}, u); err != nil {
		t.Fatal(err)
	}
	u.Status.Verified, u.Status.Offered = []string{dB, dC}, []string{dB, dC}
	if err := e.c.Status().Update(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	e.fails = fails{"status/Stage": true}
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed candidate write must surface")
	}
}

// TestAutoPromoteAgainAfterAConclusion: the same move is proposed again once
// an earlier automatic promote of it concluded without shipping (here it
// expired), because the stream seq the name carries moved on.
func TestAutoPromoteAgainAfterAConclusion(t *testing.T) {
	s := stageObj(dA)
	s.Spec.Approval.Always = true
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB),
		kustomization("payments", "payments", "True", "ReconciliationSucceeded", "latest@"+dA, "latest@"+dA),
		deployment("payments", 2, 2), pactoObj("payments", "payments", c1, "Compliant", 2))
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 1 {
		t.Fatalf("want one automatic promote: %v %d", err, len(e.ops()))
	}
	first := e.ops()[0].Name
	e.drive(first)
	e.now = e.now.Add(25 * time.Hour)
	wantOutcome(t, e.drive(first), delivery.Expired, "Expired")
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatal(err)
	}
	var open []string
	for _, o := range e.ops() {
		if o.Status.Phase != delivery.PhaseConcluded {
			open = append(open, o.Name)
		}
	}
	if len(open) != 1 || open[0] == first {
		t.Fatalf("B is still eligible, so it is proposed again: open=%v", open)
	}
}

// TestRaisedNameSquatted: an operation someone else created under the name
// the promoter would raise its automatic promote or witnessed override with
// freezes the Stage instead of silently skipping the decision.
func TestRaisedNameSquatted(t *testing.T) {
	s := stageObj(dA)
	s.Spec.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: "payments-candidates"}
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB))
	e.squat(raisedName(s, "auto", delivery.Params{From: dA, To: dB}))
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatal(err)
	}
	if st := e.getStage(); !st.Status.Frozen || !strings.Contains(st.Status.FrozenReason, "is taken by a "+delivery.TypePromote+" "+bot) {
		t.Fatalf("want frozen: %+v", st.Status)
	}
}

// TestAutoPromoteFromUpstreamAndHolds: the newest verified upstream digest is the
// candidate; frozen, auto-held or non-auto Stages raise nothing.
func TestAutoPromoteFromUpstreamAndHolds(t *testing.T) {
	up := stageObj(dB)
	up.Name = "payments-test"
	up.Status.Verified, up.Status.Offered = []string{dA, dB, dC}, []string{dA, dB}
	s := stageObj(dA)
	s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "payments-test", Namespace: ns}}
	e := newEnv(t, up, s, ociRepo("payments", dA, "latest@"+dA, false))
	for _, mut := range []func(*delivery.StageStatus){
		func(st *delivery.StageStatus) { st.Frozen = true },
		func(st *delivery.StageStatus) { st.Frozen, st.AutoHold = false, true },
	} {
		e.setStage(mut)
		if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
			t.Fatalf("a frozen or held Stage raises nothing: %v %d", err, len(e.ops()))
		}
	}
	e.setStage(func(st *delivery.StageStatus) { st.AutoHold = false })
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 1 || e.ops()[0].Spec.Params.To != dB {
		t.Fatalf("upstream candidate: %v %+v", err, e.ops())
	}
}

// TestAutoPromoteSourcesMissing: a missing candidate source or upstream Stage is
// not an error, just nothing to promote.
func TestAutoPromoteSourcesMissing(t *testing.T) {
	for _, c := range []delivery.Candidates{
		{OCIRepositoryRef: &delivery.LocalRef{Name: "gone"}},
		{UpstreamStage: &delivery.StageRef{Name: "gone"}},
		{},
	} {
		s := stageObj(dA)
		s.Spec.Candidates = c
		e := newEnv(t, s, ociRepo("payments", dA, "", false))
		if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
			t.Fatalf("%+v: %v %d", c, err, len(e.ops()))
		}
	}
}

// TestWitnessedOverride: an edit of spec.ref.digest the promoter did not make
// is recorded as a witnessed override, which adopts the edit and freezes.
func TestWitnessedOverride(t *testing.T) {
	e := newEnv(t, stageObj(dA), ociRepo("payments", dC, "latest@"+dC, false),
		kustomization("payments", "payments", "True", "", "latest@"+dC, "latest@"+dC))
	must(t, e.reconcileStage("payments-prod"))
	ops := e.ops()
	if len(ops) != 1 || ops[0].Spec.Type != delivery.TypeOverride || !ops[0].Spec.Witnessed || ops[0].Spec.Params.To != dC {
		t.Fatalf("want one witnessed override to C: %+v", ops)
	}
	o := e.drive(ops[0].Name)
	wantOutcome(t, o, delivery.Witnessed, "Overridden")
	if s := e.getStage(); s.Status.Pointer != dC || !s.Status.Frozen {
		t.Fatalf("witnessed override adopts and freezes: %+v", s.Status)
	}
	// No drift once adopted; nothing is witnessed while a lock is held, for an
	// empty Stage, for a non-digest value or for a missing OCIRepository.
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 1 {
		t.Fatalf("adopted: %v %d", err, len(e.ops()))
	}
	noWitnessLockedOrEmpty(t)
	e = newEnv(t, stageObj(dA), ociRepo("payments", "", "", false))
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
		t.Fatal("an unpinned OCIRepository is not drift")
	}
	e = newEnv(t, stageObj(dA))
	if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
		t.Fatal("a missing OCIRepository is not drift")
	}
}

// noWitnessLockedOrEmpty checks nothing is witnessed while a lock is held or
// for an empty Stage.
func noWitnessLockedOrEmpty(t *testing.T) {
	t.Helper()
	for _, st := range []*dv1.Stage{
		func() *dv1.Stage { s := stageObj(dA); s.Status.Locks = map[string]string{"pointer": "x"}; return s }(),
		stageObj(""),
	} {
		e := newEnv(t, st, ociRepo("payments", dC, "", false))
		if err := e.reconcileStage("payments-prod"); err != nil || len(e.ops()) != 0 {
			t.Fatalf("no witness: %v %d", err, len(e.ops()))
		}
	}
}

// A Stage that is not Ready raises no automatic promote: it would be
// refused, and each refusal names the next promote anew.
func TestNotReadyStageRaisesNoAutoPromote(t *testing.T) {
	up := stageObj(dB)
	up.Name = "up"
	up.Status.Verified, up.Status.Offered = []string{dB}, []string{dB}
	s := stageObj(dA)
	s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "up"}}
	e := newEnv(t, s, up) // no apply OCIRepository: not Ready
	for range 3 {
		if err := e.reconcileStage("payments-prod"); err != nil {
			t.Fatal(err)
		}
	}
	if ops := e.ops(); len(ops) != 0 {
		t.Fatalf("a Stage that is not Ready raised %d operations", len(ops))
	}
}

func TestStageReconcileErrors(t *testing.T) {
	e := newEnv(t)
	if err := e.reconcileStage("missing"); err != nil {
		t.Fatal("a missing Stage is not an error")
	}
	s := stageObj(dA)
	s.Status.Stream.ID = ""
	e = newEnv(t, s, ociRepo("payments", dC, "", false))
	e.fails["get/Stage"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed Stage read must surface")
	}
	e.fails = fails{"status/Stage": true}
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed stream id write must surface")
	}
	e.fails = fails{"create/Operation": true}
	if e.reconcileStage("payments-prod") == nil {
		e.fails = fails{}
		_ = e.reconcileStage("payments-prod")
		e.fails = fails{"create/Operation": true}
		if e.reconcileStage("payments-prod") == nil {
			t.Fatal("a failed witness create must surface")
		}
	}
	e.fails = fails{"get/OCIRepository": true}
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed OCIRepository read must surface")
	}
	up := stageObj(dB)
	up.Name = "up"
	up.Status.Verified, up.Status.Offered = []string{dB}, []string{dB}
	s = stageObj(dA)
	s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "up"}}
	e = newEnv(t, s, up, ociRepo("payments", dA, "", false))
	e.fails["create/Operation"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed promote create must surface")
	}
	e.fails = fails{"list/Operation": true}
	err := e.reconcileStage("payments-prod")
	e.fails = fails{}
	if err == nil || len(e.ops()) != 0 {
		t.Fatalf("a failed list is an error and promotes nothing: %v", err)
	}
}

func TestSetupHelpers(t *testing.T) {
	if got := approvalToOperation(context.Background(), &dv1.Approval{ObjectMeta: metav1.ObjectMeta{Namespace: ns}, Spec: delivery.ApprovalSpec{Operation: "o"}}); got[0].Name != "o" {
		t.Fatal(got)
	}
	if got := operationToStage(context.Background(), &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns}, Spec: delivery.OperationSpec{Stage: "s"}}); got[0].Name != "s" {
		t.Fatal(got)
	}
	if ServiceAccountUser("a", "b") != "system:serviceaccount:a:b" || strings.Join(SplitList(" a, ,b "), "|") != "a|b" {
		t.Fatal("helpers")
	}
}

// TestNeverACandidateUnlessPublished: a candidate OCIRepository without
// spec.verify, or whose newest revision Flux could not verify (an artifact
// pushed by something other than pacto publish), offers nothing.
func TestNeverACandidateUnlessPublished(t *testing.T) {
	unsigned := verifiedRepo("payments-candidates", "latest@"+dB)
	_ = unstructured.SetNestedSlice(unsigned.Object, []any{map[string]any{"type": "SourceVerified", "status": "False",
		"message": "failed to verify the signature using provider 'cosign': no signatures found"}}, "status", "conditions")
	noVerify := ociRepo("payments-candidates", "", "latest@"+dB, false)
	_ = unstructured.SetNestedSlice(noVerify.Object, []any{map[string]any{"type": "SourceVerified", "status": "True",
		"message": "verified signature of revision latest@" + dB}}, "status", "conditions")
	// spec.verify with no key and no OIDC identity accepts anyone's keyless
	// signature, so it proves nothing about the publisher.
	anyone := verifiedRepo("payments-candidates", "latest@"+dB)
	unstructured.RemoveNestedField(anyone.Object, "spec", "verify", "secretRef")
	for name, repo := range map[string]*unstructured.Unstructured{"unsigned": unsigned, "no spec.verify": noVerify, "no identity": anyone} {
		s := stageObj(dA)
		s.Status.Published = nil
		e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), repo)
		for range 3 {
			if err := e.reconcileStage("payments-prod"); err != nil {
				t.Fatal(err)
			}
		}
		if len(e.ops()) != 0 || len(e.getStage().Status.Published) != 0 {
			t.Fatalf("%s: offered %+v, published %v", name, e.ops(), e.getStage().Status.Published)
		}
	}
	keyless := func(issuer, subject string) map[string]any {
		return map[string]any{"spec": map[string]any{"verify": map[string]any{"provider": "cosign",
			"matchOIDCIdentity": []any{map[string]any{"issuer": issuer, "subject": subject}}}}}
	}
	const gh = "^https://token\\.actions\\.githubusercontent\\.com$"
	if !pinsIdentity(keyless(gh, "^https://github\\.com/acme/app/\\.github/workflows/release\\.yml@refs/heads/main$")) {
		t.Fatal("an anchored matchOIDCIdentity names the publisher")
	}
	// Flux reads these as expressions: anything open matches any keyless signer.
	for name, id := range map[string][2]string{
		"open subject":  {gh, "^https://github.com/acme/"},
		"any subject":   {gh, "^.*$"},
		"any issuer":    {".*", "^https://github\\.com/acme/app$"},
		"bad pattern":   {gh, "^($"},
		"empty subject": {gh, ""},
	} {
		if pinsIdentity(keyless(id[0], id[1])) {
			t.Errorf("%s: %v pins nobody", name, id)
		}
	}
	none := keyless(gh, "^x$")
	_ = unstructured.SetNestedSlice(none, []any{}, "spec", "verify", "matchOIDCIdentity")
	if pinsIdentity(none) {
		t.Fatal("an empty matchOIDCIdentity pins nobody")
	}
	// A failed read or write while remembering a published digest surfaces.
	s := stageObj(dA)
	s.Status.Published = nil
	s.Status.Conditions = []delivery.Condition{{Type: "Ready", Status: "True", Reason: "Ready", Message: "the Stage can promote published versions"},
		{Type: delivery.ConditionDeliveryPaused, Status: "False", Reason: delivery.PausedRunning, Message: "the promoter reaches the registry and its watches"}}
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB))
	a, _ := e.st.Cluster.applier(context.Background(), ns, e.getStage().Spec.ApplyRef)
	med, _ := e.st.Cluster.mediated(context.Background(), ns, delivery.StageSpec{Environment: "prod"}, a)
	ap, _ := e.st.nextApplier(context.Background(), e.getStage())
	e.setStage(func(s *delivery.StageStatus) { s.Conditions, s.Applier = append(s.Conditions, med), &ap })
	e.fails["status/Stage"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed write of the published memory must surface")
	}
}

// TestStageReady: a Stage that can never promote is not Ready, and Ready names
// what is missing (design M2). The condition is written only when it changes.
func TestStageReady(t *testing.T) {
	noVerify := ociRepo("payments-candidates", "", "latest@"+dB, false)
	cases := []struct {
		name   string
		cands  delivery.Candidates
		objs   []client.Object
		status string
		reason string
	}{
		{"verified", delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "payments-candidates"}}, []client.Object{verifiedRepo("payments-candidates", "latest@"+dB)}, "True", "Ready"},
		{"no spec.verify", delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "payments-candidates"}}, []client.Object{noVerify}, "False", "CandidateUnverified"},
		{"missing", delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "payments-candidates"}}, nil, "False", "CandidateNotFound"},
		{"upstream", delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "payments-test"}}, nil, "True", "Ready"},
		{"none", delivery.Candidates{}, nil, "False", "NoCandidateSource"},
	}
	for _, c := range cases {
		s := stageObj(dA)
		s.Spec.Candidates = c.cands
		e := newEnv(t, append(c.objs, s, ociRepo("payments", dA, "", false))...)
		if err := e.reconcileStage("payments-prod"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		conds := e.getStage().Status.Conditions
		if r := conditionOf(conds, "Ready"); r == nil || r.Status != c.status || r.Reason != c.reason || r.Message == "" {
			t.Fatalf("%s: conditions %+v", c.name, conds)
		}
		// Unchanged, it is not written again.
		e.fails["status/Stage"] = true
		if err := e.reconcileStage("payments-prod"); err != nil {
			t.Fatalf("%s: an unchanged Ready was written again: %v", c.name, err)
		}
	}
	// A failed read of the candidate OCIRepository or a failed write surfaces.
	e := newEnv(t, stageObj(dA), ociRepo("payments", dA, "", false))
	e.fails["status/Stage"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed write of Ready must surface")
	}
	e.fails = fails{"get/OCIRepository/payments-candidates": true}
	if _, _, err := e.st.ready(context.Background(), e.getStage()); err == nil {
		t.Fatal("a failed read of the candidate OCIRepository must surface")
	}
	// Ready follows the OCIRepository: dropping spec.verify flips it to False.
	repo := verifiedRepo("payments-candidates", "latest@"+dB)
	e = newEnv(t, stageObj(dA), repo, ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	must(t, e.c.Get(context.Background(), client.ObjectKeyFromObject(repo), repo))
	unstructured.RemoveNestedField(repo.Object, "spec", "verify")
	must(t, e.c.Update(context.Background(), repo))
	must(t, e.reconcileStage("payments-prod"))
	if c := conditionOf(e.getStage().Status.Conditions, "Ready"); c == nil || c.Reason != "CandidateUnverified" {
		t.Fatalf("Ready did not follow the OCIRepository: %+v", c)
	}
}

// TestCreateRaised: raising the promoter's own operation again is a no-op,
// and a read that fails after the name was found taken is an error, retried.
func TestCreateRaised(t *testing.T) {
	e := newEnv(t, stageObj(dA))
	op := opObj("raised", delivery.TypePromote, dA, dB, promoterSA)
	for range 2 {
		if squat, err := createRaised(context.Background(), e.c, op.DeepCopy()); err != nil || squat != "" {
			t.Fatalf("raising twice: %q %v", squat, err)
		}
	}
	e.fails["get/Operation/raised"] = true
	if _, err := createRaised(context.Background(), e.c, op.DeepCopy()); err == nil {
		t.Fatal("a failed read of the taken name must be an error")
	}
}

// TestApplyRefLabelledForAnotherStage: the label names the one Stage that
// applies through the object, so a second Stage cannot drive its pointer.
func TestApplyRefLabelledForAnotherStage(t *testing.T) {
	apply := ociRepo("payments", "", "", false)
	apply.SetLabels(map[string]string{ApplyRefLabel: "payments-eu"})
	e := newEnv(t, stageObj(""), apply, verifiedRepo("payments-candidates", "latest@"+dB))
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatal(err)
	}
	if c := conditionOf(e.getStage().Status.Conditions, "Ready"); c.Status != statusFalse || c.Reason != "ApplierUnlabelled" ||
		!strings.Contains(c.Message, "="+"payments-eu, not payments-prod") {
		t.Fatalf("want Ready=False naming the other Stage, got %+v", c)
	}
}

// TestApplyRefUnlabelled: a Stage whose apply object lacks the apply-ref
// label is not Ready, naming the label, since admission neither guards its
// pointer nor lets the promoter write it.
func TestApplyRefUnlabelled(t *testing.T) {
	apply := ociRepo("payments", "", "", false)
	apply.SetLabels(nil)
	e := newEnv(t, stageObj(""), apply, verifiedRepo("payments-candidates", "latest@"+dB))
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatal(err)
	}
	c := conditionOf(e.getStage().Status.Conditions, "Ready")
	if c.Status != statusFalse || c.Reason != "ApplierUnlabelled" || !strings.Contains(c.Message, ApplyRefLabel) {
		t.Fatalf("want Ready=False ApplierUnlabelled, got %+v", c)
	}
	e.fails["get/OCIRepository/payments"] = true
	if e.reconcileStage("payments-prod") == nil {
		t.Fatal("a failed apply object read must surface")
	}
}

// TestReadyObservesTheGeneration: Ready and the Stage status name the
// generation they were judged from, and the transition time moves only when
// Ready's status does, so kstatus and Argo CD can tell a stale status.
func TestReadyObservesTheGeneration(t *testing.T) {
	st := stageObj("")
	st.Generation = 3
	e := newEnv(t, st, ociRepo("payments", "", "", false), verifiedRepo("payments-candidates", "latest@"+dB))
	must(t, e.reconcileStage("payments-prod"))
	s := e.getStage()
	c := *conditionOf(s.Status.Conditions, "Ready")
	if s.Generation != 3 || s.Status.ObservedGeneration != 3 || c.ObservedGeneration != 3 || c.LastTransitionTime != ts(e.now) || c.Status != "True" ||
		s.Status.AuthFreshness != "" {
		t.Fatalf("status %d, condition %+v, generation %d", s.Status.ObservedGeneration, c, s.Generation)
	}
	// A spec change: the apiserver bumps the generation (the fake client
	// keeps what it is given). Ready is judged again; its status did not
	// change, so neither does its transition time.
	s.Generation = 4
	must(t, e.c.Update(context.Background(), s))
	created := c.LastTransitionTime
	e.now = e.now.Add(time.Minute)
	must(t, e.reconcileStage("payments-prod"))
	s = e.getStage()
	c = *conditionOf(s.Status.Conditions, "Ready")
	if s.Status.ObservedGeneration != 4 || c.ObservedGeneration != 4 || c.LastTransitionTime != created {
		t.Fatalf("after the spec change: status %d, condition %+v", s.Status.ObservedGeneration, c)
	}
	// The promoter's own login freshness is what the Stage publishes.
	e.st.Freshness = 6 * time.Minute
	if err := e.reconcileStage("payments-prod"); err != nil || e.getStage().Status.AuthFreshness != "6m0s" {
		t.Fatalf("published freshness: %v %q", err, e.getStage().Status.AuthFreshness)
	}
	// Ready turning False is a transition.
	must(t, e.c.Delete(context.Background(), verifiedRepo("payments-candidates", "")))
	must(t, e.reconcileStage("payments-prod"))
	if c = *conditionOf(e.getStage().Status.Conditions, "Ready"); c.Status != statusFalse || c.LastTransitionTime != ts(e.now) {
		t.Fatalf("a transition: %+v", c)
	}
}

// TestStageReadyApplier: a Stage whose applier the promoter cannot write
// through is not Ready, and Ready names why: the applier is missing or
// unreadable, lacks the apply-ref label or, on Argo CD, has no single OCI
// source or no automated sync.
func TestStageReadyApplier(t *testing.T) {
	unlabelled := ociRepo("payments", dA, "", false)
	unlabelled.SetLabels(nil)
	app := func(edit func(u *unstructured.Unstructured)) *unstructured.Unstructured {
		u := argoApp(dA, dA, "Synced", "Healthy")
		edit(u)
		return u
	}
	cases := []struct {
		name    string
		onArgo  bool
		applier client.Object
		reason  string
	}{
		{"flux ready", false, ociRepo("payments", dA, "", false), "Ready"},
		{"flux missing", false, nil, "ApplierUnreadable"},
		{"flux unlabelled", false, unlabelled, "ApplierUnlabelled"},
		{"argo ready", true, app(func(*unstructured.Unstructured) {}), "Ready"},
		{"argo missing", true, nil, "ApplierUnreadable"},
		{"argo unlabelled", true, app(func(u *unstructured.Unstructured) { u.SetLabels(nil) }), "ApplierUnlabelled"},
		{"argo multi-source", true, app(func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"repoURL": "oci://" + repo}}, "spec", "sources")
		}), "ApplierMultiSource"},
		{"argo git", true, app(func(u *unstructured.Unstructured) {
			_ = unstructured.SetNestedField(u.Object, "https://git.example/deploy", "spec", "source", "repoURL")
		}), "ApplierNotOCI"},
		{"argo manual sync", true, app(func(u *unstructured.Unstructured) { unstructured.RemoveNestedField(u.Object, "spec", "syncPolicy") }), "ApplierNotAutomated"},
	}
	for _, c := range cases {
		s := stageObj(dA)
		if c.onArgo {
			s = argoStage(dA)
		}
		objs := []client.Object{s, verifiedRepo("payments-candidates", "latest@"+dB)}
		if c.applier != nil {
			objs = append(objs, c.applier)
		}
		e := newEnv(t, objs...)
		if err := e.reconcileStage("payments-prod"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if conds := e.getStage().Status.Conditions; conditionOf(conds, "Ready") == nil || conditionOf(conds, "Ready").Reason != c.reason || conditionOf(conds, "Ready").Message == "" {
			t.Errorf("%s: conditions %+v", c.name, conds)
		}
	}
	unreadableApplierReady(t)
}

// unreadableApplierReady checks a read the promoter is not allowed and an
// applier kind whose CRD the cluster lacks are named on Ready, while any
// other failed read surfaces.
func unreadableApplierReady(t *testing.T) {
	t.Helper()
	// A read the promoter is not allowed is named; any other failed read surfaces.
	e := newEnv(t, argoStage(dA))
	e.st.Cluster.Client = interceptor.NewClient(e.c, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if kindOf(obj) == "Application" {
			return apierrors.NewForbidden(schema.GroupResource{Group: "argoproj.io", Resource: "applications"}, key.Name, errors.New("no RBAC"))
		}
		return c.Get(ctx, key, obj, opts...)
	}})
	if c, _, err := e.st.applierReady(context.Background(), argoStage(dA)); err != nil || c == nil || c.Reason != "ApplierUnreadable" || !strings.Contains(c.Message, "no RBAC") {
		t.Fatalf("forbidden: %+v %v", c, err)
	}
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatalf("a forbidden applier must not fail the reconcile: %v", err)
	}
	// An applier kind whose CRD the cluster lacks (Argo CD not installed) is
	// named too, not retried as an error.
	e = newEnv(t, argoStage(dA), verifiedRepo("payments-candidates", "latest@"+dB))
	e.st.Cluster.Client = interceptor.NewClient(e.c, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if kindOf(obj) == "Application" {
			return &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "argoproj.io", Kind: "Application"}, SearchedVersions: []string{"v1alpha1"}}
		}
		return c.Get(ctx, key, obj, opts...)
	}})
	if err := e.reconcileStage("payments-prod"); err != nil {
		t.Fatalf("no CRD: %v", err)
	}
	if r := conditionOf(e.getStage().Status.Conditions, "Ready"); r == nil || r.Reason != delivery.ReadyReasonNoApplier || !strings.Contains(r.Message, "CRD is not installed") {
		conds := e.getStage().Status.Conditions
		t.Fatalf("no CRD: conditions %+v", conds)
	}
	e = newEnv(t, stageObj(dA), ociRepo("payments", dA, "", false))
	e.fails["get/OCIRepository/payments"] = true
	if _, _, err := e.st.ready(context.Background(), e.getStage()); err == nil {
		t.Fatal("a failed read of the applier must surface")
	}
}

func TestLoadClassPolicy(t *testing.T) {
	p, err := LoadClassPolicy("", "me")
	if err != nil || p.ControllerUser != "me" || p.RequireOwnerTeam || p.AgentGroups[0] != "pacto:agents" {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.json"), filepath.Join(dir, "bad.json")
	_ = os.WriteFile(good, []byte(`{"agentGroups":["bots"],"teamGroupPrefix":"acme:","requireOwnerTeam":false}`), 0o600)
	_ = os.WriteFile(bad, []byte("{"), 0o600)
	if p, err = LoadClassPolicy(good, "me"); err != nil || p.ControllerUser != "me" || p.RequireOwnerTeam || p.TeamGroupPrefix != "acme:" || p.AgentGroups[0] != "bots" {
		t.Fatalf("published: %+v %v", p, err)
	}
	for _, path := range []string{bad, filepath.Join(dir, "missing")} {
		if _, err := LoadClassPolicy(path, "me"); err == nil {
			t.Fatalf("%s must be an error", path)
		}
	}
}

// TestAutoPromoteUsesSharedHold: the promoter raises an automatic promote
// exactly when delivery.AutoPromoteHold gives no reason.
func TestAutoPromoteUsesSharedHold(t *testing.T) {
	for name, mut := range map[string]func(*dv1.Stage){
		"observe":      func(s *dv1.Stage) { s.Status.Level = delivery.LevelObserve },
		"advise":       func(s *dv1.Stage) { s.Status.Level = delivery.LevelAdvise },
		"frozen":       func(s *dv1.Stage) { s.Status.Frozen, s.Status.FrozenReason = true, "held by a person" },
		"auto-hold":    func(s *dv1.Stage) { s.Status.AutoHold = true },
		"no candidate": func(s *dv1.Stage) { s.Status.Candidate = "" },
	} {
		s := stageObj(dA)
		s.Status.Level, s.Status.Candidate = delivery.LevelAutoNonBreaking, dB
		mut(s)
		if delivery.AutoPromoteHold(s.Spec, s.Status) == "" {
			t.Fatalf("%s: want a hold reason", name)
		}
		e := newEnv(t, s)
		if err := e.st.autoPromote(context.Background(), s); err != nil || len(e.ops()) != 0 {
			t.Fatalf("%s raises nothing: %v %d", name, err, len(e.ops()))
		}
	}
	s := stageObj(dA)
	s.Status.Level, s.Status.Candidate = delivery.LevelAutoNonBreaking, dB
	e := newEnv(t, s)
	if err := e.st.autoPromote(context.Background(), s); err != nil || len(e.ops()) != 1 || e.ops()[0].Spec.Params.To != dB {
		t.Fatalf("an auto-nonbreaking Stage with a candidate raises one promote: %v %+v", err, e.ops())
	}
}

// TestReadyReasonsMatchOperator: every reason the operator writes on a Ready
// condition is one of the shared delivery.ReadyReason* values, so ReadyFix
// and the clients know it.
func TestReadyReasonsMatchOperator(t *testing.T) {
	shared := map[string]bool{}
	for _, r := range []string{delivery.ReadyReasonUnguarded, delivery.ReadyReasonCandidateNotFound,
		delivery.ReadyReasonCandidateUnverified, delivery.ReadyReasonUpstreamUntrusted, delivery.ReadyReasonUpstreamUnreadable,
		delivery.ReadyReasonNoCandidateSource, delivery.ReadyReasonApplierUnreadable, delivery.ReadyReasonApplierUnlabelled,
		delivery.ReadyReasonApplierMultiSource, delivery.ReadyReasonApplierNotOCI, delivery.ReadyReasonApplierNotAutomated,
		delivery.ReadyReasonApplierNotChartRef, delivery.ReadyReasonApplierConflict, delivery.ReadyReasonApplierUnknown,
		delivery.ReadyReasonRegistryUnreadable, delivery.ReadyReasonPublisherUnverifiable, delivery.ReadyReasonNoApplier} {
		shared[r] = delivery.ReadyFix(r) != ""
	}
	// The reasons named by an identifier in the operator.
	named := map[string]string{"ReasonUnguarded": ReasonUnguarded, "reasonApplierUnlabelled": reasonApplierUnlabelled}
	// Every non-test file of the package: the applier kinds name their own
	// reasons beside stage.go.
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		inspectNotReady(t, fset, f, named, shared, &calls)
	}
	if calls == 0 {
		t.Fatal("no notReady call found in the package")
	}
}

// inspectNotReady checks every notReady call in f names a shared Ready
// reason, counting them in calls.
func inspectNotReady(t *testing.T, fset *token.FileSet, f *ast.File, named map[string]string, shared map[string]bool, calls *int) {
	t.Helper()
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "notReady" {
			return true
		}
		*calls++
		at := fset.Position(call.Pos())
		switch a := call.Args[0].(type) {
		case *ast.SelectorExpr:
			if x, ok := a.X.(*ast.Ident); !ok || x.Name != "delivery" || !strings.HasPrefix(a.Sel.Name, "ReadyReason") {
				t.Errorf("%s: notReady with %s.%s, want a delivery.ReadyReason* constant", at, x, a.Sel.Name)
			}
		case *ast.Ident:
			if v, ok := named[a.Name]; !ok || !shared[v] {
				t.Errorf("%s: notReady with %s (%q), want a shared Ready reason", at, a.Name, v)
			}
		default:
			t.Errorf("%s: notReady with a literal or expression, want a delivery.ReadyReason* constant", at)
		}
		return true
	})
}

// readyWorld is a Flux Stage that is Ready but for who manages its workload:
// a labelled apply OCIRepository, a verified candidate source and the
// payments Pacto with workload d.
func readyWorld(t *testing.T, d client.Object, objs ...client.Object) *env {
	t.Helper()
	return newEnv(t, append(objs, stageObj(dA), verifiedRepo("payments-candidates", "latest@"+dB), d,
		pactoObj("payments", "payments", c1, "Compliant", 2), kustomization("payments", "payments", "True", "", "", ""))...)
}

// TestStageReadyApplierConflict: a workload another manager owns sets Ready
// False ApplierConflict and status.applier; what keeps the applier itself
// from taking a version is named first.
func TestStageReadyApplierConflict(t *testing.T) {
	e := readyWorld(t, argoDeployment("payments", 2, 2), ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	st := e.getStage().Status
	if r := conditionOf(st.Conditions, "Ready"); r == nil || r.Status != statusFalse || r.Reason != "ApplierConflict" ||
		!strings.Contains(r.Message, "Argo CD Application prod/payments owns Deployment payments") {
		t.Fatalf("conditions %+v", st.Conditions)
	}
	if st.Applier == nil || st.Applier.State != delivery.ApplierConflict || st.Applier.Manager != "argocd" {
		t.Fatalf("status.applier %+v", st.Applier)
	}
	unlabelled := ociRepo("payments", dA, "", false)
	unlabelled.SetLabels(nil)
	e = readyWorld(t, argoDeployment("payments", 2, 2), unlabelled)
	must(t, e.reconcileStage("payments-prod"))
	if r := conditionOf(e.getStage().Status.Conditions, "Ready"); r == nil || r.Reason != "ApplierUnlabelled" {
		t.Fatalf("the applier's own fault is named first: %+v", r)
	}
	// Adopted keeps the Stage Ready.
	e = readyWorld(t, deployment("payments", 2, 2), ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	if st := e.getStage().Status; conditionOf(st.Conditions, "Ready").Reason != "Ready" || st.Applier.State != delivery.ApplierAdopted {
		t.Fatalf("adopted: %+v %+v", st.Conditions, st.Applier)
	}
}

// TestStageReadyApplierUnknown: a workload without its applier's marks sets
// Ready False ApplierUnknown.
func TestStageReadyApplierUnknown(t *testing.T) {
	d := deployment("payments", 2, 2)
	d.Labels = nil
	e := readyWorld(t, d, ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	st := e.getStage().Status
	if r := conditionOf(st.Conditions, "Ready"); r == nil || r.Status != statusFalse || r.Reason != "ApplierUnknown" ||
		!strings.Contains(r.Message, "leaves no mark on Deployment payments") {
		t.Fatalf("conditions %+v", st.Conditions)
	}
	if st.Applier == nil || st.Applier.State != delivery.ApplierUnknown {
		t.Fatalf("status.applier %+v", st.Applier)
	}
}

// TestStageWritesApplierOnlyOnChange: status.applier is written when what it
// says changes, or once its asOf is older than the resync period; since
// moves only with the result.
func TestStageWritesApplierOnlyOnChange(t *testing.T) {
	e := readyWorld(t, deployment("payments", 2, 2), ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	first := e.getStage()
	if first.Status.Applier == nil || first.Status.Applier.Since != "2026-10-20T10:00:00Z" || first.Status.Applier.AsOf != first.Status.Applier.Since {
		t.Fatalf("first: %+v", first.Status.Applier)
	}
	e.now = e.now.Add(500 * time.Millisecond) // inside the resync period
	must(t, e.reconcileStage("payments-prod"))
	if s := e.getStage(); s.ResourceVersion != first.ResourceVersion {
		t.Fatalf("an unchanged applier inside the resync period was written: %+v", s.Status.Applier)
	}
	e.now = e.now.Add(2 * time.Second) // past the resync period
	must(t, e.reconcileStage("payments-prod"))
	if a := e.getStage().Status.Applier; a.Since != first.Status.Applier.Since || a.AsOf != "2026-10-20T10:00:02Z" {
		t.Fatalf("only asOf moves after the resync period: %+v", a)
	}
	// staleAt follows asOf by twice this promoter's resync, so a longer
	// --resync never reads stale while it checks on schedule.
	for _, a := range []*delivery.ApplierStatus{first.Status.Applier, e.getStage().Status.Applier} {
		asOf, _ := time.Parse(time.RFC3339, a.AsOf)
		if a.StaleAt != asOf.Add(2*cmp.Or(e.st.Resync, DefaultResync)).Format(time.RFC3339) || a.Stale(asOf.Add(cmp.Or(e.st.Resync, DefaultResync))) {
			t.Fatalf("staleAt: %+v", a)
		}
	}
	e.relabel(func(d *appsv1.Deployment) { d.Labels = nil })
	must(t, e.reconcileStage("payments-prod"))
	if a := e.getStage().Status.Applier; a.State != delivery.ApplierUnknown || a.Since != "2026-10-20T10:00:02Z" {
		t.Fatalf("a new result moves since: %+v", a)
	}
}

// TestApplierReadyNoApplier: a Stage whose OCIRepository API the cluster
// does not serve reads Ready=False NoApplier with the shared message.
func TestApplierReadyNoApplier(t *testing.T) {
	e := newEnv(t, stageObj(dA))
	e.st.Cluster.Client = interceptor.NewClient(e.c, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if kindOf(obj) == "OCIRepository" {
			return &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "source.toolkit.fluxcd.io", Kind: "OCIRepository"}, SearchedVersions: []string{"v1"}}
		}
		return c.Get(ctx, key, obj, opts...)
	}})
	c, _, err := e.st.applierReady(context.Background(), e.getStage())
	if err != nil || c == nil || c.Status != "False" || c.Reason != delivery.ReadyReasonNoApplier ||
		!strings.HasPrefix(c.Message, "no applier: install Flux or Argo CD") || !strings.Contains(c.Message, "CRD is not installed") {
		t.Fatalf("want Ready=False NoApplier: %+v %v", c, err)
	}
}

// TestDeliveryPausedCondition: the promoter writes DeliveryPaused next to
// Ready: True with RegistryUnreachable when the registry or the upstream
// records cannot be read, True with WatchFailed when the watch of the Stage's
// applier kind failed within the last resync, else False with Running.
func TestDeliveryPausedCondition(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	r := &StageReconciler{Now: func() time.Time { return now }}
	s := stageObj(dA)
	ready := delivery.Condition{Type: delivery.ConditionReady, Status: statusTrue, Reason: delivery.ConditionReady}
	for _, reason := range []string{delivery.ReadyReasonRegistryUnreadable, delivery.ReadyReasonUpstreamUnreadable} {
		c := r.pausedCond(s, notReady(reason, "cannot list"))
		if c.Type != delivery.ConditionDeliveryPaused || c.Status != statusTrue || c.Reason != delivery.PausedRegistryUnreachable || c.Message != "cannot list" {
			t.Errorf("%s: %+v", reason, c)
		}
	}
	if c := r.pausedCond(s, notReady(delivery.ReadyReasonCandidateNotFound, "x")); c.Status != statusFalse || c.Reason != delivery.PausedRunning {
		t.Errorf("another Ready reason pauses nothing: %+v", c)
	}
	if c := r.pausedCond(s, ready); c.Status != statusFalse || c.Reason != delivery.PausedRunning {
		t.Errorf("running (nil WatchHealth): %+v", c)
	}
	// A reconcile writes it beside Ready.
	e := newEnv(t, stageObj(dA), ociRepo("payments", dA, "", false))
	must(t, e.reconcileStage("payments-prod"))
	if c := conditionOf(e.getStage().Status.Conditions, delivery.ConditionDeliveryPaused); c == nil || c.Status != statusFalse || c.Reason != delivery.PausedRunning {
		t.Fatalf("conditions %+v", e.getStage().Status.Conditions)
	}
}

// TestDeliveryPausedWatchFailed: DeliveryPaused is True with WatchFailed
// while the watch of the Stage's applier kind failed within the last resync.
func TestDeliveryPausedWatchFailed(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	r := &StageReconciler{Now: func() time.Time { return now }}
	s := stageObj(dA)
	ready := delivery.Condition{Type: delivery.ConditionReady, Status: statusTrue, Reason: delivery.ConditionReady}
	for kind, gvk := range map[string]schema.GroupVersionKind{"": gvkOCIRepository, delivery.ApplierArgoCD: gvkApplication,
		delivery.ApplierHelmRelease: gvkHelmRelease} {
		at := now.Add(-30 * time.Second)
		r.WatchHealth = &WatchHealth{failed: map[string]time.Time{gvk.String(): at}}
		s.Spec.ApplyRef.Kind = kind
		if c := r.pausedCond(s, ready); c.Status != statusTrue || c.Reason != delivery.PausedWatchFailed || !strings.Contains(c.Message, gvk.Kind) {
			t.Errorf("%q watch failed: %+v", kind, c)
		}
		r.WatchHealth.failed[gvk.String()] = now.Add(-2 * DefaultResync)
		if c := r.pausedCond(s, ready); c.Status != statusFalse {
			t.Errorf("%q a failure older than the resync is over: %+v", kind, c)
		}
	}
}

// TestStatusWriteRefreshesTheStageInHand (452-R1, operator-02): a status
// write in one step of a reconcile reaches every later step. A stream
// conflict freezes the Stage, so the same reconcile raises no automatic
// promote, and the Stage in hand carries the server's resourceVersion.
func TestStatusWriteRefreshesTheStageInHand(t *testing.T) {
	s := stageObj(dA)
	s.Spec.Candidates.OCIRepositoryRef = &delivery.LocalRef{Name: "payments-candidates"}
	s.Status.Published = nil
	s.Status.Conditions = []delivery.Condition{{Type: ConditionRecordStoreReady, Status: "False", Reason: ReasonStreamConflict, Message: "fork"}}
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB))
	must(t, e.reconcileStage("payments-prod"))
	if !e.getStage().Status.Frozen {
		t.Fatal("the stream conflict did not freeze the Stage")
	}
	if ops := e.ops(); len(ops) != 0 {
		t.Fatalf("the reconcile that froze the Stage raised %d operations: %+v", len(ops), ops[0].Spec)
	}
	inHand := e.getStage()
	must(t, e.st.updateStatus(context.Background(), inHand, func(st *dv1.Stage) { st.Status.FrozenReason = "edited" }))
	if inHand.ResourceVersion != e.getStage().ResourceVersion || inHand.Status.FrozenReason != "edited" {
		t.Fatalf("the Stage in hand is stale: rv %s, reason %q", inHand.ResourceVersion, inHand.Status.FrozenReason)
	}
}
