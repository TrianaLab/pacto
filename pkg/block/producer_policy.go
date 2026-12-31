package block

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// CloudPolicy is the least-privilege cloud policy a producer's provider
// needs on one member, generated from the creates lists of the offerings
// that use the producer, with the snippets that attach it and the
// ProviderConfig that names its workload identity. Unknown is what kept
// the policy from being generated: then Policy is empty and a check of an
// attached policy cannot pass.
type CloudPolicy struct {
	Member         string            `json:"member"`
	Cloud          string            `json:"cloud"`
	Account        string            `json:"account,omitempty"`
	Policy         json.RawMessage   `json:"policy,omitempty"`
	Snippets       producer.Snippets `json:"snippets"`
	ProviderConfig string            `json:"providerConfig"`
	Unknown        []string          `json:"unknown,omitempty"`
	// Excluded is the offerings using the producer that allow other cloud
	// accounts only (allowedAccounts), so the policy grants nothing for them.
	Excluded []string `json:"excluded,omitempty" doc:"The offerings that use the producer and allow other cloud accounts only, so the policy grants nothing for them"`
}

// CloudPolicy is the cloud policy of the producer r pins on member, the
// newest the registry holds when r pins no digest. A producer that names
// no cloud identity on member is ParameterRequired.
// ponytail: the union of every offering using the producer, whatever the
// member; scope it to the offerings placed on the member once placements
// are read (511-S9).
func (k *Kernel) CloudPolicy(ctx context.Context, r Ref, member string) (CloudPolicy, error) {
	if r.Digest == "" && k.o.Registry != nil {
		head, err := k.o.Registry.Head(ctx, r.Repo)
		if err != nil {
			return CloudPolicy{}, refusal.New(refusal.RegistryUnreadable, r.Repo, "reading the head of "+r.Repo+": "+err.Error())
		}
		r.Digest = head
	}
	b, rerr := k.resolve(ctx, r)
	if rerr != nil {
		return CloudPolicy{}, rerr
	}
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return CloudPolicy{}, refusal.New(refusal.ContractInvalid, producer.File, "the producer declaration at "+r.String()+" does not parse").WithCause(err)
	}
	i := slices.IndexFunc(d.Spec.Identity, func(id producer.Identity) bool { return id.Member == member })
	if i < 0 {
		return CloudPolicy{}, refusal.New(refusal.ParameterRequired, "spec.identity", "The producer "+d.Name+" names no cloud identity on member "+member+
			": add one to spec.identity.")
	}
	offerings, err := offeringsNaming(ctx, k, b.Ref.Repo)
	return cloudPolicy(d.Spec.Identity[i], member, offerings, err), nil
}

// cloudPolicy is the policy identity id needs on member, generated from
// the creates lists of offerings; unknown when they were not read (err),
// the principal names no account or an offering's producers file does not
// read.
func cloudPolicy(id producer.Identity, member string, offerings []Block, err error) CloudPolicy {
	out := CloudPolicy{Member: member, Cloud: id.Cloud, Account: producer.Account(id), ProviderConfig: string(producer.ProviderConfig(id))}
	if err != nil {
		out.Unknown = append(out.Unknown, "the offerings that use it: "+err.Error())
	}
	if out.Account == "" {
		out.Unknown = append(out.Unknown, "the account of principal "+id.Principal)
	}
	var uses []producer.Use
	for _, o := range offerings {
		bind, err := producer.ParseBinding(o.Files[ProducersFile])
		if err != nil {
			out.Unknown = append(out.Unknown, "what offering "+o.Name+" creates: "+err.Error())
		}
		if out.Account != "" && !bind.Allows(out.Account) {
			out.Excluded = append(out.Excluded, o.Name)
			continue
		}
		uses = append(uses, producer.Use{Offering: o.Name, Creates: bind.Creates})
	}
	if len(out.Unknown) > 0 {
		return out
	}
	out.Policy, out.Snippets, out.Unknown = producer.Policy(id.Cloud, member, out.Account, uses)
	return out
}

// cloudPolicyCheck is the number of the cloud policy check in a report.
const cloudPolicyCheck = 16

// TestPolicy checks the policy a person exported from the identity the
// producer r pins runs under on member (attached) against the generated
// one: an action beyond it fails the check (ProducerResourceNotAllowed),
// one it lacks is said, and a policy that could not be generated leaves
// the check not run, so the report is incomplete, never passed.
func (k *Kernel) TestPolicy(ctx context.Context, r Ref, member string, attached []byte) (Report, error) {
	cp, err := k.CloudPolicy(ctx, r, member)
	if err != nil {
		return Report{}, err
	}
	c := CheckResult{Check: cloudPolicyCheck, Name: "cloud policy", Verdict: VerdictPassed}
	extra, missing := producer.ComparePolicy(cp.Policy, attached)
	switch {
	case len(cp.Unknown) > 0:
		c.Verdict, c.Why = VerdictNotRun, "no policy was generated, so what the attached one may allow is unknown: "+strings.Join(cp.Unknown, "; ")
	case len(extra) > 0:
		c.Verdict = VerdictFailed
		for _, a := range extra {
			c.Refusals = append(c.Refusals, *refusal.New(refusal.ProducerResourceNotAllowed, "attached-policy", "the attached policy allows "+a+
				", which no offering using the producer needs: remove it"))
		}
	case len(missing) > 0:
		c.Why = "the attached policy lacks " + strings.Join(missing, ", ") + ": a claim that needs one fails in the cloud"
	}
	rep := Report{Ref: r, Verdict: c.Verdict, Checks: []CheckResult{c}}
	if c.Verdict == VerdictNotRun {
		rep.Verdict = VerdictIncomplete
	}
	return rep, nil
}
