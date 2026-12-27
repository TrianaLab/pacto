package block

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNameConfigurations (R15-fields): a refusal inside one of the
// contract's configurations serves that configuration's name and the key
// inside its values, so the builder opens the block and field from them,
// never from the message.
func TestNameConfigurations(t *testing.T) {
	decl := []byte("pactoVersion: \"2.0\"\nservice:\n  name: pay\n  version: 1.0.0\nconfigurations:\n  - name: db\n    ref: oci://r/pg@sha256:1\n  - name: cache\n    ref: oci://r/redis@sha256:2\n")
	p := Plan{Declarations: decl, Refusals: []refusal.Refusal{
		{Path: "configurations[1].values"}, {Path: "configurations[0].values.egressCIDRs.0"}, {Path: "configurations[1].values", Field: "size"},
		{Path: "configurations[9].ref"}, {Path: "service.name"},
	}}
	nameConfigurations(&p)
	want := [][2]string{{"cache", ""}, {"db", "egressCIDRs.0"}, {"cache", "size"}, {"", ""}, {"", ""}}
	for i, r := range p.Refusals {
		if r.Configuration != want[i][0] || r.Field != want[i][1] {
			t.Errorf("%d: %q %q, want %v", i, r.Configuration, r.Field, want[i])
		}
	}
	none := Plan{Declarations: []byte("{"), Refusals: []refusal.Refusal{{Path: "configurations[0].values"}}}
	if nameConfigurations(&none); none.Refusals[0].Configuration != "" {
		t.Error("a plan with no contract names a configuration")
	}
}
