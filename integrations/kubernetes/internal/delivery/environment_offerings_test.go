/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// envOfferingRef is the accepted vcluster environment offering every
// environment here is built from.
const envOfferingRef = "oci://reg.example/offerings/environment-vcluster:1.0.0@sha256:" + "4b" + "2a000000000000000000000000000000000000000000000000000000000000"

// envOfferingBundle produces a cluster on one target that needs no
// ProviderConfig, with a size parameter.
func envOfferingBundle() *contract.Bundle {
	schema := `{"type":"object","additionalProperties":false,"properties":{` +
		`"target":{"type":"string","enum":["in-cluster"],"default":"in-cluster","x-pacto-tier":"tunable"},` +
		`"size":{"type":"integer","minimum":1,"maximum":10,"x-pacto-tier":"tunable"}}}`
	return &contract.Bundle{FS: fstest.MapFS{"cluster.schema.json": {Data: []byte(schema)}},
		Contract: &contract.Contract{PactoVersion: "2.6",
			Service:        contract.Service{Name: "environment-vcluster", Version: "1.0.0", Offering: "environment-vcluster"},
			Capabilities:   []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}},
			Configurations: []contract.Configuration{{Name: "cluster", Schema: "cluster.schema.json"}}}}
}

// envAccepting accepts every offering's signature.
func envAccepting(_ context.Context, refs []string) []delivery.OfferingRevision {
	out := make([]delivery.OfferingRevision, 0, len(refs))
	for _, r := range refs {
		out = append(out, delivery.OfferingRevision{Ref: r, Declarers: ciTeamOwnsAll(), Signature: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci@acme", SignerRepository: acmeRepo, SignerWorkflow: acmeRepo + "/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: acmeRepoID, SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}})
	}
	return out
}

// envWorld is a promoter world with no Stage, whose environment pass holds
// the accepted revisions given.
type envWorld struct {
	*env
	envs *EnvironmentReconciler
}

func newEnvWorld(t *testing.T, accepted ...delivery.AcceptedRevision) *envWorld {
	t.Helper()
	e := newEnv(t)
	e.reg.bundles[envOfferingRef] = envOfferingBundle()
	e.op.Cluster.Offerings = envAccepting
	r := &EnvironmentReconciler{Client: e.c, APIReader: e.c, Namespace: ns, Now: func() time.Time { return e.now }, Policy: e.op.Policy,
		Cluster: e.op.Cluster, ProvisionEnvironments: true}
	r.declared = declared{accepted: accepted, read: true}
	e.op.Environments = r
	return &envWorld{env: e, envs: r}
}

// payments090 is payments 0.9.0, accepted and signed by publisher (kind
// class), declaring envs.
func payments090(publisher string, class delivery.ActorClass, envs ...contract.Environment) delivery.AcceptedRevision {
	return delivery.AcceptedRevision{Service: delivery.ServiceRef{Name: "payments"}, Revision: "oci://reg.example/pactos/payments@" + c1, Digest: c1,
		Contract:  &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "payments", Version: "0.9.0", Owner: contract.Owner{Team: "team-payments"}}, Environments: envs},
		Publisher: publisher, ActorKind: string(class)}
}

// pr482 is the temporary preview pr-482, expiring at expires, built from
// the vcluster offering with size.
func pr482(expires string, size int) contract.Environment {
	return contract.Environment{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: expires,
		Offering: &contract.EnvironmentOffering{Ref: envOfferingRef, Compatibility: "^1.0.0", Values: map[string]any{"size": size}}}
}

const (
	envLater   = "2026-10-21T10:00:00Z" // after the world's clock
	envEarlier = "2026-10-19T10:00:00Z" // before it
)

// raise runs the raising half of an environment pass that read every
// service.
func (w *envWorld) raise() *placementState {
	w.t.Helper()
	accepted, _ := w.envs.lastDeclared()
	st := &placementState{accepted: accepted, complete: true, namespaces: map[string]bool{}}
	list := &corev1.NamespaceList{}
	must(w.t, w.c.List(context.Background(), list))
	for _, n := range list.Items {
		st.namespaces[n.Name] = true
	}
	w.envs.raiseEnvironments(context.Background(), st)
	return st
}

// envOps lists the operations of environment name.
func (w *envWorld) envOps(name string) []dv1.Operation {
	w.t.Helper()
	list := &dv1.OperationList{}
	must(w.t, w.c.List(context.Background(), list, client.MatchingLabels{delivery.EnvironmentOperationLabel: name}))
	return list.Items
}

// onlyEnvOp is the one operation of environment name.
func (w *envWorld) onlyEnvOp(name string) dv1.Operation {
	w.t.Helper()
	ops := w.envOps(name)
	if len(ops) != 1 {
		w.t.Fatalf("operations of %s: %+v", name, ops)
	}
	return ops[0]
}

// applied is a concluded, succeeded operation of environment name that
// handed off a, at seq.
func (w *envWorld) applied(name, opName string, seq int64, a delivery.EnvironmentApplied) {
	w.t.Helper()
	o := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: opName, UID: types.UID("uid-" + opName),
		Labels: map[string]string{delivery.EnvironmentOperationLabel: name}},
		Spec: delivery.OperationSpec{Type: delivery.TypeProvision, Environment: name, Facet: delivery.FacetProvision, Actor: delivery.Actor{User: promoterSA}}}
	w.create(o)
	o.Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Succeeded, Seq: seq, Environment: &a}
	must(w.t, w.c.Status().Update(context.Background(), o))
}

// TestRaiseEnvironmentForContractDeclaration: a preview the newest accepted
// revision declares on an offering gets one Stage-less provision operation
// in the delivery namespace, labelled with its environment, bound to its
// intent and carrying the record finalizer.
func TestRaiseEnvironmentForContractDeclaration(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.raise()
	o := w.onlyEnvOp("pr-482")
	s := o.Spec
	if s.Environment != "pr-482" || s.Stage != "" || s.Type != delivery.TypeProvision || s.Params.To != "oci://reg.example/pactos/payments@"+c1 ||
		s.Actor.User != promoterSA || s.IntentDigest != delivery.IntentDigest(s, delivery.StageSpec{}) || s.Params.PlanDigest == "" ||
		!strings.HasPrefix(s.Reason, "create environment pr-482") || !controllerutil.ContainsFinalizer(&o, dv1.RecordFinalizer) || o.Namespace != ns {
		t.Fatalf("operation %+v", o)
	}
}

// TestRevisionEnvironmentsBounded: one accepted revision raises the
// provision operations of at most delivery.MaxRevisionEnvironments
// environments; the pass says the rest were not read, so a contract of an
// older version with no maxItems cannot flood the delivery namespace
// (sec-c p12 F13).
func TestRevisionEnvironmentsBounded(t *testing.T) {
	envs := make([]contract.Environment, 0, delivery.MaxRevisionEnvironments+3)
	for i := range delivery.MaxRevisionEnvironments + 3 {
		e := pr482(envLater, 2)
		e.Name = fmt.Sprintf("pr-%03d", i)
		envs = append(envs, e)
	}
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, envs...))
	st := w.raise()
	if n := len(w.envOps("pr-000")); n != 1 {
		t.Fatalf("the first environment raised %d operations", n)
	}
	if n := len(w.envOps(fmt.Sprintf("pr-%03d", delivery.MaxRevisionEnvironments))); n != 0 {
		t.Fatalf("an environment past the bound raised %d operations", n)
	}
	if !slices.ContainsFunc(st.unread, func(u string) bool {
		return strings.Contains(u, "declares 35 environments with an offering; only the first 32 are provisioned")
	}) {
		t.Fatalf("unread %q", st.unread)
	}
}

// TestEnvironmentOperationRecordsDeclarer: requestedBy is the declaring
// revision's verified publisher with its actor kind, agent included.
func TestEnvironmentOperationRecordsDeclarer(t *testing.T) {
	w := newEnvWorld(t, payments090("agent@acme", delivery.ClassAgent, pr482(envLater, 2)))
	w.raise()
	if by := w.onlyEnvOp("pr-482").Spec.RequestedBy; by == nil || by.Subject != "agent@acme" || by.Class != delivery.ClassAgent {
		t.Fatalf("requestedBy %+v", by)
	}
	w2 := newEnvWorld(t, payments090("", "", pr482(envLater, 2)))
	w2.raise()
	if by := w2.onlyEnvOp("pr-482").Spec.RequestedBy; by != nil {
		t.Fatalf("an unsigned revision names nobody: %+v", by)
	}
}

// TestRaiseEnvironmentForRung: a rung of delivery.environments.offerings
// gets its operation with no revision and nobody named, and a person
// decides it, since a rung is persistent.
func TestRaiseEnvironmentForRung(t *testing.T) {
	w := newEnvWorld(t)
	w.envs.EnvironmentOfferings = map[string]contract.EnvironmentOffering{"staging": {Ref: envOfferingRef, Compatibility: "^1.0.0", Values: map[string]any{"size": 3}}}
	w.raise()
	o := w.onlyEnvOp("staging")
	if o.Spec.Params.To != "" || o.Spec.RequestedBy != nil {
		t.Fatalf("operation %+v", o.Spec)
	}
	got := w.drive(o.Name)
	if got.Status.Phase != delivery.PhaseHeld || !strings.Contains(got.Status.Question, "rung of the installation ladder") {
		t.Fatalf("a rung waits for a person: %+v", got.Status)
	}
}

// TestNoSecondOpenEnvironmentOperation: one open operation per
// environment, and a concluded refusal of the same change stands.
func TestNoSecondOpenEnvironmentOperation(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.raise()
	w.raise()
	o := w.onlyEnvOp("pr-482")
	o.Status = delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Rejected, Seq: 1}
	must(t, w.c.Status().Update(context.Background(), &o))
	w.raise()
	if n := len(w.envOps("pr-482")); n != 1 {
		t.Fatalf("a refused change is raised again: %d operations", n)
	}
}

// TestInferredEnvironmentNeverProvisioned: an environment declared with no
// offering, or one the cluster only advertises, raises nothing; nor does
// anything while provisioning environments is off.
func TestInferredEnvironmentNeverProvisioned(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, contract.Environment{Name: "staging"}))
	w.create(ladderPacto("staging", "payments"))
	w.raise()
	if ops := w.envOps("staging"); len(ops) != 0 {
		t.Fatalf("an advertised environment raised %+v", ops)
	}
	off := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	off.envs.ProvisionEnvironments = false
	off.raise()
	if ops := off.envOps("pr-482"); len(ops) != 0 {
		t.Fatalf("off raised %+v", ops)
	}
}

// TestExpiryRaisesDelete: once the declared expiry passed, the environment
// created temporary gets its delete raised, which runs with no person.
func TestExpiryRaisesDelete(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envEarlier, 2)))
	w.applied("pr-482", "created", 1, delivery.EnvironmentApplied{Action: delivery.ProvisionCreate, Lifetime: contract.EnvironmentTemporary,
		Expires: envEarlier, Owner: "team-payments", OfferingDigest: "sha256:4b2a", Values: `{"size":2}`})
	w.raise()
	var del dv1.Operation
	for _, o := range w.envOps("pr-482") {
		if o.Name != "created" {
			del = o
		}
	}
	if !strings.Contains(del.Spec.Reason, "expired temporary environment") {
		t.Fatalf("delete %+v", del.Spec)
	}
	got := w.drive(del.Name)
	wantOutcome(t, got, delivery.Succeeded, "HandedOff")
	if got.Status.Seq != 2 || got.Status.Environment == nil || got.Status.Environment.Action != delivery.ProvisionDelete {
		t.Fatalf("status %+v", got.Status)
	}
}

// TestDroppedDeclarationRaisesDeleteThatWaits: an environment no accepted
// revision declares any more gets a delete a person decides
// (EnvironmentDeleteNeedsPerson). A pass that did not read every service
// raises it too, naming what it could not read as unknown, so a person's
// retire never stalls behind an unread entry (found on #654); a later pass
// read in full raises no second one. The delete names the offering the
// environment was created from, read from its creation record: the adapter
// finds the kind to delete by it (run 9's invoices-preview delete named none
// and was never carried out).
func TestDroppedDeclarationRaisesDeleteThatWaits(t *testing.T) {
	w := newEnvWorld(t)
	w.applied("pr-482", "created", 1, delivery.EnvironmentApplied{Action: delivery.ProvisionCreate, Lifetime: contract.EnvironmentTemporary,
		Expires: envLater, Offering: envOfferingRef, OfferingDigest: "sha256:4b2a", Values: `{"size":2}`})
	unread := "1 organization index entries could not be read or were refused: 1a2b3c-0.9.0"
	w.envs.raiseEnvironments(context.Background(), &placementState{complete: false, partial: []string{unread}, namespaces: map[string]bool{}})
	ops := w.envOps("pr-482")
	if len(ops) != 2 {
		t.Fatalf("a partial pass stayed silent: %+v", ops)
	}
	del := ops[0]
	if del.Name == "created" {
		del = ops[1]
	}
	got := w.drive(del.Name)
	if got.Status.Phase != delivery.PhaseHeld || !strings.Contains(got.Status.Plan.Verdicts[len(got.Status.Plan.Verdicts)-1].Citation["code"], string(refusal.EnvironmentDeleteNeedsPerson)) {
		t.Fatalf("status %+v", got.Status)
	}
	if got.Status.Plan.Floor.Decision != delivery.AcceptUnknown ||
		!slices.ContainsFunc(got.Status.Plan.Verdicts, func(v delivery.Verdict) bool {
			return v.Result == delivery.Unknown && strings.Contains(v.Message, "unknown: "+unread+", so a revision Pacto did not read may still declare environment pr-482")
		}) {
		t.Fatalf("the delete does not name what was unread: %+v", got.Status.Plan)
	}
	if c := got.Status.Plan.Provision.Changes; len(c) != 1 || c[0].Action != delivery.ProvisionDelete || c[0].Offering != "environment-vcluster" {
		t.Fatalf("the delete names no offering the adapter can find the kind by: %+v", c)
	}
	w.raise()
	if n := len(w.envOps("pr-482")); n != 2 {
		t.Fatalf("a pass read in full raised a second delete: %d operations", n)
	}
}

// TestRaiseEnvironmentFailures: a list that fails leaves the pass partial,
// a create that fails is missed, and an offering that cannot be read
// raises nothing.
func TestRaiseEnvironmentFailures(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.fails["list/Operation"] = true
	if st := w.raise(); len(st.unread) != 1 || !strings.Contains(st.unread[0], "the environment operations") {
		t.Fatalf("unread %v", st.unread)
	}
	w.fails["list/Operation"] = false
	w.fails["create/Operation"] = true
	if st := w.raise(); len(st.missed) != 1 || !strings.Contains(st.missed[0], "environment pr-482") {
		t.Fatalf("missed %v", st.missed)
	}
	w.fails["create/Operation"] = false
	delete(w.reg.bundles, envOfferingRef)
	w.raise()
	if ops := w.envOps("pr-482"); len(ops) != 0 {
		t.Fatalf("an unread offering raised %+v", ops)
	}
	w.reg.bundles[envOfferingRef] = &contract.Bundle{}
	if o := w.envs.environmentOffering(context.Background(), envOfferingRef); o.Err == "" {
		t.Fatal("a bundle with no contract must read as an error")
	}
	w.envs.Cluster.Offerings = nil
	w.reg.bundles[envOfferingRef] = envOfferingBundle()
	if o := w.envs.environmentOffering(context.Background(), envOfferingRef); o.Signature != nil || o.Block.Name != "environment-vcluster" {
		t.Fatalf("offering %+v", o)
	}
}

// TestUnacceptedRevisionRaisesNoEnvironment: the declaration counts only
// from the bundle the publisher check accepts, never from a registry push
// alone; once accepted, the pass raises its environment.
func TestUnacceptedRevisionRaisesNoEnvironment(t *testing.T) {
	pe := newPlaceEnv(t, interceptor.Funcs{}, namespace("staging"))
	pe.r.ProvisionEnvironments = true
	pe.r.Policy = delivery.ClassPolicy{ControllerUser: promoterSA}
	pe.bundles.bundles[envOfferingRef] = envOfferingBundle()
	c := delivered("payments", pr482("2026-11-24T10:00:00Z", 2))
	pe.publish(t, "payments", nil, nil) // listed in the index, accepted by nobody
	pe.bundles.bundles["oci://"+pe.root+"/payments@"+acceptedDigest] = &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
	pe.pass(t)
	list := &dv1.OperationList{}
	must(t, pe.c.List(t.Context(), list))
	if len(list.Items) != 0 {
		t.Fatalf("an unaccepted revision raised %+v", list.Items)
	}
	if accepted, read := pe.r.lastDeclared(); !read || len(accepted) != 0 {
		t.Fatalf("declared %v %v", accepted, read)
	}
	pe.publish(t, "payments", c, nil)
	pe.accepted["payments"].Identity.Subject, pe.accepted["payments"].Identity.Issuer = "ci@acme", "https://token.actions.githubusercontent.com"
	pe.accepted["payments"].At = "2026-11-23T09:00:00Z"
	pe.pass(t)
	must(t, pe.c.List(t.Context(), list))
	if len(list.Items) != 1 || list.Items[0].Spec.Params.To != "oci://"+pe.root+"/payments@"+acceptedDigest || list.Items[0].Spec.RequestedBy.Subject != "ci@acme" ||
		list.Items[0].Spec.RequestedBy.Issuer != "https://token.actions.githubusercontent.com" {
		t.Fatalf("operations %+v", list.Items)
	}
}

// TestLastDeclaredWithNoReconciler: no environment pass reads nothing.
func TestLastDeclaredWithNoReconciler(t *testing.T) {
	var r *EnvironmentReconciler
	if _, read := r.lastDeclared(); read {
		t.Fatal("no reconciler read declarations")
	}
}

// TestRaiseEnvironmentCreatesItsNamespace: each environment gets a
// namespace of its own the adapter writes its composite in, labelled as
// one Pacto manages, with the composition's installer account bound to the
// installer ClusterRole there alone; a failed create is reported and the
// operation still raised. Nothing is created in the shared namespace the
// organization provisions its Secrets in (S-18).
func TestRaiseEnvironmentCreatesItsNamespace(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.envs.InstallerRole = "pacto-delivery-composition-installer"
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	w.fails["create/*v1.Namespace"] = true
	if st := w.raise(); len(st.missed) != 1 || !strings.Contains(st.missed[0], "Namespace "+envNS) || len(w.envOps("pr-482")) != 1 {
		t.Fatalf("missed %v", st.missed)
	}
	w.fails["create/*v1.Namespace"] = false
	st := w.raise()
	if len(st.missed) != 0 || len(st.state.Objects) != 3 {
		t.Fatalf("missed %v, state %+v", st.missed, st.state)
	}
	n := &corev1.Namespace{}
	must(t, w.c.Get(context.Background(), client.ObjectKey{Name: envNS}, n))
	if n.Labels[delivery.ManagedLabel] != delivery.ManagedBy || n.Annotations[delivery.KeepAnnotation] != "true" {
		t.Fatalf("namespace %+v", n.ObjectMeta)
	}
	rb := &rbacv1.RoleBinding{}
	must(t, w.c.Get(context.Background(), client.ObjectKey{Namespace: envNS, Name: delivery.InstallerAccount}, rb))
	if rb.RoleRef.Kind != "ClusterRole" || rb.RoleRef.Name != w.envs.InstallerRole || len(rb.Subjects) != 1 ||
		rb.Subjects[0].Namespace != envNS || rb.Subjects[0].Name != delivery.InstallerAccount {
		t.Fatalf("binding %+v", rb)
	}
	if err := w.c.Get(context.Background(), client.ObjectKey{Name: delivery.EnvironmentNamespace}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the shared namespace was created: %v", err)
	}
	// Once they exist a pass with the same state leaves them.
	w.envs.raiseEnvironments(context.Background(), &placementState{accepted: st.accepted, complete: true, state: st.state,
		namespaces: map[string]bool{envNS: true}})
	if len(st.state.Objects) != 3 {
		t.Fatalf("state %+v", st.state)
	}
}

// TestRaiseEnvironmentInstallerRetried: a namespace created while its
// installer binding failed gets the binding on the next pass.
func TestRaiseEnvironmentInstallerRetried(t *testing.T) {
	w := newEnvWorld(t, payments090("ci@acme", delivery.ClassCI, pr482(envLater, 2)))
	w.envs.InstallerRole = "pacto-delivery-composition-installer"
	w.fails["create/RoleBinding"] = true
	st := w.raise()
	if len(st.missed) != 1 || !strings.Contains(st.missed[0], "RoleBinding") {
		t.Fatalf("missed %v", st.missed)
	}
	w.fails["create/RoleBinding"] = false
	envNS := delivery.EnvironmentNamespaceOf("pr-482")
	next := &placementState{accepted: st.accepted, complete: true, state: st.state, namespaces: map[string]bool{envNS: true}}
	w.envs.raiseEnvironments(context.Background(), next)
	if len(next.missed) != 0 {
		t.Fatalf("missed %v", next.missed)
	}
	must(t, w.c.Get(context.Background(), client.ObjectKey{Namespace: envNS, Name: delivery.InstallerAccount}, &rbacv1.RoleBinding{}))
}

// TestKeepDeclaredSaysAPartialRead: a pass that read the declarations in
// part, naming nothing, is kept as partial.
func TestKeepDeclaredSaysAPartialRead(t *testing.T) {
	r := &EnvironmentReconciler{}
	r.keepDeclared(&placementState{})
	if _, read := r.lastDeclared(); !read || len(r.declared.partial) != 1 {
		t.Fatalf("%+v", r.declared)
	}
}
