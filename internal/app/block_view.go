package app

import (
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/wrapgen"
)

// BlockPlanDoc is a plan as pacto block plan prints it under -o json and
// pacto_block_plan answers it; the change and intent digest are what pacto
// block publish --plan reads.
type BlockPlanDoc struct {
	Kind         block.Kind        `json:"kind"`
	Name         string            `json:"name,omitempty"`
	Change       block.Change      `json:"change"`
	Declarations string            `json:"declarations,omitempty"`
	Files        map[string]string `json:"files,omitempty"`
	NeedsPerson  []refusal.Code    `json:"needsPerson,omitempty"`
	Notes        []block.Note      `json:"notes,omitempty"`
	Impact       []block.Affected  `json:"impact,omitempty"`
	IntentDigest string            `json:"intentDigest,omitempty"`
	// Render is the objects the draft writes at its defaults, every secret
	// value scrubbed.
	Render   []block.Object    `json:"render,omitempty"`
	Refusals []refusal.Refusal `json:"refusals,omitempty"`
	// Grade is how the declarations grade against the block's head.
	Grade string `json:"grade,omitempty"`
	// Declare and Accept are the engine's own plan, when it drafted one:
	// every range, who signs, the cluster read's coverage and the drafts.
	Declare *DeclarePlan `json:"declare,omitempty"`
	Accept  *AcceptPlan  `json:"accept,omitempty"`
	// Refusal is the refusal that stopped the plan, with its next step.
	Refusal *refusal.Refusal `json:"refusal,omitempty"`
	// PullRequest is the pull request --pr would open.
	PullRequest *PRPlan `json:"pullRequest,omitempty"`
	// Environment is what an environment plan read and decided.
	Environment *EnvironmentPlan `json:"environment,omitempty"`
	// Detail is the planner's own plan, such as an adoption's.
	Detail any `json:"detail,omitempty"`
	// RemoveParts proposes the parts only a dropped head used: plan again
	// without them to remove them.
	RemoveParts *block.PartRemoval `json:"removeParts,omitempty"`
	// Parts are a service's parts by head; Slots the required needs left
	// unset, each with the call that fills it.
	Parts map[string][]string `json:"parts,omitempty"`
	Slots []block.EmptySlot   `json:"slots,omitempty"`
}

// BlockPlanView is p as every surface shows it, with the engine's own plan
// seen recorded (none when seen is nil) and a wrap source's secret values
// redacted from its change.
func BlockPlanView(p block.Plan, seen *BlockSeen) BlockPlanDoc {
	v := BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: redactedChange(p.Change), Declarations: string(p.Declarations), NeedsPerson: p.NeedsPerson,
		Notes: p.Notes, Impact: p.Impact, IntentDigest: p.IntentDigest, Render: p.Render, Refusals: p.Refusals, Grade: p.Grade(), Detail: p.Detail, RemoveParts: p.RemoveParts,
		Parts: p.Parts, Slots: p.Slots}
	if seen != nil {
		v.Declare, v.Accept, v.Environment = seen.DeclarePlan, seen.AcceptPlan, seen.Environment
		if seen.DeclarePlan != nil {
			v.PullRequest = seen.DeclarePlan.PullRequest
		}
	}
	for name, data := range p.Files {
		if v.Files == nil {
			v.Files = map[string]string{}
		}
		v.Files[name] = string(data)
	}
	return v
}

// redactedChange is c with a wrap source's secret values redacted: a plan is
// a file a person keeps and passes on, and a publish from it drafts the same
// files.
func redactedChange(c block.Change) block.Change {
	if c.Start == nil || c.Start.Wrap == nil {
		return c
	}
	w := *c.Start.Wrap
	choices := make([]wrapgen.Choice, len(w.Choices))
	for i, x := range w.Choices {
		choices[i] = wrapgen.Choice{Path: x.Path, Tier: x.Tier, Minimum: x.Minimum, Maximum: x.Maximum, Enum: x.Enum, Sensitive: x.Sensitive}
	}
	r := wrapgen.Redacted(wrapgen.Source{Kind: w.Kind, Name: w.Name, Namespace: w.Namespace, Chart: w.Chart, ChartVersion: w.ChartVersion,
		Repository: w.Repository, Values: w.Values, Objects: w.Objects}, choices)
	w.Values, w.Objects = r.Values, r.Objects
	start := *c.Start
	start.Wrap = &w
	c.Start = &start
	return c
}
