package block

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// fakeRegistry holds blocks by repo@digest and lists them in order.
type fakeRegistry struct {
	blocks  map[string]Block
	order   []string
	err     error
	headErr error
	prevErr error
	listErr error
}

func (f *fakeRegistry) add(b Block) *fakeRegistry {
	if f.blocks == nil {
		f.blocks = map[string]Block{}
	}
	key := b.Ref.Repo + "@" + b.Ref.Digest
	f.blocks[key] = b
	f.order = append(f.order, key)
	return f
}

func (f *fakeRegistry) Resolve(_ context.Context, r Ref) (Block, error) {
	if f.err != nil {
		return Block{}, f.err
	}
	b, ok := f.blocks[r.Repo+"@"+r.Digest]
	if !ok {
		return Block{}, fmt.Errorf("%w: %w", ErrNotFound, refusal.New(refusal.NotFound, r.String(), "no such block"))
	}
	return b, nil
}

func (f *fakeRegistry) List(_ context.Context, q ListQuery) (ListPage, error) {
	start, _ := strconv.Atoi(q.Cursor)
	var page ListPage
	for i := start; i < len(f.order); i++ {
		if len(page.Blocks) == q.Limit {
			page.Next = strconv.Itoa(i)
			break
		}
		page.Blocks = append(page.Blocks, f.blocks[f.order[i]])
	}
	return page, f.listErr
}

// Head is the digest of the block last added under repo, "" for none.
func (f *fakeRegistry) Head(_ context.Context, repo string) (string, error) {
	if f.headErr != nil {
		return "", f.headErr
	}
	for i := len(f.order) - 1; i >= 0; i-- {
		if b := f.blocks[f.order[i]]; b.Ref.Repo == repo {
			return b.Ref.Digest, nil
		}
	}
	return "", nil
}

// Previous is the block of r's repository added just before the one at
// r's version, none when that is the first.
func (f *fakeRegistry) Previous(_ context.Context, r Ref) (Ref, error) {
	var prev Ref
	for _, key := range f.order {
		b := f.blocks[key]
		if b.Ref.Repo != r.Repo {
			continue
		}
		if b.Version == r.Version {
			return prev, f.prevErr
		}
		prev = b.Ref
	}
	return Ref{}, f.prevErr
}

// fakePlanner records what it was asked and answers a plan per change.
type fakePlanner struct {
	changes   []Change
	approvals []Approval
	err       error
	files     map[string][]byte
	params    schemax.Doc
}

// observed is a producers file naming a producer a detection observed.
var observed = map[string][]byte{ProducersFile: []byte("observed:\n  name: pg\n  detection: k8s:db/pg\n")}

func (f *fakePlanner) Plan(_ context.Context, c Change) (Plan, error) {
	f.changes = append(f.changes, c)
	if f.err != nil {
		return Plan{}, f.err
	}
	return Plan{Declarations: []byte("service: " + cmp.Or(c.Name, "unnamed")), Files: f.files, Params: f.params, IntentDigest: "sha256:intent"}, nil
}

func (f *fakePlanner) Publish(_ context.Context, p Plan, a Approval) (Ref, error) {
	f.approvals = append(f.approvals, a)
	version := "0.1.0"
	if a.Agent {
		version = "draft-1"
	}
	return Ref{Repo: "reg.io/acme/" + p.Name, Version: version, Digest: "sha256:out"}, nil
}

func pinned(repo string) Ref { return Ref{Repo: repo, Version: "1.0.0", Digest: "sha256:" + repo} }

func TestKernelPlanDispatchesByKind(t *testing.T) {
	svc, off := &fakePlanner{}, &fakePlanner{files: observed}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: svc, KindOffering: off}})
	w := "billing/invoices"
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "invoices", Start: &Start{Workload: &w}})
	if err != nil || len(svc.changes) != 1 || len(off.changes) != 0 || p.Kind != KindService || p.Name != "invoices" || p.Change.Start.Name() != "workload" ||
		string(p.Declarations) != "service: invoices" || p.NeedsPerson != nil {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg", Action: ActionEdit}); err != nil || len(off.changes) != 1 {
		t.Fatal(err)
	}
}

// TestKernelPlanRefusesDestructiveAndOverlay: deleting or retiring needs a
// person, and is refused with the kind's in-use code while nothing reads
// what uses the block (a service version's retire; an offering's retire keeps
// its users); an overlay is refused too. The planner never runs.
func TestKernelPlanRefusesDestructiveAndOverlay(t *testing.T) {
	off := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: off, KindService: off}})
	for _, c := range []Change{{Kind: KindOffering, Name: "pg", Action: ActionDelete}, {Kind: KindService, Name: "pay", Version: "1.0.0", Action: ActionRetire}} {
		a := string(c.Kind) + "/" + string(c.Action)
		p, err := k.PlanChange(t.Context(), c)
		code := refusal.OfferingInUse
		if c.Kind == KindService {
			code = refusal.VersionInUse
		}
		if r, ok := refusal.As(err); !ok || r.Code != code || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) || len(off.changes) != 0 {
			t.Fatalf("%s: %+v %v", a, p, err)
		}
	}
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Edit: &Edit{Overlay: []byte("{}")}}); err == nil || len(off.changes) != 0 {
		t.Fatal("an overlay planned")
	}
}

// TestKernelPlanRefusesUnplannedKinds: a kind with no planner is
// ArgumentInvalid naming the kinds that have one, and a planner's error
// stands.
func TestKernelPlanRefusesUnplannedKinds(t *testing.T) {
	off := &fakePlanner{err: errors.New("boom")}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}, KindOffering: off}})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindGoldenPath})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Message != "No planner is registered for kind golden-path; registered: service, offering." {
		t.Fatalf("%v", err)
	}
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"}); err == nil || err.Error() != "boom" || p.Kind != KindOffering || p.Name != "pg" {
		t.Fatal(err)
	}
	// A kind that is a field elsewhere says where it is planned, with the
	// registered kind its name sits in as the closest.
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}, KindEnvironmentOffering: &fakePlanner{}}})
	_, err = k.PlanChange(t.Context(), Change{Kind: "environment"})
	if r, ok := refusal.As(err); !ok || r.Closest != string(KindEnvironmentOffering) || !strings.Contains(r.Message, "edit add_environments") {
		t.Fatalf("%+v", r)
	}
}

// TestKernelPlanChecksTheEditFirst: values an edit gives a block are
// judged by Check before the planner runs, against the block the
// registry resolves; an unpinned or unreadable block refuses the plan.
func TestKernelPlanChecksTheEditFirst(t *testing.T) {
	pl := &fakePlanner{}
	b := pg(t)
	b.Ref = pinned("reg.io/acme/postgresql")
	reg := (&fakeRegistry{}).add(b)
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: reg,
		Facts: func(context.Context) Facts { return Facts{Consumable: []string{"postgresql"}, Read: true} }})
	ref := b.Ref
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Block: &ref, Values: map[string]any{"region": "eu", "storageGi": 900}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterOutOfRange || len(p.Refusals) != 1 || len(pl.changes) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.Publish(t.Context(), p, Approval{}); err == nil || len(pl.approvals) != 0 {
		t.Fatal("a refused plan published")
	}
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Edit: &Edit{Block: &ref, Values: map[string]any{"region": "eu"}}}); err != nil || len(pl.changes) != 1 {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ref  Ref
		reg  Resolver
		code refusal.Code
	}{
		{Ref{Repo: "reg.io/acme/postgresql", Version: "1.0.0"}, reg, refusal.OfferingRefNotPinned},
		{pinned("reg.io/acme/gone"), reg, refusal.NotFound},
		{ref, &fakeRegistry{err: errors.New("registry down")}, refusal.RegistryUnreadable},
		{ref, nil, refusal.RegistryUnreadable},
	} {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: tc.reg})
		_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Edit: &Edit{Block: &tc.ref}})
		if r, ok := refusal.As(err); !ok || r.Code != tc.code {
			t.Errorf("%s: %v", tc.ref, err)
		}
	}
}

// TestKernelPublishSignsOrDrafts: the kernel hands the approval to the
// kind's planner, which signs for a person and drafts for an agent; a plan
// with no intent digest or of a kind with no planner writes nothing.
func TestKernelPublishSignsOrDrafts(t *testing.T) {
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "invoices"})
	if r, err := k.Publish(t.Context(), p, Approval{}); err != nil || r.Version != "0.1.0" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := k.Publish(t.Context(), p, Approval{Agent: true, OnBehalfOf: "ana"}); err != nil || r.Version != "draft-1" || pl.approvals[1].OnBehalfOf != "ana" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := k.Publish(t.Context(), p, Approval{Agent: true, OnBehalfOf: refusal.AskPerson}); err == nil {
		t.Fatal("an agent's draft for a placeholder person published")
	} else if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid {
		t.Fatalf("placeholder: %v", err)
	}
	if _, err := k.Publish(t.Context(), Plan{Kind: KindService}, Approval{}); err == nil {
		t.Fatal("a plan with no intent published")
	}
	if _, err := k.Publish(t.Context(), Plan{Kind: KindPolicy, IntentDigest: "sha256:x"}, Approval{}); err == nil {
		t.Fatal("a kind with no planner published")
	}
}

func TestKernelListAndGet(t *testing.T) {
	reg := &fakeRegistry{}
	for i := range MaxListPage + 1 {
		reg.add(Block{Ref: pinned("reg.io/acme/b" + strconv.Itoa(i))})
	}
	b := reg.blocks[reg.order[0]]
	b.Files = map[string][]byte{"docs/setup/aws.md": nil, "docs/setup/agent-prompt.md": nil, "docs/setup/gcp.md": nil, "docs/setup/x/y.md": nil, "docs/setup/notes.txt": nil}
	reg.blocks[reg.order[0]] = b
	k := NewKernel(Options{Registry: reg})
	page, err := k.List(t.Context(), ListQuery{Limit: 1000})
	if err != nil || len(page.Blocks) != MaxListPage || page.Next != strconv.Itoa(MaxListPage) {
		t.Fatalf("%d %q %v", len(page.Blocks), page.Next, err)
	}
	if page, _ := k.List(t.Context(), ListQuery{Cursor: page.Next, Limit: 10}); len(page.Blocks) != 1 || page.Next != "" {
		t.Fatalf("%+v", page)
	}
	got, idx, err := k.Get(t.Context(), b.Ref)
	if err != nil || got.Ref != b.Ref || !slices.Equal(idx.Providers, []string{"aws", "gcp"}) {
		t.Fatalf("%+v %+v %v", got, idx, err)
	}
	if _, _, err := k.Get(t.Context(), Ref{Repo: "reg.io/acme/b0"}); err == nil {
		t.Fatal("an unpinned get answered")
	}
	if _, err := NewKernel(Options{}).List(t.Context(), ListQuery{}); err == nil {
		t.Fatal("no registry listed")
	}
}

// listQueries records the queries a registry was asked.
type listQueries struct {
	fakeRegistry
	got []ListQuery
}

func (l *listQueries) List(ctx context.Context, q ListQuery) (ListPage, error) {
	l.got = append(l.got, q)
	return l.fakeRegistry.List(ctx, q)
}

// TestKernelListFilters: state, source and consumable are checked before
// the registry is read, and a consumable listing lists offerings.
func TestKernelListFilters(t *testing.T) {
	reg := &listQueries{}
	k := NewKernel(Options{Registry: reg})
	for _, q := range []ListQuery{{State: "gone"}, {Source: "elsewhere"}, {Kind: KindService, Consumable: true}, {Environment: "prod"}, {Installation: "eu"}} {
		if _, err := k.List(t.Context(), q); codeOf(err) != refusal.ArgumentInvalid {
			t.Fatalf("%+v: %v", q, err)
		}
	}
	if _, err := k.List(t.Context(), ListQuery{Consumable: true, State: StateBuilt, Source: SourceInstallation}); err != nil || len(reg.got) != 1 ||
		reg.got[0].Kind != KindOffering || !reg.got[0].Consumable || reg.got[0].Limit != MaxListPage {
		t.Fatalf("%+v %v", reg.got, err)
	}
}

// TestKernelListRefusesAnUnknownKind: a kind Pacto does not know is
// refused with the kinds it does, never answered with an empty page; the
// kind spelled with an underscore is the closest.
func TestKernelListRefusesAnUnknownKind(t *testing.T) {
	reg := &listQueries{}
	k := NewKernel(Options{Registry: reg})
	_, err := k.List(t.Context(), ListQuery{Kind: "golden_path"})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ArgumentInvalid || r.Path != "kind" || r.Closest != "golden-path" ||
		!strings.Contains(r.Message, "environment-offering") || len(reg.got) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ := refusal.As(func() error { _, err := k.List(t.Context(), ListQuery{Kind: "widget"}); return err }()); r == nil || r.Closest != "" {
		t.Fatalf("widget: %+v", r)
	}
}

// TestKernelListNarrowedByText: q keeps the blocks whose name holds it,
// ignoring case (A38).
func TestKernelListNarrowedByText(t *testing.T) {
	reg := &fakeRegistry{}
	for _, name := range []string{"orders", "billing", "Orders-Cache"} {
		reg.add(Block{Name: name, Ref: pinned("reg.io/acme/" + name)})
	}
	page, err := NewKernel(Options{Registry: reg}).List(t.Context(), ListQuery{Q: "order"})
	if err != nil || len(page.Blocks) != 2 || page.Blocks[0].Name != "orders" || page.Blocks[1].Name != "Orders-Cache" {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestStartNameAndRefs(t *testing.T) {
	var none *Start
	r := &Ref{}
	w := "x"
	for want, s := range map[string]*Start{"": none, "scratch": {Scratch: &Scratch{}}, "workload": {Workload: &w}, "inferred": {Inferred: r}, "wrap": {Wrap: &WrapSource{}},
		"golden-path": {GoldenPath: r}, "catalog": {Catalog: r}, "import": {Import: r}, "external": {External: &ExternalRef{}},
		"upgrade-origin": {UpgradeOrigin: r}, "revision": {Revision: r}} {
		if got := s.Name(); got != want {
			t.Errorf("%q: %q", want, got)
		}
	}
	if got := (&Start{}).Name(); got != "" {
		t.Errorf("empty start: %q", got)
	}
	ref := ParseRef("oci://reg.io:5000/acme/pg:1.0.0@sha256:ab")
	if ref != (Ref{Repo: "reg.io:5000/acme/pg", Version: "1.0.0", Digest: "sha256:ab"}) || ref.String() != "reg.io:5000/acme/pg:1.0.0@sha256:ab" || (Ref{Repo: "r"}).String() != "r" {
		t.Fatalf("%+v %s", ref, ref)
	}
}

func TestNoStart(t *testing.T) {
	w := "x"
	for c, want := range map[*Change]string{
		{Kind: KindOffering, Start: &Start{Workload: &w}}: "No workload start is registered for kind offering; " +
			"kind service takes it: plan kind service with start workload.",
		{Kind: KindService, Start: &Start{Workload: &w}}: "No workload start is registered for kind service.",
		{Kind: KindService}: "A change of kind service names where its draft starts.",
	} {
		if r, ok := refusal.As(NoStart(*c)); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "start" || r.Message != want {
			t.Errorf("%+v", r)
		}
	}
}

// TestNoStartNamesTheKindThatTakesIt: a golden_path start on kind service
// (the agent-service run) names golden-path in closest and its plan as
// both next steps.
func TestNoStartNamesTheKindThatTakesIt(t *testing.T) {
	r, _ := refusal.As(NoStart(Change{Kind: KindService, Name: "triage-agent", Start: &Start{GoldenPath: &Ref{Repo: "r"}}}))
	if r == nil || r.Closest != "golden-path" || !strings.Contains(r.Message, "plan kind golden-path with start golden_path") ||
		r.CLI != "pacto block plan golden-path/triage-agent --start golden-path:<value>" ||
		r.MCP != `pacto_block_plan {"kind":"golden-path","name":"triage-agent","start":{"golden_path":<value>}}` {
		t.Fatalf("%+v", r)
	}
	r, _ = refusal.As(NoStart(Change{Kind: KindPolicy, Start: &Start{Scratch: &Scratch{}}}))
	if r == nil || r.Closest != "service, producer, interface, adapter" || !strings.Contains(r.Message, "kind service or kind producer or kind interface or kind adapter takes it") ||
		!strings.Contains(r.CLI, "service/<name>") {
		t.Fatalf("%+v", r)
	}
}

// TestPlannableKinds: a kind with a planner and no pending story is
// plannable, in Kinds' order; one with no planner is not.
func TestPlannableKinds(t *testing.T) {
	k := NewKernel(Options{Planners: map[Kind]Planner{KindPolicy: nil, KindService: nil, KindCatalog: nil}})
	var got []Kind
	for _, s := range k.PlannableKinds() {
		if s.Purpose == "" {
			t.Errorf("%s has no purpose", s.Kind)
		}
		got = append(got, s.Kind)
	}
	if !slices.Equal(got, []Kind{KindService, KindPolicy, KindCatalog}) {
		t.Fatalf("%v", got)
	}
}

// TestEveryFilledKindHasAPurpose: the plan tool lists each kind with its
// purpose, so no filled row leaves it empty.
func TestEveryFilledKindHasAPurpose(t *testing.T) {
	for _, s := range Kinds() {
		if s.Pending == "" && s.Purpose == "" {
			t.Errorf("%s has no purpose", s.Kind)
		}
	}
}

// TestKernelPlanCarriesUncheckedRules: a rule the edit's check could not
// judge (no installation list read) plans, with its code among the codes
// a person decides: an unchecked rule never reads as a pass.
func TestKernelPlanCarriesUncheckedRules(t *testing.T) {
	b := Block{Kind: KindOffering, Name: "http-route", Ref: pinned("reg.io/acme/http-route"), Params: schemax.Doc{"type": "object", "additionalProperties": false,
		"properties": map[string]any{"host": map[string]any{"type": "string", "x-pacto-allowed": "domains"}}}}
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: (&fakeRegistry{}).add(b)})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Block: &b.Ref, Values: map[string]any{"host": "x.example.com"}}})
	if err != nil || !slices.Contains(p.NeedsPerson, refusal.AllowedListUnchecked) || len(pl.changes) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestKernelPlanNamesEachUncheckedField: two fields closed against lists
// the kernel did not read need a person once, and the plan names both.
func TestKernelPlanNamesEachUncheckedField(t *testing.T) {
	b := Block{Kind: KindOffering, Name: "certificate", Ref: pinned("reg.io/acme/certificate"), Params: schemax.Doc{"type": "object", "additionalProperties": false,
		"properties": map[string]any{"host": map[string]any{"type": "string", "x-pacto-allowed": "domains"}, "issuer": map[string]any{"type": "string", "x-pacto-allowed": "issuers"}}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}, Registry: (&fakeRegistry{}).add(b)})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Block: &b.Ref, Values: map[string]any{"host": "x.example.com", "issuer": "le"}}})
	if err != nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.AllowedListUnchecked}) || len(p.Notes) != 2 || p.Notes[0].Path == p.Notes[1].Path {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestKernelCheckValues: the values a consumer gives a pinned block are
// judged by block.Check with the kernel's facts, one code per mistake.
func TestKernelCheckValues(t *testing.T) {
	b := pg(t)
	b.Ref = pinned("reg.io/acme/postgresql")
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(b)})
	got, _ := k.CheckValues(t.Context(), b.Ref, map[string]any{"region": "eu", "storageGi": "x"}, nil)
	if len(got) != 1 || got[0].Code != refusal.ParameterOutOfRange || got[0].Path != "values.storageGi" {
		t.Fatalf("%+v", got)
	}
	if got, notes := k.CheckValues(t.Context(), b.Ref, map[string]any{"region": "eu"}, nil); got != nil || notes != nil {
		t.Fatalf("%+v", got)
	}
}

// TestKernelListKeepsAViewedCallerInItsView: a caller with a view lists
// only a registry that holds a block of its view, so it never makes the
// host read an index elsewhere, and a page's blocks outside the view are
// counted hidden, never returned (sec-c SEC-C-071).
func TestKernelListKeepsAViewedCallerInItsView(t *testing.T) {
	reg := &listQueries{}
	reg.add(Block{Ref: pinned("reg.io/acme/seen")})
	reg.add(Block{Ref: pinned("reg.io/acme/hidden")})
	k := NewKernel(Options{Registry: reg})
	view := map[string]bool{"reg.io/acme/seen": true}
	for _, outside := range []string{"169.254.169.254/x", "reg.io/acmeX", "reg.io/acme/seen/deeper", "reg.io/other"} {
		if _, err := k.List(t.Context(), ListQuery{Registry: outside, Visible: view}); codeOf(err) != refusal.NotFound || len(reg.got) != 0 {
			t.Fatalf("%s: %v, registry read %d times", outside, err, len(reg.got))
		}
	}
	for _, inside := range []string{"", "reg.io", "reg.io/acme", "reg.io/acme/seen", "oci://reg.io/acme/"} {
		page, err := k.List(t.Context(), ListQuery{Registry: inside, Visible: view})
		if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Ref.Repo != "reg.io/acme/seen" || page.Hidden != 1 {
			t.Fatalf("%q: %+v %v", inside, page, err)
		}
	}
	if page, err := k.List(t.Context(), ListQuery{Registry: "elsewhere.io/x"}); err != nil || len(page.Blocks) != 2 || page.Hidden != 0 {
		t.Fatalf("a caller with no view lists any registry: %+v %v", page, err)
	}
}

// TestKernelListShowsTheCatalogKinds: a caller with a view reads the
// catalog kinds under the registry it lists, as the fleet shows it the
// offerings; a service, another kind or a catalog kind of another registry
// stays hidden, counted.
func TestKernelListShowsTheCatalogKinds(t *testing.T) {
	reg := &listQueries{}
	reg.add(Block{Kind: KindService, Ref: pinned("reg.io/acme/seen")})
	reg.add(Block{Kind: KindOffering, Name: "pg", Ref: pinned("reg.io/acme/offerings/pg")})
	reg.add(Block{Kind: KindGoldenPath, Name: "api", Ref: pinned("reg.io/acme/paths/api")})
	reg.add(Block{Kind: KindService, Name: "other", Ref: pinned("reg.io/acme/other")})
	reg.add(Block{Kind: KindPolicy, Name: "p", Ref: pinned("reg.io/acme/policy")})
	reg.add(Block{Kind: KindOffering, Name: "far", Ref: pinned("reg.io/far/pg")})
	view := map[string]bool{"reg.io/acme/seen": true}
	page, err := NewKernel(Options{Registry: reg}).List(t.Context(), ListQuery{Registry: "reg.io/acme", Visible: view})
	var names []string
	for _, b := range page.Blocks {
		names = append(names, b.Ref.Repo)
	}
	if err != nil || !slices.Equal(names, []string{"reg.io/acme/seen", "reg.io/acme/offerings/pg", "reg.io/acme/paths/api"}) || page.Hidden != 3 {
		t.Fatalf("%v hidden %d: %v", names, page.Hidden, err)
	}
	q := ListQuery{Registry: "oci://reg.io/acme/", Visible: view}
	if !q.Shared("reg.io/acme/x") || q.Shared("reg.io/acmeX/x") || (ListQuery{}).Shared("reg.io/acme/x") {
		t.Fatal("Shared reads the registry as a path prefix")
	}
}

// TestKernelVisible: a caller sees what its listing shows: a block of its
// view, a kind's own document and a catalog-kind block under its registry;
// never another kind there, a block outside it or one that cannot be read.
func TestKernelVisible(t *testing.T) {
	reg := &fakeRegistry{}
	reg.add(Block{Kind: KindGoldenPath, Name: "api", Ref: pinned("reg.io/acme/paths/api")})
	reg.add(Block{Kind: KindService, Name: "other", Ref: pinned("reg.io/acme/other")})
	reg.add(Block{Kind: KindOffering, Name: "far", Ref: pinned("reg.io/far/pg")})
	k := NewKernel(Options{Registry: reg})
	q := ListQuery{Registry: "reg.io/acme", Visible: map[string]bool{"reg.io/acme/seen": true}}
	for ref, want := range map[Ref]bool{
		pinned("reg.io/acme/seen"): true, {Repo: "ladder"}: true, pinned("reg.io/acme/paths/api"): true,
		pinned("reg.io/acme/other"): false, pinned("reg.io/far/pg"): false, pinned("reg.io/acme/gone"): false,
	} {
		if got := k.Visible(t.Context(), q, ref); got != want {
			t.Errorf("%s: visible = %v, want %v", ref.Repo, got, want)
		}
	}
}

func TestPlanGrade(t *testing.T) {
	if g := (Plan{}).Grade(); g != "" {
		t.Errorf("an ungraded plan grades %q", g)
	}
	p := Plan{Diff: diff.Result{Classification: diff.Breaking, Changes: []diff.Change{{Path: "service.version"}}}}
	if g := p.Grade(); g != "BREAKING" {
		t.Errorf("grade %q", g)
	}
	// Every grade names why (cold test r13 M15): the changes of its class, at most three.
	p.Diff.Changes = []diff.Change{{Path: "a", Classification: diff.Breaking, Reason: "removed"}, {Path: "a", Classification: diff.Breaking, Reason: "removed"}, {Path: "b", Classification: diff.NonBreaking},
		{Path: "c", Classification: diff.Breaking, Type: diff.Removed}, {Path: "d", Classification: diff.Breaking}, {Path: "e", Classification: diff.Breaking}}
	if why := p.GradeWhy(); len(why) != 3 || why[0] != "a: removed" || why[1] != "c: "+diff.Removed.String()+gradeReason[diff.Breaking] {
		t.Errorf("%q", why)
	}
	// a change the classifier gave no reason still says why it grades so (unified audit R4-37)
	for _, cls := range []diff.Classification{diff.Breaking, diff.PotentialBreaking, diff.NonBreaking} {
		q := Plan{Diff: diff.Result{Classification: cls, Changes: []diff.Change{{Path: "core.properties.maxConnections", Classification: cls, Type: diff.Added}}}}
		if why := q.GradeWhy(); len(why) != 1 || !strings.Contains(why[0], ", which ") {
			t.Errorf("%s: %q gives no reason", cls, why)
		}
	}
}

// TestWithOCIRefs: a registry reference with no scheme, as pacto block
// list answers one, gains oci:// in every ref an edit names; a local path,
// a name, an oci:// ref and the change given are left as they are (cold
// test r11 C25).
func TestWithOCIRefs(t *testing.T) {
	set := map[string]any{
		"add_configuration_refs": []any{map[string]any{"name": "nightly", "ref": "ghcr.io/acme/backup:1.0.0@sha256:ab"}, map[string]any{"ref": "./local"}, "x"},
		"add_dependencies":       []any{map[string]any{"ref": "localhost/acme/pay:1"}, map[string]any{"ref": "oci://r.io/a/b:1"}, map[string]any{"name": "orders"}},
		"add_environments":       []any{map[string]any{"name": "pr", "offering": map[string]any{"ref": "localhost:5000/acme/vcluster@sha256:cd"}}, map[string]any{"name": "dev", "offering": map[string]any{}}},
		"add_policy_refs":        "not a list",
		"summary":                "s",
	}
	c := Change{Kind: KindService, Edit: &Edit{Set: set}}
	got := withOCIRefs(c).Edit.Set
	cfg := got["add_configuration_refs"].([]any)
	deps := got["add_dependencies"].([]any)
	env := got["add_environments"].([]any)[0].(map[string]any)["offering"].(map[string]any)
	if cfg[0].(map[string]any)["ref"] != "oci://ghcr.io/acme/backup:1.0.0@sha256:ab" || cfg[1].(map[string]any)["ref"] != "./local" || cfg[2] != "x" ||
		deps[0].(map[string]any)["ref"] != "oci://localhost/acme/pay:1" || deps[1].(map[string]any)["ref"] != "oci://r.io/a/b:1" || len(deps[2].(map[string]any)) != 1 ||
		env["ref"] != "oci://localhost:5000/acme/vcluster@sha256:cd" || got["add_policy_refs"] != "not a list" || got["summary"] != "s" {
		t.Fatalf("%v", got)
	}
	if set["add_configuration_refs"].([]any)[0].(map[string]any)["ref"] != "ghcr.io/acme/backup:1.0.0@sha256:ab" {
		t.Fatal("the change given was changed")
	}
	if withOCIRefs(Change{}).Edit != nil {
		t.Fatal("a change with no edit gained one")
	}
}

// refusingPlanner plans a draft with an intent digest that carries a
// refusal of its own, as a planner whose check refuses the draft does.
type refusingPlanner struct{ fakePlanner }

func (f *refusingPlanner) Plan(ctx context.Context, c Change) (Plan, error) {
	p, err := f.fakePlanner.Plan(ctx, c)
	p.Refusals = []refusal.Refusal{*refusal.New(refusal.ParameterOutOfRange, "configurations.web.values.gateway", "no such gateway")}
	return p, err
}

// TestRefusedPlanCarriesNoIntent (cold test r13 B2): a refused plan holds
// no intent digest, and a publish of a plan file that drops the refusals
// plans again and writes nothing.
func TestRefusedPlanCarriesNoIntent(t *testing.T) {
	pl := &refusingPlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}})
	c := Change{Kind: KindService, Name: "pay"}
	p, err := k.PlanChange(t.Context(), c)
	if codeOf(err) != refusal.ParameterOutOfRange || p.IntentDigest != "" || len(p.Refusals) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	file := Plan{Kind: KindService, Name: "pay", Change: c, IntentDigest: "sha256:intent"}
	if _, err := k.Publish(t.Context(), file, Approval{}); codeOf(err) != refusal.ParameterOutOfRange || len(pl.approvals) != 0 {
		t.Fatalf("published a refused plan: %v", err)
	}
}

// TestTouchedKeepsWhatThePublishedHeadDidNotClear (unified audit V21): a
// person note for a parameter the published head declares the same way is
// dropped; a parameter declared otherwise, or a head that does not read,
// keeps it.
func TestTouchedKeepsWhatThePublishedHeadDidNotClear(t *testing.T) {
	head := privilegedBlock(t, `{"type":"string","x-pacto-tier":"tunable","enum":["app","reader"]}`)
	p := Plan{Kind: KindOffering, Name: "pg", Change: Change{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme"}}
	spec := bindingSpec(nil)
	notesOf := func(b Block) []Note {
		_, person := checkBindings(t.Context(), NewKernel(Options{}), spec, b)
		if len(person) == 0 {
			t.Fatal("no person note to judge")
		}
		return person
	}
	same := notesOf(head)
	if got := NewKernel(Options{Registry: (&fakeRegistry{}).add(head)}).touched(t.Context(), spec, p, head, same); len(got) != 0 {
		t.Fatalf("cleared by the head: %+v", got)
	}
	other := privilegedBlock(t, `{"type":"string","x-pacto-tier":"tunable","enum":["app","admin"]}`)
	if got := NewKernel(Options{Registry: (&fakeRegistry{}).add(head)}).touched(t.Context(), spec, p, other, notesOf(other)); len(got) == 0 {
		t.Fatal("a parameter declared otherwise lost its note")
	}
	if got := NewKernel(Options{Registry: (&fakeRegistry{err: errors.New("down")}).add(head)}).touched(t.Context(), spec, p, head, same); len(got) != len(same) {
		t.Fatalf("a head that does not read: %+v", got)
	}
	if got := NewKernel(Options{Registry: &fakeRegistry{headErr: errors.New("down")}}).touched(t.Context(), spec, p, head, same); len(got) != len(same) {
		t.Fatalf("a head unread: %+v", got)
	}
}

// TestUnpinnedNext (unified audit V20): a kind/name reference reads its
// newest by kind/name or lists its name; a registry path lists its name
// under that registry.
func TestUnpinnedNext(t *testing.T) {
	cli, mcp := UnpinnedNext(ParseRef("offering/postgresql"))
	if !strings.HasPrefix(cli, "pacto block get offering/postgresql --registry "+refusal.RegistryPlaceholder+", which reads the newest, or pacto block list --q postgresql") ||
		!strings.HasPrefix(mcp, `pacto_block_get {"ref":"offering/postgresql","registry":"`+refusal.RegistryPlaceholder+`"}, which reads the newest, or pacto_block_list {"q":"postgresql","registry":"`+refusal.RegistryPlaceholder+`"}`) {
		t.Fatalf("%s | %s", cli, mcp)
	}
	cli, mcp = UnpinnedNext(ParseRef("oci://reg.io/acme/postgresql"))
	if cli != "pacto block list --q postgresql --registry reg.io/acme (every row pinned to its digest)" || mcp != `pacto_block_list {"q":"postgresql","registry":"reg.io/acme"}` {
		t.Fatalf("%s | %s", cli, mcp)
	}
}

// gatedPlanner answers every plan as one only a person publishes.
type gatedPlanner struct{ fakePlanner }

func (f *gatedPlanner) Plan(ctx context.Context, c Change) (Plan, error) {
	p, err := f.fakePlanner.Plan(ctx, c)
	p.Declarations, p.NeedsPerson = nil, []refusal.Code{refusal.SettingNeedsPerson} // no document: the kind's own validation is not under test
	return p, err
}

// TestKernelHoldsEveryPersonGatedAgentPublish: for every registered kind,
// an agent's publish of a plan only a person publishes never reaches the
// kind's planner (no tag is written) and answers HeldForPerson carrying the
// reviewed plan, while a person's publish of the same plan goes through
// (unified audit R9-14: the CLI --draft path pushed semver tags MCP held).
func TestKernelHoldsEveryPersonGatedAgentPublish(t *testing.T) {
	n := 0
	for _, spec := range Kinds() {
		pl := &gatedPlanner{fakePlanner{files: maps.Clone(observed)}}
		pl.files["producer.yaml"] = []byte("kind: Producer\nname: provider-aws\nversion: 1.14.0\nspec:\n  type: provider\n  package: " + installPackage + "\n  install:\n    - member: hub\n")
		k := NewKernel(Options{Planners: map[Kind]Planner{spec.Kind: pl}})
		p, err := k.PlanChange(t.Context(), Change{Kind: spec.Kind, Name: "x"})
		if err != nil || len(p.NeedsPerson) == 0 {
			continue // a kind that plans nothing here has no publish to hold
		}
		_, err = k.Publish(t.Context(), p, Approval{Agent: true, OnBehalfOf: "ana"})
		var held *HeldForPerson
		if !errors.As(err, &held) || len(pl.approvals) != 0 || held.Plan.IntentDigest != p.IntentDigest {
			t.Fatalf("%s: agent publish of a person-gated plan: err %v, planner publishes %d", spec.Kind, err, len(pl.approvals))
		}
		if _, err := k.Publish(t.Context(), p, Approval{}); err != nil || len(pl.approvals) != 1 {
			t.Fatalf("%s: a person's publish was held: %v", spec.Kind, err)
		}
		n++
	}
	if n != len(Kinds()) {
		t.Fatalf("held %d of %d kinds: a kind's publish skipped the check", n, len(Kinds()))
	}
}

// TestHeldForPersonReadsAsAPersonCode: the hold reads as its plan's first
// needs-person code, and as SettingNeedsPerson when that code is info or
// unknown to the catalog, so a surface reading codes never reads an info.
func TestHeldForPersonReadsAsAPersonCode(t *testing.T) {
	for code, want := range map[refusal.Code]refusal.Code{
		refusal.DestructiveNeedsPerson: refusal.DestructiveNeedsPerson,
		refusal.AllowedListUnchecked:   refusal.SettingNeedsPerson,
		"NOT_A_CODE":                   refusal.SettingNeedsPerson,
	} {
		h := &HeldForPerson{Plan: Plan{NeedsPerson: []refusal.Code{code}}}
		if r, ok := refusal.As(h); !ok || r.Code != want || !strings.Contains(h.Error(), string(code)) {
			t.Fatalf("%s: %v %v", code, r, h.Error())
		}
	}
}

// TestForMCPNamesTheCall: a note with an MCP form names it in Next, in
// place of its command or appended when Next does not name the command; a
// note with none is left as it is.
func TestForMCPNamesTheCall(t *testing.T) {
	got := ForMCP([]Note{{Next: "plan again.", Command: "pacto block plan", MCP: "pacto_block_plan"}, {Next: "nothing", Command: "pacto x"}})
	if got[0].Next != "plan again: pacto_block_plan" || got[0].Command != "" || got[1].Next != "nothing" || got[1].Command != "pacto x" {
		t.Fatalf("%+v", got)
	}
}
