/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// linked is the workloads the operator's linker evaluated with no Pacto and
// linked by image digest: the running image is the published one, so its
// evaluation answers for that version as a Pacto's does. A link by
// annotation only names a contract, so it never verifies. The key is read
// only on a ConfigMap labelled as the operator's whose linked.json the
// linker's field manager owns, dated no older than LinkedStaleAfter and not
// in the future; anything else (absent, unreadable, foreign, stale) is no
// linked workload, which leaves the gate Unknown, never Pass.
func (c Cluster) linked(ctx context.Context, now time.Time) []delivery.PactoView {
	if c.Linked.Name == "" {
		return nil
	}
	cm := &unstructured.Unstructured{}
	cm.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "ConfigMap"})
	if err := c.Client.Get(ctx, c.Linked, cm); err != nil || !ownedKey(cm, delivery.LinkerFieldManager, delivery.LinkedConfigMapKey) {
		return nil
	}
	data, _, _ := unstructured.NestedString(cm.Object, "data", delivery.LinkedConfigMapKey)
	l, err := delivery.DecodeLinked([]byte(data))
	if err != nil {
		return nil
	}
	asOf, _ := time.Parse(time.RFC3339, l.AsOf) // DecodeLinked checked it
	if age := now.Sub(asOf); age > delivery.LinkedStaleAfter || age < -detect.MaxFutureSkew {
		return nil
	}
	return slices.DeleteFunc(l.Targets, func(p delivery.PactoView) bool {
		return p.Metadata.Labels[delivery.LinkedByLabel] != fleet.LinkSignalImageDigest
	})
}

// ownedKey reports whether cm is labelled as the operator's and manager,
// the field manager of the operator component that writes key, owns it.
func ownedKey(cm *unstructured.Unstructured, manager, key string) bool {
	if !detect.IsManagedBy(cm.GetLabels()[detect.ManagedByLabel]) {
		return false
	}
	return slices.ContainsFunc(cm.GetManagedFields(), func(mf metav1.ManagedFieldsEntry) bool {
		var fields struct {
			Data map[string]json.RawMessage `json:"f:data"`
		}
		return mf.Manager == manager && mf.FieldsV1 != nil &&
			json.Unmarshal(mf.FieldsV1.GetRawBytes(), &fields) == nil && fields.Data["f:"+key] != nil
	})
}
