package main

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
	if c.Edit != nil && len(c.Edit.Set) > 0 {
		// the next version of a golden path drops what it bundles, as a service's drops a dependency
		text := fmt.Sprintf("# %s, next version\n", c.Name)
		for _, k := range slices.Sorted(maps.Keys(c.Edit.Set)) {
			text += k + ": null\n"
		}
		return block.Plan{Name: c.Name, Declarations: []byte(text), IntentDigest: digestOf("golden-path edit\n" + text)}, nil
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
	case c.Start == nil || c.Start.Inferred == nil:
		return refuse(refusal.TemplateNotFound, "the demo plans only a golden path from a template your catalog holds: pick one under Found in your catalog")
	}
	entity := fleet.TemplateSubjectPrefix + c.Start.Inferred.Repo
	t, _ := p.q().InferredTemplate(entity)
	if t == nil {
		return refuse(refusal.TemplateNotFound, entity+" is no template this tab read")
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
