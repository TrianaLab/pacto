package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// parityEnum is one enum of testdata/model_parity.yaml.
type parityEnum struct {
	Model       string                   `yaml:"model"`
	Values      []string                 `yaml:"values"`
	ModelOnly   map[string]string        `yaml:"model_only"`
	SurfaceOnly map[string]string        `yaml:"surface_only"`
	Refused     map[string]string        `yaml:"refused"`
	Homes       map[string]inventoryCell `yaml:"homes"`
}

// carried is the values every home of e carries: values minus model_only.
func (e parityEnum) carried() []string {
	var out []string
	for _, v := range e.Values {
		if _, ok := e.ModelOnly[v]; !ok {
			out = append(out, v)
		}
	}
	return out
}

type paritySecondStore struct {
	Key   string `yaml:"key"`
	Owner string `yaml:"owner"`
	Waits string `yaml:"waits"`
	// Finding is an open finding of the coherence pass that names the work
	// left: logged until the release's final gate, which fails on it.
	Finding string `yaml:"finding"`
	// Seed is "<file> <Test>": the key only seeds the kind until a person
	// publishes its first declaration, and that test pins the migration.
	Seed string `yaml:"seed"`
	Why  string `yaml:"why"`
}

type parityDoc struct {
	Enums    map[string]parityEnum `yaml:"enums"`
	Distinct map[string]string     `yaml:"distinct"`
	Fields   struct {
		Sizing struct {
			Model   string   `yaml:"model"`
			Pattern string   `yaml:"pattern"`
			OnlyFor []string `yaml:"only_for"`
			Waits   []string `yaml:"waits"`
		} `yaml:"sizing"`
		SecondStores []paritySecondStore `yaml:"second_stores"`
	} `yaml:"fields"`
}

// modelSurfaces is what the surfaces carry at HEAD: the core constants by
// enum, every enum of the OpenAPI document ("api <Schema>.<property>"), the
// MCP input schemas ("mcp <tool>.<argument>") and the chart
// ("chart <dotted path>"), every flag's usage ("<command> --<flag>") and
// the repository files.
type modelSurfaces struct {
	core  map[string][]string
	enums map[string][]string
	usage map[string]string
	file  func(rel string) (string, bool)
}

// modelSurfaceNames are the surfaces an enum has a home cell for.
var modelSurfaceNames = []string{"core", "cli", "mcp", "api", "chart", "dashboard", "docs"}

func modelParity(t *testing.T) parityDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "model_parity.yaml"))
	expect(t, err == nil, "read: %v", err)
	var doc parityDoc
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "parse model_parity.yaml")
	return doc
}

// modelEnumCore is the one Go definition of each enum the core carries.
func modelEnumCore() map[string][]string {
	var kinds, types []string
	for _, k := range block.Kinds() {
		kinds = append(kinds, string(k.Kind))
	}
	for _, o := range delivery.Types() {
		types = append(types, strings.TrimPrefix(o.ID, "delivery.pacto.trianalab.io/"))
	}
	gates, unknown := policyEnums()
	return map[string][]string{
		"gate-type":               gates,
		"impact-gate-unknown":     unknown,
		"installation-level":      {block.LevelObserve, block.LevelGovern, block.LevelPlatform},
		"renders-on":              {producer.RendersOnWorkload, producer.RendersOnControlPlane},
		"source-type":             block.SourceTypes(),
		"block-kind":              kinds,
		"block-action":            {string(block.ActionCreate), string(block.ActionEdit), string(block.ActionDelete), string(block.ActionRetire)},
		"operation-type":          types,
		"settings-level":          block.Profiles,
		"vulnerability-threshold": {string(vuln.SeverityCritical), string(vuln.SeverityHigh), string(vuln.SeverityMedium), string(vuln.SeverityLow)},
		"vex-status":              {string(vuln.VEXNotAffected), string(vuln.VEXAffected), string(vuln.VEXFixed), string(vuln.VEXUnderInvestigation)},
	}
}

// policyEnums are the gate types the policy kind's document closes, one
// oneOf branch per type, and the impact gate's unknown values.
func policyEnums() (types, unknown []string) {
	var doc struct {
		OneOf []struct {
			Properties struct {
				Type    struct{ Const string }
				Unknown struct{ Enum []string }
			}
		}
	}
	i := slices.IndexFunc(block.Kinds(), func(k block.KindSpec) bool { return k.Kind == block.KindPolicy })
	_ = json.Unmarshal(block.Kinds()[i].Document, &doc) // the embedded document is JSON
	for _, b := range doc.OneOf {
		types = append(types, b.Properties.Type.Const)
		unknown = append(unknown, b.Properties.Unknown.Enum...)
	}
	return types, unknown
}

func repoFile(rel string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join("..", "..", rel))
	return string(raw), err == nil
}

const chartSchema = "integrations/kubernetes/charts/pacto-operator/values.schema.json"

func collectParitySurfaces(t *testing.T) modelSurfaces {
	t.Helper()
	s := modelSurfaces{core: modelEnumCore(), enums: map[string][]string{}, usage: map[string]string{}, file: repoFile}
	raw, err := dashboard.ExportOpenAPI()
	expect(t, err == nil, "openapi: %v", err)
	var api struct {
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name   string `json:"name"`
				Schema any    `json:"schema"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	expect(t, json.Unmarshal(raw, &api) == nil, "openapi json")
	for name, sch := range api.Components.Schemas {
		schemaEnums("api "+name, sch, s.enums)
	}
	for path, ops := range api.Paths {
		for method, op := range ops {
			for _, p := range op.Parameters {
				schemaEnums("api "+strings.ToUpper(method)+" "+path+"?"+p.Name, p.Schema, s.enums)
			}
		}
	}
	tools, err := sessionOn(t, surfaceMCPServer(t)).ListTools(context.Background(), nil)
	expect(t, err == nil, "tools: %v", err)
	for _, tool := range tools.Tools {
		b, _ := json.Marshal(tool.InputSchema)
		var in any
		_ = json.Unmarshal(b, &in)
		schemaEnums("mcp "+tool.Name, in, s.enums)
	}
	chart, ok := repoFile(chartSchema)
	expect(t, ok, "read %s", chartSchema)
	var values any
	expect(t, json.Unmarshal([]byte(chart), &values) == nil, "chart schema json")
	schemaEnums("chart ", values, s.enums)
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	for path, cmd := range commandTree(root) {
		for _, f := range ownFlags(cmd) {
			s.usage[path+" --"+f] = cmd.Flags().Lookup(f).Usage
		}
	}
	return s
}

// schemaEnums records every enum under the JSON Schema v at the dotted path
// of its properties: <at>.<property>, items and combinators keeping the
// path. $defs are skipped, read where they are referenced only by value.
func schemaEnums(at string, v any, out map[string][]string) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if e, ok := m["enum"].([]any); ok {
		var vals []string
		for _, x := range e {
			if x != nil && x != "" {
				vals = append(vals, fmt.Sprint(x))
			}
		}
		out[strings.TrimSuffix(at, " ")] = vals
	}
	props, _ := m["properties"].(map[string]any)
	for k, c := range props {
		sep := "."
		if strings.HasSuffix(at, " ") {
			sep = ""
		}
		schemaEnums(at+sep+k, c, out)
	}
	for _, k := range []string{"items", "additionalProperties"} {
		schemaEnums(at, m[k], out)
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		branches, _ := m[k].([]any)
		for _, b := range branches {
			schemaEnums(at, b, out)
		}
	}
}

// parityProblems lists every home of doc that does not carry exactly its
// enum's values, every cell that names nothing or records no reason, and
// every surface enum that restates two or more values of an enum without
// being its home or a distinct concept.
func parityProblems(doc parityDoc, s modelSurfaces) []string {
	var out []string
	homes := map[string]bool{}
	for id, e := range doc.Enums {
		out = append(out, valueNoteProblems(id, e)...)
		for _, surface := range modelSurfaceNames {
			c, ok := e.Homes[surface]
			switch {
			case !ok:
				out = append(out, id+" "+surface+": no cell")
			case len(c.Names) == 0:
				if p := noteProblem(c.Note); p != "" {
					out = append(out, id+" "+surface+": "+p)
				}
				if _, defined := s.core[id]; surface == "core" && defined {
					out = append(out, id+" core: the core defines it; name the constants")
				}
			default:
				for _, n := range c.Names {
					homes[surface+" "+n] = true
					if p := parityHome(surface, n, id, e.carried(), e.Refused, s); p != "" {
						out = append(out, id+" "+surface+" "+n+": "+p)
					}
				}
			}
		}
	}
	out = append(out, inventedEnums(doc, s, homes)...)
	slices.Sort(out)
	return out
}

// valueNoteProblems lists every model_only value of e with no reason or
// not among its values, and every surface_only one likewise.
func valueNoteProblems(id string, e parityEnum) []string {
	var out []string
	for v, note := range e.ModelOnly {
		if !slices.Contains(e.Values, v) {
			out = append(out, id+" model_only "+v+": not one of its values")
		} else if p := noteProblem(note); p != "" {
			out = append(out, id+" model_only "+v+": "+p)
		}
	}
	for v, why := range e.SurfaceOnly {
		if !slices.Contains(e.Values, v) || strings.TrimSpace(why) == "" {
			out = append(out, id+" surface_only "+v+": not one of its values, or no reason")
		}
	}
	for v, why := range e.Refused {
		if slices.Contains(e.Values, v) || strings.TrimSpace(why) == "" {
			out = append(out, id+" refused "+v+": one of its values, or no reason")
		}
	}
	return out
}

// parityHome is why the home name of surface does not carry exactly want,
// "" when it does.
func parityHome(surface, name, id string, want []string, refused map[string]string, s modelSurfaces) string {
	switch surface {
	case "core":
		got, ok := s.core[id]
		if !ok {
			return "no Go definition in modelEnumCore"
		}
		return sameSet(got, want)
	case "mcp", "api", "chart":
		got, ok := s.enums[surface+" "+name]
		if !ok {
			return "no enum there"
		}
		return sameSet(slices.DeleteFunc(slices.Clone(got), func(v string) bool { _, old := refused[v]; return old }), want)
	case "cli":
		usage, ok := s.usage[name]
		if !ok {
			return "no flag of the tree"
		}
		return namesAll(usage, want, false)
	}
	dashboard := surface == "dashboard"
	if dashboard {
		name = "pkg/dashboard/frontend/src/" + name
	}
	text, ok := s.file(name)
	if !ok {
		return "no such file"
	}
	return namesAll(text, want, dashboard)
}

// sameSet is the values got lacks and those it adds over want, "" for none.
func sameSet(got, want []string) string {
	var lacks, adds []string
	for _, w := range want {
		if !slices.Contains(got, w) {
			lacks = append(lacks, w)
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			adds = append(adds, g)
		}
	}
	if len(lacks)+len(adds) == 0 {
		return ""
	}
	return fmt.Sprintf("lacks %v, invents %v", lacks, adds)
}

// namesAll is the values text does not name, "" when it names every one: as
// a whole word, or quoted when quoted is set.
func namesAll(text string, want []string, quoted bool) string {
	var lacks []string
	for _, w := range want {
		re := `(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(w) + `($|[^A-Za-z0-9-])`
		if quoted {
			re = `['"]` + regexp.QuoteMeta(w) + `['"]`
		}
		if !regexp.MustCompile(re).MatchString(text) {
			lacks = append(lacks, w)
		}
	}
	if len(lacks) == 0 {
		return ""
	}
	return fmt.Sprintf("does not name %v", lacks)
}

// inventedEnums lists every surface enum, home of none, that restates two
// or more values of a model enum and is not listed distinct: a second home
// or an invented variant.
func inventedEnums(doc parityDoc, s modelSurfaces, homes map[string]bool) []string {
	var out []string
	for at, vals := range s.enums {
		if homes[at] {
			continue
		}
		if _, ok := doc.Distinct[at]; ok {
			continue
		}
		for id, e := range doc.Enums {
			var shared []string
			for _, v := range vals {
				if slices.Contains(e.Values, v) {
					shared = append(shared, v)
				}
			}
			if len(shared) >= 2 {
				out = append(out, fmt.Sprintf("%s restates %v of %s: make it a home or list it distinct", at, shared, id))
			}
		}
	}
	for at, why := range doc.Distinct {
		if _, ok := s.enums[at]; !ok || strings.TrimSpace(why) == "" {
			out = append(out, "distinct "+at+": no such enum, or no reason")
		}
	}
	return out
}

// sizingProblems lists every field of a non-offering kind's schema whose
// name matches the sizing pattern: a size the model offers only where the
// item's own schema has one.
func sizingProblems(pattern *regexp.Regexp, schemas map[string][]byte) []string {
	var out []string
	for name, raw := range schemas {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			out = append(out, name+": unreadable schema")
			continue
		}
		out = append(out, sizingFields(name, v, pattern)...)
	}
	slices.Sort(out)
	return out
}

// upstreamResources matches the chart's own pod resources: upstream
// ResourceRequirements of a Pacto pod, no size a person picks for an item.
var upstreamResources = regexp.MustCompile(`"\$ref":"#/\$defs/(cpuMemory|resources)"`)

// kindList is a list of Kubernetes kinds (group, version, kind), such as
// Envoy Gateway's extensionManager.resources: API resources, no size.
func kindList(v any) bool {
	m, _ := v.(map[string]any)
	items, _ := m["items"].(map[string]any)
	props, _ := items["properties"].(map[string]any)
	_, g := props["group"]
	_, ver := props["version"]
	_, k := props["kind"]
	return m["type"] == "array" && len(props) == 3 && g && ver && k
}

func sizingFields(at string, v any, pattern *regexp.Regexp) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	props, _ := m["properties"].(map[string]any)
	for k, c := range props {
		raw, _ := json.Marshal(c)
		if pattern.MatchString(k) && !upstreamResources.Match(raw) && !kindList(c) {
			out = append(out, at+"."+k+": a sizing field outside an offering")
		}
		out = append(out, sizingFields(at+"."+k, c, pattern)...)
	}
	for _, k := range []string{"items", "additionalProperties"} {
		out = append(out, sizingFields(at, m[k], pattern)...)
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		branches, _ := m[k].([]any)
		for _, b := range branches {
			out = append(out, sizingFields(at, b, pattern)...)
		}
	}
	return out
}

// nonOfferingSchemas are the schemas of every kind the model gives no size
// that HEAD carries: each source type, the producer document, the
// installation settings (the chart's values.schema.json), the platform map,
// gates, agent access and placements.
func nonOfferingSchemas(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{"producer": producer.SchemaBytes()}
	for _, typ := range block.SourceTypes() {
		raw, _ := block.SourceSchema(typ)
		out["source "+typ] = raw
	}
	chart, ok := repoFile(chartSchema)
	expect(t, ok, "read %s", chartSchema)
	out["settings"] = []byte(chart)
	for _, k := range block.Kinds() {
		if k.Kind == block.KindLadder || k.Kind == block.KindPolicy || k.Kind == block.KindAgentAccess || k.Kind == block.KindPlacement {
			out[string(k.Kind)] = k.Document
		}
	}
	return out
}

// hasKey reports whether the dotted key is a property path of the JSON
// Schema v or a key path of the YAML values y.
func hasKey(v any, key string) bool {
	for _, k := range strings.Split(key, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		if props, ok := m["properties"].(map[string]any); ok {
			m = props
		}
		if v, ok = m[k]; !ok {
			return false
		}
	}
	return true
}

// TestModelParity (coherence C2): every enum of the model has one home per
// surface carrying exactly its values, and no surface restates one under
// another name or with another value.
func TestModelParity(t *testing.T) {
	doc := modelParity(t)
	for _, p := range parityProblems(doc, collectParitySurfaces(t)) {
		t.Error(p)
	}
	for id := range modelEnumCore() {
		_, ok := doc.Enums[id]
		expect(t, ok, "modelEnumCore defines %s, which model_parity.yaml lists no homes for", id)
	}
}

// TestNoSizingOutsideOfferings: sizes on OIDC settings, a gate or a source
// are a field the model gives none of them.
func TestNoSizingOutsideOfferings(t *testing.T) {
	sz := modelParity(t).Fields.Sizing
	expect(t, slices.Equal(sz.OnlyFor, []string{"offering"}), "only_for: %v", sz.OnlyFor)
	for _, p := range sizingProblems(regexp.MustCompile(sz.Pattern), nonOfferingSchemas(t)) {
		t.Error(p)
	}
	for _, w := range sz.Waits {
		t.Logf("sizing waits on %s", w)
	}
}

// TestNoSettingsSecondStore: no settings key holds what a kind's relation
// stores; a key a merging story still removes, or an open finding names, is
// logged, not failed, until the release's final gate.
func TestNoSettingsSecondStore(t *testing.T) {
	chart, _ := repoFile(chartSchema)
	var schema any
	expect(t, json.Unmarshal([]byte(chart), &schema) == nil, "chart schema json")
	values, _ := repoFile("integrations/kubernetes/charts/pacto-operator/values.yaml")
	var vals any
	expect(t, yaml.Unmarshal([]byte(values), &vals) == nil, "chart values yaml")
	for _, k := range modelParity(t).Fields.SecondStores {
		if !hasKey(schema, k.Key) && !hasKey(vals, k.Key) {
			continue
		}
		if k.Waits != "" && slices.Contains(inventoryWaits, k.Waits) {
			t.Logf("settings key %s stores the %s kind's relation until %s: %s", k.Key, k.Owner, k.Waits, k.Why)
			continue
		}
		if k.Finding != "" {
			t.Logf("settings key %s stores the %s kind's relation, an open finding: %s", k.Key, k.Owner, k.Finding)
			continue
		}
		if file, test, _ := strings.Cut(k.Seed, " "); k.Seed != "" {
			src, _ := repoFile(file)
			expect(t, strings.Contains(src, "func "+test+"(t *testing.T)"), "settings key %s seeds the %s kind, and %s names no test pinning it", k.Key, k.Owner, k.Seed)
			continue
		}
		t.Errorf("settings key %s is a second store of the %s kind's relation", k.Key, k.Owner)
	}
}

// TestModelParityCatchesGaps: the checks themselves name a home that lacks
// or invents a value, a missing cell, a stray pending story, a restated
// enum, a stale distinct entry, a sizing field and a second-store key.
func TestModelParityCatchesGaps(t *testing.T) {
	ok := inventoryCell{Note: "n/a: fixture"}
	e := parityEnum{Values: []string{"a", "b", "c"}, ModelOnly: map[string]string{"c": "pending: 999-S1"},
		Homes: map[string]inventoryCell{"core": {Names: []string{"x"}}, "cli": {Names: []string{"do --it"}}, "mcp": {Names: []string{"tool.arg"}},
			"api": {Names: []string{"S.p"}}, "chart": ok, "dashboard": {Names: []string{"gone.ts"}}, "docs": {Names: []string{"docs/a.md"}}}}
	doc := parityDoc{Enums: map[string]parityEnum{"fx": e}, Distinct: map[string]string{"api Gone.p": "x"}}
	s := modelSurfaces{core: map[string][]string{"fx": {"a", "b", "z"}},
		enums: map[string][]string{"mcp tool.arg": {"a"}, "api S.p": {"a", "b"}, "api Copy.p": {"b", "a", "q"}},
		usage: map[string]string{"do --it": "a or bee"},
		file:  func(rel string) (string, bool) { return "`a` and `b`", rel == "docs/a.md" }}
	got := strings.Join(parityProblems(doc, s), "\n")
	for _, want := range []string{"fx core x: lacks [], invents [z]", "fx model_only c: pending on 999-S1", "fx cli do --it: does not name [b]",
		"fx mcp tool.arg: lacks [b]", "fx dashboard gone.ts: no such file", "api Copy.p restates [b a] of fx", "distinct api Gone.p: no such enum"} {
		expect(t, strings.Contains(got, want), "missing %q in:\n%s", want, got)
	}
	expect(t, !strings.Contains(got, "fx api S.p") && !strings.Contains(got, "fx docs"), "a matching home is a problem:\n%s", got)
	delete(e.Homes, "chart")
	doc.Enums["fx"] = e
	expect(t, strings.Contains(strings.Join(parityProblems(doc, s), "\n"), "fx chart: no cell"), "a missing cell goes unnoticed")

	sizes := sizingProblems(regexp.MustCompile(`^(size|resources)$`), map[string][]byte{
		"oidc": []byte(`{"properties":{"oidc":{"properties":{"size":{"enum":["small"]},"resources":{"$ref":"#/$defs/cpuMemory"}}}}}`)})
	expect(t, slices.Equal(sizes, []string{"oidc.oidc.size: a sizing field outside an offering"}), "sizing: %v", sizes)

	schema := map[string]any{"properties": map[string]any{"mcp": map[string]any{"properties": map[string]any{"scopes": map[string]any{}}}}}
	expect(t, hasKey(schema, "mcp.scopes") && !hasKey(schema, "mcp.tools"), "a schema key goes unnoticed")
	expect(t, hasKey(map[string]any{"delivery": map[string]any{"ladder": []any{}}}, "delivery.ladder"), "a values key goes unnoticed")
}

// TestModelParityMatchesTheDomainModel: with the maintainer's canonical
// model at hand, every enum's values are the model's plus surface_only and
// the sizing rule is the model's.
func TestModelParityMatchesTheDomainModel(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "superpowers", "domain-model.yaml"))
	if err != nil {
		t.Skip("docs/superpowers/domain-model.yaml is local to the maintainer's checkout")
	}
	var model any
	expect(t, yaml.Unmarshal(raw, &model) == nil, "parse domain-model.yaml")
	doc := modelParity(t)
	for id, e := range doc.Enums {
		var want []string
		for _, v := range e.Values {
			if _, ok := e.SurfaceOnly[v]; !ok {
				want = append(want, v)
			}
		}
		got := modelValues(model, strings.Split(e.Model, "."))
		if p := sameSet(slices.Compact(sortedCopy(got)), want); p != "" {
			t.Errorf("%s: model_parity.yaml against domain-model.yaml %s: %s", id, e.Model, p)
		}
	}
	m, _ := model.(map[string]any)["sizing"].(map[string]any)
	expect(t, m["field_pattern"] == doc.Fields.Sizing.Pattern, "sizing pattern: model %v, parity %s", m["field_pattern"], doc.Fields.Sizing.Pattern)
	only, _ := json.Marshal(m["only_for"])
	expect(t, string(only) == `["offering"]`, "sizing only_for: model %s", only)
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// modelIdentifier is a value the model states as an identifier.
var (
	modelIdentifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	modelAlternates = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9.-]*(\s*\|\s*[A-Za-z0-9][A-Za-z0-9.-]*)+`)
)

// modelValues is what the model states at path: a map's keys, a string's
// first "a | b" run or the string itself when it is an identifier; a *
// segment takes every key.
func modelValues(v any, path []string) []string {
	if len(path) == 0 {
		switch x := v.(type) {
		case map[string]any:
			out := make([]string, 0, len(x))
			for k := range x {
				out = append(out, k)
			}
			return out
		case string:
			if run := modelAlternates.FindString(x); run != "" {
				var out []string
				for _, p := range strings.Split(run, "|") {
					out = append(out, strings.TrimSpace(p))
				}
				return out
			}
			if modelIdentifier.MatchString(x) {
				return []string{x}
			}
		}
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	if path[0] != "*" {
		return modelValues(m[path[0]], path[1:])
	}
	var out []string
	for _, c := range m {
		out = append(out, modelValues(c, path[1:])...)
	}
	return out
}

// TestNoModelParityCellIsPending fails the release's final gate
// (PACTO_WAVE_FINAL=1) on any cell, value or field a merging story owes.
func TestNoModelParityCellIsPending(t *testing.T) {
	doc := modelParity(t)
	var owed []string
	for id, e := range doc.Enums {
		for surface, c := range e.Homes {
			if strings.HasPrefix(c.Note, "pending: ") {
				owed = append(owed, id+" "+surface+" ("+strings.TrimPrefix(c.Note, "pending: ")+")")
			}
		}
		for v, note := range e.ModelOnly {
			if strings.HasPrefix(note, "pending: ") {
				owed = append(owed, id+" "+v+" ("+strings.TrimPrefix(note, "pending: ")+")")
			}
		}
	}
	for _, w := range doc.Fields.Sizing.Waits {
		owed = append(owed, "sizing "+w)
	}
	for _, k := range doc.Fields.SecondStores {
		if k.Waits != "" || k.Finding != "" {
			owed = append(owed, "second store "+k.Key+" ("+k.Waits+k.Finding+")")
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
