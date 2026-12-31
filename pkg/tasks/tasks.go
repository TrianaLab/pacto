// Package tasks is the one task and capability registry (product review
// #706, findings B3, B4 and C3): every job Pacto does with its one CLI
// command, its one MCP call, its group in See, Gate and Deliver, its
// dashboard Build door and its docs page, and every MCP tool by family with
// the pacto mcp flags that serve it. pacto --help, pacto block --help,
// pacto mcp --help, every server's MCP instructions, the agent context,
// pacto_capabilities, the docs MCP table and the dashboard's Build doors
// render it; a capability-by-surface matrix test fails on any hole
// testdata/gaps.yaml does not name.
package tasks

import (
	"fmt"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// Task is one thing a person or an agent does, with the one CLI path and
// the one MCP path that do it. Every surface that indexes what Pacto builds
// (pacto --help, pacto block --help, the MCP instructions, the agent
// context and pacto_capabilities) renders Tasks, so a newcomer finds each
// capability by its task name on whichever surface they read first (cold
// test 9, B7). A task that names an offering names it by kind, as the
// catalog lists it (pacto block list --kind offering --q <kind>), never by
// a block of one installation.
type Task struct {
	// Name is the task as a person says it.
	Name string `json:"task"`
	// Level is how deep the task goes: 1 service, 2 offering, 3
	// interface, 4 adapter, 5 producer and scope; 0 is the platform plane.
	Level int `json:"level"`
	// CLI is the command that does it.
	CLI string `json:"cli"`
	// MCP is the tool call that does it.
	MCP string `json:"mcp"`
	// Tool is the MCP tool MCP calls.
	Tool string `json:"tool"`
	// Mode is the pacto mcp flag a server needs to serve Tool, "" for
	// every stdio server, read from ModeOf(Tool).
	Mode string `json:"mode,omitempty"`
	// Caveat is what a reader must know before doing the task from its
	// short line alone, rendered beside the command on every surface.
	// Caveat is in CLI words (flags) and CaveatMCP in MCP words
	// (arguments) when the two differ: a surface never reads the other's
	// fields (unified audit R5-38, RC19). CaveatFor picks one.
	Caveat    string `json:"caveat,omitempty"`
	CaveatMCP string `json:"caveatMcp,omitempty"`
	// Goals are the use cases of the dashboard's catalog (use-cases.yaml)
	// the task is the CLI and MCP path of: every write use case names one
	// task, and its cli and mcp lists hold the task's command and tool
	// (unified audit RC19).
	Goals []string `json:"goals,omitempty"`
	// Group is the step of the promise the task is part of: see, gate or
	// deliver. pacto --help groups each top-level command by it.
	Group string `json:"group"`
	// Start lists the task under "Start here" on pacto --help and in the
	// MCP instructions.
	Start bool `json:"start,omitempty"`
	// Command is the cobra path CLI runs, such as "ci init", read from CLI.
	Command string `json:"command,omitempty"`
	// Door is the dashboard Build door the task starts behind: service,
	// catalog or platform; Goal is its Build goal there (BUILD_GOALS).
	Door string `json:"door,omitempty"`
	Goal string `json:"goal,omitempty"`
	// Home is "first-run" for a step the dashboard's Home lists while
	// the fleet is empty or small (product review #706, section 4.1 and
	// 5.2), in registry order, and "next" for the one step Home offers
	// when nothing waits past the first run; Page is the dashboard address that does
	// the step.
	Home string `json:"home,omitempty"`
	Page string `json:"page,omitempty"`
	// Docs is the docs page that does the task, relative to docs/, with
	// its #anchor.
	Docs string `json:"docs,omitempty"`
}

// findOffering is how a task that uses an offering finds it in the
// catalog, by its kind.
const findOffering = "find it with pacto_block_list {kind: offering, q: <kind>} or source catalogs; "

// previewTask tries a change in a temporary environment.
var previewTask = Task{Name: "Preview a change in a temporary environment", Level: 1, Group: "deliver", Docs: "preview-a-change.md",
	CLI:  "pacto block preview --plan plan.json --ttl 4h --values '" + block.PreviewValuesJSON + "'",
	MCP:  "pacto_block_publish {intent_digest, on_behalf_of, preview: {offering: vcluster, values: {class: vcluster-small}}}",
	Tool: "pacto_block_publish"}

// PreviewTask is the task that tries a change in a temporary environment,
// the next step of an edit that declares one (cold test 10, B8).
func PreviewTask() Task { return previewTask.filled() }

// createService starts a service: pacto init is the one way from the CLI
// (product review #706, section 4.4, C3), so the builder index and Start
// here name the same task.
var createService = Task{Name: "Create a service", Level: 1, Group: "see", Start: true, Door: "service", Goal: "service", Home: FirstRun, Page: "#/build/service",
	Docs: "quickstart.md#step-2-of-5-write-a-contract",
	CLI:  "pacto init <name>", MCP: "pacto_block_plan {kind: service, name, owner, start: {scratch: {}}}", Tool: "pacto_block_plan"}

// productTasks are the jobs around the builder, in the order a newcomer
// meets them: the six Start tasks first (product review #706, section 4.4).
// An empty CLI or Tool is a hole testdata/gaps.yaml names, with the
// workstream that fills it or the rule that keeps it empty.
var productTasks = []Task{
	createService,
	{Name: "Validate a contract", Group: "gate", Start: true, Docs: "developers.md#step-3-of-6-validate",
		CLI: "pacto validate <dir>", MCP: "pacto_check {path}", Tool: "pacto_check"},
	{Name: "See what a change breaks in a contract", Group: "gate", Start: true, Docs: "developers.md#step-4-of-6-check-a-change-before-it-ships",
		CLI: "pacto diff <old> <new>", MCP: "pacto_impact {old_ref, new_ref}", Tool: "pacto_impact"},
	{Name: "See which services a change breaks", Group: "gate", Start: true, Home: HomeNext, Page: "#/changes", Docs: "quickstart.md#step-5-of-5-find-the-affected-consumers",
		CLI: "pacto impact <old> <new>", MCP: "pacto_impact {old_ref, new_ref}", Tool: "pacto_impact"},
	{Name: "Add Pacto to CI", Group: "gate", Start: true, Docs: "ci.md#add-pacto-to-your-pipeline", CLI: "pacto ci init", Home: FirstRun},
	{Name: "Invite a teammate", Group: "deliver", Home: FirstRun, Page: "#/settings", Docs: "run-alone-or-small-team.md",
		CLI: "pacto block plan settings --values settings.yaml", MCP: "pacto_block_plan {kind: settings, values: {declare: {defaultApprovers: {bootstrap: [{name, issuer, subject}]}}}}", Tool: "pacto_block_plan",
		Caveat: "send the dashboard's sign-in link, then add them as an approver in the settings"},
	{Name: "Set a spending budget", Group: "gate", Home: FirstRun, Page: "#/settings?q=budget", Docs: "run-alone-or-small-team.md",
		CLI: "pacto block plan settings --values settings.yaml", MCP: "pacto_block_plan {kind: settings, values: {budget: {monthly: 20}}}", Tool: "pacto_block_plan",
		Caveat: "budget.monthly in the settings values; an agent is refused above it and a person confirms"},
	{Name: "Connect an agent", Group: "deliver", Start: true, Docs: "mcp-integration.md#connect-your-agent",
		CLI: "pacto mcp config", MCP: "pacto_capabilities {}", Tool: "pacto_capabilities"},
	{Name: "See what runs", Group: "see", Docs: "investigate-a-problem.md",
		CLI: "pacto fleet attention", MCP: "pacto_fleet_attention {}", Tool: "pacto_fleet_attention"},
	{Name: "Approve or reject a decision", Group: "deliver",
		CLI: "pacto delivery approve <operation> --decision approve"},
}

// FirstRun marks the steps Home lists for an empty or small fleet.
const FirstRun = "first-run"

// HomeNext marks the one step Home offers as its next action when a fleet
// past its first run has nothing to decide, fix or review.
const HomeNext = "next"

// FirstRunSteps is the steps Home lists while the fleet is empty or
// small, in registry order.
func FirstRunSteps() []Task {
	var out []Task
	for _, t := range Tasks() {
		if t.Home == FirstRun {
			out = append(out, t)
		}
	}
	return out
}

// combineTask is the dashboard's one composed-offering flow (decision D3),
// which the CLI and MCP refuse until the planner composes offerings.
var combineTask = Task{Name: "Combine blocks into one offering", Level: 2, Group: "deliver", Door: "catalog", Goal: "combine", Docs: "compose-blocks.md"}

// Tasks is the whole registry: the product tasks, then every task the
// builder does (Build).
func Tasks() []Task {
	out := make([]Task, 0, len(productTasks))
	for _, t := range productTasks {
		out = append(out, t.filled())
	}
	for _, t := range Build() {
		if t.Name != createService.Name { // createService opens both lists
			out = append(out, t)
		}
	}
	return out
}

// filled is t with its Command read from its CLI and its Mode from its
// Tool, so neither has a second copy to drift.
func (t Task) filled() Task {
	t.Command = commandOf(t.CLI)
	t.Mode = ModeOf(t.Tool)
	return t
}

// commandOf is the cobra path cli runs: its first one or two words after
// pacto, up to the first argument or flag.
func commandOf(cli string) string {
	words := strings.Fields(strings.TrimPrefix(cli, "pacto "))
	var path []string
	for _, w := range words[:min(2, len(words))] {
		if strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") != "" {
			break
		}
		path = append(path, w)
	}
	return strings.Join(path, " ")
}

// Start is every task listed under "Start here", in order.
func Start() []Task {
	var out []Task
	for _, t := range Tasks() {
		if t.Start {
			out = append(out, t)
		}
	}
	return out
}

// Build is every task the builder does, in the order of the levels: the
// service first, then the platform below it, then the platform plane.
func Build() []Task {
	out := []Task{
		createService,
		{Name: "Start from a golden path", Level: 1, Group: "deliver", Docs: "developers.md#golden-paths",
			CLI:  "pacto block plan golden-path/<name> --start golden-path:<golden path ref> --owner <team> --registry <registry>",
			MCP:  "pacto_block_plan {kind: golden-path, name, owner, start: {golden_path: <ref>}}",
			Tool: "pacto_block_plan", Goals: []string{"UC-GP-CREATE"}},
		{Name: "Add a database, a cache, a bucket or a queue", Level: 1, Group: "deliver", Docs: "developers.md#service",
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"db\",\"ref\":\"<offering>\",\"values\":{...}}]' --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name, ref, values}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Add a route, a public or internal address", Level: 1, Group: "deliver", Docs: "developers.md#service",
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"web\",\"ref\":\"<http-route>\",\"values\":{\"host\":\"<host>\",\"visibility\":\"public\",\"gateway\":\"<gateway service>\"}}]' --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name: web, ref: <route offering>, values: {host, visibility, gateway}}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Add a TLS certificate", Level: 1, Group: "deliver", Docs: "developers.md#service",
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"tls\",\"ref\":\"<certificate>\",\"values\":{...}}]' --attach tls=<route or empty> --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name: tls, ref, values}], attach: [{attachable: tls, target: <route or \"\">}]}}",
			Tool: "pacto_block_plan", Caveat: block.TLSCaveat, CaveatMCP: "a shared gateway's route uses its certificate; attach to the service only if the app serves TLS"},
		{Name: "Add a backup", Level: 1, Group: "deliver", Docs: "developers.md#service",
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"nightly\",\"ref\":\"<backup>\",\"values\":{...}}]' --attach nightly=<database> --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [...], attach: [{attachable: nightly, target: <database>}]}}",
			Tool: "pacto_block_plan"},
		previewTask,
		{Name: "Declare a temporary environment the service keeps", Level: 1, Group: "deliver", Docs: "preview-a-change.md",
			CLI:  "pacto block plan service/<name> --set 'add_environments=[{\"name\":\"pr-1\",\"lifetime\":\"temporary\",\"expires\":\"<time>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\",\"values\":" + block.PreviewValuesJSON + "}}]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {add_environments: [{name, lifetime: temporary, expires, offering: {ref, compatibility, values: " + block.PreviewValuesJSON + "}}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Publish a planned change", Level: 1, Group: "deliver", Docs: "developers.md#step-5-of-6-publish-a-version",
			CLI:  "pacto block publish --plan plan.json",
			MCP:  "pacto_block_publish {intent_digest, on_behalf_of}",
			Tool: "pacto_block_publish", Goals: []string{"UC-BUILD-WRITE"}},
		{Name: "Deliver a version to an environment", Level: 1, Group: "deliver", Docs: "developers.md#step-6-of-6-ship-through-stages",
			CLI:  "pacto delivery plan --stage <stage> --to <version>",
			MCP:  "pacto_delivery_operation_plan, then pacto_delivery_operation_propose {namespace, stage, to, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_plan"},
		// #706 B8: a published service no Stage delivers yet; the dashboard's Not delivered yet sends the same request. On a
		// cluster that reads no members it proposes on the cluster's one Stage of it (delivery.LocalRequest); on a hub a
		// person confirms it to sign one request per member, never an agent or the dashboard
		{Name: "Deliver a published service to its first environment", Level: 1, Group: "deliver", Page: "#/delivery", Docs: "developers.md#step-6-of-6-ship-through-stages",
			CLI:  "pacto delivery propose --service <service> --environment <first environment> --to <sha256 digest>",
			MCP:  "pacto_delivery_operation_plan {service, environment, to}",
			Tool: "pacto_delivery_operation_plan", Caveat: "On one cluster it proposes on the Stage its ladder placed; on a hub a person names the hub registry and confirms it, signing one request per member", CaveatMCP: "It plans the request; a person proposes it from the dashboard or the CLI, never an agent"},
		{Name: "Run a day-2 operation, such as a restart", Level: 1, Group: "deliver",
			CLI:  "pacto delivery propose --type restart --stage <stage> --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: restart, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Goals: []string{"UC-DAY2-OP"}},
		{Name: "Back up a data store now, or restore it from a backup", Level: 1, Group: "deliver", Docs: "offer-to-teams.md#restore-a-backup",
			CLI:  "pacto delivery propose --type backup --stage <stage> --restore-configuration <configuration> --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: backup or restore, restore_configuration, restore_snapshot, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Goals: []string{"UC-BACKUP"}, Caveat: block.RestoreCaveat, CaveatMCP: block.RestoreCaveatMCP},
		{Name: "Emergency access: elevate on a Stage, time-boxed", Level: 1, Group: "deliver",
			CLI:  "pacto delivery propose --type break-glass --stage <stage> --role edit --minutes 30 --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: break-glass, role, minutes, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Goals: []string{"UC-BREAK-GLASS"}, Caveat: block.BreakGlassCaveat},
		{Name: "Deprecate a service or remove a claim", Level: 1, Group: "deliver",
			CLI:  "pacto block plan service/<name> --set service.lifecycle.deprecated=<YYYY-MM-DD> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {\"service.lifecycle.deprecated\": <YYYY-MM-DD>}}, or edit: {remove_configuration_refs: [<claim>]}",
			Tool: "pacto_block_plan", Goals: []string{"UC-SERVICE-LIFECYCLE"}},
		{Name: "Accept a Backstage template as a golden path", Level: 1, Group: "deliver", Docs: "offer-to-teams.md#golden-path",
			CLI:  "pacto block plan golden-path/<name> --start inferred:<template> --backstage-url <url> --registry <registry>",
			MCP:  "pacto_block_plan {kind: golden-path, name, start: {inferred: <template>}}",
			Tool: "pacto_block_plan", Goals: []string{"UC-GP-ACCEPT"}},
		{Name: "Offer to teams", Level: 2, Group: "deliver", Door: "catalog", Goal: "offer", Docs: "offer-to-teams.md#offering",
			CLI:  "pacto block plan offering/<name> --implements <interface ref> --set adapter=<adapter ref> --owner <team> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, owner: <team>, edit: {implements: <interface ref>, adapter: <adapter ref>}}",
			Tool: "pacto_block_plan"},
		{Name: "Set an offering's platform values", Level: 2, Group: "deliver", Docs: "offer-to-teams.md#offering",
			CLI:  "pacto block plan offering/<name> --set adapterValues.<platform field>=<value> --set adapters.<env>.values.<platform field>=<value> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {adapterValues.<field>, adapters.<env>.values.<field>}}",
			Tool: "pacto_block_plan", Caveat: block.AdapterValuesCaveat, CaveatMCP: block.AdapterValuesCaveatMCP},
		{Name: "Compose several offerings in one service", Level: 1, Group: "deliver", Docs: "compose-blocks.md",
			CLI:    block.ComposeCLI,
			MCP:    findOffering + "then " + block.ComposeMCP,
			Tool:   "pacto_block_plan",
			Caveat: block.ComposeCaveat},
		combineTask,
		{Name: "Make an offering available in an environment, or take it away", Level: 2, Group: "deliver",
			CLI:  "pacto block plan ladder/<name> --set 'environments.<env>.offerings=[\"<offering name>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: ladder, name, edit: {\"environments.<env>.offerings\": [<offering name>]}}",
			Tool: "pacto_block_plan", Caveat: block.ListCaveat},
		{Name: "Browse the catalog by interface and test an adapter's conformance", Level: 3, Group: "see", Docs: "offer-to-teams.md#check-conformance",
			CLI:  "pacto block list --kind interface --registry <registry>",
			MCP:  "pacto_block_list {kind: interface}",
			Tool: "pacto_block_list", Goals: []string{"UC-INTERFACES"}, Caveat: block.ConformanceCaveat, CaveatMCP: block.ConformanceCaveatMCP},
		{Name: "Define an interface", Level: 3, Group: "deliver", Docs: "offer-to-teams.md#interface",
			CLI:  "pacto block plan interface/<name> --start scratch --set interface.category=<category> --set interface.family=<family> --set 'interface.outputs={\"keys\":[\"<key>\"]}' --set 'interface.conditions=[\"Ready\"]' --set 'interface.creates=[{\"group\":\"<api group>\"}]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, start: {scratch: {}}, edit: {\"interface.category\", \"interface.family\", \"interface.outputs\": {keys}, \"interface.conditions\": [Ready], \"interface.creates\": [{group}]}}, all required",
			Tool: "pacto_block_plan"},
		{Name: "Add a field teams fill to an interface, or change its default", Level: 3, Group: "deliver", Docs: "offer-to-teams.md#interface",
			CLI:  "pacto block plan interface/<name> --set 'core.properties.<field>={\"type\":\"integer\",\"default\":<value>,\"x-pacto-tier\":\"tunable\"}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, edit: {\"core.properties.<field>\": {type, default, \"x-pacto-tier\": tunable or contract}}}, with a default or core.required",
			Tool: "pacto_block_plan"},
		{Name: "Switch an offering's adapter in an environment", Level: 4, Group: "deliver", Docs: "offer-to-teams.md#adapter",
			CLI:  "pacto block plan offering/<name> --set adapters.<env>.ref=<adapter ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {\"adapters.<env>.ref\": <adapter ref>}}",
			Tool: "pacto_block_plan", Caveat: block.AdapterSwitchCaveat, CaveatMCP: block.AdapterSwitchCaveatMCP},
		{Name: "Install a producer and limit its scope", Level: 5, Door: "platform", Goal: "producer", Group: "deliver", Docs: "offer-to-teams.md#producer-and-scope",
			CLI:  "pacto block plan producer/<name> --values-json '{\"package\":\"<ref@digest>\",\"install\":[{\"member\":\"<cluster>\"}]}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: producer, name, values: {package, install}}",
			Tool: "pacto_block_plan"},
		{Name: "Limit the cloud accounts an offering's claims reach", Level: 5, Group: "deliver", Docs: "offer-to-teams.md#producer-and-scope",
			CLI:  "pacto block plan offering/<name> --set 'allowedAccounts=[\"<account>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {allowedAccounts: [<account>]}}; pacto_block_get {ref: producer/<name>, detail: install} reads the cloud identity",
			Tool: "pacto_block_plan"},
		{Name: "Add an environment from an offering", Level: 0, Door: "platform", Goal: "environment", Group: "deliver",
			CLI: "pacto block plan service/<service> --set 'add_environments=[{\"name\":\"<name>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\",\"values\":" + block.PreviewValuesJSON + "}}]' --registry <registry>, " +
				"publish it, then pacto block plan environment-offering/<name> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {add_environments: [{name, offering: {ref, compatibility, values: " + block.PreviewValuesJSON + "}}]}}, publish it, then pacto_block_plan {kind: environment-offering, name}",
			Tool: "pacto_block_plan", Caveat: block.EnvironmentCaveat, CaveatMCP: "a service declares it first"},
		{Name: "Change a Stage, its gates or its approvals", Level: 0, Group: "gate",
			CLI:  "pacto block plan stage/<name> --set spec.gates.errorBudget.min=10 --registry <registry>",
			MCP:  "pacto_block_plan {kind: stage, name, edit: {\"spec.gates.errorBudget.min\": 10}}; a new Stage takes its whole document as values",
			Tool: "pacto_block_plan"},
		{Name: "Add a gate to a promotion step", Level: 0, Door: "platform", Goal: "gate", Group: "gate",
			CLI:  "pacto block plan ladder/<name> --set 'ladders.<ladder>.gates.<from>><to>=[\"<gate block>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: ladder, name, edit: {\"ladders.<ladder>.gates.<from>><to>\": [<gate>]}}",
			Tool: "pacto_block_plan", Caveat: block.GateListCaveat},
		{Name: "Reinstall from an exported Helm chart", Level: 0, Group: "deliver",
			CLI:  "pacto export helm --registry <registry>",
			MCP:  "pacto_export {format: helm}",
			Tool: "pacto_export", Goals: []string{"UC-INSTALL"}, Caveat: block.InstallSettingsCaveat, CaveatMCP: block.InstallSettingsCaveatMCP},
		{Name: "Read a Stage's, a gate's or the path to production's schema first", Level: 0, Group: "see",
			CLI:  "pacto block get stage --detail input_schema",
			MCP:  "pacto_block_get {ref: stage, detail: input_schema} (or ref policy, ladder)",
			Tool: "pacto_block_get"},
	}
	for i := range out {
		out[i] = out[i].filled()
	}
	return out
}

// CaveatFor is t's caveat in the words of one surface: MCP arguments when
// mcp, else CLI flags.
func (t Task) CaveatFor(mcp bool) string {
	if mcp && t.CaveatMCP != "" {
		return t.CaveatMCP
	}
	return t.Caveat
}

// TaskIndexIntro opens every rendering of the build index: each level with
// what it changes, from block.BuildLevels.
var TaskIndexIntro = func() string {
	parts := make([]string, len(block.BuildLevels))
	for i, l := range block.BuildLevels {
		parts[i] = fmt.Sprintf("level %d, the %s: %s", i+1, l.Name, l.Changes)
	}
	return "Building is choosing how deep to go: " + strings.Join(parts, "; ") +
		". The platform plane (environments and Stages) is apart. An offering is found by its kind in the " +
		"catalog (pacto block list --kind offering --q <kind>, or --source catalogs). Every plan writes nothing; publishing a plan is a second step."
}()

// TaskIndexCLI is the build index as pacto block --help prints it: each
// builder task the CLI does, with its command.
func TaskIndexCLI() string {
	var b strings.Builder
	b.WriteString(TaskIndexIntro + "\n")
	for _, t := range Build() {
		if t.CLI == "" {
			continue // a hole gaps.yaml names
		}
		fmt.Fprintf(&b, "\n  %s (%s):\n    %s\n", t.Name, block.LevelName(t.Level), t.CLI)
		if c := t.CaveatFor(false); c != "" {
			fmt.Fprintf(&b, "    Note: %s.\n", c)
		}
	}
	return b.String()
}

// Door is one dashboard Build door: its title and its one line.
type Door struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Says  string `json:"says"`
}

// Doors are the three Build doors, in the order Build shows them: a task's
// Door names one by ID.
var Doors = []Door{
	{"service", "A service", "Start a new service or change one."},
	{"platform", "The platform", "Where services run and under which rules."},
	{"catalog", "The catalog", "What teams can use, as deep as you need:"},
}
