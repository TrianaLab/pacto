package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// countedStages counts the Stage listings a read makes.
type countedStages struct {
	*fakeDelivery
	n atomic.Int32
}

func (c *countedStages) Stages(ctx context.Context, ns string) ([]delivery.StageObject, error) {
	c.n.Add(1)
	return c.fakeDelivery.Stages(ctx, ns)
}

// TestStepsReadOnceAnswer: a facts answer evaluates every service's steps from one listing of the Stages and changes
// (withStepsRead), and each service still reads the steps GET /api/delivery/steps?service= answers for it. A listing per
// service read the whole delivery store once per service with a problem, so the Fix order over everything (todo.fix,
// keepsFirst) kept a x1000 tab waiting a minute for its To do.
func TestStepsReadOnceAnswer(t *testing.T) {
	f := &countedStages{fakeDelivery: sampleCluster("acme:team-checkout")}
	s := NewServer(Options{UI: testUI(), MiraURL: "http://mira", DeliveryInstalled: func(context.Context) (bool, error) { return true, nil },
		Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	r := httptest.NewRequest(http.MethodGet, "/api/facts", nil)
	ctx := context.WithValue(r.Context(), requestKey{}, r)
	services := []string{"payments", "ledger", "orphan", "payments"}
	alone := map[string][]facts.Step{}
	for _, svc := range services {
		steps, err := s.factSteps(ctx)(svc)
		if err != nil {
			t.Fatal(err)
		}
		alone[svc] = steps
	}
	f.n.Store(0)
	read := s.factSteps(withStepsRead(ctx))
	for _, svc := range services {
		steps, err := read(svc)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.EqualFunc(steps, alone[svc], func(a, b facts.Step) bool {
			return a.Environment == b.Environment && a.State == b.State && len(a.Gates) == len(b.Gates)
		}) {
			t.Errorf("%s: the shared read evaluates %+v, the service's own read %+v", svc, steps, alone[svc])
		}
	}
	if n := f.n.Load(); n != 1 {
		t.Errorf("one answer listed the Stages %d times for %d services, not once", n, len(services))
	}
	if len(alone["payments"]) == 0 {
		t.Error("the sample cluster evaluates no step of payments: the test holds nothing")
	}
}

// TestFactsBlockedReadOnce: the Fix order (todo.fix, keepsFirst) reads the steps a release waits on as GET
// /api/delivery/steps?blocked=true answers them, once per facts answer, and never one service's steps: evaluating every
// service with a problem on each of a page's facts answers allocated the x1000 Audit route past its budget.
func TestFactsBlockedReadOnce(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	s := NewServer(Options{UI: testUI(), MiraURL: "http://mira", DeliveryInstalled: func(context.Context) (bool, error) { return true, nil },
		Delivery: func(*http.Request) (DeliveryAPI, error) { return f, nil }})
	r := httptest.NewRequest(http.MethodGet, "/api/facts", nil)
	ctx := context.WithValue(r.Context(), requestKey{}, r)
	served, err := s.deliverySteps(ctx, &stepsInput{Blocked: true})
	if err != nil {
		t.Fatal(err)
	}
	g := factStepsRead
	defer func() { factStepsRead = g }()
	var reads []stepsInput
	factStepsRead = func(s *Server, ctx context.Context, in *stepsInput) (*stepsOutput, error) {
		reads = append(reads, *in)
		return g(s, ctx, in)
	}
	l := &facts.Live{}
	s.liveDelivery(ctx, nil, l)
	for range 2 {
		got, err := l.Blocked()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(served.Body.Steps) {
			t.Errorf("the facts read %d blocked steps, GET /api/delivery/steps?blocked=true %d", len(got), len(served.Body.Steps))
		}
	}
	if len(reads) != 1 || !reads[0].Blocked || reads[0].Service != "" {
		t.Errorf("one answer read the steps %+v, not the blocked read once", reads)
	}
}
