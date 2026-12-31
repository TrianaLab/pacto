package block

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// usesPort answers uses, or err, and records what it was asked.
type usesPort struct {
	uses  []Use
	err   error
	kinds []Kind
	refs  []Ref
}

func (u *usesPort) read(_ context.Context, kind Kind, r Ref) ([]Use, error) {
	u.kinds, u.refs = append(u.kinds, kind), append(u.refs, r)
	return u.uses, u.err
}

func deletePg(a Action) Change {
	return Change{Kind: KindOffering, Name: "pg", Registry: "reg.io/acme", Action: a}
}

func TestDeleteInUseRefusedWithCode(t *testing.T) {
	pl, port := &fakePlanner{}, &usesPort{uses: []Use{{Service: "orders", Environment: "production"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: port.read})
	p, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
	r, _ := refusal.As(err)
	if codeOf(err) != refusal.OfferingInUse || r.Path != "reg.io/acme/pg" || !strings.Contains(r.Message, "in use by orders in production") || len(pl.changes) != 0 ||
		!slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) || port.kinds[0] != KindOffering {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestRetireOfferingInUseKeepsUsers: retiring an offering stops new
// requests and keeps the existing ones running, so what uses it never
// refuses the retire; deleting it still does.
func TestRetireOfferingInUseKeepsUsers(t *testing.T) {
	pl, port := &fakePlanner{}, &usesPort{uses: []Use{{Service: "orders", Environment: "production"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: port.read})
	if _, err := k.PlanChange(t.Context(), deletePg(ActionRetire)); err != nil || len(pl.changes) != 1 || len(port.kinds) != 0 {
		t.Fatalf("%v %+v", err, port)
	}
}

func TestRetireVersionInUse(t *testing.T) {
	port := &usesPort{uses: []Use{{Service: "orders"}, {Service: "checkout", Environment: "production"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}, Uses: port.read})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "pay", Registry: "reg.io/acme", Version: "1.0.0", Action: ActionRetire})
	// the refusal counts the consumers the plan's impact lists, one each
	if codeOf(err) != refusal.VersionInUse || !strings.Contains(err.Error(), "Pacto counts 2 consumers that still accept only 1.0.0: orders and checkout in production") ||
		len(p.Impact) != 2 || p.Impact[1] != (Affected{Service: "checkout in production", Why: "accepts only 1.0.0"}) ||
		port.refs[0] != (Ref{Repo: "reg.io/acme/pay", Version: "1.0.0"}) || port.kinds[0] != KindService {
		t.Fatalf("%v %+v", err, port)
	}
}

// TestInUseUnreadIsRefused: uses that cannot be read, or no reader at
// all, refuse with the kind's code: unknown is never "not in use".
func TestInUseUnreadIsRefused(t *testing.T) {
	for want, uses := range map[string]func(context.Context, Kind, Ref) ([]Use, error){
		"fleet down":                     (&usesPort{err: errors.New("fleet down")}).read,
		"no reader of what uses a block": nil,
		"in use by orders":               (&usesPort{err: &PartialUses{Uses: []Use{{Service: "orders"}}, Reason: "reports disagree"}}).read,
		"reports disagree":               (&usesPort{err: &PartialUses{Reason: "reports disagree"}}).read,
	} {
		pl := &fakePlanner{}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: uses})
		_, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
		if codeOf(err) != refusal.OfferingInUse || !strings.Contains(err.Error(), "could not be read") || !strings.Contains(err.Error(), want) || len(pl.changes) != 0 {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// TestInUseNilKeepsRefusal: a kind whose row cannot tell what uses a block
// refuses every delete with its own code.
func TestInUseNilKeepsRefusal(t *testing.T) {
	k := NewKernel(Options{Uses: (&usesPort{}).read})
	r, _ := k.inUse(t.Context(), KindSpec{Kind: KindLadder, InUseCode: refusal.LadderInUse}, Change{Kind: KindLadder, Name: "web", Registry: "reg.io/acme", Action: ActionDelete})
	if r.Code != refusal.LadderInUse || !strings.Contains(r.Message, "cannot check what uses a ladder block yet") {
		t.Fatal(r)
	}
	// A catalog in use names the blocks that came from it.
	cat := specOf(KindCatalog)
	k = NewKernel(Options{Uses: (&usesPort{uses: []Use{{Place: "offering pg"}}}).read})
	if r, _ := k.inUse(t.Context(), cat, Change{Kind: KindCatalog, Name: "starter", Registry: "reg.io/acme", Action: ActionDelete}); r == nil ||
		r.Code != refusal.CatalogInUse || !strings.Contains(r.Message, "offering pg come from") {
		t.Fatal(r)
	}
	// A row with no in-use code answers ArgumentInvalid, never an empty code.
	if r, _ := k.inUse(t.Context(), KindSpec{Kind: KindSettings}, Change{}); r.Code != refusal.ArgumentInvalid {
		t.Fatal(r)
	}
}

// TestInUseNamesOnlyVisiblePlaces: at most ten places are named, then how
// many more, and the places the caller cannot see are only counted.
func TestInUseNamesOnlyVisiblePlaces(t *testing.T) {
	var uses []Use
	for i := range 12 {
		uses = append(uses, Use{Service: "s" + strconv.Itoa(i)})
	}
	for want, u := range map[string][]Use{
		"s0, s1, s2, s3, s4, s5, s6, s7, s8, s9, 2 more and 2 places you cannot see": append(slices.Clone(uses), Use{Hidden: true, Service: "secret"}, Use{Hidden: true}),
		"1 place you cannot see": {{Hidden: true, Service: "secret"}},
		"orders":                 {{Service: "orders"}},
		"a in prod and ladder x": {{Service: "a", Environment: "prod"}, {Place: "ladder x"}},
	} {
		if got := places(u); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	port := &usesPort{uses: []Use{{Hidden: true, Service: "secret"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{}}, Uses: port.read})
	if _, err := k.PlanChange(t.Context(), deletePg(ActionDelete)); codeOf(err) != refusal.OfferingInUse || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
}

// TestDeleteFreeBlockReachesPlanner: a block nothing uses goes to the
// planner, still needing a person, with what the plan read about its uses
// in the plan; an offering's delete names no producer.
func TestDeleteFreeBlockReachesPlanner(t *testing.T) {
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: (&usesPort{uses: []Use{}}).read})
	p, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
	if err != nil || len(pl.changes) != 1 || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.DestructiveNeedsPerson}) || p.IntentDigest != folded("sha256:intent", "", p.FactsDigest) {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.Publish(t.Context(), p, Approval{}); err != nil || len(pl.approvals) != 1 {
		t.Fatal(err)
	}
}

// servicePlanAt is a kernel over a registry whose reg.io/acme/pay head is
// sha256:1, and the plan of an edit of pay.
func servicePlanAt(t *testing.T) (*Kernel, *fakeRegistry, *fakePlanner, Plan) {
	t.Helper()
	pl, reg := &fakePlanner{}, (&fakeRegistry{}).add(Block{Ref: Ref{Repo: "reg.io/acme/pay", Digest: "sha256:1"}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: reg})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "pay", Registry: "reg.io/acme"})
	if err != nil || p.BaseDigest != "sha256:1" || p.IntentDigest == "sha256:intent" {
		t.Fatalf("%+v %v", p, err)
	}
	return k, reg, pl, p
}

// TestPublishRefusesStaleBase: a plan whose block head moved since it was
// planned is PlanStale, carried whole or named by its intent digest alone.
func TestPublishRefusesStaleBase(t *testing.T) {
	k, reg, pl, p := servicePlanAt(t)
	byDigest := Plan{Kind: p.Kind, Change: p.Change, IntentDigest: p.IntentDigest}
	if _, err := k.Publish(t.Context(), byDigest, Approval{}); err != nil || len(pl.approvals) != 1 {
		t.Fatal(err)
	}
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/pay", Digest: "sha256:2"}})
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.PlanStale || !strings.Contains(err.Error(), "moved from sha256:1 to sha256:2") {
		t.Fatal(err)
	}
	if _, err := k.Publish(t.Context(), byDigest, Approval{}); codeOf(err) != refusal.PlanStale || len(pl.approvals) != 1 {
		t.Fatal(err)
	}
	reg.headErr = errors.New("registry down")
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatal(err)
	}
	if p, err := k.PlanChange(t.Context(), p.Change); codeOf(err) != refusal.RegistryUnreadable || len(p.Refusals) != 1 {
		t.Fatal(err)
	}
}

// TestPublishRefusesStaleFacts: what uses a block is read again at
// publish, so a delete planned while nothing used it is refused with the
// in-use code once something does, and nothing is written. The uses the
// plan read are folded into its digest.
func TestPublishRefusesStaleFacts(t *testing.T) {
	pl, port := &fakePlanner{}, &usesPort{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: port.read})
	p, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
	if err != nil || p.FactsDigest == "" || p.IntentDigest == "sha256:intent" {
		t.Fatalf("%+v %v", p, err)
	}
	port.uses = []Use{{Service: "checkout", Environment: "prod"}}
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.OfferingInUse || len(pl.approvals) != 0 {
		t.Fatal(err)
	}
}

func TestDeleteRechecksInUseAtPublish(t *testing.T) {
	pl, port := &fakePlanner{}, &usesPort{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: port.read})
	p, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
	if err != nil {
		t.Fatal(err)
	}
	port.uses = []Use{{Service: "orders"}}
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.OfferingInUse || len(pl.approvals) != 0 {
		t.Fatal(err)
	}
}

// TestIntentDigestCoversBase: the kernel's intent digest is the planner's
// bound to the head; the planner's alone for a new block, and a digest
// that names another plan is PlanStale.
func TestIntentDigestCoversBase(t *testing.T) {
	if folded("sha256:i", "", "") != "sha256:i" || folded("", "sha256:1", "") != "" || folded("sha256:i", "sha256:1", "") == folded("sha256:i", "sha256:2", "") ||
		folded("sha256:i", "", "sha256:f") == folded("sha256:i", "", "sha256:g") {
		t.Fatal("folded binds the head")
	}
	k, _, pl, p := servicePlanAt(t)
	if p.IntentDigest != folded("sha256:intent", "sha256:1", "") || p.plannerIntent != "sha256:intent" {
		t.Fatalf("%+v", p)
	}
	if ReviewedIntent(Plan{IntentDigest: p.plannerIntent, BaseDigest: p.BaseDigest, FactsDigest: p.FactsDigest}) != p.IntentDigest {
		t.Fatal("the reviewed intent is not the plan's")
	}
	other := Plan{Kind: p.Kind, Change: p.Change, IntentDigest: "sha256:intent"}
	if _, err := k.Publish(t.Context(), other, Approval{}); codeOf(err) != refusal.PlanStale || !strings.Contains(err.Error(), "the plan you passed") {
		t.Fatal(err)
	}
	pl.err = errors.New("boom")
	if _, err := k.Publish(t.Context(), other, Approval{}); err == nil || err.Error() != "boom" {
		t.Fatal(err)
	}
	// A plan that read no head and no facts goes to its planner's own check.
	fresh := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}})
	if _, err := fresh.Publish(t.Context(), Plan{Kind: KindService, IntentDigest: "sha256:intent"}, Approval{}); err != nil {
		t.Fatal(err)
	}
}

// flakyUses answers uses on its first reads and err from read fail on.
type flakyUses struct {
	reads, fail int
	err         error
}

func (u *flakyUses) read(context.Context, Kind, Ref) ([]Use, error) {
	u.reads++
	if u.reads >= u.fail {
		return nil, u.err
	}
	return []Use{}, nil
}

// TestPublishRefusesStaleFactsDigest: the facts an edit's values were
// checked against are bound into the plan; once they move, publishing the
// plan, carried whole or named by its digest, is PlanStale and writes
// nothing.
func TestPublishRefusesStaleFactsDigest(t *testing.T) {
	facts := Facts{Consumable: []string{"pg"}, Read: true}
	reg := (&fakeRegistry{}).add(Block{Kind: KindOffering, Name: "pg", Ref: Ref{Repo: "reg.io/acme/pg", Digest: "sha256:pg"},
		Params: schemax.Doc{"type": "object", "additionalProperties": false}})
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}, Registry: reg, Facts: func(context.Context) Facts { return facts }})
	c := Change{Kind: KindService, Edit: &Edit{Block: &Ref{Repo: "reg.io/acme/pg", Digest: "sha256:pg"}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil || p.FactsDigest == "" || p.IntentDigest != folded("sha256:intent", "", p.FactsDigest) {
		t.Fatalf("%+v %v", p, err)
	}
	byDigest := Plan{Kind: p.Kind, Change: c, IntentDigest: p.IntentDigest}
	facts.Consumable = nil
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.PlanStale || !strings.Contains(err.Error(), "facts the plan was decided from") {
		t.Fatal(err)
	}
	if _, err := k.Publish(t.Context(), byDigest, Approval{}); codeOf(err) != refusal.PlanStale || len(pl.approvals) != 0 {
		t.Fatal(err)
	}
	facts.Consumable = []string{"pg"}
	if _, err := k.Publish(t.Context(), byDigest, Approval{}); err != nil || len(pl.approvals) != 1 {
		t.Fatal(err)
	}
}

// TestFactsUnreadIsRefused: a uses answer read once and not again, when
// the plan or the publish binds its facts, is the in-use refusal.
func TestFactsUnreadIsRefused(t *testing.T) {
	for _, fail := range []int{2, 4} {
		port := &flakyUses{fail: fail, err: errors.New("fleet down")}
		pl := &fakePlanner{}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Uses: port.read})
		p, err := k.PlanChange(t.Context(), deletePg(ActionDelete))
		if fail == 2 {
			if codeOf(err) != refusal.OfferingInUse || !strings.Contains(err.Error(), "could not be read") {
				t.Fatal(err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.OfferingInUse || len(pl.approvals) != 0 {
			t.Fatal(err)
		}
	}
}

// TestGoldenPathDeleteInUseRetireAllowed (KB-S8-3): deleting a golden path
// a service's service.origin names is GoldenPathInUse, at plan and again at
// publish, and unknown uses refuse too; retiring it is always allowed and
// never reads what uses it, since the services keep running.
func TestGoldenPathDeleteInUseRetireAllowed(t *testing.T) {
	uses := &usesPort{uses: []Use{{Service: "orders"}}}
	pl := &fakePlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindGoldenPath: pl}, Uses: uses.read})
	del := Change{Kind: KindGoldenPath, Name: "http-postgres", Registry: "reg.io/acme", Action: ActionDelete}
	_, err := k.PlanChange(t.Context(), del)
	if codeOf(err) != refusal.GoldenPathInUse || !strings.Contains(err.Error(), "in use by orders") || len(pl.changes) != 0 ||
		uses.kinds[0] != KindGoldenPath || uses.refs[0].Repo != "reg.io/acme/http-postgres" {
		t.Fatal(err, uses.kinds, uses.refs)
	}
	uses.uses, uses.err = nil, errors.New("fleet partial")
	if _, err := k.PlanChange(t.Context(), del); codeOf(err) != refusal.GoldenPathInUse || !strings.Contains(err.Error(), "could not be read") {
		t.Fatal(err)
	}
	uses.err, uses.kinds = nil, nil
	p, err := k.PlanChange(t.Context(), del)
	if err != nil {
		t.Fatal(err)
	}
	uses.uses = []Use{{Service: "billing"}}
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.GoldenPathInUse || !strings.Contains(err.Error(), "billing") {
		t.Fatal(err)
	}
	uses.kinds = nil
	retire := del
	retire.Action, retire.Version = ActionRetire, "1.0.0"
	if _, err := k.PlanChange(t.Context(), retire); err != nil || len(uses.kinds) != 0 {
		t.Fatal(err, uses.kinds)
	}
}

// TestGateInUseNamesItsPlaces: deleting a gate a ladder step references is
// BlockInUse naming each step; an unreferenced gate goes to its planner,
// and with no platform map read the delete is refused as unknown.
func TestGateInUseNamesItsPlaces(t *testing.T) {
	m := &PlatformMap{Ladders: []MapLadder{
		{Name: "default", Path: []string{"dev", "staging", "production"}, Gates: map[string][]string{"staging>production": {"impact", "window"}, "dev>staging": {"impact"}}},
		{Name: "edge", Path: []string{"dev", "production"}, Gates: map[string][]string{"dev>production": {"window"}}}}}
	del := func(name string, facts *PlatformMap) (*fakePlanner, error) {
		pl := &fakePlanner{}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindPolicy: pl}, Facts: func(context.Context) Facts { return Facts{Map: facts} }})
		_, err := k.PlanChange(t.Context(), Change{Kind: KindPolicy, Name: name, Action: ActionDelete})
		return pl, err
	}
	_, err := del("impact", m)
	r, _ := refusal.As(err)
	if codeOf(err) != refusal.BlockInUse || r == nil ||
		!strings.Contains(r.Message, "in use by ladders.default.gates.dev>staging and ladders.default.gates.staging>production") {
		t.Fatalf("%v", err)
	}
	if pl, err := del("freeze", m); err != nil || len(pl.changes) != 1 {
		t.Fatalf("an unreferenced gate: %v %d", err, len(pl.changes))
	}
	if _, err := del("window", nil); codeOf(err) != refusal.BlockInUse || !strings.Contains(err.Error(), "the platform map was not read") {
		t.Fatalf("no map: %v", err)
	}
}

// TestRetireReadInPartListsWhatItSees: a fleet read in part still refuses a
// retire, and the refusal and the plan's impact name the consumers it does
// see beside the part it could not read.
func TestRetireReadInPartListsWhatItSees(t *testing.T) {
	port := &usesPort{uses: []Use{{Service: "orders"}}, err: errors.New("the fleet was read in part (a cluster is not a member)")}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}, Uses: port.read})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "pay", Registry: "reg.io/acme", Version: "1.0.0", Action: ActionRetire})
	if codeOf(err) != refusal.VersionInUse || !strings.Contains(err.Error(), "Pacto counts 1 consumer that still accepts only 1.0.0: orders") || !strings.Contains(err.Error(), "could not be read (the fleet was read in part") ||
		len(p.Impact) != 1 || p.Impact[0].Service != "orders" {
		t.Fatalf("%v %+v", err, p.Impact)
	}
}

// TestUnplannedRemovalStillReadsUses: a removal no planner plans is still
// refused while anything uses the block, with the uses as the impact (a
// catalog's blocks named as coming from it); a grant is never in use, so
// its removal, like any other unplanned change, answers that no planner
// plans it.
func TestUnplannedRemovalStillReadsUses(t *testing.T) {
	k := NewKernel(Options{Uses: (&usesPort{uses: []Use{{Service: "pg"}}}).read})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindCatalog, Name: "starter", Registry: "reg.io/acme", Action: ActionDelete})
	if codeOf(err) != refusal.CatalogInUse || !strings.Contains(err.Error(), "pg come from reg.io/acme/starter and are in use") ||
		len(p.Impact) != 1 || p.Impact[0].Why != "comes from reg.io/acme/starter" {
		t.Fatalf("%+v %v", p, err)
	}
	for _, c := range []Change{{Kind: KindAgentAccess, Name: "bot", Action: ActionDelete}, {Kind: KindCatalog, Name: "starter"}} {
		if _, err := k.PlanChange(t.Context(), c); codeOf(err) != refusal.ArgumentInvalid || !strings.Contains(err.Error(), "No planner is registered") {
			t.Errorf("%s %s: %v", c.Kind, c.Action, err)
		}
	}
}

// TestLadderAndPlacementDeleteInUse: deleting a ladder a service follows is
// LadderInUse, and a placement whose environment the map still lists is
// EnvironmentInUse, at plan and again at publish; with nothing using either
// the delete reaches the planner (the conformance rows ladder in use and
// placement in use).
func TestLadderAndPlacementDeleteInUse(t *testing.T) {
	for kind, code := range map[Kind]refusal.Code{KindLadder: refusal.LadderInUse, KindPlacement: refusal.EnvironmentInUse} {
		uses := &usesPort{uses: []Use{{Service: "orders"}}}
		pl := &fakePlanner{}
		k := NewKernel(Options{Planners: map[Kind]Planner{kind: pl}, Uses: uses.read})
		del := Change{Kind: kind, Name: "web", Registry: "reg.io/acme", Action: ActionDelete}
		if _, err := k.PlanChange(t.Context(), del); codeOf(err) != code || !strings.Contains(err.Error(), "in use by orders") || uses.kinds[0] != kind {
			t.Fatal(kind, err, uses.kinds)
		}
		uses.uses = nil
		p, err := k.PlanChange(t.Context(), del)
		if err != nil || len(pl.changes) != 1 {
			t.Fatal(kind, err)
		}
		uses.uses = []Use{{Service: "billing"}}
		if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != code || !strings.Contains(err.Error(), "billing") {
			t.Fatal(kind, err)
		}
	}
}

// TestBlockInUseNamesUsersWithEnvironmentAndCluster: a plan of a service
// that drops the configuration serving otlp while a collector uses it is
// BlockInUse naming the user with its environment and cluster; a use of
// another name, a kept name and a head that does not read change nothing,
// and uses that cannot be read refuse the drop.
func TestBlockInUseNamesUsersWithEnvironmentAndCluster(t *testing.T) {
	checkout := Use{Service: "checkout", Environment: "dev", Cluster: "B", Serves: "otlp", Via: "telemetry.backend", Place: "payments/checkout (dev, cluster B)"}
	plan := func(decl string, reg Resolver, uses []Use, err error) error {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg,
			Uses: func(context.Context, Kind, Ref) ([]Use, error) { return uses, err }})
		_, perr := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "obs-platform", Registry: "reg.io/acme"})
		return perr
	}
	dropped := "pactoVersion: \"2.6\"\nservice: {name: obs-platform, version: 1.1.0, domain: platform}\n"
	err := plan(dropped, otlpRegistry(), []Use{checkout, {Service: "billing", Serves: "logs", Via: "a.b"}}, nil)
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.BlockInUse || !strings.Contains(r.Message, "obs-platform no longer serves otlp, and 1 configuration still uses obs-platform (payments/checkout (dev, cluster B))") {
		t.Fatalf("%v", err)
	}
	if err := plan(dropped, otlpRegistry(), nil, errors.New("down")); !refusedWith(err, refusal.BlockInUse) || !strings.Contains(err.Error(), "could not be read: down") {
		t.Fatalf("unread uses: %v", err)
	}
	// pacto validate and pacto push judge the same drop by the same rule
	// (RouteRefusals): composable-blocks pushed obs-platform without lgtm
	// while checkout used it.
	pushed := NewKernel(Options{Registry: otlpRegistry(), Uses: func(context.Context, Kind, Ref) ([]Use, error) { return []Use{checkout}, nil }})
	if rs := pushed.RouteRefusals(t.Context(), "obs-platform", "reg.io/acme", []byte(dropped)); len(rs) != 1 || rs[0].Code != refusal.BlockInUse || !strings.Contains(rs[0].Message, "payments/checkout") {
		t.Fatalf("push and plan disagree: %+v", rs)
	}
	if rs := pushed.RouteRefusals(t.Context(), "obs-platform", "reg.io/acme", []byte(obsService("obs-platform", "payments/checkout", "stack"))); len(rs) != 0 {
		t.Fatalf("kept on push: %+v", rs)
	}
	if err := plan(obsService("obs-platform", "payments/checkout", "stack"), otlpRegistry(), []Use{checkout}, nil); err != nil {
		t.Fatalf("kept: %v", err)
	}
	if err := plan(dropped, otlpRegistry(), []Use{{Service: "billing", Serves: "logs", Via: "a.b"}}, nil); err != nil {
		t.Fatalf("no user of otlp: %v", err)
	}
	broken := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-platform", Digest: "sha256:bad"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte("{not")}})
	if err := plan(dropped, broken, []Use{checkout}, nil); err != nil {
		t.Fatalf("an unread head: %v", err)
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: dropped}}, Uses: func(context.Context, Kind, Ref) ([]Use, error) { return []Use{checkout}, nil }})
	if c := k.headContract(t.Context(), Plan{Name: "obs-platform"}); c != nil {
		t.Fatalf("no registry: %+v", c)
	}
}

func TestUsesStillWording(t *testing.T) {
	use := Use{Service: "orders", Via: "route.gateway"}
	for n, want := range map[int]string{0: "", 1: "1 configuration still uses edge-gw", 3: "3 configurations still use edge-gw"} {
		if got := usesStill(slices.Repeat([]Use{use}, n), "edge-gw"); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}

// TestBase: the block a plan was planned on is its repository at the plan's
// base digest; a plan that read no head has none, and an unreadable base is
// the registry's refusal.
func TestBase(t *testing.T) {
	k, reg, _, p := servicePlanAt(t)
	if b, err := k.Base(t.Context(), p); err != nil || b.Ref.Digest != "sha256:1" {
		t.Fatalf("%+v %v", b, err)
	}
	if _, err := k.Base(t.Context(), Plan{Kind: KindService, Name: "new"}); codeOf(err) != refusal.NotPublished {
		t.Fatal(err)
	}
	reg.err = errors.New("down")
	if _, err := k.Base(t.Context(), p); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatal(err)
	}
}
