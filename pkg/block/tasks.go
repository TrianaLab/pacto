package block

import (
	"fmt"
	"strings"
)

// Task is one thing a person or an agent builds, with the one CLI path and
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
	// every stdio server.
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
}

// findOffering is how a task that uses an offering finds it in the
// catalog, by its kind; FindTheOffering is what the MCP index reads in its
// place, once its first sentence said how (every task's own call then
// starts with "then").
const (
	findOffering    = "find it with pacto_block_list {kind: offering, q: <kind>} or source catalogs; "
	FindTheOffering = "find the offering, "
)

// previewTask tries a change in a temporary environment.
var previewTask = Task{Name: "Preview a change in a temporary environment", Level: 1,
	CLI:  "pacto block preview --plan plan.json --ttl 4h --values '" + PreviewValuesJSON + "'",
	MCP:  "pacto_block_publish {intent_digest, on_behalf_of, preview: {offering: vcluster, values: {class: vcluster-small}}}",
	Tool: "pacto_block_publish"}

// PreviewTask is the task that tries a change in a temporary environment,
// the next step of an edit that declares one (cold test 10, B8).
func PreviewTask() Task { return previewTask }

// Tasks are every task the builder does, in the order of the levels: the
// service first, then the platform below it, then the platform plane.
func Tasks() []Task {
	return []Task{
		{Name: "Create a service", Level: 1,
			CLI:  "pacto block plan service/<name> --start scratch --owner <team> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, owner, start: {scratch: {}}}",
			Tool: "pacto_block_plan"},
		{Name: "Start from a golden path", Level: 1,
			CLI:  "pacto block plan golden-path/<name> --start golden-path:<golden path ref> --owner <team> --registry <registry>",
			MCP:  "pacto_block_plan {kind: golden-path, name, owner, start: {golden_path: <ref>}}",
			Tool: "pacto_block_plan", Goals: []string{"UC-GP-CREATE"}},
		{Name: "Add a database, a cache, a bucket or a queue", Level: 1,
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"db\",\"ref\":\"<offering>\",\"values\":{...}}]' --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name, ref, values}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Add a route, a public or internal address", Level: 1,
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"web\",\"ref\":\"<http-route>\",\"values\":{\"host\":\"<host>\",\"visibility\":\"public\",\"gateway\":\"<gateway service>\"}}]' --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name: web, ref: <route offering>, values: {host, visibility, gateway}}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Add a TLS certificate", Level: 1,
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"tls\",\"ref\":\"<certificate>\",\"values\":{...}}]' --attach tls=<route or empty> --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [{name: tls, ref, values}], attach: [{attachable: tls, target: <route or \"\">}]}}",
			Tool: "pacto_block_plan", Caveat: TLSCaveat, CaveatMCP: "a shared gateway's route uses its certificate; attach to the service only if the app serves TLS"},
		{Name: "Add a backup", Level: 1,
			CLI:  "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"nightly\",\"ref\":\"<backup>\",\"values\":{...}}]' --attach nightly=<database> --registry <registry>",
			MCP:  findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [...], attach: [{attachable: nightly, target: <database>}]}}",
			Tool: "pacto_block_plan"},
		previewTask,
		{Name: "Declare a temporary environment the service keeps", Level: 1,
			CLI:  "pacto block plan service/<name> --set 'add_environments=[{\"name\":\"pr-1\",\"lifetime\":\"temporary\",\"expires\":\"<time>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\",\"values\":" + PreviewValuesJSON + "}}]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {add_environments: [{name, lifetime: temporary, expires, offering: {ref, compatibility, values: " + PreviewValuesJSON + "}}]}}",
			Tool: "pacto_block_plan"},
		{Name: "Publish a planned change", Level: 1,
			CLI:  "pacto block publish --plan plan.json",
			MCP:  "pacto_block_publish {intent_digest, on_behalf_of}",
			Tool: "pacto_block_publish", Goals: []string{"UC-BUILD-WRITE"}},
		{Name: "Deliver a version to an environment", Level: 1,
			CLI:  "pacto delivery plan --stage <stage> --to <version>",
			MCP:  "pacto_delivery_operation_plan, then pacto_delivery_operation_propose {namespace, stage, to, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_plan", Mode: "--delivery"},
		{Name: "Run a day-2 operation, such as a restart", Level: 1,
			CLI:  "pacto delivery propose --type restart --stage <stage> --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: restart, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Mode: "--delivery", Goals: []string{"UC-DAY2-OP"}},
		{Name: "Back up a data box now, or restore it from a backup", Level: 1,
			CLI:  "pacto delivery propose --type backup --stage <stage> --restore-configuration <configuration> --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: backup or restore, restore_configuration, restore_snapshot, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Mode: "--delivery", Goals: []string{"UC-BACKUP"}, Caveat: RestoreCaveat, CaveatMCP: RestoreCaveatMCP},
		{Name: "Emergency access: elevate on a Stage, time-boxed", Level: 1,
			CLI:  "pacto delivery propose --type break-glass --stage <stage> --role edit --minutes 30 --reason <why>",
			MCP:  "pacto_delivery_operation_propose {namespace, stage, type: break-glass, role, minutes, reason, on_behalf_of}",
			Tool: "pacto_delivery_operation_propose", Mode: "--delivery", Goals: []string{"UC-BREAK-GLASS"}, Caveat: BreakGlassCaveat},
		{Name: "Deprecate a service or remove a claim", Level: 1,
			CLI:  "pacto block plan service/<name> --set service.lifecycle.deprecated=<YYYY-MM-DD> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {\"service.lifecycle.deprecated\": <YYYY-MM-DD>}}, or edit: {remove_configuration_refs: [<claim>]}",
			Tool: "pacto_block_plan", Goals: []string{"UC-SERVICE-LIFECYCLE"}},
		{Name: "Accept a Backstage template as a golden path", Level: 1,
			CLI:  "pacto block plan golden-path/<name> --start inferred:<template> --backstage-url <url> --registry <registry>",
			MCP:  "pacto_block_plan {kind: golden-path, name, start: {inferred: <template>}}",
			Tool: "pacto_block_plan", Goals: []string{"UC-GP-ACCEPT"}},
		{Name: "Offer infrastructure to teams as an offering", Level: 2,
			CLI:  "pacto block plan offering/<name> --implements <interface ref> --set adapter=<adapter ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {implements: <interface ref>, adapter: <adapter ref>}}",
			Tool: "pacto_block_plan"},
		{Name: "Set an offering's platform values", Level: 2,
			CLI:  "pacto block plan offering/<name> --set adapterValues.<platform field>=<value> --set adapters.<env>.values.<platform field>=<value> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {adapterValues.<field>, adapters.<env>.values.<field>}}",
			Tool: "pacto_block_plan", Caveat: AdapterValuesCaveat, CaveatMCP: AdapterValuesCaveatMCP},
		{Name: "Compose several offerings in one service", Level: 1,
			CLI:    ComposeCLI,
			MCP:    findOffering + "then " + ComposeMCP,
			Tool:   "pacto_block_plan",
			Caveat: ComposeCaveat},
		{Name: "Make an offering available in an environment, or take it away", Level: 2,
			CLI:  "pacto block plan ladder/<name> --set 'environments.<env>.offerings=[\"<offering name>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: ladder, name, edit: {\"environments.<env>.offerings\": [<offering name>]}}",
			Tool: "pacto_block_plan", Caveat: ListCaveat},
		{Name: "Browse the catalog by interface and test an adapter's conformance", Level: 3,
			CLI:  "pacto block list --kind interface --registry <registry>",
			MCP:  "pacto_block_list {kind: interface}",
			Tool: "pacto_block_list", Goals: []string{"UC-INTERFACES"}, Caveat: ConformanceCaveat, CaveatMCP: ConformanceCaveatMCP},
		{Name: "Define an interface", Level: 3,
			CLI:  "pacto block plan interface/<name> --start scratch --set interface.category=<category> --set interface.family=<family> --set 'interface.outputs={\"keys\":[\"<key>\"]}' --set 'interface.conditions=[\"Ready\"]' --set 'interface.creates=[{\"group\":\"<api group>\"}]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, start: {scratch: {}}, edit: {\"interface.category\", \"interface.family\", \"interface.outputs\": {keys}, \"interface.conditions\": [Ready], \"interface.creates\": [{group}]}}, all required",
			Tool: "pacto_block_plan"},
		{Name: "Add a field teams fill to an interface, with its default", Level: 3,
			CLI:  "pacto block plan interface/<name> --set 'core.properties.<field>={\"type\":\"integer\",\"default\":<value>,\"x-pacto-tier\":\"tunable\"}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, edit: {\"core.properties.<field>\": {type, default, \"x-pacto-tier\": tunable or contract}}}, with a default or core.required",
			Tool: "pacto_block_plan"},
		{Name: "Switch an offering's adapter in an environment", Level: 4,
			CLI:  "pacto block plan offering/<name> --set adapters.<env>.ref=<adapter ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {\"adapters.<env>.ref\": <adapter ref>}}",
			Tool: "pacto_block_plan", Caveat: AdapterSwitchCaveat, CaveatMCP: AdapterSwitchCaveatMCP},
		{Name: "Install a producer and limit its scope", Level: 5,
			CLI:  "pacto block plan producer/<name> --values-json '{\"package\":\"<ref@digest>\",\"install\":[{\"member\":\"<cluster>\"}]}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: producer, name, values: {package, install}}",
			Tool: "pacto_block_plan"},
		{Name: "Limit the cloud accounts an offering's claims reach", Level: 5,
			CLI:  "pacto block plan offering/<name> --set 'allowedAccounts=[\"<account>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {allowedAccounts: [<account>]}}; pacto_block_get {ref: producer/<name>, detail: install} reads the cloud identity",
			Tool: "pacto_block_plan"},
		{Name: "Add an environment from an offering", Level: 0,
			CLI: "pacto block plan service/<service> --set 'add_environments=[{\"name\":\"<name>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\",\"values\":" + PreviewValuesJSON + "}}]' --registry <registry>, " +
				"publish it, then pacto block plan environment-offering/<name> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name, edit: {add_environments: [{name, offering: {ref, compatibility, values: " + PreviewValuesJSON + "}}]}}, publish it, then pacto_block_plan {kind: environment-offering, name}",
			Tool: "pacto_block_plan", Caveat: EnvironmentCaveat, CaveatMCP: "a service declares it first"},
		{Name: "Change a Stage, its gates or its approvals", Level: 0,
			CLI:  "pacto block plan stage/<name> --set spec.gates.errorBudget.min=10 --registry <registry>",
			MCP:  "pacto_block_plan {kind: stage, name, edit: {\"spec.gates.errorBudget.min\": 10}}; a new Stage takes its whole document as values",
			Tool: "pacto_block_plan"},
		{Name: "Add a gate to a promotion step", Level: 0,
			CLI:  "pacto block plan ladder/<name> --set 'ladders.<ladder>.gates.<from>><to>=[\"<gate block>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: ladder, name, edit: {\"ladders.<ladder>.gates.<from>><to>\": [<gate>]}}",
			Tool: "pacto_block_plan", Caveat: GateListCaveat},
		{Name: "Reinstall from an exported Helm chart", Level: 0,
			CLI:  "pacto export helm --registry <registry>",
			MCP:  "pacto_export {format: helm}",
			Tool: "pacto_export", Mode: "--fleet", Goals: []string{"UC-INSTALL"}, Caveat: InstallSettingsCaveat},
		{Name: "Read a Stage's, a policy's or the platform map's schema first", Level: 0,
			CLI:  "pacto block get stage --detail input_schema",
			MCP:  "pacto_block_get {ref: stage, detail: input_schema} (or ref policy, ladder)",
			Tool: "pacto_block_get"},
	}
}

// CaveatFor is t's caveat in the words of one surface: MCP arguments when
// mcp, else CLI flags.
func (t Task) CaveatFor(mcp bool) string {
	if mcp && t.CaveatMCP != "" {
		return t.CaveatMCP
	}
	return t.Caveat
}

// ConformanceCaveat and ConformanceCaveatMCP name how an adapter's
// conformance is read once the interface is found.
const (
	ConformanceCaveat    = "then pacto block test adapter/<name> tests its conformance"
	ConformanceCaveatMCP = "then pacto_block_test {ref: adapter/<name>}"
)

// RestoreCaveat and RestoreCaveatMCP are the backup task's caveat: a
// restore overwrites what the data box holds now, so a person approves it.
const (
	RestoreCaveat    = "a restore is --type restore with --restore-snapshot <snapshot>; a person approves it, and --restore-target-namespace <namespace> restores beside the data"
	RestoreCaveatMCP = "a person approves a restore; restore_target_namespace restores beside the data"
)

// BreakGlassCaveat is the break-glass task's caveat: elevation is never an
// RBAC edit and never the agent's own.
const BreakGlassCaveat = "never an RBAC edit; another person approves it"

// ComposeCaveat says composition is not in this release (unified audit
// V22): an offering made of other offerings cannot be published yet, so a
// service names each offering it uses, one configuration each.
const ComposeCaveat = "an offering of offerings is not in this release yet"

// ComposeCLI and ComposeMCP are how a service composes several offerings,
// the compose task's call and the next step of a refused offering of
// offerings.
const (
	ComposeCLI = "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"db\",\"ref\":\"<offering>\",\"values\":{...}}]' --registry <registry>"
	ComposeMCP = "pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [one entry per offering]}}"
)

// ListCaveat is the caveat of a task that sets a list (unified audit
// W24): the value replaces the list, and the plan lists what it removes.
const ListCaveat = "the list replaces the environment's: name each offering it keeps"

// GateListCaveat is the gate task's caveat (unified audit R8-33): the value
// is the step's whole list, so naming every gate it keeps only adds one.
const GateListCaveat = "the list replaces the step's: name each gate it keeps"

// AdapterValuesCaveat and AdapterValuesCaveatMCP say what an offering's
// platform values are (unified audit R8-33, R12-35, RC80): only the bound
// adapter's platform-owned fields, which its input schema lists and which
// an adapter may have none of; the defaults of the fields teams fill are
// the interface's, one level down.
const (
	AdapterValuesCaveat = "an offering sets only the bound adapter's platform-owned fields, a default and limit for every service using it; " +
		"the adapter's input schema lists them, and an adapter may have none; a field teams fill takes its default from the interface"
	AdapterValuesCaveatMCP = "the adapter's platform-owned fields only, maybe none; teams' defaults are the interface's"
)

// AdapterSwitchCaveat and AdapterSwitchCaveatMCP are the level 4 task's
// caveat (unified audit R12-33, RC90): the binding names the adapter, per
// environment, by default or per class; a new adapter is written first.
const (
	AdapterSwitchCaveat = "adapter=<adapter ref> switches it everywhere, adapterByClass.<class> or adapters.<env>.classes.<class> per class; " +
		"a new adapter first: pacto block plan adapter/<name> --start scratch --implements <interface ref>"
	AdapterSwitchCaveatMCP = "or adapter, adapterByClass.<class>, adapters.<env>.classes.<class>; a new adapter first: kind: adapter, start: {scratch: {}}"
)

// InstallSettingsCaveat names the other path of installing: the
// installation's own settings, planned as a block (unified audit R12-36).
const InstallSettingsCaveat = "its settings change with pacto block plan settings"

// EnvironmentCaveat is the environment task's caveat (unified audit W24):
// an environment is planned only once a service declares it, else the
// plan is refused EnvironmentNotDeclared.
const EnvironmentCaveat = "a service declares it first, else the plan is refused EnvironmentNotDeclared"

// TLSCaveat is the certificate task's caveat (cold test r18 R18-2): a
// route through a shared gateway is served the gateway's certificate.
const TLSCaveat = "a route through a shared gateway uses the gateway's certificate; attach to the service only if the app serves TLS"

// A is kind with its indefinite article, as a sentence names it: an
// offering, an interface, a service (unified audit U53).
func A(kind Kind) string {
	if strings.ContainsRune("aeiou", rune(string(kind)[0])) {
		return "an " + string(kind)
	}
	return "a " + string(kind)
}

// BuildLevel is one level of building: its name and what it changes.
type BuildLevel struct {
	Name    string `json:"name"`
	Changes string `json:"changes"`
}

// BuildLevels are the levels of building, level 1 first: the one level
// record the dashboard's step down says (BUILD_LEVELS in its vocabulary,
// held equal by a test), the CLI help and the MCP index say, so "How is
// this made?" reads the same everywhere (unified audit R12-33, RC90).
var BuildLevels = []BuildLevel{
	{"service", "the offerings it uses and its values"},
	{"offering", "what teams can request and how it is built"},
	{"interface", "the fields a team fills, the same on every platform"},
	{"adapter", "how this platform turns a request into resources"},
	{"producer and scope", "what creates the resources and where it may act"},
}

// LevelName is how a task's level reads: "level <n>, <name>", or the
// platform plane for 0.
func LevelName(level int) string {
	if level < 1 || level > len(BuildLevels) {
		return "platform plane"
	}
	return fmt.Sprintf("level %d, %s", level, BuildLevels[level-1].Name)
}

// StepDownSaid is the one "How is this made?" sentence of level: what the
// level below changes, the words the dashboard's step down says.
func StepDownSaid(level int) string {
	if level < 1 || level >= len(BuildLevels) {
		return "The deepest level."
	}
	down := BuildLevels[level]
	return "How is this made? One level down, the " + down.Name + ": " + down.Changes + "."
}

// TaskIndexIntro opens every rendering of the task index: each level with
// what it changes, from BuildLevels.
var TaskIndexIntro = func() string {
	parts := make([]string, len(BuildLevels))
	for i, l := range BuildLevels {
		parts[i] = fmt.Sprintf("level %d, the %s: %s", i+1, l.Name, l.Changes)
	}
	return "Building is choosing how deep to go: " + strings.Join(parts, "; ") +
		". The platform plane (environments and Stages) is apart. An offering is found by its kind in the " +
		"catalog (pacto block list --kind offering --q <kind>, or --source catalogs). Every plan writes nothing; publishing a plan is a second step."
}()

// TaskIndexCLI is the task index as pacto --help and pacto block --help
// print it: each task with its command.
func TaskIndexCLI() string {
	var b strings.Builder
	b.WriteString(TaskIndexIntro + "\n")
	for _, t := range Tasks() {
		fmt.Fprintf(&b, "\n  %s (%s):\n    %s\n", t.Name, LevelName(t.Level), t.CLI)
		if c := t.CaveatFor(false); c != "" {
			fmt.Fprintf(&b, "    Note: %s.\n", c)
		}
	}
	return b.String()
}

// TaskIndexMCP is the task index as the MCP instructions and the agent
// context say it: each task with its tool call.
func TaskIndexMCP() string {
	parts := make([]string, 0, len(Tasks()))
	for _, t := range Tasks() {
		// the offering a task uses is found as the index's first sentence says, once
		part := t.Name + ": " + strings.Replace(t.MCP, findOffering, FindTheOffering, 1)
		if c := t.CaveatFor(true); c != "" {
			part += " (" + c + ")"
		}
		parts = append(parts, part)
	}
	return "What you can build, by task (" + strings.TrimSuffix(findOffering, "; ") + " finds an offering a task uses): " + strings.Join(parts, "; ") + "."
}
