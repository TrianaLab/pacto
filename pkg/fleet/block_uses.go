package fleet

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// ErrReadInPart is the error BlockUses answers, alone, when the fleet it
// read holds no fault of its own but was read in part: who uses the block
// beyond what it shows is unknown.
var ErrReadInPart = errors.New("the fleet was read in part")

// BlockUses is who uses the block r names in snap, the in-use answer of
// the block kernel: the consumers of an offering's providers, or of a
// service, keeping, when r names a version to retire, those whose range
// accepts it and no other version, and every caller observed or inferred
// to call them, whose range is unknown, so it counts for a delete and a
// retire. A consumer the view hides is counted, never named, and so is a
// provider of the offering it hides. For a golden path, the services whose
// service.origin names any revision of it. A fleet read in part for any
// other reason, or one that holds no such service, is an error: who uses
// the block is then unknown. Read in part, the uses the fleet does show come
// with the error, so a refusal names what it can see beside what it cannot.
func BlockUses(snap *FleetSnapshot, kind block.Kind, r block.Ref) ([]block.Use, error) {
	var gapErr error
	if gap := ReadGap(snap); gap != "" {
		gapErr = fmt.Errorf("%w (%s)", ErrReadInPart, gap)
	}
	uses, err := blockUses(snap, kind, r)
	return uses, cmp.Or(err, gapErr)
}

func blockUses(snap *FleetSnapshot, kind block.Kind, r block.Ref) ([]block.Use, error) {
	q, name := NewQuery(snap), path.Base(r.Repo)
	providers, hidden := []ServiceKey{NewServiceKeyDomain(contract.OCIDomain(r.Repo), name)}, 0
	if kind == block.KindGoldenPath {
		return originUses(snap, providers[0], r.Repo), nil
	}
	if kind == block.KindCatalog {
		return importedUses(q, snap, name), nil
	}
	if kind == block.KindService && snap.Services[providers[0]] == nil {
		return nil, errors.New("the fleet holds no service " + string(providers[0]))
	}
	if kind == block.KindOffering {
		providers, hidden = OfferingProviders(snap, name), q.HiddenProviders(name)
	}
	var out []block.Use
	var names []string
	partial := ""
	switch kind {
	case block.KindOffering:
		out, partial = offeringUses(q, snap, providers)
	case block.KindService:
		out, partial = serviceRefUses(q, providers[0])
	}
	if kind != block.KindOffering {
		names = blockConsumers(q, snap, providers, kind == block.KindService && r.Version != "", r.Version)
	}
	for _, n := range slices.Concat(names, blockCallers(snap, providers)) {
		if !slices.ContainsFunc(out, func(u block.Use) bool { return u.Service == n }) {
			out = append(out, block.Use{Service: n})
		}
	}
	for range hidden + q.HiddenDependentsOf(providers) {
		out = append(out, block.Use{Hidden: true})
	}
	if partial != "" {
		return out, &block.PartialUses{Uses: out, Reason: partial}
	}
	return out, nil
}

// RouteBehind is one configuration that sends to a service through a use:
// the service whose newest contract sets it and the configuration. On a
// gateway service these are the routes behind it.
type RouteBehind struct {
	Service       string `json:"service"`
	Configuration string `json:"route"`
}

// routesBehind are the configurations that send to the service s through
// a use (serviceRefUses), as its detail lists them; none when nothing
// does.
func routesBehind(q *Query, s *ServiceRecord) []RouteBehind {
	var out []RouteBehind
	for _, u := range q.refUses(s.Key) {
		cfg, _, _ := strings.Cut(u.Via, ".")
		out = append(out, RouteBehind{Service: u.Service, Configuration: cfg})
	}
	return out
}

// serviceRefUses is refUses of provider, partial when a configuration of
// a service's newest contract whose slots do not read names provider
// anywhere in its values: whether it uses provider is unknown.
func serviceRefUses(q *Query, provider ServiceKey) ([]block.Use, string) {
	out := q.refUses(provider)
	_, name := ParseServiceKey(provider)
	var unread []string
	for _, key := range slices.Sorted(maps.Keys(q.snap.Services)) {
		rec := q.snap.Services[key]
		rev := NewestRevision(q.snap, rec, func(r *ContractRevision) bool { return r.Contract != nil })
		for _, cfg := range revConfigurations(rev) {
			if _, why := ConfigurationSlots(q.snap, rev, cfg.Name); why != "" && setsAnywhere(cfg.Values, name) {
				unread = append(unread, rec.Name+" "+cfg.Name+" ("+why+")")
			}
		}
	}
	if len(unread) > 0 {
		return out, "the slots of " + strings.Join(unread, ", ") + " were not read, so whether they use " + name + " is unknown"
	}
	return out, ""
}

// refUses is a use per service reference to provider that the newest
// contract read of a service sets (q.serviceRefs), sorted by place: the
// configuration and path it sets (Via), the name it uses, and the
// environment and cluster of the consumer's target in the edge's cluster.
func (q *Query) refUses(provider ServiceKey) []block.Use {
	var out []block.Use
	for _, rel := range q.serviceRefs()[provider] {
		rec := q.snap.Services[rel.FromService]
		serves, _, _ := UsedName(q.snap, *rel)
		env, cluster := ConsumerPlace(q.snap, rec, rel.Cluster)
		out = append(out, block.Use{Service: rec.Name, Environment: env, Cluster: cluster, Serves: serves, Via: rel.Via, Place: usePlace(rec, env, cluster, rel.Via)})
	}
	slices.SortFunc(out, func(a, b block.Use) int {
		return cmp.Or(strings.Compare(a.Place, b.Place), strings.Compare(a.Via, b.Via))
	})
	return out
}

// serviceRefs is every service reference (RelationshipServiceRef) the
// newest contract read of a service sets, by provider, in relationship
// order, once per query: each detail, caller list and use answer reads a
// provider's own, never every relationship and every service's newest
// revision again (a caller list per change consumer read them all, 32 MiB
// per facts answer at x1000).
func (q *Query) serviceRefs() map[ServiceKey][]*Relationship {
	return q.Memo("fleet.serviceRefs", func() any { return q.buildServiceRefs() }).(map[ServiceKey][]*Relationship)
}

func (q *Query) buildServiceRefs() map[ServiceKey][]*Relationship {
	out := map[ServiceKey][]*Relationship{}
	newest := map[ServiceKey]*ContractRevision{}
	for i := range q.snap.Relationships {
		rel := &q.snap.Relationships[i]
		if rel.Type != RelationshipServiceRef {
			continue
		}
		rev, ok := newest[rel.FromService]
		if !ok {
			rev = NewestRevision(q.snap, q.snap.Services[rel.FromService], func(r *ContractRevision) bool { return r.Contract != nil })
			newest[rel.FromService] = rev
		}
		if rev != nil && rev.Key == rel.FromRevision {
			out[rel.ToService] = append(out[rel.ToService], rel)
		}
	}
	return out
}

// usePlace names the use rec sets at via, in env and cluster:
// "payments/checkout (dev, cluster B) at telemetry.backend".
func usePlace(rec *ServiceRecord, env, cluster, via string) string {
	place := rec.Name
	if rec.BusinessDomain != "" {
		place = rec.BusinessDomain + "/" + place
	}
	switch {
	case env != "" && cluster != "":
		place += " (" + env + ", cluster " + cluster + ")"
	case env != "" || cluster != "":
		place += " (" + cmp.Or(env, "cluster "+cluster) + ")"
	}
	return place + " at " + via
}

// revConfigurations are the configurations of rev, none for nil.
func revConfigurations(rev *ContractRevision) []contract.Configuration {
	if rev == nil {
		return nil
	}
	return rev.Contract.Configurations
}

// setsAnywhere reports whether v holds the string s at any depth.
func setsAnywhere(v any, s string) bool {
	switch x := v.(type) {
	case string:
		return x == s || strings.HasPrefix(x, s+"@") || strings.HasPrefix(x, s+"/")
	case map[string]any:
		for _, sub := range x {
			if setsAnywhere(sub, s) {
				return true
			}
		}
	case []any:
		for _, sub := range x {
			if setsAnywhere(sub, s) {
				return true
			}
		}
	}
	return false
}

// OfferingProviders is every service of snap that provides the offering name.
func OfferingProviders(snap *FleetSnapshot, name string) []ServiceKey {
	var out []ServiceKey
	for _, svc := range snap.Services {
		if svc.Offering == name {
			out = append(out, svc.Key)
		}
	}
	return out
}

// offeringUses is a use per consumer of providers and environment it uses
// the offering in: each environment its provisioning reads in, and ""
// (it may be anywhere) when it declares none, sorted, and why the uses
// were read in part ("" when whole, OfferingUsesOf).
func offeringUses(q *Query, snap *FleetSnapshot, providers []ServiceKey) ([]block.Use, string) {
	uses, partial := OfferingUsesOf(q, providers)
	var out []block.Use
	add := func(u block.Use) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	for _, u := range uses {
		for _, st := range u.Provisioning {
			add(block.Use{Service: u.Consumer.Label, Environment: st.Environment})
		}
		if len(u.Provisioning) == 0 || DeclaresNoEnvironment(snap, ServiceKey(u.Consumer.Key)) {
			add(block.Use{Service: u.Consumer.Label})
		}
	}
	slices.SortFunc(out, func(a, b block.Use) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Environment, b.Environment))
	})
	return out, partial
}

// OfferingUsesOf is every use of providers the fleet reports and why it is
// partial ("" when whole): the limitations the read raises (providers
// reporting provisioning or usage that conflict), each reason named, never
// a use dropped.
func OfferingUsesOf(q *Query, providers []ServiceKey) ([]OfferingUse, string) {
	var out []OfferingUse
	var reasons []string
	for _, p := range providers {
		uses, lims := q.UsesOf(p)
		out = append(out, uses...)
		for _, l := range lims {
			reasons = append(reasons, l.Message)
		}
	}
	return out, strings.Join(reasons, "; ")
}

// DeclaresNoEnvironment says the newest contract of the service key names
// declares no environment, or is not read: it may run anywhere.
func DeclaresNoEnvironment(snap *FleetSnapshot, key ServiceKey) bool {
	rec := snap.Services[key]
	if rec == nil {
		return true
	}
	rev := NewestRevision(snap, rec, func(r *ContractRevision) bool { return r.Contract != nil })
	return rev == nil || len(rev.Contract.Environments) == 0
}

// importedUses is, for an imported catalog, each block imported from it (the
// current revision's import record names the catalog) that something uses:
// a consumer, a caller or a dependent the view hides. The use names the
// block, never its users: removing the catalog strands the block itself.
func importedUses(q *Query, snap *FleetSnapshot, catalog string) []block.Use {
	var out []block.Use
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		svc := snap.Services[k]
		r := newestReadable(q.revisionsOf(svc))
		if r == nil || r.Provenance == nil || r.Provenance.Import == nil || r.Provenance.Import.Catalog != catalog {
			continue
		}
		p := []ServiceKey{k}
		if len(blockConsumers(q, snap, p, false, ""))+len(blockCallers(snap, p))+q.HiddenDependentsOf(p) > 0 {
			out = append(out, block.Use{Service: svc.Name})
		}
	}
	return out
}

// blockConsumers is the consumers of providers by name, sorted; with
// retiring set only those whose range accepts version and no other.
func blockConsumers(q *Query, snap *FleetSnapshot, providers []ServiceKey, retiring bool, version string) []string {
	var names []string
	for _, p := range providers {
		uses, _ := q.UsesOf(p)
		for _, u := range uses {
			if (!retiring || onlyVersion(u.Compatibility, version, versionsOf(snap, p))) && !slices.Contains(names, u.Consumer.Label) {
				names = append(names, u.Consumer.Label)
			}
		}
	}
	slices.Sort(names)
	return names
}

// blockCallers is who calls providers by what Pacto observed or inferred and
// declares no dependency on them: the services at the other end of an
// observed or inferred edge the view shows, and the callers no contract
// describes, sorted. None declares a range, so none says it accepts another
// version; a caller that declares one is judged by it (blockConsumers).
func blockCallers(snap *FleetSnapshot, providers []ServiceKey) []string {
	declared := map[[2]ServiceKey]bool{}
	for _, rel := range snap.Relationships {
		if rel.Provenance == ProvenanceDeclared {
			declared[[2]ServiceKey{rel.FromService, rel.ToService}] = true
		}
	}
	var names []string
	for _, rel := range slices.Concat(snap.Relationships, snap.InferredRelationships) {
		if rel.Provenance == ProvenanceDeclared || rel.Hidden || rel.FromService == rel.ToService || !slices.Contains(providers, rel.ToService) ||
			declared[[2]ServiceKey{rel.FromService, rel.ToService}] {
			continue
		}
		name := string(rel.FromService)
		if rec := snap.Services[rel.FromService]; rec != nil {
			name = rec.Name
		}
		names = append(names, readableCaller(name))
	}
	for _, c := range snap.UncontractedCallers {
		if slices.Contains(providers, c.ToService) {
			names = append(names, callerName(snap, c))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// callerName is how a person reads an uncontracted caller: the inferred
// service it is, else its workload's name and namespace, never the escaped
// cluster id of its identity.
func callerName(snap *FleetSnapshot, c UncontractedCaller) string {
	if rec := snap.Services[c.Entity]; c.Entity != "" && rec != nil {
		return readableCaller(rec.Name)
	}
	return readableCaller(c.Caller)
}

// readableCaller is a workload's [K8sCaller] identity as its name, kind and
// namespace; any other name as it is.
func readableCaller(name string) string {
	if _, ns, kind, n, ok := ParseK8sCaller(name); ok {
		return n + " (" + kind + " in " + ns + ")"
	}
	return name
}

// ReadGap is why snap may miss a use, "" when it is complete or misses only
// what the caller's permissions hide, which BlockUses counts. An owner claim
// a revision makes is never one (unified audit RC18): who owns a service
// says nothing of what it uses, and a fleet read with the owner rule (pacto
// mcp --fleet) and one read without it (pacto block plan) must answer one
// use. It is EnvironmentGap: both read the same limitations.
func ReadGap(snap *FleetSnapshot) string { return EnvironmentGap(snap) }

// EnvironmentGap is why snap may not say whether an environment exists:
// ReadGap, but an owner claim a revision makes is never one, since who owns
// a service says nothing of which environments are declared.
func EnvironmentGap(snap *FleetSnapshot) string {
	return gapIgnoring(snap, LimitationHiddenByPermissions, LimitationOwnerDeclarationUnverified, LimitationOwnerDeclarationRefused)
}

// gapIgnoring is the first limitation that makes snap partial, skip aside:
// "" when snap is complete or partial only for skip, and its completeness
// when no limitation says why.
func gapIgnoring(snap *FleetSnapshot, skip ...string) string {
	if snap.Completeness == CompletenessComplete {
		return ""
	}
	skipped := false
	for _, l := range snap.Limitations {
		switch {
		case !snap.MakesPartial(l):
		case slices.Contains(skip, l.Code):
			skipped = true
		default:
			return l.Message
		}
	}
	if skipped {
		return ""
	}
	return string(cmp.Or(snap.Completeness, "unknown"))
}

// versionsOf is every version of provider the fleet holds.
func versionsOf(snap *FleetSnapshot, provider ServiceKey) []string {
	var out []string
	for _, rev := range snap.Revisions {
		if rev.ServiceKey == provider {
			out = append(out, rev.Version)
		}
	}
	return out
}

// onlyVersion says a consumer's range may accept version and accepts no
// other version of all: a range Pacto cannot read for version counts, since
// unknown is never "accepts another".
func onlyVersion(rng, version string, all []string) bool {
	if CheckRange(rng, version) == RangeUnsatisfied {
		return false
	}
	return !slices.ContainsFunc(all, func(v string) bool { return v != version && CheckRange(rng, v) == RangeSatisfied })
}

// originUses is every service whose service.origin names a revision of
// the golden path key (published at repo): one its origin resolves to, or
// one whose origin reference names repo though no revision in the view
// resolves it, sorted, then the services the caller cannot see counted.
func originUses(snap *FleetSnapshot, key ServiceKey, repo string) []block.Use {
	revision := map[string]string{}
	for _, s := range snap.Services {
		if s.Template || s.Inferred() || s.Origin == nil {
			continue
		}
		at, version, _ := contract.SplitOCIRef(contract.TrimOCIScheme(s.Origin.Ref))
		if s.Origin.GoldenPath == key || at == repo {
			revision[s.Name] = version
		}
	}
	out := make([]block.Use, 0, len(revision))
	for _, n := range slices.Sorted(maps.Keys(revision)) {
		out = append(out, block.Use{Service: n, Revision: revision[n]})
	}
	if path := snap.Services[key]; path != nil {
		for range path.HiddenCreated {
			out = append(out, block.Use{Hidden: true})
		}
	}
	return out
}

// RoutesBehind are the routes behind the gateway service key, as its detail
// lists them; none when it owns no gateway.
func (q *Query) RoutesBehind(key ServiceKey) []RouteBehind {
	s := q.snap.Services[key]
	if s == nil {
		return nil
	}
	return routesBehind(q, s)
}

// LadderFollowers is who follows the ladder name under the platform map m
// (PlatformMap.LadderOf over each service's newest contract in snap), or
// any ladder of m when name names none of them (the map itself). A service
// whose contract was not read, or one a label rule over labels Pacto does
// not read leaves unplaced, may follow it, so it counts; so does a service
// the view hides, counted, never named. A golden path and an inferred
// service follow none.
func LadderFollowers(m block.PlatformMap, snap *FleetSnapshot, name string) []block.Use {
	return ladderFollowers(m, snap, name, nil)
}

// LadderBindingsLost is who of LadderFollowers(was, snap, name) the map
// next takes off that ladder: a follower next places by the same rule on a
// ladder next holds keeps its binding, as a rename does (the ladder's
// rules, the default included, move with it), so it does not count; every
// other follower does, an unread contract, an unknown label rule and a
// hidden service included. It is what LadderInUse counts when next drops
// the ladder.
func LadderBindingsLost(was, next block.PlatformMap, snap *FleetSnapshot, name string) []block.Use {
	return ladderFollowers(was, snap, name, func(s block.LadderSubject) bool {
		_, before := was.LadderOf(s)
		l, after := next.LadderOf(s)
		return l.Name != "" && before == after
	})
}

// ladderFollowers is LadderFollowers without the followers kept says keep
// their binding (nil keeps none).
func ladderFollowers(m block.PlatformMap, snap *FleetSnapshot, name string, kept func(block.LadderSubject) bool) []block.Use {
	whole := !slices.ContainsFunc(m.Ladders, func(l block.MapLadder) bool { return l.Name == name })
	// A label rule over labels never read leaves the ladder unknown: when no
	// rule matches, the default may be this ladder too.
	byLabel := slices.ContainsFunc(m.Assignments, func(a block.MapAssignment) bool { return a.Label != "" })
	var out []block.Use
	for _, key := range slices.Sorted(maps.Keys(snap.Services)) {
		rec := snap.Services[key]
		if rec.Template || rec.Inferred() {
			continue
		}
		rev := NewestRevision(snap, rec, func(r *ContractRevision) bool { return r.Contract != nil })
		if rev == nil {
			out = append(out, block.Use{Service: rec.Name, Place: rec.Name + " (its contract was not read)"})
			continue
		}
		subject := block.LadderSubjectOf(rev.Contract.Service)
		l, _ := m.LadderOf(subject)
		if (l.Name == name || whole && l.Name != "" || l.Name == "" && byLabel) && (kept == nil || !kept(subject)) {
			out = append(out, block.Use{Service: rec.Name})
		}
	}
	if slices.ContainsFunc(snap.Limitations, func(l Limitation) bool { return l.Code == LimitationHiddenByPermissions }) {
		out = append(out, block.Use{Hidden: true})
	}
	return out
}
