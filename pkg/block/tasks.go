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
	Caveat string `json:"caveat,omitempty"`
}

// findOffering is how a task that uses an offering finds it in the
// catalog, by its kind.
const findOffering = "find it with pacto_block_list {kind: offering, q: <kind>} or source catalogs; "

// previewTask tries a change in a temporary environment.
var previewTask = Task{Name: "Preview a change in a temporary environment", Level: 1,
	CLI:  "pacto block preview --plan plan.json --ttl 4h --values '" + PreviewValuesJSON + "'",
	MCP:  "pacto_block_publish {intent_digest, preview: {offering: vcluster, values: {class: vcluster-small}}}",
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
			Tool: "pacto_block_plan", Caveat: TLSCaveat},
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
			MCP:  "pacto_block_publish {intent_digest}",
			Tool: "pacto_block_publish"},
		{Name: "Deliver a version to an environment", Level: 1,
			CLI:  "pacto delivery plan --stage <stage> --to <version>",
			MCP:  "pacto_delivery_operation_plan, then pacto_delivery_operation_propose",
			Tool: "pacto_delivery_operation_plan", Mode: "--delivery"},
		{Name: "Offer infrastructure to teams as an offering", Level: 2,
			CLI:  "pacto block plan offering/<name> --implements <interface ref> --set adapter=<adapter ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {implements: <interface ref>, adapter: <adapter ref>}}",
			Tool: "pacto_block_plan"},
		{Name: "Change the adapter or platform values an offering's consumers get, by default or per environment", Level: 2,
			CLI:  "pacto block plan offering/<name> --set adapter=<adapter ref> --set adapterValues.<platform field>=<value> --set adapters.<env>.ref=<adapter ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {adapter: <adapter ref>, \"adapterValues.<field>\": <value>, \"adapters.<env>.ref\": <adapter ref>}}; a value set once is every consumer's default, adapters.<env> overrides it in one environment",
			Tool: "pacto_block_plan"},
		{Name: "Compose several offerings into one", Level: 2,
			CLI:    "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"db\",\"ref\":\"<offering>\",\"values\":{...}}]' --registry <registry>",
			MCP:    findOffering + "then pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [one entry per offering]}}",
			Tool:   "pacto_block_plan",
			Caveat: ComposeCaveat},
		{Name: "Make an offering available in an environment, or take it away", Level: 2,
			CLI:  "pacto block plan ladder/<name> --set 'environments.<env>.offerings=[\"<offering name>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: ladder, name, edit: {\"environments.<env>.offerings\": [<offering name>]}}; the platform map lists, per environment, the offerings its services may use",
			Tool: "pacto_block_plan", Caveat: ListCaveat},
		{Name: "Define an interface", Level: 3,
			CLI:  "pacto block plan interface/<name> --start scratch --set interface.category=<category> --set interface.family=<family> --set 'interface.outputs={\"keys\":[\"<key>\"]}' --set 'interface.conditions=[\"Ready\"]' --set 'interface.creates=[{\"group\":\"<api group>\"}]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, start: {scratch: {}}, edit: {\"interface.category\", \"interface.family\", \"interface.outputs\": {keys}, \"interface.conditions\": [Ready], \"interface.creates\": [{group}]}}; a new interface needs each of them",
			Tool: "pacto_block_plan"},
		{Name: "Add a field the teams fill to an interface, with the default a consumer gets", Level: 3,
			CLI:  "pacto block plan interface/<name> --set 'core.properties.<field>={\"type\":\"integer\",\"default\":<value>,\"x-pacto-tier\":\"tunable\"}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: interface, name, edit: {\"core.properties.<field>\": {type, default, \"x-pacto-tier\": tunable or contract}}}; a field needs a default or a core.required entry, and its tier says whether it may differ per environment",
			Tool: "pacto_block_plan"},
		{Name: "Change or add an adapter", Level: 4,
			CLI:  "pacto block plan adapter/<name> --start scratch --implements <interface ref> --registry <registry>",
			MCP:  "pacto_block_plan {kind: adapter, name, start: {scratch: {}}, edit: {implements: <interface ref>}}; an adapter that exists changes with edit alone",
			Tool: "pacto_block_plan"},
		{Name: "Install a producer and limit its scope", Level: 5,
			CLI:  "pacto block plan producer/<name> --values-json '{\"package\":\"<ref@digest>\",\"install\":[{\"member\":\"<cluster>\"}]}' --registry <registry>",
			MCP:  "pacto_block_plan {kind: producer, name, values: {package, install}}",
			Tool: "pacto_block_plan"},
		{Name: "Limit the cloud accounts an offering's claims reach", Level: 5,
			CLI:  "pacto block plan offering/<name> --set 'allowedAccounts=[\"<account>\"]' --registry <registry>",
			MCP:  "pacto_block_plan {kind: offering, name, edit: {allowedAccounts: [<account>]}}; each account is one the cloud identity of the offering's producer names (pacto_block_get {ref: producer/<name>, detail: install})",
			Tool: "pacto_block_plan"},
		{Name: "Add an environment from an offering", Level: 0,
			CLI: "pacto block plan service/<service> --set 'add_environments=[{\"name\":\"<name>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\"}}]' --registry <registry>, " +
				"publish it, then pacto block plan environment-offering/<name> --registry <registry>",
			MCP:  "pacto_block_plan {kind: service, name: <service>, edit: {add_environments: [{name, offering: {ref, compatibility}}]}}, publish it, then pacto_block_plan {kind: environment-offering, name}",
			Tool: "pacto_block_plan", Caveat: EnvironmentCaveat},
		{Name: "Change a Stage, its gates or its approvals", Level: 0,
			CLI:  "pacto block plan stage/<name> --set 'spec.gates.vulnerabilities.minSeverity=critical' --registry <registry>",
			MCP:  "pacto_block_plan {kind: stage, name, edit: {\"spec.gates.vulnerabilities.minSeverity\": critical}}; a new Stage takes its whole document as values (pacto block get stage --detail input_schema)",
			Tool: "pacto_block_plan"},
		{Name: "Read the schema of a Stage, a policy or the platform map before you write one", Level: 0,
			CLI:  "pacto block get stage --detail input_schema",
			MCP:  "pacto_block_get {ref: stage, detail: input_schema} (or ref policy, ladder)",
			Tool: "pacto_block_get"},
	}
}

// ComposeCaveat says composition is not in this release (unified audit
// V22): an offering made of other offerings cannot be published yet, so a
// service names each offering it uses, one configuration each.
const ComposeCaveat = "an offering made of other offerings is not in this release yet; until it is, add each offering to the service, one configuration entry each"

// ListCaveat is the caveat of a task that sets a list (unified audit
// W24): the value replaces the list, and the plan lists what it removes.
const ListCaveat = "the value is the environment's whole list: name every offering it keeps, as the plan lists each one it adds or removes"

// EnvironmentCaveat is the environment task's caveat (unified audit W24):
// an environment is planned only once a service declares it, else the
// plan is refused EnvironmentNotDeclared.
const EnvironmentCaveat = "a service declares the environment first; until one does, its plan is refused EnvironmentNotDeclared"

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

// levelNames are the words each level reads as.
var levelNames = map[int]string{0: "platform plane", 1: "level 1, service", 2: "level 2, offering", 3: "level 3, interface",
	4: "level 4, adapter", 5: "level 5, producer and scope"}

// LevelName is how a task's level reads.
func LevelName(level int) string { return levelNames[level] }

// TaskIndexIntro opens every rendering of the task index.
const TaskIndexIntro = "Building is choosing how deep to go: level 1 is the service, level 2 an offering, level 3 an interface, level 4 an adapter " +
	"and level 5 a producer and its scope; the platform plane (environments and Stages) is apart. An offering is found by its kind in the " +
	"catalog (pacto block list --kind offering --q <kind>, or --source catalogs). Every plan writes nothing; publishing a plan is a second step."

// TaskIndexCLI is the task index as pacto --help and pacto block --help
// print it: each task with its command.
func TaskIndexCLI() string {
	var b strings.Builder
	b.WriteString(TaskIndexIntro + "\n")
	for _, t := range Tasks() {
		fmt.Fprintf(&b, "\n  %s (%s):\n    %s\n", t.Name, LevelName(t.Level), t.CLI)
		if t.Caveat != "" {
			fmt.Fprintf(&b, "    Note: %s.\n", t.Caveat)
		}
	}
	return b.String()
}

// TaskIndexMCP is the task index as the MCP instructions and the agent
// context say it: each task with its tool call.
func TaskIndexMCP() string {
	parts := make([]string, 0, len(Tasks()))
	for _, t := range Tasks() {
		part := t.Name + ": " + t.MCP
		if t.Caveat != "" {
			part += " (" + t.Caveat + ")"
		}
		parts = append(parts, part)
	}
	return "What you can build, by task: " + strings.Join(parts, "; ") + "."
}
