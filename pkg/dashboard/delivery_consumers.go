package dashboard

import (
	"context"
	"slices"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// changeConsumers is who a change into a service reaches (RC10): the consumers
// its plan's impact floor names joined with the services the fleet sees
// calling it (the served service.callers fact), sorted, each once. It is the
// ONE set the step evaluation, the inbox and the changes in flight serve, so
// no surface joins declared and observed consumers itself. nil means Pacto
// could not read who calls the service (no fleet, or an unknown service): an
// unread set is never said as none. Memoized per service over one request.
func (s *Server) changeConsumers(ctx context.Context) func(service string, floor []string) []string {
	q, _ := s.fleetQueryIf(ctx)
	var mu sync.Mutex
	seen := map[string][]string{}
	callers := func(service string) ([]string, bool) {
		mu.Lock()
		defer mu.Unlock()
		if c, ok := seen[service]; ok {
			return c, c != nil
		}
		var c []string
		if q != nil && service != "" {
			if f, err := facts.Compute(facts.Input{Q: q}, "service.callers", facts.Scope{Object: service}); err == nil && f.Known {
				c = append([]string{}, f.Rows...)
			}
		}
		seen[service] = c
		return c, c != nil
	}
	return func(service string, floor []string) []string {
		c, known := callers(service)
		if !known {
			return nil
		}
		all := append(append([]string{}, c...), floor...)
		slices.Sort(all)
		return slices.Compact(all)
	}
}

// itemConsumers sets every item's consumers to the one set (changeConsumers) of
// the service its Stage delivers, over its plan's floor; nil (unread) for an
// item whose Stage the caller cannot see.
func (s *Server) itemConsumers(ctx context.Context, byStage map[string]*delivery.StageObject, lists ...[]InboxItem) {
	consumers := s.changeConsumers(ctx)
	for _, items := range lists {
		for i := range items {
			floor := items[i].Consumers
			items[i].Consumers = nil
			if st := byStage[items[i].key()]; st != nil {
				items[i].Consumers = consumers(st.Spec.Service.Name, floor)
			}
		}
	}
}
