package tasks

// Merge is one command the CLI folded into another (product review #706,
// section 4.4, decision D10): Old runs as New with Flags in front of the
// caller's arguments, and stays a hidden alias for exactly one release.
// MCPOld and MCPNew are the MCP twin of the merge, when it has one.
type Merge struct {
	Old, New string
	// Flags select the old behaviour on New. A flag Old already has keeps
	// its meaning; a flag with no value is a switch; a flag with a value is
	// one value of a choice New offers.
	Flags          []string
	MCPOld, MCPNew string
	Why            string
	// Since is the newest published CLI release when the merge was made
	// (units.cli.version of release/release-manifest.json): the alias
	// ships in the release after it and is removed in the one after that.
	Since string
}

// mergedInReleaseC is the published release release C's merges and flag
// merges follow.
const mergedInReleaseC = "4.6.1"

// Merges are every merged command, read by internal/cli (the hidden
// aliases and the flags New gains) and, for the MCP twins, by internal/mcp.
var Merges = []Merge{
	{Old: "pack", New: "publish", Flags: []string{"--archive"}, Why: "writing a bundle archive is publishing to a file", Since: mergedInReleaseC},
	{Old: "push", New: "publish", Flags: []string{"--ref"}, Why: "pushing one bundle to a reference is publishing it there", Since: mergedInReleaseC},
	{Old: "block check", New: "validate", Flags: []string{"--block"}, Why: "checking a block runs the checks validate runs", Since: mergedInReleaseC},
	{Old: "evidence keygen", New: "key generate", Flags: []string{"--purpose", "evidence"}, Why: "an evidence key is one purpose of a signing key", Since: mergedInReleaseC},
	{Old: "fleet entity", New: "fleet get", Flags: []string{"--entity"}, MCPOld: "pacto_fleet_entity", MCPNew: "pacto_fleet_get", Why: "one command inspects one thing", Since: mergedInReleaseC},
	{Old: "fleet neighborhood", New: "fleet get", Flags: []string{"--depth", "1"}, MCPOld: "pacto_fleet_neighborhood", MCPNew: "pacto_fleet_get", Why: "a neighborhood is a service read to a depth", Since: mergedInReleaseC},
	{Old: "fleet graph", New: "fleet map", Flags: []string{"--traverse"}, MCPOld: "pacto_fleet_graph", MCPNew: "pacto_fleet_map", Why: "one command draws the fleet", Since: mergedInReleaseC},
	{Old: "graph", New: "fleet map", Flags: []string{"--resolve"}, Why: "one command draws the fleet", Since: mergedInReleaseC},
	{Old: "fleet status", New: "fleet attention", Flags: []string{"--by-category"}, MCPOld: "pacto_fleet_status", MCPNew: "pacto_fleet_attention", Why: "one command lists what needs attention", Since: mergedInReleaseC},
	{Old: "fleet overview", New: "fleet attention", Flags: []string{"--summary"}, MCPOld: "pacto_fleet_overview", MCPNew: "pacto_fleet_attention", Why: "the summary is what needs attention, counted", Since: mergedInReleaseC},
	{Old: "delivery environments", New: "delivery status", Flags: []string{"--view", "environments"}, MCPOld: "pacto_delivery_environments", MCPNew: "pacto_delivery_status", Why: "one command says where each Stage stands", Since: mergedInReleaseC},
	{Old: "delivery steps", New: "delivery status", Flags: []string{"--view", "steps"}, MCPOld: "pacto_delivery_steps", MCPNew: "pacto_delivery_status", Why: "one command says where each Stage stands", Since: mergedInReleaseC},
	{Old: "delivery candidates", New: "delivery status", Flags: []string{"--view", "candidates"}, MCPOld: "pacto_delivery_candidates", MCPNew: "pacto_delivery_status", Why: "one command says where each Stage stands", Since: mergedInReleaseC},
	{Old: "delivery lifecycle", New: "delivery history", Flags: []string{"--view", "lifecycle"}, MCPOld: "pacto_delivery_lifecycle", MCPNew: "pacto_delivery_history", Why: "one command says what happened", Since: mergedInReleaseC},
	{Old: "delivery blame", New: "delivery history", Flags: []string{"--view", "blame"}, MCPOld: "pacto_delivery_blame", MCPNew: "pacto_delivery_history", Why: "one command says what happened", Since: mergedInReleaseC},
}

// FlagMerges are the flags renamed under the glossary's names: the old
// name stays a hidden alias of the new one for exactly one release (D10),
// the release after mergedInReleaseC (TestAliasesLiveOneRelease).
var FlagMerges = map[string]string{
	"mira-source": "service-map-source",
	"mira-url":    "service-map-url",
}

// Groups are the steps of the promise root help groups commands by, then
// the utilities that are none of them.
var Groups = []struct{ ID, Title string }{{"see", "See:"}, {"gate", "Gate:"}, {"deliver", "Deliver:"}, {"also", "Also:"}}

// CommandGroups are the groups of the top-level commands no task runs; a
// task's group wins for a command a task runs.
var CommandGroups = map[string]string{
	"dashboard": "see", "stats": "see", "run": "see", "otel": "see", "agent": "see", "explain": "see", "skills": "see",
	"lock": "gate", "migrate": "gate", "key": "gate", "evidence": "gate",
	"block": "deliver", "delivery": "deliver", "cluster": "deliver", "bootstrap": "deliver", "pull": "deliver",
	"export": "deliver", "generate": "deliver", "doc": "deliver", "publish": "deliver", "sandbox": "deliver",
	"login": "also", "logout": "also", "version": "also", "update": "also", "completion": "also",
}
