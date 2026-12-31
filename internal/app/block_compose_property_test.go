package app

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestComposedOfferingPreviewIsWhatPublishes (D3, property): for generated
// selections of 2 to 6 offerings with generated defaults and open fields,
// the plan's preview is byte for byte the contract that publishes, its
// head and parts are the selection, and a service's claim of it expands
// into one configuration per part.
func TestComposedOfferingPreviewIsWhatPublishes(t *testing.T) {
	e := newComposeEnv(t)
	var offs []string
	for i := range 6 {
		name := fmt.Sprintf("o%d", i)
		repo := e.registry + "/" + name
		offs = append(offs, "oci://"+repo+"@"+e.pushFiles(t, repo, "1.0.0", map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: platform}, offering: " + name + "}\n" +
				"configurations:\n  - {name: provisioning, schema: core.json, required: true}\n"),
			"core.json": []byte(`{"type":"object","additionalProperties":false,"properties":{"a":{"type":"string"},"b":{"type":"string"},"c":{"type":"string"}}}`)}, e.vendor))
	}
	ctx := e.ctx(t)
	pl := offeringPlanner{e.svc}
	r := rand.New(rand.NewPCG(706, 4))
	for run := range 12 {
		pick := r.Perm(6)[:2+r.IntN(5)]
		var parts []map[string]any
		var names []string
		for _, i := range pick {
			p := map[string]any{"name": fmt.Sprintf("part-%d", i), "ref": offs[i]}
			var open []any
			values := map[string]any{}
			for _, f := range []string{"a", "b", "c"} {
				switch r.IntN(3) {
				case 0:
					values[f] = "v" + f
				case 1:
					open = append(open, f)
				}
			}
			if len(values) > 0 {
				p["values"] = values
			}
			if len(open) > 0 {
				p["open"] = open
			}
			parts = append(parts, p)
			names = append(names, p["name"].(string))
		}
		name := fmt.Sprintf("stack-%d", run)
		c := composeChange(name, parts...)
		p, err := pl.Plan(ctx, c)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if !reflect.DeepEqual(p.Parts, map[string][]string{name: names}) {
			t.Fatalf("run %d: %v, want %v", run, p.Parts, names)
		}
		p.Change = c
		ref, err := pl.Publish(ctx, p, block.Approval{})
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
		if err != nil || string(b.RawYAML) != string(p.Declarations) {
			t.Fatalf("run %d: the published contract is not the preview: %v\n%s\n---\n%s", run, err, b.RawYAML, p.Declarations)
		}
		set, err := e.svc.offeringNames(ctx, e.registry, map[string]any{"add_configuration_refs": []any{map[string]any{"name": "claim", "ref": name}}})
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		var got []string
		for _, x := range set["add_configuration_refs"].([]any) {
			got = append(got, x.(map[string]any)["name"].(string))
		}
		want := make([]string, len(names))
		for i, n := range names {
			want[i] = "claim-" + n
		}
		if !slices.Equal(got, want) {
			t.Fatalf("run %d: claimed %v, want %v", run, got, want)
		}
	}
}
