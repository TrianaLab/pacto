// Package glossary is the one source of Pacto's names (product review #706,
// section 3): one row per concept, holding its one name, its docs glossary
// anchor, the labels a dashboard screen may show for it, the CLI commands,
// MCP tools and prompts and the block or catalog kinds that name it today,
// the retired words a surface may no longer say and the names a later
// workstream still owes a rename (Owed).
//
// The meaning of each word stays in docs/glossary.md and the dashboard's
// LEXICON; this package holds names only. tests/architecture/names_test.go
// lints every surface against the retired words, the inventory tests beside
// the CLI, the MCP server, pkg/block and the dashboard fail an unlisted
// command, tool, prompt, kind or label, and the dashboard reads a JSON mirror
// (tests/architecture TestNamesMirror).
package glossary

import (
	"cmp"
	_ "embed"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

//go:embed names.yaml
var namesYAML []byte

// Row is one concept and every name it carries.
type Row struct {
	ID      string `yaml:"id" json:"id"`
	Concept string `yaml:"concept" json:"-"`
	Name    string `yaml:"name" json:"name"`
	// Plural is Name's plural where adding an s is wrong (paths to
	// production); "" adds an s (Noun).
	Plural string `yaml:"plural" json:"-"`
	// Glossary is the concept's docs/glossary.md anchor; "" when it is a
	// dashboard word the docs glossary does not define.
	Glossary string `yaml:"glossary" json:"-"`
	// Dashboard are the labels a dashboard screen may show for it; the first
	// is the glossary page's "In the dashboard" cell.
	Dashboard []string `yaml:"dashboard" json:"dashboard,omitempty"`
	// Lexicon is the dashboard LEXICON entry that explains it, when one does.
	Lexicon string `yaml:"lexicon" json:"lexicon,omitempty"`
	// Search are words copy may still say that find the Lexicon entry in the
	// dashboard glossary (a retired word's Search are words copy may not say).
	Search []string `yaml:"search" json:"-"`
	// CLI are the command paths (after "pacto ") and flags that name it.
	CLI []string `yaml:"cli" json:"-"`
	// MCP are the tools and prompts that name it.
	MCP []string `yaml:"mcp" json:"-"`
	// Kinds are the block kinds (pkg/block) and starter catalog entry kinds
	// that name it.
	Kinds   []string  `yaml:"kinds" json:"-"`
	Retired []Retired `yaml:"retired" json:"-"`
	// Owed are the names in CLI, MCP and Kinds a later workstream renames or
	// merges away (product review #706, section 3, 4.4 and D7), and answer
	// fields that misname the concept.
	Owed []Owed `yaml:"owed" json:"-"`
}

// Owed is one name a surface says today that a workstream (W1-W13) renames,
// merges or hides. The inventory tests hold each to what the surface still
// registers, so it leaves the row when its owner lands, and PACTO_WAVE_FINAL=1
// fails on any left.
type Owed struct {
	// Name is a cli, mcp or kinds entry of the row, or a field path
	// (service.domain) its surface's test reads.
	Name    string `yaml:"name"`
	Becomes string `yaml:"becomes"`
	Owner   string `yaml:"owner"`
	Why     string `yaml:"why"`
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

var rows = load()

func load() []Row {
	var r []Row
	if err := yaml.Unmarshal(namesYAML, &r); err != nil {
		panic("glossary: names.yaml: " + err.Error())
	}
	return r
}

// Noun is the name of the concept whose kinds hold kind, for n of them
// ("1 gate", "gates": the plural of a count of 2 or more, or of none, and
// the row's Plural where an s is wrong); kind itself when no row names it.
// The one plural every message that counts or lists a kind says it with.
func Noun(kind string, n int) string {
	one, many := kind, kind+"s"
	for _, r := range rows {
		if slices.Contains(r.Kinds, kind) {
			one, many = r.Name, cmp.Or(r.Plural, r.Name+"s")
			break
		}
	}
	if n == 1 {
		return one
	}
	return many
}

// Rows is every concept, in names.yaml order.
func Rows() []Row { return rows }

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
