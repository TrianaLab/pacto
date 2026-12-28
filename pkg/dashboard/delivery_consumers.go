package dashboard

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// changeConsumers is who a change into a service reaches (RC10): the consumers
// its plan's impact floor names joined with the services the fleet sees
// calling it (facts.Callers, the set service.callers serves), by name, sorted, each once. It is the
// ONE set the step evaluation, the inbox and the changes in flight serve, so
// no surface joins declared and observed consumers itself. nil means Pacto
// could not read who calls the service (no fleet, or an unknown service): an
// unread set is never said as none. Memoized per service over one snapshot (fleet.Query.Memo).
func (s *Server) changeConsumers(ctx context.Context) func(service string, floor []string) []string {
	q, _ := s.fleetQueryIf(ctx)
	callers := func(service string) ([]string, bool) {
		if q == nil || service == "" {
			return nil, false
		}
		// facts.Callers reads the snapshot only, so the query's memo is its whole key: every request on one snapshot
		// reads it once, never once per blocked step a facts answer evaluates
		c, _ := q.Memo("dashboard.changeConsumers\x00"+service, func() any {
			cs, err := facts.Callers(q, service)
			if err != nil {
				return []string(nil)
			}
			c := []string{}
			for _, x := range cs {
				c = append(c, x.Name)
			}
			return c
		}).([]string)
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
