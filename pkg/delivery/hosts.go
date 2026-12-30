package delivery

import (
	"cmp"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// The host rule (R15-hosts): a gateway on one cluster serves a host once,
// and several environments may share a cluster, so a host a configuration
// asks for is refused while another service, or the same service in another
// environment, holds it on the same cluster. HostsHeld is the one judge of
// it: the provision gate asks it for the Stage it delivers to
// (parametersGate), and every surface's block plan of a service's contract
// asks it for each environment the contract declares (ContractHostRefusal),
// so the CLI, MCP and the dashboard's field check give the same verdict.

// HostClaim is who asks for the hosts of a configuration and where they
// would serve: Service (its registry Domain) in Environment, on the cluster
// Cluster, "" when the caller cannot tell (see clusters). Namespace is the
// Stage's ("" with none). Snapshot is the operational graph read and
// SnapshotWhy why it could not be; Provisioned and StatusValues are as
// PlanInput carries them. Viewer says Snapshot is the requester's own view,
// so every holder it shows may be named; otherwise only one in Namespace is,
// since the requester may not see services elsewhere. Contract is the
// requester's contract, which says which of its hosts a gateway serves
// (servedHosts); nil counts every host.
type HostClaim struct {
	Service, Domain, Namespace, Environment, Cluster string
	Viewer                                           bool
	Contract                                         *contract.Contract
	Snapshot                                         *fleet.FleetSnapshot
	SnapshotWhy                                      string
	Provisioned                                      []fleet.RawProvisioning
	StatusValues                                     map[string]map[string]map[string]any
}

// HostFinding is one finding of HostsHeld: a host another holds on the same
// cluster (Held, at the dotted field Path of the values), or what Pacto
// cannot tell, which a person decides. Message says it of the configuration
// judged, Next is the step that answers it.
type HostFinding struct {
	Held                bool
	Path, Message, Next string
}

// stageClaim is the claim of the Stage in plans: its service and
// environment, on the cluster a merging reader read it from, else the
// promoter's own.
func stageClaim(in PlanInput) HostClaim {
	// The service's own domain, from To or, as its environment retires,
	// From: a retire has no To.
	var ct *contract.Contract
	if in.To.Bundle != nil {
		ct = in.To.Bundle.Contract
	}
	return HostClaim{Service: in.Stage.Service.Name, Contract: ct, Domain: contract.OCIDomain(cmp.Or(in.Spec.Params.To, in.Spec.Params.From)),
		Namespace: in.Namespace, Environment: in.Stage.Environment, Cluster: cmp.Or(in.Cluster, in.Place.Cluster),
		Snapshot: in.Snapshot, SnapshotWhy: in.ProvisionedWhy, Provisioned: in.Provisioned, StatusValues: in.StatusValues}
}

// heldNotes is the provision gate's reading of HostsHeld for the Stage: a
// held host fails with HostHeld, what Pacto cannot tell is Unknown.
func heldNotes(in PlanInput, r validation.ResolvedConfigRef, values any) []note {
	var out []note
	for _, f := range HostsHeld(stageClaim(in), r, values) {
		n := note{result: Unknown, next: f.Next, msg: "configuration " + r.Name + ": " + f.Message}
		if f.Held {
			n.result, n.code, n.msg = Fail, refusal.HostHeld, "configuration "+r.Name+": "+f.Path+": "+f.Message
		}
		out = append(out, n)
	}
	return out
}

// ContractHostRefusal is the first host the contract ct (its files fsys,
// its configuration refs resolved as refs) asks for, in any environment it
// runs in (EnvironmentsOf), that HostsHeld finds
// held: HostHeld at configurations.<name>.values.<field>, its message the
// one cause and the catalog's next step its one next step (R16-10, never
// the cause's own step glued on), nil when none is. What Pacto cannot tell refuses nothing here: the provision gate
// asks a person. claim names the service; its Environment is each one's.
func ContractHostRefusal(claim HostClaim, ct *contract.Contract, fsys fs.FS, refs validation.ConfigRefs) *refusal.Refusal {
	claims, err := contract.ClaimsOf(ct, fsys)
	if err != nil {
		return nil // the contract's own validation refuses an environment file that does not read
	}
	envs := claim.EnvironmentsOf(ct)
	claim.Contract = ct
	for _, c := range claims {
		r, ok := refs[c.Configuration]
		if !ok || r.Err != nil {
			continue
		}
		asked := map[string][]validation.AllowedValue{} // the hosts each environment judged so far asks for
		for _, env := range envs {
			claim.Environment = env
			var given any
			if v, ok := c.Environments[env]; ok {
				given = v
			}
			values := validation.EffectiveValues(c.Values, given)
			for _, f := range HostsHeld(claim, r, values) {
				if f.Held {
					return refusal.New(refusal.HostHeld, "configurations."+c.Configuration+".values."+f.Path, f.Message)
				}
			}
			if rf := claim.ownHostRefusal(c.Configuration, r, values, asked); rf != nil {
				return rf
			}
		}
	}
	return nil
}

// EnvironmentsOf is each environment ct runs in: those it declares, else
// those the fleet runs c's service in (R16-08: a contract that declares
// none asks for its values' hosts in every one of them), else the default
// environment, in a stable order.
func (c HostClaim) EnvironmentsOf(ct *contract.Contract) []string {
	var envs []string
	for _, e := range ct.Environments {
		envs = append(envs, e.Name)
	}
	if len(envs) == 0 && c.Snapshot != nil {
		seen := map[string]bool{}
		for _, t := range c.Snapshot.Targets {
			if t.Service == c.Service && (t.Domain == "" || c.Domain == "" || t.Domain == c.Domain) && t.Environment != "" && !fleet.IsPreviewEnvironment(t.Environment) && !seen[t.Environment] {
				seen[t.Environment] = true
				envs = append(envs, t.Environment)
			}
		}
		slices.Sort(envs)
	}
	if len(envs) == 0 {
		return []string{""}
	}
	return envs
}

// ownHostRefusal is the HostHeld of a host values asks for in c's
// environment that the same configuration already asks for in an earlier
// environment of asked on a cluster both share (R16-08): one gateway serves
// a host once, so each environment of a service that shares a cluster
// serves its own. Environments Pacto cannot place refuse nothing here, as
// HostsHeld counts them Unknown. It records values' hosts in asked.
func (c HostClaim) ownHostRefusal(cfg string, r validation.ResolvedConfigRef, values any, asked map[string][]validation.AllowedValue) *refusal.Refusal {
	doc, why := validation.OfferingSchema(r)
	if why != "" || c.Snapshot == nil {
		return nil
	}
	hosts := c.servedHosts(cfg, validation.AllowedValues(doc, values, schemax.AllowedDomains))
	for _, other := range slices.Sorted(maps.Keys(asked)) {
		o := c
		o.Environment = other
		if !c.sharesCluster(o) {
			continue
		}
		if taken := heldOf(hosts, asked[other]); len(taken) > 0 {
			h := taken[0]
			return refusal.New(refusal.HostHeld, "configurations."+cfg+".values."+strings.Join(h.Path, "."),
				"The host "+h.Value+" is asked for in both "+environmentName(other)+" and "+environmentName(c.Environment)+", which share a cluster: each environment of "+c.Service+" serves its own host.")
		}
	}
	asked[c.Environment] = hosts
	return nil
}

// servedHosts is the one rule of which hosts the host rule judges
// (r16-builder B1): those of hosts, asked for by configuration cfg, that a
// gateway serves publicly. A name inside the cluster or the mesh
// (validation.InClusterHost) is never a gateway's host, and neither is any
// host of a certificate no route carries (prereq.GatewayServes).
func (c HostClaim) servedHosts(cfg string, hosts []validation.AllowedValue) []validation.AllowedValue {
	if c.Contract != nil && !prereq.GatewayServes(c.Contract, cfg) {
		return nil
	}
	return slices.DeleteFunc(hosts, func(h validation.AllowedValue) bool { return validation.InClusterHost(h.Value) })
}

// sharesCluster says c's environment and o's run on a cluster both know:
// the clusters each runs in meet, or the fleet knows at most one.
func (c HostClaim) sharesCluster(o HostClaim) bool {
	if c.Snapshot.ClusterCount() <= 1 {
		return true
	}
	mine, theirs := c.clusters(), o.clusters()
	for cl := range mine {
		if theirs[cl] {
			return true
		}
	}
	return false
}

// HostsHeld judges each host values asks for, in a field of r's offering
// closed against the installation's domains, against the hosts others hold
// on the same cluster: a verified report of a resource of the same offering,
// of another service or of the same service in another environment, whose
// configuration, in the holder's revision, sets the same host at the same
// field. A holder whose values cannot be read, whose report of the host is
// stale, whose cluster Pacto cannot tell, or reports read in part, is an
// Unknown, counted, never named.
func HostsHeld(c HostClaim, r validation.ResolvedConfigRef, values any) []HostFinding {
	doc, why := validation.OfferingSchema(r)
	hosts := c.servedHosts(r.Name, validation.AllowedValues(doc, values, schemax.AllowedDomains))
	if why != "" || len(hosts) == 0 {
		return nil // the values check already asks a person when the schema cannot be read
	}
	env := environmentName(c.Environment)
	if c.Snapshot == nil || c.SnapshotWhy != "" {
		return []HostFinding{{Next: "read the provisioning reports again once their source answers",
			Message: "Pacto cannot tell whether another service holds its host in " + env + ": " + cmp.Or(c.SnapshotWhy, "no operational graph was read")}}
	}
	var out []HostFinding
	unread := map[fleet.ServiceKey]bool{}
	place, mine := c.Snapshot.ReportPlacer(), c.clusters()
	hs := holderSchemas{c: c, doc: doc, family: familyOf(r), own: ownOffering(r)}
	for _, rep := range c.holderReports() {
		hdoc, ok := hs.of(rep)
		if !ok {
			continue
		}
		same, known := c.sameCluster(place(rep), mine, rep)
		if known && !same {
			continue // another cluster's gateway serves its own hosts
		}
		held, ok := c.holderValues(rep)
		if !ok || hidesHost(hosts, held) {
			unread[rep.ServiceKey] = true
			continue
		}
		taken := heldOf(hosts, validation.AllowedValues(hdoc, held, schemax.AllowedDomains))
		if len(taken) > 0 && (!known || c.Snapshot.ReportStale(rep.ObservedAt)) {
			unread[rep.ServiceKey] = true // it held the host when it last reported, on a cluster Pacto may share
			continue
		}
		out = append(out, c.heldFindings(rep, taken)...)
	}
	if n := len(unread); n > 0 {
		out = append(out, unreadFinding(n, r.Offering.Service.Offering, env))
	}
	return out
}

// holderSchemas reads the schema whose domain fields hold a holder's
// hosts: doc, the claim's own offering's, for a holder of that offering.
type holderSchemas struct {
	c      HostClaim
	doc    map[string]any
	family string
	own    func(provider string) bool
	q      *fleet.Query
}

// of is the schema rep's holder sets its hosts in, and whether it is judged.
func (h *holderSchemas) of(rep fleet.ProvisioningRecord) (map[string]any, bool) {
	if h.own(rep.Provider) {
		return h.doc, true
	}
	// Another offering of the same interface family (a grpc-route beside an
	// http-route) serves its hosts on the same gateway, so its own schema's
	// domain fields hold them (sec-c SEC-C3-SUPPLY-02). ponytail: a holder
	// whose revision or schema the snapshot does not hold is not judged; the
	// plan reads only what the graph carries.
	if h.family == "" {
		return nil, false
	}
	if h.q == nil {
		h.q = fleet.NewQuery(h.c.Snapshot)
	}
	d, fam, ok := h.q.ConfigurationOffering(rep.ServiceKey, rep.Digest, rep.Name)
	if !ok || fam != h.family {
		return nil, false
	}
	return d, true
}

// heldFindings is a Held finding for each host of taken that rep's holder
// holds, naming the holder and where it holds it.
func (c HostClaim) heldFindings(rep fleet.ProvisioningRecord, taken []validation.AllowedValue) []HostFinding {
	name, where := c.holderName(rep), environmentName(rep.Environment)
	if rep.Environment != c.Environment {
		where += ", which shares a cluster with " + environmentName(c.Environment)
	}
	out := make([]HostFinding, 0, len(taken))
	for _, h := range taken {
		out = append(out, HostFinding{Held: true, Path: strings.Join(h.Path, "."), Next: "use another host, or ask the team of " + name + " to release it",
			Message: "The host " + h.Value + " is held by " + name + " in " + where + "."})
	}
	return out
}

// unreadFinding is the Unknown for n holders of offering whose hosts in env
// Pacto cannot read: counted, never named.
func unreadFinding(n int, offering, env string) HostFinding {
	who := strconv.Itoa(n) + " other services hold"
	if n == 1 {
		who = "1 other service holds"
	}
	return HostFinding{Next: "a person checks which hosts the other services of " + offering + " hold on the cluster of " + env,
		Message: "Pacto cannot read which host " + who + " in " + env + " or on its cluster, or its last report of it is stale"}
}

// environmentName is env as a verdict says it: the default environment is
// the one a contract that declares none runs in.
func environmentName(env string) string { return cmp.Or(env, "the default environment") }

// clusters is the set of clusters c's environment runs in: c.Cluster, else
// those c's service's targets there run in, else every cluster a target of
// that environment runs in; nil when none is known.
func (c HostClaim) clusters() map[string]bool {
	if c.Cluster != "" {
		return map[string]bool{c.Cluster: true}
	}
	own, all := map[string]bool{}, map[string]bool{}
	for _, t := range c.Snapshot.Targets {
		if t.Cluster == "" || t.Environment != c.Environment {
			continue
		}
		all[t.Cluster] = true
		if t.Service == c.Service {
			own[t.Cluster] = true
		}
	}
	switch {
	case len(own) > 0:
		return own
	case len(all) > 0:
		return all
	}
	return nil
}

// sameCluster says whether rep, placed on cluster at ("" unplaced), is on a
// cluster of mine, and whether Pacto can tell. With both sides placed it
// compares them; otherwise a report of the same environment, or any report
// of a snapshot that knows at most one cluster, shares it.
func (c HostClaim) sameCluster(at string, mine map[string]bool, rep fleet.ProvisioningRecord) (same, known bool) {
	switch {
	case at != "" && mine != nil:
		return mine[at], true
	case rep.Environment == c.Environment, c.Snapshot.ClusterCount() <= 1:
		return true, true
	}
	return false, false
}

// holderReports are the verified reports, stale ones included, of a
// configuration of any offering that another holds: another service's, or
// c's service's in another environment. HostsHeld judges those of r's own
// offering, and of another offering of its interface family. A preview's
// temporary environment (fleet.IsPreviewEnvironment) of c's own service holds
// nothing against it: it runs the draft it tries, so publishing what was tried
// is never refused by the trial itself (R16-10, RC105); another service's
// preview still holds.
func (c HostClaim) holderReports() []fleet.ProvisioningRecord {
	reps := observedReports(c.Snapshot, "")
	// The snapshot keeps only reports of the revisions it holds; a resource
	// an earlier revision provisioned, and no later provision changed, is
	// reported under that earlier revision and still holds its host.
	for _, raw := range c.Provisioned {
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
		return rep.Kind != "configuration" || c.owns(rep) && (rep.Environment == c.Environment || fleet.IsPreviewEnvironment(rep.Environment))
	})
}

// ownOffering says whether a report's provider is r's own offering.
func ownOffering(r validation.ResolvedConfigRef) func(provider string) bool {
	repo, _, _ := contract.SplitOCIRef(r.OfferingRef)
	return func(p string) bool { return p == path.Base(repo) || p == r.Offering.Service.Offering }
}

// familyOf is the interface family r's offering implements, "" when it
// implements none or it did not read.
func familyOf(r validation.ResolvedConfigRef) string {
	if r.Interface == nil || r.Interface.Contract == nil || r.Interface.Contract.Interface == nil {
		return ""
	}
	return r.Interface.Contract.Interface.Family
}

// owns reports whether rep is c's service's: its name, in the service's
// domain or in none.
func (c HostClaim) owns(rep fleet.ProvisioningRecord) bool {
	return rep.Service == c.Service && (rep.Domain == "" || rep.Domain == c.Domain)
}

// holderName is who holds rep's resource as a verdict names it: its service
// where the requester may see it (its own view, or the Stage's own
// namespace), else "another service".
func (c HostClaim) holderName(rep fleet.ProvisioningRecord) string {
	if c.Snapshot.Services[rep.ServiceKey] == nil {
		return "another service"
	}
	if ns, _, _ := strings.Cut(objectOf(rep.ExternalRef), "/"); c.Viewer || ns == c.Namespace {
		return rep.Service
	}
	return "another service"
}

// heldOf is each of hosts that held sets in any of its domain fields: one
// gateway serves a host once, whichever field names it.
func heldOf(hosts, held []validation.AllowedValue) []validation.AllowedValue {
	var out []validation.AllowedValue
	for _, h := range hosts {
		if slices.ContainsFunc(held, func(o validation.AllowedValue) bool {
			return validation.SameHost(o.Value, h.Value)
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
// that sets none.
func (c HostClaim) holderValues(rep fleet.ProvisioningRecord) (map[string]any, bool) {
	if vals, ok := c.environmentValues(rep, rep.Digest); ok {
		return vals, true
	}
	if vals, ok := c.StatusValues[rep.Digest][rep.Name]; ok {
		return vals, true
	}
	if vals, ok := c.revisionValues(rep, rep.Digest); ok {
		return vals, true
	}
	// A report of a revision the snapshot does not hold is of a resource no
	// later provision changed: the service's revision here sets its values.
	for _, rev := range c.Snapshot.Revisions {
		if rev.ServiceKey == rep.ServiceKey && rev.Digest != rep.Digest {
			if vals, ok := rev.ConfigurationValues(rep.Name, rep.Environment); ok {
				return vals, true
			}
			if vals, ok := c.StatusValues[rev.Digest][rep.Name]; ok {
				return vals, true
			}
			if vals, ok := c.revisionValues(rep, rev.Digest); ok {
				return vals, true
			}
		}
	}
	return nil, false
}

// environmentValues is what rep's configuration sets in rep's environment in
// the snapshot's revision digest of rep's service, read from its bundle;
// false when the snapshot holds no such revision with its files read.
func (c HostClaim) environmentValues(rep fleet.ProvisioningRecord, digest string) (map[string]any, bool) {
	for _, rev := range c.Snapshot.Revisions {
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
func (c HostClaim) revisionValues(rep fleet.ProvisioningRecord, digest string) (map[string]any, bool) {
	for _, rev := range c.Snapshot.Revisions {
		if rev.ServiceKey != rep.ServiceKey || rev.Digest != digest || rev.Contract == nil {
			continue
		}
		for _, cf := range rev.Contract.Configurations {
			if cf.Name == rep.Name {
				return cf.Values, true
			}
		}
	}
	return nil, false
}

// ownReport reports whether rep is the Stage's own service's.
func ownReport(in PlanInput, rep fleet.ProvisioningRecord) bool { return stageClaim(in).owns(rep) }
