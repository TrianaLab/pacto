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
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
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

// TestStagesApplyFromOCI: the promoter applies the newest Stage block a
// person published to a real apiserver, each pass reading back the Stages
// the blocks own from its private state: it creates the Stage with the
// labelling contract and the declaration it came from, applies a newer
// declaration's gate over it, never applies an older or an agent's one,
// leaves a hand-written Stage as it is until a declaration adopts it by its
// uid, and deletes the Stage it created on the empty declaration.
func TestStagesApplyFromOCI(t *testing.T) {
	c := crdEnv(t, "payments", "pacto-system")
	ss := sigtest.New(t)
	decls := map[string]StageDeclaration{}
	publish := func(name, tag, doc string, agent bool) {
		decls = map[string]StageDeclaration{name: {Ref: "reg.example/acme/pacto-stages@sha256:" + tag,
			Bundle: signedDocAt(t, ss, delivery.SettingsDeclaration{Values: doc, Kind: string(block.KindStage), Tag: tag, Agent: agent})}}
	}
	r := &EnvironmentReconciler{Client: c, APIReader: c, Namespace: "pacto-system", Policy: withSigners(delivery.ClassPolicy{}, ss),
		Stages: func(context.Context) (map[string]StageDeclaration, error) { return decls, nil }}
	pass := func() string { return strings.Join(r.stageBlockPass(t.Context(), nil), "; ") }
	get := func(name string) *dv1.Stage {
		t.Helper()
		s := &dv1.Stage{}
		if err := c.Get(t.Context(), client.ObjectKey{Namespace: "payments", Name: name}, s); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			t.Fatal(err)
		}
		return s
	}

	publish("payments-production", "payments-production-1", stageDoc("payments", "high", ""), false)
	if why := pass(); why != "" {
		t.Fatal(why)
	}
	s := get("payments-production")
	if s == nil || s.Spec.Gates.Vulnerabilities == nil || s.Spec.Gates.Vulnerabilities.MinSeverity != "high" ||
		s.Labels[block.LabelBlock] != "payments-production" || s.Labels[block.LabelBlockVersion] != "payments-production-1" ||
		s.Labels[block.LabelManagedBy] != block.ManagedBy || s.Annotations[block.AnnotationSource] != "reg.example/acme/pacto-stages@sha256:payments-production-1" {
		t.Fatalf("the Stage block is applied: %+v", s)
	}
	publish("payments-production", "payments-production-2", stageDoc("payments", "critical", ""), false)
	if why := pass(); why != "" {
		t.Fatal(why)
	}
	if s = get("payments-production"); s.Spec.Gates.Vulnerabilities.MinSeverity != "critical" || s.Labels[block.LabelBlockVersion] != "payments-production-2" {
		t.Fatalf("the newer gate is applied: %+v", s.Spec.Gates)
	}
	for want, d := range map[string]func(){
		"older than payments-production-2": func() {
			publish("payments-production", "payments-production-1", stageDoc("payments", "low", ""), false)
		},
		"an agent published it": func() { publish("payments-production", "payments-production-3", stageDoc("payments", "low", ""), true) },
	} {
		d()
		if why := pass(); !strings.Contains(why, want) || get("payments-production").Spec.Gates.Vulnerabilities.MinSeverity != "critical" {
			t.Fatalf("%s: %q", want, why)
		}
	}

	hand := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: "payments", Name: "checkout-production"},
		Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "checkout"}, Environment: "production", ApplyRef: delivery.ApplyRef{Name: "checkout"}}}
	must(t, c.Create(t.Context(), hand))
	publish("checkout-production", "checkout-production-1", stageDoc("checkout", "high", ""), false)
	if why := pass(); !strings.Contains(why, "written by hand exists") || !strings.Contains(why, "adopts: "+string(hand.UID)) ||
		get("checkout-production").Spec.Gates.Vulnerabilities != nil {
		t.Fatalf("a hand-written Stage stays as it is: %q", why)
	}
	publish("checkout-production", "checkout-production-2", stageDoc("checkout", "high", string(hand.UID)), false)
	if why := pass(); why != "" || get("checkout-production").Spec.Gates.Vulnerabilities == nil {
		t.Fatalf("the declaration that names its uid adopts it: %q", why)
	}

	publish("payments-production", "payments-production-4", "", false)
	if why := pass(); why != "" || get("payments-production") != nil {
		t.Fatalf("the empty declaration deletes the Stage the block created: %q", why)
	}
}
