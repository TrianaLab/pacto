package dashboard

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// attachReached attaches to h when each change of service svc reached its
// Stages, read as the caller (deliveryFor): what the caller may not list
// decides hidden or partial, never the number of changes. Nothing it reads
// is cached.
// ponytail: every Stage of the service is read at once; page them as the
// history route does if a service ever has hundreds of Stages.
func (s *Server) attachReached(ctx context.Context, q *fleet.Query, svc fleet.ServiceKey, h *fleet.ChangeHistoryPreview) {
	if s.opts.Delivery == nil {
		q.AttachReached(h, nil, fleet.TimesNotRead, "this host has no cluster to read delivery from", nil)
		return
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		q.AttachReached(h, nil, fleet.TimesNotRead, refusal.Cause(ctx, err), nil)
		return
	}
	stages, _, l, err := s.lists(ctx, api, false)
	switch {
	case forbidden(err):
		q.AttachReached(h, nil, fleet.TimesHidden, refusal.Cause(ctx, err), nil)
		return
	case err != nil:
		q.AttachReached(h, nil, fleet.TimesNotRead, "delivery could not be read: "+refusal.Cause(ctx, err), nil)
		return
	case !l.everywhere && len(l.listed) == 0:
		// Refused everywhere it asked, or allowed in no namespace at all: an
		// empty list here is a refusal, never "no record".
		q.AttachReached(h, nil, fleet.TimesHidden, "you may not list Stages in any namespace", nil)
		return
	}
	domain, name := fleet.ParseServiceKey(svc)
	stages = slices.DeleteFunc(stages, func(st delivery.StageObject) bool { return !delivery.OfService(st, name, domain) })
	hs, on, unreadable := readHistories(ctx, api, stages)
	unreadable = append(slices.Clone(l.Unreadable), unreadable...)
	read := describedAll(ctx, api, nil, on...)
	// A partial listing always names what it did not read (l.Unreadable).
	byContract, doubts := delivery.Arrivals(hs, delivery.ContractOf(read))
	times, reason, unreadable := fleet.ReachedTimes(unreadable, doubts)
	q.AttachReached(h, byContract, times, reason, unreadable)
}

// stageErrorBudgets reads, as the caller (deliveryFor), the error budget the
// promoter last read on each Stage of service svc: what the caller may not
// list makes it hidden or partial, never an empty answer.
func (s *Server) stageErrorBudgets(ctx context.Context, svc fleet.ServiceKey) fleet.ServiceErrorBudgets {
	out := fleet.ServiceErrorBudgets{Items: []fleet.StageErrorBudget{}}
	if s.opts.Delivery == nil {
		out.Read, out.Reason = fleet.BudgetsNotRead, "this host has no cluster to read delivery from"
		return out
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		out.Read, out.Reason = fleet.BudgetsNotRead, refusal.Cause(ctx, err)
		return out
	}
	stages, _, l, err := s.lists(ctx, api, false)
	switch {
	case forbidden(err):
		out.Read, out.Reason = fleet.BudgetsHidden, refusal.Cause(ctx, err)
		return out
	case err != nil:
		out.Read, out.Reason = fleet.BudgetsNotRead, "delivery could not be read: "+refusal.Cause(ctx, err)
		return out
	case !l.everywhere && len(l.listed) == 0:
		out.Read, out.Reason = fleet.BudgetsHidden, "you may not list Stages in any namespace"
		return out
	}
	domain, name := fleet.ParseServiceKey(svc)
	out.Read, out.Items, out.Unreadable = fleet.BudgetsRead, delivery.StageBudgets(stages, name, domain), l.Unreadable
	if len(l.Unreadable) > 0 {
		out.Read, out.Reason = fleet.BudgetsPartial, "some namespaces could not be read"
	}
	return out
}

// readHistories reads each of stages' histories and the digests each names
// on its Stage; a Stage whose history cannot be read is named in unreadable.
func readHistories(ctx context.Context, api DeliveryAPI, stages []delivery.StageObject) (out []delivery.StageHistory, on []digestsOn, unreadable []string) {
	hs, errs := historiesOf(ctx, api, stages, true)
	for i, h := range hs {
		if errs[i] != nil {
			unreadable = append(unreadable, stages[i].Metadata.Namespace+"/"+stages[i].Metadata.Name+": "+refusal.Cause(ctx, errs[i]))
			continue
		}
		out = append(out, delivery.StageHistory{Namespace: stages[i].Metadata.Namespace, History: *h})
		on = append(on, digestsOn{stage: &stages[i], digests: delivery.HistoryDigests(*h)})
	}
	return out, on, unreadable
}
