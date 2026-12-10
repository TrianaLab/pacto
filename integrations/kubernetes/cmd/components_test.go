package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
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
		if err := addComponents(mgr, o, ns, nil, nil, &controller.PactoReconciler{}); err != nil {
			t.Fatalf("%s: %v", profile, err)
		}
		for _, r := range mgr.added {
			got[profile] = append(got[profile], fmt.Sprintf("%T", r))
		}
	}
	goldentest.Assert(t, "testdata/components-added.json", got)
}

// TestSelfObserverPointsAtTheRunningVersions (#632): the operator's Pacto
// points at the operator contract of its own version and the dashboard's at
// the dashboard image's tag; a component that is off, a dev build or an empty
// --self-contracts leaves the Pacto out.
func TestSelfObserverPointsAtTheRunningVersions(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto")
	prevV, prevD := version, dashboardImage
	t.Cleanup(func() { version, dashboardImage = prevV, prevD })
	version, dashboardImage = "7.1.0", "localhost:5000/pacto/dashboard:4.7.0@sha256:"+strings.Repeat("a", 64)
	contracts := func(o *options) []string {
		cs := selfObserver(nil, o, "pacto-system").Components
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.Service+"="+c.Deployment+"="+c.Contract)
		}
		return out
	}
	got := contracts(&options{selfContracts: "ghcr.io/trianalab/pacto/", enableDashboard: true})
	want := []string{"pacto-operator=pacto=ghcr.io/trianalab/pacto/operator-contract:7.1.0",
		"pacto-dashboard=pacto-dashboard=ghcr.io/trianalab/pacto/dashboard-contract:4.7.0", "pacto-evidence=pacto-evidence="}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	version = "dev"
	if got := contracts(&options{enableDashboard: true, enableEvidence: true}); !slices.Equal(got,
		[]string{"pacto-operator=pacto=", "pacto-dashboard=pacto-dashboard=", "pacto-evidence=pacto-evidence="}) {
		t.Fatalf("off: %v", got)
	}
}

// TestDashboardBadgesFromSettings: the badges the applied settings
// declaration sets win over --dashboard-badges; without one the flag stays.
func TestDashboardBadgesFromSettings(t *testing.T) {
	t.Setenv("OPERATOR_DEPLOYMENT_NAME", "pacto-operator")
	o := &options{dashboardBadges: []string{"team:flag"}}
	none := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).Build()
	if got := dashboardBadges(none, o, "pacto"); !slices.Equal(got, []string{"team:flag"}) {
		t.Fatalf("no settings: %v", got)
	}
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(&corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "pacto-operator-settings", Namespace: "pacto"},
		Data:       map[string]string{"values.yaml": "dashboard:\n  badges: [service:reports]\n"}}).Build()
	if got := dashboardBadges(c, o, "pacto"); !slices.Equal(got, []string{"service:reports"}) {
		t.Fatalf("settings: %v", got)
	}
}
