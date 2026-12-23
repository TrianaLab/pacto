/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// packagesClient lists items per package kind, refuses kinds in noMatch as
// unserved and fails with err when set.
func packagesClient(items map[string][]map[string]any, noMatch string, err error) client.Client {
	return interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
		List: func(_ context.Context, _ client.WithWatch, list client.ObjectList, _ ...client.ListOption) error {
			l := list.(*unstructured.UnstructuredList)
			kind := strings.TrimSuffix(l.GetKind(), "List")
			switch {
			case err != nil:
				return err
			case kind == noMatch:
				return &meta.NoKindMatchError{}
			}
			for _, o := range items[kind] {
				l.Items = append(l.Items, unstructured.Unstructured{Object: o})
			}
			return nil
		}})
}

func pkgObject(name, pkg, resolved, healthy string) map[string]any {
	o := map[string]any{"metadata": map[string]any{"name": name}, "spec": map[string]any{"package": pkg}}
	if resolved != "" || healthy != "" {
		o["status"] = map[string]any{"resolvedPackage": resolved,
			"conditions": []any{map[string]any{"type": "Installed", "status": "True"}, map[string]any{"type": "Healthy", "status": healthy}}}
	}
	return o
}

// TestInstalledProducersListsEveryPackage: the inventory lists every
// provider, function and configuration, whoever installed it, with the
// digest it resolved to and its health; an unserved kind holds none.
func TestInstalledProducersListsEveryPackage(t *testing.T) {
	c := packagesClient(map[string][]map[string]any{
		"Provider": {pkgObject("provider-aws", "xpkg.io/aws:v1", "xpkg.io/aws@sha256:aa", "True")},
		"Function": {pkgObject("function-pt", "xpkg.io/pt@sha256:bb", "", "False"), pkgObject("function-x", "xpkg.io/x:v1", "", "")},
	}, "Configuration", nil)
	got, err := InstalledProducers(context.Background(), c, nil)
	want := []block.InstalledProducer{{Name: "provider-aws", Package: "xpkg.io/aws:v1", Digest: "sha256:aa", Health: "healthy"},
		{Name: "function-pt", Package: "xpkg.io/pt@sha256:bb", Digest: "sha256:bb", Health: "unhealthy"},
		{Name: "function-x", Package: "xpkg.io/x:v1", Health: "unknown"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("inventory %+v %v", got, err)
	}
	if _, err := InstalledProducers(context.Background(), packagesClient(nil, "", errors.New("down")), nil); err == nil {
		t.Fatal("an unreadable inventory was no error")
	}
}

// TestOwnPlaceReadsTheProducerInventory: a cluster's place carries its own
// inventory, read on every plan; an unreadable one is no inventory, so
// every producer's presence reads Unknown.
func TestOwnPlaceReadsTheProducerInventory(t *testing.T) {
	c := packagesClient(map[string][]map[string]any{"Provider": {pkgObject("provider-aws", "xpkg.io/aws@sha256:aa", "", "")}}, "", nil)
	p := OwnPlace("h", false, c, nil)(context.Background())
	if p.Cluster != "h" || p.Hub != "h" || len(p.Producers["h"]) != 1 || p.Producers["h"][0].Name != "provider-aws" {
		t.Fatalf("place %+v", p)
	}
	if p := OwnPlace("m", true, packagesClient(nil, "", errors.New("down")), nil)(context.Background()); p.Producers != nil || p.Hub != "" || p.Package != nil {
		t.Fatalf("place %+v", p)
	}
	// With producer artifacts readable, the place reads the package digest a
	// producer artifact declares, which the offering gate matches.
	files := func(_ context.Context, repo, digest string) (map[string][]byte, error) {
		if repo != "reg.io/producers/provider-aws" || digest != "sha256:p" {
			return nil, errors.New("no such artifact")
		}
		return map[string][]byte{producer.File: []byte("kind: Producer\nname: provider-aws\nversion: 1.0.0\nspec: {type: provider, package: \"xpkg.io/aws@sha256:aa\", install: [{member: h}]}\n")}, nil
	}
	p = OwnPlace("h", false, c, files)(context.Background())
	if d, err := p.Package("oci://reg.io/producers/provider-aws:1.0.0@sha256:p"); err != nil || d != "sha256:aa" {
		t.Fatalf("package: %q %v", d, err)
	}
	if _, err := p.Package("oci://reg.io/producers/other@sha256:x"); err == nil {
		t.Fatal("an unreadable producer artifact read a package")
	}
}

// hostedArtifact is the hosted producer team-queue: its declaration, one
// XRD and one Composition.
func hostedArtifact() map[string][]byte {
	return map[string][]byte{
		producer.File: []byte("kind: Producer\nname: team-queue\nversion: 0.1.0\nspec:\n  type: hosted\n  hosted:\n    base: composition\n    files: [xrd.yaml, composition.yaml]\n  install: [{member: hub}]\n"),
		"xrd.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: CompositeResourceDefinition\nmetadata: {name: xqueues.e2e.pacto.run}\n" +
			"spec: {group: e2e.pacto.run, names: {kind: XQueue, plural: xqueues}, versions: [{name: v1, served: true, referenceable: true}]}\n"),
		"composition.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nmetadata: {name: queue}\n" +
			"spec: {compositeTypeRef: {apiVersion: e2e.pacto.run/v1, kind: XQueue}, mode: Pipeline, pipeline: [{step: pt, functionRef: {name: function-patch-and-transform}}]}\n"),
	}
}

// hostedObjects is the cluster objects of team-queue as the API server holds
// them (defaults added), each labelled and annotated as Pacto's with src;
// a step other than pt sets the Composition's content apart.
func hostedObjects(src, step string) map[string][]map[string]any {
	md := func(name string) map[string]any {
		return map[string]any{"name": name, "labels": map[string]any{"app.kubernetes.io/managed-by": "pacto", "pacto.trianalab.io/block": "team-queue"},
			"annotations": map[string]any{producer.AnnotationSource: src}}
	}
	return map[string][]map[string]any{
		"CompositeResourceDefinition": {{"metadata": md("xqueues.e2e.pacto.run"), "spec": map[string]any{"group": "e2e.pacto.run", "scope": "Namespaced",
			"names":    map[string]any{"kind": "XQueue", "plural": "xqueues", "singular": "xqueue"},
			"versions": []any{map[string]any{"name": "v1", "served": true, "referenceable": true}}}}},
		"Composition": {{"metadata": md("queue"), "spec": map[string]any{"compositeTypeRef": map[string]any{"apiVersion": "e2e.pacto.run/v1", "kind": "XQueue"},
			"mode": "Pipeline", "writeConnectionSecretsToNamespace": "crossplane-system",
			"pipeline": []any{map[string]any{"step": step, "functionRef": map[string]any{"name": "function-patch-and-transform"}}}}}},
	}
}

// TestInstalledProducersHostedByContentDigest: a hosted producer is
// installed when its XRD and Composition hold the content the artifact the
// Composition names carries, server defaults aside; a Composition labelled
// and annotated as Pacto's whose content differs is no install, so the
// offering stays ProducerNotInstalled (TestProvisionProducerNotInstalledFails
// holds a listed producer to the artifact the offering pins); a producer artifact that cannot be
// read leaves the inventory unread.
func TestInstalledProducersHostedByContentDigest(t *testing.T) {
	const src = "reg.example/platform/producers/team-queue@sha256:aa"
	art := hostedArtifact()
	var read []string
	files := func(_ context.Context, repo, digest string) (map[string][]byte, error) {
		read = append(read, repo+"@"+digest)
		return art, nil
	}
	got, err := InstalledProducers(context.Background(), packagesClient(hostedObjects(src, "pt"), "", nil), files)
	if err != nil || len(got) != 1 || got[0] != (block.InstalledProducer{Name: "team-queue", Health: "unknown", Source: src}) || len(read) != 1 || read[0] != src {
		t.Fatalf("installed: %+v %v (read %v)", got, err, read)
	}
	got, err = InstalledProducers(context.Background(), packagesClient(hostedObjects(src, "spoofed"), "", nil), files)
	if err != nil || len(got) != 0 {
		t.Fatalf("a spoofed Composition read installed: %+v %v", got, err)
	}
	down := func(context.Context, string, string) (map[string][]byte, error) {
		return nil, errors.New("registry down")
	}
	if _, err := InstalledProducers(context.Background(), packagesClient(hostedObjects(src, "pt"), "", nil), down); err == nil {
		t.Fatal("an unreadable producer artifact read as an inventory")
	}
	// Crossplane not served holds no hosted producer; a list that fails
	// leaves the inventory unread.
	if got, err := InstalledProducers(context.Background(), packagesClient(hostedObjects(src, "pt"), "CompositeResourceDefinition", nil), down); err != nil || len(got) != 0 {
		t.Fatalf("no Crossplane read as %+v %v", got, err)
	}
	if _, err := InstalledProducers(context.Background(), packagesClient(nil, "", errors.New("down")), files); err == nil {
		t.Fatal("a failed XRD list read as an inventory")
	}
}

func TestWithIngestRulesReadsTheVerifiedPolicy(t *testing.T) {
	own := OwnPlace("h", false, nil, nil)
	rules := []core.PlacementRule{{Name: "r", Environments: []string{"dev"}, Namespace: "dev"}}
	p := WithIngestRules(own, func(context.Context) (*core.PlacementPolicy, string) { return &core.PlacementPolicy{Rules: rules}, "" })(context.Background())
	if p.Cluster != "h" || len(p.Ingest.Rules) != 1 {
		t.Fatalf("place %+v", p)
	}
	if p := WithIngestRules(own, func(context.Context) (*core.PlacementPolicy, string) { return nil, "unread" })(context.Background()); p.Ingest.Rules != nil {
		t.Fatalf("an unread policy: %+v", p)
	}
}
