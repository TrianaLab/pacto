package facts

import (
	"errors"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestAgentsAutonomy (R17-12): every agent (a service whose newest revision exposes an mcp interface) is listed with the
// level of each of its Stages, an agent with no Stage once with none, and any other service never; unknown with no
// autonomy reader, and a failed read fails.
func TestAgentsAutonomy(t *testing.T) {
	rev := func(k, svc string, ifs ...string) *fleet.ContractRevision {
		c := &contract.Contract{}
		for _, i := range ifs {
			c.Interfaces = append(c.Interfaces, contract.Interface{Name: i, Type: i})
		}
		return &fleet.ContractRevision{Key: fleet.RevisionKey(k), Service: svc, Contract: c}
	}
	snap := &fleet.FleetSnapshot{
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
			"pay-agent": {Key: "pay-agent", Name: "pay-agent", Revisions: []fleet.RevisionKey{"pa"}},
			"helper":    {Key: "helper", Name: "helper", Revisions: []fleet.RevisionKey{"h"}},
			"web":       {Key: "web", Name: "web", Revisions: []fleet.RevisionKey{"w"}},
			"inferred":  {Key: "inferred", Name: "inferred"},
			"bare":      {Key: "bare", Name: "bare", Revisions: []fleet.RevisionKey{"b"}},
		},
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{"pa": rev("pa", "pay-agent", "mcp"), "h": rev("h", "helper", "openapi", "mcp"), "w": rev("w", "web", "openapi"), "b": {Key: "b", Service: "bare"}},
	}
	q := fleet.NewQuery(snap)
	var fail error
	in := Input{Q: q, Live: &Live{Autonomy: func(s string) ([]StageLevel, error) {
		if s == "pay-agent" {
			return []StageLevel{{"prod", "advise"}, {"test", "autonomous"}}, fail
		}
		return nil, fail
	}}}
	f, err := Compute(in, "agents.autonomy", Scope{})
	if err != nil || !f.Known || !slices.Equal(f.Rows, []string{"helper\t\t", "pay-agent\tprod\tadvise", "pay-agent\ttest\tautonomous"}) {
		t.Fatalf("agents.autonomy = %q %t %v", f.Rows, f.Known, err)
	}
	if f, _ := Compute(Input{Q: q, Live: &Live{}}, "agents.autonomy", Scope{}); f.Known {
		t.Error("no autonomy reader is unknown")
	}
	fail = errors.New("boom")
	if _, err := Compute(in, "agents.autonomy", Scope{}); err == nil {
		t.Error("a failed autonomy read is no answer")
	}
}
