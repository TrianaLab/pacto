package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/producerpkg"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// producerPlanner plans the producer kind from the values a person sets
// (type, package, dependencies, install, identity, hosted) over the newest
// declaration its repository holds, resolving each member it installs on
// to the member's installation key. A hosted producer's files come from a
// scratch folder, a starter or the head, and are checked line by line.
// Deleting or retiring plans the newest declaration as it stands, at the
// next version, with the file that names the action; the kernel refuses it
// while an offering uses it.
type producerPlanner struct {
	reg     block.Resolver
	members func(context.Context) ([]delivery.ClusterJoinState, bool)
	// publish writes the producer's files as one signed artifact.
	publish func(ctx context.Context, repo, version string, files map[string][]byte, a block.Approval) (block.Ref, error)
	// schema reads a producer package's schema, which a starter types its
	// parameters from.
	schema func(ctx context.Context, d producer.Doc, t block.Target) (producer.Schema, error)
	// fetch reads a file of a Helm https repository, at most limit bytes;
	// publisherKeys are the PGP keys of the publishers trusted for
	// producer and whether they were read; pushChart writes an imported
	// chart to the registry.
	fetch         func(ctx context.Context, url string, limit int64) ([]byte, error)
	publisherKeys func(context.Context) (openpgp.EntityList, bool)
	pushChart     func(context.Context, helmChart) error
}

// Plan drafts the producer declaration c names, its hosted files and the
// codes that need a person for the members it reaches.
func (pl producerPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, _, err := pl.plan(ctx, c)
	return p, err
}

// plan is Plan and the chart an import start read, which publish pushes.
func (pl producerPlanner) plan(ctx context.Context, c block.Change) (block.Plan, *helmChart, error) {
	head, headFiles, err := pl.head(ctx, c)
	if err != nil {
		return block.Plan{}, nil, err
	}
	c, chart, provenance, err := pl.imported(ctx, c)
	if err != nil {
		return block.Plan{}, nil, err
	}
	c, outputs, err := offeringOutputs(c)
	if err != nil {
		return block.Plan{}, nil, err
	}
	d, files := head, map[string][]byte(nil)
	removal := c.Action == block.ActionDelete || c.Action == block.ActionRetire
	if removal {
		if d, files, err = producerRemoval(c, head, headFiles); err != nil {
			return block.Plan{}, nil, err
		}
	} else {
		if c, files, err = pl.hosted(ctx, c, headFiles); err != nil {
			return block.Plan{}, nil, err
		}
		if d, err = producerDraft(c, head); err != nil {
			return block.Plan{}, nil, err
		}
	}
	members, read := pl.members(ctx)
	p := block.Plan{Name: c.Name, Files: files}
	if !removal {
		p.Refusals = resolveInstall(&d, members, read)
		if d.Spec.Hosted != nil {
			p.Refusals = append(p.Refusals, producer.CheckHosted(d.Spec.Hosted.Base, files, pl.charts(ctx), hostedLabels(c.Name), outputs)...)
		}
	}
	p.Declarations = producerYAML(d)
	p.IntentDigest = filesDigest(producerFiles(p))
	producerGates(&p, head, d, members, provenance)
	if len(p.Refusals) > 0 {
		return p, chart, &p.Refusals[0]
	}
	return p, chart, nil
}

// producerGates sets the codes that need a person on p, drafting d over
// head for members, and the provenance gate an import start read.
func producerGates(p *block.Plan, head, d producer.Doc, members []delivery.ClusterJoinState, provenance *block.GateResult) {
	if producerNeedsPerson(slices.Concat(head.Spec.Install, d.Spec.Install), members) || block.ProducerScopeChanged(head, d) {
		p.NeedsPerson = []refusal.Code{refusal.ProducerNeedsPerson}
	}
	if provenance != nil {
		p.Gates = append(p.Gates, *provenance)
		if provenance.Code != "" {
			p.NeedsPerson = append(p.NeedsPerson, provenance.Code)
		}
	}
}

// Publish writes the declaration and its hosted files as one artifact,
// planned again from p's change, never read from p: a draft whose intent
// is not the one p carries is PlanStale. A delete or retire publishes the
// head's declaration and files at the next version with the RemovalFile
// that names it.
func (pl producerPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	fresh, chart, err := pl.plan(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if fresh.IntentDigest != p.IntentDigest {
		return block.Ref{}, refusal.StalePlan("plan", p.IntentDigest, fresh.IntentDigest)
	}
	if chart != nil {
		if err := pl.pushChart(ctx, *chart); err != nil {
			return block.Ref{}, err
		}
	}
	d, _ := producer.Parse(fresh.Declarations) // the kernel checked this draft
	return pl.publish(ctx, producer.Repository(p.Change.Registry, fresh.Name), d.Version, producerFiles(fresh), a)
}

// producerRemoval is the declaration and files that publish c's delete or
// retire of head: head's own, at c's version or the next patch, with the
// RemovalFile naming the action. A producer the registry does not hold, or
// whose head already publishes a delete or this action, is ProducerNotFound.
func producerRemoval(c block.Change, head producer.Doc, headFiles map[string][]byte) (producer.Doc, map[string][]byte, error) {
	repo := producer.Repository(c.Registry, c.Name)
	if was := producer.Removal(headFiles); head.Name == "" || was == string(block.ActionDelete) || was == string(c.Action) {
		return producer.Doc{}, nil, refusal.New(refusal.ProducerNotFound, "name", repo+" holds no producer to "+string(c.Action))
	}
	if c.Version == "" {
		v, err := semver.Parse(head.Version, semver.Strict)
		if err != nil {
			return producer.Doc{}, nil, refusal.New(refusal.ArgumentInvalid, "version", "the head of "+repo+" is at "+head.Version+", no semver to follow: set the version")
		}
		c.Version = v.IncPatch().String()
	}
	files := maps.Clone(headFiles)
	delete(files, producer.File)
	files[producer.RemovalFile] = producer.RemovalYAML(string(c.Action))
	head.Version = c.Version
	return head, files, nil
}

// producerFiles are the files a producer plan publishes: its declaration
// and the hosted files.
func producerFiles(p block.Plan) map[string][]byte {
	files := map[string][]byte{}
	maps.Copy(files, p.Files)
	files[producer.File] = p.Declarations
	return files
}

// head is the newest declaration of c's repository and the files it was
// published with, zero when it holds none.
func (pl producerPlanner) head(ctx context.Context, c block.Change) (producer.Doc, map[string][]byte, error) {
	repo := producer.Repository(c.Registry, c.Name)
	digest, err := pl.reg.Head(ctx, repo)
	if err != nil {
		return producer.Doc{}, nil, refusal.New(refusal.RegistryUnreadable, repo, "reading the head of "+repo+": "+err.Error())
	}
	if digest == "" {
		return producer.Doc{}, nil, nil
	}
	b, err := pl.reg.Resolve(ctx, block.Ref{Repo: repo, Digest: digest})
	if err != nil {
		return producer.Doc{}, nil, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+"@"+digest+": "+err.Error())
	}
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return producer.Doc{}, nil, refusal.New(refusal.ContractInvalid, producer.File, repo+"@"+digest+" holds no producer declaration that parses").WithCause(err)
	}
	return d, b.Files, nil
}

// producerDraft is head (the type provider for a new producer) with each
// spec field c's values set replaced, named c's name, at c's version or
// the semver the package tag spells. A value no spec field takes, or of
// the wrong shape, is ArgumentInvalid.
func producerDraft(c block.Change, head producer.Doc) (producer.Doc, error) {
	if c.Edit == nil || len(c.Edit.Values) == 0 {
		return producer.Doc{}, refusal.New(refusal.ArgumentInvalid, "values", "a producer change sets its values: "+producerValues)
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
		return producer.Doc{}, refusal.New(refusal.ArgumentInvalid, "values", "the values are spec fields of a producer ("+err.Error()+"): "+producerValues)
	}
	version := c.Version
	if version == "" && s.Package != "" {
		_, tag, _ := contract.SplitOCIRef(contract.TrimOCIScheme(s.Package))
		version = strings.TrimPrefix(tag, "v")
	}
	return producer.Doc{Kind: "Producer", Name: c.Name, Version: cmp.Or(version, head.Version), Spec: s}, nil
}

// producerValues is the shape of a producer change's values, which a
// refused one names so the next call can set them.
const producerValues = "type (provider, function, configuration, chart or hosted), package (its OCI reference pinned with @sha256), " +
	"dependencies [{type, package}], install [{member, identity}] (member: a member cluster's name or UID), " +
	"identity [{member, cloud, source, principal, secretRef}] and hosted {base, files}"

// hubReason marks the hub's own entry among the approved members.
const hubReason = "this hub"

// producerMembers are the approved members of the hub the caller's member
// list (else its join options) reads, and whether the list was read whole;
// none read when the caller has neither.
func (s *Service) producerMembers(ctx context.Context) ([]delivery.ClusterJoinState, bool) {
	bc := BlockCallerOf(ctx)
	switch {
	case bc.Members != nil:
		list, err := bc.Members(ctx)
		if err != nil {
			return nil, false
		}
		return approvedMembers(list)
	case bc.Joins != nil:
		return approvedMembers(s.ClusterJoins(ctx, *bc.Joins))
	}
	return nil, false
}

// approvedMembers are list's approved members, the hub first when its own
// snapshot names its key, and whether it was read whole. The hub advertises
// no environments, so installing on it needs a person (fail closed).
func approvedMembers(list delivery.ClusterJoinList) ([]delivery.ClusterJoinState, bool) {
	approved := slices.DeleteFunc(slices.Clone(list.Clusters), func(st delivery.ClusterJoinState) bool { return st.State != delivery.JoinApproved })
	if list.HubKeyID != "" {
		approved = slices.Insert(approved, 0, delivery.ClusterJoinState{UID: list.Hub.UID, Name: list.Hub.Name, KeyID: list.HubKeyID,
			State: delivery.JoinApproved, Reason: hubReason})
	}
	return approved, list.Completeness == fleet.CompletenessComplete
}

// memberWords name members for a refusal: each by name and UID, the hub
// marked; "none" for none.
func memberWords(members []delivery.ClusterJoinState) string {
	if len(members) == 0 {
		return "none"
	}
	out := make([]string, len(members))
	for i, st := range members {
		out[i] = cmp.Or(st.Name, st.UID) + " (" + strings.Join(slices.DeleteFunc([]string{st.UID, st.Reason}, func(w string) bool { return w == "" }), ", ") + ")"
	}
	return strings.Join(out, ", ")
}

// memberNamed is the member whose name or UID is name.
func memberNamed(members []delivery.ClusterJoinState, name string) (delivery.ClusterJoinState, bool) {
	i := slices.IndexFunc(members, func(st delivery.ClusterJoinState) bool { return st.Name == name || st.UID == name })
	if i < 0 {
		return delivery.ClusterJoinState{}, false
	}
	return members[i], true
}

// The next steps of a member a producer cannot resolve: the hub's member
// list, read on the hub (the CLI) or as this server reads it (MCP).
const (
	memberListCLI = "pacto cluster list --context <hub> --registry " + refusal.RegistryPlaceholder + ", then plan again naming a member it lists"
	memberListMCP = "pacto_fleet_clusters, then pacto_block_plan naming a member it lists"
)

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
				" cannot be resolved to its installation key; the approved members read: "+memberWords(members)+
				": list them with what was not read, and plan again naming one").WithCLI(memberListCLI).WithMCP(memberListMCP))
		case !ok:
			out = append(out, *refusal.New(refusal.NotAMember, at+".member", in.Member+" is no approved member of this hub; its approved members: "+
				memberWords(members)+": name one by its name or UID").WithCLI(memberListCLI).WithMCP(memberListMCP))
		case in.Identity != "" && in.Identity != key:
			out = append(out, *refusal.New(refusal.NotAMember, at+".identity", in.Member+"'s installation key is "+key+", not "+in.Identity+
				": drop identity, which the plan resolves").WithCLI(memberListCLI).WithMCP(memberListMCP))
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

// installation is what the cluster of the caller's kubeconfig holds: its
// producer packages keyed by its UID, and profile platform while Pacto's
// producer installer runs there; none read when it cannot be read. The
// placements published under the caller's registry say where each
// environment runs.
// ponytail: the current context only, keyed by UID; a member named by name,
// or another context, reads unread until the hub's members are read too.
func (s *Service) installation(ctx context.Context) block.Facts {
	f := block.Facts{Placements: s.environmentMembers(ctx)}
	dyn, err := s.env().newDynamic()
	if err != nil {
		return f
	}
	files := func(ctx context.Context, repo, digest string) (map[string][]byte, error) {
		_, f, err := s.store(BlockCallerOf(ctx).Declare).Files(ctx, repo, digest, producer.MaxBytes+producer.MaxHostedBytes)
		return f, err
	}
	inv, err := producerpkg.Installed(ctx, dyn, files)
	if err != nil {
		return f
	}
	f.Producers = map[string][]block.InstalledProducer{inv.UID: inv.Held}
	if inv.Installer {
		f.Profile = block.ProfilePlatform
	}
	return f
}

// environmentMembers is the members each environment is placed on, from
// the placements published under the caller's registry (a cluster target,
// or a namespace on one); nil when no registry is named or they cannot be
// read.
func (s *Service) environmentMembers(ctx context.Context) map[string][]string {
	reg := BlockCallerOf(ctx).Declare.Registry
	if reg == "" {
		return nil
	}
	ps, err := s.InstalledPlacements(ctx, reg)
	if err != nil {
		return nil
	}
	return placedMembers(ps)
}

// placedMembers is the members each environment of ps is placed on, in
// placement name order; an environment offering target names no member.
func placedMembers(ps map[string]block.Placement) map[string][]string {
	out := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(ps)) {
		if p := ps[name]; p.Target.Cluster != "" && !slices.Contains(out[p.Environment], p.Target.Cluster) {
			out[p.Environment] = append(out[p.Environment], p.Target.Cluster)
		}
	}
	return out
}

// producerYAML is d as the YAML its declaration file holds.
func producerYAML(d producer.Doc) []byte {
	raw, _ := json.Marshal(d) // a Doc always marshals
	var doc any
	_ = json.Unmarshal(raw, &doc)
	out, _ := yaml.Marshal(doc) // decoded JSON always marshals
	return out
}

// SeedProducer publishes d under registry signed by signer, as
// publishProducer writes a producer, with no plan and no person: the seed
// registry's level 5 block (unified audit W25), so a producer read and its
// install detail run end to end with no cluster.
func (s *Service) SeedProducer(ctx context.Context, signer publish.Signer, registry string, d producer.Doc) (block.Ref, error) {
	reg := s.store(DeclareRequest{})
	repo := producer.Repository(registry, d.Name)
	img := publish.FilesArtifact(producer.MediaType, map[string][]byte{producer.File: producerYAML(d)}, func(string) string { return producer.MediaType })
	digest, err := reg.Write(ctx, repo, img)
	if err == nil {
		err = publish.SignDigest(ctx, reg, signer, repo, digest)
	}
	if err == nil {
		err = reg.Tag(ctx, repo, digest, d.Version)
	}
	if err == nil {
		s.indexProducer(ctx, repo, d.Version, digest)
	}
	return block.Ref{Repo: repo, Version: d.Version, Digest: digest}, err
}

// indexProducer writes the organization index entry of the producer
// published at repo, so pacto block list --kind producer lists every
// producer pacto block get producer/<name> reads (unified audit R6-37,
// RC71). Like any index write it never changes the publish's outcome; the
// fleet's index readers leave producer entries out (splitProducers).
func (s *Service) indexProducer(ctx context.Context, repo, version, digest string) {
	c := &contract.Contract{Service: contract.Service{Name: repo[strings.LastIndex(repo, "/")+1:], Version: version}}
	_ = s.keepIndexEntry(ctx, &contract.Bundle{Contract: c}, repo+":"+version, digest, orgindex.Publisher{}, "")
}
