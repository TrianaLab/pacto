package delivery

import (
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// fillRequests fills the uses of each request of reqs in env (fillUses) on
// a copy of its values, reading only reports of providers in domain, and is
// why a fill is unknown, in configuration order.
func fillRequests(reqs map[string]*request, env, domain string, snap *fleet.FleetSnapshot, raws []fleet.RawProvisioning) (unknown []string) {
	for _, name := range slices.Sorted(maps.Keys(reqs)) {
		r := reqs[name]
		if r == nil {
			continue
		}
		slots := schemax.Slots(r.doc)
		if len(slots) == 0 {
			continue
		}
		r.values = maps.Clone(r.values)
		var why []string
		r.filled, why = fillUses(name, r.values, slots, env, domain, snap, raws...)
		unknown = append(unknown, why...)
	}
	return unknown
}

// withFilled is values with filled, the values a change's uses filled by
// value path, set over them; values itself when there are none.
func withFilled(values map[string]any, filled map[string]string) map[string]any {
	if len(filled) == 0 {
		return values
	}
	out := maps.Clone(values)
	for k, v := range filled {
		setValue(out, k, v)
	}
	return out
}

// fillUses writes, into values (the configuration's request in env), each
// sibling a use's fills name (schemax.Slot.Fills): the status value the
// signed provisioning report of the used configuration holds. The report is
// the newest verified, Observed record of snap about the service the use
// names, in the environment it names (env when it names none), holding the
// status path, of the configuration it names when it names one. No such
// report, a stale one or reports of two configurations leave the sibling
// unset and say why in unknown, as "<configuration>.<sibling>: <reason>":
// Pacto never guesses a value. A use with no value fills nothing, so a
// sibling written by hand stays. filled is each value written, by value
// path. raws are reports the snapshot dropped for naming a revision it does
// not hold, which the used service's always is: the verified, Observed ones
// are read too. A use names a service of the consumer's own registry
// (domain, where the kernel resolved it), so only a report in domain is
// read: another domain's service of the same name never fills a value.
func fillUses(configuration string, values map[string]any, slots []schemax.Slot, env, domain string, snap *fleet.FleetSnapshot,
	raws ...fleet.RawProvisioning) (filled map[string]string, unknown []string) {
	for _, s := range slots {
		v, _ := s.Value(values).(string)
		if s.Kind != schemax.SlotUse || v == "" {
			continue
		}
		use, err := block.ParseUseValue(v)
		for _, sibling := range slices.Sorted(maps.Keys(s.Fills)) {
			at := siblingPath(s.Path, sibling)
			why := ""
			var got string
			if err != nil {
				why = err.Error()
			} else {
				got, why = filledValue(use, s.Fills[sibling], env, domain, snap, raws)
			}
			if why != "" {
				unknown = append(unknown, configuration+"."+at+": "+why)
				continue
			}
			setValue(values, at, got)
			if filled == nil {
				filled = map[string]string{}
			}
			filled[at] = got
		}
	}
	return filled, unknown
}

// filledValue is the value at the status path the newest signed report of
// the configuration use names, in domain, holds, or why there is none to
// read.
func filledValue(use block.UseValue, path, env, domain string, snap *fleet.FleetSnapshot, raws []fleet.RawProvisioning) (value, why string) {
	if use.Environment != "" {
		env = use.Environment
	}
	what := use.Service
	if use.Configuration != "" {
		what += "/" + use.Configuration
	}
	if snap == nil {
		return "", "no operational graph was read, so the signed report of " + what + " in " + env + " is unknown"
	}
	newest := newestFills(use, path, env, domain, fillReports(snap, raws))
	switch names := slices.Sorted(maps.Keys(newest)); {
	case len(names) == 0:
		return "", what + " has no signed report holding " + path + " in " + env
	case len(names) > 1:
		return "", "configurations " + strings.Join(names, " and ") + " of " + use.Service + " both report " + path + " in " + env +
			"; name one as " + use.Service + "/<configuration>"
	case snap.ReportStale(newest[names[0]].ObservedAt):
		return "", "the signed report of " + use.Service + "/" + names[0] + " in " + env + " is older than the provisioning window"
	default:
		return newest[names[0]].Status[path], ""
	}
}

// newestFills is the newest of reps by configuration that holds the status
// path and is of the configuration use names, in env and domain.
func newestFills(use block.UseValue, path, env, domain string, reps []fleet.ProvisioningRecord) map[string]fleet.ProvisioningRecord {
	newest := map[string]fleet.ProvisioningRecord{}
	for _, r := range reps {
		if _, holds := r.Status[path]; !holds || r.Service != use.Service || r.Environment != env || r.Domain != domain ||
			use.Configuration != "" && r.Name != use.Configuration {
			continue
		}
		if cur, seen := newest[r.Name]; !seen || r.ObservedAt.After(cur.ObservedAt) {
			newest[r.Name] = r
		}
	}
	return newest
}

// fillReports are snap's verified, Observed reports and those of raws.
// ponytail: a raw report's status is read as its signed envelope carries it,
// unvalidated; run it through the fleet's checks if fills ever read more
// than a string.
func fillReports(snap *fleet.FleetSnapshot, raws []fleet.RawProvisioning) []fleet.ProvisioningRecord {
	reps := observedReports(snap, "")
	for _, raw := range raws {
		if raw.Verified && raw.Outcome == string(evidence.Observed) {
			reps = append(reps, fleet.ProvisioningRecord{Service: raw.Service, Domain: raw.Domain, Kind: raw.Kind, Name: raw.Name,
				Environment: raw.Environment, Outcome: raw.Outcome, ObservedAt: raw.ObservedAt, Verified: true, Status: raw.Status})
		}
	}
	return reps
}

// siblingPath is the value path of the property sibling beside the slot at
// path.
func siblingPath(path, sibling string) string {
	if i := strings.LastIndex(path, "."); i >= 0 {
		return path[:i+1] + sibling
	}
	return sibling
}

// setValue sets v at the dotted path of values, copying each object on the
// way so a map values shares with another request is never written.
func setValue(values map[string]any, path string, v any) {
	segs := strings.Split(path, ".")
	m := values
	for _, seg := range segs[:len(segs)-1] {
		next, _ := m[seg].(map[string]any)
		next = maps.Clone(next)
		if next == nil {
			next = map[string]any{}
		}
		m[seg] = next
		m = next
	}
	m[segs[len(segs)-1]] = v
}
