package xpkg

import (
	"context"
	"fmt"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// pageSize is how many objects one list page asks for.
const pageSize = 500

// compositionsGVR and xrdsGVR are Crossplane's Compositions and XRDs.
var (
	compositionsGVR = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositions"}
	xrdsGVR         = schema.GroupVersionResource{Group: "apiextensions.crossplane.io", Version: "v1", Resource: "compositeresourcedefinitions"}
)

// DroppedInUse is every composite resource ("Kind ns/name uses
// Composition") that names a Composition the Configuration configuration
// installed and the package update no longer ships, sorted: applying it as
// that Configuration deletes what they compose with (D21). kept is the
// Compositions the update ships, read only when the Configuration owns a
// Composition, so a cluster that never installed it reads nothing more. A
// cluster that does not serve Crossplane holds none; a list it cannot read
// is an error, never "no composites".
func DroppedInUse(ctx context.Context, dyn dynamic.Interface, configuration string, kept func(context.Context) ([]string, error)) ([]string, error) {
	owned, err := ownedCompositions(ctx, dyn, configuration)
	if err != nil || len(owned) == 0 {
		return nil, err
	}
	names, err := kept(ctx)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		delete(owned, name)
	}
	gvrs, err := compositeResources(ctx, dyn, owned)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, gvr := range gvrs {
		items, err := listAll(ctx, dyn, gvr)
		if err != nil {
			return nil, err
		}
		for _, xr := range items {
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
	items, err := listAll(ctx, dyn, compositionsGVR)
	if err != nil {
		return nil, err
	}
	owned := map[string]schema.GroupVersionKind{}
	for _, c := range items {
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
// holds no composite resource. An XRD list not read is an error: the
// composites are then unknown.
func compositeResources(ctx context.Context, dyn dynamic.Interface, owned map[string]schema.GroupVersionKind) ([]schema.GroupVersionResource, error) {
	xrds, err := listAll(ctx, dyn, xrdsGVR)
	if err != nil {
		return nil, fmt.Errorf("reading the XRDs: %w", err)
	}
	var out []schema.GroupVersionResource
	for _, xrd := range xrds {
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
	return out, nil
}

// listAll is every object of gvr, pageSize per page; a resource the
// cluster does not serve holds none.
func listAll(ctx context.Context, dyn dynamic.Interface, gvr schema.GroupVersionResource) ([]unstructured.Unstructured, error) {
	var out []unstructured.Unstructured
	opts := metav1.ListOptions{Limit: pageSize}
	for {
		l, err := dyn.Resource(gvr).List(ctx, opts)
		switch {
		case apierrors.IsNotFound(err):
			return nil, nil
		case err != nil:
			return nil, err
		}
		out = append(out, l.Items...)
		if opts.Continue = l.GetContinue(); opts.Continue == "" {
			return out, nil
		}
	}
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
