package fleet

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/externalid"
)

// routedToApprovers is how an unclaimed external system is routed: a fixed
// phrase, never a rule. The fleet cannot enumerate approvers and grants
// nothing through it.
const routedToApprovers = "routed to the installation's default approvers (routing only; it grants no right)"

// claimer is one service whose history establishes a claim on key: rev is
// its newest revision, decl the one whose declaration by established it.
type claimer struct {
	key  ExternalKey
	rev  *ContractRevision
	decl *ContractRevision
	by   string
}

// linkExternalClaims links each external system to the one service that
// claims it. A claim is established only by an accepted person declaration
// of inferredFrom external:<identity> in a revision that names the same
// service.external outside pacto-inferred: only that path ran the owner rule
// for a first owner. Later revisions of the service carry it while the
// newest keeps service.external; a newer unreadable record retracts it.
// Anything less links nothing and says why: an unverified declaration, two
// claimers, or a service.external no declaration backs (a CI publish never
// claims and never makes a claim ambiguous). Unknown is never positive.
func linkExternalClaims(snap *FleetSnapshot) {
	byKey := map[ExternalKey][]claimer{}
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		if c, ok := claimCandidate(snap, snap.Services[k]); ok {
			byKey[c.key] = append(byKey[c.key], c)
		}
	}
	q := &Query{snap: snap}
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		cs, rec := byKey[key], snap.Externals[key]
		if len(cs) > 1 {
			svcs := make([]ServiceKey, len(cs))
			for i, c := range cs {
				svcs[i] = c.rev.ServiceKey
			}
			snap.Limitations = append(snap.Limitations, Limitation{Code: LimitationInferredLinkIgnored, Source: "fleet",
				Message: "external " + string(key) + " is claimed by " + keyList(svcs) + ", so no claim counts until all but one are retracted"})
			if rec != nil {
				rec.Claimants = len(cs)
			}
			continue
		}
		if rec == nil {
			continue // no consumer and no inferred contract names it
		}
		c := cs[0]
		svc := snap.Services[c.rev.ServiceKey]
		b, _ := q.ownershipBucket(svc)
		ownerless := b == OwnershipUnowned || b == OwnershipUnknown
		rec.Claim = &ExternalClaim{Service: c.rev.ServiceKey, Ref: claimRef(c.rev), Version: c.rev.Version, By: c.by,
			DeclaredVersion: c.decl.Version, ownerless: ownerless}
		// Contested owners are reported by OWNER_CONFLICT: none is shown as the owner.
		if !ownerless && b != OwnershipConflicting {
			rec.Claim.Owner, rec.Claim.OwnerKey = svc.Owner.DisplayString(), svc.Owner.KeyString()
		}
	}
}

// externalOwnerPrefix marks an owner team that is an external system's
// vendor: owner.team external/stripe names Stripe itself.
const externalOwnerPrefix = "external/"

// linkExternalVendors links each external system to the contract whose
// owner is its vendor (owner.team external/<identity>, matched by identity
// or catalog alias), the first such service by key. The link names who runs the system; it is no claim and routes
// no review, so the claim rule above stays the only owner of an external.
func linkExternalVendors(snap *FleetSnapshot) {
	byID := map[string]*ExternalRecord{}
	for _, k := range slices.Sorted(maps.Keys(snap.Externals)) {
		rec := snap.Externals[k]
		for _, id := range append([]string{string(k)}, rec.Aliases...) {
			if _, ok := byID[id]; !ok {
				byID[id] = rec
			}
		}
	}
	for _, rk := range slices.Sorted(maps.Keys(snap.Revisions)) {
		r := snap.Revisions[rk]
		team := revisionClaim(snap, r).Team
		id, ok := strings.CutPrefix(team, externalOwnerPrefix)
		if rec := byID[id]; ok && rec != nil && (rec.Vendor == nil || r.ServiceKey < rec.Vendor.Service) {
			rec.Vendor = &ExternalVendor{Owner: team, Service: r.ServiceKey}
		}
	}
}

// claimCandidate is the claim s establishes, false when it establishes none.
// It adds the limitation that says why a claim s attempts does not count.
func claimCandidate(snap *FleetSnapshot, s *ServiceRecord) (claimer, bool) {
	newest, decl, unreadable := claimRevisions(snap, s)
	if newest == nil {
		return claimer{}, false
	}
	key, names := externalOf(newest)
	id, claims := "", false
	if decl != nil {
		id, claims = contract.InferredFromExternal(decl.Record.Declaration.InferredFrom)
	}
	switch {
	case !claims:
		if names {
			snap.Limitations = append(snap.Limitations, Limitation{Code: LimitationInferredLinkIgnored, Source: newest.Source,
				Message: string(s.Key) + " declares external " + string(key) + " without a claim: run " + claimCommand(string(key), "")})
		}
		return claimer{}, false
	case unreadable != nil && LessRevisionChrono(decl, unreadable):
		snap.Limitations = append(snap.Limitations, Limitation{Code: LimitationInferredLinkIgnored, Source: unreadable.Source,
			Message: "the newest revision " + unreadable.Service + "@" + unreadable.Version + " ships an inferred record Pacto cannot read, so the claim of " +
				string(s.Key) + " on external " + id + " is not trusted"})
		return claimer{}, false
	}
	declKey, declNames := externalOf(decl)
	if !declNames || string(declKey) != id || !names || key != declKey {
		return claimer{}, false // retracted, or a declaration that names another system (validation refuses it)
	}
	by, why := claimTrusted(decl)
	if why != "" {
		snap.Limitations = append(snap.Limitations, Limitation{Code: LimitationInferredLinkIgnored, Source: decl.Source,
			Message: string(s.Key) + " claims external " + id + ", but " + why + ", so it stays unclaimed"})
		return claimer{}, false
	}
	return claimer{key: key, rev: newest, decl: decl, by: by}, true
}

// claimRevisions is the newest revision of s, its newest declared one and
// its newest one whose inferred record Pacto cannot read; each nil when none.
func claimRevisions(snap *FleetSnapshot, s *ServiceRecord) (newest, decl, unreadable *ContractRevision) {
	newer := func(cur, rev *ContractRevision) bool { return cur == nil || LessRevisionChrono(cur, rev) }
	for _, rk := range s.Revisions {
		rev := snap.Revisions[rk]
		if newer(newest, rev) {
			newest = rev
		}
		if rev.recordUnreadable && newer(unreadable, rev) {
			unreadable = rev
		}
		if declarationOf(rev) != nil && newer(decl, rev) {
			decl = rev
		}
	}
	return newest, decl, unreadable
}

// declarationOf is rev's declared (not draft) declaration, nil when it has
// none.
func declarationOf(rev *ContractRevision) *contract.InferredDeclaration {
	if rev.Record == nil || rev.Record.Declaration == nil || rev.Record.Declaration.State != contract.DeclarationDeclared {
		return nil
	}
	return rev.Record.Declaration
}

// externalOf is the canonical identity rev's service.external names, false
// when it names none. A revision under pacto-inferred never gets here: it is
// diverted before it is a service (see divertInferredProvider).
func externalOf(rev *ContractRevision) (ExternalKey, bool) {
	if rev.Contract == nil || rev.Contract.Service.External == "" {
		return "", false
	}
	id, err := externalid.Parse(rev.Contract.Service.External)
	return ExternalKey(id), err == nil
}

// claimTrusted is the person whose declaration rev carries, or why it does
// not establish a claim: the declaration rule of a workload hand-over, never
// an operator's signature, and an owner the owner rule allowed: a refused
// or unchecked owner never claims and never makes a claim ambiguous.
func claimTrusted(rev *ContractRevision) (by, why string) {
	if operatorSigned(rev) {
		return "", "only this installation's operator signed it"
	}
	if why, fix := declarationRejected(rev); why != "" {
		return "", why + "; " + fix
	}
	switch ownerBlocked(rev) {
	case LimitationOwnerDeclarationRefused:
		return "", "the owner rule refused its owner"
	case LimitationOwnerDeclarationUnverified:
		return "", "the owner rule could not check its owner"
	}
	return rev.Record.Declaration.Asker.Subject, ""
}

// claimRef is rev as repository@digest, "" when no registry ref names it.
func claimRef(rev *ContractRevision) string {
	repo := contract.OCIRepository(rev.ResolvedRef)
	if repo == "" {
		return ""
	}
	return repo + "@" + rev.Digest
}

// ClaimedRepository is the repository of the contract that claims r, "" when
// it is unclaimed or the viewer may not read the claimer.
func (r *ExternalRecord) ClaimedRepository() string {
	if r == nil || r.Claim == nil || r.Claim.Hidden {
		return ""
	}
	repo, _, _ := strings.Cut(r.Claim.Ref, "@")
	return repo
}

// unowned reports whether r has no owner: no claim, or a claimer with no
// verified owner (computed on the full snapshot, so a hidden claimer keeps
// it).
func (r *ExternalRecord) unowned() bool { return r.Claim == nil || r.Claim.ownerless }

// claimAction is the action that claims external id, nil when id is no
// canonical identity or names other egress.
func claimAction(id string) *NextAction {
	return claimActionNamed(id, "")
}

// claimActionNamed is claimAction under service name (none: the default),
// the name a visible claim already has, so a claim again never adds a
// second claiming service.
func claimActionNamed(id, name string) *NextAction {
	if p, err := externalid.Parse(id); err != nil || string(p) != id || ExternalKey(p) == OtherEgress {
		return nil
	}
	return &NextAction{Verb: "claim", Tool: "pacto_block_plan", CLI: claimCommand(id, name)}
}

// claimCommand is the pacto block plan that claims external id under
// service name (none: the default).
func claimCommand(id, name string) string {
	subject := "service"
	if name != "" {
		subject += "/" + name
	}
	return "pacto block plan " + subject + " --start external:" + id + " --owner <team>"
}

// claimantsStep is the next step of an external system more than one
// service claims: another claim cannot settle it.
const claimantsStep = "Retract all but one claim: until then no claim counts"

// unownedExternalAttention reports one UNOWNED_EXTERNAL item per external
// system with consumers and no owner, ranked by how many services use it. It
// is routed to the installation's default approvers for routing only. An
// external is no service, so a per-service answer filters it out.
func (q *Query) unownedExternalAttention() []AttentionItem {
	var out []AttentionItem
	for _, k := range slices.Sorted(maps.Keys(q.snap.Externals)) {
		rec := q.snap.Externals[k]
		n := rec.ConsumersTotal + rec.HiddenConsumers
		if n == 0 || rec.Class == ClassOtherEgress || !rec.unowned() {
			continue
		}
		label := rec.Label + ": " + strconv.Itoa(n) + " services use it"
		if n == 1 {
			label = rec.Label + ": 1 service uses it"
		}
		reason, step, action := q.unownedWhy(k, rec)
		out = append(out, AttentionItem{
			Entity: externalEntityRef(rec), Label: label, rank: n,
			Severity: severityInfo, Code: "UNOWNED_EXTERNAL", Category: categoryUnowned,
			Summary:    "External system has no owner",
			Reason:     consumerWords(rec) + " " + rec.Label + ", and " + reason,
			NextStep:   step,
			NextAction: action,
		})
	}
	return out
}

// unownedWhy is why external k (rec) has no owner, the step that fixes it
// and that step's action. More than one claim is settled by retracting, a
// hidden claimer invites no second claim, and a visible one is claimed
// again under its own name. Incomplete sources make no claim unknown.
func (q *Query) unownedWhy(k ExternalKey, rec *ExternalRecord) (reason, step string, action *NextAction) {
	// a claim continues the contract that already stands for the system (its vendor's): one entity, one name
	id, name := string(k), standingName(q.snap, rec)
	switch c := rec.Claim; {
	case rec.Claimants > 1:
		return strconv.Itoa(rec.Claimants) + " services claim it, so no claim counts", claimantsStep, nil
	case c == nil:
		reason = "no declared contract claims it"
		if q.sourcesIncomplete() {
			reason = "no claim of it was read; some sources are incomplete, so it may be claimed"
		}
	case c.Hidden:
		return "the service that claims it has no verified owner", hiddenClaimStep, nil
	default:
		_, name = ParseServiceKey(c.Service)
		reason = "the service that claims it has no verified owner"
	}
	return reason, "Claim " + id + " for a team with " + claimCommand(id, name) + "; until then it is " + routedToApprovers, claimActionNamed(id, name)
}

// consumerWords names up to three visible consumers of rec and counts the
// rest, hidden ones without naming them: "a, b and 2 you cannot see use".
func consumerWords(rec *ExternalRecord) string {
	var names []string
	for _, c := range rec.Consumers {
		_, name := ParseServiceKey(c)
		names = append(names, name)
	}
	if len(names) > 3 {
		names = append(names[:3], strconv.Itoa(len(names)-3)+" more")
	}
	if rec.HiddenConsumers > 0 {
		names = append(names, strconv.Itoa(rec.HiddenConsumers)+" you cannot see")
	}
	verb := " use"
	if rec.ConsumersTotal+rec.HiddenConsumers == 1 {
		verb = " uses"
	}
	if len(names) < 2 {
		return strings.Join(names, "") + verb
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + verb
}

// claimReason is the explain reason of rec's claim, or of its absence;
// incomplete sources make no claim unknown.
func claimReason(rec *ExternalRecord, incomplete bool) Reason {
	switch c := rec.Claim; {
	case rec.Claimants > 1:
		return Reason{Code: ReasonExternalUnclaimed, Message: "Claimed by " + strconv.Itoa(rec.Claimants) + " services, so no claim counts until all but one are retracted"}
	case c == nil && incomplete:
		return Reason{Code: ReasonExternalUnclaimed, Message: "No claim was read, and some sources are incomplete, so it may be claimed: " + routedToApprovers}
	case c == nil:
		return Reason{Code: ReasonExternalUnclaimed, Message: "Unclaimed: " + routedToApprovers}
	case c.Hidden:
		return Reason{Code: ReasonExternalClaimed, Message: "Claimed by a service you may not read"}
	default:
		return Reason{Code: ReasonExternalClaimed, Message: "Claimed by " + string(c.Service) + " " + c.Version + " (claim established by " + c.By + " at " + c.DeclaredVersion + ")"}
	}
}

// aliasServices are the services that stand for rec: the contracts named by
// its identity or a catalog alias (stripe-api is Stripe; never an offering,
// interface or golden path of the platform's own), its vendor's
// contract (any revision whose owner is external/<identity>, so an older
// revision still resolves to it) and the contract that claims it, each with
// how it joins. Every surface that lists who calls rec reads them through
// [joinAliasDependents] and [Query.ExternalCallers], never on its own.
func aliasServices(snap *FleetSnapshot, rec *ExternalRecord) map[ServiceKey]string {
	out := map[ServiceKey]string{}
	for k, s := range snap.Services {
		if m := standsFor(rec, s); m != "" {
			out[k] = m
		}
	}
	return out
}

// standsFor is how s stands for rec (see [aliasServices]), empty when it does not.
func standsFor(rec *ExternalRecord, s *ServiceRecord) string {
	switch {
	case s.Inferred():
		return ""
	case s.Key == vendorService(rec) || s.Key == claimService(rec):
		return externalcatalog.MatchIdentity
	case s.Offering != "" || s.Canonical != "" || s.Template:
		return "" // the platform's own offering, interface or golden path is never an outside system, whatever its name
	case s.Name == string(rec.Key):
		return externalcatalog.MatchIdentity
	case slices.Contains(rec.Aliases, s.Name):
		return externalcatalog.MatchCatalogAlias
	}
	return ""
}

// markExternalServices marks every service that stands for an outside
// system (see [aliasServices]) with that system's key, the first by key when
// it stands for several. A marked service is the outside system alone
// ([ServiceRecord.listed]): no service population lists it, and its owner is
// the system's one owner record ([ExternalRecord.Owner]), so a claim,
// which publishes the claimer's contract, never adds an owned service.
func markExternalServices(snap *FleetSnapshot) {
	for _, k := range slices.Sorted(maps.Keys(snap.Externals)) {
		for svc := range aliasServices(snap, snap.Externals[k]) {
			if s := snap.Services[svc]; s.External == "" {
				s.External = k
			}
		}
	}
}

// Owner is the one owner record of an outside system: the owner key (team:<name> or dri:<name>) of
// the service whose claim counts, "" while nobody owns it (unclaimed, claimed
// by more than one service, or claimed by a service with no verified or a
// contested owner). Its vendor runs it and is no owner. Every surface that
// names who owns an outside system, or a contract that stands for one, reads
// it here.
func (r *ExternalRecord) Owner() string {
	if r == nil || r.Claim == nil {
		return ""
	}
	return r.Claim.OwnerKey
}

// standingName is the name of the contract that stands for rec, its vendor's
// first, "" when none does.
func standingName(snap *FleetSnapshot, rec *ExternalRecord) string {
	keys := slices.Sorted(maps.Keys(aliasServices(snap, rec)))
	if v := vendorService(rec); v != "" {
		keys = append([]ServiceKey{v}, keys...)
	}
	for _, k := range keys {
		if s := snap.Services[k]; s != nil {
			return s.Name
		}
	}
	return ""
}

func vendorService(rec *ExternalRecord) ServiceKey {
	if rec.Vendor == nil {
		return ""
	}
	return rec.Vendor.Service
}

func claimService(rec *ExternalRecord) ServiceKey {
	if rec.Claim == nil {
		return ""
	}
	return rec.Claim.Service
}

// joinAliasDependents counts the declared dependents of every service that
// stands for an external system (see [aliasServices]) as that system's
// consumers, each a contract source with declared provenance: one caller
// list unions what contracts declare with what sources observe or infer
// (audit R13-09: Stripe listed its inferred callers while stripe-api listed
// payments-service).
func joinAliasDependents(snap *FleetSnapshot) {
	for _, k := range slices.Sorted(maps.Keys(snap.Externals)) {
		rec := snap.Externals[k]
		for svc, match := range aliasServices(snap, rec) {
			for _, from := range snap.reverseDeps[svc] {
				if from == svc || snap.Services[from] == nil || snap.Services[from].Template {
					continue
				}
				src := aliasDependentSource(snap, from, svc, match)
				if slices.ContainsFunc(rec.Sources, func(s ExternalSource) bool { return s.Service == from && s.Index == src.Index }) {
					continue
				}
				rec.declarations[from]++
				rec.Sources = append(rec.Sources, src)
			}
		}
	}
}

// aliasDependentSource is the contract source from's declared dependency on
// svc stands for: the newest declared relationship's revision, dependency and
// required flag, and the dependency's index in that revision's contract.
func aliasDependentSource(snap *FleetSnapshot, from, svc ServiceKey, match string) ExternalSource {
	src := ExternalSource{Kind: ExternalSourceContract, Service: from, Dependency: snap.Services[svc].Name,
		Provenance: ProvenanceDeclared, Match: match}
	for i := range snap.Relationships {
		rel := &snap.Relationships[i]
		if rel.FromService == from && rel.ToService == svc && rel.Provenance == ProvenanceDeclared && !rel.tried &&
			(src.Revision == "" || LessRevisionChrono(snap.Revisions[src.Revision], snap.Revisions[rel.FromRevision])) {
			src.Revision, src.Dependency, src.Required = rel.FromRevision, rel.To, rel.Required
		}
	}
	if r := snap.Revisions[src.Revision]; r != nil && r.Contract != nil {
		src.Index = slices.IndexFunc(r.Contract.Dependencies, func(d contract.Dependency) bool { return d.Name == src.Dependency })
	}
	return src
}
