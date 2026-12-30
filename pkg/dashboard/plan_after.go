package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// PlanAfter is what follows a planned change once it is sent: the one next
// step a Review shows when no check of the change names one. It is decided
// here, by the same permission rule the publish runs (facts.MayOf over the
// owner draftOwner reads, and the writer's own check), so no page decides
// whether its change publishes or waits as a draft.
type PlanAfter struct {
	Code    string `json:"code" enum:"review,deliver,none" doc:"review: the change waits as a draft until someone accepts it; deliver: a service's new version is delivered next; none: once published, the change is done"`
	Text    string `json:"text" doc:"The step in words"`
	Team    string `json:"team,omitempty" doc:"review: the team whose Review the draft waits in; absent when a person who may sign accepts it"`
	Service string `json:"service,omitempty" doc:"deliver: the service whose new version is delivered next"`
	Version string `json:"version,omitempty" doc:"deliver: that version"`
}

// The words of each next step.
const (
	afterSignerText  = "A person who may sign accepts the draft: nothing changes until they do."
	afterNoneText    = "Pacto names no step after this one: once published, the change is done."
	afterDeliverText = "Publishing does not deliver it: each environment's Stage then takes it as its autonomy allows, on its own or once a person approves it."
)

// planAfter is the next step of a change of kind named name at version,
// sent to team draftTo as a draft ("" when the caller publishes it), or kept
// as a draft a person who may sign accepts (signerAccepts).
func planAfter(draftTo string, signerAccepts bool, kind block.Kind, name, version string) *PlanAfter {
	switch {
	case draftTo != "":
		return &PlanAfter{Code: "review", Team: draftTo, Text: "Team " + draftTo + " reviews it in their Review: nothing changes until they publish it."}
	case signerAccepts:
		return &PlanAfter{Code: "review", Text: afterSignerText}
	case kind == block.KindService && version != "":
		return &PlanAfter{Code: "deliver", Service: name, Version: version, Text: "Deliver " + name + " " + version + ". " + afterDeliverText}
	}
	return &PlanAfter{Code: "none", Text: afterNoneText}
}

// draftTo is the team the caller's change goes to as a draft they review,
// "" when the caller may do verb on what owner owns: the one decision
// (facts.MayOf) every person.may answer serves, else, when the writer's own
// check refused the publish (writerRefused), the owner itself.
func (s *Server) draftTo(ctx context.Context, owner, verb string, writerRefused bool) string {
	if owner == "" {
		return ""
	}
	if caller := s.factCaller(ctx); caller != nil {
		if may := facts.MayOf(*caller, owner, verb); !may.Allowed && may.Ask == "draft" {
			return may.Who
		}
	}
	if writerRefused {
		return owner
	}
	return ""
}

// blockPlanAfter is the next step of block change c, its writer's check
// answered refused: a published service's owner read from the fleet first.
func (s *Server) blockPlanAfter(ctx context.Context, c block.Change, refused error) *PlanAfter {
	kind, _ := objectOf(c) // a golden path started is the service it makes
	owner := draftOwnerOf(c, s.serviceOwners(ctx))
	return planAfter(s.draftTo(ctx, owner, "publish", refused != nil), false, kind, c.Name, c.Version)
}

// askPlanAfter is the next step of change c kept as the caller's draft (an
// ask): it waits in the Review of the team that owns it, else of a person
// who may sign it.
func (s *Server) askPlanAfter(ctx context.Context, c block.Change) *PlanAfter {
	kind, _ := objectOf(c)
	owner := draftOwnerOf(c, s.serviceOwners(ctx))
	return planAfter(owner, owner == "", kind, c.Name, c.Version)
}

// withDeclareAfter is plan with the next step of its declaration (After):
// the owner of what it declares (an external system's chosen team, team
// platform for an offering or a golden path, none for a service) decides
// by the same rule a publish does whether it goes to that team as a draft;
// otherwise a host that cannot sign for the person, or a declaration that
// replaces a draft, keeps it as a draft a person who may sign accepts.
func (s *Server) withDeclareAfter(plan func(*http.Request, DeclareWorkload, DeclareInput) (*DeclareAnswer, error)) func(*http.Request, DeclareWorkload, DeclareInput) (*DeclareAnswer, error) {
	return func(r *http.Request, w DeclareWorkload, in DeclareInput) (*DeclareAnswer, error) {
		a, err := plan(r, w, in)
		if err != nil || a.Plan == nil {
			return a, err
		}
		kind, owner := block.KindService, ""
		switch {
		case w.Template != nil:
			kind = block.KindGoldenPath
		case w.Offering != "" || in.OfferingAcceptance != nil:
			kind = block.KindOffering
		case strings.HasPrefix(in.ServiceKey, "external:"):
			owner = in.Owner
		}
		if kind != block.KindService {
			owner = draftOwner(block.Change{}, kind)
		}
		to := s.draftTo(r.Context(), owner, "declare", false)
		version := a.Plan.Version
		if a.Plan.Unchanged != "" || strings.HasPrefix(in.ServiceKey, "external:") {
			version = "" // nothing new to deliver: an unchanged declaration, or an external system its vendor runs
		}
		a.After = planAfter(to, to == "" && (a.Signing.Mode != declareSignsMode || in.Supersedes != nil), kind, a.Plan.Service, version)
		return a, nil
	}
}

// declareSignsMode is the signing mode in which the person signs here.
const declareSignsMode = "fresh-login"
