/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package changerecorder

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/go-containerregistry/pkg/registry"
	admissionregv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/agentaccess"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

const agentSA = "system:serviceaccount:agents:claude"

// recorderWebhook is the record-only webhook as the chart installs it:
// every write on every resource, always allowed, failurePolicy Ignore, a
// two-second timeout and no side effects on a dry run. The chart's
// matchConditions are left out so the handler's own rule is what keeps
// the noise out here.
func recorderWebhook() *admissionregv1.ValidatingWebhookConfiguration {
	ignore, none, timeout, path := admissionregv1.Ignore, admissionregv1.SideEffectClassNoneOnDryRun, int32(2), Path
	all := admissionregv1.AllScopes
	return &admissionregv1.ValidatingWebhookConfiguration{ObjectMeta: metav1.ObjectMeta{Name: "pacto-change-recorder"},
		Webhooks: []admissionregv1.ValidatingWebhook{{Name: "record.changes.pacto.trianalab.io",
			ClientConfig: admissionregv1.WebhookClientConfig{Service: &admissionregv1.ServiceReference{Namespace: "pacto", Name: "pacto-change-recorder", Path: &path}},
			Rules: []admissionregv1.RuleWithOperations{{Operations: []admissionregv1.OperationType{admissionregv1.Create, admissionregv1.Update, admissionregv1.Delete},
				Rule: admissionregv1.Rule{APIGroups: []string{"*"}, APIVersions: []string{"*"}, Resources: []string{"*", "*/scale"}, Scope: &all}}},
			FailurePolicy: &ignore, SideEffects: &none, TimeoutSeconds: &timeout, AdmissionReviewVersions: []string{"v1"}}}}
}

// world is an API server whose webhook is a recorder pushing to an
// in-memory registry.
type world struct {
	t      *testing.T
	admin  client.Client
	cfg    *rest.Config
	repo   *remote.Repository
	verify func([]byte) error
	// hold, while set, keeps every push waiting until it is closed.
	hold atomic.Pointer[chan struct{}]
}

func startWorld(t *testing.T) *world {
	t.Helper()
	env := &envtest.Environment{WebhookInstallOptions: envtest.WebhookInstallOptions{
		ValidatingWebhooks: []*admissionregv1.ValidatingWebhookConfiguration{recorderWebhook()}}}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		dirs, _ := filepath.Glob(filepath.Join("..", "..", "bin", "k8s", "*"))
		if len(dirs) == 0 {
			t.Skip("no envtest control plane: run make setup-envtest")
		}
		sort.Strings(dirs)
		env.BinaryAssetsDirectory = dirs[len(dirs)-1]
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	sch := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(sch)
	_ = dv1.AddToScheme(sch)
	admin, err := client.New(cfg, client.Options{Scheme: sch})
	if err != nil {
		t.Fatal(err)
	}

	reg := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(reg.Close)
	repo, _ := ocireferrer.Open(strings.TrimPrefix(reg.URL, "http://")+"/acme/pacto-targets", ocireferrer.Options{})
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	pub, _ := delivery.PublicKeyPEM(kp.GetPublicKey())
	verify, err := signing.OpenKey(delivery.TrustedKey{PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	md, err := metadata.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, admin: admin, cfg: cfg, repo: repo, verify: verify}
	push := PushTo(repo)
	rec := &Recorder{Cluster: "uid-hub", ClusterName: "kind-hub", Signer: signing.Keyed(kp, ""), Reader: admin, Mapper: admin.RESTMapper(), Namespace: "pacto",
		Deployment: "pacto-operator", Own: []string{"pacto"}, Metadata: md, Queue: 8, Now: time.Now, Log: logr.Discard(),
		Push: func(ctx context.Context, b []byte, p delivery.OutsidePlan) (string, error) {
			if h := w.hold.Load(); h != nil {
				<-*h
			}
			return push(ctx, b, p)
		}}
	wio := env.WebhookInstallOptions
	srv := webhook.NewServer(webhook.Options{Host: wio.LocalServingHost, Port: wio.LocalServingPort, CertDir: wio.LocalServingCertDir})
	srv.Register(Path, &webhook.Admission{Handler: rec})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Start(ctx) }()
	go func() { _ = rec.Start(ctx) }()
	deadline := time.Now().Add(10 * time.Second)
	for srv.StartedChecker()(nil) != nil {
		if time.Now().After(deadline) {
			t.Fatal("the webhook server did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}

	for _, ns := range []string{"payments", "pacto", "agents"} {
		w.must(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}))
	}
	w.must(admin.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto", Name: "pacto-operator-agent-access"},
		Data: map[string]string{"values.yaml": "identities: [" + agentSA + "]\n", agentaccess.ForKey: "alice@acme.com"}}))
	for _, u := range []string{agentSA, "bob@acme.com", "system:serviceaccount:pacto:pacto-operator"} {
		w.must(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: strings.NewReplacer(":", "-", "@", "-").Replace(u)},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "cluster-admin"},
			Subjects: []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: "User", Name: u}}}))
	}
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// as is a client that authenticates as user.
func (w *world) as(user string) client.Client {
	w.t.Helper()
	cfg := rest.CopyConfig(w.cfg)
	cfg.Impersonate = rest.ImpersonationConfig{UserName: user}
	c, err := client.New(cfg, client.Options{})
	w.must(err)
	return c
}

// records are the cluster's outside-plan records, opened under its key.
func (w *world) records() []delivery.OutsidePlan {
	w.t.Helper()
	got, _, err := (&deliveryrecord.Reader{}).ListPredicate(context.Background(), w.repo, delivery.OutsidePlanStream("uid-hub"), delivery.PredicateOutsidePlan, "", 500)
	if err != nil {
		return nil // the stream is anchored with the first record
	}
	out := make([]delivery.OutsidePlan, 0, len(got))
	for _, f := range got {
		p, err := openOutsidePlan(f.Bundle, w.verify)
		w.must(err)
		out = append(out, p)
	}
	return out
}

// waitFor returns the record match picks, failing after a while.
func (w *world) waitFor(what string, match func(delivery.OutsidePlan) bool) delivery.OutsidePlan {
	w.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		recs := w.records()
		if i := slices.IndexFunc(recs, match); i >= 0 {
			return recs[i]
		}
		if time.Now().After(deadline) {
			lines := make([]string, 0, len(recs))
			for _, p := range recs {
				lines = append(lines, p.Line())
			}
			w.t.Fatalf("no record %s among:\n%s", what, strings.Join(lines, "\n"))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// TestRecorderOnAPIServer: on a real API server, every write is allowed;
// an agent's kubectl-style replica edit is recorded attempted, as the agent
// for the person its grant names, with the field it changed and its
// environment, then applied once the recorder reads the change back; a
// person's create is recorded as the person; events, leases, the system
// namespaces and Pacto's own controller writes are not recorded; and a
// full queue is counted and said.
func TestRecorderOnAPIServer(t *testing.T) {
	w := startWorld(t)
	w.agentEdit()
	bob := w.personWrites()
	w.noiseLeftOut(bob)
	w.queueFull(bob)
}

func (w *world) agentEdit() {
	t, ctx := w.t, w.t.Context()
	replicas := int32(1)
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "api", Labels: map[string]string{"delivery.pacto.trianalab.io/environment": "prod"}},
		Spec: appsv1.DeploymentSpec{Replicas: &replicas, Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "api"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "api"}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "ghcr.io/acme/api:1"}}}}}}
	w.must(w.as("system:serviceaccount:pacto:pacto-operator").Create(ctx, dep))
	agent := w.as(agentSA)
	cur := &appsv1.Deployment{}
	w.must(agent.Get(ctx, client.ObjectKeyFromObject(dep), cur))
	replicas = 5
	cur.Spec.Replicas = &replicas
	w.must(agent.Update(ctx, cur))
	attempted := w.waitFor("of the agent's replica edit", func(p delivery.OutsidePlan) bool {
		return p.Outcome == delivery.OutsidePlanAttempted && p.Operation == "UPDATE" && p.Name == "api"
	})
	if want := agentSA + " for alice@acme.com update Deployment payments/api on prod/kind-hub outside a plan (attempted): spec.replicas"; attempted.Line() != want {
		t.Fatalf("attempted: %q", attempted.Line())
	}
	applied := w.waitFor("marking the edit applied", func(p delivery.OutsidePlan) bool {
		return p.Outcome == delivery.OutsidePlanApplied && p.Operation == "UPDATE" && p.Name == "api"
	})
	if applied.Attempted == "" || applied.Actor() != attempted.Actor() || !slices.Equal(applied.Fields, []string{"spec.replicas"}) {
		t.Fatalf("applied: %+v", applied)
	}
	w.agentScale(agent, cur, applied)
}

// agentScale: kubectl scale writes the Deployment's scale subresource; the
// record names the Deployment and its environment, and the change is read
// back from it.
func (w *world) agentScale(agent client.Client, cur *appsv1.Deployment, applied delivery.OutsidePlan) {
	t, ctx := w.t, w.t.Context()
	scale := &autoscalingv1.Scale{}
	w.must(agent.SubResource("scale").Get(ctx, cur, scale))
	scale.Spec.Replicas = 7
	w.must(agent.SubResource("scale").Update(ctx, cur, client.WithSubResourceBody(scale)))
	scaled := w.waitFor("of the agent's kubectl scale applied", func(p delivery.OutsidePlan) bool {
		return p.Outcome == delivery.OutsidePlanApplied && p.Kind == "Deployment" && p.Name == "api" && p.At != applied.At && p.Attempted != applied.Attempted
	})
	if !slices.Equal(scaled.Fields, []string{"spec.replicas"}) || scaled.Group != "apps" || scaled.Environment != "prod" {
		t.Fatalf("scaled: %+v", scaled)
	}
}

func (w *world) personWrites() client.Client {
	bob := w.as("bob@acme.com")
	w.must(bob.Create(w.t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "flags"}, Data: map[string]string{"beta": "on"}}))
	person := w.waitFor("of bob's create", func(p delivery.OutsidePlan) bool {
		return p.Name == "flags" && p.Outcome == delivery.OutsidePlanApplied
	})
	if person.Actor() != "bob@acme.com" || person.Agent || person.Where() != "kind-hub" {
		w.t.Fatalf("person: %+v", person)
	}
	return bob
}

// noiseLeftOut writes noise, then one last write: once that is recorded,
// nothing before it was.
func (w *world) noiseLeftOut(bob client.Client) {
	ctx := w.t.Context()
	w.must(bob.Create(ctx, &corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "api.1"},
		InvolvedObject: corev1.ObjectReference{Kind: "Deployment", Namespace: "payments", Name: "api"}, Reason: "Scaled", Message: "scaled"}))
	w.must(bob.Create(ctx, &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "leader"}}))
	w.must(bob.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "bob"}}))
	w.must(w.as("system:serviceaccount:pacto:pacto-operator").Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "own"}}))
	w.must(bob.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "flags"}}))
	w.waitFor("of bob's delete", func(p delivery.OutsidePlan) bool { return p.Name == "flags" && p.Operation == "DELETE" })
	for _, p := range w.records() {
		if p.Kind == "Event" || p.Kind == "Lease" || p.Namespace == "kube-system" || p.Name == "own" || p.Name == "api" && p.Operation == "CREATE" {
			w.t.Errorf("recorded noise: %s", p.Line())
		}
	}
}

// queueFull holds every push so the queue fills: writes are still allowed
// at once, and what found it full is counted and said.
func (w *world) queueFull(bob client.Client) {
	h := make(chan struct{})
	w.hold.Store(&h)
	start := time.Now()
	for i := range 20 {
		w.must(bob.Create(w.t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "burst-" + strconv.Itoa(i)}}))
	}
	if d := time.Since(start); d > 10*time.Second {
		w.t.Fatalf("20 writes took %s while the registry held", d)
	}
	w.hold.Store(nil)
	close(h)
	lost := w.waitFor("saying some changes were not recorded", func(p delivery.OutsidePlan) bool { return p.Outcome == delivery.OutsidePlanNotRecorded })
	if lost.Count < 20-8-1 || !strings.HasPrefix(lost.Line(), "some changes were not recorded: ") {
		w.t.Fatalf("not recorded: %+v", lost)
	}
}

// openOutsidePlan verifies bundle with verify and decodes the record it
// signs, as a reader of the registry does.
func openOutsidePlan(bundle []byte, verify func([]byte) error) (delivery.OutsidePlan, error) {
	if err := verify(bundle); err != nil {
		return delivery.OutsidePlan{}, err
	}
	var b struct {
		DSSEEnvelope struct {
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	var st delivery.OutsidePlanStatement
	if err := json.Unmarshal(bundle, &b); err != nil {
		return delivery.OutsidePlan{}, err
	}
	if err := json.Unmarshal(b.DSSEEnvelope.Payload, &st); err != nil {
		return delivery.OutsidePlan{}, err
	}
	return st.Predicate, st.Predicate.Check()
}
