package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// invoicesYAML is invoices at version, with summary when set.
func invoicesYAML(version, summary string) string {
	raw := "pactoVersion: \"2.6\"\nservice:\n  name: invoices\n  version: " + version + "\n  owner: {team: billing}\n"
	if summary != "" {
		raw += "  summary: " + summary + "\n"
	}
	return raw
}

// summaryEditor is a contract editor that sets service.summary to the
// edit's summary in the folder it edits and answers what it read: the
// version it found and the snapshot it was passed.
func summaryEditor(t *testing.T, seen *fleet.FleetSnapshot) ContractEditor {
	t.Helper()
	return func(_ context.Context, dir string, set map[string]any, snap *fleet.FleetSnapshot) (any, error) {
		if snap != seen {
			t.Errorf("the editor read snapshot %p, want %p", snap, seen)
		}
		p := filepath.Join(dir, DefaultContractPath)
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		c, err := contract.Parse(strings.NewReader(string(raw)))
		if err != nil {
			return nil, err
		}
		summary, _ := set["summary"].(string)
		return "edited " + c.Service.Version, os.WriteFile(p, []byte(invoicesYAML(c.Service.Version, summary)), 0o600)
	}
}

// revisionEnv is a registry holding invoices 0.2.0, 0.3.0 and a pre-release
// of 0.3.1, with a caller that edits through summaryEditor.
type revisionEnv struct {
	*catEnv
	old  string // the digest of invoices 0.2.0
	snap *fleet.FleetSnapshot
}

func newRevisionEnv(t *testing.T) *revisionEnv {
	t.Helper()
	e := &revisionEnv{catEnv: newCatEnv(t, false), snap: &fleet.FleetSnapshot{}}
	repo := e.registry + "/invoices"
	e.old = e.pushBundle(t, repo, "0.2.0", invoicesYAML("0.2.0", "older"), e.vendor)
	e.pushBundle(t, repo, "0.3.0", invoicesYAML("0.3.0", ""), e.vendor)
	e.pushBundle(t, repo, "0.3.1-pr.1", invoicesYAML("0.3.1-pr.1", "preview"), e.vendor)
	return e
}

func (e *revisionEnv) ctx(t *testing.T, edit func(*BlockCaller)) context.Context {
	c := BlockCaller{Declare: DeclareRequest{Registry: e.registry, Signing: declareSigning{Key: e.signKey}, Fleet: e.snap},
		EditContract: summaryEditor(t, e.snap)}
	if edit != nil {
		edit(&c)
	}
	return WithBlockCaller(t.Context(), c)
}

// summarize is the change that edits invoices' summary.
func summarize(summary string) block.Change {
	return block.Change{Kind: block.KindService, Name: "invoices", Edit: &block.Edit{Set: map[string]any{"summary": summary}}}
}

// TestRevisionEditPlansAndPublishes: an edit of a published service
// revision edits the newest version that is no pre-release with the
// caller's editor, raises the version by the bump its grade needs and
// answers the editor's result as its detail; its publish signs the edited
// bundle at that version, and a plan from before it is stale.
func TestRevisionEditPlansAndPublishes(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	c := summarize("Invoices for every order")
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "invoices" || p.Detail != "edited 0.3.0" || p.IntentDigest == "" || !strings.Contains(string(p.Declarations), "version: 0.3.1") ||
		!strings.Contains(string(p.Declarations), "Invoices for every order") || len(p.Diff.Changes) == 0 {
		t.Fatalf("%+v\n%s", p, p.Declarations)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != e.registry+"/invoices" || ref.Version != "0.3.1" || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil || b.Contract.Service.Summary != "Invoices for every order" {
		t.Fatalf("the published revision: %+v %v", b, err)
	}
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatalf("a plan from before a newer version: %v", err)
	}
}

// TestRevisionEditTwiceFromOneBase (B3): two edits planned from the same
// newest version never take one version. The first publishes 0.3.1; the
// second, planned before it, is PlanStale, and planned again it starts from
// 0.3.1 and takes 0.3.2.
func TestRevisionEditTwiceFromOneBase(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	plan := func(summary string) block.Plan {
		t.Helper()
		c := summarize(summary)
		p, err := pl.Plan(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		p.Change = c
		return p
	}
	first, second := plan("first"), plan("second")
	if ref, err := pl.Publish(ctx, first, block.Approval{}); err != nil || ref.Version != "0.3.1" {
		t.Fatalf("%+v %v", ref, err)
	}
	if _, err := pl.Publish(ctx, second, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatalf("a plan from before 0.3.1: %v", err)
	}
	if ref, err := pl.Publish(ctx, plan("second"), block.Approval{}); err != nil || ref.Version != "0.3.2" {
		t.Fatalf("planned again: %+v %v", ref, err)
	}
}

// TestRevisionEditShrinkNeedsPerson: an edit that shrinks the storage a
// stateful offering gives a configuration (10 by its default, then 5) is
// destructive in its plan, by the provision gate's own rule, and needs a
// person; a growth needs none.
func TestRevisionEditShrinkNeedsPerson(t *testing.T) {
	e := newCatEnv(t, false)
	schema := `{"type":"object","properties":{"class":{"type":"string"},"storageGi":{"type":"integer","default":10,"x-pacto-tier":"tunable"}}}`
	pg := e.pushFiles(t, e.registry+"/postgresql", "1.0.0", map[string][]byte{
		"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0, offering: postgresql}\n" +
			"state: {type: stateful, persistence: {scope: local, durability: persistent}, dataCriticality: high}\n" +
			"configurations:\n  - {name: provisioning, schema: configuration/schema.json}\n"),
		"configuration/schema.json": []byte(schema)}, e.vendor)
	e.pushFiles(t, e.registry+"/invoices", "0.3.0", map[string][]byte{
		"pacto.yaml": []byte(invoicesYAML("0.3.0", "") + "configurations:\n  - name: database\n    ref: oci://" + e.registry + "/postgresql:1.0.0@" + pg +
			"\n    values: {class: small}\nenvironments:\n  - {name: staging, file: staging.yaml}\n"),
		"staging.yaml": []byte("database: {class: small}\n")}, e.vendor)
	sized := func(gi string) ContractEditor {
		return func(_ context.Context, dir string, _ map[string]any, _ *fleet.FleetSnapshot) (any, error) {
			return "sized", os.WriteFile(filepath.Join(dir, "staging.yaml"), []byte("database: {class: small, storageGi: "+gi+"}\n"), 0o600)
		}
	}
	plan := func(gi string) block.Plan {
		t.Helper()
		ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Registry: e.registry}, EditContract: sized(gi)})
		p, err := servicePlanner{e.svc}.Plan(ctx, summarize("x"))
		if err != nil {
			t.Fatal(err)
		}
		p.Notes = withoutBaseNote(p.Notes)
		return p
	}
	p := plan("5")
	if len(p.Notes) != 1 || p.Notes[0].Code != refusal.DestructiveNeedsPerson || p.Notes[0].Path != "environments.staging.database" ||
		!strings.Contains(p.Notes[0].Message, "storageGi") || len(p.NeedsPerson) != 1 || p.NeedsPerson[0] != refusal.DestructiveNeedsPerson {
		t.Fatalf("a shrink: %+v %+v", p.NeedsPerson, p.Notes)
	}
	if p := plan("20"); len(p.Notes) != 0 || len(p.NeedsPerson) != 0 {
		t.Fatalf("a growth: %+v %+v", p.NeedsPerson, p.Notes)
	}
}

// TestRevisionEditVersion: a revision start edits the version it pins, at
// a version above the newest; a version the edit sets must clear the bump
// its grade needs over the newest (VersionBumpRequired), and one the
// repository already holds is VersionConflict at publish.
func TestRevisionEditVersion(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	pinned := summarize("pinned")
	pinned.Start = &block.Start{Revision: &block.Ref{Digest: e.old}}
	p, err := pl.Plan(ctx, pinned)
	if err != nil || p.Detail != "edited 0.2.0" || !strings.Contains(string(p.Declarations), "version: 0.3.1") {
		t.Fatalf("%v %+v\n%s", err, p.Detail, p.Declarations)
	}
	pinned.Start.Revision.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err := pl.Plan(ctx, pinned); !isRefusal(err, refusal.NotFound) {
		t.Fatalf("a revision the repository does not hold: %v", err)
	}
	set := summarize("set")
	set.Edit.Set["version"] = "0.3.0"
	if _, err := pl.Plan(ctx, set); !isRefusal(err, refusal.VersionBumpRequired) {
		t.Fatalf("a version below the bump: %v", err)
	}
	set.Edit.Set["version"] = "0.5.0"
	if p, err = pl.Plan(ctx, set); err != nil || !strings.Contains(string(p.Declarations), "version: 0.3.0") {
		t.Fatalf("the editor sets the version it is given: %v\n%s", err, p.Declarations)
	}
	p.Change = set
	if ref, err := pl.Publish(ctx, p, block.Approval{}); err != nil || ref.Version != "0.5.0" {
		t.Fatalf("%+v %v", ref, err)
	}
	if _, err := pl.Plan(ctx, set); !isRefusal(err, refusal.VersionBumpRequired) {
		t.Fatalf("the version just published: %v", err)
	}
	next := summarize("next")
	if p, err = pl.Plan(ctx, next); err != nil {
		t.Fatal(err)
	}
	p.Change = next
	held := e.ctx(t, func(bc *BlockCaller) { bc.Declare.Store = headHolds{e.reg, e.registry + "/invoices:0.5.1"} })
	if _, err := pl.Publish(held, p, block.Approval{}); !isRefusal(err, refusal.VersionConflict) {
		t.Fatalf("a version written since the plan: %v", err)
	}
}

// headHolds is a registry whose Head finds ref, written since the tags were
// listed.
type headHolds struct {
	publish.Registry
	ref string
}

func (h headHolds) Head(ctx context.Context, ref string) (*publish.Remote, error) {
	if ref == h.ref {
		return &publish.Remote{Digest: "sha256:" + strings.Repeat("1", 64)}, nil
	}
	return h.Registry.Head(ctx, ref)
}

// headFailsAt is a registry whose Head of ref fails.
type headFailsAt struct {
	publish.Registry
	ref string
}

func (h headFailsAt) Head(ctx context.Context, ref string) (*publish.Remote, error) {
	if ref == h.ref {
		return nil, errors.New("boom")
	}
	return h.Registry.Head(ctx, ref)
}

// TestRevisionEditPublishRefusals: an edited revision is signed by the
// caller, its version read before it is written and its bundle written
// whole; each failure writes nothing.
func TestRevisionEditPublishRefusals(t *testing.T) {
	e := newRevisionEnv(t)
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	pl := servicePlanner{e.svc}
	c := summarize("refused")
	p, err := pl.Plan(e.ctx(t, nil), c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	repo := e.registry + "/invoices"
	for name, tc := range map[string]struct {
		edit func(*BlockCaller)
		a    block.Approval
		code refusal.Code
	}{
		"no signer":  {func(bc *BlockCaller) { bc.Declare.Signing = declareSigning{} }, block.Approval{Agent: true, OnBehalfOf: "dana"}, refusal.BlockSignatureUnverified},
		"head":       {func(bc *BlockCaller) { bc.Declare.Store = headFailsAt{e.reg, repo + ":0.3.1"} }, block.Approval{}, refusal.RegistryUnreadable},
		"write":      {func(bc *BlockCaller) { bc.Declare.Store = failingWrite{e.reg} }, block.Approval{}, refusal.RegistryUnreadable},
		"unreadable": {func(bc *BlockCaller) { bc.Declare.Store = failingHead{e.reg} }, block.Approval{}, refusal.RegistryUnreadable},
	} {
		if _, err := pl.Publish(e.ctx(t, tc.edit), p, tc.a); !isRefusal(err, tc.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
	noKey := e.ctx(t, func(bc *BlockCaller) { bc.Declare.Signing.Key = "/nonexistent/cosign.key" })
	if _, err := pl.Publish(noKey, p, block.Approval{}); err == nil {
		t.Fatal("a signing key that cannot be read signed")
	}
	if tags := e.tags(t, repo); len(tags) != 3 {
		t.Fatalf("a refused publish tagged %v", tags)
	}
}

// TestRevisionEditRefusals: an edit names its registry, a service with a
// published version and a surface that edits; the editor's own refusals
// pass through and any other failure is ContractInvalid; an edit beside
// another start or an acceptance is ArgumentInvalid.
func TestRevisionEditRefusals(t *testing.T) {
	e := newRevisionEnv(t)
	pl := servicePlanner{e.svc}
	gone := errors.New("the edit failed")
	refused := refusal.New(refusal.ExecuteNeedsStdio, "edit", "local")
	broken := func(_ context.Context, dir string, _ map[string]any, _ *fleet.FleetSnapshot) (any, error) {
		return nil, os.WriteFile(filepath.Join(dir, DefaultContractPath), []byte("service: ["), 0o600)
	}
	workload := "orders"
	for name, tc := range map[string]struct {
		edit func(*BlockCaller)
		c    block.Change
		code refusal.Code
	}{
		"no editor":   {func(bc *BlockCaller) { bc.EditContract = nil }, summarize("x"), refusal.ArgumentInvalid},
		"no registry": {func(bc *BlockCaller) { bc.Declare.Registry = "" }, summarize("x"), refusal.NoRegistry},
		"unpublished": {nil, block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Set: map[string]any{"summary": "x"}}}, refusal.NotPublished},
		"unreadable":  {func(bc *BlockCaller) { bc.Declare.Store = failingHead{e.reg} }, summarize("x"), refusal.RegistryUnreadable},
		"error": {func(bc *BlockCaller) {
			bc.EditContract = func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) { return nil, gone }
		}, summarize("x"), refusal.ContractInvalid},
		"refusal": {func(bc *BlockCaller) {
			bc.EditContract = func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) { return nil, refused }
		}, summarize("x"), refusal.ExecuteNeedsStdio},
		"unparsable": {func(bc *BlockCaller) { bc.EditContract = broken }, summarize("x"), refusal.ContractInvalid},
		"start": {nil, block.Change{Kind: block.KindService, Name: "invoices", Start: &block.Start{Workload: &workload},
			Edit: &block.Edit{Set: map[string]any{"summary": "x"}}}, refusal.ArgumentInvalid},
		"accept": {nil, block.Change{Kind: block.KindService, Name: "invoices",
			Edit: &block.Edit{Set: map[string]any{"summary": "x"}, Accept: []block.AcceptRange{{Field: "ledger"}}}}, refusal.ArgumentInvalid},
	} {
		if _, err := pl.Plan(e.ctx(t, tc.edit), tc.c); !isRefusal(err, tc.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// an edited contract that fails validation is planned again with the value fixed, never pacto_check (cold test r11 C28)
	_, err := pl.Plan(e.ctx(t, func(bc *BlockCaller) {
		bc.EditContract = func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) { return nil, gone }
	}), summarize("x"))
	if r, _ := refusal.As(err); r == nil || r.CLI != editAgainCLI || r.MCP != editAgainMCP {
		t.Fatalf("%+v", r)
	}
	// cold test 8 B2: an edit of a name no registry holds checks the registry
	// and the name in every next step, never starts a new service of it
	_, err = pl.Plan(e.ctx(t, nil), block.Change{Kind: block.KindService, Name: "orders", Edit: &block.Edit{Set: map[string]any{"summary": "x"}}})
	r, _ := refusal.As(err)
	if r == nil || !strings.Contains(r.Message, "check the registry and the name with the person") || strings.Contains(r.Message, "scratch") ||
		r.CLI != "pacto block list --registry "+e.registry+" --q orders" || r.MCP != `pacto_block_list {"registry":"`+e.registry+`","q":"orders"}` {
		t.Fatalf("%+v", r)
	}
	// An oci:// name is its own repository, whatever the registry.
	byRef := summarize("x")
	byRef.Name = "oci://" + e.registry + "/invoices"
	if p, err := pl.Plan(e.ctx(t, func(bc *BlockCaller) { bc.Declare.Registry = "" }), byRef); err != nil || p.Name != "invoices" {
		t.Fatalf("%+v %v", p, err)
	}
}

// TestRevisionEditFolder: the folder an edit runs in is written whole or
// the edit fails, with nothing left behind.
func TestRevisionEditFolder(t *testing.T) {
	ctx := WithBlockCaller(t.Context(), BlockCaller{EditContract: summaryEditor(t, nil)})
	if _, _, err := editInFolder(ctx, BlockCallerOf(ctx), "invoices", map[string][]byte{"a": []byte("x"), "a/b": []byte("y")}, nil); err == nil {
		t.Fatal("a file and a folder of one name were written")
	}
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if _, _, err := editInFolder(ctx, BlockCallerOf(ctx), "invoices", nil, nil); err == nil {
		t.Fatal("an edit ran with no folder of its own")
	}
}

// previewEditor is a contract editor that adds environment pr-482,
// temporary and with no offering, to the revision it edits.
func previewEditor(_ context.Context, dir string, _ map[string]any, _ *fleet.FleetSnapshot) (any, error) {
	p := filepath.Join(dir, DefaultContractPath)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	env := "environments:\n  - {name: pr-482, lifetime: temporary, expires: \"2099-01-01T00:00:00Z\"}\n"
	return "previewed", os.WriteFile(p, append(raw, env...), 0o600)
}

// TestRevisionEditUnplacedTemporaryEnvironmentNoted: a temporary
// environment the edit adds with no offering, which no rung of the platform
// map places, is planned with a NoStage note naming the environment
// offerings in the caller's view, never refused and never silent; a rung
// of that name places it, so no note.
func TestRevisionEditUnplacedTemporaryEnvironmentNoted(t *testing.T) {
	e := newRevisionEnv(t)
	vcluster := &contract.Contract{Service: contract.Service{Name: "vcluster", Version: "2.0.0", Offering: "vcluster"},
		Capabilities: []contract.Capability{{Type: contract.CapabilityExtension, Ref: "pacto.trianalab.io/cluster"}}}
	e.snap.Revisions = map[fleet.RevisionKey]*fleet.ContractRevision{"v": {Key: "v", Service: "vcluster", Contract: vcluster},
		"p": {Key: "p", Service: "postgresql", Contract: &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql"}}}}
	plan := func(m *block.PlatformMap) block.Plan {
		t.Helper()
		p, err := servicePlanner{e.svc}.Plan(e.ctx(t, func(c *BlockCaller) { c.EditContract, c.Map = previewEditor, m }), summarize("x"))
		if err != nil {
			t.Fatal(err)
		}
		p.Notes = withoutBaseNote(p.Notes)
		return p
	}
	p := plan(nil)
	if len(p.Notes) != 1 || p.Notes[0].Code != refusal.NoStage || p.Notes[0].Path != "environments.pr-482.offering" ||
		!strings.Contains(p.Notes[0].Message, "nothing will run it yet") || !strings.Contains(p.Notes[0].Message, "fleet: vcluster;") ||
		!strings.Contains(p.Notes[0].Next, "add_environments[].offering") || len(p.NeedsPerson) != 0 || p.IntentDigest == "" {
		t.Fatalf("%+v %+v", p.Notes, p.NeedsPerson)
	}
	if p := plan(&block.PlatformMap{Environments: []block.MapEnvironment{{Name: "pr-482"}}}); len(p.Notes) != 0 {
		t.Fatalf("a rung places it: %+v", p.Notes)
	}
	// A platform map that cannot be read leaves the rung unknown: noted.
	d := revisionDraft{from: &contract.Bundle{Contract: &contract.Contract{}}, to: &contract.Bundle{Contract: &contract.Contract{
		Environments: []contract.Environment{{Name: "pr-1", Lifetime: contract.EnvironmentTemporary}}}}}
	if n := e.svc.unplacedNotes(t.Context(), "reg.io/a@b", d); len(n) != 1 || !strings.Contains(n[0].Message, "is unknown") ||
		!strings.Contains(n[0].Message, "fleet: none") {
		t.Fatalf("unread map: %+v", n)
	}
}

// TestScratchPublishes: a new contract from scratch publishes from its
// plan, as every other start does: signed by the caller at the version its
// draft pins (1.0.0 when it pins none), while its files keep the reviewed
// intent digest. A repository that already holds that version is
// VersionConflict and writes nothing.
func TestScratchPublishes(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	c := block.Change{Kind: block.KindService, Name: "ledger", Owner: "team-ledger", Start: &block.Start{Scratch: &block.Scratch{}}}
	p, err := pl.Plan(ctx, c)
	if err != nil || !strings.Contains(string(p.Declarations), "version: 1.0.0") {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != e.registry+"/ledger" || ref.Version != "1.0.0" || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil || b.Contract.Service.Name != "ledger" || b.Contract.Service.Owner.Team != "team-ledger" {
		t.Fatalf("the published contract: %+v %v", b, err)
	}
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.VersionConflict) {
		t.Fatalf("a second publish: %v", err)
	}
	stale := p
	stale.IntentDigest = "sha256:other"
	if _, err := pl.Publish(ctx, stale, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatalf("a draft that changed since review: %v", err)
	}
	noReg := WithBlockCaller(t.Context(), BlockCaller{})
	if _, err := pl.Publish(noReg, p, block.Approval{}); !isRefusal(err, refusal.NoRegistry) {
		t.Fatalf("no registry: %v", err)
	}
}

// TestRevisionEditOnCheckout (cold test r12 B7): service/./dir plans the
// edit on the checkout's files, versioned over the newer of the folder's
// version and the newest published one, with a note that publishing
// writes the folder; its publish writes only the changed files into the
// folder and names the command that pushes it. A remote caller reads no
// folder, and a path that is no checkout says so.
// checkoutEditFailures: the editor's failure and an edited contract that
// does not parse are refused.
func checkoutEditFailures(t *testing.T, e *revisionEnv, pl servicePlanner, c block.Change) {
	t.Helper()
	gone := func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) {
		return nil, errors.New("the edit failed")
	}
	broken := func(_ context.Context, d string, _ map[string]any, _ *fleet.FleetSnapshot) (any, error) {
		return nil, os.WriteFile(filepath.Join(d, DefaultContractPath), []byte("service: ["), 0o600)
	}
	for _, ed := range []ContractEditor{gone, broken} {
		if _, err := pl.Plan(e.ctx(t, func(bc *BlockCaller) { bc.EditContract = ed }), c); !isRefusal(err, refusal.ContractInvalid) {
			t.Fatalf("a failed checkout edit: %v", err)
		}
	}
}

// invoicesCheckout is a service checkout of invoices 0.1.0 beside a file
// the edit keeps as it is.
func invoicesCheckout(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "invoices")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DefaultContractPath), []byte(invoicesYAML("0.1.0", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("kept as it is\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRevisionEditOnCheckout(t *testing.T) {
	e := newRevisionEnv(t)
	dir := invoicesCheckout(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	c := summarize("Invoices for every order")
	c.Name = dir
	checkoutEditFailures(t, e, pl, c)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	// 0.3.0 is the newest published, newer than the folder's 0.1.0
	if p.Detail != "edited 0.1.0" || !strings.Contains(string(p.Declarations), "version: 0.3.1") || len(p.Notes) == 0 ||
		p.Notes[len(p.Notes)-1].Code != refusal.PlannedOnCheckout || p.Notes[len(p.Notes)-1].Next != "pacto publish "+dir {
		t.Fatalf("%+v\n%s", p.Notes, p.Declarations)
	}
	p.Change = c
	checkoutPublishes(t, e, pl, p, dir)
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatalf("a plan of a folder changed since: %v", err)
	}
	checkoutPlanRefusals(t, ctx, pl, c, dir)
}

// checkoutPublishes: an agent's publish of a checkout edit writes a draft
// outside it (cold test r13 B2), and a person's writes the folder.
func checkoutPublishes(t *testing.T, e *revisionEnv, pl servicePlanner, p block.Plan, dir string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if ref, err := pl.Publish(e.ctx(t, nil), p, block.Approval{Agent: true, OnBehalfOf: "dana"}); err != nil || ref.Version != checkoutDraftVersion {
		t.Fatalf("an agent wrote the checkout: %+v %v", ref, err)
	}
	person := e.ctx(t, func(c *BlockCaller) { c.Declare.Signing.Key = "" }) // no key: the person at the terminal
	ref, err := pl.Publish(person, p, block.Approval{})
	if err != nil || ref.Repo != dir || ref.Version != "0.3.1" || ref.Digest != "" {
		t.Fatalf("%+v %v", ref, err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, DefaultContractPath))
	if !strings.Contains(string(raw), "Invoices for every order") || !strings.Contains(string(raw), "version: 0.3.1") {
		t.Fatalf("the checkout:\n%s", raw)
	}
}

// checkoutPlanRefusals: with no registry the folder's own version is the
// base, and a remote caller, a missing checkout and a bare name are refused.
func checkoutPlanRefusals(t *testing.T, ctx context.Context, pl servicePlanner, c block.Change, dir string) {
	t.Helper()
	fresh := summarize("x")
	fresh.Name = dir
	noReg := WithBlockCaller(t.Context(), BlockCaller{EditContract: summaryEditor(t, nil)})
	if p, err := pl.Plan(noReg, fresh); err != nil || !strings.Contains(string(p.Declarations), "version: 0.3.2") {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	if _, err := pl.Plan(refusal.Remote(ctx), c); !isRefusal(err, refusal.ExecuteNeedsStdio) {
		t.Fatalf("a remote caller: %v", err)
	}
	missing := summarize("x")
	missing.Name = "./no-such-checkout"
	if _, err := pl.Plan(ctx, missing); !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "is no service checkout") {
		t.Fatalf("a missing checkout: %v", err)
	}
	if d, ok := CheckoutDir("invoices"); ok || d != "" {
		t.Fatal("a name read as a checkout")
	}
}

// TestWriteCheckoutRefusesAnUnwritableFolder: a checkout the publish
// cannot write is refused.
func TestWriteCheckoutRefusesAnUnwritableFolder(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"sub/pacto.yaml": []byte("x")}
	d := revisionDraft{checkout: f, files: files, from: &contract.Bundle{FS: mapFS(nil)}}
	if _, err := writeCheckout(t.Context(), d, block.Plan{IntentDigest: filesDigest(files)}, block.Approval{}); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestCheckoutWriteNeedsAPerson (cold test r13 B2): only a person writes a
// checkout; an agent, or a key that names no person, writes the edited
// bundle and its plan as a draft outside the checkout, which stays as it
// was, and the draft answers no checkout and no registry ref.
func TestCheckoutWriteNeedsAPerson(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOME", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	dir := t.TempDir()
	files := map[string][]byte{"pacto.yaml": []byte("service:\n  name: pay\n")}
	d := revisionDraft{checkout: dir, files: files, from: &contract.Bundle{FS: mapFS(nil)}, to: &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "pay"}}}}
	p := block.Plan{Kind: block.KindService, Name: "pay", Change: block.Change{Kind: block.KindService, Name: dir}, IntentDigest: filesDigest(files)}
	key := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Signing: declareSigning{Key: "installation.key"}}})
	for name, run := range map[string]func() (block.Ref, error){
		"agent": func() (block.Ref, error) {
			return writeCheckout(t.Context(), d, p, block.Approval{Agent: true, OnBehalfOf: "dana"})
		},
		"key": func() (block.Ref, error) { return writeCheckout(key, d, p, block.Approval{}) },
	} {
		r, err := run()
		draft, ok := CheckoutDraftOf(r)
		if err != nil || !ok || !strings.HasPrefix(draft, CheckoutDraftsDir()) {
			t.Fatalf("%s: %+v %v", name, r, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "pacto.yaml")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote the checkout", name)
		}
		raw, err := os.ReadFile(filepath.Join(draft, "plan.json"))
		if err != nil || !strings.Contains(string(raw), p.IntentDigest) || !strings.Contains(CheckoutDraftNext(draft), filepath.Join(draft, "plan.json")) {
			t.Fatalf("%s: %s %v", name, raw, err)
		}
		if got, _ := os.ReadFile(filepath.Join(draft, "bundle", "pacto.yaml")); string(got) != string(files["pacto.yaml"]) {
			t.Fatalf("%s: draft bundle %q", name, got)
		}
	}
	if r, err := writeCheckout(t.Context(), d, p, block.Approval{}); err != nil || r.Repo != dir {
		t.Fatalf("a person's write: %+v %v", r, err)
	}
	if _, ok := CheckoutDraftOf(block.Ref{Repo: dir}); ok {
		t.Fatal("a checkout read as a draft")
	}
}

// TestRevisionEditResolvesOfferingNames (cold test r12 C25): a
// configuration reference that names an offering by its bare name is
// pinned to the newest version the registry publishes under it; a name it
// does not publish, or no registry, is refused with the offering listing
// and never read as a folder.
func TestRevisionEditResolvesOfferingNames(t *testing.T) {
	e := newRevisionEnv(t)
	set := map[string]any{"add_configuration_refs": []any{map[string]any{"name": "db", "ref": "invoices"}, map[string]any{"ref": "oci://x/y@sha256:1"},
		map[string]any{"ref": "reg.io/acme/backup:1.0.0@sha256:2"}, map[string]any{"ref": "../pg"}}, "summary": "x"}
	got, err := e.svc.offeringNames(t.Context(), e.registry, set)
	refs, _ := got["add_configuration_refs"].([]any)
	if err != nil || len(refs) != 4 || refs[2].(map[string]any)["ref"] != "oci://reg.io/acme/backup:1.0.0@sha256:2" || refs[3].(map[string]any)["ref"] != "../pg" || !strings.HasPrefix(refs[0].(map[string]any)["ref"].(string), "oci://"+e.registry+"/invoices@sha256:") ||
		refs[1].(map[string]any)["ref"] != "oci://x/y@sha256:1" || set["add_configuration_refs"].([]any)[0].(map[string]any)["ref"] != "invoices" {
		t.Fatalf("%v %v", got, err)
	}
	if same, _ := e.svc.offeringNames(t.Context(), e.registry, map[string]any{"summary": "x"}); same["summary"] != "x" {
		t.Fatal(same)
	}
}

// TestRevisionEditRefusesUnpublishedOfferingNames: a name the registry does
// not publish, or no registry, is refused with the offering listing.
func TestRevisionEditRefusesUnpublishedOfferingNames(t *testing.T) {
	e := newRevisionEnv(t)
	c := summarize("x")
	c.Edit.Set["add_configuration_refs"] = []any{map[string]any{"ref": "postgresql"}}
	_, err := servicePlanner{e.svc}.Plan(e.ctx(t, nil), c)
	if r, _ := refusal.As(err); r == nil || r.Path != "edit.add_configuration_refs[0].ref" || !strings.HasPrefix(r.MCP, `pacto_block_list {"kind":"offering","registry":`) || strings.Contains(r.Message, "pacto-revision") {
		t.Fatalf("%+v", r)
	}
	if _, err := e.svc.offeringNames(t.Context(), "", c.Edit.Set); !isRefusal(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestRevisionEditPinsEnvironmentOfferingNames: an environment's bare
// offering name is pinned the same way.
func TestRevisionEditPinsEnvironmentOfferingNames(t *testing.T) {
	e := newRevisionEnv(t)
	// an environment's bare offering name is pinned the same way, never
	// refused ExecuteNeedsStdio (unified audit R5-35)
	env := map[string]any{"add_environments": []any{map[string]any{"name": "pr-1", "offering": map[string]any{"ref": "invoices", "compatibility": "^1.0.0"}}}}
	got, err := e.svc.offeringNames(t.Context(), e.registry, env)
	if pinned, _ := got["add_environments"].([]any)[0].(map[string]any)["offering"].(map[string]any)["ref"].(string); err != nil ||
		!strings.HasPrefix(pinned, "oci://"+e.registry+"/invoices@sha256:") || env["add_environments"].([]any)[0].(map[string]any)["offering"].(map[string]any)["ref"] != "invoices" {
		t.Fatalf("%v %v", got, err)
	}
}

// TestEditBeforeItExists (cold test r13 C31): edit fields beside a new
// service's start are refused with the way forward (pacto init, then the
// checkout, or publish first); beside an accept, with the accept to drop.
func TestEditBeforeItExists(t *testing.T) {
	pl := servicePlanner{NewService(nil, nil)}
	set := &block.Edit{Set: map[string]any{"summary": "x"}}
	w := "pay"
	_, err := pl.Plan(t.Context(), block.Change{Kind: block.KindService, Name: "pay", Start: &block.Start{Workload: &w}, Edit: set})
	r, _ := refusal.As(err)
	if r == nil || r.CLI != "pacto init pay, then pacto block plan service/./pay --set ..." || !strings.Contains(r.MCP, `pacto_block_plan {"kind":"service","name":"pay","start":`) || !strings.Contains(r.Message, "publish the new service first") {
		t.Fatalf("%+v", r)
	}
	accept := &block.Edit{Set: map[string]any{"summary": "x"}, Accept: []block.AcceptRange{{}}}
	if _, err := pl.Plan(t.Context(), block.Change{Kind: block.KindService, Name: "pay", Edit: accept}); err == nil || !strings.Contains(err.Error(), "drop accept") {
		t.Fatal(err)
	}
}

// TestBlankEditIsOneChange (root review 18, item 3): a blank new service
// with fields set on it is planned and published as one change: its plan
// holds what the edit sets, publishing signs that same contract, and a
// surface that edits no contract refuses it rather than dropping the edit.
func TestBlankEditIsOneChange(t *testing.T) {
	e := newRevisionEnv(t)
	editor := func(_ context.Context, dir string, set map[string]any, _ *fleet.FleetSnapshot) (any, error) {
		p := filepath.Join(dir, DefaultContractPath)
		raw, err := os.ReadFile(p)
		if err == nil {
			summary, _ := set["summary"].(string)
			raw, err = producer.SetYAML(raw, []string{"service", "summary"}, summary)
		}
		if err != nil {
			return nil, err
		}
		return nil, os.WriteFile(p, raw, 0o600)
	}
	ctx := e.ctx(t, func(c *BlockCaller) { c.EditContract = editor })
	pl := servicePlanner{e.svc}
	c := block.Change{Kind: block.KindService, Name: "ledger", Owner: "team-ledger", Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: map[string]any{"summary": "one change"}}}
	p, err := pl.Plan(ctx, c)
	if err != nil || !strings.Contains(string(p.Declarations), "summary: one change") || !strings.Contains(string(p.Declarations), "team-ledger") {
		t.Fatalf("%s %v", p.Declarations, err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest); err != nil || b.Contract.Service.Summary != "one change" {
		t.Fatalf("the published contract: %+v %v", b, err)
	}
	if _, err := pl.Plan(e.ctx(t, func(c *BlockCaller) { c.EditContract = nil }), c); err == nil || !strings.Contains(err.Error(), "edits no contract") {
		t.Fatalf("no editor: %v", err)
	}
	failing := func(context.Context, string, map[string]any, *fleet.FleetSnapshot) (any, error) {
		return nil, errors.New("no edit")
	}
	if _, err := pl.Plan(e.ctx(t, func(c *BlockCaller) { c.EditContract = failing }), c); err == nil {
		t.Fatal("a failing editor planned")
	}
	bad := c
	bad.Edit = &block.Edit{Set: map[string]any{"attach": "x"}}
	if _, err := pl.Plan(ctx, bad); err == nil {
		t.Fatal("a bad attach planned")
	}
	unnamed := c
	unnamed.Edit = &block.Edit{Set: map[string]any{"add_configuration_refs": []any{map[string]any{"name": "db", "ref": "no-such-offering"}}}}
	if _, err := pl.Plan(ctx, unnamed); err == nil {
		t.Fatal("an offering the registry does not publish planned")
	}
	bare := c
	bare.Name = "Bad Name"
	if _, err := pl.Plan(ctx, bare); err == nil {
		t.Fatal("a bad name planned")
	}
}

// TestAgentDraftTakesNoVersion (cold test r14): an agent's publish of an
// edit, or one --draft asks for, is written as the next draft-<n> tag and
// never as the version: the person's own publish of the same plan then
// takes the version, and a second draft takes the next number.
func TestAgentDraftTakesNoVersion(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	pl := servicePlanner{e.svc}
	c := summarize("Invoices for every order")
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	for _, want := range []string{"draft-1", "draft-2"} {
		ref, err := pl.Publish(ctx, p, block.Approval{Agent: true, OnBehalfOf: "ana"})
		if err != nil || ref.Version != want || ref.Digest == "" {
			t.Fatalf("%s: %+v %v", want, ref, err)
		}
	}
	if ref, err := pl.Publish(ctx, p, block.Approval{}); err != nil || ref.Version != "0.3.1" {
		t.Fatalf("the person's publish after the drafts: %+v %v", ref, err)
	}
}

// TestPushDraftBundleRefusals: an unreadable registry is refused, and two
// numbers taken meanwhile end in VersionConflict.
func TestPushDraftBundleRefusals(t *testing.T) {
	if _, err := pushDraftBundle(t.Context(), draftTagsRegistry{tagsErr: errors.New("down")}, "reg/x", nil, signing.Signer{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatalf("%v", err)
	}
	if _, err := pushDraftBundle(t.Context(), draftTagsRegistry{taken: true}, "reg/x", nil, signing.Signer{}); !isRefusal(err, refusal.VersionConflict) {
		t.Fatalf("%v", err)
	}
}

// draftTagsRegistry answers Tags with tagsErr, and every Head as taken
// when taken is set.
type draftTagsRegistry struct {
	publish.Registry
	tagsErr error
	taken   bool
}

func (r draftTagsRegistry) Tags(context.Context, string) ([]string, error) { return nil, r.tagsErr }

func (r draftTagsRegistry) Head(context.Context, string) (*publish.Remote, error) {
	if r.taken {
		return &publish.Remote{}, nil
	}
	return nil, nil
}

// registryDetail is an edit detail that names the registry it is at.
type registryDetail string

func (registryDetail) AtRegistry(registry string) any { return registryDetail(registry) }

// TestAtRegistry: a detail that names a step for the registry is placed
// at it; any other detail stays as the edit answered it.
func TestAtRegistry(t *testing.T) {
	if got := atRegistry(registryDetail(""), "reg.io/acme"); got != registryDetail("reg.io/acme") {
		t.Fatalf("placed: %v", got)
	}
	if got := atRegistry("plain", "reg.io/acme"); got != "plain" {
		t.Fatalf("kept: %v", got)
	}
}

// TestServiceEditMixedWithLifecycle: a service change that sets pacto_edit's
// paths beside paths only the contract's next version sets is refused
// ArgumentInvalid at the first of those, naming the edit paths it was set
// apart from, before either engine drafts it.
func TestServiceEditMixedWithLifecycle(t *testing.T) {
	e := newRevisionEnv(t)
	ctx := e.ctx(t, nil)
	k := e.svc.BlockKernel()
	for _, tc := range []struct {
		set  map[string]any
		path string
		msg  string
	}{
		{map[string]any{"domain": "billing", "service.owner.dri": "ana@acme.example"}, "edit.service.owner.dri",
			"The field service.owner.dri is set by the contract's next version alone, apart from domain: set it in a change of its own."},
		{map[string]any{"domain": "billing", "summary": "x", "owner": "billing", "service.summary": "y", "service.owner.dri": "ana@acme.example"}, "edit.service.owner.dri",
			"The field service.owner.dri is set by the contract's next version alone, apart from domain, owner and summary: set it in a change of its own."},
	} {
		_, err := k.PlanChange(ctx, block.Change{Kind: block.KindService, Name: "invoices", Edit: &block.Edit{Set: tc.set}})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != tc.path || r.Message != tc.msg {
			t.Errorf("%v: %v", tc.set, err)
		}
	}
	// a lifecycle path on a pinned revision: planLifecycle drafts from the newest version alone
	c := block.Change{Kind: block.KindService, Name: "invoices", Start: &block.Start{Revision: &block.Ref{Digest: e.old}}, Edit: &block.Edit{Set: map[string]any{"service.summary": "y"}}}
	_, err := k.PlanChange(ctx, c)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "edit.service.summary" || !strings.Contains(r.Message, "drop the revision start") {
		t.Errorf("a revision start: %v", err)
	}
}

// withoutBaseNote is notes without the notes (baseNotes) that an unsigned
// test registry's base is accepted by no rule, and that a test with no
// target snapshot or organization index cannot confirm it the newest.
func withoutBaseNote(notes []block.Note) []block.Note {
	return slices.DeleteFunc(notes, func(n block.Note) bool {
		return n.Code == refusal.OfferingNotAccepted && n.Path == "name" || n.Code == refusal.VersionConflict && n.Path == "version"
	})
}
