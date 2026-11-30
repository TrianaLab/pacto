package fleet

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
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

// PactoActionsWorkflow is the shared reusable workflow pacto ci init calls:
// a certificate names it, at the caller's pin, as its subject.
const PactoActionsWorkflow = "TrianaLab/pacto-actions/.github/workflows/ci.yml"

// The callers of a repository's CI (see [RepositoryFacts.Caller]).
const (
	// CallerV2 is the pacto-actions reusable workflow pacto ci init writes.
	CallerV2 = "v2"
	// CallerV1 is a GitHub workflow of the repository itself: the v1 action
	// or a hand-written workflow.
	CallerV1 = "v1"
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
}

// RepositoryFacts is what a repository row knows: who calls its CI, its last
// plan, its services and owners and where Pacto knows it from.
type RepositoryFacts struct {
	Caller       string       `json:"caller" enum:"v2,v1,none,unknown" doc:"What calls Pacto in its CI: v2 the pacto-actions reusable workflow, v1 a workflow of the repository itself, none a checked absence, unknown when Pacto cannot tell"`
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
	// rung a gap may come from.
	gapServices map[ServiceKey]bool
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
			e = &repositoryEntry{key: key, rungs: map[string]bool{}, services: map[ServiceKey]bool{}, gapServices: map[ServiceKey]bool{}}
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
			if gapRungs[r.Rung] && !s.Inferred() && !s.Template {
				e.gapServices[s.Key] = true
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
		case strings.HasPrefix(sig.Signer, "https://github.com/"+PactoActionsWorkflow+"@"):
			return CallerV2, "its newest verified publish was signed by the pacto-actions reusable workflow"
		case strings.HasPrefix(sig.Signer, strings.TrimSuffix(sig.SignerRepository, "/")+"/.github/workflows/"):
			return CallerV1, "its newest verified publish was signed by a workflow of the repository itself"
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

// repositoryRef is e's list row.
func (q *Query) repositoryRef(e *repositoryEntry) EntityRef {
	keys := slices.Sorted(maps.Keys(e.services))
	owners := map[string]bool{}
	for _, sk := range keys {
		for _, o := range q.ownerClaimsOf(q.snap.Services[sk]).keys {
			owners[o] = true
		}
	}
	prov, label, secondary := ProvenanceInferred, e.key, ""
	if e.attested {
		prov = ProvenanceAttested
	}
	if i := strings.LastIndexByte(e.key, '/'); i >= 0 {
		label, secondary = e.key[i+1:], e.key[:i]
	}
	shown, _, _ := boundSlice(keys, maxRepositoryPreview)
	ownerKeys, _, _ := boundSlice(slices.Sorted(maps.Keys(owners)), maxRepositoryPreview)
	facts := &RepositoryFacts{
		Caller: e.caller, CallerReason: e.reason, Plan: CIPlan{State: PlanUnknown},
		Services: shown, ServicesTotal: len(keys), HiddenServices: q.snap.hiddenRepositoryServices[foldRepositoryKey(e.key)],
		Owners: ownerKeys, Provenance: prov, Rungs: slices.Sorted(maps.Keys(e.rungs)), Gap: e.gap(),
	}
	return EntityRef{Kind: KindRepository, Key: e.key, Label: label, Secondary: secondary, Status: PlanUnknown,
		Services: len(keys), RepositoryFacts: facts}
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
		n += b2i(!s.Inferred() && !s.Template && !named[k])
	}
	return n
}

// repositoryLimitations is what a repository answer cannot tell: the
// declared services no source names a repository for.
func (q *Query) repositoryLimitations() []Limitation {
	n := q.servicesWithoutRepository()
	if n == 0 {
		return nil
	}
	what := strconv.Itoa(n) + " declared services have"
	if n == 1 {
		what = "1 declared service has"
	}
	return []Limitation{{Code: LimitationRepositoryUnknownForServices,
		Message: what + " no known repository: no verified CI publish and no pacto.inferred.yaml names one, so whether they have CI is unknown"}}
}

// repositoryMeta is productMetaWith for a repository answer: partial when
// declared services have no known repository.
func (q *Query) repositoryMeta() ProductMeta {
	lims := q.repositoryLimitations()
	meta := q.productMetaWith(lims)
	if lims != nil {
		meta.Completeness = partialOf(meta.Completeness)
	}
	return meta
}

// repositoryDetail is the detail of the repository key names.
func (q *Query) repositoryDetail(key string) (*EntityDetail, error) {
	e := q.repositories()[foldRepositoryKey(RepositoryKey(key))]
	if key == "" || e == nil {
		return nil, &NotFoundError{Kind: string(KindRepository), ID: key}
	}
	ref := q.repositoryRef(e)
	return &EntityDetail{Meta: q.repositoryMeta(), Entity: ref, Status: ref.Status}, nil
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
		rev := q.snap.Revisions[RevisionKey(r.Key)]
		inf := inferredRepository(rev)
		return foldRepositoryKey(attestedRepository(rev)) == want || inf != nil && foldRepositoryKey(RepositoryKey(inf.URL)) == want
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
	V2      int `json:"v2"`
	V1      int `json:"v1"`
	None    int `json:"none"`
	Unknown int `json:"unknown"`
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
	callers := map[string]*int{CallerV2: &t.ByCaller.V2, CallerV1: &t.ByCaller.V1, CallerNone: &t.ByCaller.None, CallerUnknown: &t.ByCaller.Unknown}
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

// validCaller reports whether s is a caller filter value.
func validCaller(s string) bool {
	return s == CallerV2 || s == CallerV1 || s == CallerNone || s == CallerUnknown
}

// validPlan reports whether s is a plan filter value.
func validPlan(s string) bool {
	return s == PlanClear || s == PlanBlocked || s == PlanUnverified || s == PlanNone || s == PlanUnknown
}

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
