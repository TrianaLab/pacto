package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// CIEnvironment is the environment pacto ci --publish --environment
// publishes into: a temporary one an environment offering produces or a
// persistent ladder rung. The run never raises an environment Operation:
// it checks the name is declared, publishes, then waits for the
// environment to be ready and names the promotion a person confirms.
type CIEnvironment struct {
	Name string
	// Hub reads the hub the registry's members join, nil or an error
	// when none can be read: the ladder then reads no rung and the
	// readiness reads unknown, which never passes.
	Hub func(ctx context.Context, registry string) (CIHub, error)
	// Wait bounds the wait for readiness (DefaultCIEnvironmentWait when
	// zero); Poll is how often it reads again.
	Wait, Poll time.Duration
	// Waiting, when set, gets each line a waiting run reports.
	Waiting func(line string)
}

// CIHub is what a CI run reads from the hub: the ladder's rungs and the
// promotion of a published version over the members.
type CIHub struct {
	Rungs []string
	Plan  func(ctx context.Context, req delivery.Request) (delivery.MemberPlan, error)
}

// DefaultCIEnvironmentWait bounds a CI run's wait for its environment.
const DefaultCIEnvironmentWait = 15 * time.Minute

// ciEnvironmentPoll is how often a CI run reads its environment again.
const ciEnvironmentPoll = 10 * time.Second

// CIHubOf is the CI view of the hub opts reaches: its ladder's rungs and
// MemberPlan over its members.
func (s *Service) CIHubOf(ctx context.Context, opts MemberPlanOptions) CIHub {
	view, _ := opts.Delivery.ladderView(ctx, cmp.Or(opts.Delivery.PolicyNamespace, delivery.PolicyNamespace)) //nolint:errcheck // an unread ladder is no ladder
	return CIHub{Rungs: view.Rungs(), Plan: func(ctx context.Context, req delivery.Request) (delivery.MemberPlan, error) {
		return s.MemberPlan(ctx, req, opts)
	}}
}

// ciEnvironment reads the hub of e and refuses an environment no one
// declares, before anything is built; nothing when the run names no
// environment or is refused.
func (s *Service) ciEnvironment(ctx context.Context, e *CIEnvironment, refused string, p *ci.Plan, bundles map[string]*contract.Bundle) (hub *CIHub, hubWhy string, err error) {
	if e == nil || refused != "" {
		return nil, "", nil
	}
	p.Environment = e.Name
	hubWhy = "no hub reader"
	if e.Hub != nil {
		h, err := e.Hub(ctx, p.Registry.Value)
		if err == nil {
			hub = &h
		}
		hubWhy = errText(err)
	}
	return hub, hubWhy, s.declaredEnvironment(ctx, e, hub, bundles, p.Registry.Value)
}

// ciEnvironmentNext is what to do about an environment no one declares.
const ciEnvironmentNext = "declare it with pacto edit add_environments (temporary) or in delivery.environments.offerings (ladder)"

// declaredEnvironment refuses EnvironmentNotDeclared unless e.Name is
// declared on an offering by a bundle this run publishes, by the newest
// accepted revision of a service in registry or by a rung of the hub's
// ladder. A name read nowhere is never created.
func (s *Service) declaredEnvironment(ctx context.Context, e *CIEnvironment, hub *CIHub, bundles map[string]*contract.Bundle, registry string) error {
	if runDeclares(bundles, e.Name) {
		return nil
	}
	if hub != nil && slices.Contains(hub.Rungs, e.Name) {
		return nil
	}
	why := "no bundle of this run, newest accepted revision in " + cmp.Or(registry, "no registry") + " or ladder rung declares environment " + e.Name
	if registry != "" {
		snap, err := s.environmentFleet(ctx, registry, "")
		switch {
		case err != nil:
			why += " (the registry could not be read: " + err.Error() + ")"
		case len(delivery.Declarations(acceptedRevisions(snap), nil, e.Name)) > 0:
			return nil
		case fleet.EnvironmentGap(snap) != "":
			why += " (the fleet was read in part: " + fleet.EnvironmentGap(snap) + ")"
		}
	}
	if hub == nil {
		why += " (no hub was read, so no ladder rung)"
	}
	return refusal.New(refusal.EnvironmentNotDeclared, "--environment", why).WithCLI(ciEnvironmentNext)
}

// runDeclares reports whether a bundle of the run declares environment
// name on an offering: the one declaration that lets a pull request
// pipeline publish.
func runDeclares(bundles map[string]*contract.Bundle, name string) bool {
	for _, b := range bundles {
		if b != nil && b.Contract != nil && declares(b.Contract, name) {
			return true
		}
	}
	return false
}

// declares reports whether c declares environment name on an offering.
func declares(c *contract.Contract, name string) bool {
	return slices.ContainsFunc(c.Environments, func(e contract.Environment) bool { return e.Name == name && e.Offering != nil })
}

// awaitEnvironment waits, for each row the run published or found
// published with a deploy artifact, until the promotion of its deploy
// digest into the environment holds on no member, then names the command
// a person confirms it with. A hub that cannot be read, or a hold that
// outlasts the wait, holds the run with its reason: unknown never passes.
func (s *Service) awaitEnvironment(ctx context.Context, e *CIEnvironment, hub *CIHub, hubWhy string, p *ci.Plan, deploys map[string]string) {
	deadline := time.Now().Add(cmp.Or(e.Wait, DefaultCIEnvironmentWait))
	for i := range p.Rows {
		r := &p.Rows[i]
		d := deploys[r.Dir]
		if d == "" {
			continue
		}
		if hub == nil {
			p.Held = "environment " + e.Name + " readiness is unknown: no hub was read (" + hubWhy + ")"
			return
		}
		req := delivery.Request{Service: r.Service, Environment: e.Name, To: d}
		plan, why, err := waitReady(ctx, e, hub, req, deadline)
		if err != nil || why != "" {
			p.Held = "environment " + e.Name + " is not ready for " + r.Service + ": " + cmp.Or(why, errText(err))
			return
		}
		r.AddNote(ci.Note{Says: "environment " + e.Name + " is ready", Means: "the promotion waits for a person, never for this run",
			Do: "a person confirms it with: " + cmp.Or(plan.Next, "pacto delivery propose --service "+r.Service+" --environment "+e.Name+" --to "+d)})
	}
}

// waitReady reads the promotion req until it holds on no member, or until
// deadline: then why is the newest hold.
func waitReady(ctx context.Context, e *CIEnvironment, hub *CIHub, req delivery.Request, deadline time.Time) (delivery.MemberPlan, string, error) {
	for {
		plan, err := hub.Plan(ctx, req)
		if err != nil {
			return plan, "", err
		}
		why := environmentHold(plan)
		if why == "" {
			return plan, "", nil
		}
		if !time.Now().Before(deadline) {
			return plan, why + " (waited " + cmp.Or(e.Wait, DefaultCIEnvironmentWait).String() + ")", nil
		}
		if e.Waiting != nil {
			e.Waiting("waiting for environment " + e.Name + ": " + why)
		}
		select {
		case <-ctx.Done():
			return plan, "", ctx.Err()
		case <-time.After(cmp.Or(e.Poll, ciEnvironmentPoll)):
		}
	}
}

// environmentHold is why plan does not yet deliver into its environment,
// "" when it can: every member read, one placed at least, none held.
func environmentHold(plan delivery.MemberPlan) string {
	for _, m := range plan.Members {
		if m.State == delivery.MemberHeld {
			return m.Name + " " + delivery.MemberHeld + " (" + m.Reason + ")"
		}
	}
	switch {
	case plan.Completeness != fleet.CompletenessComplete:
		notes := slices.Concat([]string{"the members were read in part"}, plan.Notes)
		return delivery.CodeReadinessUnknown + ": " + strings.Join(notes, "; ")
	case len(plan.Placement.Placed) == 0:
		return delivery.CodeReadinessUnknown + ": no member of environment " + plan.Environment + " has joined yet"
	}
	return ""
}

// errText is err's text, "" for nil.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
