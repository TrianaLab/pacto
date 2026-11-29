package cli

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// seenPlanner records the change each plan and publish ran with and the
// approval of each publish.
type seenPlanner struct {
	changes  []block.Change
	approved []block.Approval
}

func (s *seenPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	s.changes = append(s.changes, c)
	return block.Plan{Kind: c.Kind, Name: c.Name, Change: c, IntentDigest: "sha256:i"}, nil
}

func (s *seenPlanner) Publish(_ context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	s.changes, s.approved = append(s.changes, p.Change), append(s.approved, a)
	return block.Ref{Repo: p.Change.Registry + "/" + p.Name, Version: "draft-1"}, nil
}

// TestDashboardBlocks: only a local dashboard that writes gets a block
// writer; it plans and publishes in the dashboard's registry (or below
// it) as a draft on the person's behalf, and refuses any other registry.
func TestDashboardBlocks(t *testing.T) {
	noKube(t)
	v := viper.New()
	v.Set("dashboard.registry", "reg.io/acme")
	pl := &seenPlanner{}
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: pl}})
	expect(t, newDashboardBlocks(nil, k) == nil, "no declarer, no writer")
	shared, _ := newDashboardDeclarer(v, nil, &dashboardIdentity{auth: authn.NewOpen()}, nil)
	expect(t, newDashboardBlocks(shared, k) == nil, "a shared dashboard serves no block write")
	local, err := newDashboardDeclarer(v, nil, &dashboardIdentity{auth: authn.NewLocal(),
		state: func(context.Context) authn.State { return authn.State{Person: authn.Person{User: "ana"}} }}, nil)
	expect(t, err == nil, "local declarer: %v", err)
	w := newDashboardBlocks(local, k)
	expect(t, w != nil, "a local dashboard that writes serves the block writes")
	r := httptest.NewRequest("POST", "/api/block/plan", nil)
	p, err := w.Plan(r, block.Change{Kind: block.KindService, Name: "pay"})
	expect(t, err == nil && p.IntentDigest == "sha256:i" && pl.changes[0].Registry == "reg.io/acme",
		"plan in the dashboard's registry: %v %+v", err, pl.changes)
	ref, err := w.Publish(r, block.Plan{Kind: block.KindService, Name: "pay", Change: block.Change{Kind: block.KindService, Name: "pay", Registry: "reg.io/acme/team"}, IntentDigest: "sha256:i"})
	expect(t, err == nil && ref.Repo == "reg.io/acme/team/pay" && pl.approved[0].Agent,
		"a publish is a draft below the registry: %v %v %+v", err, ref, pl.approved)
	_, err = w.Plan(r, block.Change{Kind: block.KindService, Registry: "evil.io/x"})
	rf, ok := refusal.As(err)
	expect(t, ok && rf.Code == refusal.NotAllowed && rf.Path == "registry", "another registry is refused: %v", err)
	_, err = w.Publish(r, block.Plan{Kind: block.KindService, Change: block.Change{Kind: block.KindService, Registry: "reg.io/acmeX"}, IntentDigest: "sha256:i"})
	expect(t, err != nil, "a sibling registry is refused")
	_, err = w.Plan(r, block.Change{Kind: block.KindService, Start: &block.Start{Workload: new(string)}})
	expect(t, err != nil && !errors.Is(err, context.Canceled), "a workload with no cluster fails: %v", err)
}
