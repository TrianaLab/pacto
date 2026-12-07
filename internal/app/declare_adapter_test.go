package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// brownfieldContribution is the inferred offering of a platform's own
// XRD: its source object and the two Compositions that select it.
func brownfieldContribution(t *testing.T) map[string]string {
	t.Helper()
	xrd, err := os.ReadFile("../../tests/acceptance/kind/fixtures/brownfield/xrd.yaml")
	if err != nil {
		t.Fatal(err)
	}
	files := contributionFiles(2, closedOffering)
	files["source/object.yaml"] = string(xrd)
	files["source/classes.yaml"] = "compositions:\n  - {apiVersion: apiextensions.crossplane.io/v1, kind: Composition, name: pg-large}\n" +
		"  - {apiVersion: apiextensions.crossplane.io/v1, kind: Composition, name: pg-small}\n"
	return files
}

// publishInterface publishes the kit's postgresql interface fixture and
// returns its repository@digest.
func (w *offeringWorld) publishInterface(t *testing.T) string {
	t.Helper()
	dir := "../../pkg/adapterkit/testdata/interface"
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	repo := w.host + "/trianalab/catalog/interfaces/postgresql"
	return repo + "@" + w.publishBundle(t, repo, "1.0.0", files, nil)
}

// TestAcceptAsAdapter: an inferred offering accepted as an adapter of a
// canonical interface drafts the adapter from its source XRD (the
// platform's key names come from the XRD only without a cluster read, so
// user stays unmapped) and records the inferred offering it was accepted
// from; with connectionSecretKeys on the XRD it passes, and an unpinned
// interface is refused.
func TestAcceptAsAdapter(t *testing.T) {
	t.Parallel()
	w := newOfferingWorld(t)
	iface := w.publishInterface(t)
	files := brownfieldContribution(t)
	from, _ := w.contribute(t, w.repo, 2, files, w.kp)
	req := w.offerReq(from)
	req.Service, req.Registry, req.Adapter = "offering:acme-xpostgres", w.host+"/acme/adapters", &AdapterAcceptance{Implements: iface}
	req.Dynamic = nil
	if r := w.planRefusal(t, req); r.Code != refusal.AdapterOutputMissing {
		t.Fatalf("no key read: %+v", r)
	}
	files["source/object.yaml"] = strings.Replace(files["source/object.yaml"], "  scope: Namespaced\n", "  scope: Namespaced\n  connectionSecretKeys: [host, port, dbname, username, password, uri]\n", 1)
	from, digest := w.contribute(t, w.repo, 3, files, w.kp)
	req.From = from
	p, d := w.plan(t, req)
	if p.InferredFrom != contract.OfferingInferredFrom(offeringProducer, "xbucket", digest) || p.BundleRepo != w.host+"/acme/adapters/acme-xpostgres" {
		t.Fatalf("%+v", p)
	}
	if !slices.ContainsFunc(p.Notes, func(n string) bool {
		return strings.HasPrefix(n, string(refusal.AdapterPartialCoverage)+": ") && strings.Contains(n, "medium")
	}) {
		t.Errorf("the draft serving small and large does not note medium left out: %v", p.Notes)
	}
	wantAdapterDraft(t, d)
	w.wantAdapterPublished(t, req, p.InferredFrom)
	req.Adapter = &AdapterAcceptance{Implements: strings.Split(iface, "@")[0]}
	if r := w.planRefusal(t, req); r.Code != refusal.OfferingRefNotPinned {
		t.Fatalf("unpinned: %+v", r)
	}
}

// wantAdapterDraft: d drafts the adapter acme-xpostgres of the XRD
// XPostgres, keyMap user -> username and small -> pg-small, without the
// source object.
func wantAdapterDraft(t *testing.T, d *declaration) {
	t.Helper()
	c := d.bundle.Contract
	if c.Service.Name != "acme-xpostgres" || c.Service.Offering != "" || c.Service.Implements == nil || c.Service.Implements.Adapter != "acmeXpostgres" {
		t.Fatalf("%s", d.raw)
	}
	doc, err := producer.ParseBinding(d.files[adapterkit.AdapterFile].Data)
	if err != nil || doc.Outputs.KeyMap["user"] != "username" || doc.Classes["small"] != "pg-small" || doc.Target.Kind != "XPostgres" {
		t.Fatalf("%v %s", err, d.files[adapterkit.AdapterFile].Data)
	}
	if _, ok := d.files["source/object.yaml"]; ok {
		t.Errorf("the source object is in the adapter: %v", d.files)
	}
}

// wantAdapterPublished: a person's publish of req signs the adapter and
// its declaration records inferredFrom.
func (w *offeringWorld) wantAdapterPublished(t *testing.T, req DeclareRequest, inferredFrom string) {
	t.Helper()
	w.withOwnerPolicy(t)
	w.login(personToken("admin@acme.com"))
	res := w.declare(t, req)
	b, err := w.reg.Pull(t.Context(), res.Published)
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := contract.ReadInferredRecord(b.FS); !res.Signed || rec.Declaration.InferredFrom != inferredFrom || rec.Declaration.Asker.Subject != "admin@acme.com" {
		t.Fatalf("%+v %s", res, rec.Marshal())
	}
}

// adapterChange is the canonical adapter change accepting the inferred
// offering from (an oci reference) as acme-xpostgres, implementing iface.
func adapterChange(from, iface string) block.Change {
	inferred := block.ParseRef(strings.TrimPrefix(from, "oci://"))
	return block.Change{Kind: block.KindAdapter, Name: "acme-xpostgres", Start: &block.Start{Inferred: &inferred},
		Edit: &block.Edit{Set: map[string]any{"implements": iface}}}
}

// TestAdapterPlannerPlansAndPublishes: the canonical planner drafts an
// adapter from an inferred start through the declare engine, its plan
// read by the caller and its retire gate read from the caller's fleet,
// and a person's publish signs it at the version planned.
func TestAdapterPlannerPlansAndPublishes(t *testing.T) {
	t.Parallel()
	w := newOfferingWorld(t)
	iface := w.publishInterface(t)
	files := brownfieldContribution(t)
	files["source/object.yaml"] = strings.Replace(files["source/object.yaml"], "  scope: Namespaced\n", "  scope: Namespaced\n  connectionSecretKeys: [host, port, dbname, username, password, uri]\n", 1)
	from, _ := w.contribute(t, w.repo, 3, files, w.kp)
	req := w.offerReq("")
	req.Registry, req.Dynamic = w.host+"/acme/adapters", nil
	req.Fleet = &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial, Limitations: []fleet.Limitation{{Code: "SOURCE_UNAVAILABLE", Message: "oci down"}}}
	seenBy := &BlockSeen{}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: req, Seen: seenBy})
	pl := canonicalPlanner{importPlanner{w.svc, block.KindAdapter}}
	c := adapterChange(from, iface)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if seenBy.DeclarePlan == nil || seenBy.DeclarePlan.BundleRepo != w.host+"/acme/adapters/acme-xpostgres" || p.IntentDigest == "" {
		t.Fatalf("%+v %+v", seenBy.DeclarePlan, p)
	}
	if len(p.Gates) != 1 || !strings.Contains(p.Gates[0].Verdict, "offerings it retires unread") {
		t.Fatalf("a fleet read in part: %+v", p.Gates)
	}
	w.withOwnerPolicy(t)
	w.login(personToken("admin@acme.com"))
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != w.host+"/acme/adapters/acme-xpostgres" || ref.Version != "1.0.0" || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
}

// TestAdapterRetiresMovesConsumers: retiring an offering accepted from
// the same inferred offering names its consumers with the canonical
// offering they move to.
func TestAdapterRetiresMovesConsumers(t *testing.T) {
	snap := testutil.CanonicalFleet(t)
	snap.Completeness, snap.Limitations = fleet.CompletenessComplete, nil
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	got, gates := adapterPlanner{NewService(nil, nil)}.retires(ctx, "registry.acme.io/catalog/adapters/postgresql/acme-xpostgres",
		"offering:acme-platform/xpostgres@sha256:"+strings.Repeat("9", 64), nil, nil)
	if len(gates) != 0 || len(got) != 1 || got[0].Service != "legacy" || !strings.Contains(got[0].Why, "it moves to the canonical offering postgresql") {
		t.Fatalf("%+v %+v", got, gates)
	}
}

// TestAdapterSecretKeys: the connection Secret keys and name are those the
// named Compositions write, as the caller's cluster holds them; one it
// cannot read leaves them unread.
func TestAdapterSecretKeys(t *testing.T) {
	comp := liveObj("apiextensions.crossplane.io/v1", "Composition", "", "pg-small", map[string]any{"spec": map[string]any{"pipeline": []any{
		map[string]any{"input": map[string]any{"resources": []any{map[string]any{"base": map[string]any{"kind": "Secret",
			"data": map[string]any{"password": "", "host": ""}, "stringData": map[string]any{"uri": ""}},
			"patches": []any{map[string]any{"fromFieldPath": "metadata.name", "toFieldPath": "metadata.name"}}}}}}}}})
	pl := &declarePlanner{req: DeclareRequest{Dynamic: dynfake.NewSimpleDynamicClient(runtime.NewScheme(), comp)}}
	got, name := pl.connectionSecret(t.Context(), []string{"pg-small"})
	if !slices.Equal(got, []string{"host", "password", "uri"}) || name != "{name}" {
		t.Errorf("%v %q", got, name)
	}
	if got, name = pl.connectionSecret(t.Context(), []string{"pg-small", "pg-large"}); got != nil || name != "" {
		t.Errorf("a Composition not read: %v %q", got, name)
	}
}

// TestAdapterSourceRefusals: an interface not read is refused, and a
// draft that cannot be written is that write's error.
func TestAdapterSourceRefusals(t *testing.T) {
	t.Parallel()
	w := newOfferingWorld(t)
	iface := w.publishInterface(t)
	files := brownfieldContribution(t)
	files["source/object.yaml"] = strings.Replace(files["source/object.yaml"], "  scope: Namespaced\n", "  scope: Namespaced\n  connectionSecretKeys: [host, port, dbname, username, password, uri]\n", 1)
	from, _ := w.contribute(t, w.repo, 3, files, w.kp)
	req := w.offerReq(from)
	req.Service, req.Registry, req.Dynamic = "offering:acme-xpostgres", w.host+"/acme/adapters", nil
	repo, _, _ := strings.Cut(iface, "@")
	req.Adapter = &AdapterAcceptance{Implements: repo + "@sha256:" + strings.Repeat("0", 64)}
	if r := w.planRefusal(t, req); r.Code != refusal.RegistryUnreadable {
		t.Fatalf("an interface not read: %+v", r)
	}
	req.Adapter = &AdapterAcceptance{Implements: iface}
	w.svc.sys.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	if _, _, err := w.svc.PlanDeclare(t.Context(), req); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("a draft that cannot be written: %v", err)
	}
}
