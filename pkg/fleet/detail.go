package fleet

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/readiness"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/textcap"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// This file builds the strongly typed, discriminated entity-detail model. There
// is no map[string]any: the common envelope makes the entity kind explicit and
// carries EXACTLY ONE kind-specific payload (service / revision / target / owner
// / source). Every nested collection is a bounded preview (see preview.go), and
// every finding or limitation aggregated across more than one entity carries the
// canonical reference of the entity it affects, so a consumer never sees an
// orphan finding. The whole answer is deep-cloned before return, so a caller can
// mutate it without touching the immutable snapshot or any other answer.

// OwnershipInfo is an entity's ownership summary with a BOUNDED preview of
// per-revision ownership conflicts. Conflicts is a preview (not a raw slice) so a
// service with a pathological number of differently-owned revisions can never
// produce an unbounded ownership block.
type OwnershipInfo struct {
	// Owner is the human LABEL and presentation only; Ref carries the identity. Two
	// entities showing the same Owner may belong to two different owners.
	Owner string `json:"owner,omitempty"`
	// Ref is the canonical owner page. It is absent when the declaration carries no
	// canonical identity — the contract permits an owner block of contacts alone,
	// and there is no owner page for an email address.
	Ref *EntityRef `json:"ref,omitempty"`
	// Declared separates "ownership was declared, but not under a name the product
	// can route to" from "nobody declared an owner". Without it a contacts-only
	// owner renders as Unowned, which tells an operator to go and find a team that
	// already wrote down how to reach them.
	Declared bool `json:"declared"`
	// Unknown is set only on a service: no readable contract revision and no
	// source that reads the contract its targets run, so Pacto cannot tell
	// whether an owner is declared. The fleet still counts the service as
	// unowned.
	Unknown bool `json:"unknown,omitempty"`
	// Contacts is the declared contact block, and it is present ONLY where the
	// ownership shown IS the entity's own declaration — that is, on a contract
	// revision. A service or a target shows a DERIVED owner (one revision's
	// declaration standing in for the service, or the service's standing in for the
	// target), and printing that revision's contact points beside them would present
	// one arbitrary revision's escalation route as the entity's own. Absent therefore
	// means "not carried here", never "no contacts declared"; the revision page is
	// where the declaration is inspected.
	//
	// It is contact metadata and never identity: Ref stays absent for a contacts-only
	// owner however many contact points this carries.
	Contacts  *ContactsPreview `json:"contacts,omitempty"`
	Conflicts StringsPreview   `json:"conflicts"`
	// ConflictReason says why the owners disagree, set only on a service whose
	// current claims hold more than one owner (see [conflictReason]).
	ConflictReason string `json:"conflictReason,omitempty" doc:"Why the owners disagree: targets run revisions that declare different owners, two revisions of one version do, or attested revisions were signed from different repositories. Empty when they agree"`
	// Provenance is where a service's owner comes from
	// ([ServiceRecord.OwnerProvenance]), set only on a service. A revision's
	// owner is its own declaration and a target's is derived, so neither sets it.
	Provenance string `json:"provenance,omitempty" enum:"declared,declared-via-target,attested,inferred"`
	// Source is where an attested owner was read ([ServiceRecord.OwnerSource]),
	// set only on a service whose owner is attested.
	Source string `json:"source,omitempty" doc:"Where an attested owner was read: file and line, commit and the CI identity that signed it. Empty for any other provenance"`
	// Inferred is [ServiceRecord.InferredOwner], set only on a service whose
	// owner provenance is inferred: presentation only.
	Inferred *InferredFact `json:"inferred,omitempty" doc:"The owner a source outside every contract reports, set on a service whose owner provenance is inferred"`
	// Blocked is set only on a revision whose owner the owner rule refused
	// or could not check ([ownerBlocked]), so its service does not take it.
	Blocked string `json:"blocked,omitempty" enum:"OWNER_DECLARATION_REFUSED,OWNER_DECLARATION_UNVERIFIED" doc:"Set on a revision whose owner its service does not take: OWNER_DECLARATION_REFUSED when its signer may not set it, OWNER_DECLARATION_UNVERIFIED when the owner rule could not check it. Empty when the owner counts"`
}

// RevisionIdentity describes how a revision (or a target's contract reference)
// resolved to content along the CONTENT-RETRIEVABILITY dimension only. Retrievable
// is the single content-retrievability judgement ([ContentIdentity.Retrievable])
// that Product Impact eligibility also enforces; IdentityClass carries the
// fine-grained classification (exact / missing-digest / mutable / no-ref / local /
// malformed / digest-mismatch) so a consumer can explain why content is or is not
// retrievable. This is INDEPENDENT of a target's revision-match certainty
// (TargetDetailData.LinkState): a target may be LinkState=exact with
// Retrievable=false when a runtime source knows the exact revision but Pacto cannot
// retrieve that content through a canonical ref.
type RevisionIdentity struct {
	Digest        string        `json:"digest,omitempty"`
	RequestedRef  string        `json:"requestedRef,omitempty"`
	ResolvedRef   string        `json:"resolvedRef,omitempty"`
	Retrievable   bool          `json:"retrievable"`
	IdentityClass IdentityClass `json:"identityClass" enum:"exact,missing-digest,mutable,no-ref,local,malformed,digest-mismatch"`
}

// revisionIdentity builds the identity block for a resolved reference, using the
// content-retrievability classifier so RevisionDetail and TargetDetail report the
// same Retrievable judgement Product Impact enforces.
func revisionIdentity(recordedDigest, requestedRef, resolvedRef string) RevisionIdentity {
	ei := ClassifyContentIdentity(resolvedRef, recordedDigest)
	return RevisionIdentity{
		Digest: recordedDigest, RequestedRef: requestedRef, ResolvedRef: resolvedRef,
		Retrievable: ei.Retrievable(), IdentityClass: ei.Class,
	}
}

// Observed-runtime bounds. A pathological source could put an arbitrarily large,
// arbitrarily nested map in a target's observed runtime; the product detail must
// bound the OUTPUT, the emitted key/value lengths, the recursion depth AND the
// work (no allocation or stringification proportional to the arbitrary input).
const (
	// maxRuntimeDepth caps how deep the runtime flatten descends; a composite at
	// this depth is summarized as a single short type-and-size marker (never
	// stringified whole).
	maxRuntimeDepth = 6
	// maxRuntimeValueLen caps each flattened scalar value's string length.
	maxRuntimeValueLen = 256
	// maxRuntimeKeyLen caps each flattened key/path length so long keys or deep
	// paths cannot bloat the preview.
	maxRuntimeKeyLen = 256
	// maxRuntimeScan bounds the number of facts the walk inspects, so a huge input
	// cannot make the flatten do unbounded work. Beyond it the walk stops and the
	// true total is reported as unknown.
	maxRuntimeScan = 2 * MaxDetailPreview
)

// ProductReadiness is the product-shaped readiness assessment: every useful scalar
// fact from readiness.Result plus a BOUNDED preview of the per-check results.
// readiness.Result embeds an unbounded Checks slice, so the product detail exposes
// this shape instead of the raw result.
type ProductReadiness struct {
	Score         int                    `json:"score"`
	TotalWeight   int                    `json:"totalWeight"`
	EarnedWeight  int                    `json:"earnedWeight"`
	MinScore      int                    `json:"minScore"`
	PartialCredit float64                `json:"partialCredit"`
	Expires       string                 `json:"expires,omitempty"`
	Expired       bool                   `json:"expired"`
	DaysRemaining *int                   `json:"daysRemaining,omitempty"`
	DoneCount     int                    `json:"doneCount"`
	PartialCount  int                    `json:"partialCount"`
	NotDoneCount  int                    `json:"notDoneCount"`
	DeferredCount int                    `json:"deferredCount"`
	Passing       bool                   `json:"passing"`
	Checks        ReadinessChecksPreview `json:"checks"`
}

// readinessHistory is the readiness revision log decl declares, as written,
// at most MaxDetailPreview entries, and the count of every entry when more
// were declared.
func readinessHistory(decl *contract.Readiness) ([]contract.ReadinessRevision, int) {
	if decl == nil || len(decl.History) == 0 {
		return nil, 0
	}
	h, total, trunc := boundSlice(decl.History, MaxDetailPreview)
	if !trunc {
		total = 0
	}
	return h, total
}

// productReadiness maps a raw readiness.Result to the bounded product shape,
// preserving every scalar fact and bounding the per-check list. A nil result
// (no readiness declared) yields nil.
func productReadiness(r *readiness.Result) *ProductReadiness {
	if r == nil {
		return nil
	}
	var days *int
	if r.DaysRemaining != nil {
		d := *r.DaysRemaining
		days = &d
	}
	return &ProductReadiness{
		Score: r.Score, TotalWeight: r.TotalWeight, EarnedWeight: r.EarnedWeight,
		MinScore: r.MinScore, PartialCredit: r.PartialCredit, Expires: r.Expires,
		Expired: r.Expired, DaysRemaining: days, DoneCount: r.DoneCount,
		PartialCount: r.PartialCount, NotDoneCount: r.NotDoneCount,
		DeferredCount: r.DeferredCount, Passing: r.Passing,
		Checks: readinessChecksPreview(r.Checks),
	}
}

// runtimeWalker flattens a target's observed-runtime map into a computationally
// BOUNDED RuntimePreview. Nested maps and slices are
// flattened with dotted / indexed keys; a composite at the depth limit is
// summarized with a short "{map: N keys}" / "[array: N items]" marker (never
// stringified whole); each key and value is length-capped; the walk stops after
// maxRuntimeScan inspected facts; and map keys are selected through a bounded
// buffer (keysBounded), so the flatten never allocates a slice proportional to a
// pathologically wide map. `complete` stays true only if the walk visited the whole
// structure, so the exact total is reported only when it is truthfully known.
type runtimeWalker struct {
	items    []RuntimeFact
	scanned  int
	complete bool
}

// emit records one flattened fact, length-capping its key. Exceeding
// MaxDetailPreview does not make the total unknown: the fact was still inspected.
func (w *runtimeWalker) emit(key, val string) {
	w.scanned++
	if len(w.items) < MaxDetailPreview {
		w.items = append(w.items, RuntimeFact{Key: capLen(key, maxRuntimeKeyLen), Value: val})
	}
}

// budgetExhausted reports (and records) whether the scan budget is spent.
func (w *runtimeWalker) budgetExhausted() bool {
	if w.scanned >= maxRuntimeScan {
		w.complete = false
		return true
	}
	return false
}

func (w *runtimeWalker) walk(prefix string, v any, depth int) {
	switch t := v.(type) {
	case map[string]any:
		w.walkMap(prefix, t, depth)
	case []any:
		w.walkSlice(prefix, t, depth)
	default:
		w.emit(prefix, capRuntimeValue(v))
	}
}

func (w *runtimeWalker) walkMap(prefix string, t map[string]any, depth int) {
	if len(t) == 0 {
		w.emit(prefix, "{}")
		return
	}
	if depth >= maxRuntimeDepth {
		w.emit(prefix, fmt.Sprintf("{map: %s}", words.Count(len(t), "key", "keys")))
		return
	}
	keys, all := keysBounded(t, maxRuntimeScan-w.scanned)
	if !all {
		w.complete = false
	}
	for _, k := range keys {
		if w.budgetExhausted() {
			return
		}
		w.walk(prefix+"."+k, t[k], depth+1)
	}
}

func (w *runtimeWalker) walkSlice(prefix string, t []any, depth int) {
	if len(t) == 0 {
		w.emit(prefix, "[]")
		return
	}
	if depth >= maxRuntimeDepth {
		w.emit(prefix, fmt.Sprintf("[array: %s]", words.Count(len(t), "item", "items")))
		return
	}
	for i, e := range t {
		if w.budgetExhausted() {
			return
		}
		w.walk(fmt.Sprintf("%s[%d]", prefix, i), e, depth+1)
	}
}

// runtimePreview flattens m into a bounded, deterministic RuntimePreview. See
// [runtimeWalker]. The emitted list is capped at MaxDetailPreview, and Total is set
// only when the whole structure was visited within bounds.
func runtimePreview(m map[string]any) RuntimePreview {
	// The top level is driven directly (not via walkMap) so root keys are not
	// prefixed with a leading ".".
	w := &runtimeWalker{complete: true}
	keys, all := keysBounded(m, maxRuntimeScan)
	if !all {
		w.complete = false
	}
	for _, k := range keys {
		if w.budgetExhausted() {
			break
		}
		w.walk(k, m[k], 1)
	}
	rp := RuntimePreview{Count: len(w.items), Scanned: w.scanned, Items: append([]RuntimeFact{}, w.items...)}
	rp.Truncated = len(w.items) < w.scanned || !w.complete
	if w.complete {
		total := w.scanned
		rp.Total = &total
	}
	return rp
}

// capRuntimeValue stringifies a SCALAR runtime value and caps its length so one
// huge scalar cannot bloat the preview. Composites are summarized by the walk and
// never reach this function, so it never stringifies a whole nested structure.
func capRuntimeValue(v any) string { return capLen(fmt.Sprint(v), maxRuntimeValueLen) }

// capLen truncates s to at most max runes, appending an ellipsis when truncated.
func capLen(s string, max int) string { return textcap.Runes(s, max, "…") }

// keysBounded returns up to limit lexicographically-smallest keys of m in sorted
// order and whether ALL of m's keys fit (len(m) <= limit). It allocates O(limit),
// never O(len(m)), so flattening a pathologically wide runtime map does not build a
// key slice proportional to that width. It visits every key once to select the
// smallest deterministically.
//
// This runs ONLY at Build time (the single documented unbounded-source pass over an
// untrusted source map), never at query time: the product query reads the
// precomputed bounded RuntimePreview, so no request ever pays this cost. Selecting
// the globally-smallest keys of an unordered map inherently inspects every key; the
// bound belongs at the source boundary, not in a clever query-time selection.
//
// ponytail: O(len(m)*limit) time worst case (keys arriving in descending order) and
// O(limit) space, both paid once at Build. Switch to a heap if a real Build-time
// workload ever makes the time cost show up.
func keysBounded[V any](m map[string]V, limit int) (keys []string, all bool) {
	if limit <= 0 {
		return nil, len(m) == 0
	}
	if len(m) <= limit {
		keys = make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys, true
	}
	buf := make([]string, 0, limit)
	for k := range m {
		i := sort.SearchStrings(buf, k)
		switch {
		case len(buf) < limit:
			buf = append(buf, "")
			copy(buf[i+1:], buf[i:])
			buf[i] = k
		case i < limit: // k is smaller than the current largest kept key
			copy(buf[i+1:], buf[i:limit-1])
			buf[i] = k
		}
	}
	return buf, false
}

// ServiceDetailData is the service-kind payload: aggregate ownership, bounded
// previews of revisions / deployments / dependencies / dependents /
// relationships, and findings, evidence and limitations aggregated across the
// service's targets (each attributed to the affected target).
type ServiceDetailData struct {
	Domain    string         `json:"domain,omitempty"`
	Ownership *OwnershipInfo `json:"ownership,omitempty"`
	// InferredBusinessDomain is [ServiceRecord.InferredBusinessDomain], set
	// only when the service declares no business domain: presentation only.
	InferredBusinessDomain *InferredFact `json:"inferredBusinessDomain,omitempty" doc:"A business domain a source outside every contract reports, set only when the service declares none. Never a domain"`
	// OwnerRevision is the newest revision that declares an owner, the one the
	// service owner is taken from and where its contacts are shown. Nil when no
	// revision declares one (the owner, if any, comes from a target).
	OwnerRevision *EntityRef `json:"ownerRevision,omitempty"`
	// Lifecycle is the service lifecycle (pactoVersion 2.4) the newest readable
	// revision declares; nil when it declares none.
	Lifecycle *contract.InterfaceLifecycle `json:"lifecycle,omitempty"`
	// External is [ServiceRecord.External]: the outside system this contract
	// stands for, whose page and owner record it is (RC84).
	External ExternalKey `json:"external,omitempty" doc:"The outside system this contract stands for: its page and its one owner record are that system's, never a service's"`
	// Capabilities are the distinct capability types the service's readable
	// revisions declare.
	Capabilities StringsPreview `json:"capabilities"`
	// Sources are the sources that contributed a revision or a target of the
	// service, each with its health.
	Sources RefPreview `json:"sources"`
	// UnresolvedDependencies are the declared dependencies no service in the
	// fleet resolves, external ones included, one row per ref. Together with
	// Dependencies and HiddenDependencies they add up to
	// Summary.DeclaredDependencies.
	UnresolvedDependencies UnresolvedDependenciesPreview `json:"unresolvedDependencies"`
	// ConsumedOfferings are the platform offerings the service consumes: its
	// declared dependencies and references that resolve to a provider.
	ConsumedOfferings OfferingUsesPreview `json:"consumedOfferings"`
	// InferredOfferings are suggestions, never declared consumption: an external or
	// unresolved dependency whose name equals an offering or a provider's name.
	InferredOfferings []InferredOffering `json:"inferredOfferings"`
	// CurrentRevision is the newest revision in use (see [LessRevisionChrono]),
	// else the newest known one; nil when the service has no revision.
	// Policies and Configurations are what it declares, with local schema
	// content read when the detail is requested.
	CurrentRevision *EntityRef `json:"currentRevision,omitempty"`
	// PublishedRevision is the newest revision published, a preview's
	// aside, whether or not anything runs it yet: the service page builds
	// its sections from it and shows the versions that run (Deployments)
	// next to it, so a version newer than what runs reads "published, not
	// delivered yet". nil when the service has no revision.
	PublishedRevision *EntityRef            `json:"publishedRevision,omitempty"`
	Policies          PoliciesPreview       `json:"policies"`
	Configurations    ConfigurationsPreview `json:"configurations"`
	// InferredFields is what Pacto inferred for the current revision and the
	// revision does not declare, from its pacto.inferred.yaml.
	InferredFields InferredPreview `json:"inferredFields"`
	// ContractCompleteness is the service's contract checklist; nil for a golden
	// path or an inferred service.
	ContractCompleteness *ServiceCompleteness `json:"contractCompleteness,omitempty"`
	// Contribution is the producer's record of a service only contributions
	// describe; nil for any other service.
	Contribution *ServiceContribution `json:"contribution,omitempty"`
	// Summary aggregates the COMPLETE target/revision/edge populations. The
	// previews below are bounded, so a consumer that needs a proportion or a total
	// must read it here and never count preview Items.
	Summary   ServiceSummary `json:"summary"`
	Revisions RefPreview     `json:"revisions"`
	// ActiveRevisions is the subset of Revisions at least one target is linked to
	// (exact or inferred): the revisions actually in use, as opposed to every
	// revision the fleet has ever seen.
	ActiveRevisions RefPreview `json:"activeRevisions"`
	// Signatures is the bundle signature check of each revision in use, newest
	// first.
	Signatures   RevisionSignaturesPreview `json:"signatures"`
	Deployments  RefPreview                `json:"deployments"`
	Placement    PlacementPreview          `json:"placement" doc:"Each environment the service's current revision declares or its targets report, with what is declared, observed and inferred about it. Listed alphabetically, never a promotion order"`
	Dependencies RefPreview                `json:"dependencies"`
	Dependents   RefPreview                `json:"dependents"`
	// Changes reads the restricted revisions only.
	Changes ChangeHistoryPreview `json:"changes" doc:"Every declared change across the service's revisions, in version order (declared; times only from signed delivery records)"`
	// HiddenDependencies and HiddenDependents count the services, or callers
	// with no contract, that the caller's permissions hide (see ServiceRecord),
	// never named.
	HiddenDependencies int `json:"hiddenDependencies"`
	HiddenProviders    int `json:"hiddenProviders" doc:"At least this many resources this service uses come from providers you may not see; counted from your own contract and reports, never named"`
	// HiddenDependents is always served, 0 when nothing is hidden, so a reader never stands in a count of its own for it
	HiddenDependents int `json:"hiddenDependents" doc:"The callers of this service your permissions hide, never named; 0 when none is hidden"`
	// DependentsStatus tallies every visible dependent by its status, over the
	// complete population, never the bounded Dependents preview. Hidden
	// dependents are counted in HiddenDependents only.
	DependentsStatus ComplianceTally `json:"dependentsStatus"`
	// ReferencedBy names the services whose revisions declare a configuration or
	// policy REFERENCE to this service. A reference is not a dependency, so these
	// services are absent from Dependents and from graph traversal; a shared
	// configuration or policy service would otherwise never list its consumers.
	ReferencedBy RefPreview `json:"referencedBy"`
	// RoutesBehind are the configurations that send to this service through
	// a use: on a gateway service, each route of a service's newest
	// contract that names it as its gateway.
	RoutesBehind []RouteBehind `json:"routesBehind,omitempty" doc:"Each configuration of a service's newest contract that sends to this service through a use: on a gateway service, the routes that name it as their gateway"`
	// SendsHere are the services whose newest revision uses this one, with
	// the environment, cluster, tenant and admitted state of each.
	// Parts is how the configurations of the newest revision fold under
	// their heads, and the required needs left empty.
	Parts         *ServiceParts                `json:"parts,omitempty" doc:"How the configurations of the newest revision fold, as every drawing says it: each head with its parts, each part two heads share and each required need left empty"`
	SendsHere     []UseConsumer                `json:"sendsHere,omitempty" doc:"Each service whose newest revision uses this one through a use, with the environment and cluster it runs in, the tenant its allow entry maps it to and whether it is admitted (absent when unknown)"`
	Relationships RelationshipsPreview         `json:"relationships"`
	Findings      AttributedFindingsPreview    `json:"findings"`
	Evidence      EvidencePreview              `json:"evidence"`
	Limitations   AttributedLimitationsPreview `json:"limitations"`
	// Template is set when the service is a golden path: what it names and
	// requires, the services created from it and how to create one.
	Template *TemplateDetail `json:"template,omitempty"`
	// Origin is the golden path the newest readable revision declares it was
	// created from, as declared.
	Origin *OriginDetail `json:"origin,omitempty"`
	// Creation is the creation checklist derived for a service with an origin:
	// each step is done only on evidence the fleet holds.
	Creation []CreationStep `json:"creation,omitempty"`
	// Workload, Calls and CallsObserved are set on an inferred service only.
	Workload       *InferredWorkload `json:"workload,omitempty"`
	Calls          RefPreview        `json:"calls" doc:"The declared services this inferred service was seen calling (observed, from uncontracted callers)"`
	CallsObserved  bool              `json:"callsObserved" doc:"True when an available source that reports observed calls covers this service's cluster; an empty calls list then means none were seen"`
	Replaces       []Replacement     `json:"replaces,omitempty" doc:"The inferred services this service replaced, at most 200"`
	ReplacesTotal  int               `json:"replacesTotal,omitempty" doc:"How many inferred services this service replaced"`
	ReplacesHidden int               `json:"replacesHidden" doc:"Replacements of this service whose workload you may not see"`
	// NextAction is set on an inferred service: declare its workload.
	NextAction *NextAction `json:"nextAction,omitempty" doc:"The next step for an inferred service: declare a contract for its workload"`
	// Fields is the service's field provenance, as in [ServiceView].
	Fields *FieldsPreview `json:"fields,omitempty" doc:"Where each field of the current revision comes from: declared, accepted, attested or inferred"`
	// Security is the service's vulnerability state; nil when no source read
	// evidence for any of its revisions.
	Security *ServiceSecurity `json:"security,omitempty" doc:"Each running revision's vulnerability state, the worst first, and the newest revision's. Absent when no source read vulnerability evidence for the service"`
}

// TemplateDetail is what a golden path offers to a person creating a service
// from it, read from its newest readable revision.
type TemplateDetail struct {
	// Plugins are the generate plugins the golden path names, bounded by the
	// schema's limit of 32.
	Plugins []contract.TemplatePlugin `json:"plugins"`
	// Requirements are the offerings and providers the golden path consumes:
	// every resolved dependency and reference, a provider with no offering
	// included. UnresolvedRequirements are those no service resolves.
	Requirements           OfferingUsesPreview           `json:"requirements"`
	UnresolvedRequirements UnresolvedDependenciesPreview `json:"unresolvedRequirements"`
	// HiddenRequirements counts the services the golden path requires that
	// the caller's permissions hide, never naming them.
	HiddenRequirements int `json:"hiddenRequirements"`
	// CreatedServices are the services whose origin resolves to the golden
	// path; HiddenCreatedServices counts those the caller's permissions hide.
	CreatedServices       RefPreview `json:"createdServices"`
	HiddenCreatedServices int        `json:"hiddenCreatedServices"`
	// ByRevision counts the created services the view shows per revision
	// they came from, oldest version first.
	ByRevision []RevisionUsage `json:"byRevision,omitempty" doc:"The created services this view shows per golden path revision they came from, oldest version first"`
	// CreatedBehind is, by the key of each CreatedServices item, how far
	// that service is behind the newest revision: only items that are
	// behind, so it is bounded by the preview.
	// Rows are what the golden path needs and the services created from it,
	// in the words its card and page say (templateRows).
	Rows          []string                 `json:"rows,omitempty" doc:"What it needs and the services created from it, in the words its card and page say"`
	CreatedBehind map[string]*OriginBehind `json:"createdBehind,omitempty" doc:"Behind: the created services of this preview that came from an older golden path revision than the newest in the view, by service key, each with the version it came from and the upgrade command"`
	// Signature is the newest revision's signature check, nil when no source
	// that read it checks signatures (not checked). SignatureNote says what a
	// check proves: the signer is the one the golden path's own contract
	// declares.
	Signature     *BundleSignature `json:"signature,omitempty"`
	SignatureNote string           `json:"signatureNote"`
	// Instantiate is the command that creates a service from the exact bytes
	// shown; nil when no digest-pinned reference exists, with InstantiateReason.
	Instantiate       *TemplateInstantiation `json:"instantiate,omitempty"`
	InstantiateReason string                 `json:"instantiateReason,omitempty"`
	Provenance        string                 `json:"provenance" enum:"declared"`
	// NoReadiness says the newest revision declares no readiness checks, so
	// a service created from it starts without any.
	NoReadiness bool `json:"noReadiness,omitempty" doc:"The newest revision declares no readiness checks: services created from it start without any"`
	// Ladder is the ladder the newest revision assigns its new services,
	// and Skeletons the languages a service may start from (2.6).
	Ladder    string                      `json:"ladder,omitempty" doc:"The ladder the services created from the golden path follow"`
	Skeletons []contract.TemplateSkeleton `json:"skeletons,omitempty" doc:"The languages a service created from the golden path may start from: pacto init --from --language picks one"`
}

// TemplateInstantiation is how to create a service from a golden path: the
// pinned reference, the CLI command and the MCP call.
type TemplateInstantiation struct {
	Ref string `json:"ref"`
	CLI string `json:"cli"`
	MCP string `json:"mcp"`
}

// OriginDetail is the declared origin of a service: the golden path reference
// and content digest its contract records, resolved to the golden path and
// revision with that digest, or the Reason it does not resolve.
type OriginDetail struct {
	Ref        string     `json:"ref"`
	Digest     string     `json:"digest"`
	Provenance string     `json:"provenance" enum:"declared"`
	GoldenPath *EntityRef `json:"goldenPath,omitempty"`
	Revision   *EntityRef `json:"revision,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	// Behind is set when a newer revision of the golden path is in the view.
	Behind *OriginBehind `json:"behind,omitempty" doc:"Set when the golden path has a newer revision in this view than the one the service came from: an info finding, never a compliance failure"`
}

// OriginBehind says a service came from an older revision of its golden
// path than the newest one in the view: the version it came from, the
// newest and the command that plans the upgrade.
type OriginBehind struct {
	Version string `json:"version"`
	Newest  string `json:"newest"`
	Upgrade string `json:"upgrade"`
}

// RevisionUsage is how many services in the view came from one revision
// of a golden path.
type RevisionUsage struct {
	Version  string `json:"version"`
	Services int    `json:"services"`
}

// InferredField is one value a local read implied or the bundle's
// pacto.inferred.yaml records rather than read from the contract, with where it
// came from: a "<path>:<line>" in the bundle, a "repository:<path>:<line>"
// in the repository outside it (a CODEOWNERS file), "directory <name>" or
// "this CLI".
type InferredField struct {
	Field      string `json:"field"`
	Value      string `json:"value"`
	Source     string `json:"source"`
	Confidence string `json:"confidence,omitempty" enum:"likely,possible" doc:"How sure the inference is, set for a field of the inferred record: likely when a file states it, possible when only a convention suggests it"`
	Class      string `json:"class,omitempty" enum:"ownerFile" doc:"ownerFile: read from CODEOWNERS or catalog-info.yaml; not verified unless attested; never clears a gate"`
	// Attested is set on a revision's ownerFile service.owner row when its
	// signature attests that owner ([AttestedOwner]).
	Attested bool     `json:"attested,omitempty" doc:"Set on the ownerFile service.owner row of a revision whose signature attests it: read at the commit an accepted CI identity signed. It still never clears a gate"`
	Outranks []string `json:"outranks,omitempty" doc:"Lower-ranked sources that gave the same field, at most MaxOutranks"`
	// OutranksTotal counts every outranked source when Outranks was bounded.
	OutranksTotal int    `json:"outranksTotal,omitempty" doc:"Every lower-ranked source, set when outranks lists only the first MaxOutranks"`
	Provenance    string `json:"provenance" enum:"inferred"`
	// AsOf, Completeness and Proposed are set on a cluster fact of a signed
	// declaration only.
	AsOf         string `json:"asOf,omitempty" doc:"When the cluster fact was read (RFC 3339 UTC)"`
	Completeness string `json:"completeness,omitempty" enum:"complete,partial" doc:"partial when a node, pod or supporting source went unobserved"`
	Proposed     string `json:"proposed,omitempty" doc:"A semver range proposed for a dependency's compatibility, never declared"`
}

// markAttested sets Attested on rev's ownerFile service.owner row when rev's
// signature attests that owner.
func markAttested(fields []InferredField, rev *ContractRevision) []InferredField {
	if _, _, _, ok := AttestedOwner(rev); ok {
		for i, f := range fields {
			fields[i].Attested = f.Field == "service.owner" && f.Class == contract.InferredClassOwnerFile
		}
	}
	return fields
}

// MaxInferredFields bounds the inferred fields a service or revision detail
// lists, and MaxOutranks the outranked sources each lists.
const (
	MaxInferredFields = 50
	MaxOutranks       = 10
)

// InferredPreview is a bounded list of inferred fields. Unreadable says the
// revision ships an inferred record Pacto could not read, so the empty list
// means unknown, never "nothing inferred".
type InferredPreview struct {
	Items      []InferredField `json:"items"`
	Count      int             `json:"count"`
	Total      int             `json:"total"`
	Truncated  bool            `json:"truncated"`
	Unreadable bool            `json:"unreadable,omitempty" doc:"The revision ships a pacto.inferred.yaml Pacto could not read or verify"`
}

// inferredFields is what a local read implied (508-S1) followed by the
// record's fields, sorted by field then source, at most MaxInferredFields,
// with the total of both.
func inferredFields(inf []contract.Inferred, rec *contract.InferredRecord) ([]InferredField, int) {
	all := slices.Clone(inf)
	if rec != nil {
		fields := slices.Clone(rec.Fields)
		slices.SortFunc(fields, func(a, b contract.Inferred) int {
			return cmp.Or(strings.Compare(a.Field, b.Field), strings.Compare(a.Source, b.Source))
		})
		all = append(all, fields...)
	}
	all, total, _ := boundSlice(all, MaxInferredFields)
	var out []InferredField
	for _, i := range all {
		f := InferredField{Field: i.Field, Value: i.Value, Source: i.Source, Confidence: i.Confidence,
			Class: i.Class, Outranks: slices.Clone(i.Outranks), Provenance: ProvenanceInferred,
			AsOf: i.AsOf, Completeness: i.Completeness, Proposed: i.Proposed}
		if len(f.Outranks) > MaxOutranks {
			f.OutranksTotal, f.Outranks = len(f.Outranks), f.Outranks[:MaxOutranks]
		}
		out = append(out, f)
	}
	return out, total
}

// MaxDiscoveryFindings bounds the discovery findings a revision detail lists.
const MaxDiscoveryFindings = 20

// DiscoveryFindingsPreview is a bounded list of what discovery recognized in
// the revision's folder but could not read, from its pacto.inferred.yaml.
// Truncated says discovery stopped early, so every inferred field is partial;
// its finding comes first.
type DiscoveryFindingsPreview struct {
	Items     []contract.InferredFinding `json:"items"`
	Total     int                        `json:"total"`
	Truncated bool                       `json:"truncated,omitempty" doc:"Discovery stopped after its file bound, so what it read is partial"`
}

// discoveryFindings is the preview of rec's findings: the record keeps the
// truncation finding first, and Total counts the findings it dropped too.
func discoveryFindings(rec *contract.InferredRecord) DiscoveryFindingsPreview {
	p := DiscoveryFindingsPreview{Items: []contract.InferredFinding{}}
	if rec == nil {
		return p
	}
	p.Items, _, _ = boundSlice(rec.Findings, MaxDiscoveryFindings)
	p.Total = len(rec.Findings) + rec.FindingsDropped
	p.Truncated = slices.ContainsFunc(rec.Findings, func(f contract.InferredFinding) bool { return f.Code == contract.InferredFindingTruncated })
	return p
}

// inferredPreview is the service detail's preview of cur's inferred fields,
// read from the SNAPSHOT record: cur may be a clone, which carries no Record.
func (q *Query) inferredPreview(cur *ContractRevision) InferredPreview {
	p := InferredPreview{Items: []InferredField{}}
	if cur == nil {
		return p
	}
	rev := q.snap.Revisions[cur.Key]
	items, total := inferredFields(nil, rev.Record)
	items = markAttested(items, rev)
	p.Items = append(p.Items, items...)
	p.Count, p.Total, p.Truncated, p.Unreadable = len(items), total, total > len(items), rev.recordUnreadable
	return p
}

// MaxBreaks bounds the announced break rows of a revision detail.
const MaxBreaks = 20

// BreakItem is one consumer an announced break names, with the break's reason
// and expiry. Service is set when the fleet holds a service of that name.
type BreakItem struct {
	Consumer string     `json:"consumer"`
	Service  *EntityRef `json:"service,omitempty"`
	Reason   string     `json:"reason"`
	Expires  string     `json:"expires,omitempty"`
}

// BreaksPreview is a bounded preview of the consumers a revision's announced
// breaks name. Total counts every named consumer; Hidden counts those the
// caller's permissions hide, which are never named and never in Items.
type BreaksPreview struct {
	Total     int         `json:"total"`
	Count     int         `json:"count"`
	Truncated bool        `json:"truncated"`
	Hidden    int         `json:"hidden"`
	Items     []BreakItem `json:"items"`
}

// breaksPreview is one row per consumer rev's breaks name, resolved in the
// revision's domain.
func (q *Query) breaksPreview(rev *ContractRevision) BreaksPreview {
	var p BreaksPreview
	var rows []BreakItem
	for _, b := range rev.Contract.Breaks {
		for _, name := range b.Consumers {
			p.Total++
			if q.snap.hiddenServices[NewServiceKeyDomain(rev.Domain, name)] {
				p.Hidden++
				continue
			}
			row := BreakItem{Consumer: name, Reason: b.Reason, Expires: b.Expires}
			if k := lookupServiceInDomain(q.snap, rev.Domain, name); k != "" {
				row.Service = new(serviceEntityRef(q.snap.Services[k]))
			}
			rows = append(rows, row)
		}
	}
	p.Items, _, p.Truncated = boundSlice(rows, MaxBreaks)
	p.Count = len(p.Items)
	return p
}

// RevisionDetailData is the revision-kind payload: parent service, immutable
// identity/content and provenance, validation, readiness, the DECLARED
// interfaces/configurations/policies/capabilities/state/workload themselves
// (bounded, not merely counted), bounded tools/skills/docs, exact/inferred
// targets, and the previous/next known revisions of the same logical service.
type RevisionDetailData struct {
	Service      EntityRef `json:"service"`
	Version      string    `json:"version,omitempty"`
	PactoVersion string    `json:"pactoVersion,omitempty"`
	// PactoVersionCurrent and PactoVersionUnknown compare the declared
	// pactoVersion with the versions the answering Pacto knows, so two Pactos
	// of different releases can answer differently.
	PactoVersionCurrent string `json:"pactoVersionCurrent,omitempty" doc:"The latest pactoVersion known to the Pacto that served this answer, set when this revision declares an older or unknown one"`
	PactoVersionUnknown bool   `json:"pactoVersionUnknown,omitempty" doc:"The revision declares a pactoVersion the Pacto that served this answer does not know"`
	MigratedFrom        string `json:"migratedFrom,omitempty" doc:"Inferred: the pactoVersion the authored pacto.yaml declared before pacto ci published it as pactoVersion, read from the bundle's pacto.inferred.yaml"`
	// Inferred lists what a local read implied rather than read from the
	// contract (an absent pactoVersion, an inferred service.name), then the
	// fields of the bundle's pacto.inferred.yaml, each with its source, at most
	// MaxInferredFields; InferredTotal counts them all.
	Inferred      []InferredField `json:"inferred,omitempty"`
	InferredTotal int             `json:"inferredTotal,omitempty"`
	// InferredUnreadable says the revision ships an inferred record Pacto could
	// not read or verify, so its inferred fields are unknown.
	InferredUnreadable bool `json:"inferredUnreadable,omitempty" doc:"The revision ships a pacto.inferred.yaml Pacto could not read or verify"`
	// InferredCoverage, InferredHidden and Declaration are set when the
	// revision is a declaration: how completely each cluster source was read,
	// what the read and this view left out, and who declared it.
	InferredCoverage []InferredCoverageRow `json:"inferredCoverage,omitempty"`
	InferredHidden   *InferredHiddenCounts `json:"inferredHidden,omitempty"`
	Declaration      *DeclarationView      `json:"declaration,omitempty"`
	// DiscoveryFindings is what discovery recognized in the folder but could
	// not read, at most MaxDiscoveryFindings.
	DiscoveryFindings DiscoveryFindingsPreview `json:"discoveryFindings"`
	// Lifecycle is the service lifecycle (pactoVersion 2.4) the revision declares.
	Lifecycle  *contract.InterfaceLifecycle `json:"lifecycle,omitempty"`
	Identity   RevisionIdentity             `json:"identity"`
	Provenance RevisionProvenance           `json:"provenance"`
	Valid      bool                         `json:"valid"`
	Readiness  *ProductReadiness            `json:"readiness,omitempty"`
	// ReadinessHistory is the revision log the contract declares for its
	// readiness assessment, at most MaxDetailPreview entries;
	// ReadinessHistoryTotal counts every entry when more were declared.
	ReadinessHistory      []contract.ReadinessRevision `json:"readinessHistory,omitempty"`
	ReadinessHistoryTotal int                          `json:"readinessHistoryTotal,omitempty"`
	Validation            FindingsPreview              `json:"validation"`
	// Stages is how each stage of the validation run ended, in run order. Empty
	// when the contract document was never validated.
	Stages []ValidationStage `json:"stages"`
	// Environments is each declared environment and the check of its values.
	Environments EnvironmentsPreview `json:"environments"`
	Interfaces   InterfacesPreview   `json:"interfaces"`
	// Breaks is the deliberate breaking changes the revision announces
	// (pactoVersion 2.5), one row per named consumer.
	Breaks         BreaksPreview         `json:"breaks"`
	Configurations ConfigurationsPreview `json:"configurations"`
	Policies       PoliciesPreview       `json:"policies"`
	Capabilities   CapabilitiesPreview   `json:"capabilities"`
	Workload       string                `json:"workload,omitempty"`
	State          *StateSummary         `json:"state,omitempty"`
	Dependencies   RelationshipsPreview  `json:"dependencies"`
	// UnresolvedDependencies are the dependencies this revision declares that no
	// visible service resolves, external ones included; HiddenDependencies counts
	// those the viewer may not see, never naming them.
	UnresolvedDependencies UnresolvedDependenciesPreview `json:"unresolvedDependencies"`
	HiddenDependencies     int                           `json:"hiddenDependencies"`
	Tools                  ToolsPreview                  `json:"tools"`
	Skills                 StringsPreview                `json:"skills"`
	Docs                   DocsPreview                   `json:"docs"`
	// SBOM is the bounded summary of the revision's software inventory, absent when
	// the bundle ships none (or ships one that could not be parsed — see the
	// snapshot limitations, which distinguish the two).
	SBOM *SBOMSummary `json:"sbom,omitempty"`
	// Metadata is the contract's declared free-form metadata, bounded at Build.
	Metadata RuntimePreview `json:"metadata"`
	// Extensions is the contract's free-form extensions map, flattened and
	// bounded like Metadata.
	Extensions RuntimePreview `json:"extensions"`
	// Publish and Checks are what the contract declares for publishing and the
	// test or eval suites it ships (pactoVersion 2.1), as declared.
	Publish         *contract.Publish `json:"publish,omitempty"`
	Checks          []contract.Check  `json:"checks,omitempty"`
	ExactTargets    RefPreview        `json:"exactTargets"`
	InferredTargets RefPreview        `json:"inferredTargets"`
	Previous        *EntityRef        `json:"previous,omitempty"`
	Next            *EntityRef        `json:"next,omitempty"`
	// Position is this revision's place among its service's Revisions, newest
	// first (1 is the newest), in the order Previous and Next walk. Current
	// says it is the service's current revision: the newest one a target runs,
	// else the newest known (ServiceDetailData.CurrentRevision).
	Position  int  `json:"position"`
	Revisions int  `json:"revisions"`
	Current   bool `json:"current,omitempty"`
	// CurrentRevision names the service's current revision when this one is not it.
	CurrentRevision *EntityRef `json:"currentRevision,omitempty"`
	// ContractCompleteness is this revision's contract checklist, the same
	// computation the service page shows for its current revision.
	ContractCompleteness *ServiceCompleteness `json:"contractCompleteness,omitempty"`
	// ServiceTargets counts every visible target of the service, so the exact
	// and inferred targets read as this revision's share of them.
	ServiceTargets int `json:"serviceTargets"`
	// EvidenceSources names up to MaxEvidenceSources of the sources that
	// contributed this revision or a target linked to it, least healthy first;
	// EvidenceSourceCounts tallies every one of them by health.
	EvidenceSources      RefPreview         `json:"evidenceSources"`
	EvidenceSourceCounts SourceCounts       `json:"evidenceSourceCounts"`
	Ownership            *OwnershipInfo     `json:"ownership,omitempty"`
	Limitations          LimitationsPreview `json:"limitations"`
}

// MaxEvidenceSources bounds RevisionDetailData.EvidenceSources.
const MaxEvidenceSources = 3

// TargetDetailData is the target-kind payload: the logical service and linked
// revision, the exact/inferred/ambiguous/unresolved link state, compliance,
// coverage, findings, observed runtime, contributing sources, the target's own
// contract identity, evidence/reconciliation timestamps, and stale/quarantined
// state.
type TargetDetailData struct {
	Service         EntityRef       `json:"service"`
	Revision        *EntityRef      `json:"revision,omitempty"`
	LinkState       string          `json:"linkState" enum:"exact,inferred,ambiguous,unresolved"`
	Scope           string          `json:"scope,omitempty"`
	ReportedBy      string          `json:"reportedBy,omitempty" doc:"The producer that reported this target through an Evidence Server"`
	Kind            string          `json:"kind,omitempty"`
	Compliance      string          `json:"compliance" enum:"Compliant,NonCompliant,Unknown,Warning,Invalid,Reference,NotEvaluated"`
	Coverage        *Coverage       `json:"coverage,omitempty"`
	Findings        FindingsPreview `json:"findings"`
	ObservedRuntime RuntimePreview  `json:"observedRuntime"`
	// Labels is the observed workload metadata the runtime source reported for THIS
	// target (namespace labels, selectors, annotations a source chose to surface).
	// It is target-scoped observation, unlike ServiceRelationships below.
	Labels RuntimePreview `json:"labels"`
	// Readiness is the readiness result a runtime source reported for this target,
	// present only when a source actually supplies one. A declared readiness gate
	// lives on the Revision; this is the observed counterpart and is absent — not
	// zero — when unobserved.
	Readiness *ProductReadiness `json:"readiness,omitempty"`
	// ServiceRelationships is the dependency neighbourhood of this target's LOGICAL
	// SERVICE. The snapshot attributes declared and observed edges to a service,
	// never to an individual target, so this is service-scoped context shown in the
	// target's frame: it is NOT evidence that this particular target made those
	// calls. It is named for its real scope so a consumer cannot present it as
	// target-scoped observation.
	ServiceRelationships RelationshipsPreview `json:"serviceRelationships"`
	Sources              StringsPreview       `json:"sources"`
	Source               string               `json:"source,omitempty"`
	Identity             RevisionIdentity     `json:"identity"`
	EvidenceAt           *time.Time           `json:"evidenceAt,omitempty"`
	ReconciledAt         *time.Time           `json:"reconciledAt,omitempty"`
	Stale                bool                 `json:"stale"`
	Quarantined          bool                 `json:"quarantined,omitempty"`
	Ownership            *OwnershipInfo       `json:"ownership,omitempty"`
	Limitations          LimitationsPreview   `json:"limitations"`
	Environment          TargetEnvironment    `json:"environment"`
	// Cluster is the cluster that reported this target and ClusterRelation how
	// (see [TargetRecord.ClusterRelation]); both absent when no source named one.
	Cluster         *Cluster `json:"cluster,omitempty" doc:"The cluster that reported this target, with how its name was found and who reported the name; absent when no source reported one"`
	ClusterRelation string   `json:"clusterRelation,omitempty" enum:"runs-in,reported-through" doc:"runs-in when a Kubernetes source read the target in this cluster; reported-through when the cluster only reported or accepted it (evidence, target-state files)"`
	// Link is set when the operator linked this workload to a published
	// contract with no Pacto (see [TargetRecord.Link]).
	Link *ObservedLink `json:"link,omitempty" doc:"Set when the target is a workload the operator linked to a published contract with no Pacto."`
}

// TargetEnvironment is the environment a target runs in, read from the
// TargetEnvironmentLabel, and whether the revision it runs declares it. An empty
// Name means unknown. Declared is unknown whenever Pacto cannot tell, with Reason
// saying why; Check is the declared environment's values check.
type TargetEnvironment struct {
	Name     string             `json:"name,omitempty"`
	Declared string             `json:"declared" enum:"declared,not-declared,unknown"`
	Reason   string             `json:"reason,omitempty"`
	Check    *EnvironmentResult `json:"check,omitempty"`
}

// targetEnvironmentName is the environment a target runs in, and whether its
// sources disagree on the label (then the name is empty).
func targetEnvironmentName(t *TargetRecord) (name string, conflict bool) {
	return t.Environment, t.environmentConflict
}

// targetEnvironment says where a target runs and whether its linked revision
// declares that environment.
func (q *Query) targetEnvironment(t *TargetRecord) TargetEnvironment {
	name, conflict := targetEnvironmentName(t)
	rev := q.snap.Revisions[t.ContractRevision]
	switch {
	case conflict:
		return TargetEnvironment{Declared: "unknown", Reason: "Sources disagree on this target's environment label."}
	case name == "":
		return TargetEnvironment{Declared: "unknown", Reason: "No source reports this target's environment. Pacto reads it from the " + TargetEnvironmentLabel + " label."}
	case rev == nil:
		return TargetEnvironment{Name: name, Declared: "unknown", Reason: "Pacto cannot tell which revision runs here, so it cannot check the environment against a contract."}
	}
	for _, e := range MarkExpired(rev.Environments, q.snap.GeneratedAt) {
		if e.Name == name {
			return TargetEnvironment{Name: name, Declared: "declared", Check: &e}
		}
	}
	return TargetEnvironment{Name: name, Declared: "not-declared", Reason: "Revision " + revisionEntityRef(rev).Label + " does not declare environment " + name + "."}
}

// OwnerDetailData is the owner-kind payload: the complete owner-scoped aggregate,
// bounded previews of the owner's services, revisions and deployments, and a
// bounded attention preview.
type OwnerDetailData struct {
	// Summary covers the owner's COMPLETE populations. The previews beside it are
	// capped, so an owner-scoped proportion must be drawn from here: counting the
	// previews would turn "the first 200 targets" into "this owner's estate".
	Summary     OwnerSummary     `json:"summary"`
	Services    RefPreview       `json:"services"`
	Revisions   RefPreview       `json:"revisions"`
	Deployments RefPreview       `json:"deployments"`
	Attention   AttentionPreview `json:"attention"`
}

// DomainDetailData is the domain-kind payload: the estate of the services whose
// business domain this is (see ServiceRecord.BusinessDomain). Summary.Revisions
// counts those services' revisions, whatever domain each one declared.
type DomainDetailData struct {
	Summary     OwnerSummary     `json:"summary"`
	Ownership   OwnershipTally   `json:"ownership"`
	Services    RefPreview       `json:"services"`
	Owners      RefPreview       `json:"owners"`
	Deployments RefPreview       `json:"deployments"`
	Attention   AttentionPreview `json:"attention"`
	Relations   DomainRelations  `json:"relations" doc:"Which domains it serves and relies on, and which teams carry it"`
}

// OfferingUse is one service consuming a provider of a platform offering, by a
// declared dependency or a configuration or policy reference. Compatibility and
// RangeStatus are the relationship's own, merged over the consumer's revisions:
// Compatibility is empty and RangeStatus unknown when they disagree.
type OfferingUse struct {
	Offering      string    `json:"offering"`
	Consumer      EntityRef `json:"consumer"`
	Provider      EntityRef `json:"provider"`
	Via           string    `json:"via" enum:"dependency,configuration_reference,policy_reference"`
	Compatibility string    `json:"compatibility,omitempty"`
	RangeStatus   string    `json:"rangeStatus,omitempty" enum:"satisfied,unsatisfied,unknown"`
	// RangeReason is the relationship's own, empty when the revisions give
	// different ones.
	RangeReason string `json:"rangeReason,omitempty" enum:"INFERRED_PROVIDER" doc:"Why rangeStatus is unknown: INFERRED_PROVIDER, the provider is an inferred contract"`
	// ProviderLifecycle is the provider's service lifecycle as the newest
	// consumer revision's relationship reaches it.
	ProviderLifecycle *contract.InterfaceLifecycle `json:"providerLifecycle,omitempty"`
	// SuccessorRange says whether Compatibility accepts the successor
	// ProviderLifecycle declares; unknown when the successor does not resolve or
	// the use has no single range. Set only with ProviderLifecycle.
	SuccessorRange string `json:"successorRange,omitempty" enum:"satisfied,unsatisfied,unknown"`
	// SupportedRange says whether Compatibility accepts the provider's newest
	// revision that declares no lifecycle; absent when it has none. Set only
	// with ProviderLifecycle.
	SupportedRange string `json:"supportedRange,omitempty" enum:"satisfied,unsatisfied,unknown"`
	// Provisioning is what providers report about the resource this use asked
	// for, one status per environment (see [ProvisioningStatus]); Unknown when
	// no provider has reported. A policy reference provisions nothing and
	// carries none.
	Provisioning []ProvisioningStatus `json:"provisioning,omitempty"`
	// ProviderOwner is who owns the provider, as its offering page names it.
	// Set only on the service page.
	ProviderOwner *OwnershipInfo `json:"providerOwner,omitempty"`
	// ProviderAvailability is whether the provider answers where it runs (see
	// [Availability]). Set only on the service page.
	ProviderAvailability *Availability `json:"providerAvailability,omitempty"`
	// Requested is what the consumer revision the use's provisioning is about
	// (the newest with a reference to the provider, named by each entry's
	// ConsumerRevision) declares for the provider's configuration, one entry
	// per configuration reference. Set only on a configuration_reference row of
	// the service page.
	Requested []RequestedConfiguration `json:"requested,omitempty"`
	// RequestedTruncated says Requested was joined from a truncated
	// configurations preview, so an entry may be missing.
	RequestedTruncated bool `json:"requestedTruncated,omitempty"`
	// Consumption is what Pacto knows about the usage and cost of the resource
	// this use asked for. A policy reference provisions nothing and carries none.
	Consumption []ResourceConsumption `json:"consumption,omitempty"`
}

// RequestedConfiguration is one configuration a consumer declares for a
// provider: the request values, as the contract states them.
type RequestedConfiguration struct {
	// Entry is the consumer's configuration entry name.
	Entry string `json:"entry"`
	// Configuration is the provider configuration the entry selects, when it
	// names one.
	Configuration string `json:"configuration,omitempty"`
	// Revision is the provider revision the reference resolves to.
	Revision *EntityRef `json:"revision,omitempty"`
	// ConsumerRevision is the consumer revision that declares the values. It
	// need not be the service's current revision.
	ConsumerRevision *EntityRef `json:"consumerRevision,omitempty"`
	// Values is the bounded flattening of the declared values.
	Values     RuntimePreview `json:"values"`
	Provenance string         `json:"provenance" enum:"declared"`
}

// ResourceConsumption is what Pacto knows about the usage and cost of one
// resource in one environment, joined from provider usage reports at query
// time. State is reported only for a signed, fresh, non-conflicting report
// about the use's consumer revision (the newest with an edge to the provider,
// named by Revision), and only then does Figures carry
// numbers. Otherwise it is unknown, with the reason and the newest report's
// figures in Reported, or not-reported when no provider reports usage there.
// Entry names the consumer entry when the use has more than one. Conflict
// lists the producers whose current reports disagree.
type ResourceConsumption struct {
	Environment   string        `json:"environment,omitempty"`
	Entry         string        `json:"entry,omitempty"`
	State         string        `json:"state" enum:"reported,unknown,not-reported"`
	Provenance    string        `json:"provenance" enum:"observed"`
	Reason        string        `json:"reason,omitempty"`
	Figures       *UsageFigures `json:"figures,omitempty"`
	Reported      *UsageFigures `json:"reported,omitempty"`
	Provider      string        `json:"provider,omitempty"`
	ExternalRef   string        `json:"externalRef,omitempty"`
	Producer      string        `json:"producer,omitempty"`
	ProducerKeyID string        `json:"producerKeyId,omitempty"`
	Source        string        `json:"source,omitempty"`
	Verified      bool          `json:"verified,omitempty"`
	AsOf          *time.Time    `json:"asOf,omitempty"`
	Stale         bool          `json:"stale,omitempty"`
	Conflict      []string      `json:"conflict,omitempty"`
	// Revision is the consumer revision the newest report is about.
	Revision *EntityRef `json:"revision,omitempty"`
}

// UsageFigures is what a provider reported: metrics and a cost. Pacto never
// sums or converts them.
type UsageFigures struct {
	Metrics []evidence.UsageMetric `json:"metrics,omitempty"`
	Cost    *evidence.UsageCost    `json:"cost,omitempty"`
}

// OfferingUsesPreview is a bounded preview of offering uses. Range, Phases and
// Failed are tallied over EVERY use, never the bounded Items, so a figure can
// draw proportions from them.
type OfferingUsesPreview struct {
	// Total counts the rows: one per consumer, provider and relationship
	// type, so a service that uses two providers or uses one two ways
	// counts more than once.
	Total int `json:"total" doc:"The rows: one per consumer, provider and relationship type. Count services with services"`
	// Services counts the distinct consumer services over every row: the
	// one count of who uses the offering.
	Services  int           `json:"services" doc:"The distinct services that use the offering, over every row: the count 'Used by' and 'N services request it' read"`
	Count     int           `json:"count"`
	Truncated bool          `json:"truncated"`
	Items     []OfferingUse `json:"items"`
	// Range counts the uses by RangeStatus; a use with no range check counts
	// as None. Its fields sum to Total.
	Range RangeTally `json:"range"`
	// Phases counts the provisioning statuses of every use (one per
	// environment and entry) by phase. A policy reference provisions nothing
	// and adds none, so the fields sum to the requests, not to Total.
	Phases PhaseTally `json:"phases"`
	// PhaseConsumers counts the distinct consumers with at least one status in
	// each phase: the total of the list a phase filter returns. A consumer
	// with statuses in two phases counts in both. Its ReadyUnsigned counts
	// the consumers in Ready none of whose Ready statuses is signed.
	PhaseConsumers PhaseTally `json:"phaseConsumers"`
	// Failed names up to MaxFailedConsumers of the distinct consumers with a
	// Failed status, by key; its Total counts them all.
	Failed RefPreview `json:"failed"`
}

// RangeTally counts offering uses by whether the provider version satisfies
// the declared range.
type RangeTally struct {
	Satisfied   int `json:"satisfied"`
	Unsatisfied int `json:"unsatisfied"`
	Unknown     int `json:"unknown"`
	None        int `json:"none"`
}

// PhaseTally counts provisioning statuses by phase. Unknown means no provider
// reported a phase Pacto can trust (see [ProvisioningStatus]).
type PhaseTally struct {
	Requested    int `json:"requested"`
	Provisioning int `json:"provisioning"`
	Ready        int `json:"ready"`
	Failed       int `json:"failed"`
	Deleting     int `json:"deleting"`
	Unknown      int `json:"unknown"`
	// ReadyUnsigned is the part of Ready reported through an unsigned file;
	// in PhaseConsumers, the consumers in Ready whose every Ready status is
	// unsigned.
	ReadyUnsigned int `json:"readyUnsigned" doc:"Ready statuses reported through an unsigned file, a subset of Ready; only a signed Ready reads positive. In phaseConsumers, the consumers whose every Ready status is unsigned"`
}

// MaxFailedConsumers bounds OfferingUsesPreview.Failed.
const MaxFailedConsumers = 3

func offeringUsesPreview(uses []OfferingUse) OfferingUsesPreview {
	it, total, trunc := boundSlice(uses, MaxDetailPreview)
	out := OfferingUsesPreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
	failed := map[string]EntityRef{}
	inPhase, services := map[string]bool{}, map[string]bool{}
	for _, u := range uses {
		services[u.Consumer.Key] = true
		switch u.RangeStatus {
		case RangeSatisfied:
			out.Range.Satisfied++
		case RangeUnsatisfied:
			out.Range.Unsatisfied++
		case RangeUnknown:
			out.Range.Unknown++
		default:
			out.Range.None++
		}
		for _, st := range u.Provisioning {
			out.Phases.addStatus(st)
			if id := phaseBucket(st.Phase) + "\x00" + u.Consumer.Key; !inPhase[id] {
				inPhase[id] = true
				out.PhaseConsumers.add(st.Phase)
			}
			if st.Phase == string(evidence.PhaseFailed) {
				failed[u.Consumer.Key] = u.Consumer
			}
		}
	}
	out.Services = len(services)
	out.PhaseConsumers.ReadyUnsigned = readyUnsignedConsumers(uses)
	refs := make([]EntityRef, 0, len(failed))
	for _, k := range slices.Sorted(maps.Keys(failed)) {
		refs = append(refs, failed[k])
	}
	shown, n, more := boundSlice(refs, MaxFailedConsumers)
	out.Failed = RefPreview{Total: n, Count: len(shown), Truncated: more, Items: shown}
	return out
}

// readyUnsignedConsumers counts the distinct consumers of uses with a Ready
// status none of whose Ready statuses is signed.
func readyUnsignedConsumers(uses []OfferingUse) int {
	signed := map[string]bool{}
	for _, u := range uses {
		for _, st := range u.Provisioning {
			if phaseBucket(st.Phase) == PhaseBucketReady {
				signed[u.Consumer.Key] = signed[u.Consumer.Key] || st.Verified
			}
		}
	}
	n := 0
	for _, s := range signed {
		if !s {
			n++
		}
	}
	return n
}

// addStatus counts st by phase, and apart in ReadyUnsigned when it is a Ready
// that is not signed.
func (t *PhaseTally) addStatus(st ProvisioningStatus) {
	t.add(st.Phase)
	if phaseBucket(st.Phase) == PhaseBucketReady && !st.Verified {
		t.ReadyUnsigned++
	}
}

func (t *PhaseTally) add(phase string) {
	switch phaseBucket(phase) {
	case PhaseBucketRequested:
		t.Requested++
	case PhaseBucketProvisioning:
		t.Provisioning++
	case PhaseBucketReady:
		t.Ready++
	case PhaseBucketFailed:
		t.Failed++
	case PhaseBucketDeleting:
		t.Deleting++
	default:
		t.Unknown++
	}
}

// Provisioning phase buckets: the [PhaseTally] fields, and the values the
// entity Phase filter takes.
const (
	PhaseBucketRequested    = "requested"
	PhaseBucketProvisioning = "provisioning"
	PhaseBucketReady        = "ready"
	PhaseBucketFailed       = "failed"
	PhaseBucketDeleting     = "deleting"
	PhaseBucketUnknown      = "unknown"
)

// PhaseBuckets lists the provisioning phase buckets in track order.
func PhaseBuckets() []string {
	return []string{PhaseBucketRequested, PhaseBucketProvisioning, PhaseBucketReady, PhaseBucketFailed, PhaseBucketDeleting, PhaseBucketUnknown}
}

// phaseBucket is the bucket a reported phase counts in: a phase Pacto does
// not know, or none, is unknown.
func phaseBucket(phase string) string {
	switch p := evidence.ProvisionPhase(phase); p {
	case evidence.PhaseRequested, evidence.PhaseProvisioning, evidence.PhaseReady, evidence.PhaseFailed, evidence.PhaseDeleting:
		return strings.ToLower(string(p))
	default:
		return PhaseBucketUnknown
	}
}

func validPhaseBucket(s string) bool { return slices.Contains(PhaseBuckets(), s) }

// ConsumeSnippet is what a service adds to its contract to consume a provider
// of a platform offering: the contract entries, and the YAML rendered from them
// once so every surface shows the same text. Dependency, Configuration and
// Policy say which blocks YAML holds.
type ConsumeSnippet struct {
	Ref           string         `json:"ref"`
	Compatibility string         `json:"compatibility,omitempty"`
	Dependency    bool           `json:"dependency"`
	Configuration bool           `json:"configuration"`
	Policy        bool           `json:"policy"`
	Entries       ConsumeEntries `json:"entries"`
	YAML          string         `json:"yaml"`
	// ExposeUI is "Expose the UI" when a configuration declares a ui block.
	ExposeUI *ConsumeUIExposure `json:"exposeUI,omitempty"`
}

// ConsumeEntries are the contract entries of a consume snippet, one field per
// block its YAML holds.
type ConsumeEntries struct {
	Dependency     *contract.Dependency   `json:"dependency,omitempty"`
	Configurations []ConsumeConfiguration `json:"configurations,omitempty"`
	Policy         *contract.Policy       `json:"policy,omitempty"`
}

// ConsumeConfiguration is a configuration entry of a consume snippet.
// MissingValues names the required properties of the provider's schema that
// no candidate value satisfies: the consumer sets them before the entry
// validates.
type ConsumeConfiguration struct {
	contract.Configuration
	MissingValues []string `json:"missingValues,omitempty"`
}

// InferredOffering suggests the offering an external or unresolved dependency
// may be: its name equals the offering (offering-name) or the name of a service
// that provides it (provider-name, with Provider set).
type InferredOffering struct {
	// Ref is the UnresolvedDependency.Ref it was matched from.
	Ref      string     `json:"ref"`
	Offering EntityRef  `json:"offering"`
	Provider *EntityRef `json:"provider,omitempty"`
	Reason   string     `json:"reason" enum:"offering-name,provider-name"`
}

// OfferingProvider is one service providing a platform offering: who owns it,
// its versions, what its current revision declares and how to consume it.
// Consume is nil when the provider has no OCI reference to consume.
type OfferingProvider struct {
	Service         EntityRef      `json:"service"`
	Ownership       *OwnershipInfo `json:"ownership,omitempty"`
	Summary         string         `json:"summary,omitempty"`
	CurrentRevision *EntityRef     `json:"currentRevision,omitempty"`
	// Lifecycle is the service lifecycle CurrentRevision declares.
	Lifecycle *contract.InterfaceLifecycle `json:"lifecycle,omitempty"`
	// Versions lists the provider's versions, newest first, with the lifecycle
	// each declares and whether a target runs it.
	Versions       ProviderVersionsPreview `json:"versions"`
	Interfaces     InterfacesPreview       `json:"interfaces"`
	Configurations ConfigurationsPreview   `json:"configurations"`
	Policies       PoliciesPreview         `json:"policies"`
	Consume        *ConsumeSnippet         `json:"consume,omitempty"`
	// OfferingProvenance says where this provider's membership in the offering
	// comes from: declared by its contract or observed from its targets.
	OfferingProvenance string `json:"offeringProvenance" enum:"declared,observed"`
	// Availability is whether this provider answers, per environment, derived
	// from its observed targets and its consumers' reports.
	Availability Availability `json:"availability"`
	// Successor is the successor Lifecycle declares and the revision it
	// resolves to.
	Successor *SuccessorInfo `json:"successor,omitempty"`
	// LatestSupported is the newest readable revision that declares no
	// lifecycle.
	LatestSupported *EntityRef `json:"latestSupported,omitempty"`
	// Drift is the provider's [ServiceRecord.OfferingDrift].
	Drift *OfferingDrift `json:"drift,omitempty" doc:"When the provider was accepted from an inferred offering: whether its source changed since"`
	// Signature and Publisher are CurrentRevision's signature check and who
	// signed it (see [PublisherLabel]); nil and empty without a current revision.
	Signature *BundleSignature `json:"signature,omitempty" doc:"The signature check of the provider's current revision: who signed it, whether an installation rule, pin or policy accepted it"`
	Publisher string           `json:"publisher,omitempty" doc:"Who signed the provider's current revision: a GitHub owner, an email, key:<fingerprint>, unsigned or not checked. Never says whether it is accepted"`
	// Import is CurrentRevision's import record (see [BundleProvenance.Import]).
	Import *BlockImport `json:"import,omitempty" doc:"When the provider's current revision is a building block imported from another installation: where from, the publisher's suite verdict and the local one"`
}

// OfferingProvidersPreview is a bounded preview of offering providers.
type OfferingProvidersPreview struct {
	Total     int                `json:"total"`
	Count     int                `json:"count"`
	Truncated bool               `json:"truncated"`
	Items     []OfferingProvider `json:"items"`
}

// MaxOfferingProviders bounds OfferingDetailData.Providers.
const MaxOfferingProviders = 25

// OfferingDetailData is the offering-kind payload: the services that provide a
// platform offering (see ServiceRecord.Offering) and the services that consume
// them.
type OfferingDetailData struct {
	Providers OfferingProvidersPreview `json:"providers"`
	Consumers OfferingUsesPreview      `json:"consumers"`
	// UsedBy counts the distinct services that declare a use of a provider,
	// by the rule the catalog row's consumers counts them: one service with
	// several use rows (a dependency and a configuration) counts once.
	UsedBy int `json:"usedBy" doc:"The distinct services that declare a use of the offering, the count its catalog row shows; a service with several uses counts once"`
	// HiddenConsumers counts the distinct services the caller's permissions hide
	// that depend on or reference a provider of the offering. They are never
	// named. Zero outside a restricted answer.
	HiddenConsumers int `json:"hiddenConsumers"`
	// Availability is the offering's availability: per environment, the best
	// state of its providers, over every provider (not only those listed).
	Availability Availability `json:"availability"`
	// HiddenProviders counts the providers the caller's permissions hide. They
	// are never named. Zero outside a restricted answer.
	HiddenProviders int `json:"hiddenProviders"`
	// ObservedConsumers lists the services and uncontracted callers seen
	// calling a provider at runtime that declare no use of any provider.
	ObservedConsumers ObservedConsumersPreview `json:"observedConsumers"`
	// HiddenObservedConsumers counts the observed callers the caller's
	// permissions hide that HiddenConsumers does not already count. They are
	// never named.
	HiddenObservedConsumers int `json:"hiddenObservedConsumers"`
	// UnresolvedUses counts the declared references that may name a provider
	// of the offering but did not resolve.
	UnresolvedUses UnresolvedUses `json:"unresolvedUses"`
	// Adapters names the adapters whose current reports speak for the
	// offering's requests, or whose newest report does where none is current,
	// from the same statuses Consumers shows.
	Adapters OfferingAdaptersPreview `json:"adapters"`
	// Targets are the targets of an environment offering and the state of
	// the ProviderConfig each maps to; absent for any other offering and for
	// one whose targets need no ProviderConfig.
	Targets *OfferingTargets `json:"targets,omitempty" doc:"The targets of an environment offering, each with the state of the ProviderConfig it maps to; absent when its targets need no ProviderConfig or it produces no cluster"`
	// Resources are the instances of the platform API the offering is
	// backed by (Crossplane XRs and claims of its XRD), observed in the
	// clusters, each with the services that read its connection Secret.
	Resources OfferingResourcesPreview `json:"resources"`
}

// UnresolvedUses counts consumers' declared references that may name a
// provider of an offering but did not resolve (see [UnresolvedRefCount]).
type UnresolvedUses struct {
	Count      int    `json:"count" doc:"Consumers' declared dependency, configuration or policy references that may name a provider of this offering but did not resolve, each consumer counted once per reference type and repository. Hidden consumers and providers are counted, never named"`
	Reason     string `json:"reason,omitempty" doc:"Why such a reference does not resolve"`
	Provenance string `json:"provenance" enum:"inferred" doc:"The match is inferred from the reference's repository or name"`
}

// LimitationOfferingUsesUnresolved marks an offering answer whose consumers
// may omit uses: declared references that may name a provider did not resolve.
const LimitationOfferingUsesUnresolved = "OFFERING_USES_UNRESOLVED"

// unresolvedUsesReason is every way a declared reference fails to resolve.
const unresolvedUsesReason = "the reference is not digest-pinned or locked, is ambiguous, has a conflicting lock, resolves to a bundle this snapshot does not hold or matches no fleet service, so Pacto cannot tell which provider revision it asks for"

// offeringUnresolvedUses counts the unresolved declared references that may
// name one of providers of offering, with the limitation that makes the
// answer partial when there is any.
func (q *Query) offeringUnresolvedUses(offering string, providers []EntityRef) (UnresolvedUses, []Limitation) {
	keys := make([]ServiceKey, len(providers))
	for i, p := range providers {
		keys[i] = ServiceKey(p.Key)
	}
	// A restricted view still matches the hidden providers, so the count never
	// drops because the viewer cannot see one; only the count leaves.
	// both indexes are built once per query: an offering page reads its own providers' revisions and the parsed
	// unresolved references, never every revision and every relationship again
	m := providerMatchOf(q.Memo("fleet.revisionsByService", func() any { return revisionsByService(q.snap) }).(map[ServiceKey][]*ContractRevision), keys)
	h := q.snap.hiddenProviderMatch[offering]
	maps.Copy(m.repos, h.repos)
	maps.Copy(m.names, h.names)
	u := UnresolvedUses{Count: countUnresolved(q.Memo("fleet.unresolvedRefs", func() any { return unresolvedRefsOf(q.snap) }).([]unresolvedRef), m, []string{RelationshipDependency, RelationshipConfigRef, RelationshipPolicyRef}), Provenance: ProvenanceInferred}
	if u.Count == 0 {
		return u, nil
	}
	u.Reason = unresolvedUsesReason
	return u, []Limitation{{Code: LimitationOfferingUsesUnresolved, Message: strconv.Itoa(u.Count) + " declared references may name a provider of " + offering +
		" but did not resolve: " + unresolvedUsesReason}}
}

// SourceContribution counts the DISTINCT product entities attributable to one
// source, per kind, over the COMPLETE attributable population — never over the
// bounded [SourceDetailData.Entities] preview.
//
// It is a different measurement from the raw record counts beside it
// ([SourceDetailData.RevisionCount] / [SourceDetailData.TargetCount]) and the two
// legitimately disagree, so they are reported separately rather than reconciled:
//
//   - Records are per source, per RAW RECORD: a revision two sources both reported
//     is one record in each of their counts, and a source that reported the same
//     revision twice counted it twice.
//   - Contribution is per DISTINCT ENTITY: those two sources contribute one shared
//     revision entity each, and the repeat contributes one.
//   - Services are DERIVED, never reported: no source sends a service record, and a
//     service is attributable to every source that reported one of its revisions or
//     one of its targets. So Services is nonzero for a source whose record counts
//     are entirely revisions, and the same service is attributable to several
//     sources at once.
//
// Sum(Services, Revisions, Targets) is exactly [SourceDetailData.Entities].Total.
// The source entity ITSELF is not attributable to itself and is not counted here;
// [Query.Entities] with a source filter does include it, because that filter answers
// "what does this source scope contain", not "what did it contribute".
type SourceContribution struct {
	Services  int `json:"services"`
	Revisions int `json:"revisions"`
	Targets   int `json:"targets"`
}

// SourceDetailData is the source-kind payload: kind, health, sync/observation
// timestamps, raw record counts, the per-kind contributed-entity breakdown, a
// bounded preview of those entities, the sanitized source error, and the source's
// own limitations.
type SourceDetailData struct {
	Kind               string     `json:"kind,omitempty"`
	Health             string     `json:"health" enum:"available,partial,stale,unavailable"`
	LastSuccessfulSync *time.Time `json:"lastSuccessfulSync,omitempty"`
	ObservedAt         *time.Time `json:"observedAt,omitempty"`
	// RevisionCount and TargetCount are RAW RECORDS this source supplied, counted as
	// ingested — see [SourceContribution] for why they are not the contributed-entity
	// totals and must not be presented as them.
	RevisionCount int                `json:"revisionCount"`
	TargetCount   int                `json:"targetCount"`
	Contributed   SourceContribution `json:"contributed"`
	Entities      RefPreview         `json:"entities"`
	Error         *SourceError       `json:"error,omitempty"`
	Limitations   LimitationsPreview `json:"limitations"`
}

// EntityDetail is the common, versioned, discriminated envelope for any entity's
// full detail. Entity.Kind is the discriminator; EXACTLY ONE
// of Service/Revision/Target/Owner/Source is populated. Actions lists the
// available semantic actions route-neutrally (the transport maps them to hrefs).
type EntityDetail struct {
	Meta     ProductMeta         `json:"meta"`
	Entity   EntityRef           `json:"entity"`
	Status   string              `json:"status,omitempty"`
	Service  *ServiceDetailData  `json:"service,omitempty"`
	Revision *RevisionDetailData `json:"revision,omitempty"`
	Target   *TargetDetailData   `json:"target,omitempty"`
	Owner    *OwnerDetailData    `json:"owner,omitempty"`
	Source   *SourceDetailData   `json:"source,omitempty"`
	Domain   *DomainDetailData   `json:"domain,omitempty"`
	Offering *OfferingDetailData `json:"offering,omitempty"`
	External *ExternalDetailData `json:"external,omitempty"`
	// Repository is set on a repository's detail.
	Repository *RepositoryDetail `json:"repository,omitempty"`
	// Environment is set for an environment.
	Environment *EnvironmentDetailData `json:"environment,omitempty"`
	Actions     []string               `json:"actions,omitempty"`
	// ReplacedFrom is set when a service was asked for by the key of an
	// inferred service it replaced.
	ReplacedFrom *Replacement `json:"replacedFrom,omitempty" doc:"Set when the service was asked for by the key of an inferred service it replaced: that replacement"`
	// EntityStatus is the entity's one status strip (see [Query.StatusOf]).
	EntityStatus *EntityStatus `json:"entityStatus,omitempty" doc:"The five-part status strip: contract valid, runtime conforms, dependencies fit, health and ready for production, with the worst part's reason. Absent for a source and an external system"`
}

// EntityDetail returns the unified detail envelope for one entity, deep-cloned so
// the caller can mutate it freely. Supported kinds: service, revision, target,
// owner, source, domain, offering, external, repository, environment,
// interface and adapter.
func (q *Query) EntityDetail(kind EntityKind, key string) (*EntityDetail, error) {
	// one detail per entity per query: a page reads it and its facts (pkg/facts offering.runsIn, ...) read it again,
	// so an offering card built its detail twice (the offerings route at x100)
	type answer struct {
		d   *EntityDetail
		err error
	}
	a := q.Memo("fleet.entityDetail\x00"+string(kind)+"\x00"+key, func() any {
		d, err := q.entityDetail(kind, key)
		if err != nil {
			return answer{nil, err}
		}
		d.EntityStatus = q.StatusOf(d.Entity.Kind, d.Entity.Key)
		return answer{jsonClone(d), nil}
	}).(answer)
	if a.err != nil {
		return nil, a.err
	}
	// One deep copy per answer severs every alias into the snapshot and the
	// memo: a caller may mutate any nested map, slice or pointer without
	// touching the snapshot or a later answer (requirement: product-query
	// immutability).
	return jsonClone(a.d), nil
}

func (q *Query) entityDetail(kind EntityKind, key string) (*EntityDetail, error) {
	switch kind {
	case KindService:
		return q.serviceDetail(key)
	case KindRevision:
		return q.revisionDetail(key)
	case KindTarget:
		return q.targetDetail(key)
	case KindOwner:
		return q.ownerDetail(key)
	case KindSource:
		return q.sourceDetail(key)
	case KindDomain:
		return q.domainDetail(key)
	case KindOffering:
		return q.offeringDetail(key)
	case KindExternal:
		return q.externalDetail(key)
	case KindRepository:
		return q.repositoryDetail(key)
	case KindEnvironment:
		return q.environmentDetail(key)
	case KindInterface, KindAdapter:
		return q.canonicalDetail(kind, key)
	default:
		return nil, &InvalidQueryError{Field: "kind", Value: string(kind), Reason: "not a known entity kind"}
	}
}

func allViews() []KnowledgeView { return []KnowledgeView{ViewExpected, ViewObserved, ViewDifferences} }

func (q *Query) serviceDetail(key string) (*EntityDetail, error) {
	view, err := q.GetService(key)
	if err != nil {
		return nil, err
	}
	s := view.Service
	if s.inferredWorkload() {
		return q.inferredServiceDetail(s), nil
	}
	summary, inUse := q.serviceSummary(view)
	var active []*ContractRevision
	for _, r := range view.Revisions {
		if inUse[r.Key] {
			active = append(active, r)
		}
	}
	self := serviceEntityRef(s)
	ownership := serviceOwnership(q.snap, s)
	ownership.Unknown = !ownership.Declared && s.External == "" && q.ownershipUnknown(s)
	nb, nbErr := q.Neighborhood(NeighborhoodQuery{Kind: KindService, Key: string(s.Key), Direction: DirectionBoth, Views: allViews()})
	rels, nbLims := serviceRelationships(nb, nbErr, self)
	cur := newestInUse(active, view.Revisions)
	current, cfgs, pols := q.currentRevisionContent(cur)
	unresolved := unresolvedDependencyItems(self, view.Dependencies)
	consumed, conflicts := q.offeringUses(func(*ServiceRecord) bool { return true }, s.Key)
	q.attachProviderFacts(consumed)
	q.attachRequested(consumed, cur, cfgs)
	data := &ServiceDetailData{
		Domain:                 s.Domain,
		External:               s.External,
		Ownership:              ownership,
		InferredBusinessDomain: inferredBusinessDomain(s),
		OwnerRevision:          q.ownerRevision(s),
		Lifecycle:              serviceLifecycle(newestReadable(view.Revisions)),
		Capabilities:           stringsPreview(slices.DeleteFunc(q.serviceCapabilities(s), func(c string) bool { return c == "" })),
		Sources:                refPreview(q.serviceSources(view)),
		UnresolvedDependencies: unresolved,
		ConsumedOfferings:      offeringUsesPreview(consumed),
		InferredOfferings:      q.inferredOfferings(unresolved.Items),
		CurrentRevision:        current,
		PublishedRevision:      publishedRevisionRef(view.Revisions),
		Policies:               pols,
		Configurations:         cfgs,
		InferredFields:         q.inferredPreview(cur),
		ContractCompleteness:   q.serviceCompleteness(s),
		Contribution:           s.Contribution,
		Summary:                summary,
		// Newest first, in revision chronology: a version list ordered by content
		// digest is unreadable as history.
		Revisions:          refPreview(chronologicalRevisionRefs(view.Revisions)),
		ActiveRevisions:    refPreview(chronologicalRevisionRefs(active)),
		Signatures:         revisionSignatures(active),
		Deployments:        refPreview(runningTargetRefs(withoutPreviewTargets(view.Targets), view.Revisions)),
		Placement:          q.placement(s.Key, view.Targets, cur, ownership, consumed),
		Changes:            q.serviceChanges(s),
		Dependencies:       refPreview(q.dependencyRefs(view.Dependencies)),
		Dependents:         refPreview(q.serviceKeyRefs(view.Dependents)),
		HiddenDependencies: s.HiddenDependencies,
		HiddenProviders:    q.hiddenResourceProviders(s.Key),
		HiddenDependents:   s.HiddenDependents,
		RoutesBehind:       routesBehind(q, s),
		SendsHere:          q.useConsumersOf(s),
		Parts:              serviceStack(servicePartsOf(q.snap, NewestRevision(q.snap, s, func(r *ContractRevision) bool { return r.Contract != nil })), consumed, cfgs.Items),
		DependentsStatus:   q.statusTally(view.Dependents),
		ReferencedBy:       refPreview(q.referencingServices(s.Key)),
		Findings:           attributedTargetFindingsPreview(view.Targets),
		Evidence:           evidencePreview(evidenceForTargets(view.Targets)),
		Relationships:      rels,
		Limitations:        serviceLimitations(nbLims, view.Targets),
		Template:           q.templateDetail(s),
		Origin:             q.originDetail(s),
		Creation:           q.creationChecklist(s, view, consumed),
		Calls:              refPreview(nil),
		Replaces:           view.Replaces,
		ReplacesTotal:      view.ReplacesTotal,
		ReplacesHidden:     view.ReplacesHidden,
		Fields:             view.Fields,
		Security:           q.serviceSecurity(view.Revisions, active),
	}
	actions := []string{"open-graph", "compare", "impact"}
	if s.Contribution != nil {
		// A contribution has no contract to compare or change; a verified
		// inferred offering may be accepted as a declared one.
		actions = actions[:1]
		if s.Offering != "" && s.Contribution.KeyID != "" {
			actions = append(actions, ActionAcceptOffering)
		}
	}
	return &EntityDetail{
		Meta: q.productMetaWith(conflicts), Entity: self, Status: s.Status,
		Service: data, Actions: actions, ReplacedFrom: view.ReplacedFrom,
	}, nil
}

// ActionAcceptOffering is the detail action of a verified inferred offering:
// a person accepts it as a declared offering (pacto block plan offering/<name> --start inferred:<ref>).
const ActionAcceptOffering = "accept-offering"

func (q *Query) revisionDetail(key string) (*EntityDetail, error) {
	rev := q.snap.Revisions[RevisionKey(key)]
	if rev == nil {
		return nil, &NotFoundError{Kind: "revision", ID: key}
	}
	exact, inferred := q.targetsForRevision(rev.Key)
	prev, next := q.siblingRevisions(rev)
	place := q.revisionPlace(rev)
	evidenceRefs, evidenceCounts := q.revisionEvidenceSources(rev)
	shownEvidence, nEvidence, moreEvidence := boundSlice(evidenceRefs, MaxEvidenceSources)
	cfgRefs, polRefs := q.revisionRefResolutions(rev.Key)
	cfgs, pols := withSchemaContent(q.snap, rev, withConfigResolutions(rev.configurations, cfgRefs), policiesPreview(rev.Contract.Policies, polRefs))
	envs := environmentsPreview(MarkExpired(rev.Environments, q.snap.GeneratedAt))
	withEnvironmentSets(rev, envs.Items)
	history, historyTotal := readinessHistory(rev.Contract.Readiness)
	data := &RevisionDetailData{
		Configurations:        cfgs,
		Policies:              pols,
		Service:               q.serviceRef(rev.ServiceKey),
		Version:               rev.Version,
		PactoVersion:          rev.PactoVersion,
		Lifecycle:             rev.Contract.Service.Lifecycle,
		Identity:              revisionIdentity(rev.Digest, rev.RequestedRef, rev.ResolvedRef),
		Provenance:            revisionProvenance(rev),
		Valid:                 rev.Valid,
		Readiness:             productReadiness(rev.Readiness),
		ReadinessHistory:      history,
		ReadinessHistoryTotal: historyTotal,
		Validation:            findingsPreview(rev.Validation),
		Stages:                append([]ValidationStage{}, rev.Stages...),
		Environments:          envs,
		Capabilities:          capabilitiesPreview(rev.Contract.Capabilities, rev.Extensions),
		Interfaces:            interfacesPreview(rev.Contract.Interfaces, rev.Tools, rev.SpecsRead, q.snap.GeneratedAt),
		Breaks:                q.breaksPreview(rev),
		InferredUnreadable:    rev.recordUnreadable,
		Workload:              rev.Contract.Workload,
		State:                 stateSummary(rev.Contract.State),
		Dependencies:          relationshipsPreview(q.revisionEdges(rev.Key)),
		Tools:                 toolsPreview(rev.Tools),
		Skills:                stringsPreview(rev.Skills),
		Docs:                  docsPreview(rev.Docs),
		SBOM:                  rev.SBOM,
		Metadata:              rev.Metadata,
		Extensions:            runtimePreview(rev.Contract.Extensions),
		Publish:               rev.Contract.Publish,
		Checks:                rev.Contract.Checks,
		ExactTargets:          refPreview(exact),
		InferredTargets:       refPreview(inferred),
		Previous:              prev,
		Next:                  next,
		Position:              place.position,
		Revisions:             place.revisions,
		Current:               place.current,
		CurrentRevision:       place.currentRef,
		ServiceTargets:        place.targets,
		EvidenceSources:       RefPreview{Total: nEvidence, Count: len(shownEvidence), Truncated: moreEvidence, Items: shownEvidence},
		EvidenceSourceCounts:  evidenceCounts,
		Ownership:             revisionOwnership(rev),
	}
	data.PactoVersionCurrent, data.PactoVersionUnknown = pactoVersionStatus(rev.PactoVersion)
	data.MigratedFrom = migratedFrom(rev)
	data.Inferred, data.InferredTotal = inferredFields(rev.Inferred, rev.Record)
	data.Inferred = markAttested(data.Inferred, rev)
	data.DiscoveryFindings = discoveryFindings(rev.Record)
	data.InferredCoverage, data.InferredHidden, data.Declaration = declarationDetail(rev)
	data.UnresolvedDependencies, data.HiddenDependencies = q.revisionUnresolved(rev)
	data.ContractCompleteness = q.completenessOf(q.snap.Services[rev.ServiceKey], rev, "Pacto could not read this contract")
	return &EntityDetail{
		Meta: q.productMeta(), Entity: revisionEntityRef(rev), Status: revisionStatus(rev),
		Revision: data, Actions: []string{"open-graph", "compare", "impact"},
	}, nil
}

func (q *Query) targetDetail(key string) (*EntityDetail, error) {
	tv, err := q.GetTarget(key)
	if err != nil {
		return nil, err
	}
	t := tv.Target
	data := &TargetDetailData{
		Service:    q.serviceRef(t.ServiceKey),
		LinkState:  targetLinkState(t),
		Scope:      t.Scope,
		ReportedBy: t.ReportedBy,
		Kind:       t.Kind,
		Compliance: t.Compliance,
		Coverage:   t.Coverage,
		Findings:   findingsPreview(t.Findings),
		// Read off the snapshot record, not off t: tv.Target is a JSON clone and the
		// bounded label projection is unexported, so it does not survive the clone.
		Labels:       q.snap.Targets[t.Key].labels,
		Readiness:    productReadiness(t.Readiness),
		Sources:      stringsPreview(t.Sources),
		Source:       t.Source,
		Identity:     revisionIdentity(t.Digest, t.RequestedRef, t.ResolvedRef),
		EvidenceAt:   t.EvidenceAt,
		ReconciledAt: t.ReconciledAt,
		Stale:        t.Stale,
		Quarantined:  t.Quarantined,
		Ownership:    targetOwnership(q.snap.Services[t.ServiceKey]),
		Limitations:  limitationsPreview(t.Limitations),
		Environment:  q.targetEnvironment(q.snap.Targets[t.Key]), // the record: the clone drops unexported state
		// The observed-runtime preview was bounded ONCE at Build time (see
		// TargetRecord.ObservedRuntime); the product query reads that precomputed
		// projection in O(bound), never re-flattening an arbitrarily wide raw map.
		ObservedRuntime: t.ObservedRuntime,
		ClusterRelation: t.ClusterRelation,
		Link:            t.Link,
	}
	if t.Cluster != "" {
		data.Cluster = &Cluster{ID: t.Cluster, Name: t.ClusterName, NameSource: t.ClusterNameSource, ReportedBy: t.ClusterNameReportedBy}
	}
	if t.ContractRevision != "" {
		if rev := q.snap.Revisions[t.ContractRevision]; rev != nil {
			ref := revisionEntityRef(rev)
			data.Revision = &ref
		}
	}
	if nb, e := q.Neighborhood(NeighborhoodQuery{Kind: KindService, Key: string(t.ServiceKey), Direction: DirectionBoth, Views: allViews()}); e == nil {
		data.ServiceRelationships = relationshipsPreviewFromNeighborhood(nb)
	}
	return &EntityDetail{
		Meta: q.productMeta(), Entity: targetEntityRef(t), Status: t.Compliance,
		Target: data, Actions: []string{"open-graph", "service"},
	}, nil
}

// ownerRevisions walks the revisions that declare owner key: the services
// they claim, their refs (tallied into sum) and the golden paths among them.
func (q *Query) ownerRevisions(key string, sum *OwnerSummary) (map[ServiceKey]bool, []EntityRef, int) {
	claimed := map[ServiceKey]bool{}
	var revisions []EntityRef
	paths := 0
	for _, r := range q.snap.Revisions {
		switch {
		case r.Tried(): // a preview's try claims nothing live (TriedVersion)
		case !revisionClaim(q.snap, r).IsKey(key):
		case q.goldenPath(r.ServiceKey):
			paths++
		case q.apart(r.ServiceKey): // an interface's or adapter's revision is that entity's
		default:
			claimed[r.ServiceKey] = true
			revisions = append(revisions, revisionEntityRef(r))
			sum.Readiness.add(r.Readiness)
			// Read validity from the authoritative snapshot record: revisionStatus knows
			// the difference between "validated and invalid" and "never validated".
			if revisionStatus(r) == StatusInvalid {
				sum.InvalidRevisions++
			}
		}
	}
	return claimed, revisions, paths
}

func (q *Query) ownerDetail(key string) (*EntityDetail, error) {
	var services, deployments []EntityRef
	// The aggregate is accumulated in the SAME walk that builds the previews, over the
	// same records, so the summary and the lists can never describe two populations.
	var sum OwnerSummary
	// The revisions are the DECLARATIONS: every revision that names this owner,
	// history included, so a former owner's page still lists what it declared. The
	// estate is the services whose CURRENT claims include this owner, the same rule
	// [Query.ownerClaims] applies to every owner filter: a service handed over to
	// another team leaves this estate, while a service two teams dispute now stays
	// on both pages. Reading it off ServiceRecord.Owner instead would show an owner
	// one revision of a disputed service and none of the service it belongs to.
	//
	// The comparison is IDENTITY ([contract.Owner.IsKey]), never the free-text owner
	// search: this page IS one canonical owner, and a substring rule would hand
	// `team-a` the estate of `team-a-platform`.
	// The golden paths of the owner are no part of the estate; they only keep
	// the page of an owner who publishes nothing else.
	claimed, revisions, paths := q.ownerRevisions(key, &sum)
	for sk, s := range q.snap.Services {
		if !claimed[sk] || s.Inferred() || !s.listed() {
			continue
		}
		if !q.ownerClaimsOf(s).hasKey(key) {
			continue
		}
		services = append(services, serviceEntityRef(s))
		sum.addService(q, s)
		for _, tk := range s.Targets {
			if t := q.snap.Targets[tk]; t != nil {
				deployments = append(deployments, targetEntityRef(t))
				sum.addTarget(q, t)
			}
		}
	}
	if len(services) == 0 && len(revisions) == 0 && paths == 0 {
		return nil, &NotFoundError{Kind: "owner", ID: key}
	}
	sum.Services, sum.Revisions, sum.Targets = len(services), len(revisions), len(deployments)
	sum.Knowledge.finish()
	sortEntityRefs(services)
	sortEntityRefs(deployments)
	sortEntityRefs(revisions)
	// A constant, valid filter (owner key only) never errors; ignore it deliberately.
	// Attention is ALREADY offset-paged; build the preview from the list (not just
	// its Items) so the owner detail reports the TRUE matched total and truncation,
	// never a double-truncated page count. The key is the same identity the estate
	// above was walked with, so the backlog and the estate describe one owner.
	ownerAttention, _ := q.Attention(AttentionFilter{OwnerKey: key})
	return &EntityDetail{
		Meta: q.productMeta(), Entity: ownerEntityRef(key),
		Owner: &OwnerDetailData{
			Summary:     sum,
			Services:    refPreview(services),
			Revisions:   refPreview(revisions),
			Deployments: refPreview(deployments),
			Attention:   attentionPreviewFromList(ownerAttention),
		},
	}, nil
}

// domainDetail is the estate of one business domain, walked the way ownerDetail
// walks an owner's: the summary and the previews come from one pass over the same
// services. No domain has no page; it is the NoBusinessDomain filter.
func (q *Query) domainDetail(key string) (*EntityDetail, error) {
	var services, deployments []EntityRef
	var sum OwnerSummary
	var ownership OwnershipTally
	owners := map[string]bool{}
	paths := 0
	for _, s := range q.snap.Services {
		if key == "" || s.BusinessDomain != key || s.Inferred() || !s.listed() {
			continue
		}
		// A golden path is no part of the estate; it only keeps the page.
		if s.Template {
			paths++
			continue
		}
		services = append(services, serviceEntityRef(s))
		sum.addService(q, s)
		q.addOwnership(&ownership, s)
		for k := range q.ownerClaimsOf(s).keys() {
			owners[k] = true
		}
		for _, rk := range s.Revisions {
			r := q.snap.Revisions[rk]
			sum.Revisions++
			sum.Readiness.add(r.Readiness)
			if revisionStatus(r) == StatusInvalid {
				sum.InvalidRevisions++
			}
		}
		for _, tk := range s.Targets {
			t := q.snap.Targets[tk]
			deployments = append(deployments, targetEntityRef(t))
			sum.addTarget(q, t)
		}
	}
	if len(services) == 0 && paths == 0 {
		return nil, &NotFoundError{Kind: "domain", ID: key}
	}
	ownerRefs := make([]EntityRef, 0, len(owners))
	for _, k := range slices.Sorted(maps.Keys(owners)) {
		ownerRefs = append(ownerRefs, ownerEntityRef(k))
	}
	sum.Services, sum.Targets = len(services), len(deployments)
	sum.Knowledge.finish()
	sortEntityRefs(services)
	sortEntityRefs(deployments)
	// A constant, valid filter never errors.
	attention, _ := q.Attention(AttentionFilter{BusinessDomain: key})
	return &EntityDetail{
		Meta: q.productMeta(), Entity: domainEntityRef(key),
		Domain: &DomainDetailData{
			Summary:     sum,
			Ownership:   ownership,
			Services:    refPreview(services),
			Owners:      refPreview(ownerRefs),
			Deployments: refPreview(deployments),
			Attention:   attentionPreviewFromList(attention),
			Relations:   q.DomainRelations(key),
		},
	}, nil
}

// offeringDetail is one platform offering: its providers, bounded, and the
// services that consume any of them. No offering has no page.
func (q *Query) offeringDetail(key string) (*EntityDetail, error) {
	var providers []EntityRef
	var records []*ServiceRecord
	for _, s := range q.snap.Services {
		if key != "" && s.Offering == key && !s.Inferred() {
			providers, records = append(providers, serviceEntityRef(s)), append(records, s)
		}
	}
	if len(providers) == 0 {
		return nil, &NotFoundError{Kind: "offering", ID: key}
	}
	sortEntityRefs(providers)
	shown, total, trunc := boundSlice(providers, MaxOfferingProviders)
	items := make([]OfferingProvider, 0, len(shown))
	x := q.newAvailIndex()
	for _, ref := range shown {
		items = append(items, q.offeringProvider(q.snap.Services[ServiceKey(ref.Key)], x))
	}
	uses, conflicts := q.offeringUsesOf(key)
	hidden, declared := map[ServiceKey]bool{}, map[ServiceKey]bool{}
	for _, ref := range providers {
		maps.Copy(hidden, q.snap.hiddenConsumers[ServiceKey(ref.Key)])
	}
	for _, u := range uses {
		declared[ServiceKey(u.Consumer.Key)] = true
	}
	unresolved, unresolvedLims := q.offeringUnresolvedUses(key, providers)
	meta := q.productMetaWith(slices.Concat(conflicts, successorLimitations(items), unresolvedLims))
	targets := q.EnvironmentTargets(key)
	if unresolved.Count > 0 || targets != nil && targets.Completeness == CompletenessPartial {
		meta.Completeness = CompletenessPartial
	}
	entity := offeringEntityRef(key, offeringProvenance(q.snap, key))
	q.setImplementation(&entity, records)
	return &EntityDetail{
		Meta: meta, Entity: entity,
		Offering: &OfferingDetailData{
			Providers: OfferingProvidersPreview{Total: total, Count: len(items), Truncated: trunc, Items: items},
			Consumers: offeringUsesPreview(uses), UsedBy: len(declared), HiddenConsumers: len(hidden),
			Availability: x.offeringAvailability(key, records), HiddenProviders: q.snap.hiddenProviders[key],
			ObservedConsumers: q.observedConsumers(records, declared), HiddenObservedConsumers: q.hiddenObservedConsumers(records),
			UnresolvedUses: unresolved, Adapters: offeringAdapters(uses), Targets: targets,
			Resources: q.offeringResources(key, MaxDetailPreview),
		},
		Actions: []string{"impact"},
	}, nil
}

// offeringProvider projects one provider of an offering from the snapshot. Its
// current revision is the newest readable one, the revision the snippet pins;
// its lifecycle and successor come from [Query.providerCurrentRevision], so the
// version a target still runs speaks for them.
func (q *Query) offeringProvider(s *ServiceRecord, x *availIndex) OfferingProvider {
	all := q.revisionsOf(s)
	newest := newestReadable(all)
	current, cfgs, pols := q.currentRevisionContent(newest)
	p := OfferingProvider{
		Service: serviceEntityRef(s), OfferingProvenance: s.OfferingProvenance, Ownership: serviceOwnership(q.snap, s), Summary: s.Summary, CurrentRevision: current,
		Versions:       q.offeringProviderVersions(s, ""),
		Interfaces:     interfacesPreview(nil, nil, nil, q.snap.GeneratedAt),
		Configurations: cfgs, Policies: pols, Consume: consumeSnippet(q.snap, s, newest),
		Availability: x.providerAvailability(s), Drift: s.OfferingDrift,
	}
	if newest != nil {
		sig := revisionSignature(newest)
		p.Signature, p.Publisher = &sig, revisionPublisher(newest, sig)
		if newest.Provenance != nil {
			p.Import = newest.Provenance.Import
		}
	}
	if current != nil {
		if rec := q.snap.Revisions[RevisionKey(current.Key)]; rec.Contract != nil {
			p.Interfaces = interfacesPreview(rec.Contract.Interfaces, rec.Tools, rec.SpecsRead, q.snap.GeneratedAt)
		}
	}
	if cur := q.providerCurrentRevision(s); cur != nil && cur.Contract != nil {
		p.Lifecycle = cur.Contract.Service.Lifecycle
	}
	p.Successor = p.Versions.Successor
	if sup := q.latestSupported(s); sup != nil {
		ref := revisionEntityRef(sup)
		p.LatestSupported = &ref
	}
	return p
}

// offeringUses is every use of a provider match accepts, from one consumer
// when from is set, with provisioning (see offeringUsesIn). A use of a
// provider that declares no offering is a resource only when a provider
// reported on it, so a plain service dependency never reads as one.
func (q *Query) offeringUses(match func(provider *ServiceRecord) bool, from ServiceKey) ([]OfferingUse, []Limitation) {
	return reportedUses(q.offeringUsesIn(q.usesEdges(from), match, from, true))
}

// offeringUsesOf is offeringUses of the providers of offering, read from the
// relationships to them alone (relsAt), never every relationship per offering.
func (q *Query) offeringUsesOf(offering string) ([]OfferingUse, []Limitation) {
	match := func(p *ServiceRecord) bool { return p.Offering == offering }
	return reportedUses(q.offeringUsesIn(q.relsAt(true, q.providersOf(offering)...), match, "", true))
}

// reportedUses is uses without the uses of a provider that declares no
// offering and that no provider reported on.
func reportedUses(uses []OfferingUse, lims []Limitation) ([]OfferingUse, []Limitation) {
	return slices.DeleteFunc(uses, func(u OfferingUse) bool { return u.Offering == "" && !u.reported() }), lims
}

// usesEdges is the relationships a use from from ("" any consumer) may be:
// from's own (relsAt) when it is set, every relationship otherwise.
func (q *Query) usesEdges(from ServiceKey) iter.Seq[*Relationship] {
	if from != "" {
		return q.relsAt(false, from)
	}
	return relsOf(q.snap.Relationships)
}

// relsOf yields a pointer to each relationship of rels, in order.
func relsOf(rels []Relationship) iter.Seq[*Relationship] {
	return func(yield func(*Relationship) bool) {
		for i := range rels {
			if !yield(&rels[i]) {
				return
			}
		}
	}
}

// relsAt yields the snapshot's declared relationships to (byTo) or from keys,
// in list order, from the per-query relationship index (relIdx): an offering
// or a service reads its own edges, never every edge of the fleet.
func (q *Query) relsAt(byTo bool, keys ...ServiceKey) iter.Seq[*Relationship] {
	idx := q.buildRelIndexes // a bare query (&Query{snap: s}) memoizes nothing
	if q.relIdx != nil {
		idx = q.relIdx
	}
	by := idx().declared.byFrom
	if byTo {
		by = idx().declared.byTo
	}
	var pos []int
	for _, k := range keys {
		pos = append(pos, by[k]...)
	}
	slices.Sort(pos)
	pos = slices.Compact(pos) // a key named twice yields its edges once
	return func(yield func(*Relationship) bool) {
		for _, i := range pos {
			if !yield(&q.snap.Relationships[i]) {
				return
			}
		}
	}
}

// providersOf is the services that provide offering, inferred ones included,
// indexed once per query.
func (q *Query) providersOf(offering string) []ServiceKey {
	return q.Memo("fleet.providersByOffering", func() any {
		out := map[string][]ServiceKey{}
		for k, s := range q.snap.Services {
			if s.Offering != "" {
				out[s.Offering] = append(out[s.Offering], k)
			}
		}
		return out
	}).(map[string][]ServiceKey)[offering]
}

// reported reports whether a provider reported on u: any status besides the
// seeded no-report one, a conflict with no source included, or any usage
// report, so a usage-only report never vanishes with its row.
func (u OfferingUse) reported() bool {
	return slices.ContainsFunc(u.Provisioning, func(st ProvisioningStatus) bool { return st.Reason != noProvisioningReport }) ||
		slices.ContainsFunc(u.Consumption, func(c ResourceConsumption) bool { return c.State != consumptionNotReported })
}

// offeringUsesIn is every use in rels of a provider match accepts, from one
// consumer when from is set: one row per consumer, provider and relationship
// type, over every revision. Revisions that disagree on the range status make
// it unknown. With provisioning it joins what providers report and returns the
// provisioning conflicts the rows raise.
func (q *Query) offeringUsesIn(edges iter.Seq[*Relationship], match func(provider *ServiceRecord) bool, from ServiceKey, provisioning bool) ([]OfferingUse, []Limitation) {
	offeringUsesInCalls.Add(1)
	type useKey struct {
		consumer, provider ServiceKey
		via                string
	}
	seen := map[useKey]int{}
	keptRev := map[useKey]*ContractRevision{} // the consumer revision whose provider lifecycle a row keeps
	rels := map[useKey][]*Relationship{}
	var uses []OfferingUse
	var keys []useKey // keys[j] is the key of uses[j]
	for rel := range edges {
		if !offeringRelationship(rel, from) {
			continue
		}
		p := q.snap.Services[rel.ToService]
		if p == nil || !match(p) {
			continue
		}
		k := useKey{rel.FromService, rel.ToService, rel.Type}
		rels[k] = append(rels[k], rel)
		if j, ok := seen[k]; ok {
			u := &uses[j]
			mergeUse(u, rel)
			if r := q.snap.Revisions[rel.FromRevision]; r != nil && (keptRev[k] == nil || LessRevisionChrono(keptRev[k], r)) {
				keptRev[k], u.ProviderLifecycle = r, rel.ProviderLifecycle
			}
			continue
		}
		seen[k] = len(uses)
		keys = append(keys, k)
		keptRev[k] = q.snap.Revisions[rel.FromRevision]
		uses = append(uses, OfferingUse{
			Offering: p.Offering, Consumer: q.serviceRef(rel.FromService), Provider: serviceEntityRef(p),
			Via: rel.Type, Compatibility: rel.Compatibility, RangeStatus: rel.RangeStatus, RangeReason: rel.RangeReason,
			ProviderLifecycle: rel.ProviderLifecycle,
		})
	}
	var lims []Limitation
	ix := q.useIdx()
	idx, uidx, hint := ix.prov, ix.usage, ix.hint
	for j, k := range keys {
		q.fillSuccessorRanges(&uses[j])
		if provisioning && k.via != RelationshipPolicyRef {
			var conflicts, usageConflicts []Limitation
			uses[j].Provisioning, conflicts = q.provisioningFor(uses[j], rels[k], keptRev[k], idx, hint)
			uses[j].Consumption, usageConflicts = q.usageFor(uses[j], rels[k], keptRev[k], uidx, uses[j].Provisioning)
			lims = append(append(lims, conflicts...), usageConflicts...)
		}
	}
	slices.SortStableFunc(uses, func(a, b OfferingUse) int {
		return cmp.Or(cmp.Compare(a.Consumer.Key, b.Consumer.Key), cmp.Compare(a.Provider.Key, b.Provider.Key), cmp.Compare(a.Via, b.Via))
	})
	return uses, lims
}

// useIndexes are what every offering use joins, read only once built.
type useIndexes struct {
	prov  map[provisioningKey][]*ProvisioningRecord
	usage map[provisioningKey][]*UsageRecord
	hint  provisioningHint
}

func (q *Query) buildUseIndexes() useIndexes {
	return useIndexes{q.provisioningIndex(), q.usageIndex(), q.provisioningHint()}
}

// mergeUse folds another revision's relationship into a use row: a range
// status or compatibility the revisions disagree on is unknown.
func mergeUse(u *OfferingUse, rel *Relationship) {
	if u.RangeStatus == "" {
		u.RangeStatus, u.RangeReason = rel.RangeStatus, rel.RangeReason
	} else if rel.RangeStatus != "" {
		if rel.RangeStatus != u.RangeStatus {
			u.RangeStatus = RangeUnknown
		}
		if rel.RangeReason != u.RangeReason {
			u.RangeReason = "" // no common reason
		}
	}
	if rel.Compatibility != u.Compatibility {
		u.Compatibility = ""
	}
}

// inferredOfferings suggests an offering for each unresolved dependency whose
// name, the last segment of its ref, equals an offering or, failing that, the
// name of a provider, compared case-insensitively. A partial match is no match.
func (q *Query) inferredOfferings(unresolved []UnresolvedDependency) []InferredOffering {
	out := []InferredOffering{}
	if len(unresolved) == 0 {
		return out
	}
	offerings, providers := map[string]bool{}, map[string]*ServiceRecord{}
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		if s := q.snap.Services[k]; s.Offering != "" {
			offerings[s.Offering] = true
			if lower := strings.ToLower(s.Name); providers[lower] == nil {
				providers[lower] = s
			}
		}
	}
	// ponytail: bounded by the unresolved preview.
	for _, u := range unresolved {
		repo := contract.OCIRepository(cmp.Or(u.RequestedRef, u.Ref))
		name := strings.ToLower(path.Base(repo))
		switch p := providers[name]; {
		case offerings[name]:
			out = append(out, InferredOffering{Ref: u.Ref, Offering: offeringEntityRef(name, offeringProvenance(q.snap, name)), Reason: "offering-name"})
		case p != nil:
			out = append(out, InferredOffering{Ref: u.Ref, Offering: offeringEntityRef(p.Offering, offeringProvenance(q.snap, p.Offering)), Provider: new(serviceEntityRef(p)), Reason: "provider-name"})
		}
	}
	return out
}

// offeringRelationship reports whether rel can consume an offering: a declared,
// resolved and visible dependency or configuration or policy reference to
// another service, from from when it is set. An observed call is no declared use.
func offeringRelationship(rel *Relationship, from ServiceKey) bool {
	return rel.Provenance == ProvenanceDeclared && rel.Resolved && !rel.Hidden && !rel.tried && rel.ToService != rel.FromService && (from == "" || rel.FromService == from)
}

func (q *Query) sourceDetail(key string) (*EntityDetail, error) {
	var st *SourceState
	for i := range q.snap.Sources {
		if q.snap.Sources[i].ID == key {
			st = &q.snap.Sources[i]
			break
		}
	}
	if st == nil {
		return nil, &NotFoundError{Kind: "source", ID: key}
	}
	var lims []Limitation
	for _, l := range q.snap.Limitations {
		if l.Source == key {
			lims = append(lims, l)
		}
	}
	// Counted over the COMPLETE attributable population, before the preview bounds it:
	// a source past MaxDetailPreview must still report its true breakdown.
	entities := q.entitiesFromSource(key)
	var contributed SourceContribution
	for _, e := range entities {
		switch e.Kind {
		case KindService:
			contributed.Services++
		case KindRevision:
			contributed.Revisions++
		case KindTarget:
			contributed.Targets++
		}
	}
	return &EntityDetail{
		Meta: q.productMeta(), Entity: sourceEntityRef(*st), Status: string(st.Status),
		Source: &SourceDetailData{
			Kind:               st.Kind,
			Health:             string(st.Status),
			LastSuccessfulSync: st.LastSuccessfulSync,
			ObservedAt:         st.ObservedAt,
			RevisionCount:      st.RevisionCount,
			TargetCount:        st.TargetCount,
			Contributed:        contributed,
			Entities:           refPreview(entities),
			Error:              st.Error,
			Limitations:        limitationsPreview(lims),
		},
	}, nil
}

// targetLinkState classifies a target's REVISION-MATCH CERTAINTY as exact,
// inferred, ambiguous or unresolved -- how confidently the fleet knows which
// revision this target is running. This is a different question from whether the
// linked content is resolver-retrievable (RevisionIdentity.Retrievable): an exact
// match can point at content Pacto cannot fetch (a trusted digest with no canonical
// ref). Only exact and inferred are ever recorded on the target; ambiguous is
// derived from the ambiguity limitation, and everything else is unresolved.
func targetLinkState(t *TargetRecord) string {
	switch t.RevisionMatch {
	case revisionMatchExact:
		return "exact"
	case revisionMatchInferred:
		return "inferred"
	default:
		if hasLimitation(t.Limitations, LimitationRevisionAmbiguous) {
			return "ambiguous"
		}
		return "unresolved"
	}
}

// dependencyRefs turns a service's declared dependency relationships into DISTINCT
// provider-service references (skipping unresolved edges that name no provider
// service, and collapsing multiple relationships to the same provider).
func (q *Query) dependencyRefs(deps []Relationship) []EntityRef {
	seen := map[ServiceKey]bool{}
	var out []EntityRef
	for _, rel := range deps {
		if rel.ToService == "" || seen[rel.ToService] {
			continue
		}
		if s := q.snap.Services[rel.ToService]; s != nil {
			seen[rel.ToService] = true
			out = append(out, serviceEntityRef(s))
		}
	}
	sortEntityRefs(out)
	return out
}

// siblingRevisions returns the PREVIOUS (older) and NEXT (newer) known revisions
// of the same logical service in canonical revision chronology (nil at the ends).
//
// "Previous"/"next" mean revision chronology, NOT RevisionKey lexicography. A
// RevisionKey is `ServiceKey@contentID` where contentID is usually a content
// digest, so lexical key order is digest order -- semantically arbitrary. The
// canonical order is instead: revisions with a valid semver version sort ascending
// by semver (so 1.9.0 < 1.10.0 < 2.0.0 and a prerelease sorts before its release),
// and revisions without a valid semver version sort AFTER all semver revisions.
// The immutable content digest embedded in the RevisionKey is used ONLY as a
// deterministic tie-breaker between two revisions that compare equal (the same
// version, or both non-semver) -- never as the primary version chronology -- so
// changing a revision's content digest never reorders two distinct versions and a
// map/source iteration permutation never changes the result.
func (q *Query) siblingRevisions(rev *ContractRevision) (prev, next *EntityRef) {
	var revs []*ContractRevision
	for _, r := range q.snap.Revisions {
		if r.ServiceKey == rev.ServiceKey && (r.Tried() == rev.Tried() || !r.Tried()) { // a try is no sibling of a version
			revs = append(revs, r)
		}
	}
	sort.Slice(revs, func(i, j int) bool { return LessRevisionChrono(revs[i], revs[j]) })
	for i, r := range revs {
		if r.Key != rev.Key {
			continue
		}
		if i > 0 {
			e := revisionEntityRef(revs[i-1])
			prev = &e
		}
		if i < len(revs)-1 {
			e := revisionEntityRef(revs[i+1])
			next = &e
		}
		break
	}
	return prev, next
}

// revisionPlace is where rev stands in its service: its position newest
// first among the service's revisions, how many there are, whether it is the
// current one (see [newestInUse]) and how many targets the service runs.
type revisionPlacement struct {
	position, revisions, targets int
	current                      bool
	currentRef                   *EntityRef
}

func (q *Query) revisionPlace(rev *ContractRevision) revisionPlacement {
	var p revisionPlacement
	inUse := map[RevisionKey]bool{}
	for _, t := range q.snap.Targets {
		if t.ServiceKey == rev.ServiceKey {
			p.targets++
			inUse[t.ContractRevision] = true
		}
	}
	var all, active []*ContractRevision
	for _, r := range q.snap.Revisions {
		if r.ServiceKey != rev.ServiceKey {
			continue
		}
		all = append(all, r)
		if inUse[r.Key] {
			active = append(active, r)
		}
		if LessRevisionChrono(rev, r) {
			p.position++
		}
	}
	p.position++
	p.revisions = len(all)
	cur := newestInUse(active, all)
	p.current = cur == rev
	if !p.current && cur != nil {
		p.currentRef = new(revisionEntityRef(cur))
	}
	return p
}

// revisionEvidenceSources is every source that contributed rev or a target
// linked to it, least healthy first then by id, and their tally by health.
func (q *Query) revisionEvidenceSources(rev *ContractRevision) ([]EntityRef, SourceCounts) {
	ids := map[string]bool{}
	add := func(primary string, all []string) {
		for _, id := range append([]string{primary}, all...) {
			if id != "" {
				ids[id] = true
			}
		}
	}
	add(rev.Source, rev.Sources)
	for _, t := range q.snap.Targets {
		if t.ContractRevision == rev.Key {
			add(t.Source, t.Sources)
		}
	}
	states := make([]SourceState, 0, len(ids))
	for _, st := range q.snap.Sources {
		if ids[st.ID] {
			states = append(states, st)
			delete(ids, st.ID)
		}
	}
	// A source the snapshot no longer reports on has no known health.
	for id := range ids {
		states = append(states, SourceState{ID: id})
	}
	slices.SortFunc(states, func(a, b SourceState) int {
		return cmp.Or(cmp.Compare(sourceHealthRank(a.Status), sourceHealthRank(b.Status)), cmp.Compare(a.ID, b.ID))
	})
	refs := make([]EntityRef, 0, len(states))
	for _, st := range states {
		refs = append(refs, sourceEntityRef(st))
	}
	return refs, sourceCounts(states)
}

// newestReadable is the newest readable revision of revs in revision
// chronology, nil when none is readable.
func newestReadable(revs []*ContractRevision) *ContractRevision {
	var newest *ContractRevision
	for _, r := range revs {
		if readableRevision(r) && (newest == nil || LessRevisionChrono(newest, r)) {
			newest = r
		}
	}
	return newest
}

// serviceLifecycle is the service lifecycle rev declares, nil for no revision.
func serviceLifecycle(rev *ContractRevision) *contract.InterfaceLifecycle {
	if rev == nil {
		return nil
	}
	return rev.Contract.Service.Lifecycle
}

// LessRevisionChrono is the canonical ascending revision order used by
// siblingRevisions and the owner-right walk: semver chronology first, the immutable RevisionKey as a
// deterministic tie-breaker only (see siblingRevisions for the full rationale).
func LessRevisionChrono(a, b *ContractRevision) bool {
	if c := semver.Compare(a.Version, b.Version); c != 0 {
		return c < 0
	}
	return a.Key < b.Key
}

// NewestRevision is the last revision of svc in [LessRevisionChrono] order
// among those keep accepts (every revision of svc when keep is nil); nil when
// none is left or svc is nil. It is the one "newest" every surface picks: a non-semver
// version sorts after every semver one, equal versions fall to the key.
func NewestRevision(snap *FleetSnapshot, svc *ServiceRecord, keep func(*ContractRevision) bool) *ContractRevision {
	var newest *ContractRevision
	if svc == nil {
		return nil
	}
	for _, rk := range svc.Revisions {
		if r := snap.Revisions[rk]; r != nil && (keep == nil || keep(r)) && (newest == nil || LessRevisionChrono(newest, r)) {
			newest = r
		}
	}
	return newest
}

// revisionEdges builds the declared, resolved dependency and configuration-reference
// edges a specific revision declares. Observed edges carry no revision, so only this revision's declared
// dependencies appear; every edge shares this revision's service as its source, so
// ordering by destination is sufficient and deterministic.
//
// This is FINE-GRAINED scope, so it builds through the same [dependencyEdge] the
// revision projection uses. The merged service-scope pipeline is deliberately not
// reused here: it would compute an edge-scope declared-vs-observed Difference for an
// edge nobody observed at revision granularity, which both over-claims and
// self-contradicts -- "expected, not observed" printed beside a declared claim whose
// own service-scoped reconciliation says matched. The service-scoped fact travels as
// ObservationScope + ServiceCorroboration instead.
func (q *Query) revisionEdges(revKey RevisionKey) []NeighborhoodEdge {
	var out []NeighborhoodEdge
	// A golden path's edges are templateEdges: its revision page still shows
	// what it uses.
	for rel := range q.snap.declaredEdges() {
		// A resolved reference whose service left the snapshot is reported by
		// revisionRefResolutions; it has no node to draw an edge to.
		if !ConsumesEdge(*rel) || rel.FromRevision != revKey || q.snap.Services[rel.ToService] == nil {
			continue
		}
		out = append(out, dependencyEdge(q.serviceRef(rel.FromService), q.serviceRef(rel.ToService), *rel))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].To.Key != out[j].To.Key {
			return out[i].To.Key < out[j].To.Key
		}
		return out[i].Relation < out[j].Relation
	})
	return out
}

// revisionRefResolutions indexes a revision's declared configuration- and
// policy-reference edges by the DECLARED NAME they belong to, so the revision
// detail can attach each resolution to the scope or policy that authored it.
//
// The resolution itself is not recomputed here: revisionReferenceEdges already
// resolved every reference against the referring revision's own domain at Build
// time, which is what makes two same-named services in different domains
// resolve to different destinations. This only reads that verdict back.
func (q *Query) revisionRefResolutions(revKey RevisionKey) (cfg, pol map[string]*RefResolution) {
	cfg, pol = map[string]*RefResolution{}, map[string]*RefResolution{}
	for rel := range q.snap.declaredEdges() {
		if rel.FromRevision != revKey {
			continue
		}
		var into map[string]*RefResolution
		switch rel.Type {
		case RelationshipConfigRef:
			into = cfg
		case RelationshipPolicyRef:
			into = pol
		default:
			continue
		}
		res := &RefResolution{Resolved: rel.Resolved, Reason: rel.Reason}
		if rel.Resolved {
			// A resolved edge whose service is gone is reported as unresolved rather
			// than as a link to nothing: the destination must be a real canonical
			// entity or the reference is honestly not navigable.
			if s := q.snap.Services[rel.ToService]; s != nil {
				ref := serviceEntityRef(s)
				res.Service = &ref
				if to := q.snap.Revisions[rel.ResolvedRevision]; to != nil {
					rr := revisionEntityRef(to)
					res.Revision = &rr
				}
			} else {
				res.Resolved = false
				if !rel.Hidden { // a hidden one keeps the reason that says so
					res.Reason = "the referenced service is not present in this snapshot"
				}
			}
		}
		into[rel.To] = res
	}
	return cfg, pol
}

// referencingServices names the services whose revisions declare a configuration
// or policy reference to the given service. Policy references are absent from
// reverseDeps and from graph traversal, and configuration references reach them
// only when resolved; this lists both kinds back from the service they name.
func (q *Query) referencingServices(key ServiceKey) []EntityRef {
	var keys []ServiceKey
	for i := range q.snap.Relationships {
		rel := q.snap.Relationships[i]
		if rel.Type != RelationshipConfigRef && rel.Type != RelationshipPolicyRef {
			continue
		}
		if !rel.Resolved || rel.ToService != key || rel.FromService == key {
			continue
		}
		keys = appendUnique(keys, rel.FromService)
	}
	sortKeys(keys)
	return q.serviceKeyRefs(keys)
}

// targetsForRevision splits the targets linked to a revision into exact and
// inferred references.
func (q *Query) targetsForRevision(revKey RevisionKey) (exact, inferred []EntityRef) {
	for _, t := range q.snap.Targets {
		if t.ContractRevision != revKey {
			continue
		}
		ref := targetEntityRef(t)
		if t.RevisionMatch == revisionMatchInferred {
			inferred = append(inferred, ref)
		} else {
			exact = append(exact, ref)
		}
	}
	sortEntityRefs(exact)
	sortEntityRefs(inferred)
	return exact, inferred
}

// statusTally counts services by status; a key the snapshot does not hold
// counts as Other.
func (q *Query) statusTally(keys []ServiceKey) ComplianceTally {
	var t ComplianceTally
	for _, k := range keys {
		status := ""
		if s := q.snap.Services[k]; s != nil {
			status = s.Status
		}
		t.add(status)
	}
	return t
}

func (q *Query) serviceKeyRefs(keys []ServiceKey) []EntityRef {
	out := make([]EntityRef, 0, len(keys))
	for _, k := range keys {
		out = append(out, q.serviceRef(k))
	}
	return out
}

func revisionRefs(revs []*ContractRevision) []EntityRef {
	out := make([]EntityRef, 0, len(revs))
	for _, r := range revs {
		out = append(out, revisionEntityRef(r))
	}
	return out
}

func targetRefs(targets []*TargetRecord) []EntityRef {
	out := make([]EntityRef, 0, len(targets))
	for _, t := range targets {
		out = append(out, targetEntityRef(t))
	}
	return out
}

// runningTargetRefs is targetRefs with what each target runs: the version of
// its linked revision among revisions (the ones the viewer may see), how it
// was linked and its findings.
func runningTargetRefs(targets []*TargetRecord, revisions []*ContractRevision) []EntityRef {
	versions := make(map[RevisionKey]string, len(revisions))
	for _, r := range revisions {
		versions[r.Key] = r.Version
	}
	out := targetRefs(targets)
	for i, t := range targets {
		run := &TargetRunning{Match: t.RevisionMatch, Findings: len(t.Findings)}
		if t.ContractRevision != "" {
			run.Version = versions[t.ContractRevision]
		}
		if len(t.Findings) > 0 {
			run.FirstFinding = string(t.Findings[0].Code)
		}
		out[i].Running = run
	}
	return out
}

// attributedTargetFindingsPreview aggregates every target's findings into a
// BOUNDED preview, attributing each to the target it affects so a service-level
// finding is never orphaned. Total is the truthful full count summed across
// targets, but only the emitted prefix (MaxDetailPreview) is converted, so a
// pathological target set can never force unbounded ProductFinding conversion just
// to build a bounded answer.
func attributedTargetFindingsPreview(targets []*TargetRecord) AttributedFindingsPreview {
	total := 0
	for _, t := range targets {
		total += len(t.Findings)
	}
	items := make([]AttributedFinding, 0, min(total, MaxDetailPreview))
	for _, t := range targets {
		if len(items) >= MaxDetailPreview {
			break
		}
		ref := targetEntityRef(t)
		for _, f := range t.Findings {
			if len(items) >= MaxDetailPreview {
				break
			}
			items = append(items, AttributedFinding{Finding: productFinding(f), Entity: ref})
		}
	}
	return AttributedFindingsPreview{Total: total, Count: len(items), Truncated: total > MaxDetailPreview, Items: items}
}

// attributedTargetLimitations aggregates every target's limitations, attributing
// each to the target it affects.
func attributedTargetLimitations(targets []*TargetRecord) []AttributedLimitation {
	var out []AttributedLimitation
	for _, t := range targets {
		ref := targetEntityRef(t)
		for _, l := range t.Limitations {
			out = append(out, AttributedLimitation{Limitation: l, Entity: ref})
		}
	}
	return out
}

func evidenceForTargets(targets []*TargetRecord) []EvidenceItem {
	var out []EvidenceItem
	for _, t := range targets {
		if t.EvidenceAt != nil {
			out = append(out, EvidenceItem{Target: targetEntityRef(t), At: copyTime(t.EvidenceAt)})
		}
	}
	sortEvidenceDesc(out)
	return out
}

// entitiesFromSource returns every DISTINCT product entity attributable to the
// named source: the revisions and targets it reported, plus the services derived
// from them. Attribution is not exclusive — an entity two sources both reported is
// attributable to both — and it is not the source's raw record count; see
// [SourceContribution]. The source entity itself is excluded: a source does not
// contribute itself.
func (q *Query) entitiesFromSource(key string) []EntityRef {
	var out []EntityRef
	for _, s := range q.snap.Services {
		if slices.Contains(s.Sources, key) && s.listed() {
			out = append(out, serviceEntityRef(s))
		}
	}
	for _, r := range q.snap.Revisions {
		if slices.Contains(r.Sources, key) || r.Source == key {
			out = append(out, revisionEntityRef(r))
		}
	}
	for _, t := range q.snap.Targets {
		if slices.Contains(t.Sources, key) || t.Source == key {
			out = append(out, targetEntityRef(t))
		}
	}
	sortEntityRefs(out)
	return out
}

// serviceOwnership reports the service owner and, when its current claims
// disagree (see [serviceOwnerClaims]), a BOUNDED preview of the revisions behind
// those claims and the reason ([conflictReason]). A handover, where only an
// older version names another owner, yields an empty preview.
func serviceOwnership(snap *FleetSnapshot, s *ServiceRecord) *OwnershipInfo {
	if s.External != "" {
		return externalOwnership(snap.Externals[s.External])
	}
	info := ownerInfo(s.Owner)
	info.Provenance, info.Source = s.OwnerProvenance, s.OwnerSource
	if s.OwnerProvenance == OwnerProvenanceInferred {
		info.Inferred = jsonClone(s.InferredOwner)
	}
	var conflicts []string
	if ownerDisputed(snap, s) {
		// A conflict is a disagreement of IDENTITY, and it is spelled out with the
		// namespace: a revision owned by DRI `alice` beside one owned by team
		// `alice` would otherwise print as one owner twice.
		revs, t := ownerDisputeRevisions(snap, s)
		for _, r := range revs {
			o, _ := claimOwner(r, t)
			if rk, ok := o.Key(); ok {
				conflicts = append(conflicts, string(r.Key)+": "+rk.Label())
			}
		}
		info.ConflictReason = conflictReason(snap, s)
	}
	info.Conflicts = stringsPreview(conflicts)
	return info
}

// externalOwnership is the owner of a contract that stands for the outside
// system rec: the system's one owner record ([ExternalRecord.Owner]), never
// what the contract declares (its vendor's team is no owner). Nobody owns it
// until a claim counts, which is known, never unknown.
func externalOwnership(rec *ExternalRecord) *OwnershipInfo {
	info := &OwnershipInfo{}
	if key := rec.Owner(); key != "" {
		ref := ownerEntityRef(key)
		info.Owner, info.Ref, info.Declared, info.Provenance = rec.Claim.Owner, &ref, true, OwnerProvenanceDeclared
	}
	return info
}

// inferredBusinessDomain is the business domain a source reports for s, nil
// when s declares one.
func inferredBusinessDomain(s *ServiceRecord) *InferredFact {
	if s.BusinessDomain != "" {
		return nil
	}
	return jsonClone(s.InferredBusinessDomain)
}

// ownerDisputeRevisions is the revisions behind a service's disputed owner and
// the tier their claims are read in: every attested revision when they were
// signed from different repositories, else [currentOwnerRevisions].
func ownerDisputeRevisions(snap *FleetSnapshot, s *ServiceRecord) ([]*ContractRevision, claimTier) {
	if !attestedRepositoriesDisagree(snap, s) {
		return currentOwnerRevisions(snap, s)
	}
	var out []*ContractRevision
	for _, rk := range s.Revisions {
		if r := snap.Revisions[rk]; r != nil {
			if _, ok := claimOwner(r, tierAttested); ok {
				out = append(out, r)
			}
		}
	}
	return out, tierAttested
}

// ownershipUnknown reports whether Pacto cannot tell if the service declares an
// owner: no revision has a readable contract that is not invalid, and no source
// read the contract a target runs. Domain validity is deliberately not part of
// it; an invalid domain slug says nothing about the owner block.
func (q *Query) ownershipUnknown(s *ServiceRecord) bool {
	for _, rk := range s.Revisions {
		if r := q.snap.Revisions[rk]; r.Contract != nil && (!r.validated || r.Valid) {
			return false
		}
	}
	for _, tk := range s.Targets {
		if q.snap.Targets[tk].domainKnown {
			return false
		}
	}
	return true
}

// newestInUse is a service's current revision: the newest in use, else the
// newest known, nil when there is none. A revision a preview published
// stands for the service only when it has no other: a preview is a try in
// its own environment, so what it adds never shows as what the service runs.
func newestInUse(active, all []*ContractRevision) *ContractRevision {
	var pick []*ContractRevision
	for _, p := range [][]*ContractRevision{withoutPreviews(active), withoutPreviews(all), active, all} {
		if len(p) > 0 {
			pick = p
			break
		}
	}
	var cur *ContractRevision
	for _, r := range pick {
		if cur == nil || LessRevisionChrono(cur, r) {
			cur = r
		}
	}
	return cur
}

// publishedRevisionRef is the newest of revs a preview did not publish
// (newestInUse with nothing in use), nil when revs is empty.
func publishedRevisionRef(revs []*ContractRevision) *EntityRef {
	r := newestInUse(nil, revs)
	if r == nil {
		return nil
	}
	return new(revisionEntityRef(r))
}

// withoutPreviews is rs without the revisions a preview published.
func withoutPreviews(rs []*ContractRevision) []*ContractRevision {
	return slices.DeleteFunc(slices.Clone(rs), (*ContractRevision).Tried)
}

// TriedVersion is the one rule that tells a preview's try from a version (R17-02, rule 7 unmoved): v is a prerelease a
// preview published (block.PreviewOf), which runs only in its temporary environment and is never one of the service's
// versions, never what it runs live. Every reader (the fleet, pkg/facts, the dashboard) asks it through Tried, a
// service's Tried or this.
func TriedVersion(v string) bool { _, ok := block.PreviewOf(v); return ok }

// Tried says a preview published r (TriedVersion): a try in its own environment, never one of the service's versions.
func (r *ContractRevision) Tried() bool { return TriedVersion(r.Version) }

// Tried says every revision of s is a preview's try (a new service previewed before its first publish): s is no live
// service, so it lists as no row, tally, count or attention of the fleet (listed), and a name resolves to the live
// service of that name before it.
func (s *ServiceRecord) Tried() bool { return s.tried }

// currentRevisionContent projects the policies and configurations of cur, the
// revision a caller chose as current. It reads the SNAPSHOT record: cur may be a
// clone without bundle files.
func (q *Query) currentRevisionContent(cur *ContractRevision) (*EntityRef, ConfigurationsPreview, PoliciesPreview) {
	cfgs, pols := ConfigurationsPreview{Items: []ConfigurationSummary{}}, PoliciesPreview{Items: []PolicySummary{}}
	if cur == nil {
		return nil, cfgs, pols
	}
	rec := q.snap.Revisions[cur.Key]
	ref := revisionEntityRef(rec)
	if rec.Contract == nil {
		return &ref, cfgs, pols
	}
	cfgRefs, polRefs := q.revisionRefResolutions(rec.Key)
	cfgs, pols = withSchemaContent(q.snap, rec, withConfigResolutions(rec.configurations, cfgRefs), policiesPreview(rec.Contract.Policies, polRefs))
	return &ref, cfgs, pols
}

// ownerRevision is the newest revision (see [LessRevisionChrono]) that declares an
// owner, the one [deriveOwner] takes the service owner from; nil when none does.
func (q *Query) ownerRevision(s *ServiceRecord) *EntityRef {
	t, _ := ownerTier(q.snap, s)
	newest := newestOwnerRevision(q.snap, s, t)
	if newest == nil {
		return nil
	}
	ref := revisionEntityRef(newest)
	return &ref
}

// serviceSources is every source that contributed a revision or a target of the
// service, sorted by id, with the source's health when the snapshot holds it.
func (q *Query) serviceSources(view *ServiceView) []EntityRef {
	ids := map[string]bool{}
	add := func(primary string, all []string) {
		for _, id := range append([]string{primary}, all...) {
			if id != "" {
				ids[id] = true
			}
		}
	}
	for _, t := range view.Targets {
		add(t.Source, t.Sources)
	}
	for _, r := range view.Revisions {
		add(r.Source, r.Sources)
	}
	states := map[string]SourceState{}
	for _, st := range q.snap.Sources {
		states[st.ID] = st
	}
	out := make([]EntityRef, 0, len(ids))
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		st, ok := states[id]
		if !ok {
			st = SourceState{ID: id}
		}
		out = append(out, sourceEntityRef(st))
	}
	return out
}

// revisionUnresolved is what rev declares that no visible service resolves and
// how many of its dependencies the viewer may not see.
func (q *Query) revisionUnresolved(rev *ContractRevision) (UnresolvedDependenciesPreview, int) {
	var deps []Relationship
	hidden := 0
	for rel := range q.snap.declaredEdges() {
		if rel.FromRevision != rev.Key || rel.Type != RelationshipDependency || rel.Provenance != ProvenanceDeclared {
			continue
		}
		hidden += b2i(rel.Hidden)
		deps = append(deps, *rel)
	}
	return unresolvedDependencyItems(q.serviceRef(rev.ServiceKey), deps), hidden
}

// unresolvedDependencyItems lists the service's declared dependencies (deps is
// [ServiceView.Dependencies]) that no
// visible service resolves (external ones included), one row per ref: External
// is set when any declaring revision marks it external, Version is the first
// one declared. A dependency hidden by permissions is counted in
// HiddenDependencies instead, so the three lists add up to the declared count.
func unresolvedDependencyItems(self EntityRef, deps []Relationship) UnresolvedDependenciesPreview {
	byRef := map[string]int{}
	var out []UnresolvedDependency
	for _, rel := range deps {
		if rel.ToService != "" || rel.Hidden { // deps is ServiceView.Dependencies: declared dependencies only
			continue
		}
		i, ok := byRef[rel.To]
		if !ok {
			byRef[rel.To] = len(out)
			out = append(out, unresolvedDep(self, rel))
			continue
		}
		out[i].External = out[i].External || rel.External
		if out[i].Version == "" {
			out[i].Version = rel.Version
		}
		if out[i].Identity == "" {
			out[i].Identity = rel.ToExternal
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	it, total, trunc := boundSlice(out, MaxUnresolvedDependencies)
	return UnresolvedDependenciesPreview{Total: total, Count: len(it), Truncated: trunc, Items: it}
}

// serviceRelationships builds the relationships preview from the service's
// neighborhood, which is ALREADY bounded (nodes and edges), so a truncated
// neighborhood reports Truncated=true and an UNKNOWN total. When the neighborhood
// cannot be computed the preview is empty with an unknown total and a limitation
// says why, so an empty list never reads as "no relationships".
func serviceRelationships(nb *Neighborhood, err error, self EntityRef) (RelationshipsPreview, []AttributedLimitation) {
	if err != nil {
		return RelationshipsPreview{Items: []NeighborhoodEdge{}}, []AttributedLimitation{{
			Entity: self,
			Limitation: Limitation{
				Code:    LimitationNeighborhoodUnavailable,
				Message: "The relationships of this service could not be computed: " + err.Error(),
			},
		}}
	}
	return relationshipsPreviewFromNeighborhood(nb), nil
}

// serviceLimitations puts the service's own limitations first, so the bound
// never drops them behind its targets' limitations.
func serviceLimitations(own []AttributedLimitation, targets []*TargetRecord) AttributedLimitationsPreview {
	return attributedLimitationsPreview(append(own, attributedTargetLimitations(targets)...))
}

// revisionOwnership reports the owner declared by THIS revision, with the owner ref the
// service page already emits. Without the ref the same owner was a link on the service
// page and dead text on the revision page, so the trail out of a revision to "everything
// this team owns" simply stopped there. Per-revision conflicts are a SERVICE-level fact
// (one revision cannot disagree with itself), so this carries no Conflicts preview.
//
// The revision is the contract inspector, so it is the one entity that carries the
// declared contact points (see [OwnershipInfo.Contacts]) — including for an owner
// block of contacts alone, whose whole content would otherwise be unreachable
// anywhere in the product.
func revisionOwnership(rev *ContractRevision) *OwnershipInfo {
	info := ownerInfo(rev.Owner)
	c := contactsPreview(rev.Owner.ContactSet())
	info.Contacts = &c
	if info.Declared {
		info.Blocked = ownerBlocked(rev)
	}
	return info
}

// targetOwnership reports the owner of the target's LOGICAL SERVICE. A target has
// no owner of its own, and leaving the block off entirely made an operator who
// landed on a target from the graph unable to answer "who do I page" without
// navigating back up. Conflicts stay a service-level fact.
func targetOwnership(s *ServiceRecord) *OwnershipInfo {
	if s == nil {
		return nil
	}
	return ownerInfo(s.Owner)
}

// ownerInfo builds the owner block with the owner ref, so the trail out to
// "everything this team owns" is available from every entity that has an owner —
// and says that ownership was declared even when there is no canonical owner to
// follow the trail to.
func ownerInfo(o contract.Owner) *OwnershipInfo {
	info := &OwnershipInfo{Owner: o.DisplayString(), Declared: !o.IsEmpty()}
	if key := o.KeyString(); key != "" {
		ref := ownerEntityRef(key)
		info.Ref = &ref
	}
	return info
}

// revisionStatus reports Invalid for a validated-and-invalid revision, else empty.
func revisionStatus(r *ContractRevision) string {
	if r.validated && !r.Valid {
		return StatusInvalid
	}
	return ""
}

// PactoVersionText is the declared pactoVersion with the answering Pacto's
// view of it: behind its latest version, or unknown to it, and the version
// pacto ci migrated it from, which is inferred.
func (r *RevisionDetailData) PactoVersionText() string {
	switch {
	case r.PactoVersionUnknown:
		// An unknown version is never read as behind, migrated or not.
		return fmt.Sprintf("%s (unknown to this Pacto, latest %s)", r.PactoVersion, r.PactoVersionCurrent)
	case r.MigratedFrom != "" && r.PactoVersionCurrent != "":
		return fmt.Sprintf("%s (behind %s; migrated from %s, inferred)", r.PactoVersion, r.PactoVersionCurrent, r.MigratedFrom)
	case r.MigratedFrom != "":
		return fmt.Sprintf("%s (migrated from %s, inferred)", r.PactoVersion, r.MigratedFrom)
	case r.PactoVersionCurrent != "":
		return fmt.Sprintf("%s (behind %s)", r.PactoVersion, r.PactoVersionCurrent)
	}
	return r.PactoVersion
}

// migratedFrom is the pactoVersion rev's pacto.yaml was written with before
// pacto ci raised it to rev.PactoVersion, read only from its verified inferred
// record; empty when the record names no such migration.
func migratedFrom(rev *ContractRevision) string {
	if rev.Record == nil {
		return ""
	}
	for _, m := range rev.Record.Migrations {
		if m.Source == "pacto.yaml" && m.To == rev.PactoVersion {
			return m.From
		}
	}
	return ""
}

// pactoVersionStatus returns this Pacto's latest pactoVersion when v is older
// or unknown to it, and whether v is unknown. An empty v reads as neither: the
// contract left it out and the reader implies the current one.
func pactoVersionStatus(v string) (current string, unknown bool) {
	if v == "" {
		return "", false
	}
	if !contract.Known(v) {
		return contract.Current(), true
	}
	if cur, behind := contract.Behind(v); behind {
		return cur, false
	}
	return "", false
}

// withContract keeps the revisions that carry a contract.
func withContract(r *ContractRevision) bool { return r.Contract != nil }
