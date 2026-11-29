package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func TestOfferingHiddenByRepositoryKey(t *testing.T) {
	// The contributed xbucket shares the name; only the target repository's
	// own service decides what the caller may read there.
	key := fleet.NewServiceKeyDomain("ghcr.io/acme/team-b", "xbucket")
	hiding := fleet.NewQuery(&fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		"c/xbucket": {Key: "c/xbucket", Offering: "xbucket", Contribution: &fleet.ServiceContribution{Producer: "idp-c1"}}}})
	showing := fleet.NewQuery(&fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{key: {Key: key, Name: "xbucket"}}})
	held := &app.DeclarePlan{Baseline: &app.DeclareBaseline{}}
	mismatch := &app.DeclareError{Code: refusal.OfferingMismatch, Message: "ghcr.io/acme/team-b/xbucket already holds xbucket 3.4.1"}
	for name, c := range map[string]struct {
		q    *fleet.Query
		p    *app.DeclarePlan
		err  error
		want bool
	}{
		"hidden baseline":   {hiding, held, nil, true},
		"hidden mismatch":   {hiding, nil, mismatch, true},
		"no view":           {nil, held, nil, true},
		"shown baseline":    {showing, held, nil, false},
		"empty repository":  {hiding, &app.DeclarePlan{}, nil, false},
		"unrelated refusal": {hiding, nil, &app.DeclareError{Code: "VersionRequired"}, false},
	} {
		if got := offeringHidden(c.q, "ghcr.io/acme/team-b/", "xbucket", c.p, c.err); got != c.want {
			t.Errorf("%s: hidden = %v", name, got)
		}
	}
	// The dashboard refuses a hidden offering repository with one refusal
	// that names nothing it holds.
	req := app.DeclareRequest{Service: fleet.OfferingSubjectPrefix + "xbucket", Registry: "ghcr.io/acme/team-b"}
	if r := claimRedacted(dashboard.DeclareWorkload{View: hiding}, req, held, nil); r == nil || r.Code != refusal.NotAllowed || r.Message != offeringHiddenMessage {
		t.Errorf("hidden: %+v", r)
	}
	if r := claimRedacted(dashboard.DeclareWorkload{View: showing}, req, held, nil); r != nil {
		t.Errorf("shown: %+v", r)
	}
}

// TestTemplateNameTakenHiddenRefusal: a golden path's taken repository is a
// baseline refusal, so a caller who may not see the holder gets no tag.
func TestTemplateNameTakenHiddenRefusal(t *testing.T) {
	err := hiddenRefusal("springboot-service", &app.DeclareError{Code: refusal.TemplateNameTaken, Message: "r already holds springboot-service 1.0.0"})
	var de *app.DeclareError
	expect(t, errors.As(err, &de) && de.Code == refusal.TemplateNameTaken && !strings.Contains(de.Message, "1.0.0"), "%v", err)
	expect(t, hiddenRefusal("x", nil) == nil, "no refusal became one")
}

// TestClaimHiddenByDrafts: a draft of another external system the view does
// not list hides the repository; a draft of anything else is what the
// repository holds, hidden unless the view shows the claiming service.
func TestClaimHiddenByDrafts(t *testing.T) {
	empty := fleet.NewQuery(&fleet.FleetSnapshot{})
	other := &app.DeclarePlan{Drafts: []app.DraftView{{From: app.Declared{InferredFrom: contract.ExternalInferredFrom("twilio")}}}}
	expect(t, claimHidden(empty, "stripe", "stripe", other, nil), "another external system's draft is hidden")
	expect(t, !claimHidden(empty, "twilio", "twilio", other, nil), "the caller's own external system's draft is readable")
	workload := &app.DeclarePlan{Drafts: []app.DraftView{{From: app.Declared{InferredFrom: "k8s:shop/Deployment/web"}}}}
	expect(t, claimHidden(nil, "stripe", "stripe", workload, nil), "a workload draft under a hidden name is hidden")
	expect(t, !claimHidden(empty, "stripe", "stripe", nil, nil), "an empty repository hides nothing")
	expect(t, !lists(nil, "stripe") && !lists(empty, "stripe"), "a view lists no external system it does not hold")
}

// TestRemoteBlockPlanDraftsOnlyNewContracts: over HTTP a block plan passes
// only for a new contract from a name and an owner; every start that reads a
// cluster, a folder or a registry answers ExecuteNeedsStdio.
func TestRemoteBlockPlanDraftsOnlyNewContracts(t *testing.T) {
	w := "web"
	scratch := &block.Start{Scratch: &block.Scratch{}}
	_, err := remoteBlockPlan(t.Context(), block.Change{Kind: block.KindService, Name: "payments", Start: scratch}, block.Approval{})
	expect(t, err == nil, "a new contract: %v", err)
	for name, c := range map[string]block.Change{
		"workload": {Kind: block.KindService, Start: &block.Start{Workload: &w}},
		"folder":   {Kind: block.KindService, Start: &block.Start{Scratch: &block.Scratch{Dir: "/srv"}}},
		"offering": {Kind: block.KindOffering, Start: scratch},
		"edit":     {Kind: block.KindService, Start: scratch, Edit: &block.Edit{}},
		"none":     {Kind: block.KindService},
	} {
		_, err := remoteBlockPlan(t.Context(), c, block.Approval{})
		r, ok := refusal.As(err)
		expect(t, ok && r.Code == refusal.ExecuteNeedsStdio && r.Path == "start", "%s: %v", name, err)
	}
}

// TestMCPAuthoringReadsTheExternalCatalog: over stdio --external-catalog is
// the catalog a new contract's external systems are classified with.
func TestMCPAuthoringReadsTheExternalCatalog(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	expect(t, cmd.Flags().Set("external-catalog", "oci://r/c@sha256:"+strings.Repeat("a", 64)) == nil, "flag")
	a := mcpAuthoring(cmd, svc)
	expect(t, !a.Remote && svc.ExternalCatalogRef == "oci://r/c@sha256:"+strings.Repeat("a", 64), "%+v %q", a, svc.ExternalCatalogRef)
}
