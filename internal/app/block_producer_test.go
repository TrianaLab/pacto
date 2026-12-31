package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// producerReg is a registry of producer heads, blocks by digest and an
// offering listing; err fails every head read, resolveErr every resolve.
type producerReg struct {
	heads      map[string]string
	blocks     map[string]block.Block
	list       []block.Block
	err        error
	resolveErr error
}

func (r producerReg) Resolve(_ context.Context, ref block.Ref) (block.Block, error) {
	b := r.blocks[ref.Digest]
	b.Ref = ref
	return b, r.resolveErr
}

func (r producerReg) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{Blocks: r.list}, nil
}

func (r producerReg) Head(_ context.Context, repo string) (string, error) {
	return r.heads[repo], r.err
}

func (r producerReg) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

const (
	awsProducerRepo = "reg.io/acme/platform/producers/provider-aws"
	awsPackage      = "xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a"
)

// joined are two approved members (eu-prod hosts production, eu-dev
// development), one advertising nothing and one pending.
func joined() []delivery.ClusterJoinState {
	return []delivery.ClusterJoinState{
		{UID: "u1", Name: "eu-prod", ApprovedKeyID: "pacto-install-u1", State: delivery.JoinApproved, Environments: []delivery.AdvertisedEnvironment{{Name: "prod-eu"}}},
		{UID: "u2", Name: "eu-dev", KeyID: "pacto-install-u2", State: delivery.JoinApproved, Environments: []delivery.AdvertisedEnvironment{{Name: "dev"}}},
		{UID: "u3", Name: "edge", KeyID: "pacto-install-u3", State: delivery.JoinApproved},
	}
}

// producerKernel is a kernel planning producers over reg and members.
func producerKernel(reg producerReg, members []delivery.ClusterJoinState, read bool) *block.Kernel {
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return members, read }}
	return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg})
}

// installAws is the change installing provider-aws's package on members.
func installAws(pkg string, members ...string) block.Change {
	var install []any
	for _, m := range members {
		install = append(install, map[string]any{"member": m})
	}
	return block.Change{Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme",
		Edit: &block.Edit{Values: map[string]any{"package": pkg, "install": install}}}
}

func TestProducerPlanPinsDigest(t *testing.T) {
	k := producerKernel(producerReg{}, joined(), true)
	p, err := k.PlanChange(t.Context(), installAws(awsPackage, "eu-dev"))
	d, perr := producer.Parse(p.Declarations)
	if err != nil || perr != nil || d.Version != "1.14.0" || d.Spec.Type != producer.TypeProvider || d.Spec.Package != awsPackage || p.IntentDigest == "" || len(p.NeedsPerson) != 0 {
		t.Fatal(err, perr, d, p.NeedsPerson)
	}
	_, err = k.PlanChange(t.Context(), installAws("xpkg.upbound.io/upbound/provider-aws:v1.14.0", "eu-dev"))
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.BlockRefNotPinned || r.Path != "spec.package" {
		t.Fatal(err)
	}
	// The version a person sets wins over the tag.
	c := installAws(awsPackage, "eu-dev")
	c.Version = "2.0.0"
	if p, err = k.PlanChange(t.Context(), c); err != nil || !strings.Contains(string(p.Declarations), "version: 2.0.0") {
		t.Fatal(err, string(p.Declarations))
	}
}

func TestProducerPlanResolvesMemberIdentity(t *testing.T) {
	k := producerKernel(producerReg{}, joined(), true)
	p, err := k.PlanChange(t.Context(), installAws(awsPackage, "eu-prod", "u2"))
	d, _ := producer.Parse(p.Declarations)
	if err != nil || d.Spec.Install[0].Identity != "pacto-install-u1" || d.Spec.Install[1].Identity != "pacto-install-u2" {
		t.Fatal(err, d.Spec.Install)
	}
	codeAt := func(err error, code refusal.Code, path string) bool {
		r, _ := refusal.As(err)
		return r != nil && r.Code == code && r.Path == path
	}
	// A member the hub does not hold names the ones it does, and the tool
	// that lists them.
	_, err = k.PlanChange(t.Context(), installAws(awsPackage, "us-prod"))
	if r, _ := refusal.As(err); !codeAt(err, refusal.NotAMember, "spec.install[0].member") || !strings.Contains(r.Message, "eu-prod (u1), eu-dev (u2), edge (u3)") ||
		r.MCP != memberListMCP || !strings.HasPrefix(r.CLI, "pacto cluster list --context <hub> --registry ") || strings.Contains(r.CLI, refusal.RegistryPlaceholder) {
		t.Fatal(err)
	}
	spoofed := installAws(awsPackage)
	spoofed.Edit.Values["install"] = []any{map[string]any{"member": "eu-dev", "identity": "pacto-install-u1"}}
	if _, err = k.PlanChange(t.Context(), spoofed); !codeAt(err, refusal.NotAMember, "spec.install[0].identity") {
		t.Fatal(err)
	}
	unread := producerKernel(producerReg{}, nil, false)
	_, err = unread.PlanChange(t.Context(), installAws(awsPackage, "eu-dev"))
	if r, _ := refusal.As(err); !codeAt(err, refusal.NoMembers, "spec.install[0].member") || !strings.Contains(r.Message, "the approved members read: none") || r.MCP != memberListMCP {
		t.Fatal(err)
	}
}

func TestProducerPlanProductionNeedsPerson(t *testing.T) {
	k := producerKernel(producerReg{}, joined(), true)
	p, err := k.PlanChange(t.Context(), installAws(awsPackage, "eu-dev", "eu-prod"))
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.ProducerNeedsPerson}) {
		t.Fatal(err, p.NeedsPerson)
	}
}

func TestProducerPlanUnclearProductionNeedsPerson(t *testing.T) {
	k := producerKernel(producerReg{}, joined(), true)
	p, err := k.PlanChange(t.Context(), installAws(awsPackage, "edge"))
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.ProducerNeedsPerson}) {
		t.Fatal(err, p.NeedsPerson)
	}
	// An upgrade that keeps only eu-dev still reaches eu-prod, where the head installs: a removal there.
	reg := awsHead(t, "eu-prod")
	if p, err = producerKernel(reg, joined(), true).PlanChange(t.Context(), installAws(awsPackage, "eu-dev")); err != nil ||
		!slices.Contains(p.NeedsPerson, refusal.ProducerNeedsPerson) {
		t.Fatal(err, p.NeedsPerson)
	}
}

// awsHead is a registry whose provider-aws head installs on members.
func awsHead(t *testing.T, members ...string) producerReg {
	t.Helper()
	d := producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.13.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: awsPackage}}
	for _, m := range members {
		d.Spec.Install = append(d.Spec.Install, producer.Install{Member: m})
	}
	return producerReg{heads: map[string]string{awsProducerRepo: "sha256:head"},
		blocks: map[string]block.Block{"sha256:head": {Kind: block.KindProducer, Name: "provider-aws", Files: map[string][]byte{producer.File: producerYAML(d)}}}}
}

func TestProducerDeleteRefusedInUse(t *testing.T) {
	reg := awsHead(t, "eu-dev")
	reg.list = []block.Block{{Kind: block.KindOffering, Name: "postgresql", Requires: []block.Requirement{{Kind: block.RequirementProducer, Ref: awsProducerRepo + "@sha256:head"}}}}
	c := block.Change{Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Action: block.ActionDelete}
	_, err := producerKernel(reg, joined(), true).PlanChange(t.Context(), c)
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.BlockInUse || !strings.Contains(r.Message, "offering postgresql") {
		t.Fatal(err)
	}
	// Unused: the plan is the head as it stands, and a delete needs a person.
	reg.list = nil
	p, err := producerKernel(reg, joined(), true).PlanChange(t.Context(), c)
	if err != nil || !strings.Contains(string(p.Declarations), "member: eu-dev") || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) {
		t.Fatal(err, p.NeedsPerson)
	}
}

func TestProducerPlanImpactNamesOfferings(t *testing.T) {
	reg := producerReg{list: []block.Block{
		{Kind: block.KindOffering, Name: "postgresql", Requires: []block.Requirement{{Kind: block.RequirementProducer, Ref: awsProducerRepo + "@sha256:x"}}},
		{Kind: block.KindOffering, Name: "cache", Requires: []block.Requirement{{Kind: block.RequirementProducer, Ref: "reg.io/acme/platform/producers/provider-gcp@sha256:y"}}},
	}}
	p, err := producerKernel(reg, joined(), true).PlanChange(t.Context(), installAws(awsPackage, "eu-dev"))
	if err != nil || len(p.Impact) != 1 || p.Impact[0].Service != "postgresql" || !strings.Contains(p.Impact[0].Why, "on eu-dev") {
		t.Fatal(err, p.Impact)
	}
}

func TestProducerPlanRefusals(t *testing.T) {
	k := producerKernel(producerReg{}, joined(), true)
	for name, c := range map[string]block.Change{
		"no values":     {Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme"},
		"unknown field": {Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Edit: &block.Edit{Values: map[string]any{"credentials": "x"}}},
		"a start":       {Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Start: &block.Start{Import: &block.Ref{Repo: "x"}}},
	} {
		_, err := k.PlanChange(t.Context(), c)
		if r, _ := refusal.As(err); !isCodeErr(err, refusal.ArgumentInvalid) || name != "a start" && !strings.Contains(r.Message, "install [{member, identity}]") {
			t.Fatal(name, err)
		}
	}
	boom := errors.New("boom")
	if _, err := producerKernel(producerReg{err: boom}, nil, true).PlanChange(t.Context(), installAws(awsPackage, "eu-dev")); !isCodeErr(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	reg := awsHead(t, "eu-dev")
	reg.resolveErr = boom
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return nil, true }}
	if _, err := pl.Plan(t.Context(), installAws(awsPackage, "eu-dev")); !isCodeErr(err, refusal.RegistryUnreadable) {
		t.Fatal(err)
	}
	reg = awsHead(t)
	reg.blocks["sha256:head"].Files[producer.File] = []byte("kind: Other\n")
	pl.reg = reg
	if _, err := pl.Plan(t.Context(), installAws(awsPackage, "eu-dev")); !isCodeErr(err, refusal.ContractInvalid) {
		t.Fatal(err)
	}
	if _, err := pl.Publish(t.Context(), block.Plan{}, block.Approval{}); !isCodeErr(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// isCodeErr is whether err is a refusal of code.
func isCodeErr(err error, code refusal.Code) bool {
	r, _ := refusal.As(err)
	return r != nil && r.Code == code
}

func TestProducerMembers(t *testing.T) {
	s := NewService(nil, nil)
	if m, read := s.producerMembers(t.Context()); m != nil || read {
		t.Fatal(m, read)
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Joins: &JoinOptions{Resolve: func(context.Context) (JoinOptions, error) { return JoinOptions{}, errors.New("no hub") }}})
	if m, read := s.producerMembers(ctx); len(m) != 0 || read {
		t.Fatal(m, read)
	}
	list := delivery.ClusterJoinList{Completeness: fleet.CompletenessComplete,
		Clusters: append(joined(), delivery.ClusterJoinState{UID: "u4", State: delivery.JoinPending})}
	if m, read := approvedMembers(list); len(m) != 3 || !read {
		t.Fatal(m, read)
	}
	list.Hub, list.HubKeyID = delivery.ClusterRef{UID: "hub-uid", Name: "hub"}, "hubkey"
	m, _ := approvedMembers(list)
	if w := memberWords(m[:2]); w != "hub (hub-uid, this hub), eu-prod (u1)" {
		t.Fatal(w)
	}
}

func TestProducerMembersFromServerList(t *testing.T) {
	s := NewService(nil, nil)
	list := delivery.ClusterJoinList{Completeness: fleet.CompletenessComplete,
		Clusters: append(joined(), delivery.ClusterJoinState{UID: "u4", State: delivery.JoinPending})}
	list.Hub, list.HubKeyID = delivery.ClusterRef{UID: "hub-uid", Name: "hub"}, "hubkey"
	m, _ := approvedMembers(list)
	// A server's member list, as the caller may see it, replaces the
	// caller's own join options; one that fails reads none.
	ctx := WithBlockCaller(t.Context(), BlockCaller{Joins: &JoinOptions{}, Members: func(context.Context) (delivery.ClusterJoinList, error) { return list, nil }})
	if got, read := s.producerMembers(ctx); len(got) != 4 || !read {
		t.Fatal(got, read)
	}
	ctx = WithBlockCaller(t.Context(), BlockCaller{Members: func(context.Context) (delivery.ClusterJoinList, error) { return list, errors.New("down") }})
	if got, read := s.producerMembers(ctx); got != nil || read {
		t.Fatal(got, read)
	}
	d := producer.Doc{Spec: producer.Spec{Install: []producer.Install{{Member: "hub-uid"}}}}
	if len(m) != 4 || resolveInstall(&d, m, true) != nil || d.Spec.Install[0].Identity != "hubkey" || !producerNeedsPerson(d.Spec.Install, m) {
		t.Fatal(m, d)
	}
}

const awsPackageNext = "xpkg.upbound.io/upbound/provider-aws:v1.15.0@sha256:5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b5c3b"

// awsSchemas answers spec.region and spec.size for the head's package and
// spec.size alone for the next one, every member storing what both serve.
func awsSchemas(_ context.Context, d producer.Doc, t block.Target) (producer.Schema, error) {
	s := producer.Schema{Version: d.Version, Served: map[string][]string{"instances.rds": {"v1beta2"}}, Fields: []producer.Field{{Path: "spec.size"}}}
	if d.Spec.Package == awsPackage {
		s.Fields = append(s.Fields, producer.Field{Path: "spec.region"})
	}
	if t.Cluster != "" {
		s.Stored = map[string][]string{"instances.rds": {"v1beta2"}}
	}
	return s, nil
}

// regionOffering is the offering pg, which binds its region parameter to
// the producer's spec.region through its producers file.
func regionOffering() block.Block {
	ref := awsProducerRepo + "@sha256:head"
	return block.Block{Kind: block.KindOffering, Name: "pg", Requires: []block.Requirement{{Kind: block.RequirementProducer, Name: "p", Ref: ref}},
		Params: schemax.Doc{"properties": map[string]any{"region": map[string]any{"type": "string"}}},
		Files:  map[string][]byte{block.ProducersFile: []byte("producers:\n  production: " + ref + "\n")}}
}

// upgradeKernel is producerKernel reading producer schemas from awsSchemas.
func upgradeKernel(reg producerReg) *block.Kernel {
	pl := producerPlanner{reg: reg, members: func(context.Context) ([]delivery.ClusterJoinState, bool) { return joined(), true }}
	return block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindProducer: pl}, Registry: reg, ProducerSchema: awsSchemas})
}

func TestProducerUpgradePlanListsRemovedFields(t *testing.T) {
	reg := awsHead(t, "eu-dev")
	reg.list = []block.Block{regionOffering()}
	c := installAws(awsPackageNext, "eu-dev")
	p, err := upgradeKernel(reg).PlanChange(t.Context(), c)
	if r, _ := refusal.As(err); r == nil || r.Code != refusal.BlockInUse || r.Path != "spec.region" || !strings.Contains(r.Message, "pg") || len(p.Refusals) != 1 {
		t.Fatalf("%v %+v", err, p.Refusals)
	}
	// Nothing binds the dropped field: the upgrade plans.
	reg.list = nil
	if _, err := upgradeKernel(reg).PlanChange(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

func TestProducerPublishRechecksInUse(t *testing.T) {
	reg := awsHead(t, "eu-dev")
	used := reg
	used.list = []block.Block{regionOffering()}
	// An upgrade planned while nothing bound the field it drops.
	p, err := upgradeKernel(reg).PlanChange(t.Context(), installAws(awsPackageNext, "eu-dev"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := upgradeKernel(used).Publish(t.Context(), p, block.Approval{}); !isCodeErr(err, refusal.BlockInUse) {
		t.Fatal(err)
	}
	// A delete planned while nothing used the producer.
	del := block.Change{Kind: block.KindProducer, Name: "provider-aws", Registry: "reg.io/acme", Action: block.ActionDelete}
	if p, err = upgradeKernel(reg).PlanChange(t.Context(), del); err != nil {
		t.Fatal(err)
	}
	if _, err := upgradeKernel(used).Publish(t.Context(), p, block.Approval{}); !isCodeErr(err, refusal.BlockInUse) {
		t.Fatal(err)
	}
}
