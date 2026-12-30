package app

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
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
	// Prerequisites are what a service's blocks need that Pacto does not
	// make (pkg/prereq); each is a note too.
	Prerequisites []prereq.Finding `json:"prerequisites,omitempty"`
	// Resolves are the published head's prerequisites this plan no longer
	// has: what the change resolves.
	Resolves []prereq.Finding `json:"resolves,omitempty"`
	// Destroys are the data stores a removal of a service deletes.
	Destroys     []block.Destroyed `json:"destroys,omitempty"`
	Impact       []block.Affected  `json:"impact,omitempty"`
	IntentDigest string            `json:"intentDigest,omitempty"`
	// Covers are the revisions a vulnerability exception's record covers.
	Covers []string `json:"covers,omitempty"`
	// Render is the objects the draft writes at its defaults, every secret
	// value scrubbed.
	Render   []block.Object    `json:"render,omitempty"`
	Refusals []refusal.Refusal `json:"refusals,omitempty"`
	// Estimate is the monthly estimate the budget rule judged the plan by.
	Estimate *block.Estimate `json:"estimate,omitempty"`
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
	// Agent is Command as an agent runs it (refusal.AgentStep): a draft
	// signed by its own key, never a person's login (unified audit R6-17).
	Agent string `json:"agent,omitempty"`
	Why   string `json:"why"`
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
	steps := []BlockPlanStep{{Tool: "pacto_block_publish", Arguments: args(false), Command: refusal.PersonPublishCommand, Agent: refusal.AgentPublishCommand,
		Why: "publish it: a person runs command over plan.json (pacto block plan -o json, or this answer's kind, name, change and intentDigest); an agent runs agent or the tool, which writes a draft the person accepts"}}
	if len(p.NeedsPerson) > 0 { // the step is the person's (unified audit U49)
		steps[0].Why = "only a person publishes it (" + strings.Join(codeStrings(p.NeedsPerson), ", ") + ", the notes say where and why): save this answer's plan as plan.json and the person runs the command; " +
			"an agent's pacto_block_publish or agent command keeps the plan as a draft for them: " + refusal.HandToPerson
		return steps
	}
	if block.Previewable(p.Change) {
		preview := "pacto block preview --plan plan.json --values '" + block.PreviewValuesJSON + "'"
		steps = append(steps, BlockPlanStep{Tool: "pacto_block_publish", Arguments: args(true), Command: preview, Agent: refusal.AgentStep(preview),
			Why: "or try it first in a temporary environment (preview takes offering, values and ttl_minutes); publishing still follows"})
	}
	return steps
}

// FillNext is steps with the caller's state (refusal.Next.Fill, unified
// audit R8-32): the plan file it saved and the pending draft that holds the
// plan, so the next step a CLI footer, a saved plan file and an MCP answer
// name is one command the caller can run now.
func FillNext(steps []BlockPlanStep, n refusal.Next) []BlockPlanStep {
	out := slices.Clone(steps)
	for i, s := range out {
		out[i].Command, out[i].Why = n.Fill(s.Command), n.Fill(s.Why)
		if s.Agent != "" {
			out[i].Agent = refusal.AgentStep(out[i].Command)
		}
	}
	return out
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
	p = ShownPlan(p)
	v := BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: redactedChange(p.Change), Declarations: string(p.Declarations), NeedsPerson: p.NeedsPerson,
		Notes: p.Notes, Prerequisites: p.Prerequisites, Resolves: p.Resolves, Destroys: p.Destroys, Impact: p.Impact, IntentDigest: p.IntentDigest, Covers: p.Covers, Render: p.Render, Refusals: p.Refusals, Estimate: p.Estimate, Grade: p.Grade(), GradeWhy: p.GradeWhy(), Detail: p.Detail,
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

// ShownPlan is p as every surface renders it, the one output gate of a
// plan (unified audit R13-33, RC80): a refused plan shows its declarations
// and its refusals only, never a note, a code that needs a person, a
// consumer it reaches, its render, its grade or a command to publish it,
// since nothing of it is published. An unrefused plan is p.
func ShownPlan(p block.Plan) block.Plan {
	if len(p.Refusals) == 0 {
		return p
	}
	p.NeedsPerson, p.Notes, p.Impact, p.Render, p.Gates, p.IntentDigest = nil, nil, nil, nil, nil, ""
	p.Diff = diff.Result{}
	if _, ok := p.Detail.(interface{ AtRegistry(string) any }); ok {
		p.Detail = nil // an edit's impact detail names the consumers it reaches
	}
	return p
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

// BlockView is a block as pacto block list and get print it and as
// pacto_block_list and pacto_block_get answer it: one shape on both
// surfaces (unified audit R6-38, RC19).
type BlockView struct {
	Kind   block.Kind   `json:"kind" doc:"The block kind: service, offering, interface, adapter, producer, golden-path or a whole-document kind"`
	Name   string       `json:"name" doc:"The name consumers know the block by"`
	Ref    string       `json:"ref" doc:"Its published reference, pinned to a digest once resolved"`
	Origin block.Origin `json:"origin,omitempty" doc:"Where its draft came from: authored, inferred, wrapped, catalog or imported"`
	Signer string       `json:"signer,omitempty" doc:"Who signed the published block"`
	// Catalog, Publisher, Trust and Verdict say, for a catalog entry, the
	// catalog it is listed in, who signed it, how this installation judges
	// that publisher and the publisher's own suite verdict.
	Catalog   string              `json:"catalog,omitempty" doc:"For a catalog entry, the catalog it is listed in"`
	Publisher string              `json:"publisher,omitempty" doc:"For a catalog entry, who signed it"`
	Trust     string              `json:"trust,omitempty" doc:"For a catalog entry, how this installation judges its publisher"`
	Verdict   string              `json:"publisherVerdict,omitempty" doc:"For a catalog entry, the publisher's own suite verdict"`
	Params    map[string]any      `json:"params,omitempty" doc:"Its closed parameter schema, tiers included"`
	Produces  []block.Output      `json:"produces,omitempty" doc:"What it produces: interfaces, capabilities and connection keys"`
	Requires  []block.Requirement `json:"requires,omitempty" doc:"What it needs from elsewhere: dependencies, external systems, provider configurations, producers and slots"`
	Setup     []string            `json:"setup,omitempty" doc:"The setup providers its external requirements have steps for"`
	// Values is a settings, agent access or placement declaration's values.
	Values map[string]any `json:"values,omitempty" doc:"A whole-document kind's declaration as values"`
	// InputSchema is the JSON Schema of the values a consumer gives the
	// block, with every sensitive value a Secret reference.
	InputSchema json.RawMessage `json:"inputSchema,omitempty" doc:"The JSON Schema of the values a consumer sends, every sensitive value a Secret reference"`
	// InputSlots are the fields of InputSchema that name another block.
	InputSlots []schemax.Slot `json:"inputSlots,omitempty" doc:"Input schema fields that name another block"`
	// Needs and Serves are, on a get's summary, the needs of the block's
	// schema and the names its interface serves (block.Kernel.Summary).
	Needs  []block.Need              `json:"needs,omitempty" doc:"The offerings its configuration schema needs another block to provide, each at the field it is set"`
	Serves []contract.InterfaceServe `json:"serves,omitempty" doc:"The names its interface serves (its own, or the interface the offering implements) that a consumer reaches"`
	// Rows are what it needs and serves in the words its card says
	// (block.Kernel.Summary).
	Rows []string `json:"rows,omitempty" doc:"What it needs and serves, in the words its card says"`
	// Cost is, on a get's summary, what an instance costs per environment
	// (block.Kernel.Summary).
	Cost map[string]producer.CostSummary `json:"cost,omitempty" doc:"Per environment (* for every environment no override names), where an instance runs, whether it fits a free tier and each class's price"`
}

// WithSummary is v with its block's summary (block.Kernel.Summary).
func (v BlockView) WithSummary(s block.Summary) BlockView {
	v.Needs, v.Serves, v.Rows, v.Cost = s.Needs, s.Serves, s.Rows, s.Cost
	return v
}

// BlockRow is b as a listing answers it: no parameters, which a get reads.
func BlockRow(b block.Block) BlockView {
	p := b.Provenance
	return BlockView{Kind: b.Kind, Name: b.Name, Ref: b.Ref.String(), Origin: p.Origin, Signer: p.Signer,
		Catalog: p.Catalog, Publisher: p.Publisher, Trust: p.Trust, Verdict: p.Verdict, Produces: b.Produces, Requires: b.Requires, Values: b.Values()}
}

// BlockDetail is b as a get answers it on both surfaces: its row with its
// parameters, their input schema and the setup providers. The bare name of
// a whole-document kind answers that kind's schema this way, as the help
// of pacto block get says.
func BlockDetail(b block.Block, setup []string) BlockView {
	v := BlockRow(b)
	v.Params, v.Setup = b.Params, setup
	if len(b.Params) > 0 {
		v.InputSchema = block.InputSchema(b)
		var doc map[string]any
		_ = json.Unmarshal(v.InputSchema, &doc) // InputSchema is a JSON object
		v.InputSlots = schemax.Slots(doc)
	}
	return v
}
