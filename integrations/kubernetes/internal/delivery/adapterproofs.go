/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"

	"github.com/sigstore/sigstore-go/pkg/root"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// DetectedAdapterProofs is a Cluster.AdapterProofs reading, on each call,
// the operator's detection in the ConfigMap detected: the trust list it
// advertises (blocks.publishers, the operator's --blocks-file) names who
// attests adapters, and the brownfield targets it detected are what a
// brownfield proof is judged against, so a changed XRD or Composition is
// AdapterNotConformant with its drift. Each adapter's proofs are read from
// p's registry under p's trusted root (publish.AdapterProofs), as the CLI
// reads them. A detection that is absent, foreign or advertises no trust
// list leaves every adapter's conformance unknown, and a person decides.
func DetectedAdapterProofs(c client.Reader, detected types.NamespacedName, p *Publishers) func(context.Context, []string) []delivery.AdapterProofs {
	return func(ctx context.Context, refs []string) []delivery.AdapterProofs {
		res, why := readDetection(ctx, c, detected)
		if why == "" && (res.Installation == nil || res.Installation.Blocks == nil) {
			why = "the operator's detection advertises no trust list, so who may attest adapters is unknown"
		}
		if why != "" {
			return delivery.UnreadProofs(refs, why)
		}
		attesters, err := publish.Attesters(res.Installation.Blocks.Publishers, func() (root.TrustedMaterial, bool, error) {
			tm, err := p.root()
			return tm, err == nil && len(tm.RekorLogs()) > 0, err
		})
		if err != nil {
			return delivery.UnreadProofs(refs, err.Error())
		}
		targets := fleet.BrownfieldTargets(res.Brownfield)
		reg := p.Reg()
		out := make([]delivery.AdapterProofs, len(refs))
		for i, ref := range refs {
			out[i] = publish.AdapterProofs(ctx, reg, ref, attesters)
			out[i].Targets = targets
		}
		return out
	}
}

// readDetection is the Result in the ConfigMap at at, trusted only when it
// is labelled as the operator's and the detection's field manager owns its
// detected.json key; why says why it was not read.
func readDetection(ctx context.Context, c client.Reader, at types.NamespacedName) (detect.Result, string) {
	cm := &unstructured.Unstructured{}
	cm.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "ConfigMap"})
	if err := c.Get(ctx, at, cm); err != nil {
		return detect.Result{}, "the operator's detection " + at.String() + " could not be read (" + err.Error() + ")"
	}
	if !ownedKey(cm, detect.FieldManager, detect.ConfigMapKey) {
		return detect.Result{}, "the operator's detection " + at.String() + " was not written by the operator"
	}
	data, _, _ := unstructured.NestedString(cm.Object, "data", detect.ConfigMapKey)
	res, err := detect.Decode([]byte(data))
	if err != nil {
		return detect.Result{}, "the operator's detection " + at.String() + " does not read (" + err.Error() + ")"
	}
	return res, ""
}
