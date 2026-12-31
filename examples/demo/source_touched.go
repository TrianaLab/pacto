package main

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoTouched are the objects the tab's promoter touches (Data sources ›
// Touched): the Argo CD Application of loyalty-service it adopted (it
// declares delivery: oci, demoAdoptObject), the OCIRepository it manages for
// that switch, both on the us-west member, and the Application of
// payments-service it only observes on the hub (it declares the impact gate,
// demoGateObject), which a person may adopt.
var demoTouched = []block.TouchedObject{
	{GVK: block.GVK{Group: "argoproj.io", Version: "v1alpha1", Kind: delivery.KindApplication}, Namespace: demoAdoptObject.Namespace, Name: demoAdoptObject.Name, Relation: block.RelationAdopted, Service: demoAdoptService, Environment: story.Test, Cluster: usWestClusterID},
	{GVK: block.GVK{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"}, Namespace: demoAdoptObject.Namespace, Name: demoAdoptService, Relation: block.RelationManaged, Service: demoAdoptService, Environment: story.Test, Cluster: usWestClusterID},
	{GVK: block.GVK{Group: "argoproj.io", Version: "v1alpha1", Kind: delivery.KindApplication}, Namespace: demoGateObject.Namespace, Name: demoGateObject.Name, Relation: block.RelationObserved, Service: demoGateObject.Name, Environment: story.Prod, Cluster: prodClusterID},
}

// demoInventory lists demoTouched, narrowed by relation.
type demoInventory struct{}

func (demoInventory) Touched(_ context.Context, q block.ListQuery) (block.TouchedPage, error) {
	objs := slices.DeleteFunc(slices.Clone(demoTouched), func(o block.TouchedObject) bool { return q.Relation != "" && o.Relation != q.Relation })
	return block.TouchedPage{Objects: objs}, nil
}

// demoAdoptionPlanner plans one adoption step of a touched object as the
// installation does with no source switch to check: the patch of
// annotations a person commits in Git next to the object (gate, or oci, or
// revert back to observing). Like the installation it publishes nothing.
type demoAdoptionPlanner struct{}

func (demoAdoptionPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	var q struct{ Kind, Namespace, Step string }
	if c.Edit != nil && c.Edit.Values != nil {
		raw, _ := json.Marshal(c.Edit.Values) // decoded JSON values always marshal
		_ = json.Unmarshal(raw, &q)
	}
	i := slices.IndexFunc(demoTouched, func(o block.TouchedObject) bool {
		return o.Name == c.Name && (q.Kind == "" || o.GVK.Kind == q.Kind) && (q.Namespace == "" || o.Namespace == q.Namespace)
	})
	if i < 0 || !slices.Contains([]string{delivery.KindApplication, delivery.KindKustomization, delivery.KindHelmRelease}, demoTouched[i].GVK.Kind) {
		return block.Plan{}, refusal.New(refusal.NotFound, "name", "no Application, Kustomization or HelmRelease named "+c.Name+" in this demo")
	}
	o := demoTouched[i]
	step := map[string]delivery.AdoptionStep{"gate": delivery.AdoptionGate, "oci": delivery.AdoptionOCI, "revert": delivery.AdoptionObserve}[q.Step]
	if step == "" {
		// no step asked: the gate, the next step of an observed object and the step back of an adopted one
		step = delivery.AdoptionGate
	}
	patch := delivery.DeclarationPatch(delivery.DeclaredObject{Kind: o.GVK.Kind, Namespace: o.Namespace, Name: o.Name}, step)
	return block.Plan{Name: o.Name, Declarations: []byte(patch)}, nil
}

func (demoAdoptionPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.AdoptionDeclarationInvalid, "declaration", "a person commits the declaration in Git next to the application: Pacto publishes no adoption")
}

// demoVclusterOffering is the environment offering the staging environment
// on the edge cluster pins: a virtual cluster per request.
var demoVclusterOffering = demoProducerRegistry + "/offerings/vcluster@" + makerDigest("environment-offering vcluster 0.21.0")

// demoPlacements are the installation's published placements: staging on
// the edge cluster runs a virtual cluster per request, created from
// demoVclusterOffering.
func demoPlacements() []block.Block {
	if smallWorld {
		return nil // the small team places no environment of its own
	}
	tag := "edge-cluster-staging-1"
	return []block.Block{{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.PlacementsRepository, Version: tag, Digest: makerDigest("placement " + tag)},
		Kind: block.KindPlacement, Name: "edge-cluster-staging", Version: tag, Files: map[string][]byte{"placement.yaml": []byte("environment: edge-cluster/staging\ntarget:\n  offering: " + demoVclusterOffering + "\n")},
		Provenance: block.Provenance{Signer: "oidc:alice@example.com"}}}
}
