package delivery

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// EnvironmentStream is the record stream of the Stage-less provision
// operations of one environment in one cluster:
// environments/<cluster uid>/<environment>.
func EnvironmentStream(clusterUID, environment string) string {
	return "environments/" + url.PathEscape(clusterUID) + "/" + url.PathEscape(environment)
}

// EnvironmentApplied is the declaration an environment operation planned
// from, as the promoter wrote it: the change it makes, the lifetime, expiry
// and owner declared, the offering digest and the values (canonical JSON).
// The recorder signs the intent of a succeeded one with these values, and
// the next plan reads what exists from the succeeded ones.
type EnvironmentApplied struct {
	// +kubebuilder:validation:Enum=create;update;delete
	Action string `json:"action" enum:"create,update,delete" doc:"The change the operation makes"`
	// +optional
	Lifetime string `json:"lifetime,omitempty" doc:"The lifetime declared: temporary or persistent"`
	// +optional
	Expires string `json:"expires,omitempty" doc:"When a temporary environment is declared to end (RFC 3339)"`
	// +optional
	Owner string `json:"owner,omitempty" doc:"The team that owns the environment"`
	// +optional
	Offering string `json:"offering,omitempty" doc:"The offering reference the environment names"`
	// +optional
	OfferingDigest string `json:"offeringDigest,omitempty" doc:"The digest of the offering the composite renders"`
	// +optional
	Values string `json:"values,omitempty" doc:"The offering values the composite renders, as canonical JSON"`
}

// EnvironmentAppliedOf is what a plan of in hands off: its one change, with
// the owner's declaration and the values it renders. false when the plan
// changes nothing.
func EnvironmentAppliedOf(in EnvironmentInput, plan ProvisionPlan) (EnvironmentApplied, bool) {
	if len(plan.Changes) != 1 {
		return EnvironmentApplied{}, false
	}
	c := plan.Changes[0]
	out := EnvironmentApplied{Action: c.Action, OfferingDigest: c.OfferingDigest}
	if o := in.owner(); o != nil && c.Action != ProvisionDelete {
		out.Lifetime, out.Expires, out.Owner, out.Offering = o.Lifetime, o.Expires, o.Owner, o.Offering.Ref
		out.Values = encodedValues(in.values())
	}
	return out, true
}

// EnvironmentCreated is what the environment exists as after history, the
// declarations of its succeeded operations oldest first: nil when none
// created it or the last change deleted it. Its lifetime and expiry are
// the ones it was created with; its offering digest and values the newest.
func EnvironmentCreated(history []EnvironmentApplied) *EnvironmentCreation {
	var out *EnvironmentCreation
	for _, h := range history {
		switch {
		case h.Action == ProvisionDelete:
			out = nil
		case h.Action == ProvisionCreate || out == nil:
			out = &EnvironmentCreation{Lifetime: h.Lifetime, Expires: h.Expires}
			fallthrough
		default:
			out.Offering = cmp.Or(h.Offering, out.Offering)
			out.OfferingDigest, out.Values = h.OfferingDigest, decodedValues(h.Values)
		}
	}
	return out
}

// encodedValues is values as canonical JSON, so a number reads the same
// whether YAML or JSON decoded it.
func encodedValues(values map[string]any) string {
	b, _ := json.Marshal(values) // decoded YAML or JSON values: Marshal cannot fail
	return string(b)
}

// decodedValues is canonical JSON values decoded, nil for none or for text
// that is no JSON object.
func decodedValues(s string) map[string]any {
	var out map[string]any
	_ = json.Unmarshal([]byte(s), &out) // the promoter wrote it with json.Marshal
	return out
}

// EnvironmentIntentOf is the intent op, a Stage-less provision of an
// environment that concluded Succeeded, owes in cluster: the one change of
// its approved plan, which must hash to Params.PlanDigest, with the values
// the promoter planned it from (status.environment). It names no service:
// the environment is the subject. Seq and Record are left to the caller.
func EnvironmentIntentOf(cluster string, op OperationObject) (ProvisionIntent, error) {
	switch {
	case op.Status.Plan == nil || op.Status.Plan.Provision == nil || op.Status.Environment == nil:
		return ProvisionIntent{}, errors.New(op.Metadata.Name + " holds no environment plan")
	case len(op.Status.Plan.Provision.Changes) != 1:
		return ProvisionIntent{}, fmt.Errorf("%s plans %s, not one environment", op.Metadata.Name, words.Count(len(op.Status.Plan.Provision.Changes), "change", "changes"))
	}
	c := op.Status.Plan.Provision.Changes[0]
	if got := ProvisionPlanDigest([]ProvisionChange{c}); got != op.Spec.Params.PlanDigest {
		return ProvisionIntent{}, fmt.Errorf("the change of %s (%s) is not the one it was approved for (%s)", op.Metadata.Name, short(got), short(op.Spec.Params.PlanDigest))
	}
	ic := ProvisionIntentChange{ProvisionChange: c}
	if c.Action != ProvisionDelete {
		ic.Values = decodedValues(op.Status.Environment.Values)
	}
	return ProvisionIntent{Cluster: cluster, Namespace: op.Metadata.Namespace, Environment: op.Spec.Environment,
		Revision: op.Spec.Params.To, PlanDigest: op.Spec.Params.PlanDigest, Changes: []ProvisionIntentChange{ic},
		RequestedBy: op.Spec.RequestedBy, Operation: op.Metadata.Name, At: op.Status.Times.Finished}, nil
}

// checkStageless refuses an intent with no Stage unless it provisions one
// environment: one change of a configuration whose offering produces a
// cluster.
func (p ProvisionIntent) checkStageless(changes []ProvisionChange) error {
	if p.Stage != "" {
		return nil
	}
	if p.Environment == "" || len(changes) != 1 || changes[0].Produces != envoffering.ProducesCluster {
		return errors.New("a provision intent with no Stage provisions exactly one environment, as one change that produces a cluster")
	}
	return nil
}

// ParseEnvironmentOfferings reads the rungs of the installation ladder an
// offering builds (delivery.environments.offerings): rung name to the
// offering, YAML or JSON. Every rung names an offering reference and the
// versions it accepts.
func ParseEnvironmentOfferings(data []byte) (map[string]contract.EnvironmentOffering, error) {
	out := map[string]contract.EnvironmentOffering{}
	if err := contract.DecodeYAML(data, &out); err != nil {
		return nil, fmt.Errorf("the environment offerings: %w", err)
	}
	for name, o := range out {
		if o.Ref == "" || o.Compatibility == "" {
			return nil, fmt.Errorf("the environment offering of rung %s names no ref or compatibility", name)
		}
	}
	return out, nil
}
