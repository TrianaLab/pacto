package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// unreachableRegistry names a registry no test reaches.
const unreachableRegistry = "127.0.0.1:1/acme"

// TestBundleWriteEdges: a publish plan answers the engine's own error, and
// a push the engine refuses publishes nothing.
func TestBundleWriteEdges(t *testing.T) {
	svc := offlineService(&mockBundleStore{})
	missing := t.TempDir() + "/nope"
	if res, err := svc.PublishBlock(t.Context(), PublishOptions{Path: missing, Plan: true}); err == nil || res != nil {
		t.Fatalf("a publish plan of no folder: %+v %v", res, err)
	}
	opts := PushOptions{Ref: "ghcr.io/acme/svc:1.0.0", Path: writeTestBundle(t)}
	if res, err := svc.PushBlock(t.Context(), opts); err == nil || res != nil {
		t.Fatalf("a push the engine refuses: %+v %v", res, err)
	}
}

// TestCanonicalEditHelpers: the edit helpers refuse what they cannot set,
// and null removes a key.
func TestCanonicalEditHelpers(t *testing.T) {
	files := map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: x, version: 1.0.0}\n")}
	if err := setCanonical(block.KindInterface, files, "owner", "team-a"); err != nil || !strings.Contains(string(files[DefaultContractPath]), "team-a") {
		t.Fatalf("owner: %v %s", err, files[DefaultContractPath])
	}
	if err := setCore(map[string][]byte{DefaultContractPath: []byte("::")}, []string{"required"}, nil); err == nil {
		t.Fatal("a contract that does not parse")
	}
	bad := canonicalSkeleton(block.Change{Kind: block.KindInterface, Name: "cache"})
	bad[scratchCore] = []byte("{")
	if err := setCore(bad, []string{"required"}, []any{"x"}); err == nil {
		t.Fatal("a core that does not decode")
	}
	m := map[string]any{"a": map[string]any{"b": 1}}
	if setNested(m, []string{"a", "b"}, nil); len(m["a"].(map[string]any)) != 0 {
		t.Fatalf("null removes: %v", m)
	}
	if err := setXRDPath(map[string][]byte{"x.yaml": []byte(":\n:")}, "x.yaml", []string{"a"}, 1); err == nil {
		t.Fatal("an XRD that does not read")
	}
	if err := setXRDPath(map[string][]byte{"x.yaml": []byte("spec: {}\n")}, "x.yaml", []string{"a"}, 1); err == nil {
		t.Fatal("an XRD with no version")
	}
	if err := xrdStatus(map[string][]byte{DefaultContractPath: []byte("::")}); err == nil {
		t.Fatal("a contract that does not parse")
	}
	sk := canonicalSkeleton(block.Change{Kind: block.KindInterface, Name: "cache"})
	sk[DefaultContractPath] = []byte(strings.Replace(string(sk[DefaultContractPath]), "  xrd: crossplane/xrd.yaml\n", "  xrd: crossplane/xrd.yaml\n  outputs: {status: [{path: host}]}\n", 1))
	sk[scratchXRD] = []byte("spec: {}\n")
	if err := xrdStatus(sk); err == nil || !strings.Contains(err.Error(), "serves no version") {
		t.Fatalf("an XRD with no version to declare the output in: %v", err)
	}
	if _, err := publishCanonicalEdit(t.Context(), NewService(nil, nil), block.Plan{Change: block.Change{Kind: block.KindInterface, Name: "cache",
		Edit: &block.Edit{Set: map[string]any{"summary": "x"}}}}, block.Approval{}); codeOf(err) != refusal.NoRegistry {
		t.Fatalf("an edit with no registry: %v", err)
	}
}

// TestCanonicalScratchRefusals: a new interface or adapter is refused a
// name or owner no contract carries, an edit path it cannot set and a
// contract the outputs make unreadable; with no registry it publishes
// nothing.
func TestCanonicalScratchRefusals(t *testing.T) {
	scratch := &block.Start{Scratch: &block.Scratch{}}
	for _, c := range []block.Change{
		{Kind: block.KindInterface, Name: "Bad Name", Start: scratch},
		{Kind: block.KindInterface, Name: "cache", Owner: "Team A", Start: scratch},
		{Kind: block.KindInterface, Name: "cache", Start: scratch, Edit: &block.Edit{Set: map[string]any{"interface.kind.deeper": 1}}},
		{Kind: block.KindInterface, Name: "cache", Start: scratch, Edit: &block.Edit{Set: map[string]any{"interface.outputs": "not a mapping"}}},
	} {
		if _, err := planCanonicalScratch(c); codeOf(err) == "" {
			t.Errorf("%+v: %v", c, err)
		}
	}
	pl := canonicalPlanner{importPlanner{NewService(nil, nil), block.KindInterface}}
	if _, err := pl.Publish(t.Context(), block.Plan{Change: block.Change{Kind: block.KindInterface, Name: "Bad Name", Start: scratch}}, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("an invalid name: %v", err)
	}
	c := block.Change{Kind: block.KindInterface, Name: "cache", Start: scratch}
	d, _ := planCanonicalScratch(c)
	if _, err := pl.Publish(t.Context(), block.Plan{Change: c, IntentDigest: d.IntentDigest}, block.Approval{}); codeOf(err) != refusal.NoRegistry {
		t.Fatalf("no registry: %v", err)
	}
	if _, err := publishNew(t.Context(), NewService(nil, nil), block.Plan{Change: block.Change{Registry: "reg.io/acme"}},
		block.Plan{Name: "x", Files: map[string][]byte{DefaultContractPath: []byte("::")}}, block.Approval{}, "x"); codeOf(err) != refusal.ContractInvalid {
		t.Fatalf("a draft that does not parse: %v", err)
	}
	if _, err := publishScratch(t.Context(), NewService(nil, nil), block.Plan{Change: block.Change{Kind: block.KindService, Name: "Bad Name",
		Start: scratch}}, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a scratch service no contract can name: %v", err)
	}
}

// TestPlacementPolicyNoneSaysNothing: a hub with a delivery policy and no
// placement policy at the tag placement says nothing.
func TestPlacementPolicyNoneSaysNothing(t *testing.T) {
	reg := provenanceTestRegistry(t)
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pubs, _ := json.Marshal(delivery.PublisherConfig{Policy: reg.host + "/policy:v1", PolicySigners: policySigners(t, pub)})
	cm := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"namespace": delivery.PolicyNamespace, "name": delivery.PolicyConfigMap},
		"data":     map[string]any{delivery.PublishersKey: string(pubs)}}}
	d := &Delivery{Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), cm), PolicyNamespace: delivery.PolicyNamespace}
	if n := handWrittenPolicy(t.Context(), d, ""); len(n) != 0 {
		t.Fatalf("%+v", n)
	}
}

// TestDocumentRepoOfEveryKind: the catalog and Stage kinds publish to
// their own installation repositories.
func TestDocumentRepoOfEveryKind(t *testing.T) {
	if documentRepo(block.Change{Kind: block.KindCatalog, Registry: "reg.io/acme", Name: "starter"}) != catalogStore("reg.io/acme", "starter").repo ||
		documentRepo(block.Change{Kind: block.KindStage, Registry: "reg.io/acme", Name: "s"}) != stageStore("reg.io/acme", "s").repo {
		t.Fatal("the catalog or Stage repository")
	}
}

// TestOfferingPublishEdges: a wrap that no longer drafts publishes
// nothing, and a change with no start and no set is NoStart.
func TestOfferingPublishEdges(t *testing.T) {
	pl := offeringPlanner{NewService(nil, nil)}
	if _, err := pl.Publish(t.Context(), block.Plan{Change: block.Change{Kind: block.KindOffering, Name: "x",
		Start: &block.Start{Wrap: &block.WrapSource{Kind: "unknown"}}}}, block.Approval{}); err == nil {
		t.Fatal("a wrap that drafts nothing")
	}
	if _, err := pl.Publish(t.Context(), block.Plan{Change: block.Change{Kind: block.KindOffering, Name: "x"}}, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("no start: %v", err)
	}
}

// TestStageEdges: a Stage whose registry is not read refuses the plan, one
// with no name publishes nothing, a plan that moved is PlanStale, and the
// uses of a Stage block not read are an error, never none.
func TestStageEdges(t *testing.T) {
	k := NewService(nil, nil).BlockKernel()
	if _, err := k.PlanChange(t.Context(), block.Change{Kind: block.KindStage, Name: "s", Registry: unreachableRegistry,
		Edit: &block.Edit{Values: stageValues("high")}}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("an unread registry: %v", err)
	}
	pl := stagePlanner{documentPlanner{block.KindStage}, NewService(nil, nil)}
	if _, err := pl.Publish(t.Context(), block.Plan{Change: block.Change{Kind: block.KindStage}}, block.Approval{}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("no name: %v", err)
	}
	stale := block.Plan{Change: block.Change{Kind: block.KindStage, Name: "s", Edit: &block.Edit{Values: stageValues("high")}}, IntentDigest: "sha256:old"}
	if _, err := pl.Publish(WithBlockCaller(t.Context(), BlockCaller{}), stale, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a moved plan: %v", err)
	}
	if _, err := pl.s.stageUses(t.Context(), block.Ref{Repo: unreachableRegistry + "/s"}); err == nil {
		t.Fatal("an unread declaration")
	}
	e := newSettingsEnv(t)
	if _, _, err := stageRun(t, e, e.person, block.Change{Edit: &block.Edit{Values: stageValues("high")}}); err != nil {
		t.Fatal(err)
	}
	failing := withOps(BlockCaller{})
	failing.Objects.(*dynamicfake.FakeDynamicClient).PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("no list")
	})
	if _, err := e.svc.stageUses(WithBlockCaller(t.Context(), failing), block.Ref{Repo: e.registry + "/payments-production"}); err == nil {
		t.Fatal("operations that cannot be listed")
	}
	none := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{stageGVR: "StageList"})
	c := block.Change{Name: "s", Edit: &block.Edit{Values: stageValues("high")}}
	if n := handWrittenStage(t.Context(), none, c); n != nil {
		t.Fatalf("no Stage written by hand: %+v", n)
	}
	none.PrependReactor("get", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("no get") })
	if n := handWrittenStage(t.Context(), none, c); len(n) != 1 || n[0].Code != refusal.StageUnread {
		t.Fatalf("a Stage not read: %+v", n)
	}
}

// TestLadderAndCatalogUses: a ladder's followers need the platform map and
// a fleet read whole; a catalog is used while a block imported from it is.
func TestLadderAndCatalogUses(t *testing.T) {
	s := NewService(nil, nil)
	r := block.Ref{Repo: "reg.io/acme/pacto-ladder/web"}
	if _, err := s.blockUses(t.Context(), block.KindLadder, r); err == nil {
		t.Fatal("no map read")
	}
	m := &block.PlatformMap{Ladders: []block.MapLadder{{Name: "web"}}}
	partial := &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{{Code: "x", Message: "a source failed"}}}
	if _, err := s.blockUses(WithBlockCaller(t.Context(), BlockCaller{Map: m, Declare: DeclareRequest{Fleet: partial}}), block.KindLadder, r); err == nil {
		t.Fatal("a fleet read in part")
	}
	whole := &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete, Services: map[fleet.ServiceKey]*fleet.ServiceRecord{}}
	if uses, err := s.blockUses(WithBlockCaller(t.Context(), BlockCaller{Map: m, Declare: DeclareRequest{Fleet: whole}}), block.KindLadder, r); err != nil || len(uses) != 0 {
		t.Fatalf("%+v %v", uses, err)
	}
	if _, err := s.placementUses(WithBlockCaller(t.Context(), BlockCaller{Map: m}), block.Ref{Repo: unreachableRegistry + "/p"}); err == nil {
		t.Fatal("a placement not read")
	}
	pg, rk := fleet.ServiceKey("reg.io/acme/pg"), fleet.RevisionKey("reg.io/acme/pg@1")
	snap := &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete,
		Services:            map[fleet.ServiceKey]*fleet.ServiceRecord{pg: {Key: pg, Name: "pg", Revisions: []fleet.RevisionKey{rk}}},
		Revisions:           map[fleet.RevisionKey]*fleet.ContractRevision{rk: {Key: rk, ServiceKey: pg, Contract: &contract.Contract{Service: contract.Service{Name: "pg", Version: "1.0.0"}}, Provenance: &fleet.BundleProvenance{Import: &fleet.BlockImport{Catalog: "starter"}}}},
		UncontractedCallers: []fleet.UncontractedCaller{{Caller: "legacy", ToService: pg}}}
	uses, err := fleet.BlockUses(snap, block.KindCatalog, block.Ref{Repo: "reg.io/acme/pacto-catalogs/starter"})
	if err != nil || len(uses) != 1 || uses[0].Service != "pg" {
		t.Fatalf("%+v %v", uses, err)
	}
}

// TestImportedCatalogsEdges: an unread catalogs repository refuses the
// listing, a page reads at most its limit, and a catalog whose newest
// declaration does not read leaves the page partial.
func TestImportedCatalogsEdges(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), e.person)
	if _, err := e.svc.importedCatalogs(ctx, block.ListQuery{Registry: unreachableRegistry}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unread: %v", err)
	}
	for _, name := range []string{"a", "b"} {
		if _, err := e.svc.publishDeclaration(ctx, catalogStore(e.registry, name), map[string]any{"name": name, "ref": "reg.io/c/" + name + ":1.0.0",
			"identity": "a@x", "issuer": "https://issuer"}, DocumentPlan{}, block.Approval{}); err != nil {
			t.Fatal(err)
		}
	}
	if page, err := e.svc.importedCatalogs(ctx, block.ListQuery{Registry: e.registry, Limit: 1}); err != nil || len(page.Blocks) != 1 || page.Partial == "" {
		t.Fatalf("one page: %+v %v", page, err)
	}
	r, _ := e.svc.writeRepo(nil, catalogStore(e.registry, "a").repo)
	desc, err := r.Resolve(t.Context(), "a-1")
	if err == nil {
		err = r.Tag(t.Context(), desc, "c-1") // a declaration signed for another tag
	}
	if err != nil {
		t.Fatal(err)
	}
	if page, err := e.svc.importedCatalogs(ctx, block.ListQuery{Registry: e.registry}); err != nil || !strings.Contains(page.Partial, "reading the catalog c") {
		t.Fatalf("a catalog that does not read: %+v %v", page, err)
	}
}

// TestImportDeclarationEdges: an import names its tag, needs a trust list
// or a run's own trust, reads a registry that answers, and refuses a
// declaration signed for another tag or one whose values its kind refuses.
func TestImportDeclarationEdges(t *testing.T) {
	e := newImportEnv(t)
	from := e.host + "/platform-a"
	if _, _, err := e.svc.writeDeclaration(t.Context(), signing.Keyed(e.vendor, ""), gateStore(from, "bogus"), "",
		delivery.SettingsDeclaration{Values: "type: nope\n"}); err != nil {
		t.Fatal(err)
	}
	ctx := e.ctx(t)
	repo := from + "/pacto-gates"
	if _, _, _, r := e.svc.importDeclaration(ctx, block.Ref{Repo: repo}, block.KindPolicy); r == nil || r.Code != refusal.ArgumentInvalid {
		t.Fatalf("no tag: %+v", r)
	}
	if _, _, _, r := e.svc.importDeclaration(t.Context(), block.Ref{Repo: repo, Version: "bogus-1"}, block.KindPolicy); r == nil {
		t.Fatal("no trust read")
	}
	if _, _, _, r := e.svc.importDeclaration(WithBlockCaller(t.Context(), BlockCaller{RunTrust: RunTrust{Key: "/nonexistent.pub"}}),
		block.Ref{Repo: repo, Version: "bogus-1"}, block.KindPolicy); r == nil || r.Code != refusal.ArgumentInvalid {
		t.Fatalf("a run key that does not read: %+v", r)
	}
	importDeclarationReadEdges(t, e, ctx, repo)
}

// importDeclarationReadEdges: a registry that does not answer, a
// declaration signed for another tag and values its kind refuses.
func importDeclarationReadEdges(t *testing.T, e *importEnv, ctx context.Context, repo string) {
	t.Helper()
	if _, _, r := e.svc.fetchDeclaration(t.Context(), "UPPER CASE", "x", "x"); r == nil || r.Code != refusal.RegistryUnreadable {
		t.Fatalf("a repository name no registry takes: %+v", r)
	}
	if _, _, r := e.svc.fetchDeclaration(t.Context(), unreachableRegistry+"/pacto-gates", "x-1", "x"); r == nil || r.Code != refusal.RegistryUnreadable {
		t.Fatalf("an unread registry: %+v", r)
	}
	rr, _ := e.svc.writeRepo(nil, repo)
	desc, err := rr.Resolve(t.Context(), "bogus-1")
	if err == nil {
		err = rr.Tag(t.Context(), desc, "bogus-2")
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, r := e.svc.importDeclaration(ctx, block.Ref{Repo: repo, Version: "bogus-2"}, block.KindPolicy); r == nil || r.Code != refusal.ArgumentInvalid {
		t.Fatalf("signed for another tag: %+v", r)
	}
	src := block.Ref{Repo: repo, Version: "bogus-1"}
	p, err := e.svc.BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindPolicy, Name: "bogus", Registry: e.registry, Start: &block.Start{Import: &src}})
	if err == nil && len(p.Refusals) == 0 {
		t.Fatalf("values its kind refuses: %+v", p)
	}
}

// TestAdoptionEdges: an unrelated operation switches nothing, a name whose
// tag is longer than OCI holds is refused, a moved plan is PlanStale and
// an unread declarations repository publishes nothing.
func TestAdoptionEdges(t *testing.T) {
	other := adoptOp("other-adopt-1", delivery.TypeAdopt, "Held", false, "2026-11-24T10:00:00Z")
	_ = unstructured.SetNestedField(other.Object, "add pacto.trianalab.io/delivery: oci to Application ledger in namespace payments", "spec", "reason")
	d, _ := adoptFixture(t, adoptApp(nil), other)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Delivery: d})
	c := block.Change{Kind: block.KindAdoption, Name: "payments", Edit: &block.Edit{Values: map[string]any{"namespace": "payments", "step": "gate"}}}
	pl := adoptionPlanner{&Service{}}
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	moved := p
	moved.Change, moved.IntentDigest = c, "sha256:old"
	if _, err := pl.Publish(ctx, moved, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("a moved plan: %v", err)
	}
	c.Registry = unreachableRegistry
	p.Change = c
	if _, err := pl.Publish(ctx, p, block.Approval{}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("an unread repository: %v", err)
	}
	long := strings.Repeat("n", 63)
	app := adoptApp(nil)
	app.SetName(long)
	app.SetNamespace(long)
	d, _ = adoptFixture(t, app)
	p, _ = pl.Plan(WithBlockCaller(t.Context(), BlockCaller{Delivery: d}), block.Change{Kind: block.KindAdoption, Name: long,
		Edit: &block.Edit{Values: map[string]any{"namespace": long, "step": "gate"}}})
	if !strings.Contains(refusalsText(p.Refusals), "longer than an OCI tag holds") {
		t.Fatalf("%+v", p.Refusals)
	}
}

func refusalsText(rs []refusal.Refusal) string {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(r.Message + "\n")
	}
	return b.String()
}

// TestSkeletonReadEdges: an OCI skeleton needs a bundle store and a pull
// that answers; a git skeleton needs a scratch folder and a ref that is the
// commit it names.
func TestSkeletonReadEdges(t *testing.T) {
	if _, err := (&Service{}).ociSkeleton(t.Context(), "reg.io/acme/skel", "sha256:a", nil, false); err == nil {
		t.Fatal("no bundle store")
	}
	store := &mockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("no pull") }}
	if _, err := NewService(store, nil).ociSkeleton(t.Context(), "reg.io/acme/skel", "sha256:a", nil, false); err == nil || !strings.Contains(err.Error(), "pulling the skeleton") {
		t.Fatalf("a pull that fails: %v", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	good, _ := gitRepo(t, map[string]string{"app.py": "x\n"}, false)
	if _, err := gitSkeleton(t.Context(), good, "HEAD", nil, false); err == nil || !strings.Contains(err.Error(), "the repository answered") {
		t.Fatalf("a ref that is not the commit: %v", err)
	}
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if _, err := gitSkeleton(t.Context(), good, "HEAD", nil, false); err == nil {
		t.Fatal("no scratch folder")
	}
}

// TestBlockListHidesEntriesOutsideTheRegistry: an index entry that names a
// bundle outside the registry listed and the caller's view is counted
// hidden and never pulled.
func TestBlockListHidesEntriesOutsideTheRegistry(t *testing.T) {
	e := newIdxEnv(t)
	if res := e.push(t, "billing", "1.0.0", interfaceYAML, e.ir.host+"/pacto-index"); res.Index == "" {
		t.Fatalf("the entry: %q", res.Index)
	}
	page, err := e.svc.BlockKernel().List(t.Context(), block.ListQuery{Registry: e.ir.host + "/other", Visible: map[string]bool{e.ir.host + "/other/mine": true}})
	if page.Hidden != 1 || len(page.Blocks) != 0 {
		t.Fatalf("%+v %v", page, err)
	}
}

// TestBlockListRegistryRefusals: a listing with no registry is NoRegistry
// and one whose index cannot be read is RegistryUnreadable, each naming the
// listing to retry, never a raw error or an empty page (flow audit C17).
func TestBlockListRegistryRefusals(t *testing.T) {
	e := newIdxEnv(t)
	if _, err := (blockRegistry{e.svc}).List(t.Context(), block.ListQuery{Kind: block.KindProducer}); codeOf(err) != refusal.NoRegistry {
		t.Fatalf("no registry: %v", err)
	}
	e.ir.hook = refuse("/v2/acme/", http.StatusForbidden)
	if _, err := (blockRegistry{e.svc}).List(t.Context(), block.ListQuery{Registry: e.ir.host + "/acme", Limit: 10}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unreadable: %v", err)
	}
}
