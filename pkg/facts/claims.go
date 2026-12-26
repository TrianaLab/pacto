package facts

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// service.claims (convergence round 1, RC06, R11-04): each offering one
// service claims (object: its name), with the phase its provider reports for
// the claim and the one tone and word every surface says it in. A claim its
// provider has only requested reads "Claimed, not created", never
// "Creating": only provisioning creates it.

func init() {
	defs["service.claims"] = Def{Unit: "claim", Scopes: []string{sObject}, rows: count(serviceClaims)}
}

// claimWords is a phase bucket's tone and word.
var claimWords = map[string][2]string{
	fleet.PhaseBucketReady:        {"ok", "OK"},
	fleet.PhaseBucketFailed:       {"err", "Problem"},
	fleet.PhaseBucketProvisioning: {"warn", "Creating"},
	fleet.PhaseBucketRequested:    {"warn", "Claimed, not created"},
	fleet.PhaseBucketDeleting:     {"warn", "Deleting"},
	fleet.PhaseBucketUnknown:      {"unknown", "Can't tell"},
}

// serviceClaims is one row per offering a resolved dependency of the service
// is a provider of, each once: "<offering>\t<phase>\t<tone>\t<word>".
func serviceClaims(q *fleet.Query, s Scope) ([]string, error) {
	v, err := q.GetService(s.Object)
	if err != nil {
		return nil, &Error{"no service " + s.Object + " in this view"}
	}
	snap := q.SnapshotForSerialization()
	seen := map[string]bool{}
	var rows []string
	for _, r := range v.Dependencies {
		p := snap.Services[r.ToService]
		if p == nil || p.Offering == "" || seen[p.Offering] {
			continue
		}
		seen[p.Offering] = true
		ph := q.ClaimPhase(v.Service.Key, p.Offering)
		w := claimWords[ph]
		rows = append(rows, p.Offering+"\t"+ph+"\t"+w[0]+"\t"+w[1])
	}
	return rows, nil
}

// The one owner per object (unified audit round 13, R13-01, RC85): every permission, header and "Who publishes" line
// reads the team that owns an object from here, by the object's reference, so no page computes an owner of its own.
// A reference is kind:name (service:orders, external:stripe, stage:orders/prod, databox:orders/database), team:<name>
// for what a named team owns (team:platform), or mine for something new the reader makes (a new service).

// Ownership is who owns one object: Teams (no team- prefix, sorted; several when its claims disagree) and Known (false:
// Pacto cannot tell). Known with no Teams is an object nobody owns yet, which a person on a team may claim.
type Ownership struct {
	Teams []string
	Known bool
}

// serviceKinds are the reference kinds whose owner is the owner of the service their name starts with (a Stage's and a
// data box's name is <service>/<rest>); a new one is its maker's. catalogKinds are the platform's catalog entries a team
// may own through their contract (an offering, a golden path): the declared owner when the fleet reads one, else team
// platform. Every other kind is a platform object, owned by team platform.
var (
	serviceKinds = map[string]bool{"service": true, "external": true, "canvas": true, "stage": true, "databox": true, "external system": true}
	catalogKinds = map[string]bool{"offering": true, "golden-path": true, "golden path": true}
)

// TeamName is a team reference in the one form every record is keyed by (R13-08, RC38): team-commerce, team/commerce,
// commerce-team and team:commerce all read commerce.
func TeamName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"team:", "team-", "team/"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimSuffix(s, "-team")
}

// ObjectOwner is who owns the object ref names, for caller c (whose teams own what they make new).
func ObjectOwner(q *fleet.Query, c *Caller, ref string) Ownership {
	kind, name, _ := strings.Cut(ref, ":")
	switch {
	case ref == "mine":
		if c != nil && len(c.Teams) > 0 {
			return Ownership{Teams: []string{TeamName(c.Teams[0])}, Known: true}
		}
		return Ownership{Teams: []string{"platform"}, Known: true}
	case kind == "team":
		return Ownership{Teams: []string{TeamName(name)}, Known: name != ""}
	case !serviceKinds[kind] && !catalogKinds[kind]:
		return Ownership{Teams: []string{"platform"}, Known: true}
	case q == nil:
		return Ownership{}
	}
	if kind == "external" || kind == "external system" {
		if teams, found := externalOwnerTeams(q, name); found {
			return Ownership{Teams: teams, Known: true}
		}
		// an outside system this view does not read: its owner is unknown, never the reader's
		return Ownership{}
	}
	svc, _, _ := strings.Cut(name, "/")
	owners, _ := q.Memo("facts.objectOwners", func() any { return serviceOwnerTeams(q) }).(map[string][]string)
	teams, found := owners[svc]
	if catalogKinds[kind] && len(teams) == 0 {
		return Ownership{Teams: []string{"platform"}, Known: true}
	}
	if !found {
		// an object Pacto reads nothing of is a new one: whoever makes it owns it
		return ObjectOwner(q, c, "mine")
	}
	return Ownership{Teams: teams, Known: true}
}

// serviceOwnerTeams is each service's owning teams by name (empty: nobody owns it), from its declared owner team. An
// outside system and every contract that stands for it read the system's one owner record (fleet ExternalRecord.Owner,
// RC84), by the system's key and by each contract's name, so its page, the contract's page and every permission agree.
func serviceOwnerTeams(q *fleet.Query) map[string][]string {
	out := map[string][]string{}
	snap := q.SnapshotForSerialization()
	for _, s := range snap.Services {
		if s.External != "" {
			out[s.Name], _ = externalOwnerTeams(q, string(s.External))
			continue
		}
		teams := out[s.Name]
		if t := TeamName(s.Owner.Team); t != "" && !slices.Contains(teams, t) {
			teams = append(teams, t)
			slices.Sort(teams)
		}
		out[s.Name] = teams
	}
	return out
}

// externalOwnerTeams is an outside system's owning teams by its key (empty: nobody owns it), from its one owner record.
func externalOwnerTeams(q *fleet.Query, key string) ([]string, bool) {
	rec := q.SnapshotForSerialization().Externals[fleet.ExternalKey(key)]
	if rec == nil {
		return nil, false
	}
	if t, ok := strings.CutPrefix(rec.Owner(), "team:"); ok {
		return []string{TeamName(t)}, true
	}
	return []string{}, true
}

func init() {
	// object: an object reference (kind:name, team:<name> or mine). One row per owning team, none when nobody owns it
	// (known: a person on a team may claim it); unknown when Pacto cannot tell. Every owner line and permission reads it.
	defs["object.owner"] = Def{Unit: "team", Scopes: []string{sObject}, rows: func(in Input, s Scope) ([]string, *float64, bool, error) {
		var c *Caller
		if in.Live != nil {
			c = in.Live.Caller
		}
		o := ObjectOwner(in.Q, c, s.Object)
		return o.Teams, nil, o.Known, nil
	}}
	liveKeys["object.owner"] = true
}
