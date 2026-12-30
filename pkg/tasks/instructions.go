package tasks

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// AgentContextURI is the resource every server serves its agent context
// at: the per-family guidance the instructions leave out.
const AgentContextURI = "pacto://agent-context"

// AskRestart opens every request to restart a server: the agent cannot
// restart its own.
const AskRestart = "you cannot restart your own server, so ask the person to restart it as "

// TrySandbox is how a person tries a plan with no installation: the agent
// context, pacto block starter --help and the IndexMissing refusal say it.
const TrySandbox = "To try a plan with no installation, run pacto sandbox: it serves the starter catalog, already imported, in a registry on localhost, " +
	"and prints the pacto mcp that reads it"

// RestartAsNote is where an agent reads the restart command with the
// registry filled in.
const RestartAsNote = "pacto_capabilities answers restartAs with the registry filled in when this server knows it"

// Rules are the three rules every server's instructions state (product
// review #706, section 4.5): drafts for a named person, never approve,
// Unknown is never positive.
var Rules = []string{block.RuleTwoPeople, block.RuleNeverApprove, block.RuleUnknown}

// Instructions are the MCP instructions of a session served s, about 15
// lines (product review #706, section 4.5): the promise, what this server
// serves with the one restart line for what it lacks, the three rules, the
// Start tasks it serves and the agent context to read. They name only
// tools s serves.
func Instructions(s func(string) bool) string {
	var b strings.Builder
	b.WriteString(positioning.Text() + "\n\n")
	var fams []string
	for _, f := range Families {
		n := 0
		for _, t := range f.Tools {
			if s(t) {
				n++
			}
		}
		if n > 0 {
			fams = append(fams, f.Name+" ("+words.Count(n, "tool", "tools")+")")
		}
	}
	if len(fams) > 0 {
		b.WriteString("This server serves " + strings.Join(fams, ", ") + "; tools/list lists each, and a tool another server serves answers where it runs.\n")
	}
	if line := RestartLine(s); line != "" {
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	for _, r := range Rules {
		b.WriteString("- " + r + "\n")
	}
	var start []string
	for _, t := range Start() {
		if t.Tool != "" && s(t.Tool) {
			start = append(start, t.Name+": "+t.MCP)
		}
	}
	if len(start) > 0 {
		b.WriteString("\nStart here: " + strings.Join(start, "; ") + ".\n")
	}
	b.WriteString("\nRead " + AgentContextURI + " before your first change.")
	return b.String()
}

// RestartLine is the one line that says what s lacks of a whole change
// (the fleet reads and delivery) and the command that adds it (cold test
// r3 B6), "" when s serves both.
func RestartLine(s func(string) bool) string {
	var lacks []string
	if !s("pacto_fleet_get") {
		lacks = append(lacks, "the fleet reads")
	}
	if !s("pacto_delivery_status") {
		lacks = append(lacks, "delivery")
	}
	if len(lacks) == 0 {
		return ""
	}
	which := "ask the person which registry their services are published to"
	if s("pacto_capabilities") {
		which = RestartAsNote + "; otherwise " + which
	}
	return "This server does not serve " + strings.Join(lacks, " or ") + ". For a whole change " + AskRestart + RestartCommand("<registry>") +
		" (" + which + "), or to connect you to the dashboard's /mcp."
}
