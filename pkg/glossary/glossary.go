// Package glossary is the one source of Pacto's names (product review #706,
// section 3): one row per concept, holding its one name, its docs glossary
// anchor, the labels a dashboard screen may show for it, the CLI commands,
// MCP tools and prompts and the block or catalog kinds that name it today,
// and the retired words a surface may no longer say.
//
// The meaning of each word stays in docs/glossary.md and the dashboard's
// LEXICON; this package holds names only. tests/architecture/names_test.go
// lints every surface against the retired words, the inventory tests beside
// the CLI, the MCP server, pkg/block and the dashboard fail an unlisted
// command, tool, prompt, kind or label, and the dashboard reads a JSON mirror
// (pkg/dashboard TestNamesMirror).
package glossary

import (
	_ "embed"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

//go:embed names.yaml
var namesYAML []byte

//go:embed allowlist.yaml
var allowlistYAML []byte

// Row is one concept and every name it carries.
type Row struct {
	ID      string `yaml:"id" json:"id"`
	Concept string `yaml:"concept" json:"-"`
	Name    string `yaml:"name" json:"name"`
	// Glossary is the concept's docs/glossary.md anchor; "" when it is a
	// dashboard word the docs glossary does not define.
	Glossary string `yaml:"glossary" json:"-"`
	// Dashboard are the labels a dashboard screen may show for it; the first
	// is the glossary page's "In the dashboard" cell.
	Dashboard []string `yaml:"dashboard" json:"dashboard,omitempty"`
	// Lexicon is the dashboard LEXICON entry that explains it, when one does.
	Lexicon string `yaml:"lexicon" json:"lexicon,omitempty"`
	// CLI are the command paths (after "pacto ") and flags that name it.
	CLI []string `yaml:"cli" json:"-"`
	// MCP are the tools and prompts that name it.
	MCP []string `yaml:"mcp" json:"-"`
	// Kinds are the block kinds (pkg/block) and starter catalog entry kinds
	// that name it.
	Kinds   []string  `yaml:"kinds" json:"-"`
	Retired []Retired `yaml:"retired" json:"-"`
}

// Retired is a word a surface may no longer say for a row's concept, except
// in the glossary row's "Formerly" sentence.
type Retired struct {
	// ID names the rule in reports and in allowlist entries (<row>/<id>).
	ID string `yaml:"id"`
	// Word is the pattern, read by Go (RE2) and the dashboard (JavaScript),
	// so it keeps to the syntax both share.
	Word       string `yaml:"word"`
	IgnoreCase bool   `yaml:"ignoreCase"`
	// Surfaces limits the rule to some of go, docs, chart, crd and dashboard
	// (all when unset).
	Surfaces []string `yaml:"surfaces"`
	// Search are the plain words a person may still search the dashboard
	// glossary with; each lands on the row's Lexicon entry.
	Search  []string `yaml:"search"`
	Catches []string `yaml:"catches"`
	Spares  []string `yaml:"spares"`
}

// Regexp is the word as a Go pattern.
func (r Retired) Regexp() *regexp.Regexp {
	if r.IgnoreCase {
		return regexp.MustCompile("(?i)" + r.Word)
	}
	return regexp.MustCompile(r.Word)
}

// Allowed is one entry of the shrinking allowlist: hits of a rule a later
// workstream removes.
type Allowed struct {
	// Rule is <row>/<retired id>, or unlisted/<surface>.
	Rule string `yaml:"rule"`
	// Path is a file path prefix the hits are under.
	Path  string `yaml:"path"`
	Count int    `yaml:"count"`
	// Owner is the workstream (W1-W13) that removes the hits.
	Owner string `yaml:"owner"`
	Why   string `yaml:"why"`
}

var rows, allowed = load()

func load() ([]Row, []Allowed) {
	var r []Row
	var a []Allowed
	if err := yaml.Unmarshal(namesYAML, &r); err != nil {
		panic("glossary: names.yaml: " + err.Error())
	}
	if err := yaml.Unmarshal(allowlistYAML, &a); err != nil {
		panic("glossary: allowlist.yaml: " + err.Error())
	}
	return r, a
}

// Rows is every concept, in names.yaml order.
func Rows() []Row { return rows }

// Allowlist is every allowlist entry.
func Allowlist() []Allowed { return allowed }

// Names is the set of every name pick returns over the rows.
func Names(pick func(Row) []string) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		for _, n := range pick(r) {
			out[n] = true
		}
	}
	return out
}

// DashboardCopy is the surface of the dashboard's own copy checks.
const DashboardCopy = "dashboard-copy"

// CopyWords are the retired words the dashboard's copy checks hold: each
// that lists dashboard-copy, and each every surface reads once no allowlist
// entry holds it any more.
func CopyWords() []Retired {
	owed := map[string]bool{}
	for _, a := range allowed {
		owed[a.Rule] = true
	}
	var out []Retired
	for _, r := range rows {
		for _, w := range r.Retired {
			if slices.Contains(w.Surfaces, DashboardCopy) || len(w.Surfaces) == 0 && !owed[r.ID+"/"+w.ID] {
				out = append(out, w)
			}
		}
	}
	return out
}

// Aliases are the words a person may still search the dashboard glossary
// with, each to the lexicon entry of the row that retired it.
func Aliases() map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		for _, w := range r.Retired {
			for _, s := range w.Search {
				if r.Lexicon != "" {
					out[s] = r.Lexicon
				}
			}
		}
	}
	return out
}
