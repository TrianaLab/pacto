package facts

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// The object and platform facts (round 12, lane facts, RC12 RC10 RC06): what
// one service, team, advisory, environment or ladder step counts, over the
// snapshot alone, so the dashboard, `pacto fleet facts` and pacto_fleet_facts
// read one function each.

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		// one service (object: its name)
		"service.callers":      {Unit: "caller", Scopes: obj, rows: count(serviceCallers)},
		"external.callers":     {Unit: "caller", Scopes: obj, rows: count(externalCallers)},
		"service.uses":         {Unit: "dependency", Many: "dependencies", Scopes: obj, rows: count(serviceUses)},
		"service.environments": {Unit: "environment", Scopes: obj, rows: live(serviceEnvironments)},
		"sbom.licences":        {Unit: "licence", Scopes: obj, rows: count(sbomLicences)},
		"golden.bundled":       {Unit: "offering", Scopes: obj, rows: count(goldenBundled)},
		// RC06: one resolved status per environment of one service, from the targets the sources report
		"status.perEnv": {Unit: "environment", Scopes: obj, rows: live(statusPerEnv)},
		// the teams and domains Home lists by attention, over the services in scope
		"teams.attention":   {Unit: "team", Scopes: viewScopes, rows: count(groupsByAttention(true))},
		"domains.attention": {Unit: "domain", Scopes: viewScopes, rows: count(groupsByAttention(false))},
		// security: every service that depends on a revision one advisory affects (object: the advisory), never a page of them
		"cve.consumers": {Unit: "consumer", Scopes: obj, rows: count(cveConsumers)},
		"sbom.missing":  {Unit: "service", Scopes: viewScopes, rows: count(sbomMissing)},
		// RC10: the platform map's ladders, environments and gates (a ladder step's gates are ladder.checks)
		// R17-03: one service's ladders (service): the ones whose path holds an environment a Stage of it runs in, the set its page,
		// its Stage page and Delivery draw
		"ladders":               {Unit: "ladder", Scopes: []string{sTeam, sDomain, sEnv, sService}, rows: live(laddersAll)},
		"platform.environments": {Unit: "environment", Scopes: nil, rows: live(platformEnvironments)},
		"platform.gates":        {Unit: "gate", Scopes: nil, rows: live(platformGates)},
		"environment.offerings": {Unit: "offering", Scopes: obj, rows: live(environmentOfferings)},
		// #706 B8: the published services with no Stage and nothing running, each with where it is delivered first
		// ("<service>\t<version>\t<first environment>\t<digest>"): Delivery's Not delivered yet and a service page's next action
		"services.undelivered": {Unit: "service", Scopes: []string{sTeam, sDomain, sService}, rows: live(servicesUndelivered)},
	} {
		defs[k] = d
	}
}

// service is the service named s.Object, or an error naming it.
func service(q *fleet.Query, s Scope) (*fleet.ServiceRecord, error) {
	sv, err := q.LookupService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	return sv, nil
}

// ServiceCaller is one service that calls another: its name and, for a
// caller routed through a gateway, the route; and how a reader sees it
// (RC10: served with the caller, so no page dresses a caller from a second
// read): whether a contract declares the call, a source observed it or both
// (Recon), the caller's compliance status, business domain, the range its
// contract accepts and whether Pacto only inferred it.
type ServiceCaller struct {
	// Key is the caller's fleet record key when it differs from Name (an
	// inferred workload's label is no key): the key its page is found by
	Name, Key, Route                     string
	Recon, Status, Domain, Compatibility string
	Inferred                             bool
}

// Callers is who calls a service (RC10), the ONE set every surface says: the
// services that depend on it (an outside system's whole caller list for a
// contract that stands for one), then the callers a source observed or
// inferred that no contract declares (as the fleet map draws them), then
// those routed through it when it is a gateway, each once by the name a
// reader sees. service.callers serves it and a change's consumers join it,
// so no surface joins declared and observed callers itself.
func Callers(q *fleet.Query, service string) ([]ServiceCaller, error) {
	v, err := q.GetService(service)
	if err != nil {
		return nil, &Error{"no service " + service + " in this view"}
	}
	snap := q.SnapshotForSerialization()
	// a caller routed through the gateway carries its (first) route however
	// else it is seen calling: the route is the caller's, never a second row
	behind := q.RoutesBehind(v.Service.Key)
	cs := &callerSet{snap: snap, at: map[string]int{}, routes: map[string]string{}}
	if len(v.Dependents) > 0 { // a declared range is a dependent's: no dependent, no range to read
		cs.compat = q.DeclaredCompatibilities(v.Service.Key)
	}
	for _, r := range slices.Backward(behind) {
		cs.routes[r.Service] = r.Configuration
	}
	// a contract that stands for an outside system (stripe-api is Stripe) is
	// called by that system's one caller list (R13-09)
	if ext := q.ExternalOfService(service); ext != "" {
		ecs, _ := q.ExternalCallers(string(ext))
		for _, c := range ecs {
			if c.Service != v.Service.Key {
				cs.add(c.Name, c.Service, reconOf(c.Provenance), c.Provenance == fleet.ProvenanceInferred)
			}
		}
	}
	for _, k := range v.Dependents {
		if sv := snap.Services[k]; sv != nil {
			cs.add(sv.Name, k, "declared", false)
		}
	}
	if g, err := q.Graph(fleet.GraphQuery{Service: string(v.Service.Key), Direction: fleet.DirectionDependents, IncludeObserved: true, MaxDepth: 1}); err == nil {
		for _, n := range g.Nodes {
			name := n.Name
			if sv := snap.Services[n.Key]; sv != nil {
				name = sv.Label()
			}
			cs.add(name, n.Key, reconOf(n.Provenance), n.Provenance == fleet.ProvenanceInferred)
		}
	}
	for _, r := range behind {
		cs.add(r.Service, "", "", false)
	}
	return cs.out, nil
}

// callerSet is the callers of one service being gathered: each once by name,
// in the order first seen, with the route each takes through a gateway.
type callerSet struct {
	snap   *fleet.FleetSnapshot
	compat map[fleet.ServiceKey]string
	at     map[string]int
	routes map[string]string
	out    []ServiceCaller
}

// add is the caller name (its record key when the fleet holds one) known by recon (declared or observed): a caller
// seen both ways reads both, once
func (cs *callerSet) add(name string, key fleet.ServiceKey, recon string, inferred bool) {
	if i, ok := cs.at[name]; ok {
		if c := &cs.out[i]; c.Recon != "" && recon != "" && c.Recon != recon {
			c.Recon = "both"
		}
		return
	}
	cs.at[name] = len(cs.out)
	c := ServiceCaller{Name: name, Route: cs.routes[name], Recon: recon, Inferred: inferred}
	if sv := cs.snap.Services[key]; sv != nil {
		if string(key) != name {
			c.Key = string(key)
		}
		c.Status, c.Domain = sv.Status, sv.BusinessDomain
		c.Inferred = c.Inferred || sv.Declaration == fleet.DeclarationInferred
		c.Compatibility = cs.compat[key]
	}
	cs.out = append(cs.out, c)
}

// reconOf is how a caller's call is known, by the provenance the fleet
// gives it: a contract declares it, a source observed (or inferred) it, or
// both.
func reconOf(provenance string) string {
	switch provenance {
	case fleet.ProvenanceDeclared:
		return "declared"
	case "declared+observed":
		return "both"
	}
	return "observed"
}

// callerRow is one caller as a row of service.callers and external.callers:
// its fields as a query string (name first), each one it has written.
func callerRow(c ServiceCaller) string {
	v := url.Values{"name": {c.Name}}
	for k, x := range map[string]string{"key": c.Key, "route": c.Route, "recon": c.Recon, "status": c.Status, "domain": c.Domain, "compatibility": c.Compatibility} {
		if x != "" {
			v.Set(k, x)
		}
	}
	if c.Inferred {
		v.Set("inferred", "true")
	}
	return v.Encode()
}

// serviceCallers is Callers as rows (callerRow).
func serviceCallers(q *fleet.Query, s Scope) ([]string, error) {
	cs, err := Callers(q, s.Object)
	rows := make([]string, len(cs))
	for i, c := range cs {
		rows[i] = callerRow(c)
	}
	return rows, err
}

// externalCallers is the one caller list of an outside system (object: its
// identity): the declared dependents of every contract that stands for it
// with its observed and inferred callers, each once by name.
func externalCallers(q *fleet.Query, s Scope) ([]string, error) {
	cs, err := q.ExternalCallers(s.Object)
	if err != nil {
		return nil, &Error{"no external system " + s.Object + " in this view"}
	}
	snap := q.SnapshotForSerialization()
	rows := make([]string, 0, len(cs))
	for _, c := range cs {
		sc := ServiceCaller{Name: c.Name, Recon: reconOf(c.Provenance), Inferred: c.Provenance == fleet.ProvenanceInferred}
		if sv := snap.Services[c.Service]; sv != nil {
			sc.Status, sc.Domain = sv.Status, sv.BusinessDomain
		}
		rows = append(rows, callerRow(sc))
	}
	return rows, nil
}

// serviceUses is what a service depends on, each once, in declaration
// order, then the shared gateway each route of its newest revision goes
// through (a route's gateway is a service it uses, pkg/prereq RoutesOf: the
// service page's Uses row says where the route answers).
func serviceUses(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	seen := map[string]bool{}
	var rows []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			rows = append(rows, name)
		}
	}
	for _, r := range v.Dependencies {
		add(r.To)
	}
	if pv, err := q.Prerequisites(fleet.PrerequisitesQuery{Service: s.Object}); err == nil {
		for _, r := range pv.Routes {
			add(r.Gateway)
		}
	}
	return rows, nil
}

// envOrder is the platform map's environments in promotion order (the first
// ladder's path, then the rest by name): the order every ladder row reads.
func envOrder(q *fleet.Query) map[string]int {
	at := map[string]int{}
	if pm := q.SnapshotForSerialization().PlatformMap; pm != nil {
		for _, l := range pm.Ladders {
			for _, e := range l.Path {
				if _, ok := at[e]; !ok {
					at[e] = len(at)
				}
			}
		}
	}
	return at
}

func byEnvOrder(q *fleet.Query, envs []string) []string {
	at := envOrder(q)
	sort.SliceStable(envs, func(i, j int) bool {
		a, aok := at[envs[i]]
		b, bok := at[envs[j]]
		if aok != bok {
			return aok
		}
		return cmp.Or(cmp.Compare(a, b), strings.Compare(envs[i], envs[j])) < 0
	})
	return envs
}

// serviceEnvironments is the environments a service is delivered to, in
// promotion order: its Stages' when Pacto reads any, else where its targets
// run (the ladder a service page draws, from the same rows).
func serviceEnvironments(in Input, s Scope) ([]string, bool, error) {
	sv, err := service(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	var envs []string
	if stages, known, _ := stagesOf(in); known {
		for _, st := range stages {
			if st.Service == sv.Name && !seen[st.Environment] {
				seen[st.Environment] = true
				envs = append(envs, st.Environment)
			}
		}
	}
	if len(envs) == 0 {
		snap := in.Q.SnapshotForSerialization()
		for _, tk := range sv.Targets {
			if t := snap.Targets[tk]; t != nil && t.Environment != "" && !seen[t.Environment] {
				seen[t.Environment] = true
				envs = append(envs, t.Environment)
			}
		}
	}
	return byEnvOrder(in.Q, envs), true, nil
}

// statusPerEnv is the one resolved status record of a service's version in
// each environment it is delivered to or runs in (RC06): object <service>,
// or <service>@<version> for one version (its newest otherwise). Each row is
// "<env>: published=<t> delivered=<t> observed=<t> conformant=<t>", every
// part OK, Problem or Unknown, each from its own fact: published from the
// revisions the registry holds, delivered from the Stage's applied version,
// observed from the version a target there reports, approved from the
// decisions people recorded on its changes, conformant from that target's
// compliance. A fact Pacto did not read is Unknown, never no; one
// state is never inferred from another.
func statusPerEnv(in Input, s Scope) ([]string, bool, error) {
	name, ver, _ := strings.Cut(s.Object, "@")
	sv, err := service(in.Q, Scope{Object: name})
	if err != nil {
		return nil, false, err
	}
	snap := in.Q.SnapshotForSerialization()
	versions := map[string]bool{}
	for _, k := range sv.Revisions {
		if r := snap.Revisions[k]; r != nil && r.Version != "" {
			versions[r.Version] = true
		}
	}
	if r := in.Q.ProviderCurrentRevision(sv.Key); ver == "" && r != nil {
		ver = r.Version
	}
	st := statusRecs{}
	st.delivered(in, sv.Name, ver)
	st.observed(snap, sv, ver)
	st.approved(in, snap, sv, ver)
	// R17-02 (rule 7, service.versionStates=>status.perEnv): what runs in each environment is service.versionStates' one
	// read (runningEnvs), named in the record, so a Stage header never says "a version Pacto cannot name" beside a ladder
	// that names it
	running := map[string][]string{}
	for v, es := range runningEnvs(in, sv) {
		for _, e := range es {
			if e != "" {
				st.get(e)
				running[e] = append(running[e], v)
			}
		}
	}
	published := "Unknown"
	if ver != "" {
		published = tri(versions[ver])
	}
	envs := byEnvOrder(in.Q, slices.Collect(maps.Keys(st)))
	rows := make([]string, len(envs))
	for i, e := range envs {
		r := st[e]
		rows[i] = fmt.Sprintf("%s: published=%s approved=%s delivered=%s observed=%s conformant=%s", e, published, r.approved, r.delivered, r.observed, r.conformant)
		if vs := running[e]; len(vs) > 0 {
			slices.SortFunc(vs, func(a, b string) int { return semver.Compare(b, a) })
			rows[i] += " version=" + strings.Join(vs, ",")
		}
	}
	return rows, true, nil
}

// statusRec is one environment's parts; statusRecs every environment's.
type statusRec struct{ approved, delivered, observed, conformant string }
type statusRecs map[string]*statusRec

func (st statusRecs) get(env string) *statusRec {
	if st[env] == nil {
		st[env] = &statusRec{"Unknown", "Unknown", "Unknown", "Unknown"}
	}
	return st[env]
}

func tri(ok bool) string {
	if ok {
		return "OK"
	}
	return "Problem"
}

// delivered is from the service's own Stage rows, which carry the version each applied.
func (st statusRecs) delivered(in Input, svc, ver string) {
	if in.Live == nil || in.Live.Offers == nil {
		return
	}
	stages, err := in.Live.Offers(svc)
	if err != nil {
		return
	}
	for _, x := range stages {
		if x.Version != "" {
			st.get(x.Environment).delivered = tri(ver == "" || x.Version == ver)
		}
	}
}

// observed is the version a target in the environment reports, and conformant that target's compliance.
func (st statusRecs) observed(snap *fleet.FleetSnapshot, sv *fleet.ServiceRecord, ver string) {
	for _, tk := range sv.Targets {
		t := snap.Targets[tk]
		if t == nil || t.Environment == "" {
			continue
		}
		r := st.get(t.Environment)
		rv := snap.Revisions[t.ContractRevision]
		if rv == nil || rv.Version == "" {
			continue
		}
		r.observed = tri(ver == "" || rv.Version == ver)
		if c, ok := map[string]string{"Compliant": "OK", "NonCompliant": "Problem", "Invalid": "Problem"}[t.Compliance]; ok {
			r.conformant = c
		}
	}
}

// approved is from approval records only (R11-04): a person's approval of the version into the environment is OK,
// a rejection Problem, and a decision that waits for a person to move it there Problem (not approved yet). A version
// delivered with no approval recorded is Unknown: delivered never stands in for approved.
// A change whose plan did not read its version is placed by the digest it moves to, among the service's revisions.
func (st statusRecs) approved(in Input, snap *fleet.FleetSnapshot, sv *fleet.ServiceRecord, ver string) {
	svc := sv.Name
	if in.Live != nil && in.Live.Approvals != nil {
		if as, err := in.Live.Approvals(); err == nil {
			st.approvalRecords(as, svc, ver, versionsByDigest(snap, sv))
		}
	}
	ds, known, _ := decisionsOf(in)
	if !known {
		return
	}
	for _, d := range ds {
		if d.Service == svc && (ver == "" || d.Version == ver) && st.get(d.Environment).approved != "OK" {
			st.get(d.Environment).approved = "Problem"
		}
	}
}

// versionsByDigest is the version of each of the service's revisions, by its digest.
func versionsByDigest(snap *fleet.FleetSnapshot, sv *fleet.ServiceRecord) map[string]string {
	byDigest := map[string]string{}
	for _, k := range sv.Revisions {
		if r := snap.Revisions[k]; r != nil && r.Digest != "" {
			byDigest[r.Digest] = r.Version
		}
	}
	return byDigest
}

// approvalRecords applies the approval records of svc (of version ver, when named) to each environment's approved.
func (st statusRecs) approvalRecords(as []Approval, svc, ver string, byDigest map[string]string) {
	for _, a := range as {
		if a.Service != svc || ver != "" && cmp.Or(a.Version, byDigest[a.Digest]) != ver {
			continue
		}
		switch r := st.get(a.Environment); {
		case a.Decision == "approve" || a.Decision == "accept-unknown":
			r.approved = "OK"
		case a.Decision == "reject" && r.approved != "OK":
			r.approved = "Problem"
		}
	}
}

// sbomLicences is the licences the SBOM of a service's current revision
// names, most packages first ("MIT: 12").
func sbomLicences(q *fleet.Query, s Scope) ([]string, error) {
	sv, err := service(q, s)
	if err != nil {
		return nil, err
	}
	r := q.ProviderCurrentRevision(sv.Key)
	if r == nil || r.SBOM == nil {
		return nil, nil
	}
	rows := make([]string, 0, len(r.SBOM.Licenses))
	for _, l := range r.SBOM.Licenses {
		rows = append(rows, fmt.Sprintf("%s: %d", l.License, l.Count))
	}
	return rows, nil
}

// goldenBundled is the offerings a golden path's dependencies request: each
// dependency whose provider provides an offering ("postgres via db").
func goldenBundled(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	snap := q.SnapshotForSerialization()
	var rows []string
	seen := map[string]bool{}
	for _, r := range v.Dependencies {
		if p := snap.Services[r.ToService]; p != nil && p.Offering != "" && !seen[p.Offering+" via "+r.To] {
			seen[p.Offering+" via "+r.To] = true
			rows = append(rows, p.Offering+" via "+r.To)
		}
	}
	return rows, nil
}

// groupsByAttention is the teams (or domains) of the services in scope, most
// services in error first, then in warning, then most services.
func groupsByAttention(team bool) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		svcs, err := inScope(q, s, "")
		if err != nil {
			return nil, err
		}
		marks, err := marksOf(q, s)
		if err != nil {
			return nil, err
		}
		type g struct{ n, err, warn int }
		groups, snap := map[string]*g{}, q.SnapshotForSerialization()
		for _, k := range svcs {
			sv := snap.Services[fleet.ServiceKey(k)] // a key inScope answers is a snapshot service
			name := sv.BusinessDomain
			if team {
				name = sv.Owner.Team
			}
			if name == "" {
				continue
			}
			x := groups[name]
			if x == nil {
				x = &g{}
				groups[name] = x
			}
			x.n++
			if marks[k] == "error" {
				x.err++
			}
			if marks[k] == "warning" {
				x.warn++
			}
		}
		rows := make([]string, 0, len(groups))
		for n := range groups {
			rows = append(rows, n)
		}
		slices.SortFunc(rows, func(a, b string) int {
			x, y := groups[a], groups[b]
			return cmp.Or(y.err-x.err, y.warn-x.warn, y.n-x.n, strings.Compare(a, b))
		})
		return rows, nil
	}
}

// cveConsumers is every service that depends on a revision the advisory
// s.Object affects or that is under investigation for it, each once by key:
// the "Who depends on them" side of the advisory, never a page of it.
func cveConsumers(q *fleet.Query, s Scope) ([]string, error) {
	deps, err := q.AffectedDependents(fleet.AffectedQuery{Query: s.Object})
	if err != nil {
		return nil, &Error{err.Error()}
	}
	return strs(deps), nil
}

// strs is keys as strings.
func strs[T ~string](keys []T) []string {
	rows := make([]string, len(keys))
	for i, k := range keys {
		rows[i] = string(k)
	}
	return rows
}

// sbomMissing is the services in scope whose current revision ships no SBOM:
// what they carry, and so their exposure to any advisory, is unknown.
func sbomMissing(q *fleet.Query, s Scope) ([]string, error) {
	svcs, err := inScope(q, s, fleet.DeclarationDeclared)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(svcs, func(k string) bool {
		r := q.ProviderCurrentRevision(fleet.ServiceKey(k))
		return r != nil && r.SBOM != nil
	}), nil
}

// laddersAll is the ladders the platform map publishes; under a team, domain or environment scope only the ones that
// scope follows: a ladder whose path holds an environment a Stage of one of its services runs in (Delivery Now's
// "Ladders 3 of 7, the ones your team follows" reads both, convergence round 3 item 7).
func laddersAll(in Input, s Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	on, known, err := scopeStageEnvironments(in, s)
	if !known || err != nil {
		return nil, known, err
	}
	var rows []string
	for _, l := range pm.Ladders {
		if on == nil || slices.ContainsFunc(l.Path, func(e string) bool { return on[e] }) {
			rows = append(rows, l.Name)
		}
	}
	return rows, true, nil
}

// scopeStageEnvironments is the environments a Stage of a service in the
// team, domain, environment or service scope s runs in; nil (known) when s
// names no scope, so every ladder is followed.
func scopeStageEnvironments(in Input, s Scope) (map[string]bool, bool, error) {
	if s.Team == "" && s.Domain == "" && s.Env == "" && s.Service == "" {
		return nil, true, nil
	}
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	names, err := stageServices(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	on := map[string]bool{}
	for _, st := range all {
		if (names == nil || names[st.Service]) && (s.Env == "" || st.Environment == s.Env) {
			on[st.Environment] = true
		}
	}
	return on, true, nil
}

func platformEnvironments(in Input, _ Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	rows := make([]string, len(pm.Environments))
	for i, e := range pm.Environments {
		rows[i] = e.Name
	}
	return rows, true, nil
}

// platformGates is every gate block a ladder step names, once per step
// ("main/staging>prod: approval").
func platformGates(in Input, _ Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	var rows []string
	for _, l := range pm.Ladders {
		for _, step := range slices.Sorted(maps.Keys(l.Gates)) {
			for _, g := range l.Gates[step] {
				rows = append(rows, l.Name+"/"+step+": "+g)
			}
		}
	}
	return rows, true, nil
}

// environmentOfferings is the offerings the platform map makes available in
// the environment s.Object.
func environmentOfferings(in Input, s Scope) ([]string, bool, error) {
	pm, known, err := platformMap(in)
	if pm == nil {
		return nil, known, err
	}
	for _, e := range pm.Environments {
		if e.Name == s.Object {
			// an environment that lists no offerings leaves every one unjudged there: unknown, never none
			return slices.Sorted(slices.Values(e.Offerings)), e.Offerings != nil, nil
		}
	}
	return nil, false, nil
}

// publishedRevision keeps a revision of a version that is published (a tried one is not).
func publishedRevision(r *fleet.ContractRevision) bool { return r.Version != "" && !r.Tried() }

// servicesUndelivered is the declared services in s whose newest version is published while no Stage delivers it: none of
// their Stages is past empty, the state of a Stage the ladder placed that never ran a version or held its first one (a
// service that runs outside Pacto has no Stage either; a platform offering is the catalog's, never a Stage's). Each row
// carries its first environment: the first rung
// of the ladder the platform map assigns it (PlatformMap.FirstEnvironment), else, with no platform map, the first rung of
// the installation ladder, as the operator places it; "" when none applies, so the row says who places it. Unknown while
// the Stages are unread.
func servicesUndelivered(in Input, s Scope) ([]string, bool, error) {
	stages, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	keys, err := inScope(in.Q, Scope{Team: s.Team, Domain: s.Domain, Service: s.Service}, fleet.DeclarationDeclared)
	if err != nil {
		return nil, false, err
	}
	pm, _, err := platformMap(in)
	if err != nil {
		return nil, false, err
	}
	installation, err := installationFirst(in, pm)
	if err != nil {
		return nil, false, err
	}
	staged := map[string]bool{}
	for _, st := range stages {
		staged[st.Service] = staged[st.Service] || st.State != "empty"
	}
	snap := in.Q.SnapshotForSerialization()
	var rows []string
	for _, k := range keys {
		sv := snap.Services[fleet.ServiceKey(k)]
		if sv == nil || sv.Template || sv.Offering != "" || staged[sv.Name] {
			continue
		}
		rev := fleet.NewestRevision(snap, sv, publishedRevision)
		if rev == nil {
			continue
		}
		first := installation
		if pm != nil {
			first = ""
			if rev.Contract != nil {
				// the labels the service carries, when read: a label rule over labels never read leaves it unplaced
				subject := block.LadderSubjectOf(rev.Contract.Service)
				if sv.Labels != nil {
					subject.Labels = sv.Labels
				}
				first = pm.FirstEnvironment(subject)
			}
		}
		rows = append(rows, sv.Name+"\t"+rev.Version+"\t"+first+"\t"+rev.Digest)
	}
	slices.Sort(rows)
	return rows, true, nil
}

// installationFirst is the first rung of the installation ladder Stages promote along while no platform map is published
// (Live.Ladders), "" with a platform map or none read.
func installationFirst(in Input, pm *block.PlatformMap) (string, error) {
	if pm != nil || in.Live == nil || in.Live.Ladders == nil {
		return "", nil
	}
	ls, err := in.Live.Ladders()
	if err != nil || len(ls) == 0 || len(ls[0].Steps) == 0 {
		return "", err
	}
	return ls[0].Steps[0].From, nil
}

// platformMap is the newest published platform map (the ladder block named
// platform-map, as Build reads it), else the one the fleet's sources read;
// nil and unknown when neither was read.
func platformMap(in Input) (*block.PlatformMap, bool, error) {
	if in.Live != nil && in.Live.Blocks != nil {
		bs, err := in.Live.Blocks("ladder")
		if err != nil {
			return nil, false, err
		}
		for _, b := range bs {
			if b.Name != "platform-map" {
				continue
			}
			var pm block.PlatformMap
			raw, err := json.Marshal(b.Values)
			if err == nil {
				err = json.Unmarshal(raw, &pm)
			}
			if err != nil {
				return nil, false, err
			}
			return &pm, true, nil
		}
	}
	if pm := in.Q.SnapshotForSerialization().PlatformMap; pm != nil {
		return pm, true, nil
	}
	return nil, false, nil
}
