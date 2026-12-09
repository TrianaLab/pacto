/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package declscope is the adoption gate's declaration scope: the chart's
// object-label and namespace-label selectors, parsed once and read the same
// way by the Flux gate, which holds what they declare, and the target
// snapshot, which reports it.
package declscope

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Scope declares the gate by object label (Object) or namespace label
// (Namespace); a nil selector declares nothing.
type Scope struct {
	Object, Namespace labels.Selector
}

// Parse reads the --adoption-gate-selector and
// --adoption-gate-namespace-selector values; an empty one is nil.
func Parse(object, namespace string) (Scope, error) {
	var s Scope
	var err error
	if s.Object, err = parse("--adoption-gate-selector", object); err != nil {
		return Scope{}, err
	}
	if s.Namespace, err = parse("--adoption-gate-namespace-selector", namespace); err != nil {
		return Scope{}, err
	}
	return s, nil
}

func parse(flag, v string) (labels.Selector, error) {
	if v == "" {
		return nil, nil
	}
	sel, err := labels.Parse(v)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", flag, err)
	}
	return sel, nil
}

// Selected reports whether the object-label selector matches set.
func (s Scope) Selected(set map[string]string) bool {
	return s.Object != nil && s.Object.Matches(labels.Set(set))
}

// namespaceList is the Namespace list kind.
var namespaceList = schema.GroupVersionKind{Version: "v1", Kind: "NamespaceList"}

// page bounds one Namespace list request.
const page = 500

// Namespaces lists, in pages, the namespaces the namespace selector
// matches; none without one. A failed read is an error: the caller decides
// whether an unread namespace stops it or leaves its answer partial.
func (s Scope) Namespaces(ctx context.Context, r client.Reader) ([]unstructured.Unstructured, error) {
	if s.Namespace == nil {
		return nil, nil
	}
	var out []unstructured.Unstructured
	for cont := ""; ; {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(namespaceList)
		if err := r.List(ctx, list, client.MatchingLabelsSelector{Selector: s.Namespace}, client.Limit(page), client.Continue(cont)); err != nil {
			return nil, err
		}
		out = append(out, list.Items...)
		// A short page is the last: a cached reader sets a continue token it
		// cannot take back.
		if cont = list.GetContinue(); cont == "" || len(list.Items) < page {
			return out, nil
		}
	}
}
