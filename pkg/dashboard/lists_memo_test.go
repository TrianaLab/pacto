package dashboard

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// listsCounter counts the Stages lists asked of it.
type listsCounter struct {
	*fakeDelivery
	asked int
}

func (c *listsCounter) Stages(ctx context.Context, ns string) ([]delivery.StageObject, error) {
	c.asked++
	return c.fakeDelivery.Stages(ctx, ns)
}

// TestListsAreReadOncePerFactsRequest: under withListsMemo every reader of one facts request shares one listing of the
// delivery lists (a To do over 1000 services once listed every Stage per service), with and without Operations apart; a
// reader that appends gets its own array; a context with no memo lists every time, as each route does.
func TestListsAreReadOncePerFactsRequest(t *testing.T) {
	st := delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: "ns", Name: "a"}}
	api := &listsCounter{fakeDelivery: &fakeDelivery{stages: []delivery.StageObject{st, st}}}
	s := NewServer(Options{})
	ctx := withListsMemo(context.Background())
	if withListsMemo(ctx) != ctx {
		t.Error("a memoized context is memoized once")
	}
	for range 3 {
		got, _, _, _, err := s.listsAll(ctx, api, true)
		if err != nil || len(got) != 2 {
			t.Fatalf("listsAll = %v %v", got, err)
		}
		if got = append(got, st); len(got) != 3 {
			t.Fatal("append")
		}
	}
	if _, _, _, _, err := s.listsAll(ctx, api, false); err != nil {
		t.Fatal(err)
	}
	if api.asked != 2 {
		t.Errorf("one request listed the Stages %d times, want once with and once without Operations", api.asked)
	}
	if got, _, _, _, _ := s.listsAll(ctx, api, true); len(got) != 2 {
		t.Errorf("an append leaked into the shared listing: %d Stages", len(got))
	}
	_, _, _, _, _ = s.listsAll(context.Background(), api, true)
	if api.asked != 3 {
		t.Errorf("a context with no memo lists every time: %d", api.asked)
	}
}
