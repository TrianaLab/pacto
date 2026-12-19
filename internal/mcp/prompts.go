package mcp

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// writePattern is the pattern every write prompt states.
const writePattern = "Every write follows one pattern: plan, impact, confirm or sign, result and the outcome by subscription with the correlation id."

// flowPrompt is one prompt and the steps it leads through, given its
// arguments and what the server serves: their text (steps), or, on the
// three flow prompts, the steps with what each calls (flow).
type flowPrompt struct {
	prompt *mcpsdk.Prompt
	steps  func(args map[string]string, s served) []string
	flow   func(args map[string]string, s served) []flowStep
}

// stepsMetaKey is the key of the prompt result's _meta that lists what a
// flow prompt's steps call.
const stepsMetaKey = "pacto/steps"

// flowStep is one step of a flow prompt: its text and what it calls.
type flowStep struct {
	text  string
	calls []stepCall
}

// stepCall is one call a flow prompt's step makes, in the prompt result's
// _meta (stepsMetaKey) in the order of the flow, so a harness scores an
// agent's calls against the published pattern without reading the prose.
// A tool is required when the flow always calls it; one called only on a
// condition, or that this server does not serve, is not, and When says
// why. A resource the step subscribes to is named apart from the tools.
// A harness scores a run against the required tool calls alone, in order,
// with other calls allowed between them: a call one agent turn may not reach
// (after a person publishes a draft, or that the contract already makes
// unnecessary) is conditional, never required.
type stepCall struct {
	Step     int    `json:"step"`
	Tool     string `json:"tool,omitempty"`
	Resource string `json:"resource,omitempty"`
	Required bool   `json:"required"`
	When     string `json:"when,omitempty"`
	// StopWhen ends the flow at this call: no later step is taken.
	StopWhen string `json:"stopWhen,omitempty"`
}

// do is a step that always calls names, saying where each s does not serve
// runs.
func (s served) do(text string, names ...string) flowStep {
	f := flowStep{text: s.step(text, names...)}
	for _, n := range names {
		f.calls = append(f.calls, s.call(n, ""))
	}
	return f
}

// call is a call of name, required unless cond names when it is made or s
// does not serve it.
func (s served) call(name, cond string) stepCall {
	c := stepCall{Required: cond == "", When: cond}
	if strings.HasPrefix(name, changesURI) {
		c.Resource = name
	} else {
		c.Tool = name
	}
	if !s(name) {
		c.Required, c.When = false, "this server does not serve it: "+whereServed(name)
	}
	return c
}

// say is a step that calls nothing.
func say(text string) flowStep { return flowStep{text: text} }

// onlyWhen is f taken only when cond holds: none of its calls is required.
func (f flowStep) onlyWhen(cond string) flowStep {
	for i := range f.calls {
		if f.calls[i].Required {
			f.calls[i].Required, f.calls[i].When = false, cond
		}
	}
	return f
}

// callsWhen is f that also calls tool when cond holds.
func (f flowStep) callsWhen(s served, tool, cond string) flowStep {
	f.text = s.step(f.text, tool)
	f.calls = append(f.calls, s.call(tool, cond))
	return f
}

// stopsWhen is f whose first call ends the flow when cond holds.
func (f flowStep) stopsWhen(cond string) flowStep {
	f.calls[0].StopWhen = cond
	return f
}

// text is the text of p's steps.
func (p flowPrompt) text(args map[string]string, s served) []string {
	if p.flow == nil {
		return p.steps(args, s)
	}
	fs := p.flow(args, s)
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.text
	}
	return out
}

// meta is the _meta of p's result: on a flow prompt, every call of its
// steps in order, each with its step's number; none otherwise.
func (p flowPrompt) meta(args map[string]string, s served) mcpsdk.Meta {
	if p.flow == nil {
		return nil
	}
	calls := []stepCall{}
	for i, f := range p.flow(args, s) {
		for _, c := range f.calls {
			c.Step = i + 1
			calls = append(calls, c)
		}
	}
	return mcpsdk.Meta{stepsMetaKey: calls}
}

// flowPrompts lead an agent through the three common flows and the shared
// agent prompts. They are text over Pacto's own tools and call nothing
// themselves.
var flowPrompts = []flowPrompt{
	{&mcpsdk.Prompt{Name: "pacto_create_infrastructure", Title: "Create infrastructure from an offering",
		Description: "Give a service infrastructure through a platform offering: find the offering, add it to the contract with tunable parameters only, plan the provision and propose it unless a gate fails; a person decides what stays Unknown. " +
			"It reads the fleet (pacto mcp --fleet) and plans through delivery (pacto mcp --delivery), or the dashboard /mcp that serves both; each step names where its tool is served when this server does not serve it.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service that needs the infrastructure", Required: true},
			{Name: "offering", Description: "The offering to use, when you know it"},
		}}, nil, createInfrastructureSteps},
	{&mcpsdk.Prompt{Name: "pacto_promote", Title: "Promote through a Stage",
		Description: "Promote a service's version on a Stage: read its readiness, plan the promote, name the consumers it affects, propose it and follow the outcome.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service to promote", Required: true},
			{Name: "stage", Description: "The Stage to promote it on", Required: true},
		}}, nil, promoteSteps},
	{&mcpsdk.Prompt{Name: "pacto_investigate", Title: "Investigate a problem",
		Description: "Investigate a problem: start at the attention list, drill in to the revision, change or evidence that raised it and drill out to the consumers it affects.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service to investigate"},
			{Name: "attention_code", Description: "The attention code to investigate, such as one pacto_fleet_attention lists"},
		}}, nil, investigateSteps},
	fixProblemPrompt, fixAllPrompt, prepareDecisionPrompt,
}

// registerPrompts adds the flow prompts. Each names only the tools server
// serves, or says where a step runs.
func registerPrompts(server *mcpsdk.Server) {
	for _, p := range flowPrompts {
		server.AddPrompt(p.prompt, func(ctx context.Context, req *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
			if err := checkPromptArgs(p, req.Params.Arguments); err != nil {
				return nil, err
			}
			s := servedNames(ctx, server)
			text := promptText(p.prompt.Title, p.text(req.Params.Arguments, s))
			return &mcpsdk.GetPromptResult{Meta: p.meta(req.Params.Arguments, s), Description: p.prompt.Description,
				Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: text}}}}, nil
		})
	}
}

// promptText numbers steps under title.
func promptText(title string, steps []string) string {
	var b strings.Builder
	b.WriteString(title + "\n")
	for i, s := range steps {
		fmt.Fprintf(&b, "\n%d. %s", i+1, s)
	}
	return b.String()
}

// step is text, followed by where each name s does not serve runs.
func (s served) step(text string, names ...string) string {
	for _, n := range names {
		if !s(n) {
			text += " This server does not serve " + n + ": " + whereServed(n) + "."
		}
	}
	return text
}

// whereServed says how to reach a server that serves name.
func whereServed(name string) string {
	switch {
	case strings.HasPrefix(name, "pacto_delivery_"):
		return "connect to the dashboard /mcp or start pacto mcp --delivery"
	case strings.HasPrefix(name, changesURI):
		return "connect to the dashboard /mcp or start pacto mcp --fleet over a live source (a cluster, an Evidence Server or a registry)"
	case name == "pacto_block_drafts" || name == "pacto_block_withdraw":
		return "connect to the dashboard /mcp or start pacto mcp --fleet --transport http --drafts-registry <registry>"
	case name == "pacto_edit" || name == "pacto_check" || strings.HasPrefix(name, "pacto_block_"):
		return "start pacto mcp --transport stdio beside the contract files"
	case strings.HasPrefix(name, "pacto_publish"):
		return "start pacto mcp --publish"
	}
	return "start pacto mcp --fleet"
}

// arg is a prompt argument, or a placeholder naming it.
func arg(args map[string]string, name string) string {
	return cmp.Or(args[name], "<"+name+">")
}

// Conditions of pacto_create_infrastructure's steps that one agent turn may
// not meet: the offering may already be in the contract, and on a draft
// server the provision waits for a person to publish the draft.
const (
	notDeclared = "the contract does not already use the offering"
	published   = "the revision that uses the offering is published"
)

func createInfrastructureSteps(args map[string]string, s served) []flowStep {
	svc := arg(args, "service")
	steps := []flowStep{
		s.do("Find the offering: call pacto_fleet_entities with consumable true"+textFilter(args["offering"])+". "+
			"Each row's consumable lists the providers with version, digest, parameters and a snippet. A partial answer means a missing offering is unknown.", "pacto_fleet_entities"),
	}
	if !s("pacto_edit") && s("pacto_block_plan") {
		steps = append(steps, s.do("Add the offering to the published contract of "+svc+" as a draft: call pacto_block_plan with kind service, name "+svc+
			" and edit {add_configuration_refs: [{name, ref, configuration, values}]} from the row's snippet (environment values with set_environment_values). "+
			"Set only the parameters the offering schema marks x-pacto-tier: tunable; contract-tier values come from the offering and you never set them. "+
			"The plan checks the edit, names who it affects and stores a draft a person publishes; plan the provision once the new revision is published. "+
			"Fill each slot the plan returns, with the call in its next field. "+
			"Skip this step when the contract already uses the offering.", "pacto_block_plan").onlyWhen(notDeclared))
		for _, f := range provisionSteps(s) {
			steps = append(steps, f.onlyWhen(published))
		}
		return steps
	}
	return append(append(steps,
		s.do("Add the offering to the contract of "+svc+" with pacto_edit, from the row's snippet. Set only the parameters the offering schema marks "+
			"x-pacto-tier: tunable; contract-tier values come from the offering and you never set them. A person without a stdio server copies the snippet into pacto.yaml. "+
			"Skip this step when the contract already uses the offering.", "pacto_edit").onlyWhen(notDeclared),
		s.do("Check the contract with pacto_check until it reports valid.", "pacto_check")),
		provisionSteps(s)...)
}

// planRefused is when a provision or promote plan stops the flow. An
// Unknown verdict does not stop it: it never counts as Pass, so the plan is
// Held and a person decides once it is proposed (heldOnUnknown).
const planRefused = "predicted reads Rejected or Waits, or a verdict reads Fail"

// heldOnUnknown is what an agent does with a plan a verdict leaves Unknown.
const heldOnUnknown = "A verdict that reads Unknown never counts as Pass: the plan is Held for floor.decision, so propose it and a person decides; tell them which verdict is Unknown and why."

// provisionSteps plan, confirm, propose and follow the provision.
func provisionSteps(s served) []flowStep {
	return []flowStep{
		s.do("Plan the provision: call pacto_delivery_operation_plan with type delivery.pacto.trianalab.io/provision and the Stage. "+
			"Proceed when predicted reads Proceeds or Held and no entry in verdicts (the gates pacto.provisionTarget, pacto.offering, pacto.parameters, "+
			"pacto.impact and pacto.destructive) reads Fail. "+heldOnUnknown+" When "+planRefused+", stop and act on the "+
			"refusal code's next step; pacto_delivery_refusals lists refused provisions with every code and next.", "pacto_delivery_operation_plan").
			callsWhen(s, "pacto_delivery_refusals", planRefused).stopsWhen(planRefused),
		s.do("To tell the person which consumers the change affects, call pacto_impact. It is context for your summary; the plan's verdicts decide.", "pacto_impact"),
		say("Confirm: show the person the resources the plan creates, updates, replaces or deletes, its verdicts and, when floor.human is true, the question. " +
			"A person approves production and destructive provisioning; you never approve."),
		s.do("Propose with pacto_delivery_operation_propose: pass the plan's intent_digest, the same reason, on_behalf_of the person you act for and a correlation_id you keep.",
			"pacto_delivery_operation_propose"),
		s.do("Follow the outcome: subscribe to pacto://changes/delivery; the notice that the operation concluded carries your correlation_id and its outcome. "+
			"Then read the offering use's provisioning status (ResourceProvisioned evidence) on pacto_fleet_entity.", changesURI+"delivery", "pacto_fleet_entity"),
		say(writePattern),
	}
}

// textFilter narrows an entities call to offering, when one is named.
func textFilter(offering string) string {
	if offering == "" {
		return ""
	}
	return " and text " + offering
}

func promoteSteps(args map[string]string, s served) []flowStep {
	svc, stage := arg(args, "service"), arg(args, "stage")
	return []flowStep{
		s.do("Read readiness and what is related: call pacto_fleet_explain with kind service and subject "+svc+". Its readiness says whether a production promote would pass: READINESS_BELOW_MINIMUM refuses it and READINESS_UNKNOWN holds it for a person; act on its fix and missing claims before you propose. Its pending changes and attention say what else may block the promote.",
			"pacto_fleet_explain"),
		s.do("List the versions "+stage+" may take with pacto_delivery_candidates.", "pacto_delivery_candidates"),
		s.do("Plan: call pacto_delivery_operation_plan with stage "+stage+" and to. Read predicted, verdicts and floor. "+heldOnUnknown+" When "+planRefused+", stop and act on the refusal code's next step.",
			"pacto_delivery_operation_plan").stopsWhen(planRefused),
		s.do("Impact: call pacto_impact from the running revision to the new one to name the consumers the change affects.", "pacto_impact"),
		say("Confirm: show the person the plan. When floor.human is true a person answers its question; you never approve."),
		s.do("Propose with pacto_delivery_operation_propose: pass the plan's intent_digest, the same reason, on_behalf_of the person you act for and a correlation_id you keep.",
			"pacto_delivery_operation_propose"),
		s.do("Follow the outcome: subscribe to pacto://changes/delivery; the notice that the operation concluded carries your correlation_id. Read it back with pacto_delivery_get.",
			changesURI+"delivery", "pacto_delivery_get"),
		say(writePattern),
	}
}

// drillOutNamesImpact is when the investigate flow runs pacto_impact.
const drillOutNamesImpact = "the drill out names a pacto_impact call"

func investigateSteps(args map[string]string, s served) []flowStep {
	start := "Start at pacto_fleet_attention"
	if svc := args["service"]; svc != "" {
		start += " with service " + svc
	}
	if code := args["attention_code"]; code != "" {
		start += " and keep the items with code " + code
	}
	return []flowStep{
		s.do(start+". Items come most severe first, each with its source and when it was observed.", "pacto_fleet_attention"),
		s.do("Drill in: call pacto_fleet_explain on the item's entity. Each attention item's drill in names the revision, the change or the evidence source that raised it.",
			"pacto_fleet_explain"),
		s.do("Drill out: the item's drill out lists the direct consumers with their range verdict and, where this server serves it, the exact pacto_impact call; run it to see every affected consumer. "+
			"When the drill out lists no consumers and names no pacto_impact call, skip this call.", "pacto_impact").onlyWhen(drillOutNamesImpact),
		s.do("When the fix is an operation (a restart, a scale override, a rollback), plan it with pacto_delivery_operation_plan instead of kubectl rollout restart, "+
			"kubectl scale or kubectl delete pod, and follow the write pattern. Operate through Pacto; use the cluster directly only for break-glass.", "pacto_delivery_operation_plan").
			onlyWhen("the fix is an operation, such as a restart, a scale override or a rollback"),
		say("Report with asOf and completeness. In a partial answer a missing relation is unknown, never absent."),
	}
}
