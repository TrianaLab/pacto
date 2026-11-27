package app

import (
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"strconv"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// BlockKernel is the kernel every block goes through, with this service's
// planners (service, offering, golden path) and its registry.
func (s *Service) BlockKernel() *block.Kernel {
	return block.NewKernel(block.Options{Planners: s.blockPlanners(), Registry: blockRegistry{s}})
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
	if err != nil {
		return block.Block{}, err
	}
	return blockOf(r, b), nil
}

// List is one page of the blocks the registry's organization index lists,
// read newest entry per service, from the cursor (an entry index) and
// filtered by kind. An index read in part, or a listed bundle that cannot
// be read, makes the page partial.
func (g blockRegistry) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	rd := g.s.IndexEntries(ctx, indexCandidates("", q.Registry))
	var page block.ListPage
	if rd.status != impact.IndexRead {
		page.Partial = cmp.Or(rd.note, "the organization index was "+rd.status)
	}
	start, _ := strconv.Atoi(q.Cursor)
	for i := start; i < len(rd.entries); i++ {
		if len(page.Blocks) == q.Limit {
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
// declares service.offering (its parameters are its first configuration's
// schema), a golden path when it declares service.template, else a
// service; what it requires is its configuration refs. Its signer is left
// unknown: nothing here verified a signature.
func blockOf(r block.Ref, b *contract.Bundle) block.Block {
	c := b.Contract
	out := block.Block{Ref: r, Kind: block.KindService, Name: c.Service.Name, Suite: c.Checks, Files: map[string][]byte{}}
	switch {
	case c.Service.Offering != "":
		out.Kind, out.Name = block.KindOffering, c.Service.Offering
		if len(c.Configurations) > 0 && c.Configurations[0].Schema != "" {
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
	return out
}

// schemaDoc is raw as a parameter schema, nil when it is no JSON object.
func schemaDoc(raw []byte) schemax.Doc {
	var doc schemax.Doc
	_ = json.Unmarshal(raw, &doc)
	return doc
}
