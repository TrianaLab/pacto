package fleet

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestNotDeliveredNamesTheVersionTheBoxFirstArrivedIn (cold test 13 C5, 14
// C9): with 1.0.0 running, 1.1.0 adding db and 1.2.0 keeping it, the box was
// added in 1.1.0 and arrives with 1.2.0, which replaced it; an unreadable
// revision is skipped.
func TestNotDeliveredNamesTheVersionTheBoxFirstArrivedIn(t *testing.T) {
	rev := func(v string, cfgs ...string) *ContractRevision {
		c := &contract.Contract{}
		for _, n := range cfgs {
			c.Configurations = append(c.Configurations, contract.Configuration{Name: n})
		}
		return &ContractRevision{Key: RevisionKey("orders@" + v), Version: v, Contract: c}
	}
	r0, r1, r2 := rev("1.0.0"), rev("1.1.0", "db"), rev("1.2.0", "db")
	snap := &FleetSnapshot{
		Revisions: map[RevisionKey]*ContractRevision{r0.Key: r0, r1.Key: r1, r2.Key: r2, "lost": {Key: "lost", Version: "1.0.5"}},
		Targets:   map[TargetKey]*TargetRecord{"t": {Key: "t", Environment: "test", ContractRevision: r0.Key}},
	}
	s := &ServiceRecord{Revisions: []RevisionKey{r2.Key, "lost", r0.Key, r1.Key}, Targets: []TargetKey{"t"}}
	q := &Query{snap: snap}
	if got := q.notDelivered(s, r2, "test", "db"); got == nil || got.Version != "1.2.0" || got.Added != "1.1.0" || got.Running != "1.0.0" {
		t.Fatalf("got %+v", got)
	}
}
