package block

import (
	"fmt"
	"strings"
)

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

// ComposeCLI and ComposeMCP are how a service composes several offerings,
// the compose task's call.
const (
	ComposeCLI = "pacto block plan service/<name> --set 'add_configuration_refs=[{\"name\":\"db\",\"ref\":\"<offering>\",\"values\":{...}}]' --registry <registry>"
	ComposeMCP = "pacto_block_plan {kind: service, name, edit: {add_configuration_refs: [one entry per offering]}}"
)

// ComposedOfferingCLI and ComposedOfferingMCP plan a composed offering
// (D3): the combine task's calls and the next step of a comma in
// implements. A service adds it as one configuration and claims its parts.
const (
	ComposedOfferingCLI = `pacto block plan offering/<name> --set 'parts=[{"name":"db","ref":"<offering ref>","values":{...},"open":["<field>"]},...]' --owner <team> --registry <registry>`
	ComposedOfferingMCP = "pacto_block_plan {kind: offering, name, owner, edit: {parts: [{name, ref, values, open}, ...]}}"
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
		"the adapter's input schema lists them, and an adapter may have none; a field teams fill takes its default from the offering's overlay, else the interface"
	AdapterValuesCaveatMCP = "the adapter's platform-owned fields only, maybe none; teams' defaults are the offering's overlay's, else the interface's"
)

// OverlayCaveat is the overlay task's caveat (D2): the overlay narrows the
// interface's fields teams fill, so a wider limit, a default outside the
// interface's or a field the interface lacks is refused.
const OverlayCaveat = "the overlay only narrows the interface: a wider limit, a default outside it or a new field is refused (OverlayWidens), and a hidden field needs a default"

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
const (
	InstallSettingsCaveat    = "its settings change with pacto block plan settings"
	InstallSettingsCaveatMCP = "its settings change with pacto_block_plan {kind: settings}"
)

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
