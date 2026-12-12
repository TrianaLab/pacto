/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package changerecorder

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
	admissionv1 "k8s.io/api/admission/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	metadatafake "k8s.io/client-go/metadata/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
)

type failingSigner struct{}

func (failingSigner) Sign(context.Context, string, []byte) ([]byte, error) {
	return nil, errors.New("kms down")
}

// TestRecorderEdges: every replica records (no leader election); a create
// by generateName names its prefix and is never read back; with no
// operator Deployment no grant is read; a record that cannot be signed is
// dropped and counted; nothing is read back while records wait for the
// registry.
func TestRecorderEdges(t *testing.T) {
	s := &sink{}
	r, _ := newTestRecorder(t, s)
	if r.NeedLeaderElection() {
		t.Fatal("the recorder must run on every replica")
	}
	q := request("bob", admissionv1.Create, "shop", "", `{"metadata":{"generateName":"job-"}}`)
	q.Name = ""
	c := change{req: q, at: r.Now()}
	if p := r.outsidePlan(t.Context(), c); p.Name != "job-*" || r.checkOf(c, p) != nil {
		t.Fatalf("generateName: %+v", p)
	}
	if got := r.kindOf(metav1.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}); got != "deployments" {
		t.Fatalf("no mapper: %q", got)
	}
	r.Deployment = ""
	if r.grantedFor(t.Context(), "system:serviceaccount:agents:claude") != "" {
		t.Fatal("a grant read with no operator Deployment")
	}
	r.Signer = failingSigner{}
	r.write(t.Context(), delivery.OutsidePlan{Kind: "Deployment", Name: "api"}, nil)
	if r.dropped.Load() != 1 || len(s.got) != 0 {
		t.Fatalf("unsigned: dropped %d, pushed %d", r.dropped.Load(), len(s.got))
	}
	r.buffer = []pending{{}}
	r.checks = []check{{due: time.Time{}}}
	r.readBack(t.Context())
	if len(r.checks) != 1 {
		t.Fatal("read back while records wait for the registry")
	}
}

// TestApplied: what a read of the object back says of each operation; a
// read that fails tells nothing.
func TestApplied(t *testing.T) {
	sch := runtime.NewScheme()
	_ = metav1.AddMetaToScheme(sch)
	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	now := metav1.Now()
	obj := &metav1.PartialObjectMetadata{TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "api", ResourceVersion: "8", DeletionTimestamp: &now, Finalizers: []string{"x"}}}
	md := metadatafake.NewSimpleMetadataClient(sch, obj)
	r, _ := newTestRecorder(t, &sink{})
	r.Metadata = md
	at := func(op admissionv1.Operation, name, oldRV string) check {
		return check{p: delivery.OutsidePlan{Operation: string(op), Namespace: "shop", Name: name}, gvr: gvr, oldRV: oldRV}
	}
	for name, tc := range map[string]struct {
		c              check
		applied, known bool
	}{
		"deleting":      {at(admissionv1.Delete, "api", "7"), true, true},
		"deleted":       {at(admissionv1.Delete, "gone", "7"), true, true},
		"created":       {at(admissionv1.Create, "api", ""), true, true},
		"not yet":       {at(admissionv1.Create, "gone", ""), false, true},
		"updated":       {at(admissionv1.Update, "api", "7"), true, true},
		"same version":  {at(admissionv1.Update, "api", "8"), false, true},
		"cluster-scope": {check{p: delivery.OutsidePlan{Operation: "CREATE", Name: "gone"}, gvr: gvr}, false, true},
	} {
		if applied, known := r.applied(t.Context(), tc.c); applied != tc.applied || known != tc.known {
			t.Errorf("%s: applied %v known %v", name, applied, known)
		}
	}
	md.PrependReactor("get", "deployments", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(gvr.GroupResource(), "api", errors.New("no"))
	})
	if applied, known := r.applied(t.Context(), at(admissionv1.Update, "api", "7")); applied || known {
		t.Fatal("a forbidden read told something")
	}
}

// TestPushToAnchorsAgainAfterAFailure: the first push anchors the stream; a
// failed push anchors it again on the next, which fails while the registry
// does.
func TestPushToAnchorsAgainAfterAFailure(t *testing.T) {
	inner := registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0)))
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if down.Load() {
			http.Error(w, `{"errors":[{"code":"UNAVAILABLE"}]}`, http.StatusServiceUnavailable)
			return
		}
		inner.ServeHTTP(w, q)
	}))
	defer srv.Close()
	repo, _ := ocireferrer.Open(strings.TrimPrefix(srv.URL, "http://")+"/acme/pacto-targets", ocireferrer.Options{})
	push := PushTo(repo)
	p := delivery.OutsidePlan{Cluster: "uid", Outcome: delivery.OutsidePlanDelayed, Count: 1, At: "2026-12-11T10:00:00Z"}
	bundle, _ := delivery.SignOutsidePlan(t.Context(), testSigner(t), p)
	if _, err := push(t.Context(), bundle, p); err != nil {
		t.Fatal(err)
	}
	down.Store(true)
	for range 2 {
		if _, err := push(t.Context(), bundle, p); err == nil {
			t.Fatal("pushed while the registry is down")
		}
	}
}

// TestScaleNamespaceAndRetry: a scale write names the workload and reads
// its labels when it can; a Namespace names no namespace of its own; an
// update not shown yet is read again later.
func TestScaleNamespaceAndRetry(t *testing.T) {
	sch := runtime.NewScheme()
	_ = metav1.AddMetaToScheme(sch)
	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	md := metadatafake.NewSimpleMetadataClient(sch, &metav1.PartialObjectMetadata{TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "api", ResourceVersion: "8"}})
	r, _ := newTestRecorder(t, &sink{})
	r.Metadata = md
	at := func(op admissionv1.Operation, name, oldRV string) check {
		return check{p: delivery.OutsidePlan{Operation: string(op), Namespace: "shop", Name: name}, gvr: gvr, oldRV: oldRV}
	}
	scale := request("bob", admissionv1.Update, "shop", `{"spec":{"replicas":1}}`, `{"spec":{"replicas":2}}`)
	scale.SubResource = "scale"
	if r.labelsOf(t.Context(), scale) != nil {
		t.Fatal("labels of an object with none")
	}
	scale.Name = "gone"
	if r.labelsOf(t.Context(), scale) != nil {
		t.Fatal("labels of a missing object")
	}
	r.Metadata = nil
	if p := r.outsidePlan(t.Context(), change{req: scale, at: r.Now()}); p.Kind != "deployments" || p.Fields[0] != "spec.replicas" {
		t.Fatalf("scale with no mapper or reader: %+v", p)
	}
	ns := request("bob", admissionv1.Create, "shop", "", `{"metadata":{"name":"shop"}}`)
	ns.Kind = metav1.GroupVersionKind{Version: "v1", Kind: "Namespace"}
	if p := r.outsidePlan(t.Context(), change{req: ns, at: r.Now()}); p.Object() != "Namespace api" {
		t.Fatalf("namespace: %q", p.Object())
	}
	r.Metadata = md
	// An update not shown yet is read again later, until checkFor.
	c := at(admissionv1.Update, "api", "8")
	c.at = r.Now()
	r.checks = []check{c}
	r.readBack(t.Context())
	if len(r.checks) != 1 || !r.checks[0].due.After(r.Now()) {
		t.Fatalf("not shown yet: %+v", r.checks)
	}
}
