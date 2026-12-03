package main

import (
	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// selfNamespace is where the simulated Pacto installation runs. Pacto
// delivers its own services through Stages there, which Delivery folds apart
// as Pacto itself.
const selfNamespace = "pacto-system"

// selfVersion is the Pacto release the simulated installation applied.
const selfVersion = "5.0.0"

// selfServices are Pacto's own services, each with one prod Stage running
// selfVersion, fed from the registry.
var selfServices = []string{"pacto-dashboard", "pacto-evidence", "pacto-operator", "pacto-promoter"}

// selfStages adds the Stages that deliver Pacto itself.
func (d *demoDelivery) selfStages() {
	for _, svc := range selfServices {
		s := &delivery.StageObject{Metadata: delivery.ObjectMeta{Name: svc, Namespace: selfNamespace, UID: "stage-" + selfNamespace + "-" + svc}}
		s.Spec = delivery.StageSpec{Service: delivery.ServiceRef{Name: svc}, Environment: story.Prod, ApplyRef: delivery.ApplyRef{Name: svc},
			Candidates: delivery.Candidates{Registry: &delivery.RegistryCandidates{}}}
		s.Status.Level = delivery.LevelAutonomous
		s.Status.Conditions = []delivery.Condition{ready}
		dg := story.ArtifactDigest(svc, selfVersion)
		s.Status.Pointer, s.Status.Verified, s.Status.Offered, s.Status.Published = dg, []string{dg}, []string{dg}, []string{dg}
		d.stages = append(d.stages, s)
	}
}

// selfRevision is what a digest of one of Pacto's own services carries; ok
// is false for any other digest.
func selfRevision(service, digest string) (delivery.Revision, bool) {
	for _, svc := range selfServices {
		if svc == service && digest == story.ArtifactDigest(svc, selfVersion) {
			c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: svc, Version: selfVersion}}
			return delivery.Revision{Digest: digest, Bundle: &contract.Bundle{Contract: c}}, true
		}
	}
	return delivery.Revision{}, false
}
