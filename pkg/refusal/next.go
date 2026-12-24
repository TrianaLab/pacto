package refusal

import (
	"cmp"
	"strings"
)

// Next is the caller's state every answer that names a next step is filled
// with (unified audit R8-32, RC18): the plan file the caller saved (--out on
// the CLI), or the pending draft a server stored for it (its accept command,
// pacto block publish --pending <id>). The CLI and every MCP tool fill the
// one catalog text through Fill, so a plan saved as plan1.json never says
// "save it as plan.json", and a held plan a server kept as a pending draft
// names the command that publishes that draft, the same next on both.
type Next struct {
	// PlanFile is the file the plan was saved to; "" for plan.json.
	PlanFile string
	// Pending is the accept command of the pending draft that holds the
	// plan; "" when no draft holds it.
	Pending string
}

// Written reports whether the caller's state holds something it wrote: a
// plan file or a pending draft.
func (n Next) Written() bool { return n.PlanFile != "" || n.Pending != "" }

// PublishCommand is the one command the person publishes the plan with:
// the pending draft's when one holds it, else the plan file's.
func (n Next) PublishCommand() string {
	if n.Pending != "" {
		return n.Pending
	}
	return "pacto block publish --plan " + n.file()
}

func (n Next) file() string { return cmp.Or(n.PlanFile, "plan.json") }

// Fill is s with the caller's state: the person's publish command is
// PublishCommand, and every other plan.json names the file the caller
// saved.
func (n Next) Fill(s string) string {
	const agent, person = "\x00agent\x00", "\x00person\x00"
	s = strings.ReplaceAll(s, AgentPublishCommand, agent) // it starts with the person's command
	s = strings.ReplaceAll(s, PersonPublishCommand, person)
	s = strings.ReplaceAll(s, "plan.json", n.file())
	s = strings.ReplaceAll(s, agent, AgentStep(n.PublishCommand()))
	return strings.ReplaceAll(s, person, n.PublishCommand())
}

// Filled is r with its next steps filled with the caller's state (Fill);
// nil stays nil.
func (r *Refusal) Filled(n Next) *Refusal {
	if r == nil {
		return nil
	}
	out := *r
	out.CLI, out.MCP, out.Agent = n.Fill(r.CLI), n.Fill(r.MCP), n.Fill(r.Agent)
	return &out
}
