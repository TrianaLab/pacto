package detection

import (
	"context"
	"reflect"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
)

// envXRD is an XRD annotated as producing a cluster whose target parameter
// maps to ProviderConfigs of apiVersion/kind; annotated false leaves the
// annotation out.
func envXRD(apiVersion, kind string, annotated bool) map[string]any {
	md := map[string]any{"name": "xenvironments.platform.example.org"}
	if annotated {
		md["annotations"] = map[string]any{envoffering.AnnotationProduces: envoffering.ProducesCluster}
	}
	target := map[string]any{"type": "string", "enum": []any{"prod-eu", "dev-eu"},
		envoffering.KeywordProviderConfig: map[string]any{"apiVersion": apiVersion, "kind": kind}}
	return map[string]any{"metadata": md, "spec": map[string]any{"group": "platform.example.org",
		"names": map[string]any{"kind": "XEnvironment", "plural": "xenvironments"},
		"versions": []any{map[string]any{"name": "v1", "served": true, "referenceable": true, "schema": map[string]any{"openAPIV3Schema": map[string]any{
			"type": "object", "properties": map[string]any{"spec": map[string]any{"type": "object", "properties": map[string]any{"target": target}}}}}}}}}
}

// providerConfig is a ProviderConfig named name with credential source.
func providerConfig(name, source string) map[string]any {
	return map[string]any{"metadata": map[string]any{"name": name}, "spec": map[string]any{"credentials": map[string]any{
		"source": source, "secretRef": map[string]any{"namespace": "crossplane-system", "name": name + "-creds", "key": "creds"}}}}
}

var awsPC = schema.GroupVersionKind{Group: "aws.upbound.io", Version: "v1beta1", Kind: "ProviderConfig"}

// pcDetector is a detector over f whose REST mapper serves awsPC, with an
// installation and ProviderConfig reads of resources; secrets counts every
// Secret read it makes.
func pcDetector(f *cluster, resources []schema.GroupResource, secrets *int) (*Detector, client.WithWatch) {
	mapper := meta.NewDefaultRESTMapper(nil)
	mapper.Add(awsPC, meta.RESTScopeRoot)
	funcs := f.funcs()
	list := funcs.List
	funcs.List = func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
		if u, ok := l.(*unstructured.UnstructuredList); ok && u.GroupVersionKind().Kind == "SecretList" {
			*secrets++
		}
		if _, ok := l.(*corev1.SecretList); ok {
			*secrets++
		}
		return list(ctx, c, l, opts...)
	}
	funcs.Get = func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if _, ok := o.(*corev1.Secret); ok {
			*secrets++
		}
		return c.Get(ctx, key, o, opts...)
	}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithRESTMapper(mapper).WithObjects(operatorDeployment()).
		WithIndex(&corev1.Pod{}, "status.phase", func(o client.Object) []string { return []string{string(o.(*corev1.Pod).Status.Phase)} }).
		WithInterceptorFuncs(funcs).Build()
	d := newDetector(c, servedAll)
	d.Installation = &detect.Installation{Profile: []string{"idp"}}
	d.LastPush = func() *detect.PushResult { return nil }
	d.Readers.ProviderConfigResources, d.Readers.AllowStaticCredentials = resources, []string{"dev-eu"}
	return d, c
}

// pcResult is the installation block the detector wrote over f.
func pcResult(t *testing.T, f *cluster, resources []schema.GroupResource) (*detect.Installation, int) {
	t.Helper()
	secrets := 0
	d, c := pcDetector(f, resources, &secrets)
	if err := d.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, res := readResult(t, c)
	return res.Installation, secrets
}

var awsResources = []schema.GroupResource{{Group: "aws.upbound.io", Resource: "providerconfigs"}}

// TestDetectionReadsProviderConfigSourceOnly: each ProviderConfig is read
// for its name and credential source only; the Secret it references is
// never read.
func TestDetectionReadsProviderConfigSourceOnly(t *testing.T) {
	f := &cluster{objects: map[string][]map[string]any{
		"CompositeResourceDefinitionList": {envXRD("aws.upbound.io/v1beta1", "ProviderConfig", true)},
		"ProviderConfigList":              {providerConfig("prod-eu", "Secret"), providerConfig("dev-eu", "Secret"), providerConfig("irsa", "IRSA")},
	}}
	inst, secrets := pcResult(t, f, awsResources)
	want := []envoffering.ProviderConfigRow{
		{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "prod-eu", Source: "Secret", Federation: envoffering.Static},
		{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "dev-eu", Source: "Secret", Federation: envoffering.Static, StaticAllowed: true},
		{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "irsa", Source: "IRSA", Federation: envoffering.Federated},
	}
	if !reflect.DeepEqual(inst.ProviderConfigs, want) || !slices.Equal(inst.ProviderConfigKinds, []string{"aws.upbound.io/v1beta1/ProviderConfig"}) {
		t.Errorf("rows %+v kinds %v", inst.ProviderConfigs, inst.ProviderConfigKinds)
	}
	if secrets != 0 {
		t.Errorf("%d Secret reads", secrets)
	}
}

// TestDetectionProviderConfigKindsFromAnnotatedXRDs: only an XRD annotated
// as producing a cluster and serving a referenceable version names kinds; a kind no API serves reads in full
// with none when its group is configured, and nothing is read without a
// configured resource.
func TestDetectionProviderConfigKindsFromAnnotatedXRDs(t *testing.T) {
	pcs := []map[string]any{providerConfig("prod-eu", "IRSA")}
	unannotated := &cluster{objects: map[string][]map[string]any{
		"CompositeResourceDefinitionList": {envXRD("aws.upbound.io/v1beta1", "ProviderConfig", false),
			{"metadata": map[string]any{"annotations": map[string]any{envoffering.AnnotationProduces: envoffering.ProducesCluster}}, "spec": map[string]any{}}},
		"ProviderConfigList": pcs,
	}}
	if inst, _ := pcResult(t, unannotated, awsResources); inst.ProviderConfigs != nil || inst.ProviderConfigKinds != nil {
		t.Errorf("unannotated: %+v", inst)
	}
	missing := &cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": {envXRD("fixture.example.org/v1", "ProviderConfig", true)}}}
	if inst, _ := pcResult(t, missing, []schema.GroupResource{{Group: "fixture.example.org", Resource: "providerconfigs"}}); inst.ProviderConfigs != nil ||
		!slices.Equal(inst.ProviderConfigKinds, []string{"fixture.example.org/v1/ProviderConfig"}) {
		t.Errorf("unserved kind: %+v", inst)
	}
	if inst, _ := pcResult(t, missing, awsResources); inst.ProviderConfigKinds != nil {
		t.Errorf("unserved kind of a group not configured: %+v", inst)
	}
	if inst, _ := pcResult(t, &cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": {envXRD("aws.upbound.io/v1beta1", "ProviderConfig", true)}, "ProviderConfigList": pcs}}, nil); inst.ProviderConfigKinds != nil || inst.ProviderConfigs != nil {
		t.Errorf("no configured resource: %+v", inst)
	}
}

// TestDetectionForbiddenListIsPartial: a kind whose resource is not
// configured, whose list is forbidden or fails, one past the row bound, an
// unparsable apiVersion and an XRD list that is forbidden are never listed
// in full, so their targets read unknown.
func TestDetectionForbiddenListIsPartial(t *testing.T) {
	xrds := []map[string]any{envXRD("aws.upbound.io/v1beta1", "ProviderConfig", true)}
	pcs := []map[string]any{providerConfig("prod-eu", "IRSA")}
	many := make([]map[string]any, envoffering.MaxProviderConfigs+1)
	for i := range many {
		many[i] = providerConfig("pc", "IRSA")
	}
	for name, tc := range map[string]struct {
		f         *cluster
		resources []schema.GroupResource
	}{
		"resource not configured": {&cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": xrds, "ProviderConfigList": pcs}},
			[]schema.GroupResource{{Group: "aws.upbound.io", Resource: "other"}}},
		"list forbidden": {&cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": xrds}, forbidden: []string{"ProviderConfigList"}}, awsResources},
		"list fails":     {&cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": xrds}, failing: []string{"ProviderConfigList"}}, awsResources},
		"past the bound": {&cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": xrds, "ProviderConfigList": many}}, awsResources},
		"bad apiVersion": {&cluster{objects: map[string][]map[string]any{"CompositeResourceDefinitionList": {envXRD("a/b/c", "ProviderConfig", true)}}}, awsResources},
		"xrds forbidden": {&cluster{forbidden: []string{"CompositeResourceDefinitionList"}}, awsResources},
	} {
		t.Run(name, func(t *testing.T) {
			inst, _ := pcResult(t, tc.f, tc.resources)
			if inst.ProviderConfigKinds != nil || len(inst.ProviderConfigs) > envoffering.MaxProviderConfigs {
				t.Errorf("kinds %v, %d rows", inst.ProviderConfigKinds, len(inst.ProviderConfigs))
			}
		})
	}
}
