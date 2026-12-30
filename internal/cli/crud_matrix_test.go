package cli

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// crudControl is the dashboard control of a CRUD cell: the route that
// reaches it, its file under pkg/dashboard/frontend/src/app and a literal of
// the control in that file.
type crudControl struct {
	Route  string `yaml:"route"`
	File   string `yaml:"file"`
	Marker string `yaml:"marker"`
}

// crudCell is one operation of a kind in testdata/model_parity.yaml's crud
// section.
type crudCell struct {
	NA        string       `yaml:"na"`
	Decision  string       `yaml:"decision"`
	As        string       `yaml:"as"`
	API       string       `yaml:"api"`
	MCP       string       `yaml:"mcp"`
	CLI       string       `yaml:"cli"`
	Dashboard *crudControl `yaml:"dashboard"`
	Journey   string       `yaml:"journey"`
	Pending   string       `yaml:"pending"`
	// Also is a second start of the same operation in the dashboard (the
	// service create's blank start beside its golden path start), each
	// with its own control and journey.
	Also []crudCell `yaml:"also"`
}

type crudRow struct {
	Block  string   `yaml:"block"`
	Editor string   `yaml:"editor"`
	Signed string   `yaml:"signed"`
	Create crudCell `yaml:"create"`
	Read   crudCell `yaml:"read"`
	Update crudCell `yaml:"update"`
	Delete crudCell `yaml:"delete"`
}

func (r crudRow) cells() map[string]crudCell {
	return map[string]crudCell{"create": r.Create, "read": r.Read, "update": r.Update, "delete": r.Delete}
}

var crudOps = []string{"create", "read", "update", "delete"}

// crudPendingOwner is who owes a pending cell: a story, an open phase of a
// story's plan (600-M15b) or the merge of a
// branch. #600 M13c2 and M13c3 have closed: every cell they owed has its
// control and its journey, so neither owns a cell again.
var crudPendingOwner = regexp.MustCompile(`^(\d{3}-[SM]\d+[a-z]?|merge feat/[\w./-]+): \S`)

// crudAmendmentKinds is every kind the binding 2026-12-05 22:00 amendment
// names ("M13c applies to ABSOLUTELY everything ... no other cell may be left
// out"), by its row: a row dropped from the matrix fails.
var crudAmendmentKinds = []string{"source", "offering", "interface", "adapter", "golden-path", "catalog", "ladder", "environment",
	"gate", "placement", "cluster-member", "settings", "agent-access", "owner", "declaration-draft", "agent-draft",
	"vulnerability-exception", "vex-statement", "stage", "notification-route", "badge", "saved-view",
	"published-version", "audit-entry", "evidence"}

// crudSignedKinds are the immutable signed records the amendment names: the
// only rows whose create or update may be na, and whose delete is the
// product's retire, deprecate, withdraw or supersede.
var crudSignedKinds = []string{"published-version", "audit-entry", "evidence"}

// crudDecision is an na outside a signed record: a product decision quoting
// the amendment's own scope or a dated maintainer decision.
var crudDecision = regexp.MustCompile(`^(amendment 2026-12-05 22:00|maintainer \d{4}-\d{2}-\d{2}): \S`)

var crudSignedDelete = regexp.MustCompile(`^(retire|deprecate|withdraw|supersede): \S`)

// crudRowProblems is what is wrong with a row as a whole: an na cell only a
// signed record or a recorded decision may carry, and a signed record whose
// delete does not name its retire, deprecate, withdraw or supersede.
func crudRowProblems(kind string, r crudRow) []string {
	var out []string
	signed := slices.Contains(crudSignedKinds, kind)
	switch {
	case signed && r.Signed == "":
		out = append(out, "a signed record states why it is immutable (signed)")
	case !signed && r.Signed != "":
		out = append(out, "only published versions, audit entries and evidence are signed records")
	}
	cells := r.cells()
	for _, op := range crudOps {
		out = append(out, crudNAProblems(op, cells[op], signed)...)
	}
	if signed && (cells["delete"].NA != "" || !crudSignedDelete.MatchString(cells["delete"].As)) {
		out = append(out, "delete: a signed record's delete names its retire, deprecate, withdraw or supersede and the reason (as)")
	}
	return out
}

// crudNAProblems is what is wrong with an na cell of op.
func crudNAProblems(op string, c crudCell, signed bool) []string {
	switch {
	case c.NA == "":
		return nil
	case c.Decision != "" && !crudDecision.MatchString(c.Decision):
		return []string{fmt.Sprintf("%s: decision %q cites neither the amendment nor a dated maintainer decision", op, c.Decision)}
	case c.Decision == "" && (!signed || op == "delete" || op == "read"):
		return []string{op + ": na outside a signed record's create or update: build it or record the product decision"}
	}
	return nil
}

func crudMatrix(t *testing.T) map[string]crudRow {
	t.Helper()
	raw, err := os.ReadFile("testdata/model_parity.yaml")
	expect(t, err == nil, "read model_parity.yaml: %v", err)
	var doc struct {
		CRUD map[string]crudRow `yaml:"crud"`
	}
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "parse model_parity.yaml")
	return doc.CRUD
}

// crudRefs is what a cell may name: the dashboard's operationIds, the MCP
// tools, the CLI command paths and flags, and the frontend files read so far.
type crudRefs struct {
	ops, tools, cli map[string]bool
	files           map[string]string
}

func (c *crudRefs) file(t *testing.T, rel string) (string, bool) {
	t.Helper()
	if s, ok := c.files[rel]; ok {
		return s, true
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "pkg", "dashboard", "frontend", filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	c.files[rel] = string(b)
	return string(b), true
}

func newCRUDRefs(t *testing.T) *crudRefs {
	t.Helper()
	s := collectSurfaces(t)
	r := &crudRefs{ops: map[string]bool{}, tools: map[string]bool{}, cli: s.cli, files: map[string]string{}}
	// every command, with those only a person runs (cluster approve and remove)
	for path := range commandTree(newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())) {
		r.cli[path] = true
	}
	for _, id := range dashboardOperationIDs(t) {
		r.ops[id] = true
	}
	for name := range s.mcp {
		tool, _, _ := strings.Cut(name, ".")
		r.tools[tool] = true
	}
	return r
}

// crudCellProblems is what is wrong with one cell, and whether it is owed.
func crudCellProblems(t *testing.T, refs *crudRefs, c crudCell) (problems []string, owed bool) {
	t.Helper()
	if c.NA != "" {
		if c.API != "" || c.Dashboard != nil || c.Journey != "" || c.Pending != "" || c.As != "" {
			problems = append(problems, "an na cell names nothing else")
		}
		return problems, false
	}
	if c.Pending != "" && !crudPendingOwner.MatchString(c.Pending) {
		problems = append(problems, fmt.Sprintf("pending %q names no owner (a story or merge <branch>)", c.Pending))
	}
	problems = append(problems, crudBackendProblems(refs, c)...)
	problems = append(problems, crudFrontProblems(t, refs, c)...)
	if (c.Dashboard == nil || c.Journey == "") && c.Pending == "" {
		problems = append(problems, "no dashboard control or no journey, and no pending owner")
	}
	for _, a := range c.Also {
		problems = append(problems, crudFrontProblems(t, refs, a)...)
		if a.Dashboard == nil || a.Journey == "" {
			problems = append(problems, "an also cell names its dashboard control and its journey")
		}
	}
	return problems, c.Pending != ""
}

func crudBackendProblems(refs *crudRefs, c crudCell) []string {
	var out []string
	na := func(v string) bool { return strings.HasPrefix(v, "n/a: ") }
	if c.API != "" && !na(c.API) && !refs.ops[c.API] {
		out = append(out, c.API+" is no dashboard operationId")
	}
	if c.MCP != "" && !na(c.MCP) && !refs.tools[c.MCP] {
		out = append(out, c.MCP+" is no registered MCP tool")
	}
	if c.CLI != "" && !na(c.CLI) && !refs.cli[c.CLI] {
		out = append(out, c.CLI+" is no CLI command or flag")
	}
	if (c.API == "" || c.MCP == "" || c.CLI == "") && c.Pending == "" {
		out = append(out, "a live cell names its api, mcp and cli")
	}
	return out
}

func crudFrontProblems(t *testing.T, refs *crudRefs, c crudCell) []string {
	t.Helper()
	var out []string
	if d := c.Dashboard; d != nil {
		src, ok := refs.file(t, "src/app/"+d.File)
		switch {
		case !strings.HasPrefix(d.Route, "#/"):
			out = append(out, fmt.Sprintf("control route %q is no dashboard hash", d.Route))
		case !ok:
			out = append(out, "control file src/app/"+d.File+" is missing")
		case d.Marker == "" || !strings.Contains(src, d.Marker):
			out = append(out, fmt.Sprintf("src/app/%s lacks the control %q", d.File, d.Marker))
		}
	}
	if c.Journey != "" {
		spec, title, _ := strings.Cut(c.Journey, ": ")
		src, ok := refs.file(t, spec)
		switch {
		case !strings.HasPrefix(spec, "e2e-functional/journeys/") || !strings.HasSuffix(spec, ".spec.ts"):
			out = append(out, spec+" is no functional journey spec")
		case !ok:
			out = append(out, "journey "+spec+" is missing")
		case title == "" || !strings.Contains(src, title):
			out = append(out, fmt.Sprintf("%s has no journey %q", spec, title))
		}
	}
	return out
}

// TestCRUDMatrix checks every kind the product creates or holds has a create,
// read, update and delete cell whose backend, dashboard control and journey
// exist, or an owner for what is missing, and logs the missing cells.
func TestCRUDMatrix(t *testing.T) {
	rows := crudMatrix(t)
	expect(t, len(rows) > 0, "model_parity.yaml has no crud section")
	for _, k := range block.Kinds() {
		found := false
		for _, r := range rows {
			found = found || r.Block == string(k.Kind)
		}
		if !found {
			t.Errorf("block kind %s has no crud row", k.Kind)
		}
	}
	for _, kind := range crudAmendmentKinds {
		if _, ok := rows[kind]; !ok {
			t.Errorf("crud: the amendment's kind %s has no row", kind)
		}
	}
	refs := newCRUDRefs(t)
	var owed []string
	for _, kind := range slices.Sorted(maps.Keys(rows)) {
		r := rows[kind]
		if !strings.HasPrefix(r.Block, "n/a: ") && !slices.ContainsFunc(block.Kinds(), func(s block.KindSpec) bool { return string(s.Kind) == r.Block }) {
			t.Errorf("crud %s: block %q is no block kind and no n/a reason", kind, r.Block)
		}
		for _, p := range crudRowProblems(kind, r) {
			t.Errorf("crud %s %s", kind, p)
		}
		for _, p := range crudEditorProblems(t, refs, r) {
			t.Errorf("crud %s %s", kind, p)
		}
		cells := r.cells()
		for _, op := range crudOps {
			problems, pending := crudCellProblems(t, refs, cells[op])
			for _, p := range problems {
				t.Errorf("crud %s %s: %s", kind, op, p)
			}
			if pending {
				owed = append(owed, kind+" "+op+" ("+cells[op].Pending+")")
			}
		}
	}
	t.Logf("%d missing CRUD cells:\n%s", len(owed), strings.Join(owed, "\n"))
}

// crudEditorProblems is what is wrong with a row's one editor (#600 M15i): a kind
// the dashboard updates names exactly one component that edits it, the one its
// update control lives in when that control is a component, and nothing else.
// The frontend's editors.test.ts fails when a second component edits it.
func crudEditorProblems(t *testing.T, refs *crudRefs, r crudRow) []string {
	t.Helper()
	u := r.Update.Dashboard
	switch {
	case u == nil && r.Editor == "":
		return nil
	case u == nil:
		return []string{"editor: a kind with no update control in the dashboard names no editor"}
	case r.Editor == "":
		return []string{"editor: a kind the dashboard updates names the one component that edits it"}
	case !strings.HasSuffix(r.Editor, ".svelte"):
		return []string{"editor: " + r.Editor + " is no component"}
	case strings.HasSuffix(u.File, ".svelte") && u.File != r.Editor:
		return []string{fmt.Sprintf("editor: the update control lives in %s, not in the editor %s", u.File, r.Editor)}
	}
	if _, ok := refs.file(t, "src/app/"+r.Editor); !ok {
		return []string{"editor: src/app/" + r.Editor + " is missing"}
	}
	return nil
}

// TestCRUDEditorProblems shows the matrix test fails a kind the dashboard
// updates with no editor, an editor that is no component or does not exist, and
// an update control that lives outside the editor.
func TestCRUDEditorProblems(t *testing.T) {
	refs := &crudRefs{files: map[string]string{"src/app/views/x.svelte": "x", "src/app/views/y.svelte": "y"}}
	ctl := func(f string) crudCell { return crudCell{Dashboard: &crudControl{"#/x", f, "x"}} }
	for _, c := range []struct {
		name string
		row  crudRow
		want string
	}{
		{"one editor", crudRow{Editor: "views/x.svelte", Update: ctl("views/x.svelte")}, ""},
		{"a helper module's control", crudRow{Editor: "views/x.svelte", Update: ctl("data/api/x.ts")}, ""},
		{"no update, no editor", crudRow{}, ""},
		{"no editor", crudRow{Update: ctl("views/x.svelte")}, "names the one component"},
		{"editor without update", crudRow{Editor: "views/x.svelte"}, "names no editor"},
		{"elsewhere", crudRow{Editor: "views/x.svelte", Update: ctl("views/y.svelte")}, "not in the editor"},
		{"no component", crudRow{Editor: "data/api/x.ts", Update: ctl("data/api/x.ts")}, "is no component"},
		{"missing", crudRow{Editor: "views/z.svelte", Update: ctl("data/api/x.ts")}, "is missing"},
	} {
		joined := strings.Join(crudEditorProblems(t, refs, c.row), "; ")
		if c.want == "" && joined != "" || c.want != "" && !strings.Contains(joined, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, joined, c.want)
		}
	}
}

// TestCRUDCellProblems shows the matrix test fails a cell with no control
// and no owner, a control literal its file lacks, an unknown backend name, a
// journey that does not exist and an ownerless pending.
func TestCRUDCellProblems(t *testing.T) {
	refs := &crudRefs{ops: map[string]bool{"block-plan": true}, tools: map[string]bool{"pacto_block_plan": true},
		cli: map[string]bool{"block plan": true}, files: map[string]string{"src/app/views/x.svelte": "<button>Edit gate</button>",
			"e2e-functional/journeys/x.spec.ts": "test('[UC-X] happy: edit a gate'"}}
	live := crudCell{API: "block-plan", MCP: "pacto_block_plan", CLI: "block plan"}
	for _, c := range []struct {
		name string
		cell crudCell
		want string
	}{
		{"complete", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Dashboard: &crudControl{"#/x", "views/x.svelte", "Edit gate"},
			Journey: "e2e-functional/journeys/x.spec.ts: edit a gate"}, ""},
		{"na", crudCell{NA: "never"}, ""},
		{"no control", live, "no dashboard control or no journey, and no pending owner"},
		{"owned", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Pending: "515-S14: build it"}, ""},
		{"owned by a plan phase", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Pending: "600-M15b: build it"}, ""},
		{"closed phase", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Pending: "M13c3: a journey"}, "names no owner"},
		{"ownerless pending", crudCell{Pending: "later"}, "names no owner"},
		{"stale control", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Dashboard: &crudControl{"#/x", "views/x.svelte", "Delete gate"}, Pending: "515-S14: j"}, "lacks the control"},
		{"no journey", crudCell{API: live.API, MCP: live.MCP, CLI: live.CLI, Journey: "e2e-functional/journeys/x.spec.ts: delete", Pending: "515-S14: c"}, "has no journey"},
		{"unknown op", crudCell{API: "nope", MCP: live.MCP, CLI: live.CLI, Pending: "515-S14: c"}, "no dashboard operationId"},
		{"na with more", crudCell{NA: "never", API: "block-plan"}, "names nothing else"},
	} {
		got, _ := crudCellProblems(t, refs, c.cell)
		joined := strings.Join(got, "; ")
		if c.want == "" && joined != "" || c.want != "" && !strings.Contains(joined, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, joined, c.want)
		}
	}
}

// TestNoCRUDCellIsPending fails the release's final gate (PACTO_WAVE_FINAL=1)
// on any CRUD cell still owed: a story or a branch merge owes each one left.
func TestNoCRUDCellIsPending(t *testing.T) {
	var owed []string
	for kind, r := range crudMatrix(t) {
		for op, c := range r.cells() {
			if c.Pending != "" {
				owed = append(owed, kind+" "+op)
			}
		}
	}
	if len(owed) == 0 {
		return
	}
	slices.Sort(owed)
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the release's final gate: " + strings.Join(owed, ", "))
	}
	t.Errorf("CRUD cells still owed: %s", strings.Join(owed, ", "))
}

// TestCRUDRowProblems shows an na outside a signed record needs a recorded
// decision, and a signed record's delete names how it is retired.
func TestCRUDRowProblems(t *testing.T) {
	del := crudCell{As: "retire: kept for pins", Pending: "515-S14: x"}
	for _, c := range []struct {
		name, kind string
		row        crudRow
		want       string
	}{
		{"plain na", "gate", crudRow{Update: crudCell{NA: "never"}}, "na outside a signed record"},
		{"decided na", "owner", crudRow{Create: crudCell{NA: "none", Decision: "amendment 2026-12-05 22:00: not held"}}, ""},
		{"bad decision", "owner", crudRow{Create: crudCell{NA: "none", Decision: "me: because"}}, "cites neither"},
		{"signed update na", "evidence", crudRow{Signed: "signed", Update: crudCell{NA: "immutable"}, Delete: del}, ""},
		{"signed delete na", "evidence", crudRow{Signed: "signed", Delete: crudCell{NA: "never", As: "retire: x"}}, "na outside"},
		{"signed delete without as", "evidence", crudRow{Signed: "signed", Delete: crudCell{Pending: "515-S14: x"}}, "names its retire"},
		{"signed unstated", "evidence", crudRow{Delete: del}, "why it is immutable"},
		{"not a signed kind", "gate", crudRow{Signed: "signed"}, "only published versions"},
	} {
		joined := strings.Join(crudRowProblems(c.kind, c.row), "; ")
		if c.want == "" && joined != "" || c.want != "" && !strings.Contains(joined, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, joined, c.want)
		}
	}
}
