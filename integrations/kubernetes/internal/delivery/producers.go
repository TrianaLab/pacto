/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

// producerKinds are the producer package kinds a cluster can hold.
var producerKinds = []string{"Provider", "Function", "Configuration"}

// maxInstalledProducers bounds the packages one inventory read lists per kind.
const maxInstalledProducers = 500

// InstalledProducers lists every producer package the cluster c reads
// holds, whoever installed it: each Provider, Function and Configuration of
// pkg.crossplane.io/v1 by name, with its package, the digest it resolved to
// and its health. A kind the cluster does not serve holds none; any other
// failure is an error, never an empty inventory.
func InstalledProducers(ctx context.Context, c client.Reader) ([]block.InstalledProducer, error) {
	out := []block.InstalledProducer{}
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
	_, digest := contract.SplitOCIDigest(resolved)
	if digest == "" {
		_, digest = contract.SplitOCIDigest(pkg)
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
