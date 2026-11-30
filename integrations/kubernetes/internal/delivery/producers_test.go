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

	"github.com/trianalab/pacto/v4/pkg/block"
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
	got, err := InstalledProducers(context.Background(), c)
	want := []block.InstalledProducer{{Name: "provider-aws", Package: "xpkg.io/aws:v1", Digest: "sha256:aa", Health: "healthy"},
		{Name: "function-pt", Package: "xpkg.io/pt@sha256:bb", Digest: "sha256:bb", Health: "unhealthy"},
		{Name: "function-x", Package: "xpkg.io/x:v1", Health: "unknown"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("inventory %+v %v", got, err)
	}
	if _, err := InstalledProducers(context.Background(), packagesClient(nil, "", errors.New("down"))); err == nil {
		t.Fatal("an unreadable inventory was no error")
	}
}

// TestOwnPlaceReadsTheProducerInventory: a cluster's place carries its own
// inventory, read on every plan; an unreadable one is no inventory, so
// every producer's presence reads Unknown.
func TestOwnPlaceReadsTheProducerInventory(t *testing.T) {
	c := packagesClient(map[string][]map[string]any{"Provider": {pkgObject("provider-aws", "xpkg.io/aws@sha256:aa", "", "")}}, "", nil)
	p := OwnPlace("h", false, c)(context.Background())
	if p.Cluster != "h" || p.Hub != "h" || len(p.Producers["h"]) != 1 || p.Producers["h"][0].Name != "provider-aws" {
		t.Fatalf("place %+v", p)
	}
	if p := OwnPlace("m", true, packagesClient(nil, "", errors.New("down")))(context.Background()); p.Producers != nil || p.Hub != "" {
		t.Fatalf("place %+v", p)
	}
}
