package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// LadderConfirmer is a DeliveryAPI that records a person's confirmation of
// the installation ladder proposal with digest, signed as them, and answers
// the ladder record it wrote. A host with no such signing (no person's
// signing login) does not implement it: the person runs
// pacto delivery ladder confirm instead.
type LadderConfirmer interface {
	ConfirmLadder(ctx context.Context, digest string) (record string, err error)
}

type ladderConfirmInput struct {
	Body struct {
		ProposalDigest string `json:"proposalDigest" pattern:"^sha256:[0-9a-f]{64}$" doc:"The digest of the proposal the person read; a proposal that changed since is refused"`
	}
}

type ladderConfirmOutput struct {
	Body struct {
		Record string `json:"record" doc:"The signed ladder record the confirmation was written as"`
	}
}

func (s *Server) registerLadderConfirm(api huma.API, reg func(huma.Operation) huma.Operation) {
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-ladder-confirm", Method: http.MethodPost, Path: "/api/delivery/ladder/confirmation",
		DefaultStatus: http.StatusCreated, Summary: "Confirm the installation ladder proposal",
		Description: "Records the signed-in person's confirmation of exactly the proposal they read, signed as them. Never served in local mode or to agents; " +
			"a host without a person's signing refuses with PersonSigningUnavailable and the command that signs it."}), s.deliveryLadderConfirm)
}

// deliveryLadderConfirm signs a person's confirmation of the open proposal:
// the same session rule as a decision, never an agent, only a person the
// apiserver allows to approve environmentladders, and only the proposal they
// read.
func (s *Server) deliveryLadderConfirm(ctx context.Context, in *ladderConfirmInput) (*ladderConfirmOutput, error) {
	cmd := "pacto delivery ladder confirm --proposal " + in.Body.ProposalDigest
	if err := s.decisionSession(ctx, cmd); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	if !caller.Policy.IsHuman(caller.Identity) {
		return nil, Refuse(http.StatusForbidden, refusal.AgentsMayNotApprove, "agents cannot confirm the installation ladder: the apiserver says "+caller.User+" is an agent")
	}
	l := s.ladderFor(ctx, api, caller, &Listing{})
	switch {
	case l == nil || l.ProposalDigest != in.Body.ProposalDigest:
		return nil, Refuse(http.StatusConflict, refusal.PlanStale, "the proposal changed since you read it: read it again")
	case l.Unread != "":
		return nil, Refuse(http.StatusConflict, refusal.PlanStale, "nothing can be confirmed until the ladder records are read: "+l.Unread)
	case !l.CanConfirm:
		return nil, Refuse(http.StatusForbidden, refusal.NotPermitted, "you may not confirm the installation ladder: it takes a person the apiserver allows to approve environmentladders, on the team that owns the ladder")
	}
	c, ok := deliveryAs[LadderConfirmer](api)
	if !ok {
		return nil, Refuse(http.StatusNotImplemented, refusal.PersonSigningUnavailable, "this dashboard signs no ladder confirmation as you: run "+cmd)
	}
	rec, err := c.ConfirmLadder(ctx, in.Body.ProposalDigest)
	if err != nil {
		return nil, err
	}
	out := &ladderConfirmOutput{}
	out.Body.Record = rec
	return out, nil
}

// Day2FactsReader is a DeliveryAPI that reads how far a scale-override can
// go on a Stage: its workload's replicas and its namespace's pod quota.
type Day2FactsReader interface {
	Day2Facts(ctx context.Context, namespace, stage string) (delivery.Day2Facts, error)
}

type day2FactsInput struct {
	Namespace string `query:"namespace" required:"true"`
	Stage     string `query:"stage" doc:"The Stage; empty reads the namespace alone (its quota, backups and point-in-time window)"`
}

type day2FactsOutput struct {
	Body struct {
		delivery.Day2Facts
		Max int32 `json:"max" doc:"The most replicas a scale-override sets here: the operation's bound, lowered to what the pod quota leaves room for"`
	}
}

func (s *Server) registerDay2Facts(api huma.API, reg func(huma.Operation) huma.Operation) {
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-day2-facts", Method: http.MethodGet, Path: "/api/delivery/day2-facts",
		Summary: "How far a scale-override can go on a Stage",
		Description: "The replicas the Stage's workload runs and the room its namespace's tightest ResourceQuota leaves for pods, read as the caller; " +
			"max is the scale-override's bound lowered to that room. Unread values are absent, with why."}), s.deliveryDay2Facts)
}

func (s *Server) deliveryDay2Facts(ctx context.Context, in *day2FactsInput) (*day2FactsOutput, error) {
	if err := s.inScope(in.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	out := &day2FactsOutput{}
	out.Body.Namespace, out.Body.Max = in.Namespace, delivery.MaxReplicas
	r, ok := deliveryAs[Day2FactsReader](api)
	if !ok {
		out.Body.Why = "this dashboard reads no workload or ResourceQuota"
		return out, nil
	}
	if out.Body.Day2Facts, err = r.Day2Facts(ctx, in.Namespace, in.Stage); err != nil {
		return nil, err
	}
	// the one bound the plan refuses a scale-override past (delivery.ReplicaBound)
	if q := out.Body.Day2Facts; q.Pods != nil && q.PodsUsed != nil {
		nq := delivery.NamespaceQuota{Pods: int(*q.Pods), Used: int(*q.PodsUsed)}
		if q.Replicas != nil {
			running := int(*q.Replicas)
			nq.Running = &running
		}
		// MaxReplicas never exceeds the bound; the check says so where the value narrows to the wire's int32
		if m := nq.MaxReplicas(); m >= 0 && m <= delivery.MaxReplicas {
			out.Body.Max = int32(m)
		}
	}
	return out, nil
}
