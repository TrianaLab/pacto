package delivery

import (
	"cmp"
	"context"
	"errors"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// SandboxParams is a sandbox instance of an offering: a test instance with
// no consumer revision behind it, rendered from Values over the offering's
// parameters and deleted by the provider's adapter once Expires has passed.
// It never runs in a production environment.
type SandboxParams struct {
	// Offering is the offering kind (service.offering of the offering
	// contract).
	Offering string `json:"offering" doc:"The offering kind (service.offering of the offering contract)"`
	// OfferingRepository and OfferingDigest pin the offering contract.
	OfferingRepository string `json:"offeringRepository" doc:"The repository of the offering contract"`
	OfferingDigest     string `json:"offeringDigest" doc:"The offering contract digest the instance renders"`
	// Configuration names the instance: its resource is named from it as a
	// consumer configuration's is (ResourceName).
	// +kubebuilder:validation:MaxLength=63
	Configuration string `json:"configuration" doc:"The name the instance's resource is named from, as a consumer configuration's is"`
	// Values are the values the instance renders, its class among them.
	// +optional
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	Values map[string]any `json:"values,omitempty" doc:"The values the instance renders, its class among them"`
	// Expires is when the adapter deletes the instance (RFC 3339), at most
	// MaxSandboxTTL after the plan.
	Expires string `json:"expires" format:"date-time" doc:"When the adapter deletes the instance (RFC 3339), at most 24 hours ahead"`
}

// MaxSandboxTTL is the longest a sandbox instance may live.
const MaxSandboxTTL = 24 * time.Hour

// Ref is the digest-pinned reference of s's offering.
func (s SandboxParams) Ref() string {
	return contract.TrimOCIScheme(s.OfferingRepository) + "@" + s.OfferingDigest
}

// SandboxRevision is what a sandbox renders in place of a running revision:
// one configuration named s.Configuration with s.Values whose ref is s's
// offering, resolved against offering, the offering contract as read. The
// provision planner and the provision intent both read it, so the values an
// intent carries are the ones the sandbox's approval covered.
func SandboxRevision(ctx context.Context, s *SandboxParams, offering Revision) Revision {
	rev := Revision{ContractRef: s.Ref()}
	if offering.Bundle == nil || offering.Bundle.Contract == nil {
		rev.Err = cmp.Or(offering.Err, "no contract")
		return rev
	}
	ref := "oci://" + s.Ref()
	c := &contract.Contract{PactoVersion: offering.Bundle.Contract.PactoVersion,
		Configurations: []contract.Configuration{{Name: s.Configuration, Ref: ref, Values: s.Values}}}
	rev.Bundle = &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
	rev.ConfigRefs, _ = validation.ResolveConfigRefs(ctx, c, rev.Bundle.FS, validation.ConfigRefOptions{Resolver: pinnedBundle{ref, offering.Bundle, offering.resolver}})
	return rev
}

// pinnedBundle resolves the one reference it pins to the bundle already
// read, and any other (the interface and adapters an implementing offering
// binds) through rest, the resolver the offering was read with.
// With no rest (an offering not read from a registry) no other ref is
// followed: what it names reads Unknown and a person decides.
type pinnedBundle struct {
	ref  string
	b    *contract.Bundle
	rest validation.BundleResolver
}

func (p pinnedBundle) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	switch {
	case ref == p.ref:
		return p.b, nil
	case p.rest != nil:
		return p.rest.ResolveBundle(ctx, ref)
	}
	return nil, errors.New("a sandbox reads its offering only, not " + ref)
}

// sandboxTargetGate admits a sandbox that expires within MaxSandboxTTL, in
// an environment that is not production, with no more changes than one
// plan carries. It reads no running revision: a sandbox has none.
func sandboxTargetGate(in PlanInput, plan ProvisionPlan) Verdict {
	sb, env := in.Spec.Params.Sandbox, in.Stage.Environment
	var notes []note
	next := "start the sandbox again with an expiry at most " + MaxSandboxTTL.String() + " ahead"
	switch at, err := time.Parse(time.RFC3339, sb.Expires); {
	case err != nil:
		notes = append(notes, note{Fail, refusal.ArgumentInvalid, next, "the sandbox expiry " + sb.Expires + " is no RFC 3339 time"})
	case in.Now.IsZero():
		notes = append(notes, note{result: Unknown, msg: "Pacto cannot tell whether the sandbox expiry " + sb.Expires + " has passed: the plan has no time"})
	case !at.After(in.Now):
		notes = append(notes, note{Fail, refusal.ArgumentInvalid, next, "the sandbox expiry " + sb.Expires + " has passed"})
	case at.Sub(in.Now) > MaxSandboxTTL:
		notes = append(notes, note{Fail, refusal.ArgumentInvalid, next, "the sandbox expiry " + sb.Expires + " is more than " + MaxSandboxTTL.String() + " ahead"})
	}
	if ProductionEnvironment(env, in.Production) || ProductionEnvironment(env, in.ProductionEnvironments) {
		notes = append(notes, note{Fail, refusal.SandboxInProduction, "start the sandbox on a Stage of a development, staging or temporary environment",
			env + " is production, and a sandbox never runs there"})
	}
	if want := in.Spec.Params.PlanDigest; want != "" && want != ProvisionPlanDigest(plan.Changes) {
		notes = append(notes, note{Fail, refusal.PlanStale, "start the sandbox again and review the new change",
			"the sandbox's change differs from the one this operation was raised and approved for (" + short(want) + ")"})
	}
	for _, u := range plan.Unknown {
		notes = append(notes, note{result: Unknown, msg: u})
	}
	return gateVerdict(GateProvisionTarget, "a sandbox of "+sb.Offering+" in "+env+" until "+sb.Expires, notes)
}
