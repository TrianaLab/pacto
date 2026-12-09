/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/openapi"
	"k8s.io/client-go/openapi/openapitest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// helmSchema is the OpenAPI v3 document of helm.toolkit.fluxcd.io/v2 whose HelmRelease spec has the
// properties spec lists.
func helmSchema(spec string) []byte {
	return []byte(`{"components":{"schemas":{
	  "io.fluxcd.toolkit.helm.v2.HelmReleaseList":{"x-kubernetes-group-version-kind":[{"kind":"HelmReleaseList"}]},
	  "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta":{"properties":{"name":{}}},
	  "io.fluxcd.toolkit.helm.v2.HelmRelease":{"x-kubernetes-group-version-kind":[{"kind":"HelmRelease"}],
	    "properties":{"spec":{"properties":{` + spec + `}}}}}}}`)
}

func served(gv openapi.GroupVersion) *openapitest.FakeClient {
	return &openapitest.FakeClient{PathsMap: map[string]openapi.GroupVersion{helmReleasePath: gv}}
}

func helmController(image string) client.Object {
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "flux-system", Name: "helm-controller"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "manager", Image: image}}}}}}
}

func fluxReader(objs ...client.Object) client.Reader {
	scheme := runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

// A HelmRelease CRD whose schema lacks spec.commonMetadata, as on a Flux older than the minimum, is a
// reason naming the Flux it runs; one with it, or no HelmRelease served, is none; a schema Pacto cannot
// read is a reason too, never a field assumed present.
func TestHelmCommonMetadata(t *testing.T) {
	old := fluxReader(helmController("ghcr.io/fluxcd/helm-controller:v1.0.1@sha256:abc"))
	cases := []struct {
		name string
		oc   openapi.Client
		r    client.Reader
		want string
	}{
		{"commonMetadata served", served(openapitest.FakeGroupVersion{GVSpec: helmSchema(`"chartRef":{},"commonMetadata":{}`)}), old, ""},
		{"no HelmRelease served", openapitest.NewFakeClient(), old, ""},
		{"a schema that lacks commonMetadata", served(openapitest.FakeGroupVersion{GVSpec: helmSchema(`"chartRef":{}`)}), old,
			"the cluster's Flux (helm-controller v1.0.1) serves a HelmRelease without spec.commonMetadata"},
		{"lacking it, its controller unread", served(openapitest.FakeGroupVersion{GVSpec: helmSchema(`"chartRef":{}`)}), fluxReader(),
			"the cluster's Flux (an unknown version: flux-system/helm-controller could not be read)"},
		{"no HelmRelease schema in the document", served(openapitest.FakeGroupVersion{GVSpec: []byte(`{"components":{"schemas":{}}}`)}),
			old, "without spec.commonMetadata"},
		{"paths unread", &openapitest.FakeClient{ForcedErr: errors.New("discovery down")}, old,
			"could not read whether the cluster's HelmRelease serves spec.commonMetadata (discovery down)"},
		{"schema unread", served(openapitest.FakeGroupVersion{ForcedErr: errors.New("gone")}), old, "(gone)"},
		{"schema unreadable", served(openapitest.FakeGroupVersion{GVSpec: []byte("{")}), old, "could not read"},
	}
	for _, tc := range cases {
		got := HelmCommonMetadata(tc.oc, tc.r)(context.Background())
		if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// An unlabelled workload a chart Stage applies on a Flux whose HelmRelease cannot label it reads Unknown,
// naming why; with commonMetadata served the one Stage still places it, and a labelled one needs neither.
func TestChartStageEnvironmentNeedsHelmCommonMetadata(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = dv1.AddToScheme(scheme)
	st := stageOf("pr-482", "payments", "payments", "pr-482")
	st.Spec.ApplyRef = delivery.ApplyRef{Kind: delivery.ApplierHelmRelease, Name: "payments-pr-482"}
	stages := fake.NewClientBuilder().WithScheme(scheme).WithObjects(st).Build()
	p := &pactov1.Pacto{ObjectMeta: metav1.ObjectMeta{Namespace: "pr-482", Name: "payments"}}
	lacking := func(context.Context) string {
		return "the cluster's Flux (helm-controller v1.0.1) serves a HelmRelease without"
	}
	r := &PactoReconciler{APIReader: stages, HelmCommonMetadata: lacking}
	if env, why := r.environment(context.Background(), p, "payments"); env != "" ||
		why != "the environment of Pacto payments is unknown: the cluster's Flux (helm-controller v1.0.1) serves a HelmRelease without" {
		t.Fatalf("environment %q (%q)", env, why)
	}
	r.HelmCommonMetadata = func(context.Context) string { return "" }
	if env, why := r.environment(context.Background(), p, "payments"); env != "pr-482" || why != "" {
		t.Fatalf("served: environment %q (%q)", env, why)
	}
	r.HelmCommonMetadata = lacking
	labelled := p.DeepCopy()
	labelled.Labels = map[string]string{"delivery.pacto.trianalab.io/environment": "pr-482"}
	if env, why := r.environment(context.Background(), labelled, "payments"); env != "pr-482" || why != "" {
		t.Fatalf("labelled: environment %q (%q)", env, why)
	}
}

// MinimumFlux is the Flux the chart vendors and every kind scenario installs (files/flux/VERSION): the one
// release that is tested.
func TestMinimumFluxIsTheVendoredOne(t *testing.T) {
	raw, err := os.ReadFile("../../charts/pacto-operator/files/flux/VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "version: "+MinimumFlux+"\n") {
		t.Fatalf("MinimumFlux %s is not the vendored Flux:\n%s", MinimumFlux, raw)
	}
}
