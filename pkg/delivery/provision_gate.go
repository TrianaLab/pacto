package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strconv"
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
// signature (nil when nothing checked it) and Err why it could not be read.
type OfferingRevision struct {
	Ref       string
	Digest    string
	Signature *fleet.BundleProvenance
	Err       string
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

// sameRef reports whether two contract references name one revision.
func sameRef(a, b string) bool {
	return contract.TrimOCIScheme(a) == contract.TrimOCIScheme(b)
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
	if _, _, digest := contract.SplitOCIRef(r.Ref); digest == "" {
		return []note{{result: Unknown, code: refusal.OfferingRefNotPinned, next: "pacto lock",
			msg: "configuration " + r.Name + " names offering " + slug + " by " + r.Ref + ", which pins no digest; run pacto lock"}}
	}
	for _, fsys := range []fs.FS{r.OfferingFS, r.ProviderFS} {
		if validation.UnacceptedOffering(fsys) {
			return []note{{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>",
				"offering " + slug + " of configuration " + r.Name + " is inferred, so nobody accepted its parameters"}}
		}
	}
	out := acceptanceNotes(in, r, slug)
	return append(out, dependencyNotes(in, r, slug)...)
}

// acceptanceNotes judges the signature check of the offering r names with
// the consumable list's acceptance rule: refused Fails, unknown asks a
// person.
func acceptanceNotes(in PlanInput, r validation.ResolvedConfigRef, slug string) []note {
	rev := &fleet.ContractRevision{}
	if i := slices.IndexFunc(in.Offerings, func(o OfferingRevision) bool { return sameRef(o.Ref, r.Ref) }); i >= 0 {
		rev.Provenance = in.Offerings[i].Signature
	}
	_, _, reason, why, fix := fleet.OfferingAcceptance(rev)
	subject := "offering " + slug + " (" + short(r.Ref) + ")"
	switch reason {
	case fleet.ConsumableExcludedNotAccepted:
		return []note{{Fail, refusal.OfferingNotAccepted, "pacto block plan offering/" + slug + " --start inferred:<ref>", subject + " is not accepted: " + why}}
	case fleet.ConsumableExcludedAcceptanceUnknown:
		return []note{{result: Unknown, next: fix, msg: "Pacto cannot tell whether " + subject + " is accepted: " + why}}
	}
	return nil
}

// dependencyNotes judges the offering r resolved to against every
// dependency of the consumer on its repository: its version must be inside
// the dependency's range, and it must meet every guarantee the dependency
// requires, all of them listed at once.
func dependencyNotes(in PlanInput, r validation.ResolvedConfigRef, slug string) []note {
	c := in.To.Bundle.Contract
	repo, _, _ := contract.SplitOCIRef(r.Ref)
	version := r.Offering.Service.Version
	var out []note
	for _, d := range c.Dependencies {
		if dRepo, _, _ := contract.SplitOCIRef(d.Ref); d.Ref == "" || dRepo != repo {
			continue
		}
		if n, ok := rangeNote(d, slug, version); ok {
			out = append(out, n)
		}
		if unmet := contract.Unmet(c.Service.Name, d, cmp.Or(r.Provider, r.Offering)); len(unmet) > 0 {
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

// heldNotes refuses each host values asks for in a field of r's offering
// closed against the installation's domains that another service already
// holds in the Stage's environment: a verified, current report of a
// resource of the same offering whose configuration, in the holder's
// revision, sets the same host at the same field. A holder whose values
// cannot be read, whose report of the host is stale, or reports read in
// part, is Unknown. The holder is named only in the Stage's own namespace:
// elsewhere it may be a service the requester may not see, so it is
// "another service", and the Unknowns are counted, never named.
func heldNotes(in PlanInput, r validation.ResolvedConfigRef, values any) []note {
	doc, why := validation.OfferingSchema(r)
	hosts := validation.AllowedValues(doc, values, schemax.AllowedDomains)
	if why != "" || len(hosts) == 0 {
		return nil // parameterNotes already asks a person when the schema cannot be read
	}
	subject, env := "configuration "+r.Name, in.Stage.Environment
	if in.Snapshot == nil || in.ProvisionedWhy != "" {
		return []note{{result: Unknown, next: "read the provisioning reports again once their source answers",
			msg: subject + ": Pacto cannot tell whether another service holds its host in " + env + ": " + cmp.Or(in.ProvisionedWhy, "no operational graph was read")}}
	}
	var out []note
	unread := map[fleet.ServiceKey]bool{}
	for _, rep := range holderReports(in, r) {
		held, ok := holderValues(in, rep)
		if !ok || hidesHost(hosts, held) {
			unread[rep.ServiceKey] = true
			continue
		}
		taken := heldOf(hosts, validation.AllowedValues(doc, held, schemax.AllowedDomains))
		if len(taken) > 0 && in.Snapshot.ReportStale(rep.ObservedAt) {
			unread[rep.ServiceKey] = true // it held the host when it last reported
			continue
		}
		name := holderName(in, rep)
		for _, h := range taken {
			out = append(out, note{Fail, refusal.HostNotAllowed, "use another host, or ask the team of " + name + " to release it",
				subject + ": " + strings.Join(h.Path, ".") + ": host " + h.Value + " is held by " + name + " in " + env})
		}
	}
	if n := len(unread); n > 0 {
		who := strconv.Itoa(n) + " other services hold"
		if n == 1 {
			who = "1 other service holds"
		}
		out = append(out, note{result: Unknown, next: "a person checks which hosts the other services of " + r.Offering.Service.Offering + " hold in " + env,
			msg: subject + ": Pacto cannot read which host " + who + " in " + env + ", or its last report of it is stale"})
	}
	return out
}

// holderReports are the verified reports, stale ones included, of another
// service's configuration of r's offering in the Stage's environment.
func holderReports(in PlanInput, r validation.ResolvedConfigRef) []fleet.ProvisioningRecord {
	repo, _, _ := contract.SplitOCIRef(r.Ref)
	reps := observedReports(in.Snapshot, "")
	// The snapshot keeps only reports of the revisions it holds; a resource
	// an earlier revision provisioned, and no later provision changed, is
	// reported under that earlier revision and still holds its host.
	for _, raw := range in.Provisioned {
		rep := fleet.ProvisioningRecord{ServiceKey: fleet.NewServiceKeyDomain(raw.Domain, raw.Service), Service: raw.Service, Domain: raw.Domain,
			Digest: raw.Digest, Kind: raw.Kind, Name: raw.Name, Environment: raw.Environment, Provider: raw.Provider,
			ExternalRef: raw.ExternalRef, Outcome: raw.Outcome, ObservedAt: raw.ObservedAt, Verified: raw.Verified}
		if rep.Verified && rep.Outcome == string(evidence.Observed) && !slices.ContainsFunc(reps, func(o fleet.ProvisioningRecord) bool {
			return o.ServiceKey == rep.ServiceKey && o.Digest == rep.Digest && o.Kind == rep.Kind && o.Name == rep.Name && o.Environment == rep.Environment
		}) {
			reps = append(reps, rep)
		}
	}
	return slices.DeleteFunc(reps, func(rep fleet.ProvisioningRecord) bool {
		return rep.Environment != in.Stage.Environment || rep.Kind != "configuration" || ownReport(in, rep) ||
			rep.Provider != path.Base(repo) && rep.Provider != r.Offering.Service.Offering
	})
}

// holderName is who holds rep's resource as a verdict names it: its
// service in the Stage's own namespace, else "another service", since the
// requester may not see services elsewhere.
func holderName(in PlanInput, rep fleet.ProvisioningRecord) string {
	if ns, _, _ := strings.Cut(objectOf(rep.ExternalRef), "/"); ns == in.Namespace && in.Snapshot.Services[rep.ServiceKey] != nil {
		return rep.Service
	}
	return "another service"
}

// heldOf is each of hosts that held sets at the same field.
func heldOf(hosts, held []validation.AllowedValue) []validation.AllowedValue {
	var out []validation.AllowedValue
	for _, h := range hosts {
		if slices.ContainsFunc(held, func(o validation.AllowedValue) bool {
			return slices.Equal(o.Path, h.Path) && validation.SameHost(o.Value, h.Value)
		}) {
			out = append(out, h)
		}
	}
	return out
}

// holderValues is the values the revision rep names sets for rep's
// configuration in rep's environment: from the snapshot when it carries that
// revision's bundle (the environment's file over the configuration's
// values, so a tunable host an environment sets is the one held), else as
// the holder's Pacto status records them, else the configuration's own
// values; false when none does.
// ponytail: status and contract values carry no environment file, so a
// tunable host read from them is its default: exact for every environment
// that sets none, and the http-route and grpc-route compositions refuse a
// host another route serves on the same proxy whatever the plan read.
func holderValues(in PlanInput, rep fleet.ProvisioningRecord) (map[string]any, bool) {
	if vals, ok := environmentValues(in, rep, rep.Digest); ok {
		return vals, true
	}
	if vals, ok := in.StatusValues[rep.Digest][rep.Name]; ok {
		return vals, true
	}
	if vals, ok := revisionValues(in, rep, rep.Digest); ok {
		return vals, true
	}
	// A report of a revision the snapshot does not hold is of a resource no
	// later provision changed: the service's revision here sets its values.
	for _, rev := range in.Snapshot.Revisions {
		if rev.ServiceKey == rep.ServiceKey && rev.Digest != rep.Digest {
			if vals, ok := rev.ConfigurationValues(rep.Name, rep.Environment); ok {
				return vals, true
			}
			if vals, ok := in.StatusValues[rev.Digest][rep.Name]; ok {
				return vals, true
			}
			if vals, ok := revisionValues(in, rep, rev.Digest); ok {
				return vals, true
			}
		}
	}
	return nil, false
}

// environmentValues is what rep's configuration sets in rep's environment in
// the snapshot's revision digest of rep's service, read from its bundle;
// false when the snapshot holds no such revision with its files read.
func environmentValues(in PlanInput, rep fleet.ProvisioningRecord, digest string) (map[string]any, bool) {
	for _, rev := range in.Snapshot.Revisions {
		if rev.ServiceKey == rep.ServiceKey && rev.Digest == digest {
			if vals, ok := rev.ConfigurationValues(rep.Name, rep.Environment); ok {
				return vals, true
			}
		}
	}
	return nil, false
}

// hidesHost reports whether held omits an object one of hosts lies in: the
// host the holder sets there is unknown.
func hidesHost(hosts []validation.AllowedValue, held map[string]any) bool {
	return slices.ContainsFunc(hosts, func(h validation.AllowedValue) bool {
		_, hidden := held[h.Path[0]].(omittedObject)
		return len(h.Path) > 1 && hidden
	})
}

// revisionValues is the values rep's configuration sets in the snapshot's
// revision digest of rep's service; false when the snapshot holds none.
func revisionValues(in PlanInput, rep fleet.ProvisioningRecord, digest string) (map[string]any, bool) {
	for _, rev := range in.Snapshot.Revisions {
		if rev.ServiceKey != rep.ServiceKey || rev.Digest != digest || rev.Contract == nil {
			continue
		}
		for _, c := range rev.Contract.Configurations {
			if c.Name == rep.Name {
				return c.Values, true
			}
		}
	}
	return nil, false
}

// ownReport reports whether rep is the Stage's own service's: its name, in
// the service's domain or in none.
func ownReport(in PlanInput, rep fleet.ProvisioningRecord) bool {
	// The service's own domain, from To or, as its environment retires,
	// From: a retire has no To.
	domain := contract.OCIDomain(cmp.Or(in.Spec.Params.To, in.Spec.Params.From))
	return rep.Service == in.Stage.Service.Name && (rep.Domain == "" || rep.Domain == domain)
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
