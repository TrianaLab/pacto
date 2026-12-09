package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

var installDoc = producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: awsPackage,
	Install: []producer.Install{{Member: "hub", Identity: "key-hub"}, {Member: "eu-prod", Identity: "key-eu"}},
	Identity: []producer.Identity{{Member: "eu-prod", Cloud: "aws", Source: "IRSA", Principal: "arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod"},
		{Member: "hub", Cloud: "aws", Source: producer.SourceSecret, SecretRef: "secrets-store/platform/aws-hub"}}}}

// producerInstall reads ref's install detail through svc's kernel.
func producerInstall(ctx context.Context, svc *Service, ref, cluster string) (block.InstallDetail, error) {
	return svc.BlockKernel().Install(ctx, block.ParseRef(ref), cluster, time.Now())
}

func TestBlockGetInstallDetailPerCluster(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	files := map[string][]byte{producer.File: producerYAML(installDoc)}
	digest, err := e.reg.Write(ctx, repo, publish.FilesArtifact(producer.MediaType, files, func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	in, err := producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@"+digest, "eu-prod")
	if err != nil || len(in.Clusters) != 1 || in.Clusters[0].Member != "eu-prod" || !strings.Contains(in.Clusters[0].Manifests, "skipDependencyResolution: true") ||
		in.Clusters[0].Identity == nil || in.Clusters[0].Identity.Source != "IRSA" {
		t.Fatalf("detail %+v, %v", in, err)
	}
	// Until the members' inventory is read, a member is unread, never installed.
	if in.Clusters[0].State != block.InstallUnread || in.Clusters[0].Code != "" || in.Completeness != string(fleet.CompletenessPartial) {
		t.Fatalf("an unread inventory read as %+v", in)
	}
	for name, ref := range map[string]string{"not a producer": "oci://" + e.host + "/acme/offerings/pg:1.0.0@" + digest, "unpinned": "oci://" + repo + ":1.14.0"} {
		if _, err := producerInstall(ctx, e.svc, ref, ""); !isCodeErr(err, refusal.ArgumentInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@sha256:"+strings.Repeat("0", 64), ""); err == nil {
		t.Fatal("a missing producer read")
	}
}

// TestBlockGetInstallReadsTheCallersCluster: the cluster the caller's
// kubeconfig reads, named by its UID, holds the package by digest, so it
// reads installed; another member stays unread, and no cluster leaves all
// unread.
func TestBlockGetInstallReadsTheCallersCluster(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/provider-aws"
	digest, err := e.reg.Write(ctx, repo, publish.FilesArtifact(producer.MediaType, map[string][]byte{producer.File: producerYAML(installDoc)}, func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	// The caller's cluster, the hub, holds the package by digest: installed.
	_, digest0, _ := strings.Cut(awsPackage, "@")
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": "hub"}}}
	prov := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "pkg.crossplane.io/v1", "kind": "Provider", "metadata": map[string]any{"name": "provider-aws"},
		"spec": map[string]any{"package": awsPackage}, "status": map[string]any{"resolvedPackage": "xpkg.upbound.io/upbound/provider-aws@" + digest0,
			"conditions": []any{map[string]any{"type": "Healthy", "status": "True"}}}}}
	lists := map[schema.GroupVersionResource]string{{Group: "pkg.crossplane.io", Version: "v1", Resource: "providers"}: "ProviderList",
		{Group: "pkg.crossplane.io", Version: "v1", Resource: "functions"}: "FunctionList", {Group: "pkg.crossplane.io", Version: "v1", Resource: "configurations"}: "ConfigurationList"}
	installer := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "pacto-producer-installer",
		"namespace": "pacto-system", "labels": map[string]any{"app.kubernetes.io/managed-by": "pacto", "app.kubernetes.io/component": "producer-installer"}}}}
	lists[schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}] = "DeploymentList"
	hostedLists(lists)
	objs := []runtime.Object{ns, prov}
	e.svc.sys.newDynamic = func() (dynamic.Interface, error) {
		return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, objs...), nil
	}
	in, err := producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@"+digest, "")
	if err != nil || len(in.Clusters) != 2 || in.Clusters[0].State != block.InstallInstalled || in.Clusters[1].State != block.InstallUnread || in.Level != block.LevelGovern {
		t.Fatalf("the hub's own inventory read as %+v, %v", in, err)
	}
	// While Pacto's producer installer runs there, the detail is at platform.
	objs = append(objs, installer)
	if in, err = producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@"+digest, "hub"); err != nil || in.Level != block.LevelPlatform || in.Clusters[0].State != block.InstallInstalled {
		t.Fatalf("with the installer running read as %+v, %v", in, err)
	}
	e.svc.sys.newDynamic = func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }
	if in, _ = producerInstall(ctx, e.svc, "oci://"+repo+":1.14.0@"+digest, "hub"); in.Clusters[0].State != block.InstallUnread {
		t.Fatalf("no cluster read as %+v", in)
	}
}

// hostedLists registers the Crossplane kinds a hosted producer installs.
func hostedLists(lists map[schema.GroupVersionResource]string) {
	lists[schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}] = "CompositeResourceDefinitionList"
	lists[schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositions"}] = "CompositionList"
}

// TestBlockGetInstallHostedByContent: the caller's cluster holds a hosted
// producer only when its Composition holds the content of the artifact the
// ref pins, read from the registry; a Composition of the same name,
// labelled and annotated as that artifact's but with other content, reads
// missing, never installed by name.
func TestBlockGetInstallHostedByContent(t *testing.T) {
	t.Parallel()
	e, ctx, _ := producerPublishEnv(t)
	repo := e.host + "/acme/platform/producers/team-queue"
	files := map[string][]byte{
		producer.File:      []byte("kind: Producer\nname: team-queue\nversion: 0.1.0\nspec:\n  type: hosted\n  hosted:\n    base: composition\n    files: [composition.yaml]\n  install: [{member: hub}]\n"),
		"composition.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\nspec: {mode: Pipeline}\n"),
	}
	digest, err := e.reg.Write(ctx, repo, publish.FilesArtifact(producer.MediaType, files, func(string) string { return producer.MediaType }))
	if err != nil {
		t.Fatal(err)
	}
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "kube-system", "uid": "hub"}}}
	lists := map[schema.GroupVersionResource]string{{Group: "pkg.crossplane.io", Version: "v1", Resource: "providers"}: "ProviderList",
		{Group: "pkg.crossplane.io", Version: "v1", Resource: "functions"}: "FunctionList", {Group: "pkg.crossplane.io", Version: "v1", Resource: "configurations"}: "ConfigurationList",
		{Group: "apps", Version: "v1", Resource: "deployments"}: "DeploymentList"}
	hostedLists(lists)
	for mode, want := range map[string]string{"Pipeline": block.InstallInstalled, "Resources": block.InstallMissing} {
		comp := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition",
			"metadata": map[string]any{"name": "queue", "labels": map[string]any{"app.kubernetes.io/managed-by": "pacto"}, "annotations": map[string]any{producer.AnnotationSource: repo + "@" + digest}},
			"spec":     map[string]any{"mode": mode}}}
		e.svc.sys.newDynamic = func() (dynamic.Interface, error) {
			return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), lists, ns, comp), nil
		}
		in, err := producerInstall(ctx, e.svc, "oci://"+repo+":0.1.0@"+digest, "hub")
		if err != nil || len(in.Clusters) != 1 || in.Clusters[0].State != want {
			t.Fatalf("mode %s read as %+v, %v", mode, in, err)
		}
	}
}
