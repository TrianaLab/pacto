package facts

import (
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
