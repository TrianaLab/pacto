// Package positioning is the one source of Pacto's promise (product review
// #706, section 2): every entry point opens with the block it renders. The
// CLI help, the MCP instructions and the agent context take Text; the
// README, the chart README, the docs home and the quickstart hold its
// Markdown between pacto:promise markers, which
// tests/architecture/positioning_test.go renders, writes and pins; the
// dashboard reads a JSON mirror (pkg/dashboard TestPositioningMirror).
package positioning

import "strings"

// Tagline is the promise, the first line of every entry point.
const Tagline = "Let agents change your platform safely."

// Lead says what Pacto is, right after the Tagline.
const Lead = "Pacto is the control plane for what agents and people change in your platform. " +
	"Every change goes through a contract and is planned and checked against who it affects before it applies."

// SeeGateDeliverTitle names the path every change takes.
const SeeGateDeliverTitle = "See · Gate · Deliver."

// SeeGateDeliver is that path, one sentence a step.
const SeeGateDeliver = "See what runs and what it depends on. Gate every change on the services it breaks. " +
	"Deliver it through your environments with a person deciding."

// WhoBreaks is the first supporting sentence: the who-breaks job as the
// Gate example, never the headline.
const WhoBreaks = "Start on your laptop: pacto impact tells you which services a change breaks, with no account."

// DocsBase is where the published docs live.
const DocsBase = "https://pacto.run/latest/"

// Door is one of the two ways in every entry point offers. Page is a docs
// path relative to docs/. Words are what a person searching for the door
// types, which the dashboard's search finds it by (cold test W14: no search
// for bootstrap, free or oracle found the small-team door).
type Door struct {
	Label  string `json:"label"`
	Page   string `json:"page"`
	Anchor string `json:"anchor,omitempty"`
	Words  string `json:"words"`
}

// Doors are the two ways in, in order.
var Doors = []Door{
	{"Try it on your laptop (no account)", "quickstart.md", "step-5-of-5-find-the-affected-consumers",
		"try quickstart laptop impact no account first steps get started"},
	{"Start as a small team", "run-alone-or-small-team.md", "",
		"install pacto on one node bootstrap free oracle cloud always free 0 usd solo alone small team start from nothing new installation"},
}

// URL is the door's target: relative to docs/ when base is "", else the
// published page under base.
func (d Door) URL(base string) string {
	u := d.Page
	if base != "" {
		u = base + strings.TrimSuffix(d.Page, ".md") + "/"
	}
	if d.Anchor != "" {
		u += "#" + d.Anchor
	}
	return u
}

// Text is the block as plain text: the CLI help, the MCP instructions and
// the agent context.
func Text() string {
	var b strings.Builder
	b.WriteString(Tagline + "\n\n" + Lead + "\n\n" + SeeGateDeliverTitle + " " + SeeGateDeliver + "\n\n" + WhoBreaks + "\n")
	for _, d := range Doors {
		b.WriteString("\n" + d.Label + ": " + d.URL(DocsBase))
	}
	return b.String()
}
