package fleet

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// RepositoryKey is a repository URL in one comparable form: no scheme, no
// .git suffix, no trailing slash and a lowercase host. The path keeps its
// case.
func RepositoryKey(url string) string {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "/")
	s = strings.TrimSuffix(s, ".git")
	host, rest, ok := strings.Cut(s, "/")
	if !ok {
		return strings.ToLower(s)
	}
	return strings.ToLower(host) + "/" + rest
}

// PactoActionsWorkflow is the shared reusable workflow of the archived
// TrianaLab/pacto-actions, which pacto ci init called before the
// trianalab/pacto action: a certificate names it, at the caller's pin, as its
// subject. Only a GitHub caller signs as it, so trianalab/pacto@v5 is its
// next step; GitLab callers of the old template sign as their own pipeline.
const PactoActionsWorkflow = "TrianaLab/pacto-actions/.github/workflows/ci.yml"

// pactoActionsPrefix is every certificate subject of the retired
// TrianaLab/pacto-actions repository, folded to lower case.
const pactoActionsPrefix = "https://github.com/trianalab/pacto-actions/"

// CallerOldNextStep is what a repository on the retired pacto-actions does
// next: move to the caller pacto ci init writes.
const CallerOldNextStep = "move to trianalab/pacto@v5"

// The callers of a repository's CI (see [RepositoryFacts.Caller]).
const (
	// CallerOld is the retired TrianaLab/pacto-actions repository, any of its
	// workflows at any ref (v1 and v2 alike): the next step is moving to
	// trianalab/pacto@v5.
	CallerOld = "old"
	// CallerWorkflow is a GitHub workflow of the repository itself: the v5
	// trianalab/pacto action is composite, so its certificate names the
	// caller's workflow, and it reads the same as pacto-actions v1 or a
	// hand-written workflow. The certificate alone never claims the v5 action.
	CallerWorkflow = "workflow"
	// CallerNone is a checked absence: every visible version of its services
	// is unsigned or signed by a person.
	CallerNone = "none"
	// CallerUnknown is anything Pacto cannot tell; it is never connected.
	CallerUnknown = "unknown"
)

// The states of a repository's last CI plan (see [CIPlan.State]).
const (
	PlanClear      = "clear"
	PlanBlocked    = "blocked"
	PlanUnverified = "unverified"
	PlanNone       = "none"
	PlanUnknown    = "unknown"
)

// ProvenanceAttested marks a repository a verified CI certificate attested.
const ProvenanceAttested = "attested"

// LimitationRepositoryUnknownForServices: declared services no source names a
// repository for, so a repository answer cannot tell whether they have CI.
// It makes the answer partial.
const LimitationRepositoryUnknownForServices = "REPOSITORY_UNKNOWN_FOR_SERVICES"

// maxRepositoryPreview bounds the services and owners a repository row names.
const maxRepositoryPreview = 5

// CIPlan is the last CI plan Pacto read for a repository.
type CIPlan struct {
	State   string     `json:"state" enum:"clear,blocked,unverified,none,unknown" doc:"The last plan's verdict; unknown when no run records were read for it, never clear"`
	Ref     string     `json:"ref,omitempty" doc:"The ref the run checked"`
	At      *time.Time `json:"at,omitempty" doc:"When the run was recorded"`
	Service string     `json:"service,omitempty" doc:"The service the run was recorded for"`
	Kind    string     `json:"kind,omitempty" enum:"impact,publish" doc:"The kind of run"`
	RunURL  string     `json:"runUrl,omitempty" doc:"The CI run's URL"`
	// JoinedBy says how the run was placed on the repository: by the
	// repository it names or by its service's only repository.
	JoinedBy string `json:"joinedBy,omitempty" enum:"repository,service" doc:"How the run was placed on this repository: by the repository the run names, or by its service's only repository"`
}

// RepositoryFacts is what a repository row knows: who calls its CI, its last
// plan, its services and owners and where Pacto knows it from.
type RepositoryFacts struct {
	Caller       string       `json:"caller" enum:"old,workflow,none,unknown" doc:"What calls Pacto in its CI: old the retired pacto-actions (next step: move to trianalab/pacto@v5), workflow a workflow of the repository itself, none a checked absence, unknown when Pacto cannot tell"`
	CallerReason string       `json:"callerReason" doc:"Why the caller reads as it does, in words"`
	Plan         CIPlan       `json:"plan"`
	Services     []ServiceKey `json:"services" doc:"The visible services it publishes or is named for, at most 5"`
	// ServicesTotal counts every visible one; HiddenServices those the
	// caller's permissions hide, never named.
	ServicesTotal  int      `json:"servicesTotal"`
	HiddenServices int      `json:"hiddenServices,omitempty" doc:"Its services the caller's permissions hide; never named"`
	Owners         []string `json:"owners,omitempty" doc:"The canonical owner keys of its services, at most 5"`
	Provenance     string   `json:"provenance" enum:"attested,inferred" doc:"attested when a verified CI certificate names it, inferred when only a pacto.inferred.yaml does"`
	Rungs          []string `json:"rungs,omitempty" doc:"How the pacto.inferred.yaml records that name it found it"`
	Gap            bool     `json:"gap,omitempty" doc:"A declared service names it as its source and no CI publish from it was verified"`
}

// repositoryEntry is one repository of a snapshot, keyed by its folded key.
type repositoryEntry struct {
	key      string // the key shown: the attested casing when one is
	attested bool
	rungs    map[string]bool
	services map[ServiceKey]bool
	// gapServices are the declared services that name it through an inferred
	// rung a gap may come from, each with that rung.
	gapServices map[ServiceKey]string
	newest      *ContractRevision // the newest attesting revision
	caller      string
	reason      string
}

// gap reports whether e is an adoption gap: known only by inference, named
// by a declared service, with a checked absence of CI.
func (e *repositoryEntry) gap() bool {
	return !e.attested && e.caller == CallerNone && len(e.gapServices) > 0
}

// gapRungs are the inferred rungs an adoption gap comes from; a signed
// provenance rung was named by a CI certificate.
var gapRungs = map[string]bool{
	contract.RepositoryRungGiven: true, contract.RepositoryRungImageLabel: true,
	contract.RepositoryRungGitOps: true, contract.RepositoryRungMap: true,
}

// caseInsensitiveHosts are the hosts whose repository paths ignore case.
// ponytail: two known hosts; read more from the repository map if needed.
var caseInsensitiveHosts = map[string]bool{"github.com": true, "gitlab.com": true}

// foldRepositoryKey is key with its path lowercased on a case-insensitive
// host, so Acme/x and acme/x are one repository.
func foldRepositoryKey(key string) string {
	if host, path, ok := strings.Cut(key, "/"); ok && caseInsensitiveHosts[host] {
		return host + "/" + strings.ToLower(path)
	}
	return key
}

// attestedRepository is the repository rev's verified CI certificate names.
func attestedRepository(rev *ContractRevision) string {
	if p := rev.Provenance; p != nil && p.Signature.Status == SignatureVerified && p.Signature.SignerRepository != "" {
		return RepositoryKey(p.Signature.SignerRepository)
	}
	return ""
}

// inferredRepository is the repository rev's inferred record names.
func inferredRepository(rev *ContractRevision) *contract.InferredSourceRepository {
	if rev.Record == nil || rev.Record.Declaration == nil {
		return nil
	}
	return rev.Record.Declaration.Repository
}

// buildRepositoryIndex is every repository a visible revision of snap
// attests or names, keyed by its folded key.
func buildRepositoryIndex(snap *FleetSnapshot) map[string]*repositoryEntry {
	idx := map[string]*repositoryEntry{}
	entry := func(key string) *repositoryEntry {
		k := foldRepositoryKey(key)
		e := idx[k]
		if e == nil {
			e = &repositoryEntry{key: key, rungs: map[string]bool{}, services: map[ServiceKey]bool{}, gapServices: map[ServiceKey]string{}}
			idx[k] = e
		}
		return e
	}
	for _, rev := range snap.Revisions {
		s := snap.Services[rev.ServiceKey]
		if s == nil {
			continue
		}
		if key := attestedRepository(rev); key != "" {
			e := entry(key)
			if !e.attested {
				e.key = key
			}
			e.attested = true
			e.services[s.Key] = true
			if e.newest == nil || LessRevisionChrono(e.newest, rev) {
				e.newest = rev
			}
		}
		if r := inferredRepository(rev); r != nil {
			e := entry(RepositoryKey(r.URL))
			e.rungs[r.Rung] = true
			e.services[s.Key] = true
			if old, ok := e.gapServices[s.Key]; gapRungs[r.Rung] && !s.Inferred() && !s.Template && (!ok || r.Rung < old) {
				e.gapServices[s.Key] = r.Rung
			}
		}
	}
	for _, e := range idx {
		e.caller, e.reason = repositoryCaller(snap, e)
	}
	return idx
}

// repositoryCaller is what calls Pacto in e's CI and why: from the newest
// attesting revision's signer when one is, else none only when every visible
// version of its services was checked and none came from CI.
func repositoryCaller(snap *FleetSnapshot, e *repositoryEntry) (string, string) {
	if e.newest != nil {
		sig := e.newest.Provenance.Signature
		switch {
		case strings.HasPrefix(strings.ToLower(sig.Signer), pactoActionsPrefix):
			return CallerOld, "its newest verified publish was signed by the retired pacto-actions workflow: " + CallerOldNextStep
		case strings.HasPrefix(sig.Signer, strings.TrimSuffix(sig.SignerRepository, "/")+"/.github/workflows/"):
			return CallerWorkflow, "its newest verified publish was signed by a workflow of the repository itself"
		default:
			return CallerUnknown, "its newest verified publish was signed by a CI identity Pacto does not classify"
		}
	}
	for _, sk := range slices.Sorted(maps.Keys(e.services)) {
		for _, rk := range snap.Services[sk].Revisions {
			rev := snap.Revisions[rk]
			if rev == nil {
				continue
			}
			switch p := rev.Provenance; {
			case p == nil:
				return CallerUnknown, "no source that read its services checks signatures"
			case p.Signature.Status == SignatureUnsigned, p.Signature.Status == SignatureVerified && p.Signature.SignerRepository == "":
			default:
				return CallerUnknown, "a signature of its services could not be verified"
			}
		}
	}
	return CallerNone, "every version of its services was checked: unsigned or signed by a person, none by CI"
}

// repositories is the repository index of q's snapshot, built once.
func (q *Query) repositories() map[string]*repositoryEntry { return q.repos() }

// repositoryEntityRef is the bare reference of the repository key: its last
// segment as the label and the rest as the secondary line.
func repositoryEntityRef(key string) EntityRef {
	r := EntityRef{Kind: KindRepository, Key: key, Label: key}
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		r.Label, r.Secondary = key[i+1:], key[:i]
	}
	return r
}

// repositoryRef is e's list row.
func (q *Query) repositoryRef(e *repositoryEntry) EntityRef {
	keys := slices.Sorted(maps.Keys(e.services))
	prov := ProvenanceInferred
	if e.attested {
		prov = ProvenanceAttested
	}
	shown, _, _ := boundSlice(keys, maxRepositoryPreview)
	ownerKeys, _, _ := boundSlice(q.repositoryOwners(keys), maxRepositoryPreview)
	plan := q.planOf(foldRepositoryKey(e.key))
	facts := &RepositoryFacts{
		Caller: e.caller, CallerReason: e.reason, Plan: plan,
		Services: shown, ServicesTotal: len(keys), HiddenServices: q.snap.hiddenRepositoryServices[foldRepositoryKey(e.key)],
		Owners: ownerKeys, Provenance: prov, Rungs: slices.Sorted(maps.Keys(e.rungs)), Gap: e.gap(),
	}
	r := repositoryEntityRef(e.key)
	r.Status, r.Services, r.RepositoryFacts = plan.State, len(keys), facts
	if !e.attested {
		// The declaration filter keeps attested repositories as declared.
		r.Declaration = DeclarationInferred
	}
	return r
}

// CodeRepositoryNoCI is the attention code of an adoption gap: a declared
// service names a repository as its source and no CI publish from it was
// verified.
const CodeRepositoryNoCI = "REPOSITORY_NO_CI"

// repositoryAttention is one adoption item per gap repository and declared
// visible service that names it, worded with how the service names it. It
// reads no run records and claims no CI state it cannot see.
func (q *Query) repositoryAttention() []AttentionItem {
	var out []AttentionItem
	for _, e := range q.repositories() {
		if !e.gap() {
			continue
		}
		for _, sk := range slices.Sorted(maps.Keys(e.gapServices)) {
			rung, name, ref := e.gapServices[sk], q.snap.Services[sk].Name, repositoryEntityRef(e.key)
			out = append(out, AttentionItem{
				Entity: ref, Service: string(sk), Label: name + " in " + ref.Label,
				Severity: severityWarning, Code: CodeRepositoryNoCI, Category: categoryAdoption, Source: rung,
				Summary:  "Repository with no CI connected",
				Reason:   e.key + " is named as the source of " + name + " (from " + rung + ") and no CI publish from it was verified",
				NextStep: "Run pacto ci init in " + e.key + " to connect its CI, then publish " + name + " from CI",
			})
		}
	}
	return out
}

// repositoryListRefs is one row per visible repository.
func (q *Query) repositoryListRefs() []EntityRef {
	refs := make([]EntityRef, 0, len(q.repositories()))
	for _, e := range q.repositories() {
		refs = append(refs, q.repositoryRef(e))
	}
	return refs
}

// servicesWithoutRepository counts the declared visible services no
// repository names, the ones whose CI Pacto cannot tell.
func (q *Query) servicesWithoutRepository() int {
	named := map[ServiceKey]bool{}
	for _, e := range q.repositories() {
		for sk := range e.services {
			named[sk] = true
		}
	}
	n := 0
	for k, s := range q.snap.Services {
		n += b2i(!s.Inferred() && !s.Template && s.listed() && !named[k])
	}
	return n
}

// repositoryLimitations is what a repository answer cannot tell: the
// declared services no source names a repository for and what the run
// records left out. partial says whether any of it makes the answer partial.
func (q *Query) repositoryLimitations() (lims []Limitation, partial bool) {
	if n := q.servicesWithoutRepository(); n > 0 {
		what := strconv.Itoa(n) + " declared services have"
		if n == 1 {
			what = "1 declared service has"
		}
		lims = append(lims, Limitation{Code: LimitationRepositoryUnknownForServices,
			Message: what + " no known repository: no verified CI publish and no pacto.inferred.yaml names one, so whether they have CI is unknown"})
		partial = true
	}
	runLims, runsPartial := q.runLimitations()
	return append(lims, runLims...), partial || runsPartial
}

// repositoryMeta is productMetaWith for a repository answer, partial when
// repositoryLimitations says so.
func (q *Query) repositoryMeta() ProductMeta {
	lims, partial := q.repositoryLimitations()
	meta := q.productMetaWith(lims)
	if partial {
		meta.Completeness = partialOf(meta.Completeness)
	}
	return meta
}

// repositoryDetail is the detail of the repository key names.
func (q *Query) repositoryDetail(key string) (*EntityDetail, error) {
	e, err := q.repositoryEntryOf(key)
	if err != nil {
		return nil, err
	}
	folded := foldRepositoryKey(e.key)
	ref := q.repositoryRef(e)
	services := slices.Sorted(maps.Keys(e.services))
	shown, total, _ := boundSlice(services, MaxDetailPreview)
	d := &RepositoryDetail{Facts: *ref.RepositoryFacts, Services: make([]EntityRef, 0, len(shown)), ServicesTotal: total, Owners: []EntityRef{}}
	for _, sk := range shown {
		d.Services = append(d.Services, q.serviceRef(sk))
	}
	for _, o := range q.repositoryOwners(services) {
		d.Owners = append(d.Owners, ownerEntityRef(o))
	}
	d.Runs, _, _ = boundSlice(q.joined().byRepo[folded], maxRepositoryRuns)
	d.Publishes, d.PublishesTotal = q.repositoryPublishes(folded)
	return &EntityDetail{Meta: q.repositoryMeta(), Entity: ref, Status: ref.Status, Repository: d}, nil
}

// repositoryOwners is the sorted canonical owner keys of services.
func (q *Query) repositoryOwners(services []ServiceKey) []string {
	owners := map[string]bool{}
	for _, sk := range services {
		for o := range q.ownerClaimsOf(q.snap.Services[sk]).keys() {
			owners[o] = true
		}
	}
	return slices.Sorted(maps.Keys(owners))
}

// repositoryPublishes is the newest MaxDetailPreview visible revisions the
// repository whose folded key is want attests or is named by, and their
// total. The whole history pages through Entities with kind revision and
// the Repository filter.
func (q *Query) repositoryPublishes(want string) ([]RepositoryPublish, int) {
	var revs []*ContractRevision
	for _, rev := range q.snap.Revisions {
		if revisionInRepository(rev, want) {
			revs = append(revs, rev)
		}
	}
	slices.SortFunc(revs, func(a, b *ContractRevision) int {
		return cmp.Or(b2i(LessRevisionChrono(a, b))-b2i(LessRevisionChrono(b, a)), strings.Compare(string(a.Key), string(b.Key)))
	})
	shown, total, _ := boundSlice(revs, MaxDetailPreview)
	out := make([]RepositoryPublish, 0, len(shown))
	for _, rev := range shown {
		p := RepositoryPublish{Revision: revisionEntityRef(rev), Service: rev.ServiceKey, Version: rev.Version, Digest: rev.Digest, Signature: SignatureNotChecked}
		if pv := rev.Provenance; pv != nil {
			p.Signature, p.Ref, p.Commit = pv.Signature.Status, pv.Signature.SignerRef, pv.Signature.SignerCommit
		}
		if run, ok := q.joined().published[publishKey(q.snap.Services[rev.ServiceKey].Name, rev.Digest)]; ok {
			at := run.At
			p.At, p.Ref = &at, cmp.Or(p.Ref, run.Ref)
		}
		out = append(out, p)
	}
	return out, total
}

// revisionInRepository reports whether rev attests or is named by the
// repository whose folded key is want.
func revisionInRepository(rev *ContractRevision, want string) bool {
	inf := inferredRepository(rev)
	return foldRepositoryKey(attestedRepository(rev)) == want || inf != nil && foldRepositoryKey(RepositoryKey(inf.URL)) == want
}

// repositoryOf reports whether entity r belongs to the repository whose
// folded key is want: the repository itself, a service it names and a
// revision that attests or names it.
func (q *Query) repositoryOf(r EntityRef, want string) bool {
	switch r.Kind {
	case KindRepository:
		return foldRepositoryKey(r.Key) == want
	case KindService:
		e := q.repositories()[want]
		return e != nil && e.services[ServiceKey(r.Key)]
	case KindRevision:
		return revisionInRepository(q.snap.Revisions[RevisionKey(r.Key)], want)
	default:
		return false
	}
}

// matchRepositoryFields applies the repository, caller, plan and noCI
// filters; the last three keep repositories only.
func (q *Query) matchRepositoryFields(r EntityRef, f EntityFilter) bool {
	if f.Repository != "" && !q.repositoryOf(r, foldRepositoryKey(RepositoryKey(f.Repository))) {
		return false
	}
	if f.Caller == "" && f.Plan == "" && !f.NoCI {
		return true
	}
	facts := r.RepositoryFacts
	return facts != nil && (f.Caller == "" || facts.Caller == f.Caller) && (f.Plan == "" || facts.Plan.State == f.Plan) && (!f.NoCI || facts.Gap)
}

// repositoryOwnedBy reports whether any service of repository r matches
// match.
func (q *Query) repositoryOwnedBy(r EntityRef, match func(*ServiceRecord) bool) bool {
	e := q.repositories()[foldRepositoryKey(r.Key)]
	for sk := range e.services {
		if match(q.snap.Services[sk]) {
			return true
		}
	}
	return false
}

// RepositoryTally counts the matched repositories.
type RepositoryTally struct {
	ByCaller CallerTally `json:"byCaller"`
	ByPlan   PlanTally   `json:"byPlan"`
	// Gaps counts the distinct repositories with an adoption gap.
	Gaps     int `json:"gaps" doc:"Repositories a declared service names as its source with no verified CI publish"`
	Attested int `json:"attested"`
	Inferred int `json:"inferred"`
	// ServicesWithoutRepository counts the declared visible services no
	// repository names, whatever the filter.
	ServicesWithoutRepository int `json:"servicesWithoutRepository" doc:"Declared services no source names a repository for, so whether they have CI is unknown"`
}

// CallerTally counts repositories by caller.
type CallerTally struct {
	Old      int `json:"old"`
	Workflow int `json:"workflow"`
	None     int `json:"none"`
	Unknown  int `json:"unknown"`
}

// PlanTally counts repositories by last plan state.
type PlanTally struct {
	Clear      int `json:"clear"`
	Blocked    int `json:"blocked"`
	Unverified int `json:"unverified"`
	None       int `json:"none"`
	Unknown    int `json:"unknown"`
}

// repositoryTally tallies the repository rows of refs.
func (q *Query) repositoryTally(refs []EntityRef) *RepositoryTally {
	t := &RepositoryTally{ServicesWithoutRepository: q.servicesWithoutRepository()}
	callers := map[string]*int{CallerOld: &t.ByCaller.Old, CallerWorkflow: &t.ByCaller.Workflow, CallerNone: &t.ByCaller.None, CallerUnknown: &t.ByCaller.Unknown}
	plans := map[string]*int{PlanClear: &t.ByPlan.Clear, PlanBlocked: &t.ByPlan.Blocked, PlanUnverified: &t.ByPlan.Unverified, PlanNone: &t.ByPlan.None, PlanUnknown: &t.ByPlan.Unknown}
	for _, r := range refs {
		f := r.RepositoryFacts
		if f == nil {
			continue
		}
		*callers[f.Caller]++
		*plans[f.Plan.State]++
		t.Gaps += b2i(f.Gap)
		t.Attested += b2i(f.Provenance == ProvenanceAttested)
		t.Inferred += b2i(f.Provenance == ProvenanceInferred)
	}
	return t
}

// RepositoryCallers are the caller filter values.
func RepositoryCallers() []string {
	return []string{CallerOld, CallerWorkflow, CallerNone, CallerUnknown}
}

// RepositoryPlans are the plan filter values.
func RepositoryPlans() []string {
	return []string{PlanClear, PlanBlocked, PlanUnverified, PlanNone, PlanUnknown}
}

// validCaller reports whether s is a caller filter value.
func validCaller(s string) bool { return slices.Contains(RepositoryCallers(), s) }

// validPlan reports whether s is a plan filter value.
func validPlan(s string) bool { return slices.Contains(RepositoryPlans(), s) }

// hiddenRepositories is, for a restricted out of base, how many services
// each visible repository lost to the view (never named) and how many
// repositories went with every service or name that showed them.
func hiddenRepositories(base, out *FleetSnapshot, hiddenSvc map[ServiceKey]bool) (map[string]int, int) {
	before, after := buildRepositoryIndex(base), buildRepositoryIndex(out)
	counts, gone := map[string]int{}, base.hiddenRepositoryCount
	for k, e := range before {
		if after[k] == nil {
			gone++
			continue
		}
		n := base.hiddenRepositoryServices[k]
		for sk := range e.services {
			n += b2i(hiddenSvc[sk])
		}
		if n > 0 {
			counts[k] = n
		}
	}
	return counts, gone
}

// LimitationRunRecordsNotConfigured: no stats repository is read, so every
// repository's last CI plan is unknown.
const LimitationRunRecordsNotConfigured = "RUN_RECORDS_NOT_CONFIGURED"

// LimitationRunRecordsUnmatched: run records Pacto could place on no single
// repository; they are left out.
const LimitationRunRecordsUnmatched = "RUN_RECORDS_UNMATCHED"

// How a run was joined to a repository (see [CIPlan.JoinedBy]).
const (
	JoinedByRepository = "repository"
	JoinedByService    = "service"
)

// MaxCIRunsPerService bounds the runs [CIRuns] keeps per service.
const MaxCIRunsPerService = 20

// maxRepositoryRuns bounds the recent runs a repository detail lists.
const maxRepositoryRuns = MaxCIRunsPerService

// CIRun is one CI run record, as the fleet joins it to a repository. Run
// records are unsigned statistics: they annotate a repository and never
// create one.
type CIRun struct {
	// Kind is impact or publish.
	Kind    string
	Service string
	// Repository is the CI repository the record names: a URL, a key or
	// owner/repo; empty when the run did not record it.
	Repository string
	Ref        string
	// State is the plan state the run reached (clear, blocked or
	// unverified); empty for a publish that only dates a revision.
	State        string
	At           time.Time
	RunURL       string
	BundleDigest string
}

// CIRuns is what one read of a stats repository says about CI runs, under
// the caller's scope.
type CIRuns struct {
	// Runs are by service name, newest first, at most MaxCIRunsPerService.
	Runs         map[string][]CIRun
	Completeness Completeness
	Limitations  []Limitation
}

// RepositoryDetail is a repository's page.
type RepositoryDetail struct {
	Facts RepositoryFacts `json:"facts"`
	// Publishes are the newest visible revisions it attests or is named
	// by; the whole history pages through the revision listing.
	Publishes      []RepositoryPublish `json:"publishes" doc:"The newest revisions it published or is named by, at most 200; list kind revision with this repository for every one"`
	PublishesTotal int                 `json:"publishesTotal"`
	Runs           []CIPlan            `json:"runs" doc:"Its newest CI plans from run records, at most 20"`
	Owners         []EntityRef         `json:"owners"`
	Services       []EntityRef         `json:"services" doc:"Its visible services, at most 200"`
	ServicesTotal  int                 `json:"servicesTotal"`
}

// RepositoryPublish is one revision of a repository's publish history.
type RepositoryPublish struct {
	Revision  EntityRef  `json:"revision"`
	Service   ServiceKey `json:"service"`
	Version   string     `json:"version,omitempty"`
	Digest    string     `json:"digest,omitempty"`
	Ref       string     `json:"ref,omitempty" doc:"The ref its verified CI certificate attests, else the one its publish run recorded"`
	Commit    string     `json:"commit,omitempty" doc:"The commit its verified CI certificate attests"`
	Signature string     `json:"signature" enum:"verified,unverified,unsigned,unknown,not-checked"`
	At        *time.Time `json:"at,omitempty" doc:"When a publish run of this digest was recorded; absent when none was read"`
}

// WithCIRuns is q with the run records r joined to its repositories; nil
// reads none and every plan is unknown. q is unchanged; the indexes that do
// not read runs are shared.
func (q *Query) WithCIRuns(r *CIRuns) *Query {
	c := *q
	c.runs = r
	c.joined = sync.OnceValue(c.joinRuns)
	return &c
}

// runJoin is q's run records placed on its repositories.
type runJoin struct {
	// byRepo are the plans of each repository, by folded key, newest first.
	byRepo map[string][]CIPlan
	// published is the newest publish run of each service name and bundle
	// digest (publishKey).
	published map[string]CIRun
	unmatched int
}

func publishKey(service, digest string) string { return service + "@" + digest }

// joinRuns places every run of q.runs on one repository, or counts it as
// unmatched.
func (q *Query) joinRuns() runJoin {
	j := runJoin{byRepo: map[string][]CIPlan{}, published: map[string]CIRun{}}
	if q.runs == nil {
		return j
	}
	idx := q.repositories()
	byName := map[string][]string{} // service name -> folded keys of its repositories
	namesakes := map[string]int{}
	for _, s := range q.snap.Services {
		namesakes[s.Name]++
	}
	for k, e := range idx {
		for sk := range e.services {
			byName[q.snap.Services[sk].Name] = append(byName[q.snap.Services[sk].Name], k)
		}
	}
	// every run of one repository places the same way: the suffix scan over every repository runs once per
	// repository named, never once per run (the x100 stress leg drew a repository page past its budget)
	m := runMatcher{idx: idx, lower: make(map[string]string, len(idx)), byRepository: map[string]string{}}
	for k := range idx {
		m.lower[k] = strings.ToLower(k)
	}
	for _, runs := range q.runs.Runs {
		for _, r := range runs {
			if r.Kind == "publish" && r.BundleDigest != "" {
				if old, ok := j.published[publishKey(r.Service, r.BundleDigest)]; !ok || r.At.After(old.At) {
					j.published[publishKey(r.Service, r.BundleDigest)] = r
				}
			}
			key, by := m.joinRun(r, byName, namesakes)
			switch {
			case key == "":
				j.unmatched++
			case r.State != "":
				at := r.At
				j.byRepo[key] = append(j.byRepo[key], CIPlan{State: r.State, Ref: r.Ref, At: &at, Service: r.Service, Kind: r.Kind, RunURL: r.RunURL, JoinedBy: by})
			}
		}
	}
	for _, plans := range j.byRepo {
		slices.SortFunc(plans, func(a, b CIPlan) int {
			return cmp.Or(b.At.Compare(*a.At), strings.Compare(a.Service, b.Service), strings.Compare(a.RunURL, b.RunURL), strings.Compare(a.Ref, b.Ref))
		})
	}
	return j
}

// runMatcher places runs on the repositories of idx, remembering where each
// repository a run names lands (byRepository) and each folded key in lower
// case (lower; computed on demand when absent).
type runMatcher struct {
	idx          map[string]*repositoryEntry
	lower        map[string]string
	byRepository map[string]string
}

// joinRun is the folded key of the repository r belongs to and how it was
// joined: the repository it names (a URL or key exactly, an owner/repo path
// by the one key that ends with it), else, when it names none or an
// ambiguous path, its service's only repository when one service carries
// its name. A named repository no key matches is unmatched: a run never
// creates a repository.
func (m *runMatcher) joinRun(r CIRun, byName map[string][]string, namesakes map[string]int) (string, string) {
	if r.Repository != "" {
		switch k := m.repository(r.Repository); k {
		case "":
			return "", ""
		case ambiguousRepository:
			// more than one repository ends in it: the service's name decides, as below
		default:
			return k, JoinedByRepository
		}
	}
	if repos := byName[r.Service]; namesakes[r.Service] == 1 && len(repos) == 1 {
		return repos[0], JoinedByService
	}
	return "", ""
}

// ambiguousRepository is what runMatcher.repository answers for a name more
// than one repository ends in.
const ambiguousRepository = "\x00ambiguous"

// repository is the one repository the run's repository names, by its key or
// a unique suffix of it; "" when none does, ambiguousRepository when more
// than one does.
func (m *runMatcher) repository(name string) string {
	if k, ok := m.byRepository[name]; ok {
		return k
	}
	want := foldRepositoryKey(RepositoryKey(name))
	k := ""
	if m.idx[want] != nil {
		k = want
	} else {
		suffix, n := "/"+strings.ToLower(want), 0
		for key := range m.idx {
			low, ok := m.lower[key]
			if !ok {
				low = strings.ToLower(key)
			}
			if strings.HasSuffix(low, suffix) {
				k, n = key, n+1
			}
		}
		if n > 1 {
			k = ambiguousRepository
		}
	}
	m.byRepository[name] = k
	return k
}

// planOf is the last plan of the repository whose folded key is key:
// unknown without run records or when the read was partial or left a run
// unplaced and found none, none only when the read was whole, every run was
// placed and none is on it.
func (q *Query) planOf(key string) CIPlan {
	j := q.joined()
	if plans := j.byRepo[key]; len(plans) > 0 {
		return plans[0]
	}
	if q.runs == nil || q.runs.Completeness == CompletenessPartial || j.unmatched > 0 {
		return CIPlan{State: PlanUnknown}
	}
	return CIPlan{State: PlanNone}
}

// runLimitations is what the run records left out of a repository answer
// and whether it makes the answer partial.
func (q *Query) runLimitations() ([]Limitation, bool) {
	if q.runs == nil {
		return []Limitation{{Code: LimitationRunRecordsNotConfigured,
			Message: "no stats repository is read, so the last CI plan of every repository is unknown"}}, false
	}
	lims := slices.Clone(q.runs.Limitations)
	if n := q.joined().unmatched; n > 0 {
		lims = append(lims, Limitation{Code: LimitationRunRecordsUnmatched,
			Message: strconv.Itoa(n) + " CI run records name a repository or service Pacto cannot place on one repository; they are left out"})
	}
	return lims, q.runs.Completeness == CompletenessPartial || q.joined().unmatched > 0
}

// ReasonRepositoryCaller is the explain reason that says what calls Pacto in
// a repository's CI and why.
const ReasonRepositoryCaller = "REPOSITORY_CALLER"

// repositoryEntryOf is the repository key names, or NotFound.
func (q *Query) repositoryEntryOf(key string) (*repositoryEntry, error) {
	if e := q.repositories()[foldRepositoryKey(RepositoryKey(key))]; key != "" && e != nil {
		return e, nil
	}
	return nil, &NotFoundError{Kind: string(KindRepository), ID: key}
}

// repositoryGaps are the adoption items of repository e, severity first.
func (q *Query) repositoryGaps(e *repositoryEntry) *AttentionList {
	return q.attentionList(q.collectAttention(), AttentionFilter{Kind: string(KindRepository), Key: e.key, Limit: MaxAttentionLimit})
}

// explainRepository explains a repository: what calls Pacto in its CI and
// why (from its newest attested revision when one is), each adoption gap
// worded with how its service names it, and what the answer cannot tell.
// Its status is its last plan's state.
func (q *Query) explainRepository(key string) (*ExplainResult, error) {
	e, err := q.repositoryEntryOf(key)
	if err != nil {
		return nil, err
	}
	ref := q.repositoryRef(e)
	res := &ExplainResult{Meta: q.meta(), Subject: e.key, Kind: string(KindRepository), Status: ref.Status, Reasons: []Reason{}}
	caller := Reason{Code: ReasonRepositoryCaller, Message: "caller " + e.caller + ": " + e.reason}
	if e.newest != nil {
		caller.Source = string(e.newest.Key)
	}
	res.Reasons = append(res.Reasons, caller)
	for _, it := range q.repositoryGaps(e).Items {
		res.Reasons = append(res.Reasons, Reason{Code: it.Code, Message: it.Reason, Source: it.Source})
	}
	lims, partial := q.repositoryLimitations()
	for _, l := range lims {
		res.Reasons = append(res.Reasons, Reason{Code: l.Code, Message: l.Message})
	}
	res.Meta.Limitations = append(res.Meta.Limitations, lims...)
	if partial {
		res.Meta.Completeness = partialOf(res.Meta.Completeness)
	}
	sortReasons(res.Reasons[1:])
	return res, nil
}

// relatedRepository is a repository's services, their owners and its
// adoption gaps, each gap drilling in to its newest attested revision (else
// the rung that named it) and out to its service's consumers.
func (q *Query) relatedRepository(key string) (*Related, map[string]relatedSource, error) {
	e, err := q.repositoryEntryOf(key)
	if err != nil {
		return nil, nil, err
	}
	d, _ := q.repositoryDetail(e.key) // e exists, so the detail does
	r := d.Repository
	in := Origin{}
	if e.newest != nil {
		rev := revisionEntityRef(e.newest)
		in = Origin{Revision: &rev, Publisher: e.newest.Provenance.Signature.Signer, Signature: e.newest.Provenance.Signature.Status}
	}
	out := map[ServiceKey]Impact{}
	l := q.repositoryGaps(e)
	gaps := make([]RelatedItem, 0, len(l.Items))
	for _, it := range l.Items {
		sk := ServiceKey(it.Service)
		if _, ok := out[sk]; !ok {
			out[sk] = q.serviceImpact(sk)
		}
		drill := &Drill{In: in, Out: out[sk]}
		drill.In.Source = it.Source
		gaps = append(gaps, RelatedItem{Entity: it.Entity, Code: it.Code, Note: it.Summary, Drill: drill})
	}
	return &Related{Meta: d.Meta, Entity: d.Entity}, map[string]relatedSource{
		RelatedServices:  {items: refItems(r.Services, r.Facts.Provenance), total: r.ServicesTotal, hidden: r.Facts.HiddenServices},
		RelatedOwners:    {items: refItems(r.Owners, ProvenanceDeclared), total: len(r.Owners)},
		RelatedAttention: {items: gaps, total: l.Total, sorted: true},
	}, nil
}

// serviceImpact is who a change of service sk reaches: its direct
// consumers, with no revision change to analyse.
func (q *Query) serviceImpact(sk ServiceKey) Impact {
	d, _ := q.serviceDetail(string(sk)) // a gap names a service of the snapshot
	c := &serviceCtx{key: sk, self: d.Entity, detail: d.Service, meta: d.Meta.Completeness}
	c.consumers = q.relatedConsumers(c)
	return c.impact("", "")
}
