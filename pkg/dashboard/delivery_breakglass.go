package dashboard

import (
	"context"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// BreakGlassGrant is one open break-glass elevation: waiting for a person, or
// approved and inside its window.
type BreakGlassGrant struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name" doc:"The Operation's name"`
	Stage     string `json:"stage"`
	Asker     string `json:"asker" doc:"Who asked for it"`
	Role      string `json:"role" doc:"The fixed role it elevates to"`
	In        string `json:"in" doc:"The namespace it elevates in"`
	Minutes   int32  `json:"minutes"`
	Reason    string `json:"reason,omitempty"`
	State     string `json:"state" enum:"waiting,active" doc:"waiting: held for a person; active: approved and inside its window"`
	Until     string `json:"until,omitempty" doc:"With active: when the elevation revokes itself (RFC 3339)"`
}

type breakGlassOutput struct {
	Body struct {
		Listing
		Grants []BreakGlassGrant `json:"grants" doc:"The open break-glass grants on Stages the caller can read, newest first"`
	}
}

// deliveryBreakGlass lists the open break-glass grants: Settings' Open grants.
func (s *Server) deliveryBreakGlass(ctx context.Context, _ *struct{}) (*breakGlassOutput, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	_, ops, l, _, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, err
	}
	out := &breakGlassOutput{}
	out.Body.Listing, out.Body.Grants = l, openGrants(ops, s.now())
	return out, nil
}

// openGrants are the break-glass operations of ops held for a person or
// concluded with success and still inside their window at now, newest first.
func openGrants(ops []delivery.OperationObject, now time.Time) []BreakGlassGrant {
	out := []BreakGlassGrant{}
	for i := len(ops) - 1; i >= 0; i-- {
		o := ops[i]
		if o.Spec.Type != delivery.TypeBreakGlass {
			continue
		}
		g := BreakGlassGrant{Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Stage: o.Spec.Stage, Asker: o.Spec.Actor.User,
			Role: o.Spec.Params.Role, In: o.Spec.Params.Namespace, Minutes: o.Spec.Params.Minutes, Reason: o.Spec.Reason}
		switch {
		case o.Status.Phase == delivery.PhaseHeld || o.Status.Phase == delivery.PhasePending:
			g.State = "waiting"
		case o.Status.Phase == delivery.PhaseConcluded && o.Status.Outcome == delivery.Succeeded:
			from, err := time.Parse(time.RFC3339, movedAt(o))
			until := from.Add(time.Duration(o.Spec.Params.Minutes) * time.Minute)
			if err != nil || !until.After(now) {
				continue
			}
			g.State, g.Until = "active", until.UTC().Format(time.RFC3339)
		default:
			continue
		}
		out = append(out, g)
	}
	return out
}
