package cli

import (
	"errors"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// repoOf is the repository of an oci:// reference, without tag or digest.
func repoOf(ref string) string {
	ref, _, _ = strings.Cut(contract.TrimOCIScheme(ref), "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	return ref
}

// claimHiddenMessage is the one refusal of a claim whose repository holds
// what the caller may not read: the name alone may collide with a hidden
// service, so it names none of it.
const claimHiddenMessage = "the repository for this name holds a service you may not read: claim with the CLI and --name"

// claimHidden reports whether the repository the claim of id under name
// writes to holds what view q (nil: one that shows nothing) hides: a
// published version, or a draft not of an external system, of a service q
// does not show, or a draft of another external system q does not list.
// Drafts of an external system the caller sees are theirs to read.
func claimHidden(q *fleet.Query, id, name string, p *app.DeclarePlan, err error) bool {
	if p == nil {
		p = &app.DeclarePlan{}
	}
	var de *app.DeclareError
	mismatch := errors.As(err, &de) && de.Code == refusal.ExternalMismatch
	held := p.Baseline != nil || len(p.Skipped) > 0 || p.DraftsTotal > len(p.Drafts) || mismatch || baselineRefusal(err)
	return slices.ContainsFunc(p.Drafts, func(d app.DraftView) bool {
		other, ok := contract.InferredFromExternal(d.From.InferredFrom)
		if ok {
			return other != id && !lists(q, other)
		}
		held = true
		return false
	}) || held && !showsService(q, name)
}

// offeringHiddenMessage is the one refusal of an offering acceptance whose
// repository holds what the caller may not read.
const offeringHiddenMessage = "the repository for this offering holds a service you may not read: accept it into another registry path, or with the CLI"

// offeringHidden reports whether the repository an acceptance of offer into
// registry writes to holds what view q (nil: one that shows nothing) does
// not show at that repository: a published version, a draft, or a refusal
// that names what it holds. The contributed service may share the name, so
// the repository's own service key decides, never the bare name.
func offeringHidden(q *fleet.Query, registry, offer string, p *app.DeclarePlan, err error) bool {
	if p == nil {
		p = &app.DeclarePlan{}
	}
	var de *app.DeclareError
	mismatch := errors.As(err, &de) && de.Code == refusal.OfferingMismatch
	held := p.Baseline != nil || len(p.Skipped) > 0 || p.DraftsTotal > 0 || mismatch || baselineRefusal(err)
	return held && !showsService(q, string(fleet.NewServiceKeyDomain(strings.TrimSuffix(registry, "/"), offer)))
}

// lists reports whether view q lists the external system id.
func lists(q *fleet.Query, id string) bool {
	if q == nil {
		return false
	}
	_, err := q.GetExternal(id)
	return err == nil
}

// showsService reports whether view q shows service.
func showsService(q *fleet.Query, service string) bool {
	if q == nil {
		return false
	}
	_, err := q.GetService(service)
	return err == nil
}

// claimerName is the name of the service view q shows claiming the external
// system id; "" when it is unclaimed or q hides its claimer.
func claimerName(q *fleet.Query, id string) string {
	if q == nil {
		return ""
	}
	ev, err := q.GetExternal(id)
	if err != nil || ev.External.Claim == nil {
		return ""
	}
	if s := q.SnapshotForSerialization().Services[ev.External.Claim.Service]; s != nil {
		return s.Name
	}
	return ""
}

// baselineRefusal reports whether err is a refusal built from what the
// published baseline holds: its tags and signers, publish section or
// pactoVersion, the registry read of it, or a golden path's repository
// already holding versions.
func baselineRefusal(err error) bool {
	var de *app.DeclareError
	return errors.As(err, &de) && slices.Contains([]refusal.Code{refusal.VersionConflict, refusal.BundleRepoMismatch,
		refusal.BaselineNeedsMigration, refusal.RegistryUnreadable, refusal.TemplateNameTaken}, de.Code)
}

// hiddenRefusal is err for a caller who may not see service: a baseline
// refusal keeps its code and command, and names nothing the baseline holds.
func hiddenRefusal(service string, err error) error {
	var de *app.DeclareError
	if !baselineRefusal(err) || !errors.As(err, &de) {
		return err
	}
	return refusal.New(de.Code, "service", "the published baseline of "+service+" is hidden: you may not read it in the fleet; run pacto block plan on your machine").WithCLI(de.CLI)
}
