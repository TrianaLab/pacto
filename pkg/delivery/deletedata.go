package delivery

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A stateful offering keeps its data when its configuration is retired
// (deletionPolicy Orphan), and says so: the retire's plan lists the objects
// the resource composed (ProvisionChange.Kept) beside a DataKept note naming
// the delete-data operation that removes them, and the adapter's signed
// Deleting report lists what the delete kept. A delete-data deletes exactly
// that list, once a person approves it.

// composedOf is what the provider's newest current report on configuration
// in env, about the object namespace/name, says the resource composes, nil
// with none: the snapshot's reports, else the signed reports the plan reads
// beside it (reports), which keep a report about an older revision of the
// service the snapshot no longer holds, as an unchanged resource's report
// stays the one of the revision that last changed it. The object names the
// service: its name is the service's (ResourceName), whatever domain the
// report derived from its revision.
func composedOf(snap *fleet.FleetSnapshot, reports []fleet.RawProvisioning, object, env, configuration string) []string {
	if snap == nil {
		return nil
	}
	current := composedReport{snap: snap, object: object, env: env, configuration: configuration}.holds
	var newest *fleet.ProvisioningRecord
	for i := range snap.Provisioning {
		r := &snap.Provisioning[i]
		if current(r.ExternalRef, r.Kind, r.Name, r.Environment, r.Verified, r.Outcome, r.ObservedAt) && (newest == nil || r.ObservedAt.After(newest.ObservedAt)) {
			newest = r
		}
	}
	if newest != nil {
		return slices.Clone(newest.Composed)
	}
	var raw *fleet.RawProvisioning
	for i := range reports {
		r := &reports[i]
		if current(r.ExternalRef, r.Kind, r.Name, r.Environment, r.Verified, r.Outcome, r.ObservedAt) && (raw == nil || r.ObservedAt.After(raw.ObservedAt)) {
			raw = r
		}
	}
	if raw == nil {
		return nil
	}
	return slices.Clone(raw.Composed)
}

// composedReport is the object, environment and configuration a report of
// composedOf is about, current under snap's provisioning window.
type composedReport struct {
	snap                       *fleet.FleetSnapshot
	object, env, configuration string
}

// holds reports whether a report (its fields) is a current, verified,
// Observed one about c's object, environment and configuration.
func (c composedReport) holds(ref, kind, name, env string, verified bool, outcome string, at time.Time) bool {
	return objectOf(ref) == c.object && kind == "configuration" && name == c.configuration && env == c.env &&
		verified && outcome == string(evidence.Observed) && !c.snap.ReportStale(at)
}

// keptText is what the delete c keeps: the objects it lists, else every
// object its resource composed, which the adapter's report lists once it
// deletes the resource.
func keptText(c ProvisionChange) string {
	if len(c.Kept) == 0 {
		return "every object " + c.Name + " composed; the provider's report lists them once it deletes " + c.Name
	}
	return strings.Join(c.Kept, ", ") + " in " + c.Namespace
}

// keptNote says what the delete c of an Orphan resource keeps on purpose
// and the operation that deletes it.
func keptNote(in ProvisionInput, c ProvisionChange) ProvisionNote {
	e, _ := refusal.Lookup(refusal.DataKept)
	n := ProvisionNote{Code: string(e.Code), Configuration: c.Configuration, Next: e.Next,
		Message: "retiring configuration " + c.Configuration + " keeps its data on purpose (deletionPolicy Orphan): " + keptText(c)}
	if in.Stage != "" {
		n.Next = "pacto delivery plan -n " + in.Namespace + " --stage " + in.Stage + " --type delete-data --configuration " + c.Configuration +
			", then a person approves it"
	}
	return n
}

// deleteDataRefusal is why a delete-data is rejected before any gate runs,
// or "".
func deleteDataRefusal(spec OperationSpec) string {
	if spec.Type == TypeDeleteData && (spec.Params.DeleteData == nil || spec.Params.DeleteData.Configuration == "") {
		return string(refusal.ArgumentInvalid) + ": a delete-data names the retired configuration whose kept data it deletes (--configuration)"
	}
	return ""
}

// assembleDeleteData gathers a delete-data's input: the provisioning
// reports, from which the newest report on its configuration says what the
// retire kept.
func assembleDeleteData(ctx context.Context, src PlanSources, in PlanInput) PlanInput {
	in.From, in.To = Revision{}, Revision{}
	pctx, causes := refusal.CollectCauses(ctx)
	in.Provisioned, in.ProvisionedWhy = src.Provisioned(pctx)
	in.ProvisionedCause = causes()
	return in
}

// planDeleteDataOp plans a delete-data: pacto.deleteData judges that the
// configuration's retire kept something, pacto.destructive always asks a
// person, and the plan carries the one change the adapter receives.
func planDeleteDataOp(in PlanInput, p *Plan) {
	change, revision, notes := deleteDataChange(in)
	if change != nil {
		p.Provision = &ProvisionPlan{Environment: in.Stage.Environment, Revision: revision, Changes: []ProvisionChange{*change}}
		if want := in.Spec.Params.PlanDigest; want != "" && want != ProvisionPlanDigest(p.Provision.Changes) {
			notes = append(notes, note{Fail, refusal.PlanStale, "plan the delete-data again and review it",
				"what the retire kept differs from what this operation was raised and approved for (" + short(want) + ")"})
		}
	}
	configuration := in.Spec.Params.DeleteData.Configuration
	what := "what retiring " + configuration + " kept is not known yet"
	if change != nil {
		what = strings.Join(change.Kept, ", ") + " in " + change.Namespace
	}
	p.Verdicts = append(p.Verdicts, gateVerdict(GateDeleteData, "retiring "+configuration+" kept data a delete-data may delete", notes),
		gateVerdict(GateDestructive, "", []note{{Unknown, refusal.DestructiveNeedsPerson, "approve it as a person", "deleting the data retiring " + configuration + " kept deletes " + what}}))
	p.Floor = Floor{Human: true, Decision: Approve, Owners: serviceTeam(in)}
	if slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Result == Unknown && v.Gate != GateDestructive }) {
		p.Floor.Decision = AcceptUnknown
	}
	p.Question = "Delete the data retiring " + in.Stage.Service.Name + " configuration " + configuration + " in " + in.Stage.Environment + " kept: " + what + ". It cannot be undone. Approve?"
}

// deleteDataChange is the change a delete-data asks for, from the newest
// signed report on its configuration in the Stage's environment, and the
// consumer revision that report is about; nil when there is none to make,
// with the notes of pacto.deleteData.
func deleteDataChange(in PlanInput) (*ProvisionChange, string, []note) {
	cfg, env, svc := in.Spec.Params.DeleteData.Configuration, in.Stage.Environment, in.Stage.Service
	name := ResourceName(svc.Domain, svc.Name, cfg, env)
	next := "retire the configuration first: drop it from the contract and let the provision run"
	var newest *fleet.RawProvisioning
	for i := range in.Provisioned {
		r := &in.Provisioned[i]
		if objectOf(r.ExternalRef) != in.Namespace+"/"+name || r.Kind != "configuration" || r.Name != cfg || r.Environment != env ||
			!r.Verified || r.Outcome != string(evidence.Observed) {
			continue
		}
		if newest == nil || r.ObservedAt.After(newest.ObservedAt) {
			newest = r
		}
	}
	switch {
	case newest == nil && in.ProvisionedWhy != "":
		return nil, "", []note{{result: Unknown, msg: "Pacto cannot read what retiring " + cfg + " kept: " + in.ProvisionedWhy}}
	case newest == nil:
		return nil, "", []note{{Fail, refusal.NotFound, next, "no signed report says configuration " + cfg + " of " + svc.Name + " ran in " + env}}
	case newest.Phase != string(evidence.PhaseDeleting):
		return nil, "", []note{{Fail, refusal.NotFound, next, "configuration " + cfg + " is not retired in " + env + ": its newest report reads " + newest.Phase}}
	case len(newest.Composed) == 0:
		return nil, "", []note{{Fail, refusal.NotFound, "nothing to delete",
			"retiring configuration " + cfg + " in " + env + " kept nothing, or a delete-data deleted it already"}}
	}
	kind, _, _ := strings.Cut(newest.ExternalRef, " ")
	return &ProvisionChange{Action: ProvisionDeleteData, Kind: kind, Namespace: in.Namespace,
		Name: name, Configuration: cfg, Offering: newest.Provider,
		Stateful: true, Destructive: true, DeletionPolicy: DeletionDelete, Kept: slices.Clone(newest.Composed)}, newest.ContractRef, nil
}
