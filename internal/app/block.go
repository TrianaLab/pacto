package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/semver"
)

// BlockKernel is the kernel every block goes through, with this service's
// planners (service, offering, golden path), its registry, who uses a
// block in the caller's fleet view, the render of an offering that hosts
// its producer, the objects Pacto wrote and the sandbox instances a test
// starts.
func (s *Service) BlockKernel() *block.Kernel {
	return block.NewKernel(block.Options{Planners: s.blockPlanners(), Registry: blockRegistry{s}, Uses: s.blockUses,
		Renderer: blockRenderer{}, Applier: blockApplier{}, Inventory: blockInventory{s}, Sandbox: blockSandbox{}})
}

// blockPlanners are the planners of the kinds this service plans, each a
// thin caller of the engine that planned the kind before the kernel.
func (s *Service) blockPlanners() map[block.Kind]block.Planner {
	return map[block.Kind]block.Planner{block.KindService: servicePlanner{s}, block.KindOffering: offeringPlanner{s}, block.KindGoldenPath: goldenPathPlanner{s}}
}

// BlockCaller is what a surface knows of its caller and the kernel's change
// does not carry: the declare request and the accept options its own
// credentials, cluster client, signing, view and trust fill. A planner
// starts from them and sets what the change names.
type BlockCaller struct {
	Declare DeclareRequest
	Accept  AcceptOptions
	// Catalog is whose signature a catalog start's pack must carry.
	Catalog CatalogSource
	// Seen, when set, receives the engine's own plan and result, for a
	// surface that prints them whole.
	Seen *BlockSeen
	// Sandbox is where a test's sandbox instance lands.
	Sandbox BlockSandbox
}

// BlockSeen is what the engines behind a kernel call planned and did, as
// they report it: the declare plan and result, the accept plan and result.
type BlockSeen struct {
	DeclarePlan *DeclarePlan
	Declared    *DeclareResult
	AcceptPlan  *AcceptPlan
	Accepted    *AcceptResult
	// Catalog is what a catalog publish did with each entry.
	Catalog []CatalogPublished
}

// seen is the caller's BlockSeen, a throwaway one when it set none.
func seen(ctx context.Context) *BlockSeen {
	return cmp.Or(blockCaller(ctx).Seen, &BlockSeen{})
}

type blockCallerKey struct{}

// WithBlockCaller is ctx carrying c for the planners of BlockKernel.
func WithBlockCaller(ctx context.Context, c BlockCaller) context.Context {
	return context.WithValue(ctx, blockCallerKey{}, c)
}

// blockCaller is the caller ctx carries, zero when none.
func blockCaller(ctx context.Context) BlockCaller {
	c, _ := ctx.Value(blockCallerKey{}).(BlockCaller)
	return c
}

// planDeclared plans req through the declare engine: the declarations are
// the exact pacto.yaml it would publish (the baseline's own when nothing
// changed).
func planDeclared(ctx context.Context, s *Service, req DeclareRequest) (block.Plan, error) {
	p, d, err := s.PlanDeclare(ctx, req)
	seen(ctx).DeclarePlan = p
	if err != nil {
		return block.Plan{}, err
	}
	files := maps.Clone(p.unchangedFiles)
	if d != nil {
		files = d.Files()
	}
	return block.Plan{Name: p.Service, Declarations: files[DefaultContractPath], Files: files, IntentDigest: p.IntentDigest}, nil
}

// declareBlock publishes the plan p reviewed through the declare engine,
// bound to its intent digest: a person signs the declared version, an
// agent writes a draft on behalf of whom the approval names.
func declareBlock(ctx context.Context, s *Service, req DeclareRequest, p block.Plan, a block.Approval) (block.Ref, error) {
	req.IntentDigest, req.Agent, req.OnBehalfOf = p.IntentDigest, req.Agent || a.Agent, cmp.Or(a.OnBehalfOf, req.OnBehalfOf)
	res, err := s.Declare(ctx, req)
	seen(ctx).Declared = res
	if err != nil {
		return block.Ref{}, err
	}
	if res.Published == "" {
		return block.Ref{Repo: res.Plan.BundleRepo, Version: res.Plan.Unchanged}, nil
	}
	r := block.ParseRef(res.Published)
	r.Version = res.Tag
	return r, nil
}

// blockRegistry reads published blocks through the service's bundle store
// and lists them from the organization index.
type blockRegistry struct{ s *Service }

// Resolve reads the bundle r pins as a block.
func (g blockRegistry) Resolve(ctx context.Context, r block.Ref) (block.Block, error) {
	b, err := g.s.ResolveBundle(ctx, contract.OCIScheme+r.String())
	if nf := (*oci.ArtifactNotFoundError)(nil); errors.As(err, &nf) {
		return block.Block{}, fmt.Errorf("%w: %w", block.ErrNotFound, err)
	}
	if err != nil {
		return block.Block{}, err
	}
	return blockOf(r, b), nil
}

// Head is the digest of repo's newest version, "" when the registry holds
// no such repository or no version in it, read through the registry the
// caller's declare engine writes to.
func (g blockRegistry) Head(ctx context.Context, repo string) (string, error) {
	reg := g.s.store(blockCaller(ctx).Declare)
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return "", err
	}
	tag := newestTag(tags)
	if tag == "" {
		return "", nil
	}
	r, err := reg.Head(ctx, repo+":"+tag)
	switch {
	case err != nil:
		return "", err
	case r == nil:
		return "", fmt.Errorf("%s lists tag %s, whose manifest it does not serve", repo, tag)
	}
	return r.Digest, nil
}

// Previous is the pinned reference of the newest version of r's repository
// below r's version, no digest when none is, read through the registry the
// caller's declare engine writes to.
func (g blockRegistry) Previous(ctx context.Context, r block.Ref) (block.Ref, error) {
	reg := g.s.store(blockCaller(ctx).Declare)
	tags, err := reg.Tags(ctx, r.Repo)
	if err != nil {
		return block.Ref{}, err
	}
	for _, t := range semver.Filter(tags) {
		if semver.Compare(t, r.Version) >= 0 {
			continue
		}
		head, err := reg.Head(ctx, r.Repo+":"+t)
		if err != nil || head == nil {
			return block.Ref{}, err
		}
		return block.Ref{Repo: r.Repo, Version: t, Digest: head.Digest}, nil
	}
	return block.Ref{}, nil
}

// List is one page of the blocks the registry's organization index lists,
// read newest entry per service, from the cursor (an entry index) and
// filtered by kind. A page reads at most q.Limit entries, matching or not,
// so a kind filter answers a short page with Next rather than pulling the
// whole index. An index read in part, or a listed bundle that cannot be
// read, makes the page partial.
// The index lists published versions only, so a draft or inferred listing
// answers a partial empty page, and a consumable one keeps the offerings
// the caller may consume in the fleet the registry publishes.
func (g blockRegistry) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	if q.State == block.StateDraft || q.State == block.StateInferred {
		return block.ListPage{Partial: "the organization index lists published blocks only, so no " + string(q.State) + " block was read"}, nil
	}
	var page block.ListPage
	var consumable map[string]bool
	if q.Consumable {
		var err error
		if consumable, page.Partial, err = g.consumable(ctx, q.Registry); err != nil {
			return block.ListPage{}, err
		}
	}
	// q.Registry is a prefix (host/path) the blocks are pushed under, and a
	// push of host/path/<name> keeps its entry in the index of a repository
	// under it: read the candidates such a push writes to.
	rd := g.s.IndexEntries(ctx, indexCandidates("", strings.TrimSuffix(q.Registry, "/")+"/_"))
	if rd.status != impact.IndexRead {
		page.Partial = cmp.Or(rd.note, "the organization index was "+rd.status)
	}
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(rd.entries) {
		return block.ListPage{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("cursor %q is no position in this index of %d entries: pass the next a page answered", q.Cursor, len(rd.entries)))
	}
	for i := start; i < len(rd.entries); i++ {
		if i-start == q.Limit {
			page.Next = strconv.Itoa(i)
			break
		}
		r := block.ParseRef(rd.entries[i].Bundle)
		r.Version = rd.entries[i].Version
		b, err := g.Resolve(ctx, r)
		if err != nil {
			page.Partial = "reading " + r.String() + ": " + err.Error()
			continue
		}
		if listed(q, consumable, b) {
			page.Blocks = append(page.Blocks, b)
		}
	}
	return page, nil
}

// listed is whether b is of q's kind and, for a consumable listing, among
// the offerings consumable names.
func listed(q block.ListQuery, consumable map[string]bool, b block.Block) bool {
	return (q.Kind == "" || b.Kind == q.Kind) && (!q.Consumable || consumable[b.Name])
}

// consumable is the offerings, by name, the caller may consume in its
// fleet (the declare request's, else the fleet registry publishes), and
// why the read may miss some ("" when read whole).
func (g blockRegistry) consumable(ctx context.Context, registry string) (map[string]bool, string, error) {
	snap := blockCaller(ctx).Declare.Fleet
	if snap == nil {
		var opts FleetOptions
		if registry != "" {
			opts.Discover = []string{registry}
		}
		var err error
		if snap, err = g.s.Fleet(ctx, opts); err != nil {
			return nil, "", err
		}
	}
	list, _ := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true, Limit: fleet.MaxEntityLimit,
		Installations: fleet.DeclaredInstallations(ctx, g.s.InstallationConfig(""))}) // ponytail: a fixed valid filter
	names := map[string]bool{}
	for _, e := range list.Entities {
		names[e.Key] = true
	}
	if list.Meta.Completeness != fleet.CompletenessComplete || list.Truncated {
		return names, "the offerings you may consume were read in part, so one missing here may be consumable", nil
	}
	return names, "", nil
}

// blockOf is the bundle b as the kernel reads it (block.FromBundle), with
// every file it holds and the external systems requiresOf names.
func blockOf(r block.Ref, b *contract.Bundle) block.Block {
	files := map[string][]byte{}
	_ = fs.WalkDir(b.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[path], _ = fs.ReadFile(b.FS, path)
		}
		return nil
	})
	out := block.FromBundle(r, b.Contract, files)
	for _, q := range requiresOf(b.Contract) {
		if q.Kind == block.RequirementExternal { // FromBundle reads the configuration refs
			out.Requires = append(out.Requires, q)
		}
	}
	return out
}

// requiresOf is what c requires: its configuration refs and the external
// systems with no contract it depends on, each with its setup provider and
// the readiness claim that checks its setup.
func requiresOf(c *contract.Contract) []block.Requirement {
	var out []block.Requirement
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			out = append(out, block.Requirement{Kind: "configuration", Name: cfg.Name, Ref: cfg.Ref})
		}
	}
	for _, d := range c.Dependencies {
		if d.External && d.Ref == "" {
			out = append(out, block.Requirement{Kind: block.RequirementExternal, Name: d.Name,
				Readiness: setupClaim(c, d.Name), Provider: block.SetupProvider(cmp.Or(d.Identity, d.Name))})
		}
	}
	return out
}

// setupClaim is the readiness claim that checks the external system name
// once set up (id setup-<name>), "" when c declares none.
func setupClaim(c *contract.Contract, name string) string {
	if c.Readiness == nil {
		return ""
	}
	for _, cl := range c.Readiness.Claims {
		if cl.ID == "setup-"+name {
			return cl.ID
		}
	}
	return ""
}

// schemaDoc is raw as a parameter schema, nil when it is no JSON object.
func schemaDoc(raw []byte) schemax.Doc {
	var doc schemax.Doc
	_ = json.Unmarshal(raw, &doc)
	return doc
}

// serviceChange is the kernel change a declare request names: an external
// system it claims (Service external:<identity>) or the workload it reads.
func serviceChange(req DeclareRequest) block.Change {
	c := block.Change{Kind: block.KindService, Registry: req.Registry, OnBehalfOf: req.OnBehalfOf}
	if id, ok := strings.CutPrefix(req.Service, fleet.ExternalSubjectPrefix); ok {
		c.Name, c.Owner, c.Start = req.Name, req.Owner, &block.Start{External: &block.ExternalRef{Identity: id, Offering: req.Offering}}
		return c
	}
	w := req.Service
	c.Start = &block.Start{Workload: &w}
	return c
}

// KernelPlanDeclare is pacto declare's and pacto claim's plan, drafted
// through the kernel's service planner: the declare plan it printed before,
// with the declare engine's own intent digest, which binds the baseline
// version, so the plan pacto declare, pacto_declare and the dashboard hand
// out carries one digest whichever surface planned it.
func (s *Service) KernelPlanDeclare(ctx context.Context, req DeclareRequest) (*DeclarePlan, error) {
	got := &BlockSeen{}
	_, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got}), serviceChange(req))
	return got.DeclarePlan, err
}

// KernelDeclare plans req through the kernel and publishes that plan: the
// declare engine's intent digest must still be the one the caller reviewed
// (--intent, from any surface), else PlanStale, and the kernel's compare
// and swap guards the head from this plan to the write.
func (s *Service) KernelDeclare(ctx context.Context, req DeclareRequest) (*DeclareResult, error) {
	got := &BlockSeen{}
	ctx = WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got})
	k := s.BlockKernel()
	p, err := k.PlanChange(ctx, serviceChange(req))
	if err != nil {
		return &DeclareResult{Plan: derefPlan(got.DeclarePlan)}, err
	}
	dp := got.DeclarePlan
	if req.IntentDigest != "" && req.IntentDigest != dp.IntentDigest {
		return &DeclareResult{Plan: *dp}, refusal.StalePlan("--intent", req.IntentDigest, dp.IntentDigest).WithCLI(req.command(dp.IntentDigest))
	}
	if dp.Unchanged != "" { // nothing to publish: the baseline stands
		return &DeclareResult{Plan: *dp, Files: dp.unchangedFiles}, nil
	}
	_, err = k.Publish(ctx, p, block.Approval{})
	return got.Declared, err
}

// derefPlan is p's value, zero when nil.
func derefPlan(p *DeclarePlan) DeclarePlan {
	if p == nil {
		return DeclarePlan{}
	}
	return *p
}

// acceptChange is the kernel's accept edit for opts: the accepting service
// and each field, every proposed range when opts.Proposed.
func acceptChange(opts AcceptOptions) (block.Change, AcceptOptions) {
	ranges := []block.AcceptRange{}
	if opts.Proposed {
		ranges = append(ranges, block.AcceptRange{})
	}
	for _, f := range opts.Fields {
		ranges = append(ranges, block.AcceptRange{Field: f})
	}
	c := block.Change{Kind: block.KindService, Name: opts.Ref, OnBehalfOf: opts.OnBehalfOf, Edit: &block.Edit{Accept: ranges}}
	opts.Proposed, opts.Fields = false, nil
	return c, opts
}

// KernelPlanAccept is pacto accept's plan, drafted through the kernel's
// service planner.
func (s *Service) KernelPlanAccept(ctx context.Context, opts AcceptOptions) (*AcceptPlan, error) {
	got := &BlockSeen{}
	c, base := acceptChange(opts)
	_, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Accept: base, Seen: got}), c)
	return got.AcceptPlan, err
}

// KernelAccept plans opts through the kernel and signs or drafts the
// record: bound to the intent the caller reviewed, else to the plan just
// drafted.
func (s *Service) KernelAccept(ctx context.Context, opts AcceptOptions) (*AcceptResult, error) {
	got := &BlockSeen{}
	c, base := acceptChange(opts)
	ctx = WithBlockCaller(ctx, BlockCaller{Accept: base, Seen: got})
	k := s.BlockKernel()
	p := block.Plan{Kind: c.Kind, Change: c, IntentDigest: opts.Intent}
	if p.IntentDigest == "" {
		var err error
		if p, err = k.PlanChange(ctx, c); err != nil {
			return &AcceptResult{Plan: got.AcceptPlan}, err
		}
	}
	_, err := k.Publish(ctx, p, block.Approval{})
	return got.Accepted, err
}
