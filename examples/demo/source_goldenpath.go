package main

import (
	"context"
	"fmt"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// demoGoldenPathPlanner plans, for the block kernel, a golden path accepted
// from a template the tab's catalog lists (start inferred, the template's
// <namespace>/<name>), as the app's planner does through the declare
// engine: a release version, a template the read names, and the contract
// the golden path holds (demoTemplatePlan's), and retires one by marking it
// deprecated. It signs nothing.
type demoGoldenPathPlanner struct{ q func() *fleet.Query }

func (p demoGoldenPathPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	refuse := func(code refusal.Code, msg string) (block.Plan, error) {
		return block.Plan{}, refusal.New(code, dashboard.RequestPath, msg)
	}
	if c.Start != nil && c.Start.GoldenPath != nil { // a new service from the golden path (the canvas)
		pl, _, err := demoNewService(c, p.q(), nil) // a golden path start continues no standing contract
		return pl, err
	}
	v, verr := semver.StrictNewVersion(c.Version)
	switch {
	case c.Version == "":
		return refuse(refusal.VersionRequired, "set the version the golden path is published at")
	case verr != nil || v.Prerelease() != "":
		return refuse(refusal.VersionConflict, c.Version+" is no release version: set MAJOR.MINOR.PATCH")
	case c.Action == block.ActionRetire:
		// a retire marks the golden path deprecated: its services keep running and new ones no longer start from it
		text := fmt.Sprintf("pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: %s\n  lifecycle:\n    status: deprecated\n", c.Name, c.Version)
		return block.Plan{Name: c.Name, Declarations: []byte(text), IntentDigest: digestOf("golden-path retire\n" + text)}, nil
	case c.Start != nil && c.Start.Catalog != nil:
		// a template from the starter catalog Pacto ships: the tab plans its copy under the reader's name, version
		// and owner, as a starter offering (planStarter); a first publish names its owner
		if c.Owner == "" {
			return block.Plan{}, refusal.New(refusal.OwnerRequired, "owner", "name the team that owns "+c.Name+": it is offered for the first time")
		}
		text := fmt.Sprintf("pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: %s\n  summary: %s, copied from the starter catalog Pacto ships\n  owner:\n    team: %s\n  template: {}\n", c.Name, c.Version, c.Name, c.Owner)
		return block.Plan{Name: c.Name, Declarations: []byte(text), IntentDigest: digestOf("golden-path\n" + text)}, nil
	case c.Start == nil || c.Start.Inferred == nil:
		// the path names the input, and the screen that raised it links its own control (round 9 B4): never the words of a tab
		return block.Plan{}, refusal.New(refusal.TemplateNotFound, "start", "the demo plans a golden path only from a template your catalog holds, as start inferred")
	}
	return p.inferredPlan(c)
}

// inferredPlan plans the golden path accepted from the template c's start
// inferred names, by the app's form rule and then the tab's catalog.
func (p demoGoldenPathPlanner) inferredPlan(c block.Change) (block.Plan, error) {
	entity := fleet.TemplateSubjectPrefix + c.Start.Inferred.Repo
	if why := fleet.TemplateSubjectProblem(entity); why != "" { // the app's form rule, before the catalog is read
		return block.Plan{}, refusal.New(refusal.NameInvalid, "start.inferred", why)
	}
	t, _ := p.q().InferredTemplate(entity)
	if t == nil {
		return block.Plan{}, refusal.New(refusal.TemplateNotFound, "start.inferred", entity+" is no template this tab read")
	}
	text := fmt.Sprintf("pactoVersion: \"2.5\"\nservice:\n  name: %s\n  version: %s\n", c.Name, c.Version)
	if t.Summary != "" {
		text += fmt.Sprintf("  summary: %q\n", t.Summary)
	}
	if c.Owner != "" {
		text += fmt.Sprintf("  owner:\n    team: %s\n", c.Owner)
	}
	text += "  template: {}\n"
	return block.Plan{Name: c.Name, Declarations: []byte(text), IntentDigest: digestOf("golden-path\n" + text)}, nil
}

// Publish answers what a live host answers an unsigned caller: a person
// signs a golden path, and nobody signs in the demo.
func (demoGoldenPathPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, "the demo publishes a golden path only with a person's signature, and nobody signs in the demo")
}
