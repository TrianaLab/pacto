package main

import (
	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// The demo's organization profiles (#600 M8), picked from the page's ?org=
// (boot.js hands it to the engine as __pactoOrg): "large" adds Globex's
// installation ladder and the Stages of its three ladders beside the
// story's; "flat" drops every promotion order, so each Stage takes new
// artifacts straight from the registry and Delivery draws no ladder. Any
// other value keeps the story as it is.
const (
	orgLarge = "large"
	orgFlat  = "flat"
)

// globexLadder is Globex's installation ladder, root to leaf.
var globexLadder = []string{"build", "integration", "pre-prod", "prod-canary", story.Prod}

// globexPaths are the Globex services and the environments each one's
// Stages climb: the standard ladder, the batch ladder for analytics and the
// partner ladder.
var globexPaths = []struct {
	service string
	envs    []string
}{
	{"billing", globexLadder},
	{"reports", []string{"build", "integration", "batch-soak", story.Prod}},
	{"partner-api", []string{"build", "integration", "partner-uat", story.Prod}},
}

// useOrg switches the world to the profile org; call it once, after
// newDemoDelivery and before the first read.
func (d *demoDelivery) useOrg(org string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch org {
	case orgLarge:
		for _, p := range globexPaths {
			for i, env := range p.envs {
				s := newStage(p.service, env)
				s.Status.Conditions = []delivery.Condition{ready}
				if i == 0 {
					s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
				} else {
					s.Spec.Candidates = delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: p.service, Namespace: p.envs[i-1]}}
				}
				switch env {
				case "pre-prod":
					s.Spec.Gates.Verify.Window = "2h"
				case "batch-soak":
					s.Spec.Gates.Verify.Window = "6h"
				case "partner-uat", story.Prod:
					s.Spec.Approval.Always = true
				}
				d.stages = append(d.stages, s)
			}
		}
	case orgFlat:
		for _, s := range d.stages {
			if c := s.Spec.Candidates; c.UpstreamStage != nil || c.UpstreamRecords != nil {
				s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
			}
		}
	default:
		return
	}
	d.org = org
	d.changed()
}

// orgLadderRungs is the installation ladder the chart declares in the
// current profile.
func (d *demoDelivery) orgLadderRungs() []delivery.LadderRung {
	const source = "the chart value delivery.environments.ladder"
	names := []string{story.Test, story.Prod}
	if d.org == orgLarge {
		names = globexLadder
	}
	out := make([]delivery.LadderRung, len(names))
	for i, n := range names {
		out[i] = delivery.LadderRung{Name: n, Source: source, Provenance: delivery.RungDeclared}
		if i > 0 && d.org != orgFlat {
			out[i].Upstream = names[i-1]
		}
	}
	return out
}
