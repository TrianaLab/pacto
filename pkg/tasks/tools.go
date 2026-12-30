package tasks

import (
	"slices"
	"strings"
)

// Family is one family of MCP tools: what its tools do and every tool any
// server registers in it.
type Family struct {
	Name, About string
	Tools       []string
}

// Families are every Pacto tool any server registers, by family; the agent
// context, the MCP instructions and the docs MCP table name those a server
// serves. internal/mcp holds registration equal to it
// (TestAgentContextNamesEveryRegisteredTool).
var Families = []Family{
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
		[]string{"pacto_capabilities", "pacto_feedback", "pacto_bundle_notes"}},
}

// familyModes are the pacto mcp flag each family needs; a family missing
// here is served by every stdio server.
var familyModes = map[string]string{"Registry writes": "--publish", "Fleet reads": "--fleet", "Delivery": "--delivery",
	"Catalog": "--root <ref>"}

// toolModes are the tools a server other than their family's serves.
var toolModes = map[string]string{
	"pacto_block_drafts":   "--registry <registry>",
	"pacto_block_withdraw": "--registry <registry>",
	"pacto_bundle_notes":   "<bundle-ref>",
	// Served only beside the source each reads (unified audit W25): the
	// Audit log reads the repositories --oci names, the members the hub's
	// clusterjoins the detected installation holds.
	"pacto_fleet_audit":    AuditMode,
	"pacto_fleet_clusters": ClustersMode,
}

// The pacto mcp flags that serve the Audit log and the member clusters.
const (
	AuditMode    = "--fleet --oci <repository>"
	ClustersMode = "--fleet --k8s --detected k8s:<namespace>/<release>"
)

// OwnServers are the servers of their own (--publish, --root) and the
// families each serves beside its own, so "every pacto mcp over stdio"
// never claims them (unified audit V23). internal/mcp
// TestOwnServersServeWhatHelpSays pins each list to the server it names.
var OwnServers = []struct {
	Mode, Serves string
	Tools        []string
}{
	{"--publish", "Registry writes, Contract files and pacto_capabilities",
		[]string{"pacto_publish_plan", "pacto_publish", "pacto_edit", "pacto_check", "pacto_schema", "pacto_capabilities"}},
	{"--root <ref>", "Catalog alone", []string{"pacto_catalog_revision"}},
}

// FamilyMode is the pacto mcp flag that serves family, "" for every stdio
// server.
func FamilyMode(family string) string { return familyModes[family] }

// ModeOf is the pacto mcp flags that serve tool, "" for every stdio
// server. internal/mcp TestEveryToolIsServedByItsDocumentedMode pins each
// answer to the server those flags build.
func ModeOf(tool string) string {
	if m, ok := toolModes[tool]; ok {
		return m
	}
	if f, ok := FamilyOf(tool); ok {
		return familyModes[f.Name]
	}
	return ""
}

// FamilyOf is the family that lists tool.
func FamilyOf(tool string) (Family, bool) {
	i := slices.IndexFunc(Families, func(f Family) bool { return slices.Contains(f.Tools, tool) })
	if i < 0 {
		return Family{}, false
	}
	return Families[i], true
}

// IsTool reports whether name is a tool some Pacto server registers, never
// a prompt, a resource or a word that looks like one.
func IsTool(name string) bool {
	_, ok := FamilyOf(name)
	return ok
}

// FamilyModes is every tool family with the pacto mcp flag that serves it,
// the tools of a family another server serves, and the one command that
// serves a whole change, as pacto mcp --help and pacto_capabilities say it
// (cold test 9, B7; cold test 10, B8).
func FamilyModes() string {
	parts := make([]string, len(Families))
	for i, f := range Families {
		mode := "every pacto mcp over stdio but --publish and --root"
		if m := FamilyMode(f.Name); m != "" {
			mode = "pacto mcp " + m
		}
		for _, tool := range f.Tools {
			if m := ModeOf(tool); m != FamilyMode(f.Name) {
				mode += "; " + tool + ": pacto mcp " + m
			}
		}
		parts[i] = f.Name + " (" + mode + ")"
	}
	own := make([]string, len(OwnServers))
	for i, o := range OwnServers {
		own[i] = "pacto mcp " + o.Mode + " serves " + o.Serves
	}
	return "Agent tool families and the server that serves them: " + strings.Join(parts, ", ") + ". " + strings.Join(own, "; ") +
		". --registry or any fleet source flag turns on --fleet, as pacto_capabilities fleetSource says. One server does a whole change: " + RestartCommand("<registry>") + "."
}

// RestartCommand is the one pacto mcp that serves a whole change.
func RestartCommand(registry string) string {
	return "pacto mcp --fleet --delivery --index " + IndexOf(registry) + " --registry " + registry
}

// IndexOf is the organization index of registry, the one every pacto push
// there writes.
func IndexOf(registry string) string { return registry + "/pacto-index" }

// The markers the docs MCP reference holds the tool table between.
const (
	toolTableOpen  = "<!-- pacto:tools -->\n"
	toolTableClose = "<!-- /pacto:tools -->"
)

// ToolTablePages are the docs pages, relative to docs/, that hold the tool
// table between pacto:tools markers; the pacto mcp note of the CLI reference
// holds it too. No docs page maps servers to tools by hand (TestNoHandToolTable).
var ToolTablePages = []string{"mcp-reference.md", "mcp-integration.md"}

// WithToolTable is doc with the table between its pacto:tools markers
// rendered from Families; false when doc holds no markers. cmd/gendocs
// writes it (make gen-cli-docs).
func WithToolTable(doc string) (string, bool) {
	before, rest, ok := strings.Cut(doc, toolTableOpen)
	_, after, ok2 := strings.Cut(rest, toolTableClose)
	if !ok || !ok2 {
		return doc, false
	}
	return before + toolTableOpen + toolTable() + toolTableClose + after, true
}

// toolTable is the "Which server serves each tool" table: each family,
// its tools and the pacto mcp flags that serve them, then the servers of
// their own and what each serves alone.
func toolTable() string {
	var b strings.Builder
	b.WriteString("| Family | Tools | Served by |\n|---|---|---|\n")
	for _, f := range Families {
		byMode := map[string][]string{}
		var modes []string
		for _, t := range f.Tools {
			m := ModeOf(t)
			if _, ok := byMode[m]; !ok {
				modes = append(modes, m)
			}
			byMode[m] = append(byMode[m], "`"+t+"`")
		}
		for _, m := range modes {
			server := "`pacto mcp`"
			if m != "" {
				server = "`pacto mcp " + m + "`"
			}
			b.WriteString("| " + f.Name + " | " + strings.Join(byMode[m], ", ") + " | " + server + " |\n")
		}
	}
	own := make([]string, len(OwnServers))
	for i, o := range OwnServers {
		own[i] = "`pacto mcp " + o.Mode + "` is a server of its own: it serves " + o.Serves + "."
	}
	b.WriteString("\n" + strings.Join(own, " ") + "\n")
	return b.String()
}
