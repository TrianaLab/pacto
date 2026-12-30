package mcp

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/tasks"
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
		c.Required, c.When = false, strings.TrimPrefix(cond+"; ", "; ")+"this server does not serve it: "+whereServed(name)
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

// merged is p's flow with each step that calls nothing joined to the step
// before it (the first one's to the step after it), so every numbered step
// carries a call and _meta numbers them without a gap (cold test r3 C14).
func (p flowPrompt) merged(args map[string]string, s served) []flowStep {
	var out []flowStep
	lead := ""
	for _, f := range p.flow(args, s) {
		switch {
		case len(f.calls) > 0:
			f.text = strings.TrimSpace(lead + " " + f.text)
			lead = ""
			out = append(out, f)
		case len(out) > 0:
			out[len(out)-1].text += " " + f.text
		default:
			lead += f.text
		}
	}
	return out
}

// text is the text of p's steps.
func (p flowPrompt) text(args map[string]string, s served) []string {
	if p.flow == nil {
		return p.steps(args, s)
	}
	fs := p.merged(args, s)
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
	for i, f := range p.merged(args, s) {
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
	{&mcpsdk.Prompt{Name: "pacto_add_to_service", Title: "Add an offering to a service",
		Description: "Give a service infrastructure through one or more offerings: find them, add them to the contract with tunable parameters only and stop once a person accepts the draft; only when the person asked for a running change, promote the new revision, plan the provision and propose it unless a gate fails. A person decides what stays Unknown. " +
			"It reads the fleet (pacto mcp --fleet) and plans through delivery (pacto mcp --delivery), or the dashboard /mcp that serves both; each step names where its tool is served when this server does not serve it.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service that needs the infrastructure", Required: true},
			{Name: "offering", Description: "The offerings to use, comma-separated, when you know them"},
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
	{&mcpsdk.Prompt{Name: "pacto_offer_block", Title: "Offer a block to teams",
		Description: "Offer a block to other teams as an offering and set the values the platform owns, one planned draft a person publishes."}, nil,
		taskSteps("Offer to teams", "Set an offering's platform values")},
	{&mcpsdk.Prompt{Name: "pacto_compose_stack", Title: "Compose several offerings in one service",
		Description: "Give one service several offerings in one change, one configuration reference each, one planned draft a person publishes."}, nil,
		taskSteps("Compose several offerings in one service")},
	{&mcpsdk.Prompt{Name: "pacto_set_up_path", Title: "Set up the path to production",
		Description: "Set up the path a change takes to production: an environment from an offering, the offerings each environment makes available, the gates of a promotion step and the Stages, each a planned draft a person publishes."}, nil,
		taskSteps("Add an environment from an offering", "Make an offering available in an environment", "Add a gate to a promotion step", "Change a Stage")},
}

// taskSteps is a flow of the tasks whose names start with names, in order:
// each step is its task's MCP call and caveat from the one task registry
// (tasks.Build), so no prompt types a call by hand.
func taskSteps(names ...string) func(map[string]string, served) []flowStep {
	return func(_ map[string]string, s served) []flowStep {
		steps := []flowStep{say(block.RuleTwoPeople)}
		for _, n := range names {
			for _, t := range tasks.Build() {
				if strings.HasPrefix(t.Name, n) {
					text := t.Name + ": call " + t.MCP + "."
					if c := t.CaveatFor(true); c != "" {
						text += " Note: " + c + "."
					}
					steps = append(steps, s.do(text, t.Tool))
					break
				}
			}
		}
		return steps
	}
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
			if line := restartLine(s); line != "" {
				text += "\n\n" + line
			}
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

// step is text; when s does not serve the propose tool it names, followed
// by the command the person runs instead (cold test r2 B8). Every other
// unserved tool is a listed stub that answers where it runs, and the
// prompt's restart line says so once.
func (s served) step(text string, names ...string) string {
	for _, n := range names {
		if !s(n) && n == "pacto_delivery_operation_propose" {
			text += " Without " + n + ", hand the person the command " + proposeCommand + "."
		}
	}
	return text
}

// proposeCommand is what a person runs to propose the plan an agent made.
const proposeCommand = "pacto delivery propose --stage <the plan's Stage> --type <the plan's type> --to <the plan's to> --reason <the plan's reason> " +
	"--intent-digest <the plan's intentDigest> --on-behalf-of <their Kubernetes username>"

// serverFor is the pacto mcp that serves name.
func serverFor(name string) string {
	switch {
	case strings.HasPrefix(name, "pacto_delivery_"):
		return tasks.RestartCommand("<registry>") // the one restart command initialize and every prompt name (unified audit U53)
	case strings.HasPrefix(name, changesURI):
		return "pacto mcp --fleet over a live source (a cluster, an Evidence Server or a registry)"
	case name == "pacto_publish" || name == "pacto_publish_plan":
		return "pacto mcp --publish"
	case name == "pacto_block_drafts" || name == "pacto_block_withdraw":
		return "pacto mcp --registry <registry> over stdio, or pacto mcp --transport http --fleet --drafts-registry <registry>"
	case name == "pacto_catalog_revision":
		return "pacto mcp --root <contract root>"
	case name == "pacto_bundle_notes":
		return "pacto mcp <bundle-ref>"
	case name == "pacto_edit" || name == "pacto_check" || strings.HasPrefix(name, "pacto_block_"):
		return "pacto mcp --transport stdio"
	}
	return tasks.RestartCommand("<registry>") + " (add --k8s to read what the cluster runs)"
}

// whereServed says how to reach a server that serves name.
func whereServed(name string) string {
	switch {
	case name == "pacto_delivery_operation_propose":
		return serverFor(name) + " serves it only when the apiserver says the caller is an agent; otherwise hand the person the command " + proposeCommand
	case strings.HasPrefix(name, changesURI):
		return "connect to the dashboard /mcp or start " + serverFor(name)
	case name == "pacto_edit" || name == "pacto_check":
		return "start " + serverFor(name) + " beside the contract files"
	case strings.HasPrefix(name, "pacto_block_") && name != "pacto_block_drafts" && name != "pacto_block_withdraw":
		return "start " + serverFor(name)
	}
	return tasks.AskRestart + serverFor(name) + ", or connect you to the dashboard's /mcp"
}

// arg is a prompt argument, or a placeholder naming it.
func arg(args map[string]string, name string) string {
	return cmp.Or(args[name], "<"+name+">")
}

// Conditions of pacto_add_to_service's steps that one agent turn may
// not meet: the offering may already be in the contract, on a draft server
// the provision waits for a person to publish the draft, and a server with
// both edit paths takes the plan only when the agent holds no checkout.
const (
	notDeclared = "the contract does not already use the offering"
	published   = "the revision that uses the offering is published"
	// running is the one stopping rule block.RuleDeliver states: past the draft only when the person asked for it
	running    = published + " and the person asked for a running change"
	noCheckout = "you hold no checkout of the service"
	checkout   = "you hold a checkout of the service"
	afterEdit  = "after pacto_edit on a local folder"
	tryFirst   = "you hold no checkout and the person wants to try the change before it publishes"
	needParams = "you need an offering's parameters, enums or defaults"
	// noneConsumable is when the find-offerings step reads the catalog
	// itself: the fleet lists no consumable offering.
	noneConsumable = "pacto_fleet_entities lists no consumable offering, or cannot judge acceptance (" + fleet.LimitationOfferingAcceptanceUnknown + ")"
)

// tunableOnly is what every edit step of pacto_add_to_service says
// of an offering's values: the one tier rule the examples state.
const tunableOnly = "Values marked x-pacto-tier contract are set once for every environment and tunable ones may also differ per environment; never invent a value with no default and no enum. "

// several is what the create flow says of more than one offering.
const several = "Several offerings go in one change; put one on another with edit.attach [{attachable, target}], such as a backup on its database. " + block.RulesWhereMCP + " "

func createInfrastructureSteps(args map[string]string, s served) []flowStep {
	svc := arg(args, "service")
	steps := []flowStep{say(block.RuleTwoPeople), findOfferingsStep(args["offering"], s)}
	planEdit := "pacto_block_plan with kind service, name " + svc + " and edit {add_configuration_refs: [{name, ref, values}]} with each offering's ref " +
		"(environment values with set_environment_values)"
	deliver := strings.ReplaceAll(block.RuleDeliver, "<name>", svc)
	if !s("pacto_edit") && s("pacto_block_plan") {
		steps = append(steps, s.do("Add the offerings to the published contract of "+svc+" as a draft: call "+planEdit+". "+tunableOnly+several+
			"The plan checks the edit, names who it affects and stores a draft a person publishes in the dashboard or with pacto block publish; "+
			"accepting it publishes the revision, so no pacto publish follows. Fill each slot the plan returns, with the call in its next field. Skip this step when the contract already uses the offerings. "+deliver,
			"pacto_block_plan").onlyWhen(notDeclared))
		for _, f := range append([]flowStep{promoteStep(s)}, provisionSteps(s)...) {
			steps = append(steps, f.onlyWhen(running))
		}
		return steps
	}
	edit := s.do("With a checkout of "+svc+", add the offerings with pacto_edit in the service's folder. "+tunableOnly+several+
		"A person without a stdio server copies the snippet into pacto.yaml. Skip this step when the contract already uses the offerings.", "pacto_edit").onlyWhen(notDeclared)
	edit = edit.callsWhen(s, "pacto_impact", afterEdit)
	edit.text += " " + block.RuleImpact[strings.Index(block.RuleImpact, "After "):]
	edit = edit.callsWhen(s, "pacto_check", checkout)
	edit.text += " Then check the contract with pacto_check until it reports valid."
	if s("pacto_block_plan") {
		edit.text += " With no checkout, call " + planEdit + " instead: it checks the edit and names who it affects, so no pacto_check or pacto_impact call follows."
		edit = edit.callsWhen(s, "pacto_block_plan", noCheckout)
	}
	steps = append(steps, edit)
	if s("pacto_block_publish") {
		steps = append(steps, s.do("Preview, with no checkout only (a preview takes the intent_digest pacto_block_plan answers, which a checkout's pacto_edit never makes): before a person publishes, try the plan with pacto_block_publish preview. "+block.RulePreview+" "+block.RulePreviewValues,
			"pacto_block_publish").onlyWhen(tryFirst))
	}
	publish := say("Publish with a checkout: run pacto publish in the folder so a Stage can take the revision. Skip this step when the contract already used the offerings.")
	if s("pacto_publish") {
		publish = s.do("Publish with a checkout: call pacto_publish so a Stage can take the revision. Skip this step when the contract already used the offerings.", "pacto_publish").onlyWhen(notDeclared)
	}
	if s("pacto_block_publish") {
		publish.text += " With no checkout, publish the plan with pacto_block_publish: it writes a draft and the person runs the acceptCommand it answers; " +
			"accepting it publishes the revision, so no pacto publish follows."
		publish = publish.callsWhen(s, "pacto_block_publish", noCheckout)
	}
	publish.text += " " + deliver
	// past the published revision only when the person asked for a running
	// change, as the description and the no-checkout branch say (unified
	// audit R12-36, RC19)
	steps = append(steps, publish)
	for _, f := range append([]flowStep{promoteStep(s)}, provisionSteps(s)...) {
		steps = append(steps, f.onlyWhen(running))
	}
	return steps
}

// findOfferingsStep finds offerings, the comma-separated names the
// person gave (all when none): over the fleet when s serves it, else in
// the registry's organization index.
func findOfferingsStep(offerings string, s served) flowStep {
	f := s.do("Find the offerings: call pacto_block_list with kind offering, consumable true"+eachOf("q", offerings)+". "+
		"Each block's ref is what add_configuration_refs takes.", "pacto_block_list")
	if s("pacto_fleet_entities") {
		f = s.do("Find the offerings: call pacto_fleet_entities with consumable true"+eachOf("text", offerings)+". "+
			"Each row's consumable lists the providers with version, digest, parameters and a snippet. A partial answer means a missing offering is unknown.", "pacto_fleet_entities")
		if s("pacto_block_list") { // cold test r17 C24: an empty consumable list is no dead end
			f.text += " When it lists none, or its limitations say " + fleet.LimitationOfferingAcceptanceUnknown + " (the fleet could not judge who accepted an offering), call " +
				fleet.NoneConsumableNextMCP + " in this same step: it lists every offering the catalog holds, whatever its acceptance, and the plan checks the one you pick."
			f = f.callsWhen(s, "pacto_block_list", noneConsumable)
		}
	}
	if !s("pacto_block_get") {
		f.text += " An installation that imported the starter catalog offers " + block.StarterOfferings + "."
		return f
	}
	f.text += " " + block.RuleOfferings
	return f.callsWhen(s, "pacto_block_get", needParams)
}

// promoteStep moves the published revision onto the Stage: a provision
// plans the revision the Stage runs, never a newer one.
func promoteStep(s served) flowStep {
	return s.do("Promote the new revision onto the Stage, since a provision plans the revision the Stage runs: call pacto_delivery_operation_plan "+
		"with type delivery.pacto.trianalab.io/promote, the Stage and to the new version, then propose it with pacto_delivery_operation_propose. "+
		"A person approves it when floor.human is true. When "+planRefused+", stop and act on the refusal code's next step.",
		"pacto_delivery_operation_plan", "pacto_delivery_operation_propose").stopsWhen(planRefused)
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
		s.do("Confirm and propose: show the person the resources the plan creates, updates, replaces or deletes, its verdicts (the pacto.impact gate names "+
			"the consumers it affects) and, when floor.human is true, the question; a person approves production and destructive provisioning, and you never approve. "+
			"Then propose with pacto_delivery_operation_propose: pass the plan's intent_digest, the same reason, on_behalf_of the person you act for and a correlation_id you keep.",
			"pacto_delivery_operation_propose"),
		s.do("Follow the outcome: subscribe to pacto://changes/delivery; the notice that the operation concluded carries your correlation_id and its outcome. "+
			"Then read each offering's provisioning status (ResourceProvisioned evidence) with pacto_fleet_get {offering}.", changesURI+"delivery", "pacto_fleet_get"),
		say(writePattern),
	}
}

// eachOf narrows a list call by key to each offering of offerings, when
// any is named.
func eachOf(key, offerings string) string {
	if offerings == "" {
		return ""
	}
	return ", once with " + key + " set to each of " + offerings
}

func promoteSteps(args map[string]string, s served) []flowStep {
	svc, stage := arg(args, "service"), arg(args, "stage")
	return []flowStep{
		s.do("Read readiness and what is related: call pacto_fleet_explain with kind service and subject "+svc+". Its readiness says whether a production promote would pass: READINESS_BELOW_MINIMUM refuses it and READINESS_UNKNOWN holds it for a person; act on its fix and missing claims before you propose. Its pending changes and attention say what else may block the promote.",
			"pacto_fleet_explain"),
		s.do("List the versions "+stage+" may take with pacto_delivery_status {view: candidates}.", "pacto_delivery_status"),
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
			"kubectl scale or kubectl delete pod, and follow the write pattern. Operate through Pacto; use the cluster directly only under emergency access.", "pacto_delivery_operation_plan").
			onlyWhen("the fix is an operation, such as a restart, a scale override or a rollback"),
		say("Report with asOf and completeness. In a partial answer a missing relation is unknown, never absent."),
	}
}
