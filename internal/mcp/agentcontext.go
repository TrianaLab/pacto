package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// served reports whether a server registers a tool, a prompt or a resource
// (by URI or URI template).
type served func(name string) bool

// remoteOnlyAbsent are the tools a server over HTTP never registers: they
// read and write this machine's folders or push with its credentials.
var remoteOnlyAbsent = []string{"pacto_edit", "pacto_check", "pacto_ci_init", "pacto_publish_plan", "pacto_publish", "pacto_block_publish"}

// separateServers are the tools only a server of their own serves: pacto
// mcp --publish, --root or a bundle reference, and over stdio the drafts
// a server over HTTP stores.
var separateServers = []string{"pacto_publish_plan", "pacto_publish", "pacto_catalog_revision", "pacto_bundle_notes"}

// ServedOver is what pacto mcp over transport (stdio or http) serves, with
// --fleet and --delivery as given, for pacto skills (cold test r3 C14):
// exactly the tools that server lists, TestServedOverIsWhatServersServe
// pins it.
func ServedOver(transport string, withFleet, withDelivery bool) (func(string) bool, error) {
	if transport != "stdio" && transport != "http" {
		return nil, fmt.Errorf("--for is stdio or http, not %q", transport)
	}
	http := transport == "http"
	return func(name string) bool { return servedTool(name, http, withFleet, withDelivery) }, nil
}

// servedTool reports whether a server over http (or stdio), with --fleet and
// --delivery as given, lists tool or resource name.
func servedTool(name string, http, withFleet, withDelivery bool) bool {
	switch {
	case http && slices.Contains(remoteOnlyAbsent, name), slices.Contains(separateServers, name):
		return false
	case name == "pacto_block_drafts" || name == "pacto_block_withdraw":
		return http && withFleet
	case name == "pacto_impact":
		return !http || withFleet // bare stdio serves local impact (decision D6)
	case name == "pacto_fleet_audit" || name == "pacto_fleet_clusters":
		return false // --fleet alone serves neither: see tasks.ModeOf
	case strings.HasPrefix(name, "pacto_delivery_") || name == flowStagesURI:
		return withDelivery
	case inFamily("Fleet reads", name) || name == flowAttentionURI || name == flowOfferingsURI || strings.HasPrefix(name, changesURI):
		return withFleet
	}
	return true
}

// inFamily reports whether tool name is in the tool family named family.
func inFamily(family, name string) bool {
	f, ok := tasks.FamilyOf(name)
	return ok && f.Name == family
}

// AgentContext is the one text that tells an agent how to work with Pacto:
// the model, the rules every answer follows, the tools, prompts and
// resources s serves, small answers, the write pattern and the refusal
// codes. pacto skills prints it, docs/llms.txt is its committed output and
// pacto://agent-context serves it for the server's own tools.
func AgentContext(s func(string) bool) string {
	return agentContext(s, "")
}

// agentContext is the agent context for s, with the guidance of what s
// serves and extra, a bundle server's own guidance.
func agentContext(s func(string) bool, extra string) string {
	var b strings.Builder
	b.WriteString(agentContextIntro)
	writeRules(&b)
	writeToolFamilies(&b, s)
	writeGuidance(&b, s, extra)
	writeTasks(&b, s)
	writeBlockKinds(&b, s)
	writePrompts(&b, s)
	writeResources(&b, s)
	writeBudgets(&b)
	b.WriteString(agentContextWrites)
	if s("pacto_block_plan") && s("pacto_edit") && s("pacto_impact") {
		b.WriteString("\n" + block.RuleImpact + "\n")
	}
	writeRefusals(&b)
	return b.String()
}

// writeRules states the rules every change an agent makes follows, from
// the one copy every surface reuses (cold test r3 C14, M25, M26).
func writeRules(b *strings.Builder) {
	b.WriteString("\n## Rules for every change\n\n")
	for _, r := range []string{block.RuleTwoPeople, block.RuleNeverApprove, block.RuleReads, block.RuleOfferings, block.RulePreview, block.RulePreviewValues, block.RuleDeliver} {
		b.WriteString("- " + r + "\n")
	}
	b.WriteString("\n## Attachment, certificate and gateway rules\n\n")
	for _, r := range block.AttachmentRules {
		b.WriteString("- " + r + "\n")
	}
}

// agentContextIntro opens the agent context with the promise
// (positioning.Text) under its title.
var agentContextIntro = "# Pacto for agents\n\n" + positioning.Text() + "\n\n" + agentContextSteps

const agentContextSteps = `Pacto is a contractual layer over the tools a platform already runs, in
three steps:

- See: the operational context of each service (owners, domains, consumers,
  dependencies, offerings and environments), read from contracts,
  registries, clusters and evidence.
- Gate: which consumers a change affects, checked before it ships.
- Deliver: promotions and infrastructure only through offerings; every
  change planned and checked before it applies.

## The model

- A contract (pacto.yaml) describes one service: its owner, what it offers,
  which services it calls and which of their versions it accepts, its
  configuration, workload and state.
- The fleet is the operational graph Pacto builds from contracts and what it
  observes running.
- Delivery decides which version each environment (a Stage) runs; an
  operation changes a Stage.
- An offering is what a platform team provides to other teams; a service
  asks for infrastructure by using an offering.
- An environment can come from an offering that produces a cluster: a
  contract's environments[].offering asks for it. The Building blocks tools
  plan and publish it as kind environment-offering (pacto block plan
  environment-offering/<name> on the CLI); a person signs
  production and every delete that is not a declared expiry. The fleet reads
  it as an entity of kind environment.

## Rules for every answer

- Say which kind each fact is: declared in a contract, observed at runtime or
  inferred. Inferred facts never clear a gate.
- ` + block.RuleUnknown + `
- Cite asOf, snapshotId and completeness when you answer.
- Operate through Pacto; use the cluster directly only under emergency access.
`

func writeToolFamilies(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## Tools\n\n")
	for _, f := range tasks.Families {
		var names []string
		for _, t := range f.Tools {
			if s(t) {
				names = append(names, t)
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(b, "- %s (%s): %s.\n", f.Name, f.About, strings.Join(names, ", "))
		}
	}
	if line := restartLine(s); line != "" {
		b.WriteString("\n" + line + "\n")
	}
}

// otherServer marks a task whose tool another pacto mcp serves.
const otherServer = " (another pacto mcp serves it)"

// writeTasks lists every builder task with its tool call and its CLI
// command, from the one task registry (cold test 9, B7).
func writeTasks(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## What you can build\n\n" + tasks.TaskIndexIntro + " " + tasks.TrySandbox + ".\n\n")
	for _, t := range tasks.Build() {
		if t.Tool == "" {
			continue // a hole tasks' gaps.yaml names
		}
		name := t.Name
		if !s(t.Tool) {
			name += otherServer // as pacto_capabilities marks it servedHere false (unified audit R5-38)
		}
		fmt.Fprintf(b, "- %s (%s): %s. CLI: %s\n", name, block.LevelName(t.Level), t.MCP, t.CLI)
		if c := t.CaveatFor(true); c != "" {
			fmt.Fprintf(b, "  Note: %s.\n", c)
		}
	}
}

// writeBlockKinds lists every kind pacto_block_plan plans, with its
// purpose, from the kind registry, when s serves pacto_block_plan.
func writeBlockKinds(b *strings.Builder, s func(string) bool) {
	if !s("pacto_block_plan") {
		return
	}
	b.WriteString("\n## Block kinds\n\npacto_block_plan plans these kinds; a server lists those it plans in the tool's kind argument and on pacto_block_list's first page.\n\n")
	for _, k := range block.Kinds() {
		if k.Pending == "" {
			fmt.Fprintf(b, "- %s: %s.\n", k.Kind, k.Purpose)
		}
	}
}

func writePrompts(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## Prompts\n\nEach prompt leads you through one flow over the tools this server serves; a step it cannot serve says where it runs.\n\n")
	for _, p := range flowPrompts {
		if s(p.prompt.Name) {
			fmt.Fprintf(b, "- %s: %s\n", p.prompt.Name, p.prompt.Description)
		}
	}
}

func writeResources(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## Resources\n\n")
	b.WriteString("- " + tasks.AgentContextURI + ": this text, for the tools of the server you read it from.\n")
	// every server serves the refusal catalog (registerRefusals), which every tool's output schema points at (U53)
	b.WriteString("- " + refusalsURI + ": every refusal code's meaning, the next CLI step, the MCP tool to call and whether only a person clears it.\n")
	for _, f := range flowResourceDocs {
		if s(f.uri) {
			fmt.Fprintf(b, "- %s: %s\n", f.uri, f.about)
		}
	}
	if s(changesURI + fleet.TopicFleet) {
		b.WriteString("- " + strings.Join(topicURIs(), ", ") + ": the change topics of a server with a live source. Subscribe to be notified " +
			"(identities and asOf, never the whole entity, only what you may read); after a reconnect read " + changesURI +
			"{topic}?since=<asOf>. complete false means the log no longer reaches since: read the entities again.\n")
	}
}

func writeBudgets(b *strings.Builder) {
	d := fleet.Budgets().Defaults
	fmt.Fprintf(b, "\n## Small answers\n\n"+
		"- Every read answers summary first within %s (%s); detail full raises the cap to %s and still pages.\n"+
		"- An answer that hits its cap carries capped, whose rest names the call that returns the rest.\n"+
		"- Every list pages with cursor and page_size in a stable order: a fleet list at most %d per page (default %d), pacto_block_list at most %d; "+
		"pass nextCursor with the same arguments. A cursor whose snapshot is gone is refused with %s: start again without it.\n",
		words.Count(d.AnswerBytes, "byte", "bytes"), d.AnswerBytesMeasures, words.Count(d.FullAnswerBytes, "byte", "bytes"), d.MaxPageSize, d.PageSize, block.MaxListPage, refusal.CursorExpired)
}

const agentContextWrites = `
## Writes

Every write follows one pattern: plan, impact, confirm or sign, result and
the outcome by subscription with the correlation id.

1. Plan: the plan says what happens, which gates pass and whether a person
   decides. Stop only when predicted reads Rejected or Waits or a verdict
   reads Fail. Unknown never counts as Pass: the plan is Held, so propose
   it and a person decides.
2. Impact: name the consumers the change affects.
3. Confirm or sign: show the person the plan. A person approves production
   and destructive provisioning and every approval; you never approve.
4. Result: write or propose with the plan's intent digest and a
   correlation_id you keep.
5. Outcome: on a server with a live source, subscribe to the delivery change
   topic; the notice that the operation concluded carries your
   correlation_id.

"Publish" names more than one step.

` + "```text\n" + block.ChangeChain + "\n```\n"

func writeRefusals(b *strings.Builder) {
	b.WriteString("\n## Refusals\n\nA refusal carries its code, the input it is about (path), what happened, the closest valid value when you may see one, " +
		"the next step and the MCP tool to call. Act on next; never retry the same call unchanged. The codes, by family:\n\n")
	byFamily := map[refusal.Family][]string{}
	for _, e := range refusal.Catalog() {
		byFamily[e.Family] = append(byFamily[e.Family], string(e.Code))
	}
	for _, f := range refusal.Families {
		if codes := byFamily[f]; len(codes) > 0 {
			fmt.Fprintf(b, "- %s: %s.\n", f, strings.Join(codes, ", "))
		}
	}
}

// servedNames lists what server registers, through one in-memory session:
// what it lists is what it serves, so the text built from it names no tool
// it lacks. A list it cannot read counts as not served.
func servedNames(ctx context.Context, server *mcpsdk.Server) served {
	names := map[string]bool{}
	st, ct := mcpsdk.NewInMemoryTransports()
	if ss, err := server.Connect(ctx, st, nil); err == nil {
		defer ss.Close() //nolint:errcheck // an in-memory session
		if cs, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "pacto-served", Version: "1"}, nil).Connect(ctx, ct, nil); err == nil {
			defer cs.Close() //nolint:errcheck // an in-memory session
			for t, err := range cs.Tools(ctx, nil) {
				if err == nil && !IsStub(t) {
					names[t.Name] = true
				}
			}
			for p, err := range cs.Prompts(ctx, nil) {
				if err == nil {
					names[p.Name] = true
				}
			}
			for r, err := range cs.Resources(ctx, nil) {
				if err == nil {
					names[r.URI] = true
				}
			}
		}
	}
	return func(name string) bool { return names[name] }
}

// registerAgentContext adds pacto://agent-context, the agent context for
// the tools server serves.
func registerAgentContext(server *mcpsdk.Server, extra string) {
	server.AddResource(&mcpsdk.Resource{
		URI: tasks.AgentContextURI, Name: "pacto_agent_context", MIMEType: "text/markdown",
		Description: "Read-only. How to work with Pacto: the model, the rules every answer follows, the tools, prompts and resources this server serves, " +
			"small answers, the write pattern and the refusal codes. The same text as pacto skills.",
	}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{
			{URI: tasks.AgentContextURI, MIMEType: "text/markdown", Text: agentContext(servedNames(ctx, server), extra)},
		}}, nil
	})
}

// writeGuidance is how the tools s serves work, one paragraph a family it
// serves, then extra: what the MCP instructions leave to the agent context.
func writeGuidance(b *strings.Builder, s served, extra string) {
	var parts []string
	add := func(tool, text string) {
		if s(tool) {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if s("pacto_edit") {
		parts = append(parts, strings.TrimSpace(stdioInstructions))
	} else {
		add("pacto_schema", remoteInstructions)
	}
	if s("pacto_block_list") {
		parts = append(parts, blockSentence(s))
	}
	add("pacto_publish", publishInstructions)
	add("pacto_fleet_get", fleetInstructions)
	add("pacto_stats", statsInstructions)
	add("pacto_fleet_audit", auditInstructions)
	add("pacto_fleet_clusters", clustersInstructions)
	add("pacto_delivery_status", deliveryInstructions)
	add("pacto_delivery_operation_propose", deliveryWritesInstructions)
	add("pacto_delivery_caller", deliveryReadsInstructions)
	add("pacto_catalog_revision", catalogInstructions)
	add(changesURI+fleet.TopicFleet, "Subscribe to "+strings.Join(topicURIs(), ", ")+" to be notified of what changes.")
	add("pacto_capabilities", capabilitiesInstructions)
	add("pacto_feedback", "When a tool's answer did not help you, report it with pacto_feedback.")
	if extra != "" {
		parts = append(parts, extra)
	}
	if len(parts) > 0 {
		b.WriteString("\n## How this server's tools work\n\n" + strings.Join(parts, "\n\n") + "\n")
	}
}
