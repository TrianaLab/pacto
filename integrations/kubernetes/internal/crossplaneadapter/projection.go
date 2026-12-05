/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// secretsGVR is the core Secret resource.
var secretsGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

// secretNameStatus is the core status path that names the connection
// Secret an XR's Composition writes.
const secretNameStatus = "secretName"

// projectionSuffix names the Pacto-owned Secret of an XR: <xr>-conn.
const projectionSuffix = "-conn"

// project writes, for an adapter whose outputs.keyMap renames connection
// keys, the Pacto-owned Secret <xr>-conn in obj's namespace, owned by obj,
// holding every connection key the adapter writes under its canonical name:
// each copied from the platform's Secret (the one obj's status names at the
// adapter's secretName status path, else obj's own name), under the
// platform's name where keyMap renames it. Values are copied, never read.
// It returns the Secret's name, "" for an adapter with no keyMap, or why it
// could not write it.
//
// ponytail: refreshed each time a change reaches Ready, not on every tick;
// watch the platform Secret if it rotates between provisions.
func (r *Runner) project(ctx context.Context, obj *unstructured.Unstructured, ad *adapterSchema) (name, why string, err error) {
	if ad == nil || len(ad.binding.Outputs.KeyMap) == 0 {
		return "", "", nil
	}
	at := strings.Split(cmp.Or(ad.binding.Outputs.Status[secretNameStatus], secretNameStatus), ".")
	platform, _, _ := unstructured.NestedString(obj.Object, append([]string{"status"}, at...)...)
	platform = cmp.Or(platform, obj.GetName())
	ri := r.Dynamic.Resource(secretsGVR).Namespace(obj.GetNamespace())
	src, err := ri.Get(ctx, platform, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return "", "the platform's connection Secret " + platform + " of " + obj.GetName() + " does not exist", nil
	}
	if err != nil {
		return "", "", err
	}
	data, _, _ := unstructured.NestedStringMap(src.Object, "data")
	keys := slices.Sorted(maps.Keys(ad.binding.Outputs.KeyMap))
	keys = slices.Compact(slices.Sorted(slices.Values(append(keys, ad.binding.Outputs.Keys...))))
	out := make(map[string]any, len(keys))
	for _, k := range keys {
		from := cmp.Or(ad.binding.Outputs.KeyMap[k], k)
		v, ok := data[from]
		if !ok {
			return "", "the platform's connection Secret " + platform + " holds no key " + from + " for " + k, nil
		}
		out[k] = v
	}
	name = obj.GetName() + projectionSuffix
	sec := &unstructured.Unstructured{Object: map[string]any{"type": "Opaque", "data": out}}
	sec.SetAPIVersion("v1")
	sec.SetKind("Secret")
	sec.SetNamespace(obj.GetNamespace())
	sec.SetName(name)
	sec.SetLabels(obj.GetLabels())
	owner := true
	sec.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Name: obj.GetName(),
		UID: obj.GetUID(), Controller: &owner}})
	existing, err := ri.Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		_, err = ri.Create(ctx, sec, metav1.CreateOptions{FieldManager: FieldManager})
		return name, "", err
	case err != nil:
		return "", "", err
	case !slices.ContainsFunc(existing.GetOwnerReferences(), func(o metav1.OwnerReference) bool { return o.UID == obj.GetUID() }):
		return "", "the Secret " + name + " exists and is not owned by " + obj.GetName() + ": Pacto never writes over it", nil
	}
	sec.SetResourceVersion(existing.GetResourceVersion())
	_, err = ri.Update(ctx, sec, metav1.UpdateOptions{FieldManager: FieldManager})
	return name, "", err
}
