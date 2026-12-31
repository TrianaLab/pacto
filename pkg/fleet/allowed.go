package fleet

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Bounds of the allowed values a consumable parameter shows.
const (
	MaxAllowedInstallations = 8  // OfferingParameter.Allowed
	MaxAllowedValues        = 50 // AllowedPerInstallation.Values
)

// AllowedPerInstallation is the values one installation's list allows for
// a field closed against it.
type AllowedPerInstallation struct {
	Installation string   `json:"installation" doc:"The installation, by the id of the cluster its operator runs in"`
	Values       []string `json:"values" nullable:"false" doc:"The values its list allows, at most 50; empty allows nothing"`
}

// installationLists are the allowed lists of the installations a caller's
// view reads: each read one, and unknown when some installation's lists
// are not read (none was given, more than MaxAllowedInstallations were, or
// one's row is missing, hidden, stale or partial, or it advertises none).
type installationLists struct {
	read    []*InstallationDeclared
	unknown bool
}

// installationLists reads the allowed lists of ins through q, the caller's
// view, as the installation answer reads the declared block.
func (q *Query) installationLists(ins []InstallationInput) installationLists {
	shown, _, truncated := boundSlice(ins, MaxAllowedInstallations)
	out := installationLists{unknown: len(ins) == 0 || truncated}
	for _, in := range shown {
		// A stale or partial detection's lists may have changed since:
		// unread, never judged against.
		d, _, completeness := q.declared(in)
		if d == nil || d.Allowed == nil || completeness != InstallationComplete {
			out.unknown = true
			continue
		}
		out.read = append(out.read, d)
	}
	return out
}

// fill sets, on each of params closed against an installation list, the
// values that list allows per read installation, never an intersection, and
// whether some installation's list is unknown.
func (il installationLists) fill(params []OfferingParameter) {
	for i := range params {
		p := &params[i]
		if p.AllowedList == "" {
			continue
		}
		p.AllowedUnknown = il.unknown
		for _, d := range il.read {
			vals, _, _ := boundSlice(d.Allowed.Named(p.AllowedList), MaxAllowedValues)
			p.Allowed = append(p.Allowed, AllowedPerInstallation{Installation: d.ClusterID, Values: append([]string{}, vals...)})
		}
		asSchema(p)
	}
}

// asSchema reads p's allowed values as its schema would when every
// installation was read and they all allow the same non-empty list (cold
// test r2 C4): an issuer, identity provider or model as an enum, which the
// form draws as a dropdown and an agent reads as the values to pick from,
// and a host with the allowed domains in its description, since a host may
// sit under a domain. Lists that differ stay per installation only.
func asSchema(p *OfferingParameter) {
	if p.AllowedUnknown || len(p.Allowed) == 0 || len(p.Allowed[0].Values) == 0 {
		return
	}
	vals := p.Allowed[0].Values
	for _, a := range p.Allowed[1:] {
		if !slices.Equal(a.Values, vals) {
			return
		}
	}
	if p.AllowedList == schemax.AllowedDomains {
		p.Description = strings.TrimSpace(p.Description + " " + validation.AllowedHostsSentence(vals))
		return
	}
	p.Enum, p.EnumTotal = make([]any, len(vals)), len(vals)
	for i, v := range vals {
		p.Enum[i] = v
	}
}

// EnvironmentAllowed is the allowed lists of the installation environment
// env targets among ins, read through q, the caller's view: the one read
// installation whose cluster runs visible targets reporting env, else,
// when none does, the only installation ins names. nil when that is no one
// read installation: the value is then checked at plan by the gate, which
// reads its own installation's lists, and never passed here.
// ponytail: an environment reaches its installation through its targets'
// clusters; a member cluster's targets do not name their hub, so an
// environment on members of several hubs reads nil.
func (q *Query) EnvironmentAllowed(env string, ins []InstallationInput) *validation.AllowedLists {
	il := q.installationLists(ins)
	clusters := map[string]bool{}
	for _, t := range q.snap.Targets {
		if t.Environment == env && t.Cluster != "" {
			clusters[t.Cluster] = true
		}
	}
	var match []*InstallationDeclared
	for _, d := range il.read {
		if clusters[d.ClusterID] {
			match = append(match, d)
		}
	}
	switch {
	case len(match) == 1:
		return match[0].Allowed
	case len(match) == 0 && len(ins) == 1 && len(il.read) == 1:
		return il.read[0].Allowed
	}
	return nil
}
