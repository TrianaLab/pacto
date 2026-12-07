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
// arguments and what the server serves.
type flowPrompt struct {
	prompt *mcpsdk.Prompt
	steps  func(args map[string]string, s served) []string
}

// flowPrompts lead an agent through the three common flows and the shared
// agent prompts. They are text over Pacto's own tools and call nothing
// themselves.
var flowPrompts = []flowPrompt{
	{&mcpsdk.Prompt{Name: "pacto_create_infrastructure", Title: "Create infrastructure from an offering",
		Description: "Give a service infrastructure through a platform offering: find the offering, add it to the contract with tunable parameters only, plan the provision and proceed only when its gates pass.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service that needs the infrastructure", Required: true},
			{Name: "offering", Description: "The offering to use, when you know it"},
		}}, createInfrastructureSteps},
	{&mcpsdk.Prompt{Name: "pacto_promote", Title: "Promote through a Stage",
		Description: "Promote a service's version on a Stage: read its readiness, plan the promote, name the consumers it affects, propose it and follow the outcome.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service to promote", Required: true},
			{Name: "stage", Description: "The Stage to promote it on", Required: true},
		}}, promoteSteps},
	{&mcpsdk.Prompt{Name: "pacto_investigate", Title: "Investigate a problem",
		Description: "Investigate a problem: start at the attention list, drill in to the revision, change or evidence that raised it and drill out to the consumers it affects.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "service", Description: "The service to investigate"},
			{Name: "attention_code", Description: "The attention code to investigate, such as one pacto_fleet_attention lists"},
		}}, investigateSteps},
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
			text := promptText(p.prompt.Title, p.steps(req.Params.Arguments, servedNames(ctx, server)))
			return &mcpsdk.GetPromptResult{Description: p.prompt.Description,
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
	case name == "pacto_edit" || name == "pacto_check":
		return "start pacto mcp --transport stdio beside the contract files"
	}
	return "start pacto mcp --fleet"
}

// arg is a prompt argument, or a placeholder naming it.
func arg(args map[string]string, name string) string {
	return cmp.Or(args[name], "<"+name+">")
}

func createInfrastructureSteps(args map[string]string, s served) []string {
	svc := arg(args, "service")
	return append([]string{
		s.step("Find the offering: call pacto_fleet_entities with consumable true"+textFilter(args["offering"])+". "+
			"Each row's consumable lists the providers with version, digest, parameters and a snippet. A partial answer means a missing offering is unknown.", "pacto_fleet_entities"),
	}, append(addOfferingSteps(svc, s), provisionSteps(s)...)...)
}

// addOfferingSteps add the offering to svc's contract: with pacto_edit on
// the folder beside a stdio server, else as a draft of the published
// service a person publishes, on a server that plans service drafts.
func addOfferingSteps(svc string, s served) []string {
	if !s("pacto_edit") && s("pacto_block_plan") {
		return []string{"Add the offering to the published contract of " + svc + " as a draft: call pacto_block_plan with kind service, name " + svc +
			" and edit {add_configuration_refs: [{name, ref, configuration, values}]} from the row's snippet (environment values with set_environment_values). " +
			"Set only the parameters the offering schema marks x-pacto-tier: tunable; contract-tier values come from the offering and you never set them. " +
			"The plan checks the edit, names who it affects and stores a draft a person publishes; plan the provision once the new revision is published."}
	}
	return []string{
		s.step("Add the offering to the contract of "+svc+" with pacto_edit, from the row's snippet. Set only the parameters the offering schema marks "+
			"x-pacto-tier: tunable; contract-tier values come from the offering and you never set them. A person without a stdio server copies the snippet into pacto.yaml.", "pacto_edit"),
		s.step("Check the contract with pacto_check until it reports valid.", "pacto_check"),
	}
}

// provisionSteps plan, confirm, propose and follow the provision.
func provisionSteps(s served) []string {
	return []string{
		s.step("Plan the provision: call pacto_delivery_operation_plan with type delivery.pacto.trianalab.io/provision and the Stage. "+
			"Proceed only when predicted reads Proceeds or Held and every entry in verdicts (the gates pacto.provisionTarget, pacto.offering, pacto.parameters, "+
			"pacto.impact and pacto.destructive) reads Pass. When predicted reads Rejected or Waits, or a verdict reads Fail or Unknown, stop and act on the "+
			"refusal code's next step; pacto_delivery_refusals lists refused provisions with every code and next.", "pacto_delivery_operation_plan", "pacto_delivery_refusals"),
		s.step("To tell the person which consumers the change affects, call pacto_impact. It is context for your summary; the plan's verdicts decide.", "pacto_impact"),
		"Confirm: show the person the resources the plan creates, updates, replaces or deletes, its verdicts and, when floor.human is true, the question. " +
			"A person approves production and destructive provisioning; you never approve.",
		s.step("Propose with pacto_delivery_operation_propose: pass the plan's intent_digest, the same reason, on_behalf_of the person you act for and a correlation_id you keep.",
			"pacto_delivery_operation_propose"),
		s.step("Follow the outcome: subscribe to pacto://changes/delivery; the notice that the operation concluded carries your correlation_id and its outcome. "+
			"Then read the offering use's provisioning status (ResourceProvisioned evidence) on pacto_fleet_entity.", changesURI+"delivery", "pacto_fleet_entity"),
		writePattern,
	}
}

// textFilter narrows an entities call to offering, when one is named.
func textFilter(offering string) string {
	if offering == "" {
		return ""
	}
	return " and text " + offering
}

func promoteSteps(args map[string]string, s served) []string {
	svc, stage := arg(args, "service"), arg(args, "stage")
	return []string{
		s.step("Read readiness and what is related: call pacto_fleet_explain with kind service and subject "+svc+". Its readiness says whether a production promote would pass: READINESS_BELOW_MINIMUM refuses it and READINESS_UNKNOWN holds it for a person; act on its fix and missing claims before you propose. Its pending changes and attention say what else may block the promote.",
			"pacto_fleet_explain"),
		s.step("List the versions "+stage+" may take with pacto_delivery_candidates.", "pacto_delivery_candidates"),
		s.step("Plan: call pacto_delivery_operation_plan with stage "+stage+" and to. Read predicted, verdicts and floor; a verdict that reads Unknown never counts as Pass.",
			"pacto_delivery_operation_plan"),
		s.step("Impact: call pacto_impact from the running revision to the new one to name the consumers the change affects.", "pacto_impact"),
		"Confirm: show the person the plan. When floor.human is true a person answers its question; you never approve.",
		s.step("Propose with pacto_delivery_operation_propose: pass the plan's intent_digest, the same reason, on_behalf_of the person you act for and a correlation_id you keep.",
			"pacto_delivery_operation_propose"),
		s.step("Follow the outcome: subscribe to pacto://changes/delivery; the notice that the operation concluded carries your correlation_id. Read it back with pacto_delivery_get.",
			changesURI+"delivery", "pacto_delivery_get"),
		writePattern,
	}
}

func investigateSteps(args map[string]string, s served) []string {
	start := "Start at pacto_fleet_attention"
	if svc := args["service"]; svc != "" {
		start += " with service " + svc
	}
	if code := args["attention_code"]; code != "" {
		start += " and keep the items with code " + code
	}
	return []string{
		s.step(start+". Items come most severe first, each with its source and when it was observed.", "pacto_fleet_attention"),
		s.step("Drill in: call pacto_fleet_explain on the item's entity. Each attention item's drill in names the revision, the change or the evidence source that raised it.",
			"pacto_fleet_explain"),
		s.step("Drill out: the item's drill out lists the direct consumers with their range verdict and, where this server serves it, the exact pacto_impact call; run it to see every affected consumer.",
			"pacto_impact"),
		s.step("When the fix is an operation (a restart, a scale override, a rollback), plan it with pacto_delivery_operation_plan instead of kubectl rollout restart, "+
			"kubectl scale or kubectl delete pod, and follow the write pattern. Operate through Pacto; use the cluster directly only for break-glass.", "pacto_delivery_operation_plan"),
		"Report with asOf and completeness. In a partial answer a missing relation is unknown, never absent.",
	}
}
