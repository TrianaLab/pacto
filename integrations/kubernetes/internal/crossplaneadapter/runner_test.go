/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-logr/logr/funcr"
	"github.com/google/go-containerregistry/pkg/registry"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/managedfields"
	dynfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

const (
	cid          = "cid"
	adapterNS    = "pacto-system"
	stateName    = "pacto-crossplane-adapter-state"
	offeringRepo = "ghcr.io/acme/offerings/postgresql"
	offeringDig  = "sha256:4b2a000000000000000000000000000000000000000000000000000000000000"
	consumerRef  = "ghcr.io/acme/invoices@sha256:7c1e000000000000000000000000000000000000000000000000000000000000"
)

var xrGVR = schema.GroupVersionResource{Group: "database.acme.io", Version: "v1beta1", Resource: "postgresqlinstances"}

// offeringSchemaJSON is the postgresql offering: a class enum, a size and a
// password the adapter never lists.
const offeringSchemaJSON = `{"type":"object","properties":{
  "class":{"type":"string","enum":["small","large"]},
  "storageGB":{"type":"integer"},
  "password":{"type":"string","format":"password"},
  "auth":{"type":"object","properties":{"token":{"type":"string","writeOnly":true}}}}}`

func offeringBundle(schemaJSON string) *contract.Bundle {
	return &contract.Bundle{
		Contract: &contract.Contract{Service: contract.Service{Name: "postgresqlinstance", Version: "1.0.0"}, Configurations: []contract.Configuration{{Name: "values"}, {Name: "provisioning", Schema: "configuration/schema.json"}}},
		FS:       fstest.MapFS{"configuration/schema.json": {Data: []byte(schemaJSON)}},
	}
}

// adapterEnv is a runner over an in-process registry, a fake cluster with
// the v2 PostgreSQLInstance XRD and an Evidence Server that keeps what it
// takes.
type adapterEnv struct {
	t        *testing.T
	repo     *remote.Repository
	key      ed25519.PrivateKey // the recorder's key
	trustDir string
	dyn      *dynfake.FakeDynamicClient
	kube     client.Client
	runner   *Runner
	evidence *httptest.Server
	status   int // what the Evidence Server answers; 0 is 202
	mu       sync.Mutex
	got      []evidenceenvelope.Envelope
	logs     []string
	ready    bool // created objects report Ready
	adapter  ed25519.PrivateKey
}

func newAdapterEnv(t *testing.T, objs ...runtime.Object) *adapterEnv {
	t.Helper()
	e := &adapterEnv{t: t, ready: true}
	inner := registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0)))
	srv := httptest.NewServer(inner)
	t.Cleanup(srv.Close)
	var err error
	e.repo, err = ocireferrer.Open(strings.TrimPrefix(srv.URL, "http://")+"/records", ocireferrer.Options{})
	must(t, err)
	must(t, ocireferrer.Push(t.Context(), e.repo, deliveryrecord.Anchor(delivery.ProvisionIntentStream(cid))))
	_, e.key, _ = ed25519.GenerateKey(rand.Reader)
	_, e.adapter, _ = ed25519.GenerateKey(rand.Reader)
	e.trustDir = t.TempDir()
	e.writeTrust(SignerFile, e.key, nil)
	// The hub places every service on every member in team-billing.
	e.writePlacement(delivery.PlacementRule{Name: "all", Environments: []string{"*"}, Namespace: "team-billing"})

	e.dyn = fakeCluster(t, func() bool { return e.ready }, objs...)
	e.kube = fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: stateName}}).Build()

	e.evidence = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/evidence/v1/envelopes" {
			http.NotFound(w, r)
			return
		}
		var env evidenceenvelope.Envelope
		must(t, json.NewDecoder(r.Body).Decode(&env))
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.status != 0 {
			http.Error(w, "nope", e.status)
			return
		}
		e.got = append(e.got, env)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(e.evidence.Close)
	e.runner = e.newRunner()
	return e
}

// fakeCluster is a cluster serving the v2 PostgreSQLInstance XRD whose API
// server tracks field managers with its own field manager, so a create
// records an Update manager and an unforced apply conflicts as it does on a
// real one, and where Crossplane marks a created object Ready while ready
// holds.
func fakeCluster(t *testing.T, ready func() bool, objs ...runtime.Object) *dynfake.FakeDynamicClient {
	t.Helper()
	v2 := xrd(t, "xrd-v2.yaml")
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		xrdV2: "CompositeResourceDefinitionList", xrdV1: "CompositeResourceDefinitionList", xrGVR: "PostgreSQLInstanceList",
	}, append([]runtime.Object{&v2}, objs...)...)
	fm := xrFieldManager(t)
	dyn.PrependReactor("create", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		ca := a.(k8stesting.CreateActionImpl)
		u := ca.GetObject().(*unstructured.Unstructured)
		out, err := fm.Update(newXR(), u, ca.CreateOptions.FieldManager)
		must(t, err)
		u.SetManagedFields(out.(*unstructured.Unstructured).GetManagedFields())
		if ready() {
			markReady(u)
		}
		return false, nil, nil
	})
	dyn.PrependReactor("patch", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		pa := a.(k8stesting.PatchActionImpl)
		if pa.GetPatchType() != types.ApplyPatchType {
			return false, nil, nil
		}
		live, err := dyn.Tracker().Get(xrGVR, pa.GetNamespace(), pa.GetName())
		if err != nil {
			return true, nil, err
		}
		applied := &unstructured.Unstructured{}
		must(t, json.Unmarshal(pa.GetPatch(), &applied.Object))
		opts := pa.GetPatchOptions()
		out, err := fm.Apply(live, applied, opts.FieldManager, opts.Force != nil && *opts.Force)
		if err != nil {
			return true, nil, err
		}
		return true, out, dyn.Tracker().Update(xrGVR, out, pa.GetNamespace())
	})
	// Crossplane reads a paused XR paused.
	dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := dyn.Tracker().Get(xrGVR, a.GetNamespace(), a.(k8stesting.GetAction).GetName())
		if err != nil || u.(*unstructured.Unstructured).GetAnnotations()[annotationPaused] != "true" || pausedUnread {
			return false, nil, nil
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		_ = unstructured.SetNestedSlice(o.Object, []any{map[string]any{"type": "Synced", "status": "False", "reason": "ReconcilePaused"}}, "status", "conditions")
		return true, o, nil
	})
	return dyn
}

// pausedUnread makes the fake Crossplane never read a paused XR paused.
var pausedUnread bool

// xrFieldManager is the API server's field manager of the PostgreSQLInstance
// kind, schemaless as for a CRD that preserves unknown fields.
func xrFieldManager(t *testing.T) *managedfields.FieldManager {
	t.Helper()
	gvk := xrGVR.GroupVersion().WithKind("PostgreSQLInstance")
	fm, err := managedfields.NewDefaultFieldManager(managedfields.NewDeducedTypeConverter(), unstructuredScheme{}, unstructuredScheme{},
		unstructuredScheme{}, gvk, gvk.GroupVersion(), "", nil)
	must(t, err)
	return fm
}

func newXR() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(xrGVR.GroupVersion().WithKind("PostgreSQLInstance"))
	return u
}

// unstructuredScheme converts, defaults and creates unstructured objects of
// one version, as the API server does for a CRD.
type unstructuredScheme struct{}

func (unstructuredScheme) Convert(in, out, _ any) error {
	out.(*unstructured.Unstructured).Object = runtime.DeepCopyJSON(in.(*unstructured.Unstructured).Object)
	return nil
}

func (unstructuredScheme) ConvertToVersion(in runtime.Object, _ runtime.GroupVersioner) (runtime.Object, error) {
	return in, nil
}

func (unstructuredScheme) ConvertFieldLabel(_ schema.GroupVersionKind, label, value string) (string, string, error) {
	return label, value, nil
}

func (unstructuredScheme) Default(runtime.Object) {}

func (unstructuredScheme) New(gvk schema.GroupVersionKind) (runtime.Object, error) {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	return u, nil
}

// newRunner is a fresh runner of the env, as after a restart.
func (e *adapterEnv) newRunner() *Runner {
	verify, handoffs, err := LoadVerifier(e.trustDir, cid)
	must(e.t, err)
	placement, err := LoadHandoffPlacement(e.trustDir)
	must(e.t, err)
	adapterKey := e.adapter
	return &Runner{Repo: e.repo, Verify: verify, Handoffs: handoffs, Cluster: cid, Placement: placement, Registry: "ghcr.io/acme", Dynamic: e.dyn, Client: e.kube, Namespace: adapterNS, State: stateName,
		Pull: func(_ context.Context, ref string) (*contract.Bundle, error) {
			if ref != offeringRepo+"@"+offeringDig {
				return nil, errors.New("no such offering " + ref)
			}
			return offeringBundle(offeringSchemaJSON), nil
		},
		EvidenceURL: e.evidence.URL + "/", Key: adapterKey, KeyID: KeyID(adapterKey), ReadyBound: time.Nanosecond,
		Log: funcr.New(func(_, args string) { e.mu.Lock(); e.logs = append(e.logs, args); e.mu.Unlock() }, funcr.Options{})}
}

// writeTrust writes a trust file trusting key's public key for streams.
func (e *adapterEnv) writeTrust(name string, key ed25519.PrivateKey, streams []string) {
	e.t.Helper()
	der, _ := x509.MarshalPKIXPublicKey(key.Public())
	b, _ := json.Marshal(delivery.TrustConfig{Keys: []delivery.TrustedKey{{
		PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), Streams: streams}}})
	must(e.t, os.WriteFile(filepath.Join(e.trustDir, name), b, 0o600))
}

func markReady(u *unstructured.Unstructured) {
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": "True"}}, "status", "conditions")
}

// intent is invoices' intent at seq with one change of action.
func intent(seq int64, action string, values map[string]any) delivery.ProvisionIntent {
	c := change(action)
	c.OfferingRepository, c.OfferingDigest = offeringRepo, offeringDig
	if action == delivery.ProvisionDelete {
		values = nil
	}
	return delivery.ProvisionIntent{Cluster: cid, Seq: seq, Stage: "invoices-staging", Namespace: "team-billing", Environment: "staging",
		Service: svc, Revision: consumerRef, PlanDigest: delivery.ProvisionPlanDigest([]delivery.ProvisionChange{c}),
		Changes: []delivery.ProvisionIntentChange{{ProvisionChange: c, Values: values}}, Record: "rec-" + string(rune('0'+seq))}
}

func values(storage int) map[string]any {
	return map[string]any{"class": "small", "storageGB": storage, "password": "s3cret"}
}

// push signs p with key and pushes it on the stream it names, without the
// checks PushProvisionIntent makes.
func (e *adapterEnv) push(key ed25519.PrivateKey, p delivery.ProvisionIntent) {
	e.t.Helper()
	e.pushOn(p.Stream(), key, p)
}

// pushOn signs p with key and pushes it on stream, whatever p names.
func (e *adapterEnv) pushOn(stream string, key ed25519.PrivateKey, p delivery.ProvisionIntent) {
	e.t.Helper()
	kp, _ := signing.FromPrivateKey(key)
	b, _, err := delivery.SignProvisionIntent(e.t.Context(), signing.Keyed(kp, ""), delivery.NewProvisionIntentStatement(p))
	must(e.t, err)
	must(e.t, ocireferrer.Push(e.t.Context(), e.repo, deliveryrecord.Anchor(stream)))
	_, err = deliveryrecord.Push(e.t.Context(), e.repo, stream, capabilities.ReferrersNative,
		delivery.PredicateProvisionIntent, b, map[string]string{deliveryrecord.AnnUID: p.Record})
	must(e.t, err)
}

func (e *adapterEnv) tick() {
	e.t.Helper()
	must(e.t, e.runner.Tick(e.t.Context()))
}

func (e *adapterEnv) object() *unstructured.Unstructured {
	e.t.Helper()
	u, err := e.dyn.Resource(xrGVR).Namespace("team-billing").Get(e.t.Context(), change("").Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	must(e.t, err)
	return u
}

func (e *adapterEnv) lastSeq() string {
	cm := &corev1.ConfigMap{}
	must(e.t, e.kube.Get(e.t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	return cm.Data[StateKey]
}

// reports are the observations the Evidence Server took, each verified
// with the runner's key.
func (e *adapterEnv) reports() []evidence.Observation {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	ts := evidenceenvelope.MapTrustStore{e.runner.KeyID: {PublicKey: e.runner.Key.Public().(ed25519.PublicKey), ProducerID: ProducerID,
		AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}}}
	var out []evidence.Observation
	for _, env := range e.got {
		if err := evidenceenvelope.Verify(env, ts, time.Now()); err != nil {
			e.t.Fatalf("report does not verify: %v", err)
		}
		if env.EvidenceSet.ContractRef != "oci://"+consumerRef || env.EvidenceSet.Subject.Name != "ghcr.io/acme/invoices/staging/configuration/database" {
			e.t.Fatalf("report set %+v", env.EvidenceSet)
		}
		out = append(out, env.EvidenceSet.Observations...)
	}
	return out
}

func (e *adapterEnv) logged(s string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, l := range e.logs {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

func provisioned(t *testing.T, o evidence.Observation) evidence.ProvisionedObservation {
	t.Helper()
	p, err := o.GetProvisionedObservation()
	if err != nil {
		t.Fatalf("not an observed report: %+v %v", o, err)
	}
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunnerAppliesVerifiedIntent(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	u := e.object()
	if u == nil || u.GetAnnotations()[AnnotationIntentSeq] != "1" || u.GetAnnotations()[AnnotationIntentRecord] != "rec-1" ||
		u.GetLabels()[LabelService] != "invoices" || e.lastSeq() != "1" {
		t.Fatalf("object %+v, state %q", u, e.lastSeq())
	}
	if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Observed {
		t.Fatalf("reports %+v", r)
	}
	// A second tick finds nothing new.
	e.tick()
	if len(e.reports()) != 1 {
		t.Fatal("an applied intent ran twice")
	}
}

// TestRunnerAdmitsAPersonsIntentPastTheBudget: under mode warn a person's
// approval confirmed the estimate, so the adapter applies their intent.
func TestRunnerAdmitsAPersonsIntentPastTheBudget(t *testing.T) {
	e := newAdapterEnv(t)
	zero := 0.0
	e.runner.Budget = block.Budget{Monthly: &zero, Currency: "USD", Mode: block.BudgetWarn}
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.RequestedBy = &delivery.PublisherIdentity{Issuer: "https://issuer.example", Subject: "alice@example.com", Class: delivery.ClassHuman}
	e.push(e.key, p)
	e.tick()
	if e.object() == nil {
		t.Fatalf("a person's confirmed intent was not applied: %v", e.logs)
	}
}

// TestRunnerWritesAClusterScopedXR: for a Cluster XRD the adapter creates,
// updates, reports, finds gone and deletes the cluster-scoped XR named for
// the change's namespace and name, and its reports name it with no
// namespace.
func TestRunnerWritesAClusterScopedXR(t *testing.T) {
	e := newAdapterEnv(t)
	x, err := e.dyn.Resource(xrdV2).Get(t.Context(), "postgresqlinstances.database.acme.io", metav1.GetOptions{})
	must(t, err)
	_ = unstructured.SetNestedField(x.Object, "Cluster", "spec", "scope")
	_, err = e.dyn.Resource(xrdV2).Update(t.Context(), x, metav1.UpdateOptions{})
	must(t, err)
	name := delivery.ClusterResourceName("team-billing", change("").Name)
	get := func() *unstructured.Unstructured {
		u, err := e.dyn.Resource(xrGVR).Get(t.Context(), name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil
		}
		must(t, err)
		return u
	}
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	u := get()
	if got, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "storageGB"); u.GetLabels()[adapterkit.LabelNamespace] != "team-billing" || got != float64(30) {
		t.Fatalf("object %+v, logs %v", u, e.logs)
	}
	ref := "PostgreSQLInstance " + name
	if p := provisioned(t, e.reports()[1]); p.Phase != evidence.PhaseReady || p.ExternalRef != ref {
		t.Fatalf("report %+v", p)
	}
	must(t, e.dyn.Tracker().Delete(xrGVR, "", name))
	e.tick()
	if r := e.reports(); len(r) != 3 || provisioned(t, r[2]).Reason != GoneReason || provisioned(t, r[2]).ExternalRef != ref {
		t.Fatalf("reports %+v", r)
	}
	e.push(e.key, intent(3, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.push(e.key, intent(4, delivery.ProvisionDelete, nil))
	e.tick()
	if r := e.reports(); get() != nil || provisioned(t, r[len(r)-1]).Phase != evidence.PhaseDeleting || provisioned(t, r[len(r)-1]).ExternalRef != ref {
		t.Fatalf("reports %+v, logs %v", r, e.logs)
	}
}

func TestRunnerReportsReadyWithUsageNotReported(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if p.Phase != evidence.PhaseReady || !p.UsageNotReported || p.Provider != "postgresql" || p.Environment != "staging" ||
		p.ExternalRef != "PostgreSQLInstance team-billing/"+change("").Name || len(p.Mismatches) != 0 {
		t.Fatalf("report %+v", p)
	}
}

// TestRunnerReportsConnectionSecret: the report names the connection Secret
// the intent names, so the fleet can read whether the workload references it.
func TestRunnerReportsConnectionSecret(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].ConnectionSecret = "invoices-database-staging"
	e.push(e.key, p)
	e.tick()
	if got := provisioned(t, e.reports()[0]); got.ConnectionSecret != "invoices-database-staging" {
		t.Fatalf("report %+v", got)
	}
}

func TestRunnerReportsMismatch(t *testing.T) {
	e := newAdapterEnv(t)
	// The composition defaults the size: the object reads 10, not 20.
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		_ = unstructured.SetNestedField(o.Object, int64(10), "spec", "storageGB")
		_ = unstructured.SetNestedField(o.Object, "other", "spec", "password")
		return true, o, nil
	})
	v := values(20)
	v["auth"] = map[string]any{"token": "t"}
	e.push(e.key, intent(1, delivery.ProvisionCreate, v))
	e.tick()
	if p := provisioned(t, e.reports()[0]); strings.Join(p.Mismatches, ",") != "storageGB" {
		t.Fatalf("mismatches %v", p.Mismatches)
	}
}

func TestRunnerWaitsForReady(t *testing.T) {
	e := newAdapterEnv(t)
	e.ready = false
	gets := 0
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if gets++; gets == 3 { // the existence check, one read Provisioning, then Ready
			u, _ := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
			markReady(u.(*unstructured.Unstructured))
			must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
		}
		return false, nil, nil
	})
	e.runner.ReadyBound, e.runner.ReadyPoll = time.Minute, time.Millisecond
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if p := provisioned(t, e.reports()[0]); p.Phase != evidence.PhaseReady {
		t.Fatalf("phase %s", p.Phase)
	}
	// Past the bound it reports what it saw.
	e2 := newAdapterEnv(t)
	e2.ready = false
	clock := time.Now().Add(-time.Hour)
	e2.runner.ReadyBound, e2.runner.ReadyPoll = time.Second, time.Millisecond
	e2.runner.Now = func() time.Time { clock = clock.Add(400 * time.Millisecond); return clock }
	e2.push(e2.key, intent(1, delivery.ProvisionCreate, values(20)))
	e2.tick()
	if p := provisioned(t, e2.reports()[0]); p.Phase != evidence.PhaseRequested {
		t.Fatalf("phase %s", p.Phase)
	}
	// A tick whose context ends while it waits applies nothing more.
	e3 := newAdapterEnv(t)
	e3.ready = false
	e3.runner.ReadyBound, e3.runner.ReadyPoll = time.Minute, time.Hour
	e3.push(e3.key, intent(1, delivery.ProvisionCreate, values(20)))
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := e3.runner.Tick(ctx); !errors.Is(err, context.DeadlineExceeded) || e3.lastSeq() != "" {
		t.Fatalf("tick %v, state %q", err, e3.lastSeq())
	}
}

// TestRunnerWaitsOutATransientFailed: Crossplane writes Synced False for any
// reconcile error, a write conflict included, and clears it on the next
// reconcile; a resource that reads Failed once and then Ready reports Ready,
// and one that keeps reading Failed for failedSettle reports Failed.
func TestRunnerWaitsOutATransientFailed(t *testing.T) {
	failed := func(u *unstructured.Unstructured) {
		_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Synced", "status": "False"}}, "status", "conditions")
	}
	for _, tc := range []struct {
		name  string
		ready bool
		want  evidence.ProvisionPhase
	}{{"transient", true, evidence.PhaseReady}, {"held", false, evidence.PhaseFailed}} {
		e := newAdapterEnv(t)
		e.ready = false
		gets := 0
		e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
			gets++
			u, _ := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
			switch {
			case gets == 3 || (gets > 3 && !tc.ready): // the existence check and the apply's read, then Failed
				failed(u.(*unstructured.Unstructured))
			case gets > 3:
				markReady(u.(*unstructured.Unstructured))
			}
			if gets > 2 {
				must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
			}
			return false, nil, nil
		})
		clock := time.Now().Add(-time.Hour)
		e.runner.ReadyBound, e.runner.ReadyPoll = time.Hour, time.Millisecond
		e.runner.Now = func() time.Time { clock = clock.Add(10 * time.Second); return clock }
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		if p := provisioned(t, e.reports()[0]); p.Phase != tc.want {
			t.Fatalf("%s: phase %s", tc.name, p.Phase)
		}
	}
}

func TestAdapterRefusesUnverifiedIntent(t *testing.T) {
	e := newAdapterEnv(t)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	e.push(other, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if e.object() != nil || e.lastSeq() != "" || len(e.reports()) != 0 {
		t.Fatal("an intent no trusted key signed was applied")
	}
}

func TestAdapterRefusesIntentFromUnscopedRecorderKey(t *testing.T) {
	e := newAdapterEnv(t)
	_, extra, _ := ed25519.GenerateKey(rand.Reader)
	e.writeTrust(RecordTrustFile, extra, nil) // a delivery.recorder.trust key for every stream
	e.runner = e.newRunner()
	e.push(extra, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if e.object() != nil {
		t.Fatal("a record key that signs every stream minted an intent")
	}
}

func TestAdapterRefusesIntentFromOtherClusterRecorder(t *testing.T) {
	e := newAdapterEnv(t)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	e.writeTrust(RecordTrustFile, other, []string{delivery.ProvisionIntentStream("other")})
	e.runner = e.newRunner()
	e.push(other, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if e.object() != nil {
		t.Fatal("another cluster's recorder minted an intent")
	}
	// The same key scoped to this cluster's stream may.
	e.writeTrust(RecordTrustFile, other, []string{delivery.ProvisionIntentStream(cid)})
	e.runner = e.newRunner()
	e.tick()
	if e.object() == nil {
		t.Fatal("a key scoped to this cluster's stream was refused")
	}
}

func TestAdapterRefusesOtherClusterIntent(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Cluster = "other"
	e.pushOn(delivery.ProvisionIntentStream(cid), e.key, p)
	e.tick()
	if e.object() != nil {
		t.Fatal("another cluster's intent was applied")
	}
}

func TestAdapterRefusesIntentWithWrongPlanDigest(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Class = "large" // not the change the approval covered
	e.push(e.key, p)
	e.tick()
	if e.object() != nil {
		t.Fatal("an intent whose changes are not its plan digest's was applied")
	}
}

// The create records the adapter as an Update manager; the update moves
// those fields to its Apply manager first, so it applies without a conflict
// with the adapter's own create.
func TestRunnerUpdatesWhatItCreated(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	u := e.object()
	if got, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "storageGB"); got != float64(30) || u.GetAnnotations()[AnnotationIntentSeq] != "2" {
		t.Fatalf("the update was not applied: %+v, logs %v", u, e.logs)
	}
	var ops []metav1.ManagedFieldsOperationType
	for _, f := range u.GetManagedFields() {
		if f.Manager == FieldManager {
			ops = append(ops, f.Operation)
		}
	}
	if !slices.Equal(ops, []metav1.ManagedFieldsOperationType{metav1.ManagedFieldsOperationApply}) {
		t.Fatalf("the adapter's managers are %v, want one Apply manager", ops)
	}
}

// A field another manager changed is not overwritten: the change is
// reported Insufficient and the log names the manager and the field.
func TestRunnerReportsAConflictWithAnotherManager(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	live := e.object()
	edited := live.DeepCopy()
	must(t, unstructured.SetNestedField(edited.Object, int64(25), "spec", "storageGB"))
	out, err := xrFieldManager(t).Update(live, edited, "kubectl-edit")
	must(t, err)
	must(t, e.dyn.Tracker().Update(xrGVR, out, "team-billing"))
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	u := e.object()
	if got, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "storageGB"); got != int64(25) || u.GetAnnotations()[AnnotationIntentSeq] != "1" {
		t.Fatalf("another manager's change was overwritten: %+v", u)
	}
	// The refused change is reported Insufficient; the edited spec then
	// reports again with its new hash.
	if r := e.reports(); len(r) != 3 || r[1].Outcome != evidence.Insufficient || r[2].Outcome != evidence.Observed {
		t.Fatalf("reports %+v", r)
	}
	if !e.logged("not overwritten") || !e.logged(`conflict with \"kubectl-edit\"`) || !e.logged(".spec.storageGB") {
		t.Fatalf("the conflict does not name the manager and the field: %v", e.logs)
	}
}

// A failed move of the create's fields to the Apply manager is retried.
func TestRunnerRetriesAFailedManagerUpgrade(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.dyn.PrependReactor("patch", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return a.(k8stesting.PatchActionImpl).GetPatchType() == types.JSONPatchType, nil, errors.New("boom")
	})
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	if err := e.runner.Tick(t.Context()); err == nil || e.object().GetAnnotations()[AnnotationIntentSeq] != "1" {
		t.Fatalf("a failed upgrade was no error: %v", err)
	}
}

func TestAdapterRefusesReplayedOlderIntent(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	if u := e.object(); u.GetAnnotations()[AnnotationIntentSeq] != "2" {
		t.Fatalf("object %+v", u)
	}
	// The state is lost: both intents are read again and neither writes.
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	cm.Data = nil
	must(t, e.kube.Update(t.Context(), cm))
	e.runner = e.newRunner()
	e.tick()
	u := e.object()
	if got, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "storageGB"); u.GetAnnotations()[AnnotationIntentSeq] != "2" || got != float64(30) {
		t.Fatalf("a replayed intent wrote: %+v", u)
	}
	r := e.reports()
	if len(r) != 4 || r[2].Outcome != evidence.Insufficient || r[3].Outcome != evidence.Observed {
		t.Fatalf("reports %+v", r)
	}
	if !e.logged(notOurs) {
		t.Fatal("the refused create was not logged")
	}
}

func TestRunnerReportsGapBeyondListingCap(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(2, delivery.ProvisionCreate, values(20))) // intent 1 never arrives
	e.tick()
	if !e.logged("provision intents are missing") || e.lastSeq() != "2" {
		t.Fatalf("gap not logged: %v", e.logs)
	}
}

func TestRunnerReportsInsufficientForForeignManager(t *testing.T) {
	existing := render(t, change(delivery.ProvisionUpdate), "staging", 1)
	existing.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}})
	existing.SetAnnotations(map[string]string{AnnotationIntentSeq: "1"})
	ctl := true
	existing.SetOwnerReferences([]metav1.OwnerReference{{Kind: "Release", Name: "db", Controller: &ctl}})
	e := newAdapterEnv(t, existing)
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	if r := e.reports(); len(r) != 1 || r[0].Outcome != evidence.Insufficient || !e.logged("managed by") {
		t.Fatalf("reports %+v, logs %v", r, e.logs)
	}
	if u := e.object(); u.GetAnnotations()[AnnotationIntentSeq] != "1" {
		t.Fatal("an object another manager owns was written")
	}
}

func TestRunnerNoEvidenceURLPostsNothing(t *testing.T) {
	e := newAdapterEnv(t)
	e.runner.EvidenceURL = ""
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if e.object() == nil || len(e.reports()) != 0 || len(e.runner.pending) != 0 || !e.logged("no Evidence Server") {
		t.Fatal("a report was kept or posted with no Evidence Server")
	}
}

func TestRunnerResumesFromLastSeq(t *testing.T) {
	e := newAdapterEnv(t)
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	cm.Data = map[string]string{StateKey: "1"}
	must(t, e.kube.Update(t.Context(), cm))
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.push(e.key, intent(2, delivery.ProvisionCreate, values(30)))
	e.tick()
	u := e.object()
	if u.GetAnnotations()[AnnotationIntentSeq] != "2" || e.lastSeq() != "2" || len(e.reports()) != 1 {
		t.Fatalf("object %+v, state %q", u, e.lastSeq())
	}
}

func TestRunnerRecognizesItsOwnWriteAfterACrash(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	// The seq was never recorded: the create runs again and finds its write.
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	cm.Data = nil
	must(t, e.kube.Update(t.Context(), cm))
	e.runner = e.newRunner()
	e.tick()
	if r := e.reports(); len(r) != 2 || r[1].Outcome != evidence.Observed {
		t.Fatalf("reports %+v", r)
	}
}

func TestRunnerDeletes(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	var opts metav1.DeleteOptions
	e.dyn.PrependReactor("delete", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		opts = a.(k8stesting.DeleteActionImpl).DeleteOptions
		return false, nil, nil
	})
	e.push(e.key, intent(2, delivery.ProvisionDelete, nil))
	e.tick()
	if e.object() != nil || opts.PropagationPolicy == nil || *opts.PropagationPolicy != metav1.DeletePropagationOrphan {
		t.Fatalf("stateful delete %+v", opts)
	}
	if p := provisioned(t, e.reports()[1]); p.Phase != evidence.PhaseDeleting {
		t.Fatalf("phase %s", p.Phase)
	}
	// Deleting what is gone is done.
	e.push(e.key, intent(3, delivery.ProvisionDelete, nil))
	e.tick()
	if p := provisioned(t, e.reports()[2]); p.Phase != evidence.PhaseDeleting {
		t.Fatalf("phase %s", p.Phase)
	}
}

// A delete is reported about the revision whose request the object served, the one its annotation names,
// not the revision that dropped the configuration: the Evidence Server refuses a report about a
// configuration a revision does not declare, so a report about the dropping revision would leave the
// object's last Ready report standing, and a later revision asking for the same request again could read
// it as its own. The Deleting report replaces it.
func TestRunnerReportsADeleteAboutTheObjectsRevision(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	drop := intent(2, delivery.ProvisionDelete, nil)
	drop.Revision = "ghcr.io/acme/invoices@sha256:8d2f000000000000000000000000000000000000000000000000000000000000"
	e.push(e.key, drop)
	e.tick()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.got) != 2 || e.got[1].EvidenceSet.ContractRef != "oci://"+consumerRef {
		t.Fatalf("reports %+v", e.got)
	}
}

// An Orphan delete pauses the XR, deletes it only once Crossplane reads it
// paused, and resumes it after: a compose in flight would otherwise put back
// the controller references the garbage collector strips, and the collector
// then deletes what the delete keeps once the XR is gone.
func TestRunnerOrphanDeletePausesFirst(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	var did []string
	e.dyn.PrependReactor("*", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		switch a := a.(type) {
		case k8stesting.PatchActionImpl:
			if a.GetPatchType() == types.MergePatchType {
				did = append(did, "patch "+string(a.GetPatch()))
			}
		case k8stesting.DeleteActionImpl:
			did = append(did, "delete "+string(*a.DeleteOptions.PropagationPolicy))
		}
		return false, nil, nil
	})
	pausedUnread = true
	e.push(e.key, intent(2, delivery.ProvisionDelete, nil))
	if err := e.runner.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "was not paused") {
		t.Fatalf("tick %v", err)
	}
	if e.object() == nil || len(did) != 1 || !strings.Contains(did[0], `"crossplane.io/paused":"true"`) {
		t.Fatalf("deleted before Crossplane read it paused: %v", did)
	}
	pausedUnread = false
	e.tick()
	if e.object() != nil || len(did) != 4 || did[2] != "delete Orphan" || !strings.Contains(did[3], `"crossplane.io/paused":null`) {
		t.Fatalf("actions %v", did)
	}
}

// deleteXR fails, and is retried on the next tick, when the pause cannot be
// written or the XR cannot be read, and waits while the garbage collector
// has not orphaned a terminating XR's composed resources, for ReadyBound or
// until the tick is cancelled.
func TestDeleteXRWaitsForTheCollector(t *testing.T) {
	orphan := metav1.DeletePropagationOrphan
	opts := metav1.DeleteOptions{PropagationPolicy: &orphan}
	xr := func(finalizers ...string) *unstructured.Unstructured {
		u := newXR()
		u.SetNamespace("team-billing")
		u.SetName("db")
		now := metav1.Now()
		u.SetDeletionTimestamp(&now)
		u.SetFinalizers(finalizers)
		return u
	}
	fail := func(verb string) *dynfake.FakeDynamicClient {
		dyn := fakeCluster(t, func() bool { return true }, xr(metav1.FinalizerOrphanDependents))
		dyn.PrependReactor(verb, "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New(verb + " refused")
		})
		return dyn
	}
	r := &Runner{ReadyBound: time.Hour, ReadyPoll: time.Nanosecond}
	live := xr(metav1.FinalizerOrphanDependents)
	live.SetDeletionTimestamp(nil)
	if err := r.deleteXR(t.Context(), fail("patch").Resource(xrGVR).Namespace("team-billing"), live, opts); err == nil || err.Error() != "patch refused" {
		t.Fatalf("pause refused: %v", err)
	}
	if err := r.deleteXR(t.Context(), fail("get").Resource(xrGVR).Namespace("team-billing"), xr(), opts); err == nil || err.Error() != "get refused" {
		t.Fatalf("read refused: %v", err)
	}
	// The collector drops the orphan finalizer on its second read.
	dyn := fakeCluster(t, func() bool { return true }, xr(metav1.FinalizerOrphanDependents))
	reads := 0
	dyn.PrependReactor("get", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		if reads++; reads > 1 {
			return true, xr("composite.apiextensions.crossplane.io"), nil
		}
		return false, nil, nil
	})
	ri := dyn.Resource(xrGVR).Namespace("team-billing")
	if err := r.deleteXR(t.Context(), ri, xr(metav1.FinalizerOrphanDependents), opts); err != nil || reads != 2 {
		t.Fatalf("orphaned after %d reads: %v", reads, err)
	}
	ri = fakeCluster(t, func() bool { return true }, xr(metav1.FinalizerOrphanDependents)).Resource(xrGVR).Namespace("team-billing")
	short := &Runner{ReadyBound: time.Nanosecond}
	if err := short.deleteXR(t.Context(), ri, xr(), opts); err == nil || !strings.Contains(err.Error(), "orphaned by the garbage collector") {
		t.Fatalf("bound: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	slow := &Runner{ReadyBound: time.Hour, ReadyPoll: time.Hour}
	if err := slow.deleteXR(ctx, ri, xr(), opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestRunnerRefusesDeletes(t *testing.T) {
	// A foreign object, and one whose kind cannot keep its resources.
	foreign := render(t, change(delivery.ProvisionDelete), "staging", 1)
	e := newAdapterEnv(t, foreign)
	e.push(e.key, intent(1, delivery.ProvisionDelete, nil))
	e.tick()
	if e.object() == nil || e.reports()[0].Outcome != evidence.Insufficient {
		t.Fatal("a delete of a foreign object ran")
	}
	own := foreign.DeepCopy()
	own.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}})
	unstructured.RemoveNestedField(own.Object, "spec", "crossplane")
	e2 := newAdapterEnv(t, own)
	e2.push(e2.key, intent(2, delivery.ProvisionDelete, nil))
	e2.tick()
	if e2.object() == nil || !e2.logged("cannot keep its resources") {
		t.Fatal("a delete that cannot orphan ran")
	}
}

// TestRunnerChangesItCannotApply covers every change the runner reports
// Insufficient instead of writing.
func TestRunnerChangesItCannotApply(t *testing.T) {
	cases := map[string]func(*adapterEnv, *delivery.ProvisionIntent){
		"the intent pins no offering digest": func(_ *adapterEnv, p *delivery.ProvisionIntent) { p.Changes[0].OfferingDigest = "" },
		"no XRD maps to the offering":        func(_ *adapterEnv, p *delivery.ProvisionIntent) { p.Changes[0].Offering = "redis" },
		"is not in the offering's class enum": func(_ *adapterEnv, p *delivery.ProvisionIntent) {
			p.Changes[0].Class = "huge"
		},
		"the offering declares no configuration schema": func(e *adapterEnv, _ *delivery.ProvisionIntent) {
			e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
				return &contract.Bundle{Contract: &contract.Contract{}}, nil
			}
		},
		"unexpected end of JSON input": func(e *adapterEnv, _ *delivery.ProvisionIntent) {
			e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) { return offeringBundle("{"), nil }
		},
		"does not exist": func(_ *adapterEnv, p *delivery.ProvisionIntent) { p.Changes[0].Action = delivery.ProvisionUpdate },
		// An offering pushed around the block kernel carrying a credential
		// (assembled here, so no file holds one) is never applied.
		// An exception beside it counts for nothing unless a person the
		// policy trusts to approve signed the offering.
		"no person the installation trusts to approve signed it": func(e *adapterEnv, _ *delivery.ProvisionIntent) {
			e.runner.SecretApprover = func(context.Context, string, string) string { return "" }
			e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
				b := offeringBundle(offeringSchemaJSON)
				key := "AKIA" + "Q3EGRTN5" + "UVWXYZ23"
				b.FS.(fstest.MapFS)["values.yaml"] = &fstest.MapFile{Data: []byte("accessKeyId: " + key + "\n")}
				b.FS.(fstest.MapFS)[block.SecretExceptionsFile] = &fstest.MapFile{Data: []byte("exceptions:\n- file: values.yaml\n  fingerprint: " +
					block.SecretFingerprint(key) + "\n  until: \"" + time.Now().AddDate(0, 0, 7).Format(time.DateOnly) + "\"\n  reason: fixture\n")}
				return b, nil
			}
		},
		"SecretInBlock": func(e *adapterEnv, _ *delivery.ProvisionIntent) {
			e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
				b := offeringBundle(offeringSchemaJSON)
				b.FS.(fstest.MapFS)["values.yaml"] = &fstest.MapFile{Data: []byte("accessKeyId: AKIA" + "Q3EGRTN5" + "UVWXYZ23\n")}
				return b, nil
			}
		},
		// An agent's intent past the installation's 0 USD ceiling, on an
		// offering whose producers declare no cost (an unknown cost).
		"BudgetExceeded": func(e *adapterEnv, p *delivery.ProvisionIntent) {
			zero := 0.0
			e.runner.Budget = block.Budget{Monthly: &zero, Currency: "USD", Mode: block.BudgetWarn}
			p.RequestedBy = &delivery.PublisherIdentity{Issuer: "https://issuer.example", Subject: "agent@example.com", Class: delivery.ClassAgent}
		},
		"lacks the label pacto.trianalab.io/block-version": func(e *adapterEnv, _ *delivery.ProvisionIntent) {
			e.runner.Pull = func(context.Context, string) (*contract.Bundle, error) {
				b := offeringBundle(offeringSchemaJSON)
				b.Contract.Service.Version = ""
				return b, nil
			}
		},
	}
	for want, edit := range cases {
		e := newAdapterEnv(t)
		p := intent(1, delivery.ProvisionCreate, values(20))
		edit(e, &p)
		p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
		e.push(e.key, p)
		e.tick()
		if e.object() != nil || e.lastSeq() != "1" || len(e.reports()) != 1 || !e.logged(want) {
			t.Errorf("%s: object %v, logs %v", want, e.object(), e.logs)
		}
	}
	// A create meeting an object that appeared meanwhile.
	e := newAdapterEnv(t)
	e.dyn.PrependReactor("create", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewAlreadyExists(xrGVR.GroupResource(), "x")
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if !e.logged(notOurs) {
		t.Fatal("a create race was not refused")
	}
}

// TestRunnerRetriesWhatFails: an API, registry or state failure stops the
// tick before the intent's seq is recorded.
func TestRunnerRetriesWhatFails(t *testing.T) {
	boom := errors.New("boom")
	fail := func(verb, resource string) func(*adapterEnv) {
		return func(e *adapterEnv) {
			e.dyn.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, boom })
		}
	}
	cases := map[string]struct {
		action string
		edit   func(*adapterEnv)
	}{
		"list xrds":     {delivery.ProvisionCreate, fail("list", "compositeresourcedefinitions")},
		"get":           {delivery.ProvisionCreate, fail("get", "postgresqlinstances")},
		"create":        {delivery.ProvisionCreate, fail("create", "postgresqlinstances")},
		"delete":        {delivery.ProvisionDelete, fail("delete", "postgresqlinstances")},
		"read offering": {delivery.ProvisionCreate, func(e *adapterEnv) { e.runner.Pull = nil; e.runner.Pull = failingPull }},
		"ready read": {delivery.ProvisionCreate, func(e *adapterEnv) {
			n := 0
			e.dyn.PrependReactor("get", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
				if n++; n == 3 { // the existence checks of both passes, then the ready read
					return true, nil, boom
				}
				return false, nil, nil
			})
		}},
	}
	for name, c := range cases {
		own := render(t, change(delivery.ProvisionDelete), "staging", 1)
		own.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}})
		objs := []runtime.Object{}
		if c.action == delivery.ProvisionDelete {
			objs = append(objs, own)
		}
		e := newAdapterEnv(t, objs...)
		c.edit(e)
		e.push(e.key, intent(2, c.action, values(20)))
		if err := e.runner.Tick(t.Context()); err == nil || e.lastSeq() != "" {
			t.Errorf("%s: tick %v, state %q", name, err, e.lastSeq())
		}
	}
	// An update whose apply fails.
	own := render(t, change(delivery.ProvisionUpdate), "staging", 1)
	own.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: FieldManager}})
	e := newAdapterEnv(t, own)
	fail("patch", "postgresqlinstances")(e)
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(20)))
	if err := e.runner.Tick(t.Context()); err == nil {
		t.Error("a failed apply was no error")
	}
}

// TestRunnerGivesUpOnAnIntentThatKeepsFailing: an intent whose offering the
// registry never serves is reported Insufficient after MaxIntentTries ticks
// and the intents after it run; an API refusal of the request itself gives
// up at once.
func TestRunnerGivesUpOnAnIntentThatKeepsFailing(t *testing.T) {
	e := newAdapterEnv(t)
	e.runner.Pull = failingPull
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	for i := 1; i < MaxIntentTries; i++ {
		if err := e.runner.Tick(t.Context()); err == nil || e.lastSeq() != "" || len(e.reports()) != 0 {
			t.Fatalf("tick %d: %v, state %q, %d reports", i, err, e.lastSeq(), len(e.reports()))
		}
	}
	must(t, e.runner.Tick(t.Context()))
	if r := e.reports(); e.lastSeq() != "1" || len(r) != 1 || r[0].Outcome != evidence.Insufficient {
		t.Fatalf("state %q, reports %+v", e.lastSeq(), r)
	}
	invalid := newAdapterEnv(t)
	invalid.dyn.PrependReactor("create", "postgresqlinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewInvalid(schema.GroupKind{Group: xrGVR.Group, Kind: "PostgreSQLInstance"}, "x", nil)
	})
	invalid.push(invalid.key, intent(1, delivery.ProvisionCreate, values(20)))
	must(t, invalid.runner.Tick(t.Context()))
	if invalid.lastSeq() != "1" {
		t.Fatalf("an invalid request was retried: state %q", invalid.lastSeq())
	}
}

func failingPull(context.Context, string) (*contract.Bundle, error) {
	return nil, errors.New("registry down")
}

func TestRunnerReadsXRDsAtV1OnACrossplaneV1Cluster(t *testing.T) {
	e := newAdapterEnv(t)
	e.dyn.PrependReactor("list", "compositeresourcedefinitions", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetResource().Version == "v2" {
			return true, nil, apierrors.NewNotFound(xrdV2.GroupResource(), "")
		}
		return false, nil, nil
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick() // no v1 XRD maps to the offering: refused, never an error
	if e.lastSeq() != "1" || !e.logged("no XRD maps") {
		t.Fatalf("logs %v", e.logs)
	}
}

func TestRunnerState(t *testing.T) {
	e := newAdapterEnv(t)
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	cm.Data = map[string]string{StateKey: "x"}
	must(t, e.kube.Update(t.Context(), cm))
	if err := e.runner.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "holds no seq") {
		t.Fatalf("an unreadable seq: %v", err)
	}
	e.runner.State = "missing"
	if err := e.runner.Tick(t.Context()); err == nil {
		t.Fatal("a missing state ConfigMap was no error")
	}
	// A state that cannot be recorded.
	e2 := newAdapterEnv(t)
	e2.runner.Client = interceptor.NewClient(e2.kube.(client.WithWatch), interceptor.Funcs{
		Update: func(context.Context, client.WithWatch, client.Object, ...client.UpdateOption) error {
			return errors.New("denied")
		},
	})
	e2.push(e2.key, intent(1, delivery.ProvisionCreate, values(20)))
	if err := e2.runner.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "record the adapter state") {
		t.Fatalf("an unrecordable state: %v", err)
	}
	// A state that vanishes once the intent ran.
	e3 := newAdapterEnv(t)
	gets := 0
	e3.runner.Client = interceptor.NewClient(e3.kube.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if gets++; gets > 1 {
				return errors.New("gone")
			}
			return c.Get(ctx, k, o, opts...)
		},
	})
	e3.push(e3.key, intent(1, delivery.ProvisionCreate, values(20)))
	if err := e3.runner.Tick(t.Context()); err == nil {
		t.Fatal("a vanished state was no error")
	}
	// The registry cannot be listed.
	e4 := newAdapterEnv(t)
	e4.runner.Repo, _ = ocireferrer.Open("127.0.0.1:1/records", ocireferrer.Options{})
	if err := e4.runner.Tick(t.Context()); err == nil {
		t.Fatal("an unreachable registry was no error")
	}
}

func TestRunnerPostsInOrderAndRetries(t *testing.T) {
	e := newAdapterEnv(t)
	e.status = http.StatusServiceUnavailable
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if len(e.runner.pending) != 1 || !e.logged("report not posted") {
		t.Fatal("a refused report was not kept")
	}
	e.status = 0
	e.tick()
	if len(e.runner.pending) != 0 || len(e.reports()) != 1 {
		t.Fatal("the kept report was not posted")
	}
	// A conflict is a report the server already took.
	e.status = http.StatusConflict
	e.runner.pending = []evidenceenvelope.Envelope{{ID: "x"}}
	e.tick()
	if len(e.runner.pending) != 0 {
		t.Fatal("a conflict was retried")
	}
	// A report the server refuses for what it says is dropped, so it never
	// holds the reports behind it; an authorization refusal is retried, since
	// the server's trust in the key may still come.
	e.status = http.StatusUnprocessableEntity
	e.runner.pending = []evidenceenvelope.Envelope{{ID: "x"}, {ID: "y"}}
	e.tick()
	if len(e.runner.pending) != 0 || !e.logged("report refused for good") {
		t.Fatal("a refused report held the queue")
	}
	e.status = http.StatusUnauthorized
	e.runner.pending = []evidenceenvelope.Envelope{{ID: "x"}}
	e.tick()
	if len(e.runner.pending) != 1 {
		t.Fatal("an unauthorized report was dropped")
	}
	e.status = http.StatusConflict
	// An unreachable server, and a URL no request can be made of.
	e.runner.EvidenceURL = "http://127.0.0.1:1"
	e.runner.pending = []evidenceenvelope.Envelope{{ID: "x"}}
	e.tick()
	e.runner.EvidenceURL = "http://bad\x7f"
	e.tick()
	if len(e.runner.pending) != 1 {
		t.Fatal("an unposted report was dropped")
	}
	// The queue is bounded.
	e.runner.pending = make([]evidenceenvelope.Envelope, maxPending)
	e.runner.report(intent(9, delivery.ProvisionCreate, nil), intent(9, delivery.ProvisionCreate, nil).Changes[0], outcome{why: "x"})
	if len(e.runner.pending) != maxPending || !e.logged("the oldest is dropped") {
		t.Fatal("the queue grew past its bound")
	}
}

func TestRunnerReportEdges(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, nil)
	p.Revision = ""
	e.runner.report(p, p.Changes[0], outcome{phase: evidence.PhaseReady})
	p = intent(1, delivery.ProvisionCreate, nil)
	p.Environment = "Not A Slug"
	e.runner.report(p, p.Changes[0], outcome{phase: evidence.PhaseReady})
	if len(e.runner.pending) != 0 || !e.logged("no consumer revision") || !e.logged("report not signed") {
		t.Fatalf("logs %v", e.logs)
	}
	p = intent(1, delivery.ProvisionCreate, nil)
	p.Changes[0].OfferingRepository = ""
	if provider(p.Changes[0]) != "postgresqlinstance" {
		t.Fatal("an offering with no repository reports no provider")
	}
	if (&Runner{}).now().IsZero() {
		t.Fatal("no clock")
	}
}

func TestRunnerStartTicksUntilDone(t *testing.T) {
	e := newAdapterEnv(t)
	e.runner.State = "missing" // every tick fails, and is logged
	e.runner.Interval = time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err := e.runner.Start(ctx); err != nil || !e.logged("retrying on the next tick") {
		t.Fatalf("start %v", err)
	}
}

func TestKeysNeverCreatesSecret(t *testing.T) {
	c := fake.NewClientBuilder().Build()
	if _, _, err := LoadKey(t.Context(), c, adapterNS, "pacto-crossplane-adapter-key"); err == nil {
		t.Fatal("a missing key Secret was read")
	}
	if err := c.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: "pacto-crossplane-adapter-key"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the adapter created its key Secret: %v", err)
	}
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	must(t, c.Create(t.Context(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: adapterNS, Name: "pacto-crossplane-adapter-key"},
		Data: map[string][]byte{"key.pem": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})}}))
	got, id, err := LoadKey(t.Context(), c, adapterNS, "pacto-crossplane-adapter-key")
	if err != nil || !k.Equal(got) || !strings.HasPrefix(id, "crossplane-adapter-") || len(id) != len("crossplane-adapter-")+8 {
		t.Fatalf("key %q %v", id, err)
	}
}

func TestLoadVerifier(t *testing.T) {
	if _, _, err := LoadVerifier(t.TempDir(), cid); err == nil {
		t.Fatal("no trust file trusted something")
	}
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, SignerFile), 0o700)) // unreadable as a file
	if _, _, err := LoadVerifier(dir, cid); err == nil {
		t.Fatal("an unreadable trust file was no error")
	}
}

// handoffIntent is invoices' intent at seq as member m1 hands it to this
// cluster, the hub: one control-plane change rendering here and one change
// of an offering with no producers file, which renders on m1.
func handoffIntent(seq int64) delivery.ProvisionIntent {
	p := intent(seq, delivery.ProvisionCreate, values(20))
	p.Cluster, p.Hub = "m1", cid
	p.Changes[0].RendersOn, p.Changes[0].Cluster = "control-plane", cid
	own := p.Changes[0]
	own.RendersOn, own.Cluster, own.Configuration, own.Name = "", "", "cache", "invoices-cache"
	p.Changes = append(p.Changes, own)
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange, own.ProvisionChange})
	return p
}

// TestAdapterVerifiesMemberRecorderOnHubStream: the hub's adapter applies
// what a member hands it on that member's hand-off stream, verified by the
// member's recorder key scoped to that stream, and only the changes that
// render on the hub; it keeps that stream's seq apart from its own.
func TestAdapterVerifiesMemberRecorderOnHubStream(t *testing.T) {
	e := newAdapterEnv(t)
	_, member, _ := ed25519.GenerateKey(rand.Reader)
	e.writeTrust(HandoffTrustFile, member, []string{delivery.ProvisionHandoffStream(cid, "m1")})
	e.runner = e.newRunner()
	if !slices.Equal(e.runner.Handoffs, []string{delivery.ProvisionHandoffStream(cid, "m1")}) {
		t.Fatalf("handoffs %v", e.runner.Handoffs)
	}
	e.push(member, handoffIntent(1))
	e.tick()
	cm := &corev1.ConfigMap{}
	must(t, e.kube.Get(t.Context(), client.ObjectKey{Namespace: adapterNS, Name: stateName}, cm))
	if e.object() == nil || cm.Data[StateKey+".m1"] != "1" || e.lastSeq() != "" || len(e.reports()) != 1 {
		t.Fatalf("object %v, state %v, %d reports", e.object() != nil, cm.Data, len(e.reports()))
	}
	// The member's key verifies nothing on the hub's own stream.
	p := intent(1, delivery.ProvisionDelete, nil)
	e.push(member, p)
	e.tick()
	if e.object() == nil || e.lastSeq() != "" {
		t.Fatal("a member key applied an intent of the hub's own stream")
	}
}

// TestAdapterRefusesUnscopedMemberKey: a member key with no stream, a
// pattern or the hub's own stream names no hand-off stream, so the hub
// reads none and applies nothing a member pushes.
func TestAdapterRefusesUnscopedMemberKey(t *testing.T) {
	for name, streams := range map[string][]string{"no stream": nil, "pattern": {"provisions/" + cid + "/*"},
		"own stream": {delivery.ProvisionIntentStream(cid)}} {
		e := newAdapterEnv(t)
		_, member, _ := ed25519.GenerateKey(rand.Reader)
		e.writeTrust(HandoffTrustFile, member, streams)
		e.runner = e.newRunner()
		e.push(member, handoffIntent(1))
		e.pushOn(delivery.ProvisionIntentStream(cid), member, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		if len(e.runner.Handoffs) != 0 || e.object() != nil {
			t.Fatalf("%s: handoffs %v, applied %v", name, e.runner.Handoffs, e.object() != nil)
		}
	}
}

// TestAdapterKeepsHandoffPostQuantumRule: the hand-off entry carries the
// hub's record trust rule, so a classical member key verifies nothing even
// when the adapter's own trust files name no rule.
func TestAdapterKeepsHandoffPostQuantumRule(t *testing.T) {
	e := newAdapterEnv(t)
	_, member, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(member.Public())
	b, _ := json.Marshal(delivery.TrustConfig{RequirePostQuantum: []string{delivery.KindRecord}, Keys: []delivery.TrustedKey{{
		PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), Streams: []string{delivery.ProvisionHandoffStream(cid, "m1")}}}})
	must(t, os.WriteFile(filepath.Join(e.trustDir, HandoffTrustFile), b, 0o600))
	e.runner = e.newRunner()
	e.push(member, handoffIntent(1))
	e.tick()
	if e.object() != nil {
		t.Fatal("a classical member key applied a hand-off under requirePostQuantum")
	}
}

func TestLoadVerifierRefusesUnparsableHandoffFile(t *testing.T) {
	e := newAdapterEnv(t)
	must(t, os.WriteFile(filepath.Join(e.trustDir, HandoffTrustFile), []byte("keys: [{bogus: 1}]"), 0o600))
	if _, _, err := LoadVerifier(e.trustDir, cid); err == nil || !strings.Contains(err.Error(), HandoffTrustFile) {
		t.Fatalf("got %v", err)
	}
	must(t, os.Remove(filepath.Join(e.trustDir, HandoffTrustFile)))
	must(t, os.Mkdir(filepath.Join(e.trustDir, HandoffTrustFile), 0o700))
	if _, _, err := LoadVerifier(e.trustDir, cid); err == nil {
		t.Fatal("an unreadable hand-off file was no error")
	}
}

// TestStateKeyOfHandoffStream: a member uid becomes a ConfigMap key.
func TestStateKeyOfHandoffStream(t *testing.T) {
	r := &Runner{Cluster: cid}
	if k := r.stateKey(delivery.ProvisionHandoffStream(cid, "a b")); k != StateKey+".a_20b" {
		t.Fatalf("key %s", k)
	}
	if k := r.stateKey(delivery.ProvisionIntentStream(cid)); k != StateKey {
		t.Fatalf("key %s", k)
	}
}

// statusOnGet makes every read of the XR carry set's status edits.
func (e *adapterEnv) statusOnGet(set func(*unstructured.Unstructured)) {
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", a.(k8stesting.GetAction).GetName())
		if err != nil {
			return true, nil, err
		}
		o := u.(*unstructured.Unstructured).DeepCopy()
		set(o)
		return true, o, nil
	})
}

func TestReportCarriesXRExpiry(t *testing.T) {
	e := newAdapterEnv(t)
	e.statusOnGet(func(o *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(o.Object, "2026-12-01T10:00:00Z", "status", "expiresAt")
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if p.Phase != evidence.PhaseReady || p.ExpiresAt == nil || !p.ExpiresAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) || p.Reason != "" {
		t.Fatalf("report %+v", p)
	}
}

// TestReportSaysUnreadExpiry: a Ready resource whose stated expiry is not
// RFC 3339 reports no expiry and says why, never "none stated".
func TestReportSaysUnreadExpiry(t *testing.T) {
	e := newAdapterEnv(t)
	e.statusOnGet(func(o *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(o.Object, "2026-12-01", "status", "expiresAt")
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if p.Phase != evidence.PhaseReady || p.ExpiresAt != nil || p.Reason != "status.expiresAt is not RFC 3339: 2026-12-01" {
		t.Fatalf("report %+v", p)
	}
}

func TestReportCarriesReadyReason(t *testing.T) {
	e := newAdapterEnv(t)
	e.statusOnGet(func(o *unstructured.Unstructured) {
		_ = unstructured.SetNestedSlice(o.Object, []any{
			map[string]any{"type": "Synced", "status": "False"},
			map[string]any{"type": "Ready", "status": "False", "message": "host invoices.example.com\nis outside the allowed domains"},
		}, "status", "conditions")
		_ = unstructured.SetNestedField(o.Object, "soon", "status", "expiresAt") // not RFC 3339: said, never read as none
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	p := provisioned(t, e.reports()[0])
	if p.Phase != evidence.PhaseFailed || p.Reason != "host invoices.example.com is outside the allowed domains; status.expiresAt is not RFC 3339: soon" || p.ExpiresAt != nil {
		t.Fatalf("report %+v", p)
	}
}

// TestReportCarriesCompositionReason: Crossplane's Ready message only names
// the unready resources; the composition says why in a condition of its
// own, and that is the reason reported.
func TestReportCarriesCompositionReason(t *testing.T) {
	e := newAdapterEnv(t)
	e.statusOnGet(func(o *unstructured.Unstructured) {
		_ = unstructured.SetNestedSlice(o.Object, []any{
			map[string]any{"type": "Synced", "status": "False", "message": "unsynced"},
			map[string]any{"type": "Composed", "status": "True", "reason": "Composed"},
			map[string]any{"type": "Empty", "status": "False"},
			map[string]any{"type": "Issued", "status": "False", "message": "ACME order failed: rate limited"},
			map[string]any{"type": "Ready", "status": "False", "message": "Unready resources: certificate"},
		}, "status", "conditions")
	})
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	if p := provisioned(t, e.reports()[0]); p.Reason != "ACME order failed: rate limited" {
		t.Fatalf("report %+v", p)
	}
}

// TestReportNamesComposedReason: a composition that reads Composed False
// with a reason reports "<reason>: <message>", the words the fleet raises as
// PROVISIONING_NOT_READY; a resource Crossplane is only creating (Ready
// False, Synced True) reports no reason.
func TestReportNamesComposedReason(t *testing.T) {
	for _, tc := range []struct {
		conds []any
		phase evidence.ProvisionPhase
		want  string
	}{
		{[]any{
			map[string]any{"type": "Synced", "status": "True"},
			map[string]any{"type": "Composed", "status": "False", "reason": "SecurityPolicyNotServed", "message": "Envoy Gateway SecurityPolicy API not served"},
			map[string]any{"type": "Ready", "status": "False", "message": "Unready resources: policy"},
		}, evidence.PhaseProvisioning, "SecurityPolicyNotServed: Envoy Gateway SecurityPolicy API not served"},
		{[]any{
			map[string]any{"type": "Synced", "status": "True"},
			map[string]any{"type": "Ready", "status": "False", "reason": "Creating", "message": "Unready resources: certificate"},
		}, evidence.PhaseProvisioning, ""},
	} {
		e := newAdapterEnv(t)
		e.statusOnGet(func(o *unstructured.Unstructured) {
			_ = unstructured.SetNestedSlice(o.Object, tc.conds, "status", "conditions")
		})
		e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
		e.tick()
		if p := provisioned(t, e.reports()[0]); p.Phase != tc.phase || p.Reason != tc.want {
			t.Errorf("report %+v, want %s %q", p, tc.phase, tc.want)
		}
	}
}

// TestOfferingReadsAnOCISchemeRepository pulls the bare reference when the plan
// names the offering repository oci://host/path, as the delivery planner does.
func TestOfferingReadsAnOCISchemeRepository(t *testing.T) {
	e := newAdapterEnv(t)
	c := intent(1, delivery.ProvisionCreate, nil).Changes[0]
	c.OfferingRepository = "oci://" + offeringRepo
	if _, why, err := e.newRunner().offering(context.Background(), c); err != nil || why != "" {
		t.Fatalf("offering(%s) = why %q, err %v", c.OfferingRepository, why, err)
	}
}

// TestRunnerAppliesRestoreAndKeepsIt: a restore intent renders spec.restore
// onto the claim, and a later update keeps it, so the restored resource the
// Composition made from it is never deleted by an apply that left it out.
func TestRunnerAppliesRestoreAndKeepsIt(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	r := intent(2, delivery.ProvisionRestore, values(20))
	r.Changes[0].Restore = &delivery.RestoreParams{Configuration: "database", Snapshot: "nightly", TargetNamespace: "team-billing"}
	r.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{r.Changes[0].ProvisionChange})
	e.push(e.key, r)
	e.push(e.key, intent(3, delivery.ProvisionUpdate, values(30)))
	e.tick()
	u := e.object()
	if got := str(t, u, "spec", "restore", "snapshot"); got != "nightly" || u.GetAnnotations()[AnnotationIntentSeq] != "3" {
		t.Fatalf("object %+v", u.Object)
	}
}

// TestRunnerAppliesBackupNowAndKeepsIt: a backup intent renders
// spec.backupNow, the time its operation concluded, onto the claim, and a
// later update keeps it, so the backup the Composition made from it stays.
func TestRunnerAppliesBackupNowAndKeepsIt(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	b := intent(2, delivery.ProvisionBackup, values(20))
	b.At = "2026-12-14T10:00:00Z"
	e.push(e.key, b)
	e.push(e.key, intent(3, delivery.ProvisionUpdate, values(30)))
	e.tick()
	u := e.object()
	if got := str(t, u, "spec", "backupNow"); got != "2026-12-14T10:00:00Z" || u.GetAnnotations()[AnnotationIntentSeq] != "3" {
		t.Fatalf("object %+v", u.Object)
	}
}

// TestRunnerWritesEveryChangeBeforeWaiting: a change that reads Ready only
// once a later change of the same intent exists (a route and its
// certificate's Secret) does not hold the intent for ReadyBound.
func TestRunnerWritesEveryChangeBeforeWaiting(t *testing.T) {
	e := newAdapterEnv(t)
	e.ready = false
	p := intent(1, delivery.ProvisionCreate, values(20))
	second := p.Changes[0]
	second.Name += "-tls"
	p.Changes = append(p.Changes, second)
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange, second.ProvisionChange})
	first := p.Changes[0].Name
	e.dyn.PrependReactor("get", "postgresqlinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
		name := a.(k8stesting.GetAction).GetName()
		u, err := e.dyn.Tracker().Get(xrGVR, "team-billing", name)
		if err != nil {
			return false, nil, nil
		}
		if _, later := e.dyn.Tracker().Get(xrGVR, "team-billing", second.Name); name == second.Name || (name == first && later == nil) {
			markReady(u.(*unstructured.Unstructured))
			must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
		}
		return false, nil, nil
	})
	e.runner.ReadyBound, e.runner.ReadyPoll = time.Minute, time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	e.push(e.key, p)
	must(t, e.runner.Tick(ctx))
	r := e.reports()
	if len(r) != 2 || provisioned(t, r[0]).Phase != evidence.PhaseReady || provisioned(t, r[1]).Phase != evidence.PhaseReady {
		t.Fatalf("reports %+v", r)
	}
}

// The adapter reports every unchanged object again well within the silence
// after which a reader takes it for stopped: a missed round or two never
// turns its reports Unknown.
func TestReportCadenceStaysWithinTheAdapterSilence(t *testing.T) {
	if 3*wrapReportEvery > fleet.DefaultAdapterSilence {
		t.Fatalf("reports again every %s, but readers call an adapter stopped after %s", wrapReportEvery, fleet.DefaultAdapterSilence)
	}
}

// TestRunnerReportsAnAppliedObjectAgainWhenItChanges: a certificate reissued
// with another expiry is reported again on the next tick; an unchanged one
// is not, until wrapReportEvery passed.
func TestRunnerReportsAnAppliedObjectAgainWhenItChanges(t *testing.T) {
	e := newAdapterEnv(t)
	clock := time.Now().Add(-2 * wrapReportEvery) // reports stay in the past, where they verify
	e.runner.Now = func() time.Time { return clock }
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	e.tick()
	if n := len(e.reports()); n != 1 {
		t.Fatalf("an unchanged object was reported again: %d reports", n)
	}
	u := e.object()
	_ = unstructured.SetNestedField(u.Object, "2026-12-04T10:00:00Z", "status", "expiresAt")
	must(t, e.dyn.Tracker().Update(xrGVR, u, "team-billing"))
	e.tick()
	r := e.reports()
	if len(r) != 2 || !provisioned(t, r[1]).ExpiresAt.Equal(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("reports %+v", r)
	}
	clock = clock.Add(wrapReportEvery)
	e.tick()
	if n := len(e.reports()); n != 3 {
		t.Fatalf("an unchanged object past wrapReportEvery: %d reports", n)
	}
}

// writeHandoffTrust writes the hand-off trust file trusting each member's
// key for its own hand-off stream only.
func (e *adapterEnv) writeHandoffTrust(keys map[string]ed25519.PrivateKey) {
	e.t.Helper()
	var t delivery.TrustConfig
	for m, key := range keys {
		der, _ := x509.MarshalPKIXPublicKey(key.Public())
		t.Keys = append(t.Keys, delivery.TrustedKey{PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
			Streams: []string{delivery.ProvisionHandoffStream(cid, m)}})
	}
	b, _ := json.Marshal(t)
	must(e.t, os.WriteFile(filepath.Join(e.trustDir, HandoffTrustFile), b, 0o600))
}

// handoffChange is member m's hand-off intent at seq with one control-plane
// change of action on invoices' database.
func handoffChange(m string, seq int64, action string, vals map[string]any) delivery.ProvisionIntent {
	p := intent(seq, action, vals)
	p.Cluster, p.Hub = m, cid
	p.Changes[0].RendersOn, p.Changes[0].Cluster = "control-plane", cid
	p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
	return p
}

// TestHandoffStreamChangesOnlyWhatItWrote: a member's hand-off stream never
// updates or deletes an object the hub's own stream or another member wrote,
// whatever seq it claims; it changes what it created itself; and a hand-off
// stream that skips seqs is applied no further (sec-c p12 F14).
func TestHandoffStreamChangesOnlyWhatItWrote(t *testing.T) {
	e := newAdapterEnv(t)
	_, m1, _ := ed25519.GenerateKey(rand.Reader)
	_, m2, _ := ed25519.GenerateKey(rand.Reader)
	e.writeHandoffTrust(map[string]ed25519.PrivateKey{"m1": m1, "m2": m2})
	e.runner = e.newRunner()
	// The hub's own stream creates the database.
	e.push(e.key, intent(1, delivery.ProvisionCreate, values(20)))
	e.tick()
	hub := e.object()
	if hub == nil || hub.GetAnnotations()[AnnotationIntentStream] != delivery.ProvisionIntentStream(cid) {
		t.Fatalf("the hub's object: %v", hub)
	}
	// m2 updates and deletes it with seqs past the hub's: refused.
	e.push(m2, handoffChange("m2", 1, delivery.ProvisionCreate, values(20)))
	e.push(m2, handoffChange("m2", 2, delivery.ProvisionUpdate, values(500)))
	e.push(m2, handoffChange("m2", 3, delivery.ProvisionDelete, nil))
	e.tick()
	if got := e.object(); got == nil || got.GetAnnotations()[AnnotationIntentSeq] != "1" {
		t.Fatalf("a member changed the hub's object: %v", got)
	}
	// The hub's own stream still updates it afterwards: m2's seq locked nothing.
	e.push(e.key, intent(2, delivery.ProvisionUpdate, values(30)))
	e.tick()
	if got := e.object(); got == nil || got.GetAnnotations()[AnnotationIntentSeq] != "2" {
		t.Fatalf("the hub's own update after a member's claimed seq: %v", got)
	}

	// A member changes what it created itself, and nothing another wrote.
	f := newAdapterEnv(t)
	f.writeHandoffTrust(map[string]ed25519.PrivateKey{"m1": m1, "m2": m2})
	f.runner = f.newRunner()
	f.push(m1, handoffChange("m1", 1, delivery.ProvisionCreate, values(20)))
	f.tick()
	f.push(m2, handoffChange("m2", 1, delivery.ProvisionCreate, values(20)))
	f.push(m2, handoffChange("m2", 2, delivery.ProvisionDelete, nil))
	f.tick()
	if f.object() == nil {
		t.Fatal("another member deleted m1's object")
	}
	f.push(m1, handoffChange("m1", 2, delivery.ProvisionDelete, nil))
	f.tick()
	if f.object() != nil {
		t.Fatal("m1 could not delete what it created")
	}

	// A hand-off stream that skips seqs is applied no further.
	g := newAdapterEnv(t)
	g.writeTrust(HandoffTrustFile, m1, []string{delivery.ProvisionHandoffStream(cid, "m1")})
	g.runner = g.newRunner()
	g.push(m1, handoffChange("m1", 3, delivery.ProvisionCreate, values(20)))
	g.tick()
	if g.object() != nil {
		t.Fatal("a hand-off intent past a gap was applied")
	}
}

// writePlacement writes the hub's verified placement policy with rules, as
// the hub's promoter publishes it.
func (e *adapterEnv) writePlacement(rules ...delivery.PlacementRule) {
	e.t.Helper()
	b, _ := json.Marshal(delivery.PlacementPolicy{Rules: rules, At: "2026-12-07T00:00:00Z"})
	must(e.t, os.WriteFile(filepath.Join(e.trustDir, HandoffPlacementFile), b, 0o600))
}

// TestHandoffCreatesOnlyWhatThePlacementPlaces: a member's hand-off creates
// a claim on the hub only in the namespace, for the service and environment
// a rule of the hub's verified placement policy places on that member, and
// only from an offering under the hub's registry; with no placement policy
// it creates nothing (sec-c p12 F14).
func TestHandoffCreatesOnlyWhatThePlacementPlaces(t *testing.T) {
	_, m1, _ := ed25519.GenerateKey(rand.Reader)
	placed := delivery.PlacementRule{Name: "billing", ClusterUIDs: []string{"m1"}, Services: []string{"invoices"},
		Environments: []string{"staging"}, Namespace: "team-billing"}
	for name, tc := range map[string]struct {
		rules  []delivery.PlacementRule
		none   bool
		mutate func(*delivery.ProvisionIntent)
		code   refusal.Code
	}{
		"placed":              {rules: []delivery.PlacementRule{placed}},
		"another namespace":   {rules: []delivery.PlacementRule{{Name: "n", Environments: []string{"*"}, Namespace: "team-other"}}, code: refusal.HandoffOutOfScope},
		"another service":     {rules: []delivery.PlacementRule{{Name: "s", Services: []string{"payments"}, Environments: []string{"staging"}, Namespace: "team-billing"}}, code: refusal.HandoffOutOfScope},
		"another member":      {rules: []delivery.PlacementRule{{Name: "m", ClusterUIDs: []string{"m2"}, Environments: []string{"staging"}, Namespace: "team-billing"}}, code: refusal.HandoffOutOfScope},
		"another environment": {rules: []delivery.PlacementRule{{Name: "e", Environments: []string{"prod"}, Namespace: "team-billing"}}, code: refusal.HandoffOutOfScope},
		"no placement policy": {none: true, code: refusal.HandoffOutOfScope},
		"foreign offering repo": {rules: []delivery.PlacementRule{placed}, code: refusal.HandoffRepositoryNotAllowed,
			mutate: func(p *delivery.ProvisionIntent) {
				p.Changes[0].OfferingRepository = "evil.example.com/acme/offerings/postgresql"
			}},
		"foreign adapter repo": {rules: []delivery.PlacementRule{placed}, code: refusal.HandoffRepositoryNotAllowed,
			mutate: func(p *delivery.ProvisionIntent) {
				p.Changes[0].Adapter, p.Changes[0].AdapterDigest = "ghcr.io/acmeevil/adapter", offeringDig
			}},
	} {
		e := newAdapterEnv(t)
		e.writeHandoffTrust(map[string]ed25519.PrivateKey{"m1": m1})
		if tc.none {
			must(t, os.Remove(filepath.Join(e.trustDir, HandoffPlacementFile)))
		} else {
			e.writePlacement(tc.rules...)
		}
		e.runner = e.newRunner()
		p := handoffChange("m1", 1, delivery.ProvisionCreate, values(20))
		if tc.mutate != nil {
			tc.mutate(&p)
			p.PlanDigest = delivery.ProvisionPlanDigest([]delivery.ProvisionChange{p.Changes[0].ProvisionChange})
		}
		e.push(m1, p)
		e.tick()
		switch {
		case tc.code == "" && e.object() == nil:
			t.Fatalf("%s: a placed hand-off created nothing: %v", name, e.logs)
		case tc.code != "" && (e.object() != nil || !e.logged(string(tc.code))):
			t.Fatalf("%s: applied %v, logs %v", name, e.object() != nil, e.logs)
		}
	}
}

// TestLoadHandoffPlacement: an absent file is no policy; an undecodable
// or unreadable one is an error naming the file.
func TestLoadHandoffPlacement(t *testing.T) {
	dir := t.TempDir()
	if p, err := LoadHandoffPlacement(dir); p != nil || err != nil {
		t.Fatalf("absent: %v %v", p, err)
	}
	must(t, os.WriteFile(filepath.Join(dir, HandoffPlacementFile), []byte(`{"rules":[],"bogus":1}`), 0o600))
	if _, err := LoadHandoffPlacement(dir); err == nil || !strings.Contains(err.Error(), HandoffPlacementFile) {
		t.Fatalf("undecodable: %v", err)
	}
	must(t, os.Remove(filepath.Join(dir, HandoffPlacementFile)))
	must(t, os.Mkdir(filepath.Join(dir, HandoffPlacementFile), 0o700))
	if _, err := LoadHandoffPlacement(dir); err == nil {
		t.Fatal("an unreadable placement file was no error")
	}
}

// TestReportSignsTheDigestOfATaggedRevision: a consumer revision named
// repo:tag@digest, as Flux stamps a published artifact's contract, is
// reported about repo@digest, the only form the Evidence Server stores; a
// tagged ref is refused there and the report dropped.
func TestReportSignsTheDigestOfATaggedRevision(t *testing.T) {
	e := newAdapterEnv(t)
	p := intent(1, delivery.ProvisionCreate, values(20))
	repo, digest, _ := strings.Cut(consumerRef, "@")
	p.Revision = repo + ":0.10.0@" + digest
	e.push(e.key, p)
	e.tick()
	if got := e.reports(); len(got) != 1 {
		t.Fatalf("reports %+v", got)
	}
}

// TestRunnerSecretApprover: the runner asks its approver for the repository
// and digest a bundle reference pins, and with none wired nobody approves.
func TestRunnerSecretApprover(t *testing.T) {
	var got string
	r := &Runner{SecretApprover: func(_ context.Context, repo, digest string) string { got = repo + " " + digest; return "ana@acme.io" }}
	if who := r.approver(t.Context(), "reg.io/acme/pg@sha256:a")(); who != "ana@acme.io" || got != "reg.io/acme/pg sha256:a" {
		t.Errorf("%q %q", who, got)
	}
	if who := (&Runner{}).approver(t.Context(), "reg.io/acme/pg@sha256:a")(); who != "" {
		t.Errorf("no approver wired: %q", who)
	}
}

// statusIntent is intent 1 creating the resource and asking the adapter to
// report endpoints.otlp from the XR path ingest.url and endpoints.ui from
// endpoints.ui.
func statusIntent() delivery.ProvisionIntent {
	p := intent(1, delivery.ProvisionCreate, values(20))
	p.Changes[0].Status = map[string]string{"endpoints.otlp": "ingest.url", "endpoints.ui": "endpoints.ui"}
	return p
}

// TestRunnerReportsDeclaredStatusOnReady: a Ready resource reports the
// value at each status path the intent names, through its XR path; a path
// it does not name, a value with credentials and one over the bound are
// never reported.
func TestRunnerReportsDeclaredStatusOnReady(t *testing.T) {
	e := newAdapterEnv(t)
	e.statusOnGet(func(o *unstructured.Unstructured) {
		_ = unstructured.SetNestedField(o.Object, "https://otlp.obs.example.io:443", "status", "ingest", "url")
		_ = unstructured.SetNestedField(o.Object, "https://admin:pw@grafana.obs.example.io", "status", "endpoints", "ui")
		_ = unstructured.SetNestedField(o.Object, "s3cret", "status", "password")
	})
	e.push(e.key, statusIntent())
	e.tick()
	p := provisioned(t, e.reports()[0])
	if want := map[string]string{"endpoints.otlp": "https://otlp.obs.example.io:443"}; p.Phase != evidence.PhaseReady || !maps.Equal(p.Status, want) {
		t.Fatalf("status %v, want %v", p.Status, want)
	}
}

// TestRunnerReportsAgainWhenStatusChanges: a Ready resource whose status
// value appears after its first report is reported again with it.
func TestRunnerReportsAgainWhenStatusChanges(t *testing.T) {
	e := newAdapterEnv(t)
	e.push(e.key, statusIntent())
	e.tick()
	if p := provisioned(t, e.reports()[0]); p.Status != nil {
		t.Fatalf("status %v before the XR holds one", p.Status)
	}
	o := e.object()
	must(t, unstructured.SetNestedField(o.Object, "https://otlp.obs.example.io:443", "status", "ingest", "url"))
	must(t, e.dyn.Tracker().Update(xrGVR, o, "team-billing"))
	e.runner.observeApplied(t.Context())
	e.runner.flush(t.Context())
	r := e.reports()
	if got := provisioned(t, r[len(r)-1]); len(r) != 2 || got.Status["endpoints.otlp"] != "https://otlp.obs.example.io:443" {
		t.Fatalf("%d reports, last status %v", len(r), got.Status)
	}
}

func TestAppliedSigChangesWithStatus(t *testing.T) {
	a := outcome{phase: evidence.PhaseReady, status: map[string]string{"endpoints.otlp": "https://a"}}
	b := outcome{phase: evidence.PhaseReady, status: map[string]string{"endpoints.otlp": "https://b"}}
	if appliedSig(a) == appliedSig(b) || appliedSig(a) == appliedSig(outcome{phase: evidence.PhaseReady}) {
		t.Fatal("a status change leaves the signature unchanged")
	}
}

// TestStatusValuesBounded: at most MaxProvisionStatus values, an unreadable
// annotation or a non-string value reports none.
func TestStatusValuesBounded(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	markReady(u)
	paths := map[string]string{}
	for i := range evidence.MaxProvisionStatus + 3 {
		k := fmt.Sprintf("e%02d", i)
		paths[k] = k
		_ = unstructured.SetNestedField(u.Object, "v", "status", k)
	}
	_ = unstructured.SetNestedField(u.Object, int64(3), "status", "n")
	paths["n"] = "n"
	b, _ := json.Marshal(paths)
	u.SetAnnotations(map[string]string{AnnotationStatusPaths: string(b)})
	if got := statusValues(u); len(got) != evidence.MaxProvisionStatus || got["e00"] != "v" {
		t.Fatalf("values %v", got)
	}
	u.SetAnnotations(map[string]string{AnnotationStatusPaths: "{"})
	if got := statusValues(u); got != nil {
		t.Fatalf("an unreadable annotation read %v", got)
	}
	u.SetAnnotations(map[string]string{AnnotationStatusPaths: string(b)})
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": "False"}}, "status", "conditions")
	if got := statusValues(u); got != nil {
		t.Fatalf("a resource not Ready read %v", got)
	}
}
