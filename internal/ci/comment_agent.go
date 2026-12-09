package ci

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/internal/mdsafe"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// fixItem is one thing the author of a row must act on, as an agent step
// over MCP and as the CLI command that does it without the dashboard ("" when
// the step needs none).
type fixItem struct{ mcp, cli string }

// fixItems are what r asks its author to fix: a refused, failed or blocked
// run, the consumers of a blocked or
// unverified gate, each refusal, failing or unknown readiness and compliance,
// a newer revision of its golden path and a ladder that could not be read.
// A green row has none.
func fixItems(p *Plan, r Row) []fixItem {
	var out []fixItem
	switch r.State {
	case StateRefused, StateFailed, StateBlocked:
		out = append(out, fixItem{mcp: "The run reads " + r.State + " for this service: " + cmp.Or(r.Reason, "no reason given") + ". Fix the cause and push again."})
	}
	if r.Impact.Gate == impact.GateBlocked || r.Impact.Gate == impact.GateUnverified {
		names := make([]string, len(r.Consumers))
		for i, c := range r.Consumers {
			names[i] = consumerName(r, c)
		}
		keep := "every consumer"
		if len(names) > 0 {
			keep += " (" + strings.Join(names, ", ") + ")"
		}
		var cli string
		if r.Baseline != "" {
			cli = "pacto impact oci://" + r.Repository + "@" + r.BaselineDigest + " " + r.Dir
		}
		out = append(out, fixItem{
			mcp: "Call pacto_impact from " + cmp.Or(r.Baseline, "the published revision") + " to " + cmp.Or(rowTo(r), "this change") + " and list the consumers it breaks or cannot verify; change pacto.yaml so " + keep + " keeps working, or name what to coordinate with their owners.",
			cli: cli})
	}
	for _, f := range r.Refusals {
		at := ""
		if f.Subject != "" {
			at = " at " + f.Subject
		}
		out = append(out, fixItem{mcp: "Fix " + string(f.Code) + at + ": " + strings.TrimRight(f.Message, ". ") + ". Next: " + f.CLI + refusalTool(f), cli: f.CLI})
	}
	if t := readinessFix(r.Readiness); t != "" {
		out = append(out, fixItem{mcp: t + " Call pacto_check and fix what it reports.", cli: "pacto check " + r.Dir})
	}
	switch r.Compliance {
	case ComplianceInvalid, ComplianceNonCompliant, ComplianceUnknown:
		out = append(out, fixItem{mcp: "Compliance reads " + r.Compliance + ": call pacto_check and fix what it reports, or say why the running service cannot be checked.", cli: "pacto check " + r.Dir})
	}
	if b := r.Behind; b != nil {
		out = append(out, fixItem{mcp: "Plan the upgrade to " + b.Newest + " of " + b.GoldenPath + " with pacto_block_plan (or run " + b.Upgrade + "), apply the clean files and show me the conflicts side by side.", cli: b.Upgrade})
	}
	if changedRow(r) && p.PromotionsUnknown != "" {
		out = append(out, fixItem{mcp: "Pacto could not read the installation ladder (" + p.PromotionsUnknown + "): confirm with the platform team which environments merging promotes into."})
	}
	return out
}

// refusalTool is the MCP tool the catalog names for f and, for a code only
// a person clears (an unknown vulnerability gate, say), that it waits for
// one; "" when the catalog names neither.
func refusalTool(f refusal.Refusal) string {
	var t string
	if f.MCP != "" {
		t = ". Over MCP: " + f.MCP
	}
	if e, ok := refusal.Lookup(f.Code); ok && e.Person {
		t += ". Only a person clears it: ask the owner of " + cmp.Or(f.Subject, "the service")
	}
	return t
}

// readinessFix is the readiness step: a score below the minimum, or a
// minimum with no score, naming the checks that are not met; "" otherwise.
func readinessFix(d *ReadinessDelta) string {
	if d == nil || d.Min == nil || (d.After != nil && *d.After >= *d.Min) {
		return ""
	}
	t := "Readiness is unknown against the minimum " + strconv.Itoa(*d.Min) + "."
	if d.After != nil {
		t = "Raise readiness from " + strconv.Itoa(*d.After) + " to the minimum " + strconv.Itoa(*d.Min) + "."
	}
	var open []string
	for _, c := range d.Checks {
		if c.After != "met" {
			open = append(open, c.Name)
		}
	}
	if len(open) > 0 {
		t += " Checks not met: " + strings.Join(open, ", ") + "."
	}
	return t
}

// agentDetails is the row's one collapsed "Fix it with an agent" prompt
// naming each item of fix: an MCP prompt when the dashboard URL is set, else
// the items with the CLI commands that fix them.
func agentDetails(o CommentOptions, r Row, fix []fixItem) string {
	var b strings.Builder
	if d := linkURL(o.DashboardURL); d != "" {
		b.WriteString("Connect to Pacto over MCP (" + strings.TrimSuffix(d, "/") + "/mcp) and, for service " + r.Service + " in " + r.Dir + ":\n")
		for i, f := range fix {
			b.WriteString(strconv.Itoa(i+1) + ". " + flat(f.mcp) + "\n")
		}
		b.WriteString(strconv.Itoa(len(fix)+1) + ". Run pacto_check until it passes, then push to this branch.\n")
	} else {
		b.WriteString("For service " + r.Service + " in " + r.Dir + ":\n")
		for _, f := range fix {
			b.WriteString("# " + flat(f.mcp) + "\n")
			if f.cli != "" {
				b.WriteString(flat(f.cli) + "\n")
			}
		}
		b.WriteString("pacto check " + r.Dir + "\n")
	}
	text := b.String()
	fc := mdsafe.Fence(text)
	return "\n<details>\n<summary><b>Fix it with an agent</b></summary>\n\n" + fc + "text\n" + text + fc + "\n\n</details>\n"
}

// flat is s with its line breaks as spaces, so a message never adds a
// step.
func flat(s string) string { return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s) }
