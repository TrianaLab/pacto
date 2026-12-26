package facts_test

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
)

// Delivery Now's two headings count the changes their lists show (R11-01): Moving now the changes applying or
// verifying (one held for a person is the To do's), Waiting the changes the Waiting reader lists, each in scope.
func TestDeliveryNowCountsChanges(t *testing.T) {
	q := genQuery(t, 40)
	moving := []facts.Decision{{Namespace: "prod", Name: "a", Service: "pay", Environment: "prod", State: "moving"},
		{Namespace: "prod", Name: "b", Service: "pay", Environment: "prod", State: "verifying"},
		{Namespace: "prod", Name: "c", Service: "pay", Environment: "prod", State: "waiting"},
		{Namespace: "dev", Name: "d", Service: "pay", Environment: "dev", State: "moving"}}
	waiting := []facts.Stopped{{Key: "prod/e", Service: "pay", Environment: "prod"}, {Key: "frozen:dev/pay", Service: "pay", Environment: "dev"}}
	in := facts.Input{Q: q, Live: &facts.Live{Moving: func() ([]facts.Decision, error) { return moving, nil }, Waiting: func() ([]facts.Stopped, error) { return waiting, nil }}}
	for _, c := range []struct {
		key  string
		s    facts.Scope
		want []string
	}{
		{"delivery.moving", facts.Scope{}, []string{"prod/a", "prod/b", "dev/d"}},
		{"delivery.moving", facts.Scope{Env: "prod"}, []string{"prod/a", "prod/b"}},
		{"delivery.waiting", facts.Scope{}, []string{"prod/e", "frozen:dev/pay"}},
		{"delivery.waiting", facts.Scope{Env: "dev"}, []string{"frozen:dev/pay"}},
	} {
		f, err := facts.Compute(in, c.key, c.s)
		if err != nil || !f.Known || f.Unit != "change" || f.Total != len(c.want) {
			t.Fatalf("%s %+v: %+v %v", c.key, c.s, f, err)
		}
		for i, r := range f.Rows {
			if k, _, _ := strings.Cut(r, " "); k != c.want[i] {
				t.Errorf("%s %+v row %d: %q, want key %q", c.key, c.s, i, r, c.want[i])
			}
		}
	}
	if f, _ := facts.Compute(facts.Input{Q: q, Live: &facts.Live{}}, "delivery.waiting", facts.Scope{}); f.Known {
		t.Errorf("an unread Waiting reader is unknown, never 0: %+v", f)
	}
}
