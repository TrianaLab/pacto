/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// crdEnv is a real apiserver serving the delivery CRDs, with namespaces ns.
func crdEnv(t *testing.T, ns ...string) client.Client {
	t.Helper()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make -C integrations/kubernetes ci-test")
	}
	te := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "config", "crd", "bases")}, ErrorIfCRDPathMissing: true}
	cfg, err := te.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = te.Stop() })
	c, err := client.New(cfg, client.Options{Scheme: newScheme()})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range ns {
		must(t, c.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: n}}))
	}
	return c
}

// stageDoc is a Stage block's document for service in payments, its
// vulnerability gate at minSeverity, adopting the Stage uid when set.
func stageDoc(service, minSeverity, adopts string) string {
	doc := "namespace: payments\nspec:\n  service: {name: " + service + "}\n  environment: production\n  applyRef: {name: " + service + "}\n" +
		"  gates:\n    vulnerabilities: {minSeverity: " + minSeverity + "}\n"
	if adopts != "" {
		doc += "adopts: " + adopts + "\n"
	}
	return doc
}

// stageBlockEnv is a promoter over a real apiserver whose Stage blocks are
// what publish last put there, signed as ana@acme.com.
type stageBlockEnv struct {
	c     client.Client
	r     *EnvironmentReconciler
	decls map[string]StageDeclaration
	ss    *sigtest.Sigstore
}

func newStageBlockEnv(t *testing.T) *stageBlockEnv {
	t.Helper()
	e := &stageBlockEnv{c: crdEnv(t, "payments", "pacto-system"), ss: sigtest.New(t)}
	e.r = &EnvironmentReconciler{Client: e.c, APIReader: e.c, Namespace: "pacto-system", Policy: withSigners(delivery.ClassPolicy{}, e.ss),
		Stages: func(context.Context) (map[string]StageDeclaration, error) { return e.decls, nil }}
	return e
}

// publish makes doc, signed for tag, the newest declaration of the block name.
func (e *stageBlockEnv) publish(t *testing.T, name, tag, doc string, agent bool) {
	t.Helper()
	e.decls = map[string]StageDeclaration{name: {Ref: "reg.example/acme/pacto-stages@sha256:" + tag,
		Bundle: signedDocAt(t, e.ss, delivery.SettingsDeclaration{Values: doc, Kind: string(block.KindStage), Tag: tag, Agent: agent})}}
}

// pass runs the Stage block step, each reading the private state back.
func (e *stageBlockEnv) pass(t *testing.T) string {
	return strings.Join(e.r.stageBlockPass(t.Context(), nil), "; ")
}

// get is the Stage payments/name, nil when there is none.
func (e *stageBlockEnv) get(t *testing.T, name string) *dv1.Stage {
	t.Helper()
	s := &dv1.Stage{}
	if err := e.c.Get(t.Context(), client.ObjectKey{Namespace: "payments", Name: name}, s); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		t.Fatal(err)
	}
	return s
}

// wantBlockLabels: s carries the labelling contract of its block at tag
// and the declaration it was applied from.
func wantBlockLabels(t *testing.T, s *dv1.Stage, tag string) {
	t.Helper()
	// The delivery managed label is what promoter-managed admits a write by.
	want := map[string]string{block.LabelBlock: s.Name, block.LabelBlockVersion: tag, block.LabelManagedBy: block.ManagedBy, delivery.ManagedLabel: delivery.ManagedBy}
	for k, v := range want {
		if s.Labels[k] != v {
			t.Errorf("label %s: %q", k, s.Labels[k])
		}
	}
	if s.Annotations[block.AnnotationSource] != "reg.example/acme/pacto-stages@sha256:"+tag {
		t.Errorf("source %q", s.Annotations[block.AnnotationSource])
	}
}

// TestStagesApplyFromOCI: the promoter applies the newest Stage block a
// person published to a real apiserver, each pass reading back the Stages
// the blocks own from its private state: it creates the Stage with the
// labelling contract and the declaration it came from, applies a newer
// declaration's gate over it, never applies an older or an agent's one, and
// deletes the Stage it created on the empty declaration.
func TestStagesApplyFromOCI(t *testing.T) {
	e := newStageBlockEnv(t)
	e.publish(t, "payments-production", "payments-production-1", stageDoc("payments", "high", ""), false)
	if why := e.pass(t); why != "" {
		t.Fatal(why)
	}
	s := e.get(t, "payments-production")
	if s == nil || s.Spec.Gates.Vulnerabilities == nil || s.Spec.Gates.Vulnerabilities.MinSeverity != "high" {
		t.Fatalf("the Stage block is applied: %+v", s)
	}
	wantBlockLabels(t, s, "payments-production-1")
	e.publish(t, "payments-production", "payments-production-2", stageDoc("payments", "critical", ""), false)
	if why := e.pass(t); why != "" {
		t.Fatal(why)
	}
	if s = e.get(t, "payments-production"); s.Spec.Gates.Vulnerabilities.MinSeverity != "critical" || s.Labels[block.LabelBlockVersion] != "payments-production-2" {
		t.Fatalf("the newer gate is applied: %+v", s.Spec.Gates)
	}
	for want, tag := range map[string]string{"older than payments-production-2": "payments-production-1", "an agent published it": "payments-production-3"} {
		e.publish(t, "payments-production", tag, stageDoc("payments", "low", ""), tag == "payments-production-3")
		if why := e.pass(t); !strings.Contains(why, want) || e.get(t, "payments-production").Spec.Gates.Vulnerabilities.MinSeverity != "critical" {
			t.Fatalf("%s: %q", want, why)
		}
	}
	e.publish(t, "payments-production", "payments-production-4", "", false)
	if why := e.pass(t); why != "" || e.get(t, "payments-production") != nil {
		t.Fatalf("the empty declaration deletes the Stage the block created: %q", why)
	}
}

// TestStageBlockAdoptsAHandWrittenStageByUID: a Stage written by hand
// stays as it is under a block of its name until a declaration's adopts
// names its uid; the block then owns it.
func TestStageBlockAdoptsAHandWrittenStageByUID(t *testing.T) {
	e := newStageBlockEnv(t)
	hand := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "checkout-production"},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "checkout"}, Environment: "production", ApplyRef: delivery.ApplyRef{Name: "checkout"}}}
	must(t, e.c.Create(t.Context(), hand))
	e.publish(t, "checkout-production", "checkout-production-1", stageDoc("checkout", "high", ""), false)
	if why := e.pass(t); !strings.Contains(why, "written by hand exists") || !strings.Contains(why, "adopts: "+string(hand.UID)) ||
		e.get(t, "checkout-production").Spec.Gates.Vulnerabilities != nil {
		t.Fatalf("a hand-written Stage stays as it is: %q", why)
	}
	e.publish(t, "checkout-production", "checkout-production-2", stageDoc("checkout", "high", string(hand.UID)), false)
	if why := e.pass(t); why != "" || e.get(t, "checkout-production").Spec.Gates.Vulnerabilities == nil {
		t.Fatalf("the declaration that names its uid adopts it: %q", why)
	}
	e.publish(t, "checkout-production", "checkout-production-3", stageDoc("checkout", "critical", ""), false)
	if why := e.pass(t); why != "" || e.get(t, "checkout-production").Spec.Gates.Vulnerabilities.MinSeverity != "critical" {
		t.Fatalf("the block owns the adopted Stage: %q", why)
	}
}

// TestStageBlockOwnsEveryFieldAndRetiresWhenUnpublished: the block owns
// every field of the Stage's spec, so a direct write (a gate here) is
// put back on the next pass, and a block no longer published at all
// retires the Stage it created.
func TestStageBlockOwnsEveryFieldAndRetiresWhenUnpublished(t *testing.T) {
	e := newStageBlockEnv(t)
	e.publish(t, "payments-production", "payments-production-1", stageDoc("payments", "high", ""), false)
	if why := e.pass(t); why != "" {
		t.Fatal(why)
	}
	s := e.get(t, "payments-production")
	drift := s.DeepCopy()
	drift.Spec.Gates.Vulnerabilities.MinSeverity = "low"
	must(t, e.c.Update(t.Context(), drift))
	if why := e.pass(t); why != "" || e.get(t, "payments-production").Spec.Gates.Vulnerabilities.MinSeverity != "high" {
		t.Fatalf("a direct write is put back: %q %+v", why, e.get(t, "payments-production").Spec)
	}
	e.decls = map[string]StageDeclaration{}
	if why := e.pass(t); why != "" || e.get(t, "payments-production") != nil {
		t.Fatalf("a block no longer published retires its Stage: %q", why)
	}
}

// stageDocAt is stageDoc starting on level.
func stageDocAt(service, minSeverity, adopts, level string) string {
	return strings.Replace(stageDoc(service, minSeverity, adopts), "  environment:", "  startLevel: "+level+"\n  environment:", 1)
}

// TestStageBlockSetsTheStartLevelItDeclares: the Stage a block creates
// starts on the level it declares; over a Stage that already runs (one it
// created, or one it adopts) the start level, fixed at creation, is kept so
// the rest of the block still applies, and the pass names the autonomy
// operation that moves the level.
func TestStageBlockSetsTheStartLevelItDeclares(t *testing.T) {
	e := newStageBlockEnv(t)
	e.publish(t, "payments-production", "payments-production-1", stageDocAt("payments", "high", "", "advise"), false)
	if why := e.pass(t); why != "" {
		t.Fatal(why)
	}
	if s := e.get(t, "payments-production"); s.Spec.StartLevel != delivery.LevelAdvise {
		t.Fatalf("the Stage starts on the level its block declares: %q", s.Spec.StartLevel)
	}
	e.publish(t, "payments-production", "payments-production-2", stageDocAt("payments", "critical", "", "autonomous"), false)
	why := e.pass(t)
	s := e.get(t, "payments-production")
	if s.Spec.Gates.Vulnerabilities.MinSeverity != "critical" || s.Spec.StartLevel != delivery.LevelAdvise {
		t.Fatalf("the rest of the block applies, the start level stays: %q %+v", why, s.Spec)
	}
	if !strings.Contains(why, "startLevel autonomous") || !strings.Contains(why, delivery.TypeAutonomy) {
		t.Fatalf("the pass names the autonomy operation that moves the level: %q", why)
	}
	e.publish(t, "payments-production", "payments-production-3", stageDocAt("payments", "critical", "", "advise"), false)
	if why := e.pass(t); why != "" {
		t.Fatalf("the start level it runs on says nothing: %q", why)
	}
}
