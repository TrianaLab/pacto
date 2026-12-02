package producerpkg

import (
	"context"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

// crds is the CustomResourceDefinition resource.
var crds = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// revisionKinds are the package revisions that own the definitions a
// package installs.
var revisionKinds = []string{"ProviderRevision", "ConfigurationRevision"}

// cluster is the definitions installed on the kubeconfig context
// kubeContext that the revision of the package digest owns, as JSON, and
// the versions each stores. Crossplane names a revision after its package
// and the first 12 characters of the package digest.
// ponytail: one unpaged list of every definition; page it if a cluster's
// definitions outgrow one response.
func (r *Reader) cluster(ctx context.Context, kubeContext, digest string) ([][]byte, map[string][]string, error) {
	cfg, err := r.Config(kubeContext)
	if err != nil {
		return nil, nil, err
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, nil, err
	}
	list, err := dyn.Resource(crds).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, err
	}
	var defs [][]byte
	stored := map[string][]string{}
	for _, item := range list.Items {
		if len(digest) < 12 || !ownedBy(item.GetOwnerReferences(), "-"+digest[:12]) {
			continue
		}
		item.SetKind("CustomResourceDefinition")
		raw, _ := item.MarshalJSON() // decoded from JSON, so it marshals
		defs = append(defs, raw)
		stored[item.GetName()], _, _ = unstructured.NestedStringSlice(item.Object, "status", "storedVersions")
	}
	return defs, stored, nil
}

// ownedBy is whether one of refs is a package revision named with suffix.
func ownedBy(refs []metav1.OwnerReference, suffix string) bool {
	return slices.ContainsFunc(refs, func(o metav1.OwnerReference) bool {
		return slices.Contains(revisionKinds, o.Kind) && strings.HasSuffix(o.Name, suffix)
	})
}
