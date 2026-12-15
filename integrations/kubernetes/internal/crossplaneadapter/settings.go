/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"encoding/json"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settingsdecl"
)

// The child Pacto installation composite, whose chart values the adapter
// seeds from the child's published settings block.
const (
	pactoInstallationGroup = "catalog.pacto.trianalab.io"
	pactoInstallationKind  = "PactoInstallation"
	// settingsField is the composite's spec field the adapter alone writes
	// the verified settings values to; a consumer value there is dropped.
	settingsField = "settings"
)

// seedSettings sets spec.settings of a PactoInstallation composite to the
// newest verified settings declaration in the child's registry, with its
// digest annotated, so the Composition builds the child's chart values from
// that settings block rather than from the claim. A published declaration
// that is not taken refuses the change; none published seeds nothing. Any
// other kind is left as it is.
func (r *Runner) seedSettings(ctx context.Context, obj *unstructured.Unstructured, values map[string]any) (string, error) {
	gvk := obj.GroupVersionKind()
	if gvk.Group != pactoInstallationGroup || gvk.Kind != pactoInstallationKind {
		return "", nil
	}
	unstructured.RemoveNestedField(obj.Object, "spec", settingsField)
	registry, _ := values["registry"].(string)
	if r.Settings == nil || registry == "" {
		return "", nil
	}
	seed, digest, why, err := r.Settings(ctx, registry)
	if why != "" || err != nil || digest == "" {
		return why, err
	}
	// The JSON round trip gives the YAML-decoded values the types an
	// unstructured object holds (int64 or float64, never int).
	var spec map[string]any
	b, err := json.Marshal(seed)
	if err == nil {
		err = json.Unmarshal(b, &spec)
	}
	if err == nil {
		err = unstructured.SetNestedField(obj.Object, spec, "spec", settingsField)
	}
	if err != nil {
		return "the settings declaration " + digest + " is no object the composite takes: " + err.Error(), nil
	}
	ann := obj.GetAnnotations()
	if ann == nil {
		ann = map[string]string{}
	}
	ann[settingsdecl.DigestAnnotation] = digest
	obj.SetAnnotations(ann)
	return "", nil
}
