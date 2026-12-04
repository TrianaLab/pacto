/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package ucond reads the status conditions of an object Pacto knows only as
// unstructured (a Flux, Argo CD or Crossplane object): the one reader the
// promoter, the target snapshot and the Crossplane adapter share.
package ucond

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// Condition is one status condition. Current says it speaks of the object's
// current spec: it names no observedGeneration, or one not behind
// metadata.generation.
type Condition struct {
	Type, Status, Reason, Message string
	Current                       bool
}

// List is obj's status conditions in order.
func List(obj map[string]any) []Condition {
	raw, _, _ := unstructured.NestedSlice(obj, "status", "conditions")
	generation, _, _ := unstructured.NestedInt64(obj, "metadata", "generation")
	out := make([]Condition, 0, len(raw))
	for _, c := range raw {
		m, _ := c.(map[string]any)
		var cond Condition
		cond.Type, _ = m["type"].(string)
		cond.Status, _ = m["status"].(string)
		cond.Reason, _ = m["reason"].(string)
		cond.Message, _ = m["message"].(string)
		gen, has, _ := unstructured.NestedInt64(m, "observedGeneration")
		cond.Current = !has || gen >= generation
		out = append(out, cond)
	}
	return out
}

// ByType is obj's status conditions by type; the last of a repeated type wins.
func ByType(obj map[string]any) map[string]Condition {
	out := map[string]Condition{}
	for _, c := range List(obj) {
		out[c.Type] = c
	}
	return out
}
