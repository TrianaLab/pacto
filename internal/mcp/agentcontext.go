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
	"github.com/trianalab/pacto/v5/pkg/words"
)

// agentContextURI serves the agent context of the server that reads it.
const agentContextURI = "pacto://agent-context"

// served reports whether a server registers a tool, a prompt or a resource
// (by URI or URI template).
type served func(name string) bool

// toolFamily is one family of tools the agent context names.
type toolFamily struct {
	name, about string
	tools       []string
}

// toolFamilies are every Pacto tool any server registers, by family; the
// agent context names those its server serves. A tool missing here fails
// TestAgentContextNamesEveryRegisteredTool.
var toolFamilies = []toolFamily{
	{"Contract files", "change and check one pacto.yaml beside the agent; over HTTP only pacto_schema is served, the rest run from pacto mcp --transport stdio",
		[]string{"pacto_edit", "pacto_check", "pacto_schema"}},
	{"Registry writes", "plan first, then write with the plan's intent digest; a person signs what an agent drafts",
		[]string{"pacto_publish_plan", "pacto_publish"}},
	{"Building blocks", "list, read, check and test any block, then plan a change (a new contract is kind service with start scratch; a published service changes with kind service and edit set to its contract fields, such as add_environments) and publish its draft " +
		"with the plan's intent digest (an environment built from an offering is planned with pacto_block_plan as kind environment-offering, named by the environment, and published like any block); publish runs from pacto mcp --transport stdio; over HTTP plan takes every kind against what the registry publishes, in your view of the fleet, and answers a draft that names you as its author, actor class agent, and waits for a person: nothing there publishes or approves it, and every draft answer names its one acceptCommand, the command the person runs to accept it; a server that stores drafts (pacto mcp --registry over stdio, or -t http --fleet --drafts-registry) keeps each one pending in the registry, unsigned, until a person publishes it with their own signature, it is withdrawn or it expires: pacto_block_drafts lists them and pacto_block_withdraw withdraws one you wrote",
		[]string{"pacto_block_list", "pacto_block_get", "pacto_block_check", "pacto_block_plan", "pacto_block_publish", "pacto_block_test", "pacto_block_drafts", "pacto_block_withdraw"}},
	{"Fleet reads", "read the operational graph and change nothing",
		[]string{"pacto_fleet_entities", "pacto_fleet_entity", "pacto_fleet_explain", "pacto_fleet_attention", "pacto_fleet_search", "pacto_fleet_get",
			"pacto_fleet_status", "pacto_fleet_facts", "pacto_fleet_overview", "pacto_fleet_map", "pacto_fleet_neighborhood", "pacto_fleet_graph", "pacto_fleet_versions", "pacto_fleet_affected", "pacto_fleet_cost",
			"pacto_fleet_revision_document", "pacto_fleet_clusters", "pacto_fleet_audit", "pacto_impact", "pacto_stats", "pacto_export"}},
	{"Delivery", "read where each Stage stands, plan an operation and propose it; you never approve",
		[]string{"pacto_delivery_status", "pacto_delivery_environments", "pacto_delivery_candidates", "pacto_delivery_operation_types",
			"pacto_delivery_operation_plan", "pacto_delivery_operation_propose", "pacto_delivery_get", "pacto_delivery_explain", "pacto_delivery_cancel",
			"pacto_delivery_undo_plan", "pacto_delivery_history", "pacto_delivery_blame", "pacto_delivery_logs", "pacto_delivery_lifecycle", "pacto_delivery_record_get",
			"pacto_delivery_record_verify", "pacto_delivery_caller", "pacto_delivery_inbox", "pacto_delivery_autonomy", "pacto_delivery_published",
			"pacto_delivery_refusals", "pacto_delivery_steps", "pacto_delivery_trust"}},
	{"Catalog", "read one revision of a discovered catalog by its full identity", []string{"pacto_catalog_revision"}},
	{"This server", "what this server serves to you, a report on a tool or prompt that failed you and, on a bundle server, that bundle's own domain skills",
		[]string{"pacto_capabilities", "pacto_feedback", "pacto_skill"}},
}

// familyModes are the pacto mcp flag each family needs; a family missing
// here is served by every stdio server.
var familyModes = map[string]string{"Registry writes": "--publish", "Fleet reads": "--fleet", "Delivery": "--delivery",
	"Catalog": "--root <ref>"}

// toolModes are the tools a server other than their family's serves.
var toolModes = map[string]string{
	"pacto_block_drafts":   "--registry <registry>",
	"pacto_block_withdraw": "--registry <registry>",
	"pacto_skill":          "<bundle-ref>",
	// Served only beside the source each reads (unified audit W25): the
	// Audit log reads the repositories --oci names, the members the hub's
	// clusterjoins the detected installation holds.
	"pacto_fleet_audit":    auditMode,
	"pacto_fleet_clusters": clustersMode,
}

// The pacto mcp flags that serve the Audit log and the member clusters.
const (
	auditMode    = "--fleet --oci <repository>"
	clustersMode = "--fleet --k8s --detected k8s:<namespace>/<release>"
)

// ownServers are the servers of their own (--publish, --root) and the
// families each serves beside its own, so "every pacto mcp over stdio"
// never claims them (unified audit V23).
// TestOwnServersServeWhatHelpSays pins each list to the server it names.
var ownServers = []struct {
	mode, serves string
	tools        []string
}{
	{"--publish", "Registry writes, Contract files and pacto_capabilities",
		[]string{"pacto_publish_plan", "pacto_publish", "pacto_edit", "pacto_check", "pacto_schema", "pacto_capabilities"}},
	{"--root <ref>", "Catalog alone", []string{"pacto_catalog_revision"}},
}

// modeOf is the pacto mcp flags that serve tool, "" for every stdio
// server. TestEveryToolIsServedByItsDocumentedMode pins each answer to the
// server those flags build.
func modeOf(tool string) string {
	if m, ok := toolModes[tool]; ok {
		return m
	}
	for _, f := range toolFamilies {
		if slices.Contains(f.tools, tool) {
			return familyModes[f.name]
		}
	}
	return ""
}

// ToolFamilyModes is every tool family with the pacto mcp flag that serves
// it, the tools of a family another server serves, and the one command that
// serves a whole change, as pacto --help and pacto_capabilities say it (cold
// test 9, B7; cold test 10, B8).
func ToolFamilyModes() string {
	parts := make([]string, len(toolFamilies))
	for i, f := range toolFamilies {
		mode := "every pacto mcp over stdio but --publish and --root"
		if m := familyModes[f.name]; m != "" {
			mode = "pacto mcp " + m
		}
		for _, tool := range f.tools {
			if m := modeOf(tool); m != familyModes[f.name] {
				mode += "; " + tool + ": pacto mcp " + m
			}
		}
		parts[i] = f.name + " (" + mode + ")"
	}
	own := make([]string, len(ownServers))
	for i, o := range ownServers {
		own[i] = "pacto mcp " + o.mode + " serves " + o.serves
	}
	return "Agent tool families and the server that serves them: " + strings.Join(parts, ", ") + ". " + strings.Join(own, "; ") +
		". --registry or any fleet source flag turns on --fleet, as pacto_capabilities fleetSource says. One server does a whole change: " + RestartCommand("<registry>") + "."
}

// remoteOnlyAbsent are the tools a server over HTTP never registers: they
// read and write this machine's folders or push with its credentials.
var remoteOnlyAbsent = []string{"pacto_edit", "pacto_check", "pacto_publish_plan", "pacto_publish", "pacto_block_publish"}

// separateServers are the tools only a server of their own serves: pacto
// mcp --publish, --root or a bundle reference, and over stdio the drafts
// a server over HTTP stores.
var separateServers = []string{"pacto_publish_plan", "pacto_publish", "pacto_catalog_revision", "pacto_skill"}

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
	case name == "pacto_fleet_audit" || name == "pacto_fleet_clusters":
		return false // --fleet alone serves neither: see toolModes
	case strings.HasPrefix(name, "pacto_delivery_") || name == flowStagesURI:
		return withDelivery
	case inFamily("Fleet reads", name) || name == flowAttentionURI || name == flowOfferingsURI || strings.HasPrefix(name, changesURI):
		return withFleet
	}
	return true
}

// inFamily reports whether tool name is in the tool family named family.
func inFamily(family, name string) bool {
	return slices.ContainsFunc(toolFamilies, func(f toolFamily) bool { return f.name == family && slices.Contains(f.tools, name) })
}

// AgentContext is the one text that tells an agent how to work with Pacto:
// the model, the rules every answer follows, the tools, prompts and
// resources s serves, small answers, the write pattern and the refusal
// codes. pacto skills prints it, docs/llms.txt is its committed output and
// pacto://agent-context serves it for the server's own tools.
func AgentContext(s func(string) bool) string {
	var b strings.Builder
	b.WriteString(agentContextIntro)
	writeRules(&b)
	writeToolFamilies(&b, s)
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
	return markUnserved(b.String(), s)
}

// writeRules states the rules every change an agent makes follows, from
// the one copy every surface reuses (cold test r3 C14, M25, M26).
func writeRules(b *strings.Builder) {
	b.WriteString("\n## Rules for every change\n\n")
	for _, r := range []string{block.RuleTwoPeople, block.RuleReads, block.RuleOfferings, block.RulePreview, block.RulePreviewValues, block.RuleDeliver} {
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
- Unknown is never positive. When an answer's completeness is partial, a
  missing result is unknown, never absent.
- Cite asOf, snapshotId and completeness when you answer.
- Operate through Pacto; use the cluster directly only under emergency access.
`

func writeToolFamilies(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## Tools\n\n")
	for _, f := range toolFamilies {
		var names []string
		for _, t := range f.tools {
			if s(t) {
				names = append(names, t)
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(b, "- %s (%s): %s.\n", f.name, f.about, strings.Join(names, ", "))
		}
	}
	if line := restartLine(s); line != "" {
		b.WriteString("\n" + line + "\n")
	}
}

// writeTasks lists every builder task with its tool call and its CLI
// command, from the one task registry (cold test 9, B7).
func writeTasks(b *strings.Builder, s func(string) bool) {
	b.WriteString("\n## What you can build\n\n" + block.TaskIndexIntro + "\n\n")
	for _, t := range block.Tasks() {
		name := t.Name
		if !s(t.Tool) {
			name += notServedHere // as pacto_capabilities marks it servedHere false (unified audit R5-38)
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
	b.WriteString("- " + agentContextURI + ": this text, for the tools of the server you read it from.\n")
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
				if err == nil {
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
func registerAgentContext(server *mcpsdk.Server) {
	server.AddResource(&mcpsdk.Resource{
		URI: agentContextURI, Name: "pacto_agent_context", MIMEType: "text/markdown",
		Description: "Read-only. How to work with Pacto: the model, the rules every answer follows, the tools, prompts and resources this server serves, " +
			"small answers, the write pattern and the refusal codes. The same text as pacto skills.",
	}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{
			{URI: agentContextURI, MIMEType: "text/markdown", Text: AgentContext(servedNames(ctx, server))},
		}}, nil
	})
}

// RestartCommand is the one pacto mcp that serves a whole change.
func RestartCommand(registry string) string {
	return "pacto mcp --fleet --delivery --index " + IndexOf(registry) + " --registry " + registry
}

// IndexOf is the organization index of registry, the one every pacto push
// there writes.
func IndexOf(registry string) string { return registry + "/pacto-index" }
