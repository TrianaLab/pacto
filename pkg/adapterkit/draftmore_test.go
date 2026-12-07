package adapterkit

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// TestDraftAdapterReadRefusals: a bundle with no interface block, an XRD
// that does not parse and an XRD that serves no version draft nothing.
func TestDraftAdapterReadRefusals(t *testing.T) {
	unserved := strings.Replace(strings.Replace(brownfieldXRD, "served: true", "served: false", 1), "referenceable: true", "referenceable: false", 1)
	for name, tc := range map[string]struct {
		edit func(*DraftInput)
		want string
	}{
		"no interface": {func(in *DraftInput) { in.Interface = Bundle{} }, "AdapterInterfaceMismatch implements"},
		"unparsable":   {func(in *DraftInput) { in.XRD = []byte("spec: [") }, "AdapterInterfaceMismatch target"},
		"no version":   {func(in *DraftInput) { in.XRD = []byte(unserved) }, "AdapterInterfaceMismatch target"},
	} {
		t.Run(name, func(t *testing.T) {
			in := draftIn(t)
			tc.edit(&in)
			if d := DraftAdapter(in); d.Files != nil || !slices.Equal(refusalCodes(d.Refusals), []string{tc.want}) {
				t.Errorf("refusals %v files %d", refusalCodes(d.Refusals), len(d.Files))
			}
		})
	}
}

// TestDraftAdapterNamesCollidingExtensions: a second XRD field of a name
// already taken is an extension named by its camelCase path, and untyped or
// preserve-unknown fields are no extension.
func TestDraftAdapterNamesCollidingExtensions(t *testing.T) {
	in := draftIn(t)
	in.XRD = []byte(strings.Replace(brownfieldXRD, "                compositionRef:", `                zone: {type: object, properties: {tier: {type: string}}}
                blob: {type: object, x-kubernetes-preserve-unknown-fields: true}
                odd: true
                compositionRef:`, 1))
	d := DraftAdapter(in)
	doc, err := producer.ParseBinding(d.Files[AdapterFile])
	if err != nil || len(d.Refusals) > 0 {
		t.Fatalf("%v %v", err, refusalCodes(d.Refusals))
	}
	if doc.Fields["extensions.acmeXpostgres.zoneTier"] != (producer.AdapterField{To: "spec.zone.tier"}) || doc.Fields["extensions.acmeXpostgres.tier"].To != "spec.parameters.tier" {
		t.Errorf("fields %v", doc.Fields)
	}
	for k := range doc.Fields {
		if strings.Contains(k, "blob") || strings.Contains(k, "odd") {
			t.Errorf("an untyped field is an extension: %s", k)
		}
	}
}

// TestDraftAdapterDefaultClass: an interface with no class serves default
// from its one Composition and refuses to guess among several.
func TestDraftAdapterDefaultClass(t *testing.T) {
	const schema = "configuration/provisioning.schema.json"
	in := draftIn(t)
	in.Interface = with(in.Interface, schema, `"required": ["class"],`, "")
	in.Interface = with(in.Interface, schema, `"class": {"type": "string", "enum": ["small", "medium", "large"], "x-pacto-tier": "contract"},`, "")
	in.Compositions = []string{"pg"}
	d := DraftAdapter(in)
	doc, _ := producer.ParseBinding(d.Files[AdapterFile])
	if len(d.Refusals) > 0 || !maps1(doc.Classes, producer.DefaultClass, "pg") {
		t.Fatalf("one Composition: %v %s", refusalCodes(d.Refusals), d.Files[AdapterFile])
	}
	in.Compositions = []string{"pg-a", "pg-b"}
	if got := refusalCodes(DraftAdapter(in).Refusals); !slices.Equal(got, []string{"ClassNotOffered classes.default"}) {
		t.Errorf("several Compositions: %v", got)
	}
}

// maps1 says m holds k: v and nothing else.
func maps1(m map[string]string, k, v string) bool { return len(m) == 1 && m[k] == v }

// TestDraftAdapterCarriesReadiness: the draft keeps the interface's
// readiness and copies each evidence file the interface ships, once.
func TestDraftAdapterCarriesReadiness(t *testing.T) {
	in := draftIn(t)
	c := *in.Interface.Contract
	c.Readiness = &contract.Readiness{Expires: "2027-01-01", Claims: []contract.ReadinessClaim{
		{ID: "docs", Evidence: "docs.md"}, {ID: "again", Evidence: "docs.md"}, {ID: "none"}, {ID: "gone", Evidence: "missing.md"},
	}}
	in.Interface.Contract = &c
	d := DraftAdapter(in)
	if string(d.Files["docs.md"]) != string(in.Interface.Files["docs.md"]) || d.Files["missing.md"] != nil {
		t.Errorf("evidence files: %v", slices.Sorted(maps.Keys(d.Files)))
	}
	if !strings.Contains(string(d.Files["pacto.yaml"]), "evidence: docs.md") {
		t.Errorf("pacto.yaml drops the readiness:\n%s", d.Files["pacto.yaml"])
	}
	if got := readinessEvidence(&c); !slices.Equal(got, []string{"docs.md", "missing.md"}) {
		t.Errorf("readinessEvidence = %v", got)
	}
}

// TestAnnotatedAddsMetadata: an XRD with no metadata gains it with the
// implements annotation.
func TestAnnotatedAddsMetadata(t *testing.T) {
	if got := string(annotated(map[string]any{"kind": "CompositeResourceDefinition"}, "postgresql")); !strings.Contains(got, AnnotationImplements+": postgresql") {
		t.Errorf("%s", got)
	}
}

// TestKeyOf: kebab words join lowerCamelCase and empty words drop.
func TestKeyOf(t *testing.T) {
	for in, want := range map[string]string{"acme-xpostgres": "acmeXpostgres", "aws-rds-pg": "awsRdsPg", "a--b": "aB", "solo": "solo"} {
		if got := KeyOf(in); got != want {
			t.Errorf("KeyOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSecretKeysOf: the keys of every Secret base in a pipeline's resources,
// data and stringData alike, sorted and unique; other kinds count for none.
func TestSecretKeysOf(t *testing.T) {
	res := func(kind string, data map[string]any, stringData map[string]any) any {
		return map[string]any{"base": map[string]any{"kind": kind, "data": data, "stringData": stringData}}
	}
	comps := []map[string]any{
		{"spec": map[string]any{"pipeline": []any{map[string]any{"input": map[string]any{"resources": []any{
			res("Secret", map[string]any{"password": "x", "host": "y"}, map[string]any{"port": "5432"}),
			res("Instance", map[string]any{"ignored": "x"}, nil),
		}}}}}},
		{"spec": map[string]any{"pipeline": []any{map[string]any{"input": map[string]any{"resources": []any{
			res("Secret", nil, map[string]any{"host": "z", "uri": "u"}),
		}}}}}},
		{"spec": "not a map"},
	}
	if got := SecretKeysOf(comps); !slices.Equal(got, []string{"host", "password", "port", "uri"}) {
		t.Errorf("SecretKeysOf = %v", got)
	}
}

// TestXRDVersion: the referenceable version wins, else the first served,
// else none.
func TestXRDVersion(t *testing.T) {
	read := func(versions string) string {
		x, err := ReadXRD([]byte("spec:\n  group: g\n  versions: " + versions + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		return x.Version()
	}
	if v := read("[{name: v1}, {name: v2, served: true}, {name: v3, served: true}]"); v != "v2" {
		t.Errorf("first served = %q", v)
	}
	if v := read("[{name: v1, served: true}, {name: v2, served: true, referenceable: true}]"); v != "v2" {
		t.Errorf("referenceable = %q", v)
	}
	if v := read("[{name: v1}]"); v != "" {
		t.Errorf("none served = %q", v)
	}
}

// TestProofsOn: On fills Cluster from Targets for the adapter's target and
// keeps a Cluster already read.
func TestProofsOn(t *testing.T) {
	b := Brownfield{XRD: "sha256:x", Cluster: "uid-1"}
	p := Proofs{Targets: map[string]Brownfield{"g/Kind": b}}
	if got := p.On("g/Kind"); got.Cluster == nil || got.Cluster.Cluster != "uid-1" {
		t.Errorf("target read: %+v", got.Cluster)
	}
	if got := p.On("g/Other"); got.Cluster != nil {
		t.Errorf("another target: %+v", got.Cluster)
	}
	own := Brownfield{Cluster: "uid-2"}
	p.Cluster = &own
	if got := p.On("g/Kind"); got.Cluster != &own {
		t.Errorf("a Cluster of its own is replaced: %+v", got.Cluster)
	}
}
