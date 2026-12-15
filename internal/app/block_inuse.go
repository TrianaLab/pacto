package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// blockUses is who uses the block r names in the caller's fleet view (the
// declare request's fleet, else the fleet the block's registry publishes):
// the consumers of an offering's providers, or of a service, keeping, when
// r names a version to retire, those whose range accepts it and no other
// version, and every caller observed or inferred to call them, whose range
// is unknown, so it counts for a delete and a retire. A consumer the view
// hides is counted, never named, and so is a provider of the offering it
// hides. For a golden path, the services whose service.origin names any
// revision of it. For a cluster member, the environments placed on it and
// the placements that target it (memberUses). Offering uses read in part are
// a *block.PartialUses with the uses read. A fleet read in part for any other reason, or one that
// holds no such service, is an error: who uses the block is then unknown.
func (s *Service) blockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	switch kind {
	case block.KindSource:
		return s.sourceUses(ctx, r)
	case block.KindPlacement:
		return s.placementUses(ctx, r)
	case block.KindLadder:
		return s.ladderUses(ctx, r)
	case block.KindStage:
		return s.stageUses(ctx, r)
	case block.KindClusterMember:
		placements, err := s.memberPlacements(ctx, r)
		if err != nil {
			return nil, err
		}
		members, read := s.producerMembers(ctx)
		return memberUses(members, read, r, placements)
	}
	return s.fleetBlockUses(ctx, kind, r)
}

// placementUses is what keeps the placement r names: the platform map the
// caller read still listing the environment it places, at
// environments.<env>, so an environment leaves the map before where it runs
// does. An unread map or placement is never "not in use"; a name no
// placement was published under places nothing.
func (s *Service) placementUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	m := BlockCallerOf(ctx).Map
	if m == nil {
		return nil, errors.New("the platform map was not read")
	}
	doc, _, err := s.readDeclaration(ctx, placementStore(path.Dir(r.Repo), path.Base(r.Repo)), "")
	if err != nil {
		return nil, err
	}
	env, _ := doc["environment"].(string)
	if env != "" && slices.ContainsFunc(m.Environments, func(e block.MapEnvironment) bool { return e.Name == env }) {
		return []block.Use{{Environment: env, Place: "environments." + env}}, nil
	}
	return nil, nil
}

// ladderUses is who follows the ladder r names under the platform map the
// caller read (PlatformMap.LadderOf over each service's newest contract in
// the caller's fleet view), or any ladder of it when r names the map
// itself. A service whose contract was not read, or one a label rule
// over labels Pacto does not read leaves unplaced, may follow it, so it
// counts; so does a service the caller cannot see, counted, never named.
func (s *Service) ladderUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	m := BlockCallerOf(ctx).Map
	if m == nil {
		return nil, errors.New("the platform map was not read")
	}
	snap, err := s.useSnapshot(ctx, r.Repo)
	if err != nil {
		return nil, err
	}
	return followers(*m, snap, path.Base(r.Repo)), nil
}

// followers is ladderUses over m and snap for the ladder name.
func followers(m block.PlatformMap, snap *fleet.FleetSnapshot, name string) []block.Use {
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
		rev := fleet.NewestRevision(snap, rec, func(r *fleet.ContractRevision) bool { return r.Contract != nil })
		if rev == nil {
			out = append(out, block.Use{Service: rec.Name, Place: rec.Name + " (its contract was not read)"})
			continue
		}
		l, _ := m.LadderOf(block.LadderSubjectOf(rev.Contract.Service))
		if l.Name == name || whole && l.Name != "" || l.Name == "" && byLabel {
			out = append(out, block.Use{Service: rec.Name})
		}
	}
	if slices.ContainsFunc(snap.Limitations, func(l fleet.Limitation) bool { return l.Code == fleet.LimitationHiddenByPermissions }) {
		out = append(out, block.Use{Hidden: true})
	}
	return out
}

// fleetBlockUses is blockUses for the kinds the fleet answers: an offering,
// a service and a golden path.
func (s *Service) fleetBlockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	snap, err := s.useSnapshot(ctx, r.Repo)
	if err != nil {
		return nil, err
	}
	return snapUses(snap, kind, r)
}

// useSnapshot is the caller's fleet view the uses of a block in repo are
// read from: the caller's own, else the fleet of repo's registry path; a
// view read in part is an error, never fewer uses.
func (s *Service) useSnapshot(ctx context.Context, repo string) (*fleet.FleetSnapshot, error) {
	snap := BlockCallerOf(ctx).Declare.Fleet
	if snap == nil {
		var err error
		// The registry's services, from its organization index, are who
		// consumes an offering or a service: its listing alone holds only
		// offerings and golden paths.
		dir := path.Dir(repo)
		if snap, err = s.Fleet(ctx, FleetOptions{ReadIndex: oci.InstallationRepository(dir, oci.IndexRepository), Discover: []string{dir}}); err != nil {
			return nil, err
		}
	}
	if gap := readGap(snap); gap != "" {
		return nil, errors.New("the fleet was read in part (" + gap + ")")
	}
	return snap, nil
}

// offeringProviders is every service of snap that provides the offering name.
func offeringProviders(snap *fleet.FleetSnapshot, name string) []fleet.ServiceKey {
	var out []fleet.ServiceKey
	for _, svc := range snap.Services {
		if svc.Offering == name {
			out = append(out, svc.Key)
		}
	}
	return out
}

// snapUses is fleetBlockUses over snap.
func snapUses(snap *fleet.FleetSnapshot, kind block.Kind, r block.Ref) ([]block.Use, error) {
	q, name := fleet.NewQuery(snap), path.Base(r.Repo)
	providers, hidden := []fleet.ServiceKey{fleet.NewServiceKeyDomain(contract.OCIDomain(r.Repo), name)}, 0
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
		providers, hidden = offeringProviders(snap, name), q.HiddenProviders(name)
	}
	var out []block.Use
	var names []string
	partial := ""
	switch kind {
	case block.KindOffering:
		out, partial = offeringUses(q, snap, providers)
	case block.KindService:
		out, partial = serviceRefUses(snap, providers[0])
	}
	if kind != block.KindOffering {
		names = consumersOf(q, snap, providers, kind == block.KindService && r.Version != "", r.Version)
	}
	for _, n := range slices.Concat(names, callersOf(snap, providers)) {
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

// serviceRefUses is a use per service reference (fleet.RelationshipServiceRef)
// to provider that the newest contract read of a service sets, sorted by
// place: the configuration and path it sets (Via), the name it uses, and
// the environment and cluster of the consumer's target in the edge's
// cluster. A configuration of such a contract whose slots do not read,
// and that names provider anywhere in its values, makes the answer
// partial: whether it uses provider is unknown.
func serviceRefUses(snap *fleet.FleetSnapshot, provider fleet.ServiceKey) ([]block.Use, string) {
	var out []block.Use
	_, name := fleet.ParseServiceKey(provider)
	newest := map[fleet.ServiceKey]*fleet.ContractRevision{}
	for key, rec := range snap.Services {
		newest[key] = fleet.NewestRevision(snap, rec, func(r *fleet.ContractRevision) bool { return r.Contract != nil })
	}
	for _, rel := range snap.Relationships {
		rec := snap.Services[rel.FromService]
		if rel.Type != fleet.RelationshipServiceRef || rel.ToService != provider || newest[rel.FromService] == nil || newest[rel.FromService].Key != rel.FromRevision {
			continue
		}
		serves, _, _ := fleet.UsedName(snap, rel)
		env, cluster := consumerPlace(snap, rec, rel.Cluster)
		out = append(out, block.Use{Service: rec.Name, Environment: env, Cluster: cluster, Serves: serves, Via: rel.Via, Place: usePlace(rec, env, cluster, rel.Via)})
	}
	slices.SortFunc(out, func(a, b block.Use) int {
		return cmp.Or(strings.Compare(a.Place, b.Place), strings.Compare(a.Via, b.Via))
	})
	var unread []string
	for _, key := range slices.Sorted(maps.Keys(snap.Services)) {
		rev := newest[key]
		for _, cfg := range revConfigurations(rev) {
			if _, why := fleet.ConfigurationSlots(snap, rev, cfg.Name); why != "" && setsAnywhere(cfg.Values, name) {
				unread = append(unread, snap.Services[key].Name+" "+cfg.Name+" ("+why+")")
			}
		}
	}
	if len(unread) > 0 {
		return out, "the slots of " + strings.Join(unread, ", ") + " were not read, so whether they use " + name + " is unknown"
	}
	return out, ""
}

// usePlace names the use rec sets at via, in env and cluster:
// "payments/checkout (dev, cluster B) at telemetry.backend".
func usePlace(rec *fleet.ServiceRecord, env, cluster, via string) string {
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
func revConfigurations(rev *fleet.ContractRevision) []contract.Configuration {
	if rev == nil {
		return nil
	}
	return rev.Contract.Configurations
}

// consumerPlace is the environment and cluster of rec's target whose
// cluster is uid (any of its targets when uid is ""): the cluster's name,
// else uid. Both "" when no target matches.
func consumerPlace(snap *fleet.FleetSnapshot, rec *fleet.ServiceRecord, uid string) (env, cluster string) {
	for _, tk := range slices.Sorted(slices.Values(rec.Targets)) {
		if t := snap.Targets[tk]; t != nil && (uid == "" || t.Cluster == uid) {
			return t.Environment, cmp.Or(t.ClusterName, t.Cluster)
		}
	}
	return "", uid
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

// importedUses is, for an imported catalog, each block imported from it
// that something uses: a consumer, a caller or a dependent the view hides.
// The use names the block, never its users: removing the catalog strands
// the block itself.
func importedUses(q *fleet.Query, snap *fleet.FleetSnapshot, catalog string) []block.Use {
	var out []block.Use
	for _, k := range q.ImportedFrom(catalog) {
		p := []fleet.ServiceKey{k}
		if len(consumersOf(q, snap, p, false, ""))+len(callersOf(snap, p))+q.HiddenDependentsOf(p) > 0 {
			out = append(out, block.Use{Service: snap.Services[k].Name})
		}
	}
	return out
}

// offeringUses is a use per consumer of providers and environment it uses
// the offering in: each environment its provisioning reads in, and ""
// (it may be anywhere) when it declares none, sorted, and why the uses
// were read in part ("" when whole, usesOf).
func offeringUses(q *fleet.Query, snap *fleet.FleetSnapshot, providers []fleet.ServiceKey) ([]block.Use, string) {
	uses, partial := usesOf(q, providers)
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
		if len(u.Provisioning) == 0 || declaresNoEnvironment(snap, fleet.ServiceKey(u.Consumer.Key)) {
			add(block.Use{Service: u.Consumer.Label})
		}
	}
	slices.SortFunc(out, func(a, b block.Use) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Environment, b.Environment))
	})
	return out, partial
}

// usesOf is every use of providers the fleet reports and why it is partial
// ("" when whole): the limitations the read raises (providers reporting
// provisioning or usage that conflict), each reason named, never a use
// dropped.
func usesOf(q *fleet.Query, providers []fleet.ServiceKey) ([]fleet.OfferingUse, string) {
	var out []fleet.OfferingUse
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

// declaresNoEnvironment says the newest contract of the service key names
// declares no environment, or is not read: it may run anywhere.
func declaresNoEnvironment(snap *fleet.FleetSnapshot, key fleet.ServiceKey) bool {
	rec := snap.Services[key]
	if rec == nil {
		return true
	}
	rev := fleet.NewestRevision(snap, rec, func(r *fleet.ContractRevision) bool { return r.Contract != nil })
	return rev == nil || len(rev.Contract.Environments) == 0
}

// consumersOf is the consumers of providers by name, sorted; with
// retiring set only those whose range accepts version and no other.
func consumersOf(q *fleet.Query, snap *fleet.FleetSnapshot, providers []fleet.ServiceKey, retiring bool, version string) []string {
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

// callersOf is who calls providers by what Pacto observed or inferred and
// declares no dependency on them: the services at the other end of an
// observed or inferred edge the view shows, and the callers no contract
// describes, sorted. None declares a range, so none says it accepts another
// version; a caller that declares one is judged by it (consumersOf).
func callersOf(snap *fleet.FleetSnapshot, providers []fleet.ServiceKey) []string {
	declared := map[[2]fleet.ServiceKey]bool{}
	for _, rel := range snap.Relationships {
		if rel.Provenance == fleet.ProvenanceDeclared {
			declared[[2]fleet.ServiceKey{rel.FromService, rel.ToService}] = true
		}
	}
	var names []string
	for _, rel := range slices.Concat(snap.Relationships, snap.InferredRelationships) {
		if rel.Provenance == fleet.ProvenanceDeclared || rel.Hidden || rel.FromService == rel.ToService || !slices.Contains(providers, rel.ToService) ||
			declared[[2]fleet.ServiceKey{rel.FromService, rel.ToService}] {
			continue
		}
		name := string(rel.FromService)
		if rec := snap.Services[rel.FromService]; rec != nil {
			name = rec.Name
		}
		names = append(names, name)
	}
	for _, c := range snap.UncontractedCallers {
		if slices.Contains(providers, c.ToService) {
			names = append(names, c.Caller)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// readGap is why snap may miss a use, "" when it is complete or misses only
// what the caller's permissions hide, which blockUses counts.
func readGap(snap *fleet.FleetSnapshot) string {
	return gapIgnoring(snap, fleet.LimitationHiddenByPermissions)
}

// environmentGap is why snap may not say whether an environment exists:
// readGap, but an owner claim a revision makes is never one, since who owns
// a service says nothing of which environments are declared.
func environmentGap(snap *fleet.FleetSnapshot) string {
	return gapIgnoring(snap, fleet.LimitationHiddenByPermissions, fleet.LimitationOwnerDeclarationUnverified, fleet.LimitationOwnerDeclarationRefused)
}

// gapIgnoring is the first limitation that makes snap partial, skip aside:
// "" when snap is complete or partial only for skip, and its completeness
// when no limitation says why.
func gapIgnoring(snap *fleet.FleetSnapshot, skip ...string) string {
	if snap.Completeness == fleet.CompletenessComplete {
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
func versionsOf(snap *fleet.FleetSnapshot, provider fleet.ServiceKey) []string {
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
	if fleet.CheckRange(rng, version) == fleet.RangeUnsatisfied {
		return false
	}
	return !slices.ContainsFunc(all, func(v string) bool { return v != version && fleet.CheckRange(rng, v) == fleet.RangeSatisfied })
}

// originUses is every service whose service.origin names a revision of
// the golden path key (published at repo): one its origin resolves to, or
// one whose origin reference names repo though no revision in the view
// resolves it, sorted, then the services the caller cannot see counted.
func originUses(snap *fleet.FleetSnapshot, key fleet.ServiceKey, repo string) []block.Use {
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
