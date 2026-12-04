package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/controller"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
)

// writingManager is an observeManager that also hands out event recorders, so the writing profiles wire
// every component.
type writingManager struct{ *observeManager }

func (writingManager) GetEventRecorderFor(string) record.EventRecorder { return &record.FakeRecorder{} }

// TestComponentsWiringGolden (452-R1, operator-14) pins which runnables registerControllers adds, in order, per
// profile: the wiring table must add the same components in the same order as the sequential wiring did.
func TestComponentsWiringGolden(t *testing.T) {
	const ns = "pacto"
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	prev := dashboardImage
	dashboardImage = "ghcr.io/trianalab/pacto:test"
	t.Cleanup(func() { dashboardImage = prev })
	api := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(api.Close)

	got := map[string][]string{}
	for _, profile := range []string{"observe", "platform"} {
		operator := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator", Namespace: ns, UID: "u-1"}}
		c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(operator).Build()
		mgr := writingManager{&observeManager{fakeManager: &fakeManager{c: c}, cfg: &rest.Config{Host: api.URL}}}
		o := &options{profiles: []string{profile}, enableDashboard: true, enableEvidence: true,
			nodeAgentNamespace: "pacto-node-agent", dashboardIndex: dashboardIndexAuto, fleetReadSecret: "fleet-read",
			adoptionFluxGate: true, evidenceTrustSecret: "evidence-trust",
			evidenceSubjects: []string{"ghcr.io/acme/payments"}}
		addIdpInstalls(mgr, o, ns)
		if err := addFluxGate(mgr, o); err != nil {
			t.Fatal(err)
		}
		if err := addComponents(mgr, o, ns, nil, nil, &controller.PactoReconciler{}); err != nil {
			t.Fatalf("%s: %v", profile, err)
		}
		for _, r := range mgr.added {
			got[profile] = append(got[profile], fmt.Sprintf("%T", r))
		}
	}
	goldentest.Assert(t, "testdata/components-added.json", got)
}
