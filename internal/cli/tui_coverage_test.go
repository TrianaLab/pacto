package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/tui"
)

// embodiedByTUI are commands the TUI *is* rather than runs: their whole output
// is a screen. A verb may still yank the equivalent line, but that is not what
// the screen does. They are covered, not excluded.
var embodiedByTUI = map[string]string{
	"tui":                "this is the command under test",
	"fleet status":       "the list screen is a live fleet status",
	"fleet search":       "the / filter is a live fleet search, and y on an owner or a source yanks the filter form",
	"fleet entities":     "the list screen pages the same fleet entities query (internal/tui/list.go)",
	"fleet entity":       "enter on a row opens the same entity detail (internal/tui/detail.go)",
	"fleet attention":    "the attention screen pages the same attention query (internal/tui/attention.go)",
	"fleet neighborhood": "the g verb renders the same fleet neighborhood (internal/tui/graphscreen.go:49)",
	// Partial, and the reason says so rather than rounding up. The g verb walks
	// a fleet.Neighborhood (internal/tui/graphscreen.go:37) and renders it through
	// the same graph.Result the CLI prints, so a service already in the snapshot
	// shows the same dependency tree. What it does not do is what app.Graph does
	// on top: resolve a bundle path or oci:// ref that is not in the fleet at all,
	// and report version conflicts.
	"graph": "the g verb renders the same dependency tree from the fleet neighborhood; " +
		"resolving a bundle outside the fleet and reporting version conflicts are not covered",
}

// excludedFromTUI records why each command is deliberately absent, so the
// exclusion is a decision on the record rather than an oversight. Adding a new
// command forces a choice: give it a verb, or add it here with a reason.
var excludedFromTUI = map[string]string{
	"fleet map":            "the TUI has no graph view; pacto fleet map prints the same groups, pages and focus in the terminal",
	"accept":               "plans, and later signs, an acceptance record a person writes to a registry; the TUI never acts",
	"agent":                "a long-running host daemon",
	"block check":          "checks a contract folder as pacto validate does; the TUI shows the fleet, never a local folder",
	"block get":            "reads one published block by its digest; the TUI reads services through the fleet views",
	"block list":           "pages a registry's organization index; the TUI reads services through the fleet views",
	"block plan":           "plans a change a person then publishes to a registry; the TUI never acts",
	"block publish":        "signs and writes to a registry; the TUI never acts",
	"block test":           "runs a block's conformance suite against a registry; the TUI never acts",
	"declare":              "logs a person in to Sigstore, signs and writes to a registry; the TUI never acts",
	"cluster approve":      "a person's keyless signed decision, run from a terminal with a browser login; the TUI never acts",
	"cluster remove":       "a person's keyless signed decision, run from a terminal with a browser login; the TUI never acts",
	"cluster map-groups":   "a person's keyless signed decision, run from a terminal with a browser login; the TUI never acts",
	"cluster list":         "member clusters are not fleet entities; read from the Data sources Clusters block",
	"cluster install":      "writes the generated install to stdout or pushes it to a registry; the TUI never acts",
	"claim":                "pacto declare for an external system: logs a person in to Sigstore, signs and writes to a registry; the TUI never acts",
	"ci init":              "writes a CI file into the local repository, a step a person reviews and commits; the TUI never writes",
	"ci comment":           "renders and posts a CI run's pull request comment from the plan JSON, a step of the GitHub Action; the TUI shows the plan itself",
	"run":                  "wraps a process and lives as long as it does",
	"fleet reconcile":      "requires a --traces file, which no selection can supply",
	"dashboard":            "a long-running server; the TUI is the terminal equivalent of it",
	"doc":                  "writes a file or serves a site, neither of which belongs on a screen stack",
	"evidence keygen":      "key material handling belongs at a shell prompt, not behind a keystroke",
	"evidence provisioned": "an adapter's scripted step that feeds evidence sign",
	"evidence usage":       "an adapter's scripted step that feeds evidence sign",
	"evidence send":        "key material handling belongs at a shell prompt, not behind a keystroke",
	"evidence serve":       "a long-running server",
	"evidence sign":        "key material handling belongs at a shell prompt, not behind a keystroke",
	"evidence verify":      "key material handling belongs at a shell prompt, not behind a keystroke",
	"init":                 "scaffolds a new bundle; there is no fleet entity to select yet",
	"migrate":              "rewrites pacto.yaml files in a working tree; there is no fleet entity to select and the TUI never acts",
	"export backstage":     "writes a catalog file, which belongs in a repository, not on a screen",
	"pack":                 "a build step for pipelines, with no reading to do afterwards",
	"publish":              "builds, signs and writes to a registry; a pipeline step, and the TUI never acts",
	"otel observe":         "a long-running collector",
	"stats publish":        "a pipeline step that writes unsigned statistics to a registry; the TUI never acts",
	"fleet snapshot":       "writes a snapshot file; the TUI already holds the snapshot in memory",
	"fleet overview":       "the TUI's banner already summarizes the overview it holds; the command prints it for a shell or script",
	"fleet providers":      "the TUI reads one snapshot and has no view of what each source detected; Data sources on the dashboard and pacto_fleet_status carry it",
	"fleet offerings":      "a read-only list; the TUI's entities list already shows declared offerings and the contributed services inferred offerings are",
	"fleet versions":       "the offering detail already lists each provider's versions; a range is text the TUI has no prompt for",
	"login":                "reads a secret from the terminal it does not own under an alt screen",
	"logout":               "trivial, and pairs with login",
	"mcp":                  "speaks a protocol on stdio",
	"update":               "replaces the running binary, which is the TUI",
	"version":              "reports the running binary's own version; there is no fleet entity a row could name",
	// Delivery changes what runs. The TUI is a read-only screen over the fleet, and a keystroke that
	// proposes, cancels or approves would be the one place it acts; these stay explicit shell commands.
	"delivery approve":         "a person's decision, made deliberately at a prompt",
	"delivery ladder confirm":  "signs as a person in the browser",
	"delivery caller":          "names the caller to delivery, which is not a fleet entity",
	"delivery autonomy":        "reads the dashboard's autonomy view of Stages, which are not fleet entities",
	"delivery environments":    "reads the dashboard's board of Stages, which are not fleet entities",
	"delivery inbox":           "reads the dashboard's inbox of Operations, which are not fleet entities",
	"delivery published":       "reads the versions the Stages know, which are not fleet entities",
	"delivery refusals":        "reads publish refusals, which are not fleet entities",
	"delivery trust":           "reads which publishers each service accepts, which are not fleet entities",
	"delivery blame":           "reads a Stage's records, which are not a fleet entity",
	"delivery candidates":      "lists the versions a Stage may take, which are not fleet entities",
	"delivery cancel":          "changes what runs; the TUI never acts",
	"delivery describe":        "describes an operation type, not a fleet entity a row could name",
	"delivery explain":         "explains a delivery Operation, which is not a fleet entity",
	"delivery get":             "reads a delivery Operation, which is not a fleet entity",
	"delivery lifecycle":       "follows a version across Stages, which are not fleet entities",
	"delivery history":         "lists the Operations on a Stage, which is not a fleet entity",
	"delivery plan":            "plans a change to what runs; it belongs next to the propose it precedes",
	"delivery propose":         "changes what runs; the TUI never acts",
	"delivery record get":      "reads one signed record of a Stage, which is not a fleet entity",
	"delivery record verify":   "verifies a Stage's records, which are not a fleet entity",
	"delivery targets publish": "signs and pushes a target snapshot, a pipeline step",
	"fleet publish-inferred":   "signs and pushes inferred contracts as the installation's publisher, a pipeline step",
	"delivery status":          "reads Stages, which are not fleet entities, with the caller's cluster identity",
	"delivery types":           "lists operation types, not fleet entities",
	"delivery undo":            "plans a change to what runs; it belongs next to the propose it precedes",
}

func TestEveryCommandIsEitherInTheTUIOrExcluded(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range tui.VerbCommands() {
		covered[c] = true
	}
	for c := range embodiedByTUI {
		covered[c] = true
	}

	var missing []string
	for _, path := range leafPaths(t) {
		if covered[path] {
			continue
		}
		if _, ok := excludedFromTUI[path]; ok {
			continue
		}
		missing = append(missing, path)
	}
	if len(missing) > 0 {
		t.Fatalf("these commands are neither in the TUI nor excluded: %v\n"+
			"give each one a verb in internal/tui/verbs.go, or add it to excludedFromTUI with a reason",
			missing)
	}
}

func TestNoStaleClassification(t *testing.T) {
	leaves := map[string]bool{}
	for _, p := range leafPaths(t) {
		leaves[p] = true
	}
	for _, m := range []map[string]string{excludedFromTUI, embodiedByTUI} {
		for path, reason := range m {
			if !leaves[path] {
				t.Errorf("%q (%s) is classified but no such command exists", path, reason)
			}
			if reason == "" {
				t.Errorf("the classification of %q has no reason", path)
			}
		}
	}
	// An exclusion is a claim that no verb runs the command. A verb that does run
	// it leaves a reason on the record that reads as a decision but is now false,
	// which is worse than no record at all.
	run := map[string]bool{}
	for _, c := range tui.VerbCommands() {
		run[c] = true
	}
	for path, reason := range excludedFromTUI {
		if _, both := embodiedByTUI[path]; both {
			t.Errorf("%q is both embodied and excluded", path)
		}
		if run[path] {
			t.Errorf("%q is excluded (%s) but a verb runs it", path, reason)
		}
	}
}

func TestTheTUICommandIsRegistered(t *testing.T) {
	for _, p := range leafPaths(t) {
		if p == "tui" {
			return
		}
	}
	t.Fatal("pacto tui is not registered on the root command")
}

// leafPaths returns the space-joined path of every runnable command, so
// "fleet get" rather than "get".
func leafPaths(t *testing.T) []string {
	t.Helper()
	root := NewRootCommand(newTestService(t), VersionInfo{Version: "dev"})
	var out []string
	var walk func(c *cobra.Command, prefix []string)
	walk = func(c *cobra.Command, prefix []string) {
		path := append(append([]string{}, prefix...), c.Name())
		kids := c.Commands()
		if len(kids) == 0 {
			out = append(out, strings.Join(path, " "))
			return
		}
		for _, k := range kids {
			walk(k, path)
		}
	}
	for _, c := range root.Commands() {
		walk(c, nil)
	}
	return out
}
