package app

import (
	"encoding/json"
	"strings"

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
	// Grade is how the declarations grade against the block's head, and
	// GradeWhy the changes that give it.
	Grade    string   `json:"grade,omitempty"`
	GradeWhy []string `json:"gradeWhy,omitempty"`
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
	// Next is what follows a plan that holds an intent digest and needs
	// no person (BlockPlanNext).
	Next []BlockPlanStep `json:"next,omitempty"`
}

// BlockPlanStep is one step after a plan, the same on every surface: the
// MCP call an agent makes, the command a person runs and why.
type BlockPlanStep struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	Command   string         `json:"command"`
	Why       string         `json:"why"`
}

// BlockPlanNext is what follows plan p: publish it, and, for a change a
// preview runs (block.Previewable), try it in a preview first (cold test r11, lane agent). None for a plan with
// no intent digest or one that needs a person, whose next step is the
// decision it prepares.
func BlockPlanNext(p block.Plan) []BlockPlanStep {
	if p.IntentDigest == "" {
		return nil
	}
	args := func(preview bool) map[string]any {
		a := map[string]any{"intent_digest": p.IntentDigest, "on_behalf_of": "<ask the person>"}
		if preview {
			var values map[string]any
			_ = json.Unmarshal([]byte(block.PreviewValuesJSON), &values) // a constant JSON object
			a["preview"] = map[string]any{"values": values}
		}
		return a
	}
	steps := []BlockPlanStep{{Tool: "pacto_block_publish", Arguments: args(false), Command: "pacto block publish --plan plan.json",
		Why: "publish it: a person runs the command over plan.json, which pacto block plan -o json > plan.json writes (from an MCP answer, save its kind, name, change and intentDigest as plan.json); an agent writes a draft the person accepts"}}
	if len(p.NeedsPerson) > 0 { // the step is the person's (unified audit U49)
		steps[0].Why = "only a person publishes it (" + strings.Join(codeStrings(p.NeedsPerson), ", ") + ", the notes say where and why): save this answer's plan as plan.json and the person runs the command; " +
			"an agent's pacto_block_publish writes nothing and keeps the plan for them"
		return steps
	}
	if block.Previewable(p.Change) {
		steps = append(steps, BlockPlanStep{Tool: "pacto_block_publish", Arguments: args(true), Command: "pacto block preview --plan plan.json --values '" + block.PreviewValuesJSON + "'",
			Why: "or try it first in a temporary environment (preview takes offering, values and ttl_minutes); publishing still follows"})
	}
	return steps
}

// codeStrings is codes as strings.
func codeStrings(codes []refusal.Code) []string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = string(c)
	}
	return out
}

// BlockPlanView is p as every surface shows it, with the engine's own plan
// seen recorded (none when seen is nil) and a wrap source's secret values
// redacted from its change.
func BlockPlanView(p block.Plan, seen *BlockSeen) BlockPlanDoc {
	v := BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: redactedChange(p.Change), Declarations: string(p.Declarations), NeedsPerson: p.NeedsPerson,
		Notes: p.Notes, Impact: p.Impact, IntentDigest: p.IntentDigest, Render: p.Render, Refusals: p.Refusals, Grade: p.Grade(), GradeWhy: p.GradeWhy(), Detail: p.Detail,
		RemoveParts: p.RemoveParts, Parts: p.Parts, Slots: p.Slots, Next: BlockPlanNext(p)}
	if seen != nil {
		v.Declare, v.Accept, v.Environment = seen.DeclarePlan, seen.AcceptPlan, seen.Environment
		// An engine plan refused before it planned a version is no plan:
		// it is left out, never printed as empty fields (cold test r12).
		if dp := v.Declare; dp != nil && dp.Version == "" && dp.IntentDigest == "" {
			v.Declare = nil
		}
		if ap := v.Accept; ap != nil && ap.Version == "" && ap.IntentDigest == "" {
			v.Accept = nil
		}
		if v.Declare != nil {
			v.PullRequest = v.Declare.PullRequest
		}
	}
	if len(p.Refusals) > 0 {
		v.IntentDigest, v.Next = "", nil // a refused plan names nothing to publish (cold test r13 B2)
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
