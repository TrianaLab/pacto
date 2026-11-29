package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// producerPlanner plans the producer kind from the values a person sets
// (type, package, dependencies, install, identity, hosted) over the newest
// declaration its repository holds, resolving each member it installs on
// to the member's installation key. Deleting or retiring plans the newest
// declaration as it stands; the kernel refuses it while an offering uses it.
type producerPlanner struct {
	reg     block.Resolver
	members func(context.Context) ([]delivery.ClusterJoinState, bool)
}

// Plan drafts the producer declaration c names and the codes that need a
// person for the members it reaches.
func (pl producerPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start != nil {
		return block.Plan{}, block.NoStart(c) // ponytail: scratch and import starts land with the rest of 515-S5b P4
	}
	head, err := pl.head(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	d := head
	removal := c.Action == block.ActionDelete || c.Action == block.ActionRetire
	if !removal {
		if d, err = producerDraft(c, head); err != nil {
			return block.Plan{}, err
		}
	}
	members, read := pl.members(ctx)
	p := block.Plan{Name: c.Name}
	if !removal {
		p.Refusals = resolveInstall(&d, members, read)
	}
	p.Declarations = producerYAML(d)
	p.IntentDigest = filesDigest(map[string][]byte{producer.File: p.Declarations})
	if producerNeedsPerson(slices.Concat(head.Spec.Install, d.Spec.Install), members) {
		p.NeedsPerson = []refusal.Code{refusal.ProducerNeedsPerson}
	}
	if len(p.Refusals) > 0 {
		return p, &p.Refusals[0]
	}
	return p, nil
}

// Publish refuses: the producer artifact is not written by this build yet.
func (pl producerPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	// ponytail: the signed producer artifact (declaration plus hosted files) lands with the rest of 515-S5b P4.
	return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "kind", "this Pacto plans producers and does not publish them yet: keep the plan and publish it with a Pacto that does")
}

// head is the newest declaration of c's repository, zero when it holds none.
func (pl producerPlanner) head(ctx context.Context, c block.Change) (producer.Doc, error) {
	repo := producer.Repository(c.Registry, c.Name)
	digest, err := pl.reg.Head(ctx, repo)
	if err != nil {
		return producer.Doc{}, refusal.New(refusal.RegistryUnreadable, repo, "reading the head of "+repo+": "+err.Error())
	}
	if digest == "" {
		return producer.Doc{}, nil
	}
	b, err := pl.reg.Resolve(ctx, block.Ref{Repo: repo, Digest: digest})
	if err != nil {
		return producer.Doc{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+"@"+digest+": "+err.Error())
	}
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return producer.Doc{}, refusal.New(refusal.ContractInvalid, producer.File, repo+"@"+digest+": "+err.Error())
	}
	return d, nil
}

// producerDraft is head (the type provider for a new producer) with each
// spec field c's values set replaced, named c's name, at c's version or
// the semver the package tag spells. A value no spec field takes, or of
// the wrong shape, is ArgumentInvalid.
func producerDraft(c block.Change, head producer.Doc) (producer.Doc, error) {
	if c.Edit == nil || len(c.Edit.Values) == 0 {
		return producer.Doc{}, refusal.New(refusal.ArgumentInvalid, "values", "a producer change sets its values: type, package, dependencies, install, identity or hosted")
	}
	spec := map[string]any{}
	head.Spec.Type = cmp.Or(head.Spec.Type, producer.TypeProvider)
	raw, _ := json.Marshal(head.Spec) // a Spec always marshals
	_ = json.Unmarshal(raw, &spec)
	for k, v := range c.Edit.Values {
		spec[k] = v
	}
	raw, _ = json.Marshal(spec) // decoded JSON values always marshal
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s producer.Spec
	if err := dec.Decode(&s); err != nil {
		return producer.Doc{}, refusal.New(refusal.ArgumentInvalid, "values", "the values are spec fields of a producer: "+err.Error())
	}
	version := c.Version
	if version == "" && s.Package != "" {
		_, tag, _ := contract.SplitOCIRef(contract.TrimOCIScheme(s.Package))
		version = strings.TrimPrefix(tag, "v")
	}
	return producer.Doc{Kind: "Producer", Name: c.Name, Version: cmp.Or(version, head.Version), Spec: s}, nil
}

// producerMembers are the approved members of the hub the caller's join
// options read, and whether the list was read whole; none read when the
// caller names no hub.
func (s *Service) producerMembers(ctx context.Context) ([]delivery.ClusterJoinState, bool) {
	opts := blockCaller(ctx).Joins
	if opts == nil {
		return nil, false
	}
	return approvedMembers(s.ClusterJoins(ctx, *opts))
}

// approvedMembers are list's approved members and whether it was read whole.
func approvedMembers(list delivery.ClusterJoinList) ([]delivery.ClusterJoinState, bool) {
	approved := slices.DeleteFunc(slices.Clone(list.Clusters), func(st delivery.ClusterJoinState) bool { return st.State != delivery.JoinApproved })
	return approved, list.Completeness == fleet.CompletenessComplete
}

// memberNamed is the member whose name or UID is name.
func memberNamed(members []delivery.ClusterJoinState, name string) (delivery.ClusterJoinState, bool) {
	i := slices.IndexFunc(members, func(st delivery.ClusterJoinState) bool { return st.Name == name || st.UID == name })
	if i < 0 {
		return delivery.ClusterJoinState{}, false
	}
	return members[i], true
}

// resolveInstall sets each install entry of d to its member's
// installation key: a member the hub does not hold is NotAMember (NoMembers
// when the list was not read whole, since it may be among the unread), and
// an identity the values set that is not the member's key is NotAMember,
// so a renamed or spoofed member never matches.
func resolveInstall(d *producer.Doc, members []delivery.ClusterJoinState, read bool) []refusal.Refusal {
	var out []refusal.Refusal
	for i, in := range d.Spec.Install {
		at := fmt.Sprintf("spec.install[%d]", i)
		st, ok := memberNamed(members, in.Member)
		key := cmp.Or(st.ApprovedKeyID, st.KeyID)
		switch {
		case !ok && !read:
			out = append(out, *refusal.New(refusal.NoMembers, at+".member", "the hub's members were not read whole, so "+in.Member+
				" cannot be resolved to its installation key: name the hub with --context and --registry"))
		case !ok:
			out = append(out, *refusal.New(refusal.NotAMember, at+".member", in.Member+" is no approved member of this hub"))
		case in.Identity != "" && in.Identity != key:
			out = append(out, *refusal.New(refusal.NotAMember, at+".identity", in.Member+"'s installation key is "+key+", not "+in.Identity))
		default:
			d.Spec.Install[i].Identity = key
		}
	}
	return out
}

// producerNeedsPerson is whether a member of installs hosts an environment
// named production, or advertises none, so whether it does cannot be told:
// fail closed. A member the hub does not hold advertises none.
// ponytail: advertised environments, name based; Placements (511-S9) replace them once read.
func producerNeedsPerson(installs []producer.Install, members []delivery.ClusterJoinState) bool {
	for _, in := range installs {
		st, _ := memberNamed(members, in.Member)
		if len(st.Environments) == 0 || slices.ContainsFunc(st.Environments, func(e delivery.AdvertisedEnvironment) bool {
			return delivery.ProductionEnvironment(e.Name, nil)
		}) {
			return true
		}
	}
	return false
}

// producerYAML is d as the YAML its declaration file holds.
func producerYAML(d producer.Doc) []byte {
	raw, _ := json.Marshal(d) // a Doc always marshals
	var doc any
	_ = json.Unmarshal(raw, &doc)
	out, _ := yaml.Marshal(doc) // decoded JSON always marshals
	return out
}
