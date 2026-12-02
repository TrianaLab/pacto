/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	fakediscovery "k8s.io/client-go/discovery/fake"
	clienttesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
)

// The promoter CRD fingerprints the chart ships by default.
var defaultPromoters = []workloadmanager.Fingerprint{
	{Product: "Kargo", CRD: "stages.kargo.akuity.io"},
	{Product: "Kargo", CRD: "warehouses.kargo.akuity.io"},
	{Product: "Flux ImageUpdateAutomation", CRD: "imageupdateautomations.image.toolkit.fluxcd.io"},
}

func apiList(gv string, kinds ...string) *metav1.APIResourceList {
	l := &metav1.APIResourceList{GroupVersion: gv}
	for _, k := range kinds {
		l.APIResources = append(l.APIResources, metav1.APIResource{Name: strings.ToLower(k) + "s", Kind: k})
	}
	return l
}

var (
	kargoAPI = apiList("kargo.akuity.io/v1alpha1", "Stage", "Warehouse")
	fluxAPIs = []*metav1.APIResourceList{apiList("source.toolkit.fluxcd.io/v1", "OCIRepository"),
		apiList("kustomize.toolkit.fluxcd.io/v1", "Kustomization"), apiList("helm.toolkit.fluxcd.io/v2", "HelmRelease")}
)

// fakeDiscovery serves lists.
func fakeDiscovery(lists ...*metav1.APIResourceList) *fakediscovery.FakeDiscovery {
	return &fakediscovery.FakeDiscovery{Fake: &clienttesting.Fake{Resources: lists}}
}

// served is a Discovery of a cluster that serves lists.
func served(lists ...*metav1.APIResourceList) *Discovery {
	return &Discovery{Client: fakeDiscovery(lists...), Now: time.Now}
}

// brokenDiscovery fails to list the cluster's APIs with err.
type brokenDiscovery struct {
	discovery.DiscoveryInterface
	lists []*metav1.APIResourceList
	err   error
}

func (b brokenDiscovery) ServerGroupsAndResources() ([]*metav1.APIGroup, []*metav1.APIResourceList, error) {
	return nil, b.lists, b.err
}

// TestGateOnlyNamesServedPromoters: GateOnly names each product whose CRD
// the cluster serves once, and nothing when none is served or none is
// configured.
func TestGateOnlyNamesServedPromoters(t *testing.T) {
	c := Cluster{PromoterCRDs: append(defaultPromoters, workloadmanager.Fingerprint{Product: "Flux ImageUpdateAutomation",
		CRD: "imageupdateautomations.image.toolkit.fluxcd.io"})}
	c.Discovery = served(append(fluxAPIs, kargoAPI, apiList("image.toolkit.fluxcd.io/v1", "ImageUpdateAutomation"))...)
	if got := c.GateOnly(); !slices.Equal(got, []string{"Kargo", "Flux ImageUpdateAutomation"}) {
		t.Fatalf("owners %v", got)
	}
	c.Discovery = served(fluxAPIs...)
	if got := c.GateOnly(); got != nil {
		t.Fatalf("no promoter served: %v", got)
	}
	if got := (Cluster{}).GateOnly(); got != nil {
		t.Fatalf("no promoter configured reads nothing, even without discovery: %v", got)
	}
}

// TestPromoterCRDUnreadableIsGateOnly: a discovery that fails, a promoter's
// group that failed to list and no discovery at all read gate-only, and a
// pass then creates nothing; a failure of another group does not.
func TestPromoterCRDUnreadableIsGateOnly(t *testing.T) {
	for name, d := range map[string]*Discovery{
		"discovery fails": {Client: brokenDiscovery{err: errors.New("connection refused")}, Now: time.Now},
		"its group fails": {Client: brokenDiscovery{lists: fluxAPIs, err: &discovery.ErrGroupDiscoveryFailed{
			Groups: map[schema.GroupVersion]error{{Group: "kargo.akuity.io", Version: "v1alpha1"}: errors.New("503")}}}, Now: time.Now},
		"no discovery": nil,
	} {
		t.Run(name, func(t *testing.T) {
			pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
			pe.r.Cluster.PromoterCRDs, pe.r.Cluster.Discovery = defaultPromoters, d
			v := pe.pass(t)
			if !slices.Equal(v.PromotionOwnedBy, []string{GateOnlyUnknown}) {
				t.Fatalf("owners %v", v.PromotionOwnedBy)
			}
			wantCreatedNothing(t, pe, "staging")
		})
	}
	other := brokenDiscovery{lists: append(fluxAPIs, kargoAPI), err: &discovery.ErrGroupDiscoveryFailed{
		Groups: map[schema.GroupVersion]error{{Group: "metrics.k8s.io", Version: "v1beta1"}: errors.New("503")}}}
	c := Cluster{PromoterCRDs: defaultPromoters, Discovery: &Discovery{Client: other, Now: time.Now}}
	if got := c.GateOnly(); !slices.Equal(got, []string{"Kargo"}) {
		t.Fatalf("another group's failure: %v", got)
	}
}

// wantCreatedNothing fails unless the pass created no Stage, Flux object,
// deployer account or namespace for payments in env, and named why.
func wantCreatedNothing(t *testing.T, pe *placeEnv, env string) {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCIRepository)
	if pe.has(t, &dv1.Stage{}, env, "payments-"+env) || pe.has(t, u, env, "payments-"+env) ||
		pe.has(t, &corev1.ServiceAccount{}, env, "payments-deployer") || len(pe.state(t).Objects) != 0 {
		t.Fatalf("created %+v", pe.state(t).Objects)
	}
	if r := rowOf(t, pe.rows(t), "payments", env); r.Stage != "" || !strings.HasPrefix(r.Reason, "promotion owned by ") {
		t.Fatalf("row %+v", r)
	}
}

// TestGateOnlyCreatesNothing: with Kargo served, a pass under profile platform
// with namespace creation on creates no Stage, namespace or applier, retires
// nothing and names who owns promotion.
func TestGateOnlyCreatesNothing(t *testing.T) {
	pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
	pe.r.Cluster.PromoterCRDs, pe.r.Cluster.Discovery = defaultPromoters, served(append(fluxAPIs, kargoAPI)...)
	v := pe.pass(t)
	if !slices.Equal(v.PromotionOwnedBy, []string{"Kargo"}) {
		t.Fatalf("owners %v", v.PromotionOwnedBy)
	}
	wantCreatedNothing(t, pe, "staging")
	// A missing namespace a declared placement would create stays missing.
	pe = idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{})
	pe.r.Cluster.PromoterCRDs, pe.r.Cluster.Discovery = defaultPromoters, served(append(fluxAPIs, kargoAPI)...)
	pe.r.CreateNamespaces = true
	pe.r.Placement = func(context.Context) (*delivery.PlacementPolicy, string) {
		return &delivery.PlacementPolicy{Rules: []delivery.PlacementRule{{Name: "all", Environments: []string{"*"}, Namespace: "{service}-{environment}"}}}, ""
	}
	pe.pass(t)
	if pe.has(t, &corev1.Namespace{}, "", "payments-staging") || len(pe.state(t).Objects) != 0 {
		t.Fatalf("a namespace was created: %+v", pe.state(t).Objects)
	}
}

// TestGateOnlyWritesNoPointer: with a promoter served, the stage reconciler
// raises no automatic promote and says who owns promotion on Ready, which
// stays True, and an approved promote is rejected before the pointer moves.
func TestGateOnlyWritesNoPointer(t *testing.T) {
	s := stageObj(dA)
	e := newEnv(t, s, ociRepo("payments", dA, "latest@"+dA, false), verifiedRepo("payments-candidates", "latest@"+dB))
	e.st.Cluster.PromoterCRDs, e.st.Cluster.Discovery = defaultPromoters, served(kargoAPI)
	for range 3 {
		must(t, e.reconcileStage("payments-prod"))
	}
	if ops := e.ops(); len(ops) != 0 {
		t.Fatalf("an automatic promote under Kargo: %+v", ops)
	}
	if r := conditionOf(e.getStage().Status.Conditions, "Ready"); r == nil || r.Status != statusTrue ||
		r.Message != "promotion owned by Kargo: Pacto gates and writes no pointer" {
		t.Fatalf("ready %+v", r)
	}
	e = baseEnv(t, opObj("p1", delivery.TypePromote, dA, dB, bot))
	e.op.Cluster.PromoterCRDs, e.op.Cluster.Discovery = defaultPromoters, served(kargoAPI)
	o := e.drive("p1")
	wantOutcome(t, o, delivery.Rejected, "PromotionOwned")
	if o.Status.Message != "promotion owned by Kargo: Pacto gates and writes no pointer" {
		t.Fatalf("message %q", o.Status.Message)
	}
	if got := e.ociDigest("payments"); got != dA {
		t.Fatalf("the pointer moved to %s", got)
	}
}

// TestWorkloadPromoterFingerprintIsExternal: a workload a promoter's
// annotation marks reads external through the detector Split builds: the
// promoter runs the gates and writes no pointer for that Stage.
func TestWorkloadPromoterFingerprintIsExternal(t *testing.T) {
	d := deployment("payments", 2, 2)
	d.Labels = nil // no applier's own marks: the promoter's alone
	d.Annotations = map[string]string{"argocd-image-updater.argoproj.io/image-list": "payments=ghcr.io/acme/payments"}
	e := newEnv(t, d, pactoObj("payments", "payments", c1, "Compliant", 2))
	det, _ := workloadmanager.Fingerprints{Promoters: []workloadmanager.Fingerprint{
		{Product: "Argo CD Image Updater", Annotation: "argocd-image-updater.argoproj.io/image-list"}}}.Split()
	e.st.Cluster.Managers = workloadmanager.Detector{Extra: det}
	wantApplier(t, e.detect(stageObj(dA)), delivery.ApplierUnknown, "external", "complete", "external: Argo CD Image Updater manages Deployment payments")
}

// TestIDPNeverSelectsAnUnservedApplier: under profile platform on a cluster that
// does not serve the Flux kinds, or cannot tell, Pacto creates no applier,
// no deployer and no Stage, and a Stage applying through an unserved kind
// reads Ready NoApplier.
func TestIDPNeverSelectsAnUnservedApplier(t *testing.T) {
	for name, d := range map[string]*Discovery{
		"not served":      served(apiList("apps/v1", "Deployment")),
		"version missing": served(apiList("source.toolkit.fluxcd.io/v1beta2", "OCIRepository")),
		"cannot tell":     {Client: brokenDiscovery{err: errors.New("connection refused")}, Now: time.Now},
	} {
		t.Run(name, func(t *testing.T) {
			pe := idpEnv(t, contract.ArtifactManifests, interceptor.Funcs{}, namespace("staging"), namespace("production"))
			pe.r.Cluster.Discovery = d
			pe.pass(t)
			u := &unstructured.Unstructured{}
			u.SetGroupVersionKind(gvkOCIRepository)
			r := rowOf(t, pe.rows(t), "payments", "staging")
			if pe.has(t, u, "staging", "payments-staging") || pe.has(t, &corev1.ServiceAccount{}, "staging", "payments-deployer") ||
				pe.has(t, &dv1.Stage{}, "staging", "payments-staging") || r.Stage != "" || !strings.Contains(r.Reason, "OCIRepository") {
				t.Fatalf("row %+v state %+v", r, pe.state(t).Objects)
			}
		})
	}
	e := newEnv(t, stageObj(dA))
	e.st.Cluster.Client = interceptor.NewClient(e.c, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
		if kindOf(obj) == "OCIRepository" {
			return &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "source.toolkit.fluxcd.io", Kind: "OCIRepository"}, SearchedVersions: []string{"v1"}}
		}
		return c.Get(ctx, key, obj, opts...)
	}})
	if c, _, err := e.st.applierReady(context.Background(), e.getStage()); err != nil || c == nil || c.Reason != delivery.ReadyReasonNoApplier {
		t.Fatalf("want Ready=False NoApplier: %+v %v", c, err)
	}
}

// TestDiscoveryRefreshesOnAMiss: a cached discovery that misses is
// refreshed at most once per Refresh, so an API installed later is seen.
func TestDiscoveryRefreshesOnAMiss(t *testing.T) {
	fake := fakeDiscovery(fluxAPIs...)
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	d := &Discovery{Client: memory.NewMemCacheClient(fake), Refresh: time.Minute, Now: func() time.Time { return now }}
	c := Cluster{PromoterCRDs: defaultPromoters, Discovery: d}
	if got := c.GateOnly(); got != nil {
		t.Fatalf("nothing served yet: %v", got)
	}
	fake.Resources = append(fake.Resources, kargoAPI)
	if got := c.GateOnly(); got != nil {
		t.Fatalf("within the window the cache stands: %v", got)
	}
	now = now.Add(time.Minute)
	if got := c.GateOnly(); !slices.Equal(got, []string{"Kargo"}) {
		t.Fatalf("after the window Kargo is seen: %v", got)
	}
}

// TestGateOnlyUnknownHoldsAnApprovedPromote: when discovery cannot tell
// whether a promoter CRD is served, an approved promote is held with its
// approval kept and retried, never concluded Rejected as owned by another
// tool, and the pointer stays; once the check succeeds it moves.
func TestGateOnlyUnknownHoldsAnApprovedPromote(t *testing.T) {
	e := baseEnv(t, opObj("p1", delivery.TypePromote, dA, dC, bot))
	e.create(pactoObj("checkout", "checkout", c3, "Compliant", 1,
		map[string]any{"name": "payments", "ref": "oci://reg.example/pactos/payments", "required": true, "compatibility": "^1.0.0"}))
	o := e.drive("p1")
	e.op.Cluster.PromoterCRDs = defaultPromoters
	e.op.Cluster.Discovery = &Discovery{Client: brokenDiscovery{err: errors.New("the apiserver timed out")}, Now: time.Now}
	e.approveAs(o, "ok", "bob", []string{"team-checkout"}, delivery.Approve)
	o = e.drive("p1")
	if o.Status.Phase != delivery.PhaseHeld || o.Status.Reason != "Waiting" || len(o.Status.Approvals) != 0 ||
		o.Status.Message != "bob approved; Pacto could not check whether another tool owns promotion: it gates and writes no pointer until it can; retrying" {
		t.Fatalf("want held with the approval kept: %s %s %q %+v", o.Status.Phase, o.Status.Reason, o.Status.Message, o.Status.Approvals)
	}
	if got := e.ociDigest("payments"); got != dA {
		t.Fatalf("the pointer moved to %s", got)
	}
	e.op.Cluster.Discovery = served(fluxAPIs...)
	if o = e.drive("p1"); o.Status.Phase != delivery.PhaseRunning || len(o.Status.Approvals) != 1 {
		t.Fatalf("the one approval moves it once the check succeeds: %s %+v", o.Status.Phase, o.Status.Approvals)
	}
}
