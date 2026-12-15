/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package changerecorder

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus/testutil"
	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/agentaccess"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// sink is a Push that keeps what it is given, failing while down.
type sink struct {
	mu    sync.Mutex
	down  bool
	delay time.Duration
	got   []delivery.OutsidePlan
}

func (s *sink) push(_ context.Context, _ []byte, p delivery.OutsidePlan) (string, error) {
	time.Sleep(s.delay)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		return "", errors.New("registry unreachable")
	}
	s.got = append(s.got, p)
	return fmt.Sprintf("reg/acme/pacto-targets@sha256:%064d", len(s.got)), nil
}

func (s *sink) lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.got))
	for _, p := range s.got {
		out = append(out, p.Line())
	}
	return out
}

func testSigner(t testing.TB) delivery.Signer {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	return signing.Keyed(kp, "")
}

// clock is a settable Now.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTestRecorder(t testing.TB, s *sink, objs ...runtime.Object) (*Recorder, *clock) {
	t.Helper()
	sch := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(sch)
	_ = dv1.AddToScheme(sch)
	c := &clock{t: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)}
	return &Recorder{Cluster: "uid-member", ClusterName: "kind-member", Signer: testSigner(t), Push: s.push,
		Reader: fake.NewClientBuilder().WithScheme(sch).WithRuntimeObjects(objs...).Build(), Namespace: "pacto", Deployment: "pacto-operator",
		Own: []string{"pacto", "pacto-delivery"}, Now: c.now, Log: logr.Discard()}, c
}

// request is an admission request of user doing op on a Deployment.
func request(user string, op admissionv1.Operation, ns string, old, obj string) admission.Request {
	return admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{UID: "u", Operation: op, Namespace: ns, Name: "api",
		Kind:     metav1.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
		Resource: metav1.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"},
		UserInfo: authenticationv1.UserInfo{Username: user}, Object: runtime.RawExtension{Raw: []byte(obj)}, OldObject: runtime.RawExtension{Raw: []byte(old)}}}
}

const (
	oldDeploy = `{"metadata":{"name":"api","resourceVersion":"7"},"spec":{"replicas":1}}`
	newDeploy = `{"metadata":{"name":"api","resourceVersion":"7","labels":{"pacto.trianalab.io/environment":"staging"}},"spec":{"replicas":5}}`
)

// drain records what the queue holds, as Start does.
func drain(ctx context.Context, r *Recorder) {
	for {
		select {
		case c := <-r.q():
			r.record(ctx, c)
		default:
			return
		}
	}
}

// TestRecordsAgentForPerson: an agent an agent-access grant names reads as
// the agent for the grant's person, a person as themselves, an unknown
// service account as an agent alone; the field paths of an update and the
// environment its label or its namespace's one Stage names are recorded;
// an update that changes nothing is not.
func TestRecordsAgentForPerson(t *testing.T) {
	grant := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto", Name: "pacto-operator-agent-access"},
		Data: map[string]string{"values.yaml": "identities: [system:serviceaccount:agents:claude]\n", agentaccess.ForKey: "alice@acme.com"}}
	stage := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "web-prod"}, Spec: delivery.StageSpec{Environment: "prod"}}
	s := &sink{}
	r, _ := newTestRecorder(t, s, grant, stage)
	for _, req := range []admission.Request{
		request("system:serviceaccount:agents:claude", admissionv1.Update, "payments", oldDeploy, newDeploy),
		request("bob@acme.com", admissionv1.Update, "shop", oldDeploy, `{"metadata":{"name":"api"},"spec":{"replicas":2}}`),
		request("system:serviceaccount:ci:deployer", admissionv1.Delete, "shop", oldDeploy, ""),
		// A GitOps tool applying what is there changes no field: no record.
		request("system:serviceaccount:flux-system:kustomize-controller", admissionv1.Update, "shop", oldDeploy,
			`{"metadata":{"name":"api","resourceVersion":"8","managedFields":[{}]},"spec":{"replicas":1},"status":{"replicas":1}}`),
	} {
		if resp := r.Handle(t.Context(), req); !resp.Allowed {
			t.Fatalf("refused: %+v", resp)
		}
	}
	drain(t.Context(), r)
	want := []string{
		"system:serviceaccount:agents:claude for alice@acme.com update Deployment payments/api on staging/kind-member outside a plan (attempted): metadata.labels, spec.replicas",
		"bob@acme.com update Deployment shop/api on prod/kind-member outside a plan (attempted): spec.replicas",
		"system:serviceaccount:ci:deployer delete Deployment shop/api on prod/kind-member outside a plan (attempted)",
	}
	if got := s.lines(); !slices.Equal(got, want) {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if !s.got[2].Agent || s.got[2].OnBehalfOf != "" || s.got[1].Agent {
		t.Fatalf("classes %+v", s.got)
	}
}

// TestLeavesNoiseOut: dry runs, events, leases, reviews, the system
// namespaces, cluster machinery and Pacto's own controllers are never
// queued.
func TestLeavesNoiseOut(t *testing.T) {
	r, _ := newTestRecorder(t, &sink{})
	dry := true
	for name, req := range map[string]admission.Request{
		"dry run": func() admission.Request {
			q := request("bob", admissionv1.Update, "shop", "{}", "{}")
			q.DryRun = &dry
			return q
		}(),
		"event":       resource(request("bob", admissionv1.Create, "shop", "", "{}"), "", "events"),
		"new event":   resource(request("bob", admissionv1.Create, "shop", "", "{}"), "events.k8s.io", "events"),
		"lease":       resource(request("bob", admissionv1.Update, "shop", "{}", "{}"), "coordination.k8s.io", "leases"),
		"review":      resource(request("bob", admissionv1.Create, "", "", "{}"), "authorization.k8s.io", "subjectaccessreviews"),
		"token":       resource(request("bob", admissionv1.Create, "", "", "{}"), "authentication.k8s.io", "tokenreviews"),
		"kube-system": request("bob", admissionv1.Update, "kube-system", "{}", "{}"),
		"node":        request("system:node:kind-worker", admissionv1.Update, "shop", "{}", "{}"),
		"controller":  request("system:serviceaccount:kube-system:replicaset-controller", admissionv1.Create, "shop", "", "{}"),
		"manager":     request("system:kube-controller-manager", admissionv1.Update, "shop", "{}", "{}"),
		"pacto":       request("system:serviceaccount:pacto:pacto-operator", admissionv1.Update, "shop", "{}", "{}"),
		"promoter":    request("system:serviceaccount:pacto-delivery:pacto-delivery-promoter", admissionv1.Update, "shop", "{}", "{}"),
	} {
		if resp := r.Handle(t.Context(), req); !resp.Allowed || len(r.q()) != 0 {
			t.Fatalf("%s: allowed %v, queued %d", name, resp.Allowed, len(r.q()))
		}
	}
}

func resource(q admission.Request, group, res string) admission.Request {
	q.Resource = metav1.GroupVersionResource{Group: group, Version: "v1", Resource: res}
	return q
}

// TestQueueFullDropsAndCounts: a write that finds the queue full is
// allowed at once, dropped and counted, and the next flush records "some
// changes were not recorded" with the count.
func TestQueueFullDropsAndCounts(t *testing.T) {
	s := &sink{}
	r, _ := newTestRecorder(t, s)
	r.Queue = 1
	before := testutil.ToFloat64(droppedTotal)
	for range 3 {
		if resp := r.Handle(t.Context(), request("bob", admissionv1.Update, "shop", oldDeploy, newDeploy)); !resp.Allowed {
			t.Fatal("refused")
		}
	}
	if got := testutil.ToFloat64(droppedTotal) - before; got != 2 {
		t.Fatalf("dropped metric %v", got)
	}
	drain(t.Context(), r)
	r.flush(t.Context())
	got := s.lines()
	if len(got) != 2 || !strings.HasPrefix(got[1], "some changes were not recorded: 2 on kind-member since 2026-12-11T10:00:00Z") {
		t.Fatalf("got %v", got)
	}
	if s.got[1].Action() != "outsidePlanNotRecorded" || r.dropped.Load() != 0 {
		t.Fatalf("%+v %d", s.got[1], r.dropped.Load())
	}
}

// TestDelayedWhileRegistryDown: records written while the registry cannot
// be reached are kept, bounded, in order; once it is reached again a record
// saying records from the cluster are delayed goes first, then the kept
// ones, then the count of what the bound dropped. Nothing is read back
// while records wait.
func TestDelayedWhileRegistryDown(t *testing.T) {
	s := &sink{down: true}
	r, clk := newTestRecorder(t, s)
	r.Buffer = 2
	for _, user := range []string{"ana", "bob", "eve"} {
		r.Handle(t.Context(), request(user, admissionv1.Create, "shop", "", `{"metadata":{"name":"api"}}`))
	}
	drain(t.Context(), r)
	if len(r.buffer) != 2 || r.buffer[0].p.User != "bob" {
		t.Fatalf("buffer %+v", r.buffer)
	}
	r.flush(t.Context())
	if len(s.got) != 0 {
		t.Fatalf("pushed while down: %v", s.lines())
	}
	s.mu.Lock()
	s.down = false
	s.mu.Unlock()
	clk.add(retryEvery)
	r.flush(t.Context())
	got := s.lines()
	if len(got) != 4 || !strings.HasPrefix(got[0], "records from kind-member are delayed: 2 waited since 2026-12-11T10:00:00Z") ||
		!strings.HasPrefix(got[1], "bob create") || !strings.HasPrefix(got[2], "eve create") || !strings.HasPrefix(got[3], "some changes were not recorded: 1") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if len(r.buffer) != 0 || !r.delayedSince.IsZero() {
		t.Fatalf("buffer left %d", len(r.buffer))
	}
}

// TestLoadKeepsAdmissionInstant: thousands of writes sent to the webhook
// as fast as eight clients can, against a slow registry, each answered
// well inside the webhook's two-second timeout; every write is recorded,
// waiting or counted as dropped.
func TestLoadKeepsAdmissionInstant(t *testing.T) {
	const writes, clients = 6000, 8
	s := &sink{delay: 2 * time.Millisecond}
	r, _ := newTestRecorder(t, s)
	r.Now = time.Now
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	go func() { _ = r.Start(ctx); close(stopped) }()
	wh := &webhook.Admission{Handler: r}
	srv := httptest.NewServer(wh)
	defer srv.Close()
	body := func(i int) []byte {
		q := request("system:serviceaccount:agents:claude", admissionv1.Update, "shop", oldDeploy, newDeploy)
		q.UID = types.UID(fmt.Sprint("u", i))
		b, _ := json.Marshal(admissionv1.AdmissionReview{TypeMeta: metav1.TypeMeta{APIVersion: "admission.k8s.io/v1", Kind: "AdmissionReview"}, Request: &q.AdmissionRequest})
		return b
	}
	before := testutil.ToFloat64(droppedTotal)
	lat := make([]time.Duration, writes)
	var wg sync.WaitGroup
	start := time.Now()
	for c := range clients {
		wg.Go(func() {
			for i := c; i < writes; i += clients {
				t0 := time.Now()
				resp, err := srv.Client().Post(srv.URL, "application/json", bytes.NewReader(body(i)))
				if err != nil {
					t.Error(err)
					return
				}
				var rev admissionv1.AdmissionReview
				_ = json.NewDecoder(resp.Body).Decode(&rev)
				_ = resp.Body.Close()
				lat[i] = time.Since(t0)
				if rev.Response == nil || !rev.Response.Allowed {
					t.Errorf("write %d not allowed: %+v", i, rev.Response)
					return
				}
			}
		})
	}
	wg.Wait()
	elapsed := time.Since(start)
	slices.Sort(lat)
	p99, worst := lat[writes*99/100], lat[writes-1]
	t.Logf("%d writes in %s (%.0f per minute): p99 %s, worst %s", writes, elapsed, float64(writes)/elapsed.Minutes(), p99, worst)
	if worst >= 2*time.Second || p99 >= 200*time.Millisecond {
		t.Fatalf("admission latency p99 %s, worst %s: the webhook's timeout is 2s", p99, worst)
	}
	if float64(writes)/elapsed.Minutes() < 3000 {
		t.Fatalf("only %.0f writes per minute were sent", float64(writes)/elapsed.Minutes())
	}
	cancel()
	<-stopped // count only once the recorder has stopped
	dropped := int(testutil.ToFloat64(droppedTotal) - before)
	s.mu.Lock()
	recorded := 0
	for _, p := range s.got {
		if p.Outcome != delivery.OutsidePlanNotRecorded { // a drop summary records no write of its own
			recorded++
		}
	}
	s.mu.Unlock()
	if total := recorded + dropped + len(r.q()) + len(r.buffer); total != writes {
		t.Fatalf("recorded %d + dropped %d + queued %d + kept %d != %d", recorded, dropped, len(r.q()), len(r.buffer), writes)
	}
}

// Every request answers 200 even with a body it cannot decode: admission is never blocked.
func TestHandleNeverRefuses(t *testing.T) {
	r, _ := newTestRecorder(t, &sink{})
	srv := httptest.NewServer(&webhook.Admission{Handler: r})
	defer srv.Close()
	resp, err := http.Post(srv.URL, "application/json", strings.NewReader(`{"request":{"uid":"x","operation":"CONNECT","subResource":"exec",`+
		`"resource":{"version":"v1","resource":"pods"},"kind":{"version":"v1","kind":"PodExecOptions"},"name":"api-0","namespace":"shop","userInfo":{"username":"bob"}},`+
		`"apiVersion":"admission.k8s.io/v1","kind":"AdmissionReview"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	c := <-r.q()
	if p := r.outsidePlan(t.Context(), c); p.Kind != "Pod" || p.Fields[0] != "exec" || r.checkOf(c, p) != nil {
		t.Fatalf("%+v", p)
	}
}
