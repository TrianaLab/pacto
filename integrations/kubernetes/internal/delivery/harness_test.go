/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	authnv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

const (
	ns         = "prod"
	dA         = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	dB         = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	dC         = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	c1         = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	c2         = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	c3         = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
	repo       = "reg.example/apps/payments"
	promoterSA = "system:serviceaccount:pacto-delivery:promoter"
	bot        = "system:serviceaccount:agents:bot"
	requester  = "dana@example.com"
)

var (
	gvkOCI = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"}
	gvkKs  = schema.GroupVersionKind{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "Kustomization"}
	// gvkGitRepository is a Flux GitRepository, which a Kustomization's
	// sourceRef names.
	gvkGitRepository = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "GitRepository"}
)

// fakeRegistry serves artifact annotations by digest and bundles by contract ref.
type fakeRegistry struct {
	contracts map[string]string // artifact digest -> contract ref
	bundles   map[string]*contract.Bundle
	hosts     []string
	annErr    error
	// layers are the deploy layers (Flux content) by artifact digest.
	layers map[string][]byte
}

func (f *fakeRegistry) Layer(_ context.Context, ref string, _ int64) (string, []byte, error) {
	_, d, _ := strings.Cut(ref, "@")
	if l, ok := f.layers[d]; ok {
		return delivery.FluxContentMediaType, l, nil
	}
	return "", nil, errors.New("no layer")
}

func (f *fakeRegistry) Annotations(_ context.Context, ref string) (map[string]string, error) {
	if f.annErr != nil {
		return nil, f.annErr
	}
	_, d, _ := strings.Cut(ref, "@")
	return map[string]string{delivery.ContractAnnotation: f.contracts[d]}, nil
}

func (f *fakeRegistry) Pull(_ context.Context, ref string) (*contract.Bundle, error) {
	if b, ok := f.bundles["oci://"+ref]; ok {
		return b, nil
	}
	return nil, errors.New("not found")
}

func contractRef(d string) string { return "oci://reg.example/pactos/payments@" + d }

func bundle(version string) *contract.Bundle {
	return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
		Service:   contract.Service{Name: "payments", Version: version, Owner: contract.Owner{Team: "team-payments"}},
		Readiness: passingReadiness()}}
}

// passingReadiness passes for a year after the harness clock, for promotes
// into a production Stage that are not about readiness.
func passingReadiness() *contract.Readiness {
	return &contract.Readiness{Expires: "2027-10-20",
		Claims: []contract.ReadinessClaim{{ID: "runbook", Type: "url", Status: contract.StatusDone, Evidence: "https://runbooks.example/payments", Weight: 1}}}
}

// fails names the calls the interceptor turns into errors, as "<verb>/<kind>",
// or "get/<kind>/<name>" for one object.
type fails map[string]bool

type env struct {
	t      *testing.T
	c      client.WithWatch
	op     *OperationReconciler
	st     *StageReconciler
	reg    *fakeRegistry
	now    time.Time
	fails  fails
	health *fakeHealth
	// rights answers each SubjectAccessReview by user: absent allows.
	rights map[string]bool
	// evalError is the evaluation error every refused review carries.
	evalError string
	// reviews are the SubjectAccessReviews the promoter asked, in order.
	reviews []authorizationv1.SubjectAccessReviewSpec
	// managed is the managedFields every unstructured workload Get returns:
	// the fake client keeps none.
	managed []metav1.ManagedFieldsEntry
	// tokens are the TokenRequests the promoter asked, in order.
	tokens []*authnv1.TokenRequest
	// mu guards fails and reg.hosts: RunChecks runs the gates concurrently.
	mu sync.Mutex
}

// setFail sets a fails entry from inside a running gate.
func (e *env) setFail(key string, v bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fails[key] = v
}

func (e *env) failing(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fails[key]
}

// fakeHealth is a health provider whose answer the test sets; it records
// every input it was asked about.
type fakeHealth struct {
	result delivery.Result
	inputs []delivery.GateInput
	during func() // runs while the check is in progress, as another writer would
	mu     sync.Mutex
}

func (f *fakeHealth) Check(_ context.Context, in delivery.GateInput, _ map[string]string) delivery.Verdict {
	f.mu.Lock()
	f.inputs = append(f.inputs, in)
	f.mu.Unlock()
	if f.during != nil {
		f.during()
	}
	return delivery.Verdict{Result: f.result, Message: "error ratio " + string(f.result),
		Citation: map[string]string{"query": `{"signal":"traces"}`}}
}

// gvkXEnvironment is the composite an environment offering's adapter writes.
var gvkXEnvironment = schema.GroupVersionKind{Group: "platform.acme.io", Version: "v1alpha1", Kind: "XEnvironment"}

func newScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = dv1.AddToScheme(s)
	for _, gvk := range []schema.GroupVersionKind{gvkOCI, gvkKs, gvkPacto, gvkApplication, gvkHelmRelease, gvkGitRepository, gvkXEnvironment} {
		s.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		s.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
	}
	return s
}

// servedMapper serves every kind of s, all namespaced, as an apiserver
// would: the fake client's own mapper serves none.
func servedMapper(s *runtime.Scheme) meta.RESTMapper {
	m := meta.NewDefaultRESTMapper(s.PrioritizedVersionsAllGroups())
	for gvk := range s.AllKnownTypes() {
		m.Add(gvk, meta.RESTScopeNamespace)
	}
	return m
}

func kindOf(obj runtime.Object) string {
	if u, ok := obj.(interface{ GetKind() string }); ok && u.GetKind() != "" {
		return strings.TrimSuffix(u.GetKind(), "List")
	}
	name := fmt.Sprintf("%T", obj)
	if reflect.TypeOf(obj).Elem().PkgPath() == reflect.TypeFor[dv1.Stage]().PkgPath() {
		name = strings.TrimPrefix(name, "*v1.")
	}
	return strings.TrimSuffix(name, "List")
}

func newEnv(t *testing.T, objs ...client.Object) *env {
	t.Helper()
	e := &env{t: t, now: time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC), fails: fails{}, rights: map[string]bool{}}
	e.reg = &fakeRegistry{
		contracts: map[string]string{dA: contractRef(c1), dB: contractRef(c2), dC: contractRef(c3)},
		bundles:   map[string]*contract.Bundle{contractRef(c1): bundle("1.0.0"), contractRef(c2): bundle("1.1.0"), contractRef(c3): bundle("2.0.0")},
	}
	scheme := newScheme()
	e.c = fake.NewClientBuilder().WithScheme(scheme).WithRESTMapper(servedMapper(scheme)).
		WithStatusSubresource(&dv1.Stage{}, &dv1.Operation{}, &dv1.Approval{}).
		WithIndex(&dv1.Approval{}, approvalOperationUID, approvalUID).
		// Every reconciler runs guarded, as the chart installs it.
		WithObjects(append(objs, guardPolicy(), guardBinding())...).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: e.interceptGet,
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if err := e.injected("list", list); err != nil {
					return err
				}
				return c.List(ctx, list, opts...)
			},
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if err := e.injected("create", obj); err != nil {
					return err
				}
				if sar, ok := obj.(*authorizationv1.SubjectAccessReview); ok {
					return e.review(sar)
				}
				if obj.GetUID() == "" { // the apiserver assigns one; the fake client does not
					obj.SetUID(types.UID("uid-" + obj.GetName()))
				}
				return c.Create(ctx, obj, opts...)
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				if err := e.injected("update", obj); err != nil {
					return err
				}
				return c.Update(ctx, obj, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				if err := e.injected("delete", obj); err != nil {
					return err
				}
				return c.Delete(ctx, obj, opts...)
			},
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if err := e.injected("patch", obj); err != nil {
					return err
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
			SubResourceCreate: func(ctx context.Context, c client.Client, sub string, obj, subObj client.Object, opts ...client.SubResourceCreateOption) error {
				if err := e.injected(sub, obj); err != nil {
					return err
				}
				if tr, ok := subObj.(*authnv1.TokenRequest); ok {
					e.tokens = append(e.tokens, tr)
				}
				return c.SubResource(sub).Create(ctx, obj, subObj, opts...)
			},
			SubResourceUpdate: func(ctx context.Context, c client.Client, sub string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
				if err := e.injected("status", obj); err != nil {
					return err
				}
				return c.Status().Update(ctx, obj, opts...)
			},
		}).Build()
	cluster := Cluster{Client: e.c, Registry: func(hosts ...string) delivery.Registry {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.reg.hosts = hosts
		return e.reg
	}}
	policy := delivery.ClassPolicy{ControllerUser: promoterSA, AgentGroups: []string{"pacto:agents"}, BreakGlassGroups: []string{"pacto:break-glass"}, TeamNarrowing: true}
	clock := func() time.Time { return e.now }
	guarded := []string{"pd-operation"}
	e.health = &fakeHealth{result: delivery.Pass}
	gates := NewGates(cluster, map[string]delivery.Gate{"mira": e.health})
	e.op = &OperationReconciler{Client: e.c, APIReader: e.c, Cluster: cluster, Policy: policy, Gates: gates, Now: clock, Poll: time.Second, heldChecks: &sync.Map{}, AdmissionPolicies: guarded}
	e.st = &StageReconciler{Client: e.c, APIReader: e.c, Cluster: cluster, Policy: policy, ClusterID: "cid", Gates: gates, Now: clock, Resync: time.Second, seen: &sync.Map{}, AdmissionPolicies: guarded}
	return e
}

// injected is the failure the test armed for verb on obj's kind, if any.
func (e *env) injected(verb string, obj runtime.Object) error {
	if e.failing(verb + "/" + kindOf(obj)) {
		return errors.New("injected " + verb + " failure")
	}
	return nil
}

// interceptGet fails an armed get, by kind or by kind and name, and stamps
// the managed fields the test set on every unstructured object it reads.
func (e *env) interceptGet(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object,
	opts ...client.GetOption) error {
	if err := e.injected("get", obj); err != nil {
		return err
	}
	if e.failing("get/" + kindOf(obj) + "/" + key.Name) {
		return errors.New("injected get failure")
	}
	err := c.Get(ctx, key, obj, opts...)
	if u, ok := obj.(*unstructured.Unstructured); ok && err == nil && e.managed != nil {
		u.SetManagedFields(e.managed)
	}
	return err
}

// review answers a SubjectAccessReview from the rights the test granted: a
// user with none recorded is allowed.
func (e *env) review(sar *authorizationv1.SubjectAccessReview) error {
	if e.failing("create/SubjectAccessReview") {
		return errors.New("injected review failure")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reviews = append(e.reviews, sar.Spec)
	allowed, ok := e.rights[sar.Spec.User]
	sar.Status.Allowed = allowed || !ok
	if !sar.Status.Allowed {
		sar.Status.EvaluationError = e.evalError
	}
	return nil
}

// errContains reports whether err is not nil and its message holds sub.
func errContains(err error, sub string) bool {
	return err != nil && strings.Contains(err.Error(), sub)
}

// stage returns a prod Stage running pointer, with pointer verified.
func stageObj(pointer string) *dv1.Stage {
	s := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "payments-prod"},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}, Environment: "prod",
			ApplyRef: delivery.ApplyRef{Name: "payments"}, Gates: delivery.Gates{Verify: delivery.VerifyGates{Window: "1m"}},
			Candidates: delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "payments-candidates"}}},
		// Every version the tests ship was published: Flux verified its signature.
		// The Stage is autonomous: the ladder tests set their own level.
		Status: delivery.StageStatus{Level: delivery.LevelAutonomous, Pointer: pointer, Stream: delivery.Stream{ID: "cid/prod/payments-prod"},
			Cluster: delivery.StageCluster{ID: "cid"}, Published: []string{dA, dB, dC}}}
	if pointer != "" {
		s.Status.Verified = []string{pointer}
	}
	return s
}

func ociRepo(name, digest, revision string, insecure bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"metadata": map[string]any{"namespace": ns, "name": name, "labels": map[string]any{ApplyRefLabel: "payments-prod"}},
		"spec":     map[string]any{"url": "oci://" + repo, "insecure": insecure, "ref": map[string]any{}},
	}}
	if digest != "" {
		_ = unstructured.SetNestedField(u.Object, digest, "spec", "ref", "digest")
	}
	if revision != "" {
		_ = unstructured.SetNestedField(u.Object, revision, "status", "artifact", "revision")
	}
	u.SetGroupVersionKind(gvkOCI)
	return u
}

// verifiedRepo is a candidate OCIRepository with spec.verify whose current
// revision Flux verified.
func verifiedRepo(name, revision string) *unstructured.Unstructured {
	u := ociRepo(name, "", revision, false)
	_ = unstructured.SetNestedField(u.Object, "cosign", "spec", "verify", "provider")
	_ = unstructured.SetNestedField(u.Object, "cosign-pub", "spec", "verify", "secretRef", "name")
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "SourceVerified", "status": "True",
		"message": "verified signature of revision " + revision}}, "status", "conditions")
	return u
}

func kustomization(name, source, ready, reason, applied, attempted string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"metadata": map[string]any{"namespace": ns, "name": name},
		"spec":     map[string]any{"sourceRef": map[string]any{"kind": "OCIRepository", "name": source}},
		"status": map[string]any{
			"lastAppliedRevision":   applied,
			"lastAttemptedRevision": attempted,
			"conditions":            []any{map[string]any{"type": "Ready", "status": ready, "reason": reason, "message": "m"}},
		},
	}}
	u.SetGroupVersionKind(gvkKs)
	return u
}

// helmReleaseObj is a labelled Flux HelmRelease run as its own service
// account, taking its chart from OCIRepository payments-chart, with the given
// Ready status, the chart digest it last released and the one it last
// attempted.
func helmReleaseObj(ready, reason, released, attempted string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{
		"metadata": map[string]any{"namespace": ns, "name": "payments", "labels": map[string]any{ApplyRefLabel: "payments-prod"}},
		"spec": map[string]any{"chartRef": map[string]any{"kind": "OCIRepository", "name": "payments-chart"},
			"serviceAccountName": "payments-deployer"},
		"status": map[string]any{
			"history":                     []any{map[string]any{"ociDigest": released, "status": "deployed"}},
			"lastAttemptedRevisionDigest": attempted,
			"conditions":                  []any{map[string]any{"type": "Ready", "status": ready, "reason": reason, "message": "m"}},
		},
	}}
	u.SetGroupVersionKind(gvkHelmRelease)
	return u
}

// chartRepo is the labelled chart OCIRepository of helmReleaseObj, pinned to
// digest and fetched at it.
func chartRepo(digest string) *unstructured.Unstructured {
	return ociRepo("payments-chart", digest, "latest@"+digest, false)
}

func pactoObj(name, service, contractDigest, status string, gen int64, deps ...map[string]any) *unstructured.Unstructured {
	depList := make([]any, 0, len(deps))
	for _, d := range deps {
		depList = append(depList, d)
	}
	u := &unstructured.Unstructured{Object: map[string]any{
		"metadata": map[string]any{"namespace": ns, "name": name},
		"status": map[string]any{
			"contractStatus":   status,
			"lastReconciledAt": "2026-10-20T10:00:00Z",
			"contract": map[string]any{"serviceName": service, "version": "1.0.0", "owner": map[string]any{"team": "team-" + service},
				"resolvedRef": "oci://reg.example/pactos/" + service + "@" + contractDigest},
			"dependencies": depList,
			"evaluatedRevision": map[string]any{"contractDigest": contractDigest,
				"workload": map[string]any{"kind": "Deployment", "name": service, "uid": "w-" + service, "generation": gen}},
		},
	}}
	u.SetGroupVersionKind(gvkPacto)
	return u
}

// deployment is a workload Kustomization payments applies: it carries the
// kustomize-controller labels, so the Stage's Flux applier reads Adopted.
func deployment(name string, gen, observed int64) *appsv1.Deployment {
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: types.UID("w-" + name), Generation: gen,
		Labels: map[string]string{"kustomize.toolkit.fluxcd.io/name": "payments", "kustomize.toolkit.fluxcd.io/namespace": ns}},
		Status: appsv1.DeploymentStatus{ObservedGeneration: observed}}
}

// argoDeployment is a workload Application payments in the Stage namespace
// applies: it carries that Application's tracking id.
func argoDeployment(name string, gen, observed int64) *appsv1.Deployment {
	d := deployment(name, gen, observed)
	d.Labels = nil
	d.Annotations = map[string]string{"argocd.argoproj.io/tracking-id": ns + "_payments:apps/Deployment:" + ns + "/" + name}
	return d
}

// helmDeployment is a workload HelmRelease payments applies: it carries the
// helm-controller labels.
func helmDeployment(name string, gen, observed int64) *appsv1.Deployment {
	d := deployment(name, gen, observed)
	d.Labels = map[string]string{"helm.toolkit.fluxcd.io/name": "payments", "helm.toolkit.fluxcd.io/namespace": ns}
	return d
}

func opObj(name, typ, from, to string, actor string, groups ...string) *dv1.Operation {
	facet := delivery.FacetPointer
	switch typ {
	case delivery.TypeUnfreeze, delivery.TypeFreeze:
		facet = delivery.FacetFreeze
	case delivery.TypeAutonomy:
		facet = delivery.FacetLevel
	case delivery.TypeAcknowledge:
		facet = delivery.FacetUpstream
	case delivery.TypeTrust:
		facet = delivery.FacetTrust
	}
	o := &dv1.Operation{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: types.UID("uid-" + name),
		CreationTimestamp: metav1.NewTime(time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC))},
		Spec: delivery.OperationSpec{Type: typ, Stage: "payments-prod", Facet: facet, Params: delivery.Params{From: from, To: to},
			Actor: delivery.Actor{User: actor, Groups: groups}}}
	// An agent names the person it acts for, someone no test approves as.
	if actor != promoterSA && (strings.HasPrefix(actor, "system:serviceaccount:") || slices.Contains(groups, "pacto:agents")) {
		o.Spec.OnBehalfOf = &delivery.Principal{User: requester}
	}
	controllerutil.AddFinalizer(o, dv1.RecordFinalizer)
	o.Spec.IntentDigest = delivery.IntentDigest(o.Spec, stageObj("").Spec)
	return o
}

func (e *env) reconcileOp(name string) reconcile.Result {
	e.t.Helper()
	res, err := e.op.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ns, Name: name}})
	if err != nil {
		e.t.Fatalf("reconcile %s: %v", name, err)
	}
	return res
}

func (e *env) reconcileOpErr(name string) error {
	_, err := e.op.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ns, Name: name}})
	return err
}

// drive reconciles name until it stops asking to run again right away.
func (e *env) drive(name string) *dv1.Operation {
	e.t.Helper()
	for range 20 {
		if res := e.reconcileOp(name); res.RequeueAfter != immediately {
			break
		}
	}
	return e.getOp(name)
}

func (e *env) getOp(name string) *dv1.Operation {
	e.t.Helper()
	o := &dv1.Operation{}
	if err := e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: name}, o); err != nil {
		e.t.Fatalf("get op %s: %v", name, err)
	}
	return o
}

func (e *env) getStage() *dv1.Stage {
	e.t.Helper()
	s := &dv1.Stage{}
	if err := e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: "payments-prod"}, s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) ociDigest(name string) string {
	e.t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCI)
	if err := e.c.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: name}, u); err != nil {
		e.t.Fatal(err)
	}
	d, _, _ := unstructured.NestedString(u.Object, "spec", "ref", "digest")
	return d
}

// apply simulates Flux applying digest: the OCIRepository fetched it and the
// Kustomization applied it.
func (e *env) apply(digest string) {
	e.t.Helper()
	ctx := context.Background()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCI)
	_ = e.c.Get(ctx, types.NamespacedName{Namespace: ns, Name: "payments"}, u)
	_ = unstructured.SetNestedField(u.Object, "latest@"+digest, "status", "artifact", "revision")
	if err := e.c.Update(ctx, u); err != nil {
		e.t.Fatal(err)
	}
	k := kustomization("payments", "payments", "True", "ReconciliationSucceeded", "latest@"+digest, "latest@"+digest)
	_ = e.c.Delete(ctx, k)
	if err := e.c.Create(ctx, k); err != nil {
		e.t.Fatal(err)
	}
}

// evaluate simulates the operator evaluating the contract of digest's artifact.
func (e *env) evaluate(contractDigest, status string) {
	e.t.Helper()
	ctx := context.Background()
	p := pactoObj("payments", "payments", contractDigest, status, 2)
	_ = e.c.Delete(ctx, p)
	if err := e.c.Create(ctx, p); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) create(objs ...client.Object) {
	e.t.Helper()
	for _, o := range objs {
		if err := e.c.Create(context.Background(), o); err != nil {
			e.t.Fatal(err)
		}
	}
}

// approve records a decision by a member of both teams the tests route
// questions to.
func (e *env) approve(op *dv1.Operation, name, by string, decision delivery.Decision) {
	e.t.Helper()
	e.approveAs(op, name, by, []string{"team-payments", "team-checkout"}, decision)
}

// approveAs is by deciding op as a person does: accepting every unknown its floor asks (delivery.AcceptsFor).
func (e *env) approveAs(op *dv1.Operation, name, by string, groups []string, decision delivery.Decision) {
	e.t.Helper()
	e.create(&dv1.Approval{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, CreationTimestamp: metav1.NewTime(e.now)},
		Spec: delivery.ApprovalSpec{Operation: op.Name, OperationUID: string(op.UID), IntentDigest: op.Spec.IntentDigest,
			Decision: decision, By: by, Groups: groups, AuthTime: e.now.Add(-time.Minute).Format(time.RFC3339), Note: "ok",
			Accepts: delivery.AcceptsFor(op.Status, decision)}})
}

func wantOutcome(t *testing.T, o *dv1.Operation, outcome delivery.Outcome, reason string) {
	t.Helper()
	if o.Status.Phase != delivery.PhaseConcluded || o.Status.Outcome != outcome || (reason != "" && o.Status.Reason != reason) {
		t.Fatalf("want %s/%s, got phase=%s outcome=%s reason=%s message=%s", outcome, reason, o.Status.Phase, o.Status.Outcome, o.Status.Reason, o.Status.Message)
	}
}

type (
	dv1Op       = dv1.Operation
	dv1Approval = dv1.Approval
)

var errTest = errors.New("test failure")

func metaNow(t time.Time) metav1.Time { return metav1.NewTime(t) }

func keyOf(name string) types.NamespacedName { return types.NamespacedName{Namespace: ns, Name: name} }

func (e *env) getApproval(name string) *dv1.Approval {
	e.t.Helper()
	a := &dv1.Approval{}
	if err := e.c.Get(context.Background(), keyOf(name), a); err != nil {
		e.t.Fatal(err)
	}
	return a
}

// setStage edits the Stage's status directly, as another writer would.
func (e *env) setStage(fn func(*delivery.StageStatus)) {
	e.t.Helper()
	s := e.getStage()
	fn(&s.Status)
	if err := e.c.Status().Update(context.Background(), s); err != nil {
		e.t.Fatal(err)
	}
}
