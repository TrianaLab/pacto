/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// producerKinds are the producer package kinds a cluster can hold.
var producerKinds = []string{"Provider", "Function", "Configuration"}

// maxInstalledProducers bounds the packages one inventory read lists per kind.
const maxInstalledProducers = 500

// InstalledProducers lists every producer package the cluster c reads
// holds, whoever installed it: each Provider, Function and Configuration of
// pkg.crossplane.io/v1 by name, with its package, the digest it resolved to
// and its health, and, with files, each hosted producer installedHosted
// finds. A kind the cluster does not serve holds none; any other failure is
// an error, never an empty inventory.
func InstalledProducers(ctx context.Context, c client.Reader, files HostedFiles) ([]block.InstalledProducer, error) {
	out := []block.InstalledProducer{}
	if files != nil {
		hosted, err := installedHosted(ctx, c, files)
		if err != nil {
			return nil, err
		}
		out = append(out, hosted...)
	}
	for _, kind := range producerKinds {
		l := &unstructured.UnstructuredList{}
		l.SetGroupVersionKind(schema.GroupVersionKind{Group: "pkg.crossplane.io", Version: "v1", Kind: kind + "List"})
		err := c.List(ctx, l, client.Limit(maxInstalledProducers))
		switch {
		case meta.IsNoMatchError(err):
			continue
		case err != nil:
			return nil, err
		}
		for _, u := range l.Items {
			out = append(out, installedProducer(u))
		}
	}
	return out, nil
}

// installedProducer is one package object as the inventory lists it.
func installedProducer(u unstructured.Unstructured) block.InstalledProducer {
	pkg, _, _ := unstructured.NestedString(u.Object, "spec", "package")
	resolved, _, _ := unstructured.NestedString(u.Object, "status", "resolvedPackage")
	_, digest, _ := strings.Cut(resolved, "@")
	if digest == "" {
		_, digest, _ = strings.Cut(pkg, "@")
	}
	health := "unknown"
	conds, _, _ := unstructured.NestedSlice(u.Object, "status", "conditions")
	for _, c := range conds {
		if m, _ := c.(map[string]any); m["type"] == "Healthy" {
			switch m["status"] {
			case "True":
				health = "healthy"
			case "False":
				health = "unhealthy"
			}
		}
	}
	return block.InstalledProducer{Name: u.GetName(), Package: pkg, Digest: digest, Health: health}
}

// HostedFiles reads the files of the producer artifact repo@digest.
type HostedFiles = block.HostedFiles

// installedHosted is every hosted producer the cluster holds with the
// content its artifact carries (block.HostedInstalled, the rule the CLI's
// install view applies too).
func installedHosted(ctx context.Context, c client.Reader, files HostedFiles) ([]block.InstalledProducer, error) {
	live, err := liveHosted(ctx, c)
	if err != nil || live == nil {
		return nil, err
	}
	return block.HostedInstalled(ctx, live, files)
}

// liveHosted is the cluster's XRDs and Compositions by kind and name; nil
// when Crossplane is not served.
func liveHosted(ctx context.Context, c client.Reader) (block.HostedObjects, error) {
	live := block.HostedObjects{}
	for _, kind := range producer.HostedKinds {
		l := &unstructured.UnstructuredList{}
		l.SetGroupVersionKind(schema.GroupVersionKind{Group: "apiextensions.crossplane.io", Version: "v1", Kind: kind + "List"})
		err := c.List(ctx, l, client.Limit(maxInstalledProducers))
		switch {
		case meta.IsNoMatchError(err):
			return nil, nil
		case err != nil:
			return nil, err
		}
		live[kind] = map[string]map[string]any{}
		for _, u := range l.Items {
			live[kind][u.GetName()] = u.Object
		}
	}
	return live, nil
}
