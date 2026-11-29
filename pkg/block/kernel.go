package block

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/diff"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// Scratch starts a block from nothing: Dir is the folder a person wrote.
type Scratch struct{ Dir string }

// WrapSource is a workload that already runs, as the caller read it, and
// the values a person chose to expose: a Helm release (Kind "helm": Chart,
// ChartVersion, Repository, Values) or plain objects (Kind "objects").
type WrapSource struct {
	Kind, Name, Namespace           string
	Chart, ChartVersion, Repository string
	Values                          map[string]any
	Objects                         []map[string]any
	Choices                         []WrapChoice
}

// WrapChoice is one running value a person exposes as a parameter: its
// dotted path, its tier, its bounds and whether it is sensitive.
type WrapChoice struct {
	Path, Tier       string
	Minimum, Maximum *float64
	Enum             []any
	Sensitive        bool
}

// ExternalRef is an external system a service block claims: its identity
// and the offering it is meant to join.
type ExternalRef struct{ Identity, Offering string }

// Start is where a block's first draft comes from; exactly one is set.
type Start struct {
	Scratch       *Scratch
	Workload      *string
	Inferred      *Ref
	Wrap          *WrapSource
	GoldenPath    *Ref
	Catalog       *Ref
	Import        *Ref
	External      *ExternalRef
	UpgradeOrigin *Ref
	Revision      *Ref
}

// Name is the start's name as the CLI types it (workload, golden-path),
// "" for none.
func (s *Start) Name() string {
	if s == nil {
		return ""
	}
	for _, n := range []struct {
		name string
		set  bool
	}{{"scratch", s.Scratch != nil}, {"workload", s.Workload != nil}, {"inferred", s.Inferred != nil}, {"wrap", s.Wrap != nil},
		{"golden-path", s.GoldenPath != nil}, {"catalog", s.Catalog != nil}, {"import", s.Import != nil}, {"external", s.External != nil},
		{"upgrade-origin", s.UpgradeOrigin != nil}, {"revision", s.Revision != nil}} {
		if n.set {
			return n.name
		}
	}
	return ""
}

// Action is what a change does to its block.
type Action string

// The actions; the zero value is an edit.
const (
	ActionEdit   Action = "edit"
	ActionDelete Action = "delete"
	ActionRetire Action = "retire"
)

// AcceptRange is one dependency range a service accepts: Field names the
// dependency (every proposed range when empty) and Range the range when it
// differs from the proposed one.
type AcceptRange struct{ Field, Range string }

// Edit is a change to a block's values: once and per environment, against
// the parameters of Block (the block they fill, such as the offering a
// service consumes), the ranges it accepts and an overlay.
type Edit struct {
	Values       map[string]any
	Environments map[string]map[string]any
	Accept       []AcceptRange
	Overlay      []byte
	Block        *Ref
}

// Change is one change to a block: its kind and name, the registry it is
// published under, the version and owner a person sets, where its draft
// starts or what edit it makes, and for whom an agent runs it.
type Change struct {
	Kind           Kind
	Name, Registry string
	Version, Owner string
	Action         Action
	Start          *Start
	Edit           *Edit
	OnBehalfOf     string
}

// Affected is one consumer a change reaches and why.
type Affected struct{ Service, Why string }

// GateResult is one gate's verdict on a plan and the code it cites.
type GateResult struct {
	Gate, Verdict string
	Code          refusal.Code
}

// Plan is what a change would publish, decided without writing: the exact
// declarations, their grading, who they reach, the gates, the codes that
// need a person, the intent digest that names exactly this plan and the
// refusals that stop it.
type Plan struct {
	Kind         Kind
	Name         string
	Change       Change
	Declarations []byte
	// Files are the draft's other files, by path, when it writes more than
	// its declarations (a wrapped workload's schema and composition).
	Files       map[string][]byte
	Diff        diff.Result
	Impact      []Affected
	Gates       []GateResult
	NeedsPerson []refusal.Code
	// Notes are the rules the check could not judge, by field: why each
	// NeedsPerson code from the check is there.
	Notes        []Note
	IntentDigest string
	Refusals     []refusal.Refusal
}

// Approval is who publishes a plan: a person signs, an agent writes a
// draft on behalf of OnBehalfOf that a person accepts.
type Approval struct {
	Agent      bool
	OnBehalfOf string
}

// Planner plans and publishes the changes of one kind.
type Planner interface {
	Plan(ctx context.Context, c Change) (Plan, error)
	Publish(ctx context.Context, p Plan, a Approval) (Ref, error)
}

// Resolver reads published blocks: one by its pinned reference, and a page
// of those a registry lists.
type Resolver interface {
	Resolve(ctx context.Context, r Ref) (Block, error)
	List(ctx context.Context, q ListQuery) (ListPage, error)
}

// Options are a kernel's planners, its registry and how it reads the
// installation facts (nil reads none).
type Options struct {
	Planners map[Kind]Planner
	Registry Resolver
	Facts    func(context.Context) Facts
}

// ListQuery asks for one page of a registry's blocks of Kind (every kind
// when empty), from Cursor, at most Limit.
type ListQuery struct {
	Kind     Kind
	Registry string
	Cursor   string
	Limit    int
}

// ListPage is one page of blocks, the cursor of the next ("" at the end)
// and why the page may miss blocks ("" when the listing was read whole).
type ListPage struct {
	Blocks  []Block
	Next    string
	Partial string
}

// SetupIndex names the providers a block has setup steps for
// (docs/setup/<provider>.md).
type SetupIndex struct{ Providers []string }

// MaxListPage is the most blocks one page holds, and the page size when a
// query sets none.
const MaxListPage = 50

// Kernel is the one door every block goes through: it plans, publishes,
// resolves, lists, reads and tests the blocks of every registered kind.
type Kernel struct{ o Options }

// NewKernel is a kernel over o.
func NewKernel(o Options) *Kernel { return &Kernel{o: o} }

// planner is kind's planner and row; a kind with no row or no planner is
// ArgumentInvalid, naming the kinds that have both.
func (k *Kernel) planner(kind Kind) (Planner, KindSpec, error) {
	var names []string
	for _, s := range Kinds() {
		p, ok := k.o.Planners[s.Kind]
		if ok && s.Kind == kind {
			return p, s, nil
		}
		if ok {
			names = append(names, string(s.Kind))
		}
	}
	return nil, KindSpec{}, refusal.New(refusal.ArgumentInvalid, "kind", "no planner is registered for kind "+string(kind)+"; registered: "+strings.Join(names, ", "))
}

// PlanChange plans c: the kind's person rule names the codes that need a
// person, the edit's values are checked against the block they fill, then
// the kind's planner drafts the declarations and the intent. A refused
// change returns the plan with its refusals and the first as the error.
// Deleting or retiring is refused until the kind checks what still uses
// the block (in use unknown is never "not in use"), and so is an overlay,
// which nothing reads yet.
func (k *Kernel) PlanChange(ctx context.Context, c Change) (Plan, error) {
	pl, spec, err := k.planner(c.Kind)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Kind: c.Kind, Name: c.Name, Change: c, NeedsPerson: spec.Person(c)}
	switch {
	case c.Action == ActionDelete || c.Action == ActionRetire:
		p.Refusals = []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "action", "a "+string(c.Kind)+" block is not deleted or retired here yet: "+
			"nothing checks what still uses it")}
	case c.Edit != nil && len(c.Edit.Overlay) > 0:
		p.Refusals = []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "overlay", "an overlay is not accepted yet: narrow the values instead")}
	default:
		p.Refusals, p.Notes = k.checkEdit(ctx, c)
		// A rule the check could not judge is unknown, never a pass: a
		// person decides it.
		for _, n := range p.Notes {
			p.NeedsPerson = append(p.NeedsPerson, n.Code)
		}
	}
	if len(p.Refusals) > 0 {
		p.NeedsPerson = uniqueCodes(p.NeedsPerson)
		return p, &p.Refusals[0]
	}
	planned, err := pl.Plan(ctx, c)
	planned.Kind, planned.Change, planned.Name = c.Kind, c, cmp.Or(planned.Name, c.Name)
	planned.NeedsPerson = uniqueCodes(append(p.NeedsPerson, planned.NeedsPerson...))
	planned.Notes = append(p.Notes, planned.Notes...)
	return planned, err
}

// checkEdit is [Checked] over the values c's edit gives the block they
// fill, nil when the edit fills none. A block named by no digest is
// OfferingRefNotPinned: the values would fill whatever it resolves to next.
func (k *Kernel) checkEdit(ctx context.Context, c Change) ([]refusal.Refusal, []Note) {
	if c.Edit == nil || c.Edit.Block == nil {
		return nil, nil
	}
	if r := *c.Edit.Block; r.Digest == "" {
		return []refusal.Refusal{*refusal.New(refusal.OfferingRefNotPinned, r.String(), r.String()+" names no digest, so what it resolves to may change")}, nil
	}
	b, err := k.resolve(ctx, *c.Edit.Block)
	if err != nil {
		return []refusal.Refusal{*err}, nil
	}
	return Checked(ctx, Input{Block: b, Values: c.Edit.Values, Environments: c.Edit.Environments, Facts: k.facts(ctx)})
}

// facts are the installation facts, none when the kernel reads none.
func (k *Kernel) facts(ctx context.Context) Facts {
	if k.o.Facts == nil {
		return Facts{}
	}
	return k.o.Facts(ctx)
}

// Publish writes p through its kind's planner: a person's approval signs,
// an agent's writes a draft. A plan with refusals, or with no intent
// digest, writes nothing.
func (k *Kernel) Publish(ctx context.Context, p Plan, a Approval) (Ref, error) {
	if len(p.Refusals) > 0 {
		return Ref{}, &p.Refusals[0]
	}
	if p.IntentDigest == "" {
		return Ref{}, refusal.New(refusal.IntentRequired, "plan", "publishing takes the plan a person reviewed, with its intent digest: plan the change first")
	}
	pl, _, err := k.planner(p.Kind)
	if err != nil {
		return Ref{}, err
	}
	return pl.Publish(ctx, p, a)
}

// List is one page of the registry's blocks, at most MaxListPage.
func (k *Kernel) List(ctx context.Context, q ListQuery) (ListPage, error) {
	if k.o.Registry == nil {
		return ListPage{}, noRegistry()
	}
	if q.Limit <= 0 || q.Limit > MaxListPage {
		q.Limit = MaxListPage
	}
	return k.o.Registry.List(ctx, q)
}

// Get is the block r pins and the providers it has setup steps for.
func (k *Kernel) Get(ctx context.Context, r Ref) (Block, SetupIndex, error) {
	b, err := k.resolve(ctx, r)
	if err != nil {
		return Block{}, SetupIndex{}, err
	}
	var idx SetupIndex
	for name := range b.Files {
		if p, ok := strings.CutPrefix(name, "docs/setup/"); ok && strings.HasSuffix(p, ".md") && !strings.Contains(p, "/") && p != "agent-prompt.md" {
			idx.Providers = append(idx.Providers, strings.TrimSuffix(p, ".md"))
		}
	}
	slices.Sort(idx.Providers)
	return b, idx, nil
}

// resolve reads the block r pins: a reference with no digest is
// BlockRefNotPinned and an unreadable one RegistryUnreadable, unless the
// registry answered a refusal of its own.
func (k *Kernel) resolve(ctx context.Context, r Ref) (Block, *refusal.Refusal) {
	if k.o.Registry == nil {
		return Block{}, noRegistry()
	}
	if r.Digest == "" {
		return Block{}, refusal.New(refusal.BlockRefNotPinned, r.String(), r.String()+" names no digest, so what it resolves to may change")
	}
	b, err := k.o.Registry.Resolve(ctx, r)
	if err == nil {
		return b, nil
	}
	if re, ok := refusal.As(err); ok {
		return Block{}, re
	}
	return Block{}, refusal.New(refusal.RegistryUnreadable, r.String(), "reading "+r.String()+": "+err.Error())
}

// noRegistry refuses a read with no registry configured.
func noRegistry() *refusal.Refusal {
	return refusal.New(refusal.RegistryUnreadable, "registry", "no registry is configured, so no block can be read")
}

// String is r as an OCI reference: repo[:version][@digest].
func (r Ref) String() string {
	s := r.Repo
	if r.Version != "" {
		s += ":" + r.Version
	}
	if r.Digest != "" {
		s += "@" + r.Digest
	}
	return s
}

// ParseRef reads an OCI reference (oci:// optional) into a Ref.
func ParseRef(s string) Ref {
	repo, tag, digest := contract.SplitOCIRef(contract.TrimOCIScheme(s))
	return Ref{Repo: repo, Version: tag, Digest: digest}
}

// NoStart refuses a change whose start its kind's planner does not
// register.
func NoStart(c Change) error {
	if name := c.Start.Name(); name != "" {
		return refusal.New(refusal.ArgumentInvalid, "start", "no "+name+" start is registered for kind "+string(c.Kind))
	}
	return refusal.New(refusal.ArgumentInvalid, "start", "a change of kind "+string(c.Kind)+" names where its draft starts")
}

// uniqueCodes is codes with each code once, in first-seen order.
func uniqueCodes(codes []refusal.Code) []refusal.Code {
	var out []refusal.Code
	for _, c := range codes {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}
