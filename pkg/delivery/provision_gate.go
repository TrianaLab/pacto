package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// OfferingRevision is the signature check of the offering one configuration
// reference names: Ref as the consumer resolved it, Digest the digest it
// pins, Signature what the installation's publisher rules made of its
// signature, with its verified signers (nil when nothing checked it),
// Declarers the installation signer policy (delivery.identities.signers) a
// person's declaration of it is judged with, read from cluster-held trust
// by whoever checked the signature (nil when none was read), and Err why it
// could not be read.
type OfferingRevision struct {
	Ref       string
	Digest    string
	Signature *fleet.BundleProvenance
	Declarers *fleet.DeclarationSignerPolicy
	// Marks is raised with the revision when the gate judges it accepted
	// (fleet.OfferingAcceptance): the promoter's accepted marks, nil for
	// none.
	Marks *fleet.AcceptedMarks `json:"-"`
	Err   string
}

// OfferingService is the service an offering revision read at ref is
// judged for by a publisher rule's services: the last segment of ref's
// repository, its scheme, tag and digest dropped (contract.OCIRepository),
// the one name fleet.OfferingAcceptance accepts the bundle under. The
// promoter and the client both judge with it, so a tag never reaches a
// services pattern and both reach one verdict.
func OfferingService(ref string) ServiceRef {
	return ServiceRef{Name: path.Base(contract.OCIRepository(ref))}
}

// ProvisionPlanDigest is the sha256 of the canonical JSON of changes, the
// digest a provision operation's Params.PlanDigest carries so that every
// approval covers the exact changes, offering digests included.
func ProvisionPlanDigest(changes []ProvisionChange) string {
	// What a restore replaces is read with each reader's own view of the
	// target namespace, and what a delete keeps from the provider's newest
	// report, so both are shown, never bound: a client and the promoter that
	// see them differently still agree on the digest. What a delete-data
	// deletes is bound.
	changes = slices.Clone(changes)
	for i := range changes {
		switch changes[i].Action {
		case ProvisionRestore:
			changes[i].Replaces, changes[i].Destructive = nil, false
		case ProvisionDelete:
			changes[i].Kept = nil
		}
	}
	b, _ := json.Marshal(changes) // ponytail: strings, bools and string slices only, Marshal cannot fail
	return sha256Hex(b)
}

// note is one gate finding: its result, codes and next step when it fails
// or is unknown, and its words.
type note struct {
	result Result
	code   refusal.Code
	next   string
	msg    string
}

// gateVerdict folds notes into gate's verdict: Fail when any note fails,
// else Unknown when any is unknown, else Pass with pass as its message. The
// citation lists every code and next step of the notes of that result.
func gateVerdict(gate, pass string, notes []note) Verdict {
	v := Verdict{Gate: gate, Phase: "pre", Result: Pass, Message: pass}
	for _, r := range []Result{Fail, Unknown} {
		var codes, nexts, msgs []string
		for _, n := range notes {
			if n.result != r {
				continue
			}
			codes, nexts, msgs = appendNew(codes, string(n.code)), appendNew(nexts, n.next), append(msgs, n.msg)
		}
		if len(msgs) == 0 {
			continue
		}
		v.Result, v.Message = r, strings.Join(msgs, "; ")
		for k, list := range map[string][]string{"code": codes, "next": nexts} {
			if len(list) > 0 {
				if v.Citation == nil {
					v.Citation = map[string]string{}
				}
				v.Citation[k] = strings.Join(list, map[string]string{"code": ",", "next": "; "}[k])
			}
		}
		return v
	}
	return v
}

// appendNew appends s to list unless it is empty or already there.
func appendNew(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// planProvisionOp plans a provision operation: the resource changes, the
// five gates, the floor and the question.
func planProvisionOp(in PlanInput, p *Plan) {
	plan := PlanProvision(ProvisionInput{Environment: in.Stage.Environment, Namespace: in.Namespace, Service: in.Stage.Service,
		From: in.From, To: in.To, Snapshot: in.Snapshot, ReportsUnread: in.ProvisionedWhy, Reports: in.Provisioned, Place: in.Place, Stage: in.Spec.Stage})
	target := provisionTargetGate
	if sb := in.Spec.Params.Sandbox; sb != nil {
		for i := range plan.Changes {
			plan.Changes[i].Expires = sb.Expires
		}
		target = sandboxTargetGate
	}
	p.Provision = &plan
	p.Verdicts = append(p.Verdicts, target(in, plan), offeringGate(in, plan), parametersGate(in, plan),
		provisionImpactGate(in, plan), destructiveGate(plan))
	p.Floor = provisionFloor(in, p.Verdicts)
	if p.Floor.Human {
		p.Question = provisionQuestion(in, plan, p.Verdicts)
	}
}

// sameRef reports whether two contract references name one revision: one
// repository, in its one form (contract.CanonicalRepositoryOf), and one tag
// and digest.
func sameRef(a, b string) bool {
	_, at, ad := contract.SplitOCIRef(contract.TrimOCIScheme(a))
	_, bt, bd := contract.SplitOCIRef(contract.TrimOCIScheme(b))
	return contract.CanonicalRepositoryOf(a) == contract.CanonicalRepositoryOf(b) && at == bt && ad == bd
}

// provisionTargetGate admits only the revision running in the Stage's
// environment, read in whole, with no more changes than one plan carries.
func provisionTargetGate(in PlanInput, plan ProvisionPlan) Verdict {
	stage := in.Spec.Stage
	var notes []note
	switch {
	case in.RunningWhy != "":
		notes = append(notes, note{result: Unknown, msg: "Pacto cannot tell the revision running in " + in.Stage.Environment + ": " + in.RunningWhy})
	case !sameRef(in.Spec.Params.To, in.Running):
		notes = append(notes, note{Fail, refusal.ProvisionNotRunning, "pacto delivery rollback " + stage,
			short(in.Spec.Params.To) + " is not the revision running in " + in.Stage.Environment + " (" + short(in.Running) + "); provisioning follows the running revision, so roll the consumer back and provisioning follows"})
	}
	if c := in.To.Bundle; c != nil && c.Contract != nil && len(c.Contract.Environments) > 0 &&
		!slices.ContainsFunc(c.Contract.Environments, func(e contract.Environment) bool { return e.Name == in.Stage.Environment }) {
		// The Evidence Server refuses a report about an environment the
		// contract does not declare, so nothing provisioned here would show.
		notes = append(notes, note{Fail, refusal.EnvironmentNotDeclared, "declare environment " + in.Stage.Environment + " in the contract of " + in.Stage.Service.Name,
			short(in.Spec.Params.To) + " declares environments but not " + in.Stage.Environment + ", so no report of what is provisioned there would be accepted"})
	}
	// With the running revision unknown the plan reads no revision, so its
	// changes say nothing about the ones raised: the operation waits
	// (predict) rather than refuse a plan it could not make.
	if want := in.Spec.Params.PlanDigest; want != "" && in.RunningWhy == "" && want != ProvisionPlanDigest(plan.Changes) {
		notes = append(notes, note{Fail, refusal.PlanStale, "plan the provision again and review the new changes",
			"the resource changes differ from the ones this operation was raised and approved for (" + short(want) + ")"})
	}
	for _, u := range plan.Unknown {
		if strings.HasPrefix(u, string(refusal.ProvisionTooLarge)) {
			notes = append(notes, note{Fail, refusal.ProvisionTooLarge, "ask a person to split the contract's configurations", u})
			continue
		}
		if msg, ok := strings.CutPrefix(u, string(refusal.WrapValuesUnobservable)+": "); ok {
			e, _ := refusal.Lookup(refusal.WrapValuesUnobservable)
			notes = append(notes, note{Unknown, refusal.WrapValuesUnobservable, e.Next, msg})
			continue
		}
		if code, ok := interfaceRefusal(u); ok {
			e, _ := refusal.Lookup(code)
			notes = append(notes, note{Fail, code, e.Next, u})
			continue
		}
		notes = append(notes, note{result: Unknown, msg: u})
	}
	return gateVerdict(GateProvisionTarget, short(in.Spec.Params.To)+" runs in "+in.Stage.Environment, notes)
}

// planned is every change of plan that renders an offering, each with the
// configuration reference of To it renders: deletes render none.
func planned(in PlanInput, plan ProvisionPlan) []validation.ResolvedConfigRef {
	var out []validation.ResolvedConfigRef
	for _, c := range plan.Changes {
		if c.Action != ProvisionDelete {
			out = append(out, in.To.ConfigRefs[c.Configuration])
		}
	}
	return out
}

// offeringGate admits each offering a change renders only when the
// reference pins a digest, the offering is declared rather than inferred,
// the installation accepts it, its version is inside the dependency's range
// and it meets what the dependency requires; and, for an offering that names
// its producers, only once the cluster it renders on holds the producer for
// the Stage's environment (producerNotes). The adapter an implementing
// offering binds must pass the conformance kit's static leg again here and
// carry a current, trusted conformance proof (adapterNotes).
func offeringGate(in PlanInput, plan ProvisionPlan) Verdict {
	var notes []note
	for _, r := range planned(in, plan) {
		notes = append(notes, offeringNotes(in, r)...)
	}
	for _, c := range plan.Changes {
		if c.Action == ProvisionDelete {
			continue
		}
		r := in.To.ConfigRefs[c.Configuration]
		notes = append(notes, adapterNotes(in, c, r)...)
		if c.RendersOn != "" {
			notes = append(notes, producerNotes(in, c, r)...)
		}
	}
	return gateVerdict(GateOffering, "every offering is pinned, accepted and in range", notes)
}

// offeringNotes judges the offering r resolved to.
func offeringNotes(in PlanInput, r validation.ResolvedConfigRef) []note {
	slug := r.Offering.Service.Offering
	for _, ref := range append([]string{r.Ref}, r.Hops...) {
		if _, _, digest := contract.SplitOCIRef(ref); digest == "" {
			return []note{{result: Unknown, code: refusal.OfferingRefNotPinned, next: "pacto lock",
				msg: "configuration " + r.Name + " names offering " + slug + " through " + ref + ", which pins no digest; run pacto lock"}}
		}
	}
	for _, fsys := range []fs.FS{r.OfferingFS, r.ProviderFS} {
		if validation.UnacceptedOffering(fsys) {
			return []note{{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>",
				"offering " + slug + " of configuration " + r.Name + " is inferred, so nobody accepted its parameters"}}
		}
	}
	out := append(redirectNotes(in, r, slug), acceptanceNotes(in, r, slug)...)
	return append(out, dependencyNotes(in, r, slug)...)
}

// redirects reports whether the bundle r pins (hop 0) is read at another
// repository than the bundle that provides the offering (in one form).
func redirects(r validation.ResolvedConfigRef) bool {
	return contract.CanonicalRepositoryOf(r.Ref) != contract.CanonicalRepositoryOf(r.OfferingRef)
}

// redirectNotes judges hop 0 of a chain whose offering another repository
// provides with the same acceptance rule (fleet.OfferingAcceptance) for the
// repository it was read at and the service it names: the repository the
// consumer pinned must itself be published by the team that owns it, so a
// writer there never redirects a consumer to an offering accepted in
// another team's scope (R7-hop0-redirect-still-unjudged). Later hops are
// pinned by hop 0's digest.
func redirectNotes(in PlanInput, r validation.ResolvedConfigRef, slug string) []note {
	if !redirects(r) {
		return nil
	}
	o := revisionAt(in, r.Ref)
	var rec *contract.InferredRecord
	if r.RefFS != nil {
		rec, _ = contract.ReadInferredRecord(r.RefFS) // an unreadable record declares nothing a person accepted
	}
	_, _, reason, why, fix := fleet.OfferingAcceptance(o.Marks, r.ProviderVersion, o.Signature, rec, o.Declarers, fleet.DeclarationScope{Repository: contract.OCIRepository(r.Ref), Service: r.ProviderName})
	subject := short(r.Ref) + ", which configuration " + r.Name + " pins and which leads to offering " + slug
	switch reason {
	case fleet.ConsumableExcludedNotAccepted:
		return []note{{Fail, refusal.OfferingNotAccepted, "pin a bundle the team that owns its repository published", subject + ", is not accepted: " + why}}
	case fleet.ConsumableExcludedAcceptanceUnknown:
		return []note{{result: Unknown, next: fix, msg: "Pacto cannot tell whether " + subject + ", is accepted: " + why}}
	}
	return nil
}

// acceptanceNotes judges the offering r names with the consumable list's
// acceptance rule (fleet.OfferingAcceptance) on the one bundle that
// provides it (r.OfferingRef, offeringRevision): its signature check, the
// declaration that bundle carries and the installation signer policy the
// signature checker read. Refused Fails, unknown asks a person.
func acceptanceNotes(in PlanInput, r validation.ResolvedConfigRef, slug string) []note {
	_, reason, why, fix := offeringAcceptance(in, r)
	subject := "offering " + slug + " (" + short(r.OfferingRef) + ")"
	switch reason {
	case fleet.ConsumableExcludedNotAccepted:
		return []note{{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>", subject + " is not accepted: " + why}}
	case fleet.ConsumableExcludedAcceptanceUnknown:
		return []note{{result: Unknown, next: fix, msg: "Pacto cannot tell whether " + subject + " is accepted: " + why}}
	}
	return nil
}

// offeringAcceptance is fleet.OfferingAcceptance of the bundle that
// provides the offering r resolved to (offeringRevision): its signature
// check, the record it carries and the installation signer policy the
// signature checker read, judged for the repository it was read at and its
// owner team. The gate, the adapter waiver (bindingByPerson) and the list
// read this one answer.
func offeringAcceptance(in PlanInput, r validation.ResolvedConfigRef) (how, reason, why, fix string) {
	o := offeringRevision(in, r)
	// ponytail: an unreadable record was refused already (offeringNotes).
	rec, _ := contract.ReadInferredRecord(r.OfferingFS)
	how, _, reason, why, fix = fleet.OfferingAcceptance(o.Marks, r.Offering.Service.Version, o.Signature, rec, o.Declarers,
		fleet.DeclarationScope{Repository: contract.OCIRepository(r.OfferingRef), Service: r.Offering.Service.Name})
	return how, reason, why, fix
}

// offeringRevision is the signature check of the bundle that provides the
// offering r resolved to, read at r.OfferingRef (the zero revision, which
// nothing checked, when none was read): its signature and its declaration
// are always one bundle's.
func offeringRevision(in PlanInput, r validation.ResolvedConfigRef) OfferingRevision {
	return revisionAt(in, r.OfferingRef)
}

// revisionAt is the signature check of the bundle read at ref (the zero
// revision when none was read).
func revisionAt(in PlanInput, ref string) OfferingRevision {
	if i := slices.IndexFunc(in.Offerings, func(o OfferingRevision) bool { return ref != "" && sameRef(o.Ref, ref) }); i >= 0 {
		return in.Offerings[i]
	}
	return OfferingRevision{}
}

// dependencyNotes judges the offering r resolved to, the bundle the gate
// accepts (r.Offering, read at r.OfferingRef), against every dependency of
// the consumer on the repository of any hop of the chain (r.Ref, r.Hops or
// r.OfferingRef): the dependency names the service that repository holds
// (its last segment), the offering's version must be inside the
// dependency's range, and the offering must meet every guarantee the
// dependency requires, all of them listed at once. A dependency on an
// earlier hop is judged on the offering it leads to, never skipped; nothing
// an earlier hop claims is read.
func dependencyNotes(in PlanInput, r validation.ResolvedConfigRef, slug string) []note {
	c := in.To.Bundle.Contract
	hops := []string{contract.CanonicalRepositoryOf(r.OfferingRef), contract.CanonicalRepositoryOf(r.Ref)}
	for _, h := range r.Hops {
		hops = append(hops, contract.CanonicalRepositoryOf(h))
	}
	version := r.Offering.Service.Version
	var out []note
	for _, d := range c.Dependencies {
		// Compared in one form: a dependency spelled with another host case,
		// port or Docker Hub alias names the same repository and is judged
		// (R7-dependency-name-rule-alias-bypass).
		repo := contract.CanonicalRepositoryOf(d.Ref)
		if d.Ref == "" || !slices.Contains(hops, repo) {
			continue
		}
		if !d.NameFromRef && d.Name != path.Base(repo) {
			out = append(out, note{Fail, refusal.OfferingNotAccepted, "name dependency " + d.Name + " after the service its repository holds",
				"dependency " + d.Name + " names " + repo + ", which holds the service " + path.Base(repo) + " (offering " + slug + ")"})
			continue
		}
		if n, ok := rangeNote(d, slug, version); ok {
			out = append(out, n)
		}
		if unmet := contract.Unmet(c.Service.Name, d, r.Offering); len(unmet) > 0 {
			parts := make([]string, len(unmet))
			for i, m := range unmet {
				parts[i] = m.String()
			}
			out = append(out, note{Fail, refusal.ProviderCannotSatisfy, "pick an offering whose interfaces meet what dependency " + d.Name + " requires",
				"offering " + slug + " cannot satisfy dependency " + d.Name + ": " + strings.Join(parts, "; ")})
		}
	}
	return out
}

// rangeNote is d's range judged on version, false when d declares none.
func rangeNote(d contract.Dependency, slug, version string) (note, bool) {
	if d.Compatibility == "" {
		return note{}, false
	}
	rng, err := contract.ParseRange(d.Compatibility)
	if err != nil {
		return note{result: Unknown, next: "declare a compatibility range on dependency " + d.Name,
			msg: "dependency " + d.Name + " declares no range " + slug + " " + version + " can be checked against (" + contract.RangeLabel(d.Compatibility) + ")"}, true
	}
	if ok, _ := rng.Check(version); !ok {
		return note{Fail, refusal.OfferingNotAccepted, "pin a version of " + slug + " inside " + d.Compatibility + " with pacto lock",
			"offering " + slug + " " + version + " is outside the range " + d.Compatibility + " dependency " + d.Name + " accepts"}, true
	}
	return note{}, false
}

// parametersGate refuses values outside an offering's closed parameters,
// every code at once, through block.Check, the validator every surface
// uses, against the lists of the Stage's installation and the consumer's
// other configurations, and a host another service holds; values Pacto
// cannot check ask a person.
func parametersGate(in PlanInput, plan ProvisionPlan) Verdict {
	refs := planned(in, plan)
	var notes []note
	if len(refs) > 0 {
		claims, _ := contract.ClaimsOf(in.To.Bundle.Contract, in.To.Bundle.FS) // read by PlanProvision already: an error left it no change
		for _, r := range refs {
			c := claims[slices.IndexFunc(claims, func(c contract.Claim) bool { return c.Configuration == r.Name })]
			var given any
			if v, ok := c.Environments[in.Stage.Environment]; ok {
				given = v
			}
			notes = append(notes, parameterNotes(r, in.To.ConfigRefs, c.Values, given, in.Stage.Environment, in.Allowed)...)
			notes = append(notes, heldNotes(in, r, validation.EffectiveValues(c.Values, given))...)
			notes = append(notes, useNotes(in, r, validation.EffectiveValues(c.Values, given))...)
		}
	}
	return gateVerdict(GateParameters, "every value is inside its offering's parameters", notes)
}

// useNotes refuses with UseNotAllowed each use of configuration r (values,
// its effective values in the Stage's environment) that the provider's
// newest signature-verified revision does not admit (fleet.UseAdmits): the
// allow list the kernel checked at plan time, checked again against what
// the provider signed and the consumer revision delivery runs, its service
// named by the Stage. A use whose provider Pacto cannot read stays the
// kernel's.
func useNotes(in PlanInput, r validation.ResolvedConfigRef, values any) []note {
	doc, why := validation.OfferingSchema(r)
	vals, _ := values.(map[string]any)
	if why != "" || in.Snapshot == nil || in.To.Bundle == nil || in.To.Bundle.Contract == nil {
		return nil
	}
	q := fleet.NewQuery(in.Snapshot)
	domain := contract.OCIDomain(in.To.ContractRef)
	// the consumer's business domain is the one its newest signed revision records, never only what the delivered one declares
	declared, recorded := in.To.Bundle.Contract.Service.Domain, in.To.Bundle.Contract.Service.Domain
	if rev, _ := q.SignedRevision(domain, in.Stage.Service.Name); rev != nil && rev.Contract != nil {
		recorded = rev.Contract.Service.Domain
	}
	var out []note
	for _, s := range schemax.Slots(doc) {
		v, _ := s.Value(vals).(string)
		u, err := block.ParseUseValue(v)
		if s.Kind != schemax.SlotUse || v == "" || err != nil {
			continue
		}
		if recorded != declared {
			out = append(out, note{Fail, refusal.UseNotAllowed, "deliver a version that declares business domain " + cmp.Or(recorded, "(none)") + ", the one the signed revisions of " + in.Stage.Service.Name + " record",
				"configuration " + r.Name + ": the version declares business domain " + cmp.Or(declared, "(none)") + ", but the signed revisions of " + in.Stage.Service.Name +
					" record " + cmp.Or(recorded, "(none)") + ", the domain the allow list of " + u.Service + " is checked against"})
			continue
		}
		if ok := q.UseAdmits(domain, u, s.Serves, recorded, in.Stage.Service.Name, in.Stage.Environment); ok != nil && !*ok {
			out = append(out, note{Fail, refusal.UseNotAllowed, "ask the team of " + u.Service + " to admit " + in.Stage.Service.Name + " in its allow list",
				"configuration " + r.Name + ": " + u.Service + " does not allow " + in.Stage.Service.Name + " in " + in.Stage.Environment})
		}
	}
	return out
}

// parameterNotes judges the values environment env gives (given) the
// configuration r resolved, over its defaults, against refs, the
// consumer's configurations, and lists, the target installation's (nil:
// unread): a Fail per refusal, an Unknown per rule that could not be
// checked (a person decides), or one Unknown when the values cannot be
// checked.
func parameterNotes(r validation.ResolvedConfigRef, refs validation.ConfigRefs, defaults map[string]any, given any, env string, lists *validation.AllowedLists) []note {
	subject, next := "configuration "+r.Name, "change the values of configuration "+r.Name+" in environment "+env
	doc, why := validation.OfferingSchema(r)
	if why != "" {
		return []note{{result: Unknown, msg: "cannot check the values of " + subject + ": " + why}}
	}
	values, isMap := given.(map[string]any)
	if given != nil && !isMap {
		return []note{{Fail, refusal.TierNotTunable, next, subject + ": environment " + env + " replaces the values whole, and an environment changes only tunable fields"}}
	}
	out := adapterValueNotes(r, defaults, values, env, subject, next)
	if r.Adapters != nil { // the adapters' extensions schemas judge extensions, never the core
		defaults, values = withoutExtensions(defaults), withoutExtensions(values)
	}
	input := block.Input{Block: block.Block{Kind: block.KindOffering, Name: r.Offering.Service.Offering, Params: doc}, Values: defaults,
		Facts: block.Facts{Allowed: lists}, Refs: refs}
	if values != nil {
		input.Environments = map[string]map[string]any{env: values}
	}
	refused, unchecked := block.Checked(context.Background(), input)
	for _, f := range refused {
		out = append(out, note{Fail, f.Code, next, subject + ": " + f.Error()})
	}
	for _, n := range unchecked {
		out = append(out, note{result: Unknown, next: n.Next, msg: subject + ": " + n.Path + ": " + n.Message})
	}
	return out
}

// objectOf is the namespace/name part of an external reference
// (fleet.ManagedObjectRef: "<kind> <namespace>/<name>").
func objectOf(externalRef string) string {
	_, obj, _ := strings.Cut(externalRef, " ")
	return obj
}

// currentReports is every verified, current, Observed provisioning report
// in snap naming the object namespace/name.
func currentReports(snap *fleet.FleetSnapshot, object string) []fleet.ProvisioningRecord {
	return slices.DeleteFunc(observedReports(snap, object), func(r fleet.ProvisioningRecord) bool { return snap.ReportStale(r.ObservedAt) })
}

// observedReports is every verified, Observed provisioning report in snap
// naming the object namespace/name ("" names any), stale ones included.
func observedReports(snap *fleet.FleetSnapshot, object string) []fleet.ProvisioningRecord {
	var out []fleet.ProvisioningRecord
	for _, r := range snap.Provisioning {
		if r.Verified && r.Outcome == string(evidence.Observed) && (object == "" || objectOf(r.ExternalRef) == object) {
			out = append(out, r)
		}
	}
	return out
}

// provisionImpactGate refuses a change to a resource another consumer's
// current report names, routed to its owners; with the reports read in part
// it is unknown. A delete or replace passes only when a current report of
// the resource itself shows reporting works.
func provisionImpactGate(in PlanInput, plan ProvisionPlan) Verdict {
	if in.Snapshot == nil && in.ProvisionedWhy == "" {
		in.ProvisionedWhy = "no operational graph was read"
	}
	if in.ProvisionedWhy != "" && len(plan.Changes) > 0 {
		return gateVerdict(GateImpact, "", []note{{result: Unknown, next: "read the provisioning reports again once their source answers",
			msg: "Pacto cannot tell who else uses these resources: " + in.ProvisionedWhy}})
	}
	var notes []note
	for _, c := range plan.Changes {
		notes = append(notes, changeImpact(in, c)...)
	}
	return gateVerdict(GateImpact, "no other consumer's report names these resources", notes)
}

// changeImpact is the impact of one change. Another consumer's stale report
// naming the resource is unknown: Pacto cannot tell whether it still uses it.
func changeImpact(in PlanInput, c ProvisionChange) []note {
	object := c.Namespace + "/" + c.Name
	own, others, stale, owners := false, []string{}, []string{}, []string{}
	// The adapter reports the cluster-scoped composite of a cluster-scoped
	// offering by its own name (ClusterResourceName), with no namespace.
	reps := append(observedReports(in.Snapshot, object), observedReports(in.Snapshot, ClusterResourceName(c.Namespace, c.Name))...)
	for _, r := range reps {
		current := !in.Snapshot.ReportStale(r.ObservedAt)
		if ownReport(in, r) {
			// Its own report shows reporting works only while its adapter still reports.
			own = own || current && !in.Snapshot.AdapterSilent(&r)
			continue
		}
		// A consumer outside the caller's view is counted, never named.
		name, owner := "another consumer you may not see", ""
		if s := in.Snapshot.Services[r.ServiceKey]; s != nil {
			name, owner = r.Service, s.Owner.DisplayString()
		}
		if !current {
			stale = appendNew(stale, name)
			continue
		}
		others, owners = appendNew(others, name), appendNew(owners, owner)
	}
	switch {
	case len(others) > 0:
		return []note{{Fail, "", "ask " + cmp.Or(strings.Join(owners, ", "), "the other consumer's team") + " whether it still uses " + object,
			c.Action + " " + object + ": " + strings.Join(others, ", ") + " reports using it too"}}
	case len(stale) > 0:
		return []note{{result: Unknown, next: "read the provisioning reports again once their source answers",
			msg: c.Action + " " + object + ": the last report of " + strings.Join(stale, ", ") + " naming it is stale, so Pacto cannot tell whether it still uses it"}}
	case !own && (c.Action == ProvisionDelete || c.Action == ProvisionReplace):
		return []note{{result: Unknown, msg: c.Action + " " + object + ": no current report shows this resource, so Pacto cannot tell who else uses it"}}
	}
	return nil
}

// destructiveGate asks a person for every destructive change; it never
// passes one.
func destructiveGate(plan ProvisionPlan) Verdict {
	var notes []note
	for _, c := range plan.Changes {
		if c.Destructive {
			msg := changeText(c) + " (stateful, deletionPolicy " + c.DeletionPolicy + ")"
			if c.Action == ProvisionDelete && c.DeletionPolicy == DeletionOrphan {
				msg += " keeps " + keptText(c)
			}
			notes = append(notes, note{Unknown, refusal.DestructiveNeedsPerson, "approve it as a person", msg})
		}
	}
	return gateVerdict(GateDestructive, "no change deletes, replaces or shrinks a stateful resource", notes)
}

// changeText is a change in words: action, kind or the adapter's, object.
func changeText(c ProvisionChange) string {
	return c.Action + " " + cmp.Or(c.Kind, "resource") + " " + c.Namespace + "/" + c.Name
}

// productionUnclear reports whether, with the environment on no known
// installation ladder rung (no ladder, or one that does not name it), Pacto
// cannot tell the environment is not production: it is neither temporary
// nor canonically development or staging.
func productionUnclear(name, lifetime string, onLadder bool) bool {
	if onLadder || lifetime == contract.EnvironmentTemporary {
		return false
	}
	c := canonicalEnvironment(name)
	return c != "development" && c != "staging"
}

// provisionFloor is when a provision needs a person: a gate Pacto cannot
// answer (pacto.destructive among them), production or an environment Pacto
// cannot tell is not, a Stage whose level is not automatic, and a Stage
// that asks a person for every change (approval.always, which the
// service-wide raise lifts outside production). It decides the first three
// before it reads the level, so no autonomy level lifts them.
func provisionFloor(in PlanInput, verdicts []Verdict) Floor {
	person := Floor{Human: true, Decision: Approve, Owners: serviceTeam(in)}
	if slices.ContainsFunc(verdicts, func(v Verdict) bool { return v.Result == Unknown && v.Gate != GateDestructive }) {
		person.Decision = AcceptUnknown
	}
	switch {
	case slices.ContainsFunc(verdicts, func(v Verdict) bool { return v.Result == Unknown }):
		return person
	case provisionInProduction(in):
		return person
	case !CurrentLevel(in.Stage, in.Status).Automatic():
		return person
	case in.Stage.Approval.Always: // this Stage asks a person to approve every change until the ramp lifts it
		return person
	}
	return Floor{Owners: person.Owners}
}

// provisionInProduction reports whether the Stage's environment is
// production, a rung that ends the ladder (never a temporary one), or cannot
// be told apart from it.
func provisionInProduction(in PlanInput) bool {
	env := in.Stage.Environment
	lifetime := ""
	if in.To.Bundle != nil && in.To.Bundle.Contract != nil {
		lifetime = environment(in.To, env).Lifetime
	}
	onLadder := slices.ContainsFunc(in.Ladder, func(r string) bool { return SameEnvironment(r, env) })
	ends := in.Production
	if lifetime == contract.EnvironmentTemporary {
		ends = nil // a temporary environment never ends a ladder: only its name makes it production
	}
	return ProductionEnvironment(env, ends) || productionUnclear(env, lifetime, onLadder)
}

// provisionQuestion asks a person about the changes, destructive ones first,
// then why Pacto cannot answer.
func provisionQuestion(in PlanInput, plan ProvisionPlan, verdicts []Verdict) string {
	changes := slices.Clone(plan.Changes)
	slices.SortStableFunc(changes, func(a, b ProvisionChange) int {
		return cmp.Compare(rankChange(a), rankChange(b))
	})
	parts := make([]string, len(changes))
	for i, c := range changes {
		parts[i] = changeText(c)
	}
	what := in.Stage.Service.Name + " " + short(in.Spec.Params.To)
	if sb := in.Spec.Params.Sandbox; sb != nil {
		what = "a sandbox of " + sb.Offering + " until " + sb.Expires
	}
	q := "Provision " + what + " in " + in.Stage.Environment + ": " + cmp.Or(strings.Join(parts, "; "), "no change") + "."
	for _, v := range verdicts {
		if v.Result == Unknown {
			q += " " + v.Gate + ": " + v.Message + "."
		}
	}
	if provisionInProduction(in) {
		q += " " + in.Stage.Environment + " is production, or Pacto cannot tell it is not."
	}
	return q + " Approve?"
}

// rankChange puts destructive changes first, then deletes.
func rankChange(c ProvisionChange) int {
	switch {
	case c.Destructive:
		return 0
	case c.Action == ProvisionDelete:
		return 1
	}
	return 2
}
