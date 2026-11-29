package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
// planners (service, offering, golden path), its registry and who uses a
// block in the caller's fleet view.
func (s *Service) BlockKernel() *block.Kernel {
	return block.NewKernel(block.Options{Planners: s.blockPlanners(), Registry: blockRegistry{s}, Uses: s.blockUses})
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
	// Seen, when set, receives the engine's own plan and result, for a
	// surface that prints them whole.
	Seen *BlockSeen
}

// BlockSeen is what the engines behind a kernel call planned and did, as
// they report it: the declare plan and result, the accept plan and result.
type BlockSeen struct {
	DeclarePlan *DeclarePlan
	Declared    *DeclareResult
	AcceptPlan  *AcceptPlan
	Accepted    *AcceptResult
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
	decl := p.unchangedFiles[DefaultContractPath]
	if d != nil {
		decl = d.Contract()
	}
	return block.Plan{Name: p.Service, Declarations: decl, IntentDigest: p.IntentDigest}, nil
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
func (g blockRegistry) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	rd := g.s.IndexEntries(ctx, indexCandidates("", q.Registry))
	var page block.ListPage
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
		if q.Kind == "" || b.Kind == q.Kind {
			page.Blocks = append(page.Blocks, b)
		}
	}
	return page, nil
}

// blockOf is the bundle b as the kernel reads it: an offering when it
// declares service.offering (its parameters are its one configuration's
// inline schema; a ref or more than one configuration leaves them unread),
// a golden path when it declares service.template, else a service; what it
// requires is its configuration refs and the producers its producers file
// names (one that does not read fails suite check 6). Its signer is left
// unknown: nothing here verified a signature.
func blockOf(r block.Ref, b *contract.Bundle) block.Block {
	c := b.Contract
	out := block.Block{Ref: r, Kind: block.KindService, Name: c.Service.Name, Version: c.Service.Version, Contract: c.PactoVersion,
		Suite: c.Checks, Files: map[string][]byte{}}
	switch {
	case c.Service.Offering != "":
		out.Kind, out.Name = block.KindOffering, c.Service.Offering
		switch {
		case len(c.Configurations) > 1:
			out.ParamsUnread = fmt.Sprintf("the offering declares %d configurations and only one is read", len(c.Configurations))
		case len(c.Configurations) == 1 && c.Configurations[0].Schema == "":
			out.ParamsUnread = "configuration " + c.Configurations[0].Name + " takes its schema from " + c.Configurations[0].Ref + ", which is not read here"
		case len(c.Configurations) == 1:
			// An unreadable schema reads as an empty one: open, never closed.
			data, _ := fs.ReadFile(b.FS, c.Configurations[0].Schema)
			if out.Params = schemaDoc(data); out.Params == nil {
				out.Params = schemax.Doc{}
			}
		}
	case c.Service.Template != nil:
		out.Kind = block.KindGoldenPath
	}
	for _, i := range c.Interfaces {
		out.Produces = append(out.Produces, block.Output{Kind: "interface", Name: i.Name})
	}
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			out.Requires = append(out.Requires, block.Requirement{Kind: "configuration", Name: cfg.Name, Ref: cfg.Ref})
		}
	}
	_ = fs.WalkDir(b.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out.Files[path], _ = fs.ReadFile(b.FS, path)
		}
		return nil
	})
	producers, _ := block.ReadProducers(out.Files[block.ProducersFile])
	out.Requires = append(out.Requires, producers...)
	return out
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
// bound to the kernel's intent digest (which folds in the head of a claimed
// block's repository) so KernelDeclare takes it back.
func (s *Service) KernelPlanDeclare(ctx context.Context, req DeclareRequest) (*DeclarePlan, error) {
	got := &BlockSeen{}
	p, err := s.BlockKernel().PlanChange(WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got}), serviceChange(req))
	if got.DeclarePlan != nil && p.IntentDigest != "" {
		got.DeclarePlan.IntentDigest = p.IntentDigest
	}
	return got.DeclarePlan, err
}

// KernelDeclare plans req through the kernel and publishes it: bound to
// the intent digest the caller reviewed (--intent), else to the plan just
// drafted, which the engine plans again before anything is written.
func (s *Service) KernelDeclare(ctx context.Context, req DeclareRequest) (*DeclareResult, error) {
	got := &BlockSeen{}
	ctx = WithBlockCaller(ctx, BlockCaller{Declare: req, Seen: got})
	k, c := s.BlockKernel(), serviceChange(req)
	p := block.Plan{Kind: c.Kind, Change: c, IntentDigest: req.IntentDigest}
	if p.IntentDigest == "" {
		var err error
		if p, err = k.PlanChange(ctx, c); err != nil {
			return &DeclareResult{Plan: derefPlan(got.DeclarePlan)}, err
		}
		if got.DeclarePlan.Unchanged != "" { // nothing to publish: the baseline stands
			return &DeclareResult{Plan: *got.DeclarePlan, Files: got.DeclarePlan.unchangedFiles}, nil
		}
	}
	_, err := k.Publish(ctx, p, block.Approval{})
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
