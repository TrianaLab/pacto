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
	"github.com/trianalab/pacto/v5/pkg/schemax"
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
	if kind == block.KindOffering {
		out, partial = offeringUses(q, snap, providers)
	} else {
		names = blockConsumers(q, snap, providers, kind == block.KindService && r.Version != "", r.Version)
	}
	for _, n := range slices.Concat(names, blockCallers(snap, providers)) {
		if !slices.ContainsFunc(out, func(u block.Use) bool { return u.Service == n }) {
			out = append(out, block.Use{Service: n})
		}
	}
	if kind == block.KindService {
		out = append(out, routeUses(snap, name)...)
	}
	for range hidden + q.HiddenDependentsOf(providers) {
		out = append(out, block.Use{Hidden: true})
	}
	if partial != "" {
		return out, &block.PartialUses{Uses: out, Reason: partial}
	}
	return out, nil
}

// RouteBehind is one route a gateway service serves: the service whose
// newest contract names the gateway and the route's configuration.
type RouteBehind struct {
	Service       string `json:"service"`
	Configuration string `json:"route"`
}

// routesBehind are the routes behind the service s as its detail lists
// them; none when s's newest contract owns no gateway (no configuration sets
// listeners, which the gateway offering requires), so the walk over every
// service runs for a gateway only.
func routesBehind(snap *FleetSnapshot, s *ServiceRecord) []RouteBehind {
	rev := NewestRevision(snap, s, func(r *ContractRevision) bool { return r.Contract != nil })
	if rev == nil || !slices.ContainsFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Values["listeners"] != nil }) {
		return nil
	}
	var out []RouteBehind
	for _, u := range routeUses(snap, s.Name) {
		out = append(out, RouteBehind{Service: u.Service, Configuration: u.Route})
	}
	return out
}

// routeUses is a use per route behind the gateway service gateway: each
// configuration of a service's newest contract read whose values.gateway
// names it (the one property x-pacto-service may close), sorted by
// service and route.
func routeUses(snap *FleetSnapshot, gateway string) []block.Use {
	var out []block.Use
	for _, key := range slices.Sorted(maps.Keys(snap.Services)) {
		rec := snap.Services[key]
		rev := NewestRevision(snap, rec, func(r *ContractRevision) bool { return r.Contract != nil })
		if rev == nil {
			continue
		}
		for _, cfg := range rev.Contract.Configurations {
			if cfg.Values[schemax.GatewayProperty] == gateway {
				out = append(out, block.Use{Service: rec.Name, Place: rec.Name + " route " + cfg.Name, Route: cfg.Name})
			}
		}
	}
	return out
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
	return routesBehind(q.snap, s)
}

// LadderFollowers is who follows the ladder name under the platform map m
// (PlatformMap.LadderOf over each service's newest contract in snap), or
// any ladder of m when name names none of them (the map itself). A service
// whose contract was not read, or one a label rule over labels Pacto does
// not read leaves unplaced, may follow it, so it counts; so does a service
// the view hides, counted, never named. A golden path and an inferred
// service follow none.
func LadderFollowers(m block.PlatformMap, snap *FleetSnapshot, name string) []block.Use {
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
		l, _ := m.LadderOf(block.LadderSubjectOf(rev.Contract.Service))
		if l.Name == name || whole && l.Name != "" || l.Name == "" && byLabel {
			out = append(out, block.Use{Service: rec.Name})
		}
	}
	if slices.ContainsFunc(snap.Limitations, func(l Limitation) bool { return l.Code == LimitationHiddenByPermissions }) {
		out = append(out, block.Use{Hidden: true})
	}
	return out
}
