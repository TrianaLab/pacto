/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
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
type HostedFiles func(ctx context.Context, repo, digest string) (map[string][]byte, error)

// maxHostedSources bounds the producer artifacts one inventory read reads.
const maxHostedSources = 50

// installedHosted is every hosted producer whose CompositeResourceDefinitions
// and Compositions the cluster holds with the content its artifact carries.
// A Composition's source annotation only says which artifact to read: a
// label or annotation anyone may write, never proof. The producer is
// installed when each object the artifact installs (producer.Manifests) is
// on the cluster with the same content digest (contentDigest), and is
// listed with that artifact as its Source, which the planner holds to the
// one the offering pins.
func installedHosted(ctx context.Context, c client.Reader, files HostedFiles) ([]block.InstalledProducer, error) {
	live, sources, err := liveHosted(ctx, c)
	if err != nil || live == nil {
		return nil, err
	}
	if len(sources) > maxHostedSources {
		return nil, fmt.Errorf("%d producer artifacts annotate Compositions, over the %d an inventory reads", len(sources), maxHostedSources)
	}
	var out []block.InstalledProducer
	for _, src := range slices.Sorted(maps.Keys(sources)) {
		repo, digest, ok := strings.Cut(src, "@")
		if !ok || !strings.HasPrefix(digest, "sha256:") {
			continue
		}
		fs, err := files(ctx, repo, digest)
		if err != nil {
			return nil, fmt.Errorf("read producer %s: %w", src, err)
		}
		doc, err := producer.Parse(fs[producer.File])
		if err != nil || doc.Spec.Hosted == nil {
			continue
		}
		want, err := producer.Manifests(doc, fs, src)
		if err != nil || !holdsAll(live, want) {
			continue
		}
		out = append(out, block.InstalledProducer{Name: doc.Name, Health: "unknown", Source: src})
	}
	return out, nil
}

// liveHosted is the cluster's XRDs and Compositions by kind and name, and
// the producer artifacts the Compositions' source annotations name; nil
// when Crossplane is not served.
func liveHosted(ctx context.Context, c client.Reader) (map[string]map[string]unstructured.Unstructured, map[string]bool, error) {
	live := map[string]map[string]unstructured.Unstructured{}
	sources := map[string]bool{}
	for _, kind := range producer.HostedKinds {
		l := &unstructured.UnstructuredList{}
		l.SetGroupVersionKind(schema.GroupVersionKind{Group: "apiextensions.crossplane.io", Version: "v1", Kind: kind + "List"})
		err := c.List(ctx, l, client.Limit(maxInstalledProducers))
		switch {
		case meta.IsNoMatchError(err):
			return nil, nil, nil
		case err != nil:
			return nil, nil, err
		}
		live[kind] = map[string]unstructured.Unstructured{}
		for _, u := range l.Items {
			live[kind][u.GetName()] = u
			if src := u.GetAnnotations()[producer.AnnotationSource]; kind == "Composition" && src != "" {
				sources[src] = true
			}
		}
	}
	return live, sources, nil
}

// holdsAll is whether live holds each hosted object of want (its
// dependencies' packages are producers of their own), by kind and name,
// with its content digest, and want holds at least one.
func holdsAll(live map[string]map[string]unstructured.Unstructured, want []map[string]any) bool {
	n := 0
	for _, w := range want {
		kind, _ := w["kind"].(string)
		if !slices.Contains(producer.HostedKinds, kind) {
			continue
		}
		n++
		name, _ := w["metadata"].(map[string]any)["name"].(string)
		u, ok := live[kind][name]
		if !ok || contentDigest(w["spec"], w["spec"]) != contentDigest(u.Object["spec"], w["spec"]) {
			return false
		}
	}
	return n > 0
}

// contentDigest is the sha256 of v's canonical JSON, read only where want
// sets a field: the API server defaults fields the artifact leaves out, and
// those are no part of what it carries. A field want sets that v lacks or
// holds otherwise changes the digest.
func contentDigest(v, want any) string {
	b, _ := json.Marshal(project(v, want)) // maps, slices and scalars always marshal
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// project is v read only where want sets a field: a map keeps want's keys,
// a list of want's length keeps each item read through want's, and any
// other value is v itself. Numbers compare as JSON reads them.
func project(v, want any) any {
	switch w := want.(type) {
	case map[string]any:
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		out := map[string]any{}
		for k := range w {
			if x, has := m[k]; has {
				out[k] = project(x, w[k])
			}
		}
		return out
	case []any:
		l, ok := v.([]any)
		if !ok || len(l) != len(w) {
			return v
		}
		out := make([]any, len(l))
		for i := range l {
			out[i] = project(l[i], w[i])
		}
		return out
	}
	return v
}
