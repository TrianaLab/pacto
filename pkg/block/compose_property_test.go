package block

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestClaimRefsRoundTripsThroughPartsOf (D3, property): for generated
// composed offerings of 2 to 6 parts (200-character claim names among
// them) and generated service values, ClaimRefs expands a claim into one
// configuration per part, each <claim>-<part> with partOf, its values the
// service's over the composer's, and PartsOf folds exactly those parts
// under the claim; a value for a field the composer did not leave open is
// ParameterHidden at that field.
func TestClaimRefsRoundTripsThroughPartsOf(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 706))
	fields := []string{"size", "storageGi", "host", "gateway", "class", "replicas"}
	for run := range 300 {
		n := 2 + r.IntN(5)
		var parts []contract.Part
		for i := range n {
			p := contract.Part{Name: fmt.Sprintf("p%d", i), Ref: fmt.Sprintf("oci://reg.io/acme/o%d@sha256:%064d", i, i), Values: map[string]any{}}
			for _, f := range fields {
				switch r.IntN(3) {
				case 0:
					p.Values[f] = "c-" + f
				case 1:
					p.Open = append(p.Open, f)
				}
			}
			parts = append(parts, p)
		}
		composed := "oci://reg.io/acme/stack@sha256:" + strings.Repeat("e", 64)
		read := func(ref string) (*contract.Contract, schemax.Doc) {
			if ref == composed {
				return &contract.Contract{Service: contract.Service{Name: "stack", Offering: "stack", Parts: parts}}, nil
			}
			return &contract.Contract{Service: contract.Service{Offering: "o"}}, nil
		}
		claim := "data"
		if run%10 == 0 {
			claim = strings.Repeat("c", 200)
		}
		values, want := map[string]any{}, map[string]map[string]any{}
		for _, p := range parts {
			mine := map[string]any{}
			for _, f := range p.Open {
				if r.IntN(2) == 0 {
					mine[f] = "s-" + f
				}
			}
			if len(mine) > 0 {
				values[p.Name] = mine
			}
			want[claim+"-"+p.Name] = mergeOver(p.Values, mine)
		}
		out, expanded, err := ClaimRefs([]any{map[string]any{"name": claim, "ref": composed, "values": values}}, read)
		if err != nil || !expanded || len(out) != n {
			t.Fatalf("run %d: %v %v %d", run, err, expanded, len(out))
		}
		var cfgs []contract.Configuration
		for _, e := range out {
			m := e.(map[string]any)
			got, _ := m["values"].(map[string]any)
			if got == nil {
				got = map[string]any{}
			}
			if m["partOf"] != claim || !reflect.DeepEqual(got, want[m["name"].(string)]) {
				t.Fatalf("run %d: %v, want values %v", run, m, want[m["name"].(string)])
			}
			cfgs = append(cfgs, contract.Configuration{Name: m["name"].(string), PartOf: claim})
		}
		idx := PartsOf(nil, cfgs)
		if len(idx.Head) != n || len(idx.Shared) != 0 {
			t.Fatalf("run %d: %+v", run, idx)
		}
		for _, c := range cfgs {
			if idx.Head[c.Name] != claim {
				t.Fatalf("run %d: %s folds under %q", run, c.Name, idx.Head[c.Name])
			}
		}
		// a field the composer set for every service
		for i, p := range parts {
			for f := range p.Values {
				_, _, err := ClaimRefs([]any{map[string]any{"name": claim, "ref": composed, "values": map[string]any{p.Name: map[string]any{f: "x"}}}}, read)
				if re, ok := refusal.As(err); !ok || re.Code != refusal.ParameterHidden || re.Path != "edit.add_configuration_refs[0].values."+p.Name+"."+f {
					t.Fatalf("run %d part %d: %v", run, i, err)
				}
				break
			}
		}
	}
}
