package block

import (
	"fmt"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The labelling contract: the keys every object Pacto writes carries, so
// any object can be traced to its block, service and environment.
const (
	LabelManagedBy    = "app.kubernetes.io/managed-by"
	LabelBlock        = "pacto.trianalab.io/block"
	LabelBlockVersion = "pacto.trianalab.io/block-version"
	LabelService      = "pacto.trianalab.io/service"
	LabelEnvironment  = "pacto.trianalab.io/environment"
	// AnnotationSource is the block an object was written from, as
	// <repo>@<digest>.
	AnnotationSource = "pacto.trianalab.io/source"
	// AnnotationRelation says an object's ownership moved to Pacto: adopted
	// or wrapped. The planner or adapter that moves it writes it; an object
	// Pacto only observes never carries it, nor any other Pacto label.
	AnnotationRelation = "pacto.trianalab.io/relation"
	// AnnotationWrapPhase marks a wrapped workload's phase, observe or
	// managed: an object that carries it is wrapped, whatever the phase.
	AnnotationWrapPhase = "pacto.trianalab.io/wrap-phase"
	// ManagedBy is the managed-by value of every object Pacto writes.
	ManagedBy = "pacto"
)

// LegacyManagedBy are the managed-by values an object written before this
// release may still carry; CheckLabels accepts them.
// ponytail: one value read until core 6, which drops this variable.
var LegacyManagedBy = []string{"pacto-operator"}

// Labels are the labels of an object Pacto writes for block b, serving
// service in environment.
func Labels(b Block, service, environment string) map[string]string {
	return map[string]string{LabelManagedBy: ManagedBy, LabelBlock: b.Name, LabelBlockVersion: b.Version,
		LabelService: service, LabelEnvironment: environment}
}

// Annotations are the annotations of an object Pacto writes for block b.
func Annotations(b Block) map[string]string {
	return map[string]string{AnnotationSource: b.Ref.Repo + "@" + b.Ref.Digest}
}

// CheckLabels refuses each object of objs that lacks a label of want, or
// carries another value, with ObjectNotLabeled at <kind>/<namespace>/<name>.
// An empty wanted value is a label that could not be written, never one
// that passes; a legacy managed-by value passes.
func CheckLabels(objs []Object, want map[string]string) []refusal.Refusal {
	var out []refusal.Refusal
	for _, o := range objs {
		meta, _ := o["metadata"].(map[string]any)
		labels, _ := meta["labels"].(map[string]any)
		at := fmt.Sprintf("%v/%v/%v", o["kind"], meta["namespace"], meta["name"])
		for _, key := range slices.Sorted(maps.Keys(want)) {
			got, _ := labels[key].(string)
			legacy := key == LabelManagedBy && slices.Contains(LegacyManagedBy, got)
			if want[key] == "" || got != want[key] && !legacy {
				out = append(out, *refusal.New(refusal.ObjectNotLabeled, at, fmt.Sprintf("The object %s lacks the label %s=%s", at, key, want[key])))
			}
		}
	}
	return out
}
