/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"context"
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func stageOf(ns, name, service, env string) *dv1.Stage {
	s := &dv1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
	s.Spec.Service.Name, s.Spec.Environment = service, env
	return s
}

// The observer reads the provisioning reports only while the Evidence Server runs.
func TestProvisionedSourceNeedsTheEvidenceServer(t *testing.T) {
	p := &pactov1.Pacto{ObjectMeta: metav1.ObjectMeta{Namespace: "pr-482", Name: "payments",
		Labels: map[string]string{fleet.TargetEnvironmentLabel: "pr-482"}}}
	for name, url := range map[string]func() string{"nil": nil, "off": func() string { return "" }} {
		env, read := (&PactoReconciler{EvidenceURL: url}).provisionedSource(context.Background(), p, "payments")
		if env != "" || read != nil {
			t.Errorf("%s: environment %q, reader set %v", name, env, read != nil)
		}
	}
	r := &PactoReconciler{EvidenceURL: func() string { return "http://127.0.0.1:1" }}
	env, read := r.provisionedSource(context.Background(), p, "payments")
	if env != "pr-482" || read == nil {
		t.Fatalf("environment %q, reader set %v", env, read != nil)
	}
	if _, why := read(context.Background()); why == "" {
		t.Error("an unreachable Evidence Server must say why its reports are unread")
	}
}

// The environment is the Pacto's label, else the one environment the Stages of its service in its namespace
// deliver to, else the default.
func TestPactoEnvironment(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = dv1.AddToScheme(scheme)
	p := &pactov1.Pacto{ObjectMeta: metav1.ObjectMeta{Namespace: "pr-482", Name: "payments"}}
	cases := []struct {
		name   string
		stages []client.Object
		want   string
	}{
		{"one Stage", []client.Object{stageOf("pr-482", "payments", "payments", "pr-482"),
			stageOf("pr-482", "other", "ledger", "qa"), stageOf("prod", "payments", "payments", "production")}, "pr-482"},
		{"two Stages agree", []client.Object{stageOf("pr-482", "a", "payments", "pr-482"),
			stageOf("pr-482", "b", "payments", "pr-482")}, "pr-482"},
		{"two Stages disagree", []client.Object{stageOf("pr-482", "a", "payments", "pr-482"),
			stageOf("pr-482", "b", "payments", "qa")}, ""},
		{"no Stage", nil, ""},
	}
	for _, tc := range cases {
		r := &PactoReconciler{APIReader: fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.stages...).Build()}
		if got := r.environment(context.Background(), p, "payments"); got != tc.want {
			t.Errorf("%s: environment %q, want %q", tc.name, got, tc.want)
		}
	}
	refuse := func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("forbidden")
	}
	failing := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stageOf("pr-482", "payments", "payments", "pr-482")).
		WithInterceptorFuncs(interceptor.Funcs{List: refuse}).Build()
	if got := (&PactoReconciler{APIReader: failing}).environment(context.Background(), p, "payments"); got != "" {
		t.Errorf("Stages it cannot list place it in %q", got)
	}
}
