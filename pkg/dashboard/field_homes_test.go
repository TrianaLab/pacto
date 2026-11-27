package dashboard

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// field-homes.yaml (#600) says where every contract field and every attribute of
// the product detail payloads renders today and where the redesign renders it, so a
// field added without a home in the dashboard fails here before any page moves.

const (
	fieldHomesFile    = "field-homes.yaml"
	fieldCoverageFile = "../validation/schema/field-coverage.yaml"
	openAPIFile       = "frontend/src/lib/generated/openapi.json"
)

// fieldHomePayloads are the detail payloads whose attributes need a home: the
// product entity details, the attention item, the delivery Stage, record,
// lifecycle, blame and undo answers, the publisher trust answer, the run records,
// the status strip every entity detail carries and the cluster summary every product
// answer lists.
var fieldHomePayloads = []string{
	"ProductServiceDetail", "ProductRevisionDetail", "ProductTargetDetail", "ProductOwnerDetail",
	"ProductDomainDetail", "ProductOfferingDetail", "ProductSourceDetail", "ProductTemplateDetail",
	"Fleet.ExternalDetailData", "ProductAttentionItem", "StageHistory", "RecordOutputBody",
	"LifecycleOutputBody", "TrustOutputBody", "BlameOutputBody", "UndoOutputBody", "StatsRecordsAnswer",
	"Fleet.EntityStatus", "TeamAnswer", "PersonAnswer", "Fleet.ClusterSummary",
}

var fieldHomePages = map[string]bool{
	"service": true, "revision": true, "target": true, "owner": true, "person": true, "domain": true,
	"offering": true, "golden-path": true, "external": true, "cluster": true, "stage": true,
	"source": true, "decision": true, "runs": true, "my-work": true, "published": true,
}

var sectionSlug = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

type fieldHome struct {
	Today     string `yaml:"today"`
	Container string `yaml:"container"`
	Home      *struct {
		Page    string `yaml:"page"`
		Section string `yaml:"section"`
	} `yaml:"home"`
}

type fieldHomesDoc struct {
	Schema map[string]fieldHome            `yaml:"schema"`
	API    map[string]map[string]fieldHome `yaml:"api"`
}

func decodeStrict(t *testing.T, file string, into any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
}

func loadFieldHomes(t *testing.T) fieldHomesDoc {
	t.Helper()
	var doc fieldHomesDoc
	decodeStrict(t, fieldHomesFile, &doc)
	return doc
}

// coveragePaths reads the schema paths of a field coverage inventory.
func coveragePaths(t *testing.T, file string) []string {
	t.Helper()
	var doc struct {
		Fields map[string]yaml.Node `yaml:"fields"`
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	return slices.Sorted(maps.Keys(doc.Fields))
}

// diffPaths returns the wanted paths with no entry and the entries naming no
// wanted path.
func diffPaths[V any](want []string, got map[string]V) (missing, extra []string) {
	for _, p := range want {
		if _, ok := got[p]; !ok {
			missing = append(missing, p)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(got)) {
		if !slices.Contains(want, p) {
			extra = append(extra, p)
		}
	}
	return missing, extra
}

func requireSamePaths[V any](t *testing.T, what string, want []string, got map[string]V) {
	t.Helper()
	missing, extra := diffPaths(want, got)
	if len(missing) > 0 {
		t.Errorf("%s: no home for %s", what, strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		t.Errorf("%s: entries name no field: %s", what, strings.Join(extra, ", "))
	}
}

func TestFieldHomesCoverSchema(t *testing.T) {
	requireSamePaths(t, "schema", coveragePaths(t, fieldCoverageFile), loadFieldHomes(t).Schema)
}

// childRef names the schema a property refers to and the path suffix of that step:
// "" for an object, "[]" for array items and "{}" for map values.
func childRef(prop map[string]any) (name, suffix string) {
	if ref, ok := prop["$ref"].(string); ok {
		return refName(ref), ""
	}
	if items, ok := prop["items"].(map[string]any); ok {
		if ref, ok := items["$ref"].(string); ok {
			return refName(ref), "[]"
		}
	}
	if values, ok := prop["additionalProperties"].(map[string]any); ok {
		if ref, ok := values["$ref"].(string); ok {
			return refName(ref), "{}"
		}
	}
	return "", ""
}

func refName(ref string) string { return ref[strings.LastIndex(ref, "/")+1:] }

func properties(schemas map[string]any, name string) map[string]any {
	s, _ := schemas[name].(map[string]any)
	props, _ := s["properties"].(map[string]any)
	return props
}

// payloadPaths returns every property path of a payload, two levels deep.
func payloadPaths(schemas map[string]any, name string) []string {
	var paths []string
	for p, v := range properties(schemas, name) {
		paths = append(paths, p)
		child, suffix := childRef(v.(map[string]any))
		for c := range properties(schemas, child) {
			paths = append(paths, p+suffix+"."+c)
		}
	}
	sort.Strings(paths)
	return paths
}

func loadSchemas(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(openAPIFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Components.Schemas
}

func TestFieldHomesCoverAPI(t *testing.T) {
	doc := loadFieldHomes(t)
	requireSamePaths(t, "api payloads", fieldHomePayloads, doc.API)
	schemas := loadSchemas(t)
	for _, name := range fieldHomePayloads {
		if properties(schemas, name) == nil {
			t.Errorf("%s: no such schema with properties in %s", name, openAPIFile)
			continue
		}
		requireSamePaths(t, name, payloadPaths(schemas, name), doc.API[name])
	}
}

// eachHome visits every entry with its id: the path for a schema entry and
// "<payload>:<path>" for an api entry (the data-field value a page renders).
func eachHome(doc fieldHomesDoc, visit func(id string, h fieldHome)) {
	for p, h := range doc.Schema {
		visit(p, h)
	}
	for payload, entries := range doc.API {
		for p, h := range entries {
			visit(payload+":"+p, h)
		}
	}
}

func TestFieldHomesNoLossFromToday(t *testing.T) {
	eachHome(loadFieldHomes(t), func(id string, h fieldHome) {
		switch {
		case h.Container != "" && (h.Home != nil || h.Today != ""):
			t.Errorf("%s: a container has no today or home of its own", id)
		case h.Container != "":
		case h.Today == "":
			t.Errorf("%s: today is empty (write none when nothing renders it)", id)
		case h.Home == nil:
			// A field rendered today must keep a home; one rendered nowhere gets one too.
			t.Errorf("%s: no home (today: %s)", id, h.Today)
		}
	})
}

func TestFieldHomesPagesKnown(t *testing.T) {
	eachHome(loadFieldHomes(t), func(id string, h fieldHome) {
		if h.Home == nil {
			return
		}
		if !fieldHomePages[h.Home.Page] {
			t.Errorf("%s: unknown page %q", id, h.Home.Page)
		}
		if !sectionSlug.MatchString(h.Home.Section) {
			t.Errorf("%s: section %q is not a section id", id, h.Home.Section)
		}
	})
}
