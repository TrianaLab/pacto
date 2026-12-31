package mcp

import (
	"cmp"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The shared agent prompts: one template set for anything Pacto asks of
// someone (a finding, a refusal code, an attention item, a next step or a
// decision only a person takes) and for every problem in a scope. MCP serves
// them as prompts, the CLI prints them with --agent-prompt and the dashboard
// API answers them, always as the task alone: how an agent connects is the
// Connect an agent recipe's.
var (
	fixProblemPrompt = flowPrompt{&mcpsdk.Prompt{Name: "pacto_fix_problem", Title: "Fix a problem Pacto reported",
		Description: "Fix one finding, refusal, attention item or next step: read where it comes from, plan the change, check its impact and verify the fix. A code only a person clears becomes a decision to prepare.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "code", Description: "The code Pacto reported: a refusal code, an attention code or a finding code", Required: true},
			{Name: "subject", Description: "The entity it is about, such as service/payments"},
			{Name: "field", Description: "The field or path it names"},
			{Name: "message", Description: "What Pacto said"},
			{Name: "next", Description: "The exact next step Pacto gave"},
			{Name: "as_of", Description: "When Pacto observed it"},
			{Name: "completeness", Description: "How complete the evidence was: complete or partial"},
		}}, fixProblemSteps, nil}
	fixAllPrompt = flowPrompt{&mcpsdk.Prompt{Name: "pacto_fix_all_in_scope", Title: "Fix every problem in a scope",
		Description: "Fix every problem you may read in one owner, business domain or service, highest impact first, one at a time, stopping at each decision a person takes.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "scope", Description: "owner, domain or service", Required: true},
			{Name: "key", Description: "The owner key, business domain or service name", Required: true},
		}}, fixAllSteps, nil}
	prepareDecisionPrompt = flowPrompt{&mcpsdk.Prompt{Name: "pacto_prepare_decision", Title: "Prepare a decision for a person",
		Description: "Prepare what a person decides (an approval, an emergency access, a deletion or a signature) with its evidence and affected consumers, and never perform it.",
		Arguments: []*mcpsdk.PromptArgument{
			{Name: "code", Description: "The code that needs a person", Required: true},
			{Name: "subject", Description: "The entity or operation it is about"},
			{Name: "field", Description: "The field or path it names"},
			{Name: "message", Description: "What Pacto said"},
			{Name: "as_of", Description: "When Pacto observed it"},
			{Name: "completeness", Description: "How complete the evidence was: complete or partial"},
		}}, prepareDecisionSteps, nil}
)

// scopeArgs maps a pacto_fix_all_in_scope scope to its pacto_fleet_attention
// argument.
var scopeArgs = map[string]string{"owner": "owner_key", "domain": "business_domain", "service": "service"}

// mustNots is what an agent never does on a fix.
const mustNots = "Never approve, sign as a person, override a gate or change the cluster directly. Operate through Pacto; use the cluster directly only under emergency access."

// problemLine states the problem with what of its evidence the arguments
// give.
func problemLine(args map[string]string) string {
	line := arg(args, "code")
	if s := args["subject"]; s != "" {
		line += " on " + s
	}
	if f := args["field"]; f != "" {
		line += " at " + f
	}
	if m := args["message"]; m != "" {
		line += ": " + m
	}
	line += "."
	if at := args["as_of"]; at != "" {
		line += " Pacto observed it at " + at + "."
	}
	if args["completeness"] == "partial" {
		line += " The evidence was partial: what it does not show is unknown, never absent."
	}
	return line
}

func fixProblemSteps(args map[string]string, s served) []string {
	entry := catalogEntry(args["code"])
	if entry.Person {
		return prepareDecisionSteps(args, s)
	}
	subject := arg(args, "subject")
	steps := []string{
		"The problem: " + problemLine(args),
		s.step("Read where it comes from: call pacto_fleet_explain on "+subject+"; its drill in names the revision, change or evidence source that raised it.", "pacto_fleet_explain"),
	}
	if next := cmp.Or(args["next"], entry.Next); next != "" {
		steps = append(steps, "Pacto's next step: "+next+".")
	}
	return append(steps,
		s.step("Plan the change: a block change with pacto_block_plan, an operation (a restart, a scale override, a rollback) with pacto_delivery_operation_plan. "+
			"Name the consumers it affects with pacto_impact before you publish or propose it.", "pacto_block_plan", "pacto_delivery_operation_plan", "pacto_impact"),
		mustNots,
		s.step("Verify the fix: call pacto_fleet_explain on "+subject+" again and report whether the code is gone, with asOf and completeness.", "pacto_fleet_explain"),
		writePattern,
	)
}

func fixAllSteps(args map[string]string, s served) []string {
	filter := cmp.Or(scopeArgs[args["scope"]], "<owner_key, business_domain or service>") + " " + arg(args, "key")
	return []string{
		s.step("List the problems: call pacto_fleet_attention with "+filter+" and page_size 20, and follow nextCursor until it is empty. "+
			"The list holds only what you may read, most severe first; on CursorExpired start again from the first page.", "pacto_fleet_attention"),
		s.step("List the decisions waiting on a person in the same scope with pacto_delivery_inbox.", "pacto_delivery_inbox"),
		"Fix one item at a time, highest impact first, following the pacto_fix_problem prompt for each, and verify each fix before the next.",
		"Stop at anything only a person clears (a code the refusal catalog marks for a person, an approval or a signature) and follow the pacto_prepare_decision prompt instead.",
		"Report each item with its result, asOf and completeness. In a partial answer a missing item is unknown, never fixed.",
	}
}

func prepareDecisionSteps(args map[string]string, s served) []string {
	entry := catalogEntry(args["code"])
	subject := arg(args, "subject")
	ask := "The decision: " + problemLine(args)
	if entry.Meaning != "" {
		ask += " " + strings.TrimSuffix(entry.Meaning, ".") + "."
	}
	return []string{
		ask + " Only a person takes it. You never perform it: you never approve, break glass, delete, sign or override.",
		s.step("Gather the evidence: pacto_fleet_explain on "+subject+", and pacto_delivery_explain when it is an operation.", "pacto_fleet_explain", "pacto_delivery_explain"),
		s.step("Name the consumers the decision affects with pacto_impact.", "pacto_impact"),
		"Write the decision for the person: what is asked, the evidence with asOf and completeness, the affected consumers, the risk and the step the person takes" +
			prefixed(": ", entry.Next) + ".",
		"Stop there: the person decides in the dashboard inbox or with the command.",
	}
}

// catalogEntry is the refusal catalog's entry for code, empty for a code
// the catalog does not hold (an attention or finding code).
func catalogEntry(code string) refusal.Entry {
	c, _ := refusal.Parse(code)
	e, _ := refusal.Lookup(c)
	return e
}

// prefixed is p before s, or "" for an empty s.
func prefixed(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}

// PromptText is the text of the prompt name for args, as an agent connected
// to the widest server gets it: the CLI's --agent-prompt and the dashboard
// API answer it. An unknown name or scope is refused.
func PromptText(name string, args map[string]string) (string, error) {
	for _, p := range flowPrompts {
		if p.prompt.Name != name {
			continue
		}
		if err := checkPromptArgs(p, args); err != nil {
			return "", err
		}
		return promptText(p.prompt.Title, p.text(args, func(string) bool { return true })), nil
	}
	return "", refusal.New(refusal.ArgumentInvalid, "prompt", "no prompt named "+name+"; the prompts are "+strings.Join(promptNamesOf(), ", "))
}

// checkPromptArgs refuses a scope that is not owner, domain or service. A
// missing argument stays a placeholder, as in every prompt.
func checkPromptArgs(p flowPrompt, args map[string]string) error {
	if v, ok := args["scope"]; ok && v != "" && p.prompt.Name == fixAllPrompt.prompt.Name && scopeArgs[v] == "" {
		return refusal.New(refusal.ArgumentInvalid, "scope", "scope is owner, domain or service, not "+v)
	}
	return nil
}

// promptNamesOf are the prompts every server serves, in order.
func promptNamesOf() []string {
	names := make([]string, len(flowPrompts))
	for i, p := range flowPrompts {
		names[i] = p.prompt.Name
	}
	return names
}
