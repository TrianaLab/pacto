/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/observer"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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

// The environment is the Pacto's label, which Pacto stamps on what it applies, else the one environment the
// Stages of its service in its namespace deliver to, else the default; Stages that deliver to several make it
// unknown, naming them.
func TestPactoEnvironment(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = dv1.AddToScheme(scheme)
	p := &pactov1.Pacto{ObjectMeta: metav1.ObjectMeta{Namespace: "pr-482", Name: "payments"}}
	labelled := p.DeepCopy()
	labelled.Labels = map[string]string{fleet.TargetEnvironmentLabel: "pr-482"}
	two := []client.Object{stageOf("pr-482", "a", "payments", "pr-482"), stageOf("pr-482", "b", "payments", "qa")}
	cases := []struct {
		name      string
		pacto     *pactov1.Pacto
		stages    []client.Object
		want, why string
	}{
		{"a labelled member workload", labelled, two, "pr-482", ""},
		{"one Stage", p, []client.Object{stageOf("pr-482", "payments", "payments", "pr-482"),
			stageOf("pr-482", "other", "ledger", "qa"), stageOf("prod", "payments", "payments", "production")}, "pr-482", ""},
		{"two Stages agree", p, []client.Object{stageOf("pr-482", "a", "payments", "pr-482"),
			stageOf("pr-482", "b", "payments", "pr-482")}, "pr-482", ""},
		{"two Stages disagree", p, two, "", "the environment of Pacto payments is unknown: Stages a (pr-482), b (qa) " +
			"of payments in pr-482 deliver to several environments; label it " + fleet.TargetEnvironmentLabel},
		{"no Stage", p, nil, "", ""},
	}
	for _, tc := range cases {
		r := &PactoReconciler{APIReader: fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.stages...).Build()}
		if got, why := r.environment(context.Background(), tc.pacto, "payments"); got != tc.want || why != tc.why {
			t.Errorf("%s: environment %q (%q), want %q (%q)", tc.name, got, why, tc.want, tc.why)
		}
	}
	refuse := func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("forbidden")
	}
	failing := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stageOf("pr-482", "payments", "payments", "pr-482")).
		WithInterceptorFuncs(interceptor.Funcs{List: refuse}).Build()
	if got, why := (&PactoReconciler{APIReader: failing}).environment(context.Background(), p, "payments"); got != "" || why != "" {
		t.Errorf("Stages it cannot list place it in %q (%q)", got, why)
	}
}

// With several Stages and no label no report counts: the reader says why, naming the Stages.
func TestProvisionedSourceUnknownEnvironment(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = dv1.AddToScheme(scheme)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stageOf("pr-482", "a", "payments", "pr-482"),
		stageOf("pr-482", "b", "payments", "qa")).Build()
	r := &PactoReconciler{APIReader: c, EvidenceURL: func() string { return "http://127.0.0.1:1" }}
	p := &pactov1.Pacto{ObjectMeta: metav1.ObjectMeta{Namespace: "pr-482", Name: "payments"}}
	env, read := r.provisionedSource(context.Background(), p, "payments")
	raws, why := read(context.Background())
	if env != "" || raws != nil || !strings.Contains(why, "Stages a (pr-482), b (qa)") {
		t.Fatalf("environment %q, reports %v, why %q", env, raws, why)
	}
}

// An earlier revision is read from the contract's own repository at the report's digest; an inline
// contract has none, and one the loader cannot read is nil, so its report covers nothing.
func TestEarlierRevisionReadsTheRepositoryAtTheDigest(t *testing.T) {
	c := &contract.Contract{Service: contract.Service{Name: "payments", Version: "0.8.0"}}
	var asked []string
	r := &PactoReconciler{Loader: &mockLoader{loadFn: func(_ context.Context, ref, _ string) (*loader.LoadResult, error) {
		asked = append(asked, ref)
		switch {
		case strings.HasSuffix(ref, "@sha256:aa"):
			return &loader.LoadResult{Contract: c}, nil
		case strings.HasSuffix(ref, "@sha256:bb"):
			return &loader.LoadResult{}, nil
		}
		return nil, errors.New("not found")
	}}}
	if r.earlierRevision(&effectiveContract{loaded: &loader.LoadResult{}}) != nil {
		t.Fatal("an inline contract reads earlier revisions")
	}
	read := r.earlierRevision(&effectiveContract{loaded: &loader.LoadResult{ResolvedRef: "reg.test/acme/payments:0.9.0"}})
	if b := read(context.Background(), "sha256:aa"); b == nil || b.Contract != c {
		t.Errorf("read %+v", b)
	}
	if read(context.Background(), "sha256:bb") != nil || read(context.Background(), "sha256:cc") != nil {
		t.Error("a bundle with no contract, or one not read, is a revision")
	}
	if asked[0] != "oci://reg.test/acme/payments@sha256:aa" {
		t.Errorf("asked %v", asked)
	}
}

// The observer compares the published request with an earlier revision's, as the provision plan does: the
// contract before spec.overrides, beside the effective one it judges.
func TestBuildCollectInputHandsThePublishedContract(t *testing.T) {
	published := &contract.Contract{Service: contract.Service{Name: "payments", Version: "0.9.0"}}
	overridden := &contract.Contract{Service: contract.Service{Name: "payments", Version: "0.9.0"}}
	in := (&PactoReconciler{}).buildCollectInput(&pactov1.Pacto{}, &effectiveContract{loaded: &loader.LoadResult{Contract: published},
		effective: loader.LoadResult{Contract: overridden}}, observer.Setting{}, observer.Setting{})
	if in.Contract != overridden || in.PublishedContract != published {
		t.Fatalf("contract %p, published %p", in.Contract, in.PublishedContract)
	}
}
