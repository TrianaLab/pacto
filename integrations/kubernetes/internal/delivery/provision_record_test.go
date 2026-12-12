/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// provisionRecEnv is a recorder whose registry holds payments 1.0.0 (c1)
// asking the postgresql offering for 10Gi.
func provisionRecEnv(t *testing.T) *recEnv {
	t.Helper()
	re := newRecEnv(t)
	re.env.reg.bundles[offRef] = offeringBundle(true)
	re.env.reg.bundles[contractRef(c1)] = withDatabase("1.0.0", 10)
	re.stage(3)
	return re
}

// provisionConcluded is a provision to c1 in staging that concluded outcome,
// its plan the changes c1 asks for over nothing.
func (re *recEnv) provisionConcluded(name string, seq int64, outcome delivery.Outcome, edit ...func(*dv1.Operation)) *dv1.Operation {
	re.t.Helper()
	to := planSources{re.rec.Cluster}.Contract(context.Background(), stageObject(re.getStage()), contractRef(c1))
	plan := delivery.PlanProvision(delivery.ProvisionInput{Environment: "staging", Namespace: ns, Service: delivery.ServiceRef{Name: "payments"}, To: to})
	if len(plan.Changes) != 1 {
		re.t.Fatalf("plan %+v", plan)
	}
	o := re.concluded(name, seq, outcome, func(o *dv1.Operation) {
		o.Spec.Type, o.Spec.Facet = delivery.TypeProvision, delivery.FacetProvision
		o.Spec.Params = delivery.Params{To: contractRef(c1), PlanDigest: delivery.ProvisionPlanDigest(plan.Changes)}
	})
	o.Status.Plan = &delivery.Plan{Provision: &plan}
	for _, f := range edit {
		f(o)
	}
	status := o.Status
	must(re.t, re.c.Update(context.Background(), o))
	o.Status = status
	must(re.t, re.c.Status().Update(context.Background(), o))
	return o
}

// intents reads cid's provision intents, verified with the recorder's key.
func (re *recEnv) intents() []deliveryrecord.SignedProvisionIntent {
	re.t.Helper()
	repo, err := ocireferrer.Open(re.rec.Store.Streams, ocireferrer.Options{})
	must(re.t, err)
	l, _, err := (&deliveryrecord.Reader{}).ListProvisionIntents(context.Background(), repo, delivery.ProvisionIntentStream("cid"), re.rec.Store.Verify, 0)
	must(re.t, err)
	return l
}

// provisionRefusals reads payments' provision refusals.
func (re *recEnv) provisionRefusals() []deliveryrecord.ProvisionRefusal {
	re.t.Helper()
	repo, err := ocireferrer.Open(re.rec.Store.Streams, ocireferrer.Options{})
	must(re.t, err)
	l, err := (&deliveryrecord.Reader{}).ListProvisionRefusals(context.Background(), repo, delivery.ServiceRef{Name: "payments"},
		func(b []byte) error { return re.rec.Store.Verify("", 0, b) })
	must(re.t, err)
	return l.Refusals
}

// recordOf is the id of the record of the operation uid.
func recordOf(recs []stored, uid string) string {
	for _, r := range recs {
		if r.Statement.Predicate.Intent.UID == uid {
			return r.ID
		}
	}
	return ""
}

// TestRecorderPushesProvisionIntentOnce: a succeeded provision leaves one
// signed intent at the next seq of the cluster's stream, citing its record
// and carrying the values its revision renders; a retry or a restart pushes
// none, and the next provision takes the next seq.
func TestRecorderPushesProvisionIntentOnce(t *testing.T) {
	re := provisionRecEnv(t)
	re.provisionConcluded("v1", 1, delivery.Succeeded)
	re.concluded("p2", 2, delivery.Succeeded) // a promote owes no intent
	re.reconcile()
	got := re.intents()
	if len(got) != 1 {
		t.Fatalf("intents %+v", got)
	}
	p := got[0].Intent
	recs := re.records()
	if p.Seq != 1 || p.Cluster != "cid" || p.Operation != "v1" || p.Record != recordOf(recs, "uid-v1") || p.Revision != contractRef(c1) ||
		len(p.Changes) != 1 || p.Changes[0].Values["storageGi"] != float64(10) {
		t.Fatalf("intent %+v (records %+v)", p, recs)
	}
	// A restart forgets what it read; the stream still holds it.
	re.rec.intentSeq, re.rec.intentRecords, re.rec.intents = nil, nil, deliveryrecord.Reader{}
	stage := re.getStage()
	w := &writer{Recorder: re.rec, stage: stage}
	must(t, w.provision(context.Background(), re.getOp("v1"), &stored{ID: recordOf(recs, "uid-v1")}))
	if n := len(re.intents()); n != 1 {
		t.Fatalf("a restart pushed again: %d", n)
	}
	must(t, w.provision(context.Background(), re.getOp("v1"), &stored{ID: "another-record"}))
	if got := re.intents(); len(got) != 2 || got[1].Intent.Seq != 2 || got[1].Intent.Record != "another-record" {
		t.Fatalf("the next intent takes the next seq: %+v", got)
	}
}

// TestRecorderPushesNoIntentForUnapprovedPlan: a provision whose revision no
// longer renders the approved changes leaves no intent but a signed
// refusal, is marked so the next provision plans from what was handed off
// before, and is released.
func TestRecorderPushesNoIntentForUnapprovedPlan(t *testing.T) {
	re := provisionRecEnv(t)
	re.provisionConcluded("v1", 1, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan.Provision.Changes[0].Class = "large" })
	re.provisionConcluded("v2", 2, delivery.Succeeded, func(o *dv1.Operation) { o.Spec.Params.To = "" })
	re.reconcile()
	if n := len(re.intents()); n != 0 {
		t.Fatalf("an intent for a plan nobody approved: %d", n)
	}
	v1 := re.getOp("v1")
	if v1.Status.Record == nil || v1.Annotations[delivery.NoIntentAnnotation] == "" {
		t.Fatalf("the operation was held or left unmarked: %+v", v1.ObjectMeta)
	}
	if got := re.provisionRefusals(); len(got) != 2 || got[0].Refusal.Codes[0] != refusal.PlanStale {
		t.Fatalf("refusals %+v", got)
	}
	if last := lastProvisioned([]dv1.Operation{*v1, *re.getOp("v2")}); last != "" {
		t.Errorf("a provision with no intent is what the next one plans from: %q", last)
	}
}

// TestRecorderRetriesAnUnmarkedUnapprovedPlan: a mark that cannot be
// written holds the record, so no refusal is signed for an operation that
// would still look handed off.
func TestRecorderRetriesAnUnmarkedUnapprovedPlan(t *testing.T) {
	re := provisionRecEnv(t)
	v1 := re.provisionConcluded("v1", 1, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan.Provision.Changes[0].Class = "large" })
	re.rec.Client = interceptor.NewClient(re.c, interceptor.Funcs{Update: func(context.Context, client.WithWatch, client.Object, ...client.UpdateOption) error {
		return errors.New("the apiserver is down")
	}})
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	if err := w.provision(context.Background(), v1, &stored{ID: "rec"}); err == nil || len(re.provisionRefusals()) != 0 {
		t.Fatalf("an unwritten mark was no error: %v", err)
	}
}

// TestRecorderMarksNoIntentByUpdate: the recorder's Role grants update on
// operations and never patch, so the mark is an update of a fresh read, and
// a conflict with the promoter is retried, not lost.
func TestRecorderMarksNoIntentByUpdate(t *testing.T) {
	re := provisionRecEnv(t)
	v1 := re.provisionConcluded("v1", 1, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan.Provision.Changes[0].Class = "large" })
	conflicts := 1
	re.rec.Client = interceptor.NewClient(re.c, interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return apierrors.NewForbidden(dv1.GroupVersion.WithResource("operations").GroupResource(), "v1", errors.New("the recorder may not patch operations"))
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if conflicts > 0 {
				conflicts--
				return apierrors.NewConflict(dv1.GroupVersion.WithResource("operations").GroupResource(), obj.GetName(), errors.New("the promoter wrote first"))
			}
			return c.Update(ctx, obj, opts...)
		},
	})
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	must(t, w.provision(context.Background(), v1, &stored{ID: "rec"}))
	if re.getOp("v1").Annotations[delivery.NoIntentAnnotation] == "" || conflicts != 0 || len(re.provisionRefusals()) != 1 {
		t.Fatalf("the mark was not written by update after the conflict: %+v", re.getOp("v1").ObjectMeta)
	}
	// A marked operation keeps its first reason; one that is gone is an error.
	marked := re.getOp("v1")
	must(t, w.markNoIntent(context.Background(), marked, "another reason"))
	if marked.Annotations[delivery.NoIntentAnnotation] == "another reason" {
		t.Fatal("the mark was overwritten")
	}
	gone := marked.DeepCopy()
	gone.Name = "gone"
	if err := w.markNoIntent(context.Background(), gone, "why"); err == nil {
		t.Fatal("marking an operation that is gone was no error")
	}
}

// TestRecorderRetriesAnUnreadProvisionRevision: a revision the registry does
// not answer for when the intent is due holds the record, never a
// succeeded provision with no intent.
func TestRecorderRetriesAnUnreadProvisionRevision(t *testing.T) {
	re := provisionRecEnv(t)
	v1 := re.provisionConcluded("v1", 1, delivery.Succeeded)
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	bundle := re.env.reg.bundles[contractRef(c1)]
	delete(re.env.reg.bundles, contractRef(c1))
	if err := w.provision(context.Background(), v1, &stored{ID: "rec"}); err == nil || len(re.intents()) != 0 {
		t.Fatalf("an unread revision was no error: %v", err)
	}
	if re.getOp("v1").Annotations[delivery.NoIntentAnnotation] != "" {
		t.Fatal("a transient read marked the operation")
	}
	re.env.reg.bundles[contractRef(c1)] = bundle
	must(t, w.provision(context.Background(), v1, &stored{ID: "rec"}))
	if n := len(re.intents()); n != 1 {
		t.Fatalf("intents %d", n)
	}
}

// TestRecorderRetriesAnUnreadSandboxOffering: a sandbox whose offering the
// registry does not answer for when the intent is due holds the record too.
func TestRecorderRetriesAnUnreadSandboxOffering(t *testing.T) {
	re := provisionRecEnv(t)
	sb := sandboxParams(re.now)
	offering := planSources{re.rec.Cluster}.Contract(context.Background(), stageObject(re.getStage()), sb.Ref())
	plan := delivery.PlanProvision(delivery.ProvisionInput{Environment: "staging", Namespace: ns, Service: delivery.ServiceRef{Name: "payments"},
		To: delivery.SandboxRevision(context.Background(), sb, offering)})
	sb.OfferingDigest = "sha256:" + strings.Repeat("9", 64)
	s1 := re.concluded("s1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Spec.Type, o.Spec.Facet, o.Spec.Params = delivery.TypeProvision, delivery.FacetProvision, delivery.Params{Sandbox: sb}
	})
	s1.Status.Plan = &delivery.Plan{Provision: &plan} // the plan approved before the registry stopped answering
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	if err := w.provision(context.Background(), s1, &stored{ID: "rec"}); err == nil || !strings.Contains(err.Error(), "for the intent of s1") || len(re.intents()) != 0 {
		t.Fatalf("an unread offering was no error: %v", err)
	}
}

// TestRecorderPushesProvisionRefusal: a provision a gate rejected leaves one
// signed refusal on the service's stream citing its record; a person's
// reject leaves none, and a restart pushes none again.
func TestRecorderPushesProvisionRefusal(t *testing.T) {
	re := provisionRecEnv(t)
	gateFail := func(o *dv1.Operation) {
		o.Status.Verdicts = []delivery.Verdict{{Gate: delivery.GateOffering, Phase: "pre", Result: delivery.Fail, Message: "postgresql is inferred",
			Citation: map[string]string{"code": string(refusal.OfferingNotAccepted), "next": "pacto block plan offering/postgresql --start inferred:<ref>"}}}
	}
	re.provisionConcluded("v1", 1, delivery.Rejected, gateFail)
	re.provisionConcluded("v2", 2, delivery.Rejected) // a person rejected it
	re.reconcile()
	got := re.provisionRefusals()
	recs := re.records()
	if len(got) != 1 || len(re.intents()) != 0 {
		t.Fatalf("refusals %+v", got)
	}
	if r := got[0].Refusal; r.Operation != "v1" || r.Record != recordOf(recs, "uid-v1") || r.Codes[0] != refusal.OfferingNotAccepted || r.Next != "pacto block plan offering/postgresql --start inferred:<ref>" {
		t.Fatalf("refusal %+v", r)
	}
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	must(t, w.provision(context.Background(), re.getOp("v1"), &stored{ID: recordOf(recs, "uid-v1")}))
	if n := len(re.provisionRefusals()); n != 1 {
		t.Fatalf("a restart pushed again: %d", n)
	}
}

// TestProvisionRecordFailuresHoldTheRecord: an intent or refusal that cannot
// be signed, written or listed is an error, and the operation is held.
func TestProvisionRecordFailuresHoldTheRecord(t *testing.T) {
	re := provisionRecEnv(t)
	v1 := re.provisionConcluded("v1", 1, delivery.Succeeded)
	anchor := deliveryrecord.AnchorTag(delivery.ProvisionIntentStream("cid"))
	re.reg.fault = func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/manifests/"+anchor) }
	re.reconcile()
	if re.getOp(v1.Name).Status.Record != nil {
		t.Fatal("an unwritable intent stream released the operation")
	}
	re.reg.fault = nil
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	rec := &stored{ID: "rec"}
	re.rec.Signer = failingSigner{}
	if err := w.provision(context.Background(), v1, rec); err == nil {
		t.Fatal("an unsignable intent was no error")
	}
	re.rec.Signer = edSigner(re.key)
	re.reg.fault = func(r *http.Request) bool { return r.Method == http.MethodPut }
	if err := w.provision(context.Background(), v1, rec); err == nil {
		t.Fatal("an unpushable intent was no error")
	}
	re.reg.fault = func(r *http.Request) bool {
		return r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/referrers/")
	}
	if err := w.provision(context.Background(), v1, rec); err == nil {
		t.Fatal("an unlistable intent stream was no error")
	}
	re.reg.fault = nil

	gateFail := func(o *dv1.Operation) {
		o.Status.Verdicts = []delivery.Verdict{{Gate: delivery.GateDestructive, Result: delivery.Fail, Citation: map[string]string{"code": "X"}}}
	}
	v2 := re.provisionConcluded("v2", 2, delivery.Rejected, gateFail)
	refusals := deliveryrecord.AnchorTag(delivery.ProvisionRefusalStream(delivery.ServiceRef{Name: "payments"}))
	re.reg.fault = func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/manifests/"+refusals) }
	if err := w.provision(context.Background(), v2, rec); err == nil {
		t.Fatal("an unwritable refusal stream was no error")
	}
	re.reg.fault = nil
	re.rec.Signer = failingSigner{}
	if err := w.provision(context.Background(), v2, rec); err == nil {
		t.Fatal("an unsignable refusal was no error")
	}
	re.rec.Signer = edSigner(re.key)
	re.reg.fault = func(r *http.Request) bool {
		return r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/referrers/")
	}
	if err := w.provision(context.Background(), v2, rec); err == nil {
		t.Fatal("an unlistable refusal stream was no error")
	}
}

// TestProvisionIntentVerifierScopesKeys: the recorder counts the intents of
// its own key and of keys listed for the cluster's stream, as the adapter
// does; a keys file that cannot be read or holds no key is an error.
func TestProvisionIntentVerifierScopesKeys(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	pem, _ := delivery.PublicKeyPEM(pub)
	own := delivery.TrustedKey{Name: "recorder", PublicKey: pem}
	verify, err := ProvisionIntentVerifier(own, "", "cid")
	must(t, err)
	sign := func(k ed25519.PrivateKey, cluster string) []byte {
		c := delivery.ProvisionChange{Action: delivery.ProvisionDelete, Name: "r", DeletionPolicy: delivery.DeletionDelete}
		p := delivery.ProvisionIntent{Cluster: cluster, Seq: 1, Stage: "payments-staging", PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
			Changes: []delivery.ProvisionIntentChange{{ProvisionChange: c}}}
		b, _, err := delivery.SignProvisionIntent(context.Background(), edSigner(k), delivery.NewProvisionIntentStatement(p))
		must(t, err)
		return b
	}
	if _, _, err := delivery.OpenProvisionIntent(sign(key, "cid"), verify); err != nil {
		t.Fatalf("its own intent: %v", err)
	}
	if _, _, err := delivery.OpenProvisionIntent(sign(key, "other"), verify); err == nil {
		t.Fatal("an intent of another cluster's stream verified")
	}
	if _, _, err := delivery.OpenProvisionIntent(sign(other, "cid"), verify); err == nil {
		t.Fatal("an unknown key's intent verified")
	}
	file := filepath.Join(t.TempDir(), "trust.yaml")
	if _, err := ProvisionIntentVerifier(own, file, "cid"); err == nil {
		t.Fatal("an unreadable keys file was no error")
	}
	must(t, os.WriteFile(file, []byte("keys: []\n"), 0o600))
	if _, err := ProvisionIntentVerifier(own, file, "cid"); err == nil {
		t.Fatal("an empty keys file was no error")
	}
	if _, err := ProvisionIntentVerifier(delivery.TrustedKey{Name: "bad", PublicKey: "x"}, "", "cid"); err == nil {
		t.Fatal("an unparsable own key was no error")
	}
}

// handoffs reads what cid handed the hub hub, verified with the recorder's
// key.
func (re *recEnv) handoffs(hub string) []deliveryrecord.SignedProvisionIntent {
	re.t.Helper()
	repo, err := ocireferrer.Open(re.rec.Store.Streams, ocireferrer.Options{})
	must(re.t, err)
	l, _, err := (&deliveryrecord.Reader{}).ListProvisionIntents(context.Background(), repo, delivery.ProvisionHandoffStream(hub, "cid"), re.rec.Store.Verify, 0)
	must(re.t, err)
	return l
}

// TestRecorderHandsControlPlaneChangeToHub: a change that renders on the
// hub is handed to it on this member's own hand-off stream of that hub, at
// that stream's seq, and never on this cluster's intent stream; a restart
// pushes it again to neither.
func TestRecorderHandsControlPlaneChangeToHub(t *testing.T) {
	re := provisionRecEnv(t)
	re.provisionConcluded("v1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Status.Plan.Provision.Changes[0].RendersOn, o.Status.Plan.Provision.Changes[0].Cluster = "control-plane", "hub"
		o.Spec.Params.PlanDigest = delivery.ProvisionPlanDigest(o.Status.Plan.Provision.Changes)
	})
	re.reconcile()
	got := re.handoffs("hub")
	if n := len(re.intents()); n != 0 || len(got) != 1 || got[0].Intent.Seq != 1 || got[0].Intent.Hub != "hub" || got[0].Intent.Cluster != "cid" {
		t.Fatalf("own %d, handed %+v", n, got)
	}
	re.rec.intentSeq, re.rec.intentRecords, re.rec.intents = nil, nil, deliveryrecord.Reader{}
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	must(t, w.provision(context.Background(), re.getOp("v1"), &stored{ID: got[0].Intent.Record}))
	must(t, w.pushIntent(context.Background(), got[0].Intent, nil, &stored{ID: got[0].Intent.Record})) // one stream already holds it
	if n := len(re.handoffs("hub")); n != 1 {
		t.Fatalf("a restart handed it again: %d", n)
	}
}

// TestRecorderPushesNoIntentWithoutPlan: a succeeded provision that holds
// no plan hands nothing to any adapter.
func TestRecorderPushesNoIntentWithoutPlan(t *testing.T) {
	re := provisionRecEnv(t)
	re.provisionConcluded("v1", 1, delivery.Succeeded, func(o *dv1.Operation) { o.Status.Plan = nil })
	re.reconcile()
	if n := len(re.intents()); n != 0 || len(re.provisionRefusals()) != 1 {
		t.Fatalf("intents %d, refusals %+v", n, re.provisionRefusals())
	}
}

// TestRecorderPushesRestoreIntent (A7, KB-S8-5): a succeeded restore leaves
// one signed intent whose one change is the restore, carrying what it
// restores and where, and the values the running revision renders.
func TestRecorderPushesRestoreIntent(t *testing.T) {
	re := provisionRecEnv(t)
	re.provisionConcluded("r1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Spec.Type, o.Spec.Facet = delivery.TypeRestore, delivery.FacetRestore
		c := &o.Status.Plan.Provision.Changes[0]
		c.Action, c.Replaces, c.Destructive = delivery.ProvisionRestore, []string{"StatefulSet/payments"}, true
		c.Restore = &delivery.RestoreParams{Configuration: c.Configuration, Snapshot: "nightly", TargetNamespace: ns}
		o.Spec.Params.Restore, o.Spec.Params.PlanDigest = c.Restore, delivery.ProvisionPlanDigest(o.Status.Plan.Provision.Changes)
	})
	re.reconcile()
	got := re.intents()
	if len(got) != 1 {
		t.Fatalf("intents %+v", got)
	}
	c := got[0].Intent.Changes[0]
	if c.Action != delivery.ProvisionRestore || c.Restore == nil || c.Restore.Snapshot != "nightly" || c.Values["storageGi"] != float64(10) {
		t.Fatalf("restore intent %+v", got[0].Intent)
	}
}

// TestRecorderPushesDeleteDataIntent: a succeeded delete-data leaves one
// signed intent whose one change lists exactly what the retire kept, about
// the revision the adapter's report of that retire is about, with no values:
// the running revision no longer declares the configuration.
func TestRecorderPushesDeleteDataIntent(t *testing.T) {
	re := provisionRecEnv(t)
	kept := []string{"Secret/payments-database-staging-app", "Cluster.postgresql.cnpg.io/payments-database-staging"}
	re.provisionConcluded("d1", 1, delivery.Succeeded, func(o *dv1.Operation) {
		o.Spec.Type, o.Spec.Facet = delivery.TypeDeleteData, delivery.FacetRestore
		o.Status.Plan.Provision.Revision = o.Spec.Params.To
		c := &o.Status.Plan.Provision.Changes[0]
		c.Action, c.Kept, c.Destructive, c.DeletionPolicy = delivery.ProvisionDeleteData, kept, true, delivery.DeletionDelete
		o.Spec.Params = delivery.Params{DeleteData: &delivery.DeleteDataParams{Configuration: c.Configuration},
			PlanDigest: delivery.ProvisionPlanDigest(o.Status.Plan.Provision.Changes)}
	})
	re.reconcile()
	got := re.intents()
	if len(got) != 1 {
		t.Fatalf("intents %+v", got)
	}
	p, c := got[0].Intent, got[0].Intent.Changes[0]
	if c.Action != delivery.ProvisionDeleteData || !slices.Equal(c.Kept, kept) || c.Values != nil || p.Revision == "" {
		t.Fatalf("delete-data intent %+v", p)
	}
}

// TestPushBuiltIntentErrors: an intent stream or a build that cannot be
// read is an error, retried, and so is a mark of no intent on an operation
// that is gone; none pushes an intent.
func TestPushBuiltIntentErrors(t *testing.T) {
	re := provisionRecEnv(t)
	v1 := re.provisionConcluded("v1", 1, delivery.Succeeded)
	w := &writer{Recorder: re.rec, stage: re.getStage()}
	none := func(error) error { t.Fatal("no intent owed"); return nil }
	unread := func() (delivery.ProvisionIntent, error, error) {
		return delivery.ProvisionIntent{}, nil, errors.New("registry down")
	}
	if err := w.pushBuiltIntent(context.Background(), v1, &stored{ID: "rec"}, unread, none); err == nil || err.Error() != "registry down" {
		t.Fatalf("an unread build was no error: %v", err)
	}
	gone := v1.DeepCopy()
	gone.Name = "gone"
	why := func() (delivery.ProvisionIntent, error, error) {
		return delivery.ProvisionIntent{}, errors.New("no intent owed"), nil
	}
	if err := w.pushBuiltIntent(context.Background(), gone, &stored{ID: "rec"}, why, none); err == nil || len(re.intents()) != 0 {
		t.Fatalf("an unwritten mark was no error: %v", err)
	}
	// An intent stream that cannot be read is an error before any build.
	re.rec.Store.Streams = "Not A Repository"
	never := func() (delivery.ProvisionIntent, error, error) {
		t.Fatal("built")
		return delivery.ProvisionIntent{}, nil, nil
	}
	if err := w.pushBuiltIntent(context.Background(), v1, &stored{ID: "rec"}, never, none); err == nil {
		t.Fatal("an unread intent stream was no error")
	}
}
