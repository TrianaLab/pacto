package producerpkg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// compositionsGVR and xrdsGVR are Crossplane's Compositions and XRDs.
var (
	compositionsGVR = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositions"}
	xrdsGVR         = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}
)

// DroppedInUse is every composite resource ("Kind ns/name uses
// Composition") that names a Composition the Configuration configuration
// installed and the package pkg (pinned) no longer ships, sorted: applying
// pkg as that Configuration deletes what they compose with (D21). It pulls
// pkg only when the Configuration owns a Composition, so a cluster that
// never installed it reads nothing more. A cluster that does not serve
// Crossplane holds none.
// ponytail: one page of maxInstalled per list; page them when a cluster outgrows it.
func (r *Reader) DroppedInUse(ctx context.Context, dyn dynamic.Interface, configuration, pkg string) ([]string, error) {
	owned, err := ownedCompositions(ctx, dyn, configuration)
	if err != nil || len(owned) == 0 {
		return nil, err
	}
	ref, err := r.reference(pkg)
	if err != nil {
		return nil, err
	}
	stream, err := r.packageStream(ctx, ref)
	if err != nil {
		return nil, err
	}
	kept, err := compositionNames(stream)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg, err)
	}
	for _, name := range kept {
		delete(owned, name)
	}
	var out []string
	for _, gvr := range compositeResources(ctx, dyn, owned) {
		l, err := dyn.Resource(gvr).List(ctx, metav1.ListOptions{Limit: maxInstalled})
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, err
		}
		for _, xr := range listItems(l) {
			if name := compositionOf(xr); owned[name] != (schema.GroupVersionKind{}) {
				out = append(out, fmt.Sprintf("%s %s uses Composition %s", xr.GetKind(), strings.TrimPrefix(xr.GetNamespace()+"/"+xr.GetName(), "/"), name))
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// ownedCompositions is every Composition a revision of the Configuration
// configuration owns, with the composite kind it composes.
func ownedCompositions(ctx context.Context, dyn dynamic.Interface, configuration string) (map[string]schema.GroupVersionKind, error) {
	l, err := dyn.Resource(compositionsGVR).List(ctx, metav1.ListOptions{Limit: maxInstalled})
	switch {
	case apierrors.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, err
	}
	owned := map[string]schema.GroupVersionKind{}
	for _, c := range l.Items {
		if !revisionOf(c.GetOwnerReferences(), configuration) {
			continue
		}
		api, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "apiVersion")
		kind, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "kind")
		owned[c.GetName()] = schema.FromAPIVersionAndKind(api, kind)
	}
	return owned, nil
}

// revisionOf says one of refs is a ConfigurationRevision of configuration:
// Crossplane names it after the Configuration and 12 characters of its
// package digest, so postgresql-cloudnativepg's never counts as postgresql's.
func revisionOf(refs []metav1.OwnerReference, configuration string) bool {
	return slices.ContainsFunc(refs, func(o metav1.OwnerReference) bool {
		hash, ok := strings.CutPrefix(o.Name, configuration+"-")
		return o.Kind == "ConfigurationRevision" && ok && len(hash) == 12 && !strings.Contains(hash, "-")
	})
}

// compositeResources is the resource of every composite kind owned
// composes, read from the XRDs that define them; a kind no XRD defines
// holds no composite resource.
func compositeResources(ctx context.Context, dyn dynamic.Interface, owned map[string]schema.GroupVersionKind) []schema.GroupVersionResource {
	l, _ := dyn.Resource(xrdsGVR).List(ctx, metav1.ListOptions{Limit: maxInstalled}) // an unread XRD list reads as no composite
	var out []schema.GroupVersionResource
	for _, xrd := range listItems(l) {
		group, _, _ := unstructured.NestedString(xrd.Object, "spec", "group")
		kind, _, _ := unstructured.NestedString(xrd.Object, "spec", "names", "kind")
		plural, _, _ := unstructured.NestedString(xrd.Object, "spec", "names", "plural")
		for _, gvk := range owned {
			gvr := schema.GroupVersionResource{Group: group, Version: gvk.Version, Resource: plural}
			if gvk.Group == group && gvk.Kind == kind && !slices.Contains(out, gvr) {
				out = append(out, gvr)
			}
		}
	}
	return out
}

// listItems is l's items, none for a nil list.
func listItems(l *unstructured.UnstructuredList) []unstructured.Unstructured {
	if l == nil {
		return nil
	}
	return l.Items
}

// compositionOf is the Composition xr names: spec.crossplane.compositionRef
// (Crossplane 2), else spec.compositionRef.
func compositionOf(xr unstructured.Unstructured) string {
	if name, _, _ := unstructured.NestedString(xr.Object, "spec", "crossplane", "compositionRef", "name"); name != "" {
		return name
	}
	name, _, _ := unstructured.NestedString(xr.Object, "spec", "compositionRef", "name")
	return name
}

// compositionNames is the name of every Composition in the package stream.
func compositionNames(stream []byte) ([]string, error) {
	dec := yaml.NewDecoder(bytes.NewReader(stream))
	var out []string
	for i := 0; ; i++ {
		if i == producer.MaxSchemaDocs {
			return nil, fmt.Errorf("the package holds more than %d documents", producer.MaxSchemaDocs)
		}
		var doc struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
		}
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading the package: %w", err)
		}
		if doc.Kind == "Composition" {
			out = append(out, doc.Metadata.Name)
		}
	}
}
