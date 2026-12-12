package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// inventoryCell is one surface of a kind: the names it lists (one name may
// stand alone), or the "n/a: <reason>" or "pending: <story>" it records
// instead.
type inventoryCell struct {
	Names []string
	Note  string
}

func (c *inventoryCell) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if strings.HasPrefix(n.Value, "n/a:") || strings.HasPrefix(n.Value, "pending:") {
			return n.Decode(&c.Note)
		}
		c.Names = []string{n.Value}
		return nil
	}
	return n.Decode(&c.Names)
}

// inventoryRow is one kind of testdata/kind_inventory.yaml.
type inventoryRow struct {
	BlockKind inventoryCell `yaml:"block_kind"`
	CLI       inventoryCell `yaml:"cli"`
	MCP       inventoryCell `yaml:"mcp"`
	API       inventoryCell `yaml:"api"`
	Dashboard inventoryCell `yaml:"dashboard"`
	Docs      inventoryCell `yaml:"docs"`
	Refusals  inventoryCell `yaml:"refusals"`
	Waits     []string      `yaml:"waits"`
}

// inventoryWaits are the stories still merging that a pending cell may
// name; C7 empties the list once they are in.
var inventoryWaits = []string{"#600", "#649"}

func kindInventory(t *testing.T) map[string]inventoryRow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "kind_inventory.yaml"))
	expect(t, err == nil, "read: %v", err)
	var doc struct {
		Kinds map[string]inventoryRow `yaml:"kinds"`
	}
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "parse kind_inventory.yaml")
	return doc.Kinds
}

// noteProblem is why a cell's note is no reason: "" for "n/a: <reason>" and
// for "pending: <story>" of a story still merging.
func noteProblem(note string) string {
	if reason, ok := strings.CutPrefix(note, "n/a: "); ok && strings.TrimSpace(reason) != "" {
		return ""
	}
	if story, ok := strings.CutPrefix(note, "pending: "); ok {
		if slices.Contains(inventoryWaits, story) {
			return ""
		}
		return "pending on " + story + ", which is no story still merging"
	}
	return "neither names nor \"n/a: <reason>\" nor \"pending: <story>\": " + note
}

// inventorySurfaces is every name the surfaces expose at HEAD, the commands
// the parity mapping excludes included.
func inventorySurfaces(t *testing.T) (surfaces, map[string]bool) {
	t.Helper()
	s := surfaces{cli: map[string]bool{}, commands: map[string]string{}}
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	for path, cmd := range commandTree(root) {
		s.commands[path] = cmd.Use
		for _, f := range ownFlags(cmd) {
			s.cli[path+" --"+f] = true
		}
	}
	s.mcp = mcpNames(t)
	return s, apiOperations(t)
}

// inventoryProblems lists every cell of rows that is empty, names nothing at
// HEAD or plans a block kind no planner plans yet, and every block kind no
// row maps.
func inventoryProblems(rows map[string]inventoryRow, s surfaces, ops map[string]bool, kinds []block.KindSpec, docs func(string) bool) []string {
	var out []string
	pending := map[string]string{}
	mapped := map[string]bool{}
	for _, k := range kinds {
		pending[string(k.Kind)] = k.Pending
	}
	for name, r := range rows {
		cells := map[string]inventoryCell{"block_kind": r.BlockKind, "cli": r.CLI, "mcp": r.MCP, "api": r.API, "dashboard": r.Dashboard, "docs": r.Docs, "refusals": r.Refusals}
		for surface, c := range cells {
			if len(c.Names) == 0 {
				if p := noteProblem(c.Note); p != "" {
					out = append(out, name+" "+surface+": "+p)
				}
				continue
			}
			for _, n := range c.Names {
				if p := inventoryName(surface, n, s, ops, pending, docs); p != "" {
					out = append(out, name+" "+surface+" "+n+": "+p)
				}
			}
		}
		for _, k := range r.BlockKind.Names {
			mapped[k] = true
		}
	}
	for _, k := range kinds {
		if !mapped[string(k.Kind)] {
			out = append(out, "block kind "+string(k.Kind)+" is the block_kind of no row")
		}
	}
	slices.Sort(out)
	return out
}

// inventoryName is why name is not on surface at HEAD, "" when it is.
func inventoryName(surface, name string, s surfaces, ops map[string]bool, pending map[string]string, docs func(string) bool) string {
	switch surface {
	case "block_kind":
		if _, ok := pending[name]; !ok {
			return "no row of block.Kinds()"
		}
	case "cli":
		return inventoryCommand(name, s, pending)
	case "mcp":
		if !s.exists("MCP", name) {
			return "no tool, argument, resource or prompt"
		}
	case "api":
		if !ops[name] {
			return "no dashboard operation"
		}
	default:
		return inventoryPage(surface, name, docs)
	}
	return ""
}

// inventoryCommand is why a CLI cell names nothing of the tree or plans a
// block kind whose kernel row is still pending, "" when it is neither.
func inventoryCommand(name string, s surfaces, pending map[string]string) string {
	if !s.exists("CLI", name) {
		return "no command, flag or argument of the tree"
	}
	if path, ok := blockKindCell(name); ok && strings.HasPrefix(path, "block ") {
		if story := pending[name[strings.LastIndex(name, " ")+1:strings.LastIndex(name, "/")]]; story != "" {
			return "the kind's kernel row is pending " + story + ": no planner plans it"
		}
	}
	return ""
}

// inventoryPage is why a dashboard, docs or refusals cell names no route,
// page or code, "" when it does.
func inventoryPage(surface, name string, docs func(string) bool) string {
	switch surface {
	case "dashboard":
		if !strings.HasPrefix(name, "#/") {
			return "a route starts with #/"
		}
	case "docs":
		if !docsPage.MatchString(name) || !docs(name) {
			return "no page under docs/ or an integration's docs/"
		}
	default:
		if _, ok := refusal.Parse(name); !ok {
			return "no catalogued refusal code"
		}
	}
	return ""
}

// docsPage is a page the docs site publishes: under docs/ or an
// integration's own docs/.
var docsPage = regexp.MustCompile(`^(docs|integrations/[a-z0-9-]+/docs)/.+\.md$`)

func repoDocExists(rel string) bool {
	_, err := os.Stat(filepath.Join("..", "..", rel))
	return err == nil
}

// TestKindInventory (coherence C1): every kind has a cell per surface, every
// cell names what exists at HEAD or records why it does not, and every
// registered block kind has a row.
func TestKindInventory(t *testing.T) {
	rows := kindInventory(t)
	s, ops := inventorySurfaces(t)
	for _, p := range inventoryProblems(rows, s, ops, block.Kinds(), repoDocExists) {
		t.Error(p)
	}
	for name, r := range rows {
		for _, w := range r.Waits {
			t.Logf("%s waits on %s", name, w)
		}
	}
}

// TestKindInventoryCatchesGaps: the check itself names an empty cell, a
// stale name, a stray pending story, a plan of a pending kind and an
// unmapped block kind.
func TestKindInventoryCatchesGaps(t *testing.T) {
	s := surfaces{cli: map[string]bool{}, commands: map[string]string{"block plan": "plan <kind>[/<name>]"}, mcp: map[string]bool{"pacto_block_plan.kind": true}}
	ok := inventoryCell{Note: "n/a: fixture"}
	row := inventoryRow{BlockKind: inventoryCell{Names: []string{"service"}}, CLI: inventoryCell{Names: []string{"block plan ladder/<name>"}},
		MCP: inventoryCell{Names: []string{"pacto_block_plan", "pacto_gone"}}, API: inventoryCell{Note: "pending: 999-S1"},
		Dashboard: inventoryCell{Names: []string{"fleet"}}, Docs: inventoryCell{Names: []string{"docs/gone.md"}}, Refusals: inventoryCell{Names: []string{"NoSuchCode"}}}
	rows := map[string]inventoryRow{"fixture": row, "empty": {BlockKind: ok, CLI: ok, MCP: ok, API: ok, Dashboard: ok, Docs: ok}}
	kinds := []block.KindSpec{{Kind: block.KindService}, {Kind: block.KindLadder, Pending: "511-S9"}}
	got := strings.Join(inventoryProblems(rows, s, map[string]bool{}, kinds, func(string) bool { return false }), "\n")
	for _, want := range []string{"empty refusals: neither", "fixture cli block plan ladder/<name>: the kind's kernel row is pending 511-S9",
		"fixture mcp pacto_gone: no tool", "fixture api: pending on 999-S1", "fixture dashboard fleet: a route starts with #/",
		"fixture docs docs/gone.md: no page", "fixture refusals NoSuchCode: no catalogued", "block kind ladder is the block_kind of no row"} {
		expect(t, strings.Contains(got, want), "missing %q in:\n%s", want, got)
	}
	expect(t, !strings.Contains(got, "pacto_block_plan:"), "a tool with arguments exists:\n%s", got)
}

// TestKindInventoryCoversTheDomainModel: with the maintainer's canonical
// model at hand (docs/superpowers is not committed), every kind it lists
// has a row.
func TestKindInventoryCoversTheDomainModel(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "superpowers", "domain-model.yaml"))
	if err != nil {
		t.Skip("docs/superpowers/domain-model.yaml is local to the maintainer's checkout")
	}
	var model struct {
		Kinds map[string]any `yaml:"kinds"`
	}
	expect(t, yaml.Unmarshal(raw, &model) == nil, "parse domain-model.yaml")
	rows := kindInventory(t)
	for k := range model.Kinds {
		if _, ok := rows[k]; !ok {
			t.Errorf("domain-model kind %s has no row in testdata/kind_inventory.yaml", k)
		}
	}
}

// TestNoInventoryCellIsPending fails the release's final gate
// (PACTO_WAVE_FINAL=1) on any cell or wait a merging story still owes.
func TestNoInventoryCellIsPending(t *testing.T) {
	var owed []string
	for name, r := range kindInventory(t) {
		for surface, c := range map[string]inventoryCell{"block_kind": r.BlockKind, "cli": r.CLI, "mcp": r.MCP, "api": r.API, "dashboard": r.Dashboard, "docs": r.Docs, "refusals": r.Refusals} {
			if strings.HasPrefix(c.Note, "pending: ") {
				owed = append(owed, name+" "+surface+" ("+strings.TrimPrefix(c.Note, "pending: ")+")")
			}
		}
		for _, w := range r.Waits {
			owed = append(owed, name+" waits on "+w)
		}
	}
	slices.Sort(owed)
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}
