package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// bindingCtx is a caller of e's registry signing with the organization
// key, reading the fleet of bindingFleet.
func (e *canonEnv) bindingCtx(t *testing.T, edit func(*BlockCaller)) context.Context {
	c := BlockCaller{Declare: DeclareRequest{Registry: e.registry, Signing: declareSigning{Key: e.signKey}, Fleet: bindingFleet(t)}}
	if edit != nil {
		edit(&c)
	}
	return WithBlockCaller(t.Context(), c)
}

// ociPinned is ref as an oci reference pinned to its digest.
func ociPinned(ref block.Ref) string { return "oci://" + ref.Repo + "@" + ref.Digest }

// bindingChange binds name to set, the offering kind with no start, owned
// by team platform (a new offering's first version names its owner).
func bindingChange(name string, set map[string]any) block.Change {
	return block.Change{Kind: block.KindOffering, Name: name, Owner: "platform", Edit: &block.Edit{Set: set}}
}

// TestBindingPlansANewImplementingOffering: binding an offering not
// published yet with implements drafts a new offering whose contract pins
// the interface and whose core is a byte copy of the interface's, held
// for a person (it introduces a composite kind); its publish signs it at
// 1.0.0, and the next binding of it raises the patch.
func TestBindingPlansANewImplementingOffering(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)})
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	e.wantNewOffering(t, p)
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil || ref.Repo != e.registry+"/pg" || ref.Version != "1.0.0" || ref.Digest == "" {
		t.Fatalf("%+v %v", ref, err)
	}
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.PlanStale) {
		t.Fatalf("a plan of a version since published: %v", err)
	}
	next, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if err != nil || !strings.Contains(string(next.Declarations), "version: 1.0.1") || len(next.NeedsPerson) != 0 {
		t.Fatalf("the next binding: %v %+v\n%s", err, next.NeedsPerson, next.Declarations)
	}
}

// TestBindingNoOpPlansNoVersion: a binding that sets only what the
// published version already holds plans nothing: it is refused
// NothingToChange and never raises the version (cold test 16 C17).
func TestBindingNoOpPlansNoVersion(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)})
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	if _, err := pl.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	if _, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapter": ociPinned(e.adapter)})); !isRefusal(err, refusal.NothingToChange) || !strings.Contains(err.Error(), "the version stays 1.0.0") {
		t.Fatalf("a no-op binding: %v", err)
	}
	if !sameYAML([]byte("a: 1\nb: 2\n"), []byte("{b: 2, a: 1}")) || sameYAML([]byte("a: 1"), []byte("a: 2")) || sameYAML([]byte("a: ["), []byte("a: [")) {
		t.Fatal("sameYAML compares documents, and a document that does not parse is never the same")
	}
}

// TestBindingSwitchDropsUndeclaredValues: an adapter switch removes the
// platform values no adapter bound there takes and lists each as a note
// (builder round 10 B6); a value the edit sets itself stays for the check.
func TestBindingSwitchDropsUndeclaredValues(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter), "adapters.staging.values.zone": "a"})
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(p.Notes, func(n block.Note) bool { return n.Code != refusal.BindingNeedsPerson }) || !strings.Contains(string(p.Files[producer.OfferingFile]), "zone") {
		t.Fatalf("a value the edit sets stays: %+v", p.Notes)
	}
	p.Change = c
	if _, err := pl.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	next, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if err != nil || strings.Contains(string(next.Files[producer.OfferingFile]), "zone") {
		t.Fatalf("%v\n%s", err, next.Files[producer.OfferingFile])
	}
	// the switch changes what staging binds, so a person decides it too (unified audit RC62)
	dropped := slices.DeleteFunc(slices.Clone(next.Notes), func(n block.Note) bool { return n.Code == refusal.BindingNeedsPerson })
	if len(dropped) != 1 || dropped[0].Path != "adapters.staging.values.zone" || !strings.HasPrefix(dropped[0].Message, "zone will be removed") ||
		!slices.Contains(next.NeedsPerson, refusal.BindingNeedsPerson) {
		t.Fatalf("%+v", next.Notes)
	}
	// a value edit is no switch: nothing is dropped
	same, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapterValues.zone": "b"}))
	if err != nil || slices.ContainsFunc(same.Notes, func(n block.Note) bool { return n.Code != refusal.BindingNeedsPerson }) {
		t.Fatalf("%v %+v", err, same.Notes)
	}
}

// TestNewImplementingOfferingListsInTheFleet: the new implementing
// offering a binding publishes is a valid contract, so a fleet read of it
// lists the offering with the interface it implements (a draft whose
// configuration left out required read invalid and dropped out of every
// offering list).
func TestNewImplementingOfferingListsInTheFleet(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	set := map[string]any{implementsPath: ociPinned(e.iface), "adapters.staging.ref": ociPinned(e.adapter)}
	c := bindingChange("pg", set)
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := e.svc.Fleet(t.Context(), FleetOptions{OCIRefs: []string{ociPinned(ref)}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}})
	if err != nil || len(res.Entities) != 1 || res.Entities[0].Key != "pg" || res.Entities[0].Implementation == nil {
		t.Fatalf("%v %+v %+v\n%s", err, res.Entities, res.Meta.Limitations, p.Declarations)
	}
}

// TestBindingRefusesAnInvalidOffering: a binding of a published offering
// whose contract does not validate (its configuration leaves out required)
// is refused CONTRACT_INVALID at plan instead of publishing an offering no
// fleet read lists; a draft that does not parse is refused too.
func TestBindingRefusesAnInvalidOffering(t *testing.T) {
	e := newCanonEnv(t)
	files := map[string][]byte{
		DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice:\n  name: legacy\n  version: 1.0.0\n" +
			"  owner: {team: platform}\n  offering: legacy\n" +
			"configurations:\n  - name: provisioning\n    schema: configuration/provisioning.schema.json\n"),
		"configuration/provisioning.schema.json": []byte(`{"type": "object"}`),
	}
	e.pushFiles(t, e.registry+"/legacy", "1.0.0", files, e.vendor)
	c := bindingChange("legacy", map[string]any{"adapter": ociPinned(e.adapter)})
	_, err := offeringPlanner{e.svc}.Plan(e.bindingCtx(t, nil), c)
	if !isRefusal(err, refusal.ContractInvalid) || !strings.Contains(err.Error(), "required") {
		t.Fatalf("an invalid offering: %v", err)
	}
	if err := validBinding(map[string][]byte{DefaultContractPath: []byte("service: [")}); err == nil {
		t.Fatal("a contract that does not parse validated")
	}
}

// TestBindingPublishRefusals: a binding publish with no signer, over a
// version the repository holds or whose registry cannot be read writes
// nothing.
func TestBindingPublishRefusals(t *testing.T) {
	e := newCanonEnv(t)
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)})
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	unsigned := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Signing = declareSigning{} })
	if _, err := pl.Publish(unsigned, p, block.Approval{Agent: true, OnBehalfOf: "dana"}); !isRefusal(err, refusal.BlockSignatureUnverified) {
		t.Fatalf("no signer: %v", err)
	}
	noKey := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Signing.Key = "/nonexistent/cosign.key" })
	if _, err := pl.Publish(noKey, p, block.Approval{}); err == nil {
		t.Fatal("a signing key that cannot be read signed")
	}
	heads := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Store = failingHead{e.reg} })
	if _, err := pl.Publish(heads, p, block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatalf("an unreadable head: %v", err)
	}
	writes := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Store = failingWrite{e.reg} })
	if _, err := pl.Publish(writes, p, block.Approval{}); !isRefusal(err, refusal.RegistryUnreadable) {
		t.Fatalf("a write that fails: %v", err)
	}
	if tags := e.tags(t, e.registry+"/pg"); len(tags) != 0 {
		t.Fatalf("a refused publish tagged %v", tags)
	}
	if _, err := pl.Publish(ctx, p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	again := bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)})
	again.Version = "1.0.0"
	p, err = pl.Plan(ctx, again)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = again
	if _, err := pl.Publish(ctx, p, block.Approval{}); !isRefusal(err, refusal.VersionConflict) {
		t.Fatalf("a version the repository holds: %v", err)
	}
}

// wantNewOffering: p drafts pg at 1.0.0 implementing e's interface by
// digest, its core a byte copy of the interface's and its binding naming
// e's adapter, held for a person and reaching nobody.
func (e *canonEnv) wantNewOffering(t *testing.T, p block.Plan) {
	t.Helper()
	oc, err := contract.Parse(strings.NewReader(string(p.Declarations)))
	if err != nil || oc.Service.Version != "1.0.0" || oc.Service.Offering != "pg" || oc.Service.Implements == nil || !strings.HasSuffix(oc.Service.Implements.Ref, "@"+e.iface.Digest) {
		t.Fatalf("%v\n%s", err, p.Declarations)
	}
	core := dirFiles(t, kitDir+"/interface")["configuration/provisioning.schema.json"]
	if string(p.Files["configuration/provisioning.schema.json"]) != string(core) || !strings.Contains(string(p.Files[producer.OfferingFile]), e.adapter.Digest) {
		t.Fatalf("the core or the binding: %v", p.Files)
	}
	if !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.BindingNeedsPerson}) || len(p.Impact) != 0 {
		t.Fatalf("a new offering: %+v %+v", p.NeedsPerson, p.Impact)
	}
}

// failingWrite is a registry whose writes fail.
type failingWrite struct{ publish.Registry }

func (failingWrite) Write(context.Context, string, publish.Artifact) (string, error) {
	return "", errors.New("write refused")
}

// TestBindingDraftRefusals: a binding names a registry, an offering that
// exists or the pinned interface a new one implements, an interface whose
// core can be read and binding paths that land in a mapping.
func TestBindingDraftRefusals(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	noCore := dirFiles(t, kitDir+"/interface")
	delete(noCore, "configuration/provisioning.schema.json")
	coreless := block.Ref{Repo: e.registry + "/interfaces/coreless", Digest: e.pushFiles(t, e.registry+"/interfaces/coreless", "1.0.0", noCore, nil)}
	for name, tc := range map[string]struct {
		ctx  context.Context
		c    block.Change
		want refusal.Code
	}{
		"no registry":           {WithBlockCaller(t.Context(), BlockCaller{}), bindingChange("pg", map[string]any{"adapter": "x"}), refusal.NoRegistry},
		"unreadable listing":    {e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Store = failingTags{e.reg} }), bindingChange("pg", map[string]any{"adapter": "x"}), refusal.RegistryUnreadable},
		"nothing to bind":       {ctx, bindingChange("pg", map[string]any{"adapter": "x"}), refusal.ArgumentInvalid},
		"unpinned interface":    {ctx, bindingChange("pg", map[string]any{implementsPath: e.iface.Repo + ":1.0.0"}), refusal.OfferingRefNotPinned},
		"interface not read":    {ctx, bindingChange("pg", map[string]any{implementsPath: e.iface.Repo + "@sha256:" + strings.Repeat("0", 64)}), refusal.RegistryUnreadable},
		"no interface":          {ctx, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.adapter)}), refusal.AdapterInterfaceMismatch},
		"core not read":         {ctx, bindingChange("pg", map[string]any{implementsPath: ociPinned(coreless)}), refusal.InterfaceInvalid},
		"owner breaks the YAML": {ctx, block.Change{Kind: block.KindOffering, Name: "pg", Owner: "x: [", Edit: &block.Edit{Set: map[string]any{implementsPath: ociPinned(e.iface)}}}, refusal.ContractInvalid},
		"path through scalar":   {ctx, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": "x", "adapter.ref": "y"}), refusal.ContractInvalid},
	} {
		if _, err := pl.Plan(tc.ctx, tc.c); !isRefusal(err, tc.want) {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
	if _, err := pl.Publish(WithBlockCaller(t.Context(), BlockCaller{}), block.Plan{Change: bindingChange("pg", map[string]any{"adapter": "x"})}, block.Approval{}); !isRefusal(err, refusal.NoRegistry) {
		t.Errorf("publish with no registry: %v", err)
	}
}

// TestBindingPersonRule (unified audit RC62): a person publishes a
// binding that changes what any environment binds (staging as much as
// production, an inherited default as much as an override) or that binds
// an adapter writing a composite kind no adapter of the offering wrote;
// a binding that binds the same everywhere does not.
func TestBindingPersonRule(t *testing.T) {
	e := newCanonEnv(t)
	other := e.pushAdapter(t, "other", ociPinned(e.iface))
	pl := bindingPlanner{e.svc}
	ctx := func(read bool, envs ...string) context.Context {
		return WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Read: read, Availability: map[string][]string{"pg": envs}}})
	}
	// no was is a new offering: its draft holds no old producers file
	draft := func(was, now string) bindingDraft {
		d := bindingDraft{files: map[string][]byte{producer.OfferingFile: []byte(now)}}
		if was != "" {
			d.old = []byte(was)
		}
		return d
	}
	aws, oth := ociPinned(e.adapter), ociPinned(other)
	c := block.Change{Name: "pg"}
	for name, tc := range map[string]struct {
		ctx      context.Context
		was, now string
		person   bool
	}{
		"same kind, staging":          {ctx(true, "staging"), "adapter: " + aws + "\n", "adapter: " + aws + "\nadapters:\n  staging: {ref: " + oth + "}\n", true},
		"default switch, inherited":   {ctx(true, "staging"), "adapter: " + aws + "\n", "adapter: " + oth + "\n", true},
		"accounts narrowed":           {ctx(true, "staging"), "adapter: " + aws + "\nallowedAccounts: [\"1\", \"2\"]\n", "adapter: " + aws + "\nallowedAccounts: [\"1\"]\n", true},
		"the same everywhere":         {ctx(true, "staging"), "adapter: " + aws + "\nallowedAccounts: [\"1\", \"2\"]\n", "adapter: " + aws + "\nallowedAccounts: [\"2\", \"1\"]\n", false},
		"production values":           {ctx(true, "production"), "adapter: " + aws + "\n", "adapter: " + aws + "\nadapters:\n  production: {values: {size: m}}\n", true},
		"production class":            {ctx(true), "adapter: " + aws + "\n", "adapter: " + aws + "\nadapters:\n  prod: {classes: {small: " + oth + "}}\nadapterByClass: {large: " + aws + "}\n", true},
		"defaults over unread envs":   {ctx(false), "adapter: " + aws + "\n", "adapter: " + oth + "\n", true},
		"same defaults, unread envs":  {ctx(false), "adapter: " + aws + "\n", "adapter: " + aws + "\n", false},
		"unpinned adapter":            {ctx(true), "", "adapter: " + e.adapter.Repo + ":1.0.0\n", true},
		"adapter not read":            {ctx(true), "", "adapter: " + e.adapter.Repo + "@sha256:" + strings.Repeat("0", 64) + "\n", true},
		"adapter of no kind":          {ctx(true), "adapter: " + aws + "\n", "adapter: " + ociPinned(e.iface) + "\n", true},
		"binding that does not parse": {ctx(true), "", "bogus: 1\n", false},
	} {
		if got := pl.person(tc.ctx, c, draft(tc.was, tc.now)); (len(got) > 0) != tc.person || tc.person && got[0] != refusal.BindingNeedsPerson {
			t.Errorf("%s: %v, want person %v", name, got, tc.person)
		}
	}
}

// TestBindingTarget: the composite kind an adapter writes is its target's
// apiVersion/kind; a bundle with no producers file or no target writes
// none.
func TestBindingTarget(t *testing.T) {
	e := newCanonEnv(t)
	pl := bindingPlanner{e.svc}
	if got := pl.target(t.Context(), ociPinned(e.adapter)); got != "catalog.pacto.trianalab.io/v1/PostgreSQL" {
		t.Errorf("the adapter's target: %q", got)
	}
	noTarget := block.Ref{Repo: e.registry + "/plain", Digest: e.pushFiles(t, e.registry+"/plain", "1.0.0", map[string][]byte{
		DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: plain, version: 1.0.0}\n"), producer.OfferingFile: []byte("adapter: x\n")}, nil)}
	for name, ref := range map[string]string{"no producers file": ociPinned(e.iface), "no target": ociPinned(noTarget)} {
		if got := pl.target(t.Context(), ref); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// TestPushSignedBundleRefusals: a bundle whose contract does not parse
// is refused before anything is written, and a step after the signature
// that fails leaves no tag.
func TestPushSignedBundleRefusals(t *testing.T) {
	e := newCanonEnv(t)
	s := signing.Keyed(e.vendor, "")
	if _, err := pushSignedBundle(t.Context(), e.reg, e.registry+"/x", "1.0.0", map[string][]byte{DefaultContractPath: []byte("service: [")}, s, nil); !isRefusal(err, refusal.ContractInvalid) {
		t.Fatalf("a contract that does not parse: %v", err)
	}
	files := map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: x, version: 1.0.0}\n")}
	after := func(string) error { return errors.New("proofs not copied") }
	if _, err := pushSignedBundle(t.Context(), e.reg, e.registry+"/x", "1.0.0", files, s, after); !isRefusal(err, refusal.RegistryUnreadable) || !strings.Contains(err.Error(), "proofs not copied") {
		t.Fatalf("a failing after: %v", err)
	}
	if tags := e.tags(t, e.registry+"/x"); len(tags) != 0 {
		t.Fatalf("tagged %v", tags)
	}
}

// TestBindingStateful: an offering keeps state by its own state, else by
// the interface it implements; a contract that does not parse or an
// interface not read keeps state, and an offering of neither keeps none.
func TestBindingStateful(t *testing.T) {
	e := newCanonEnv(t)
	stateless := dirFiles(t, kitDir+"/interface")
	stateless[DefaultContractPath] = []byte(strings.Replace(string(stateless[DefaultContractPath]), "type: stateful", "type: stateless", 1))
	free := block.Ref{Repo: e.registry + "/interfaces/free", Digest: e.pushFiles(t, e.registry+"/interfaces/free", "1.0.0", stateless, nil)}
	offering := func(implements string) string {
		return "pactoVersion: \"2.6\"\nservice: {name: pg, version: 1.0.0, offering: pg, implements: {ref: \"" + implements + "\"}}\n"
	}
	pl := bindingPlanner{e.svc}
	for name, tc := range map[string]struct {
		pacto string
		want  bool
	}{
		"does not parse":      {"service: [", true},
		"neither":             {"pactoVersion: \"2.6\"\nservice: {name: pg, version: 1.0.0, offering: pg}\n", false},
		"stateful interface":  {offering(ociPinned(e.iface)), true},
		"stateless interface": {offering(ociPinned(free)), false},
		"interface not read":  {offering("oci://" + e.iface.Repo + "@sha256:" + strings.Repeat("0", 64)), true},
	} {
		if got := pl.stateful(t.Context(), bindingDraft{files: map[string][]byte{DefaultContractPath: []byte(tc.pacto)}}); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// TestHoldMovesReadInPart: composites of a stateful offering read in part
// hold the binding for a person even when none read moves, the reason
// named.
func TestHoldMovesReadInPart(t *testing.T) {
	var p block.Plan
	d := bindingDraft{files: map[string][]byte{DefaultContractPath: []byte("service: [")}}
	bindingPlanner{&Service{}}.holdMoves(t.Context(), d, &p, nil, "provider down")
	if !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.BindingNeedsPerson}) || len(p.Notes) != 1 || !strings.Contains(p.Notes[0].Message, "read in part (provider down)") {
		t.Fatalf("%+v", p)
	}
}

// TestBindingImpactCountsHiddenConsumers: in a view restricted by the
// caller's permissions the consumers it cannot see are counted, never
// named, beside the ones it can.
func TestBindingImpactCountsHiddenConsumers(t *testing.T) {
	snap := bindingFleet(t)
	snap.Targets = map[fleet.TargetKey]*fleet.TargetRecord{}
	for key, svc := range snap.Services {
		ns := "shop"
		if svc.Name == "reports" {
			ns = "secret"
		}
		tk := fleet.TargetKey(ns + "/" + string(key))
		snap.Targets[tk] = &fleet.TargetRecord{Key: tk, ServiceKey: key, Kind: fleet.SourceKindKubernetes, Scope: ns, Cluster: "c1"}
		svc.Targets = []fleet.TargetKey{tk}
	}
	view := fleet.NewQuery(snap).Restrict(func(_, ns string) bool { return ns != "secret" }, func(_, ns, _ string) bool { return ns != "secret" })
	var p block.Plan
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: view.SnapshotForSerialization()}})
	bindingPlanner{&Service{}}.impact(ctx, block.Change{Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"adapter": "oci://r/a@sha256:1"}}},
		bindingDraft{repo: "ghcr.io/acme/postgresql", from: "16.1.0"}, &p)
	var names []string
	for _, a := range p.Impact {
		names = append(names, a.Service)
	}
	if !slices.Equal(names, []string{"billing", "orders", "1 you cannot see"}) || !strings.Contains(p.Impact[2].Why, "their composites are not shown") {
		t.Fatalf("%+v %+v", p.Impact, p.Gates)
	}
}

// TestDeclaresNoEnvironmentUnread: a consumer the fleet holds no record
// of may run anywhere.
func TestDeclaresNoEnvironmentUnread(t *testing.T) {
	if !fleet.DeclaresNoEnvironment(&fleet.FleetSnapshot{}, "ghost") {
		t.Fatal("an unread consumer declares an environment")
	}
}

// TestBindingScopeWords (R7-33): an allowedAccounts change reads as the
// accounts it changes, with before and after, never as the default.
func TestBindingScopeWords(t *testing.T) {
	got := bindingScopeWords([]string{"default", "prod", "allowedAccounts"},
		producer.Binding{AllowedAccounts: []string{"111"}}, producer.Binding{AllowedAccounts: []string{"111", "222"}})
	if !strings.Contains(got[0], "default") || got[1] != "what environment prod binds" || got[2] != "the cloud accounts its claims may reach (allowedAccounts 111 -> 111, 222)" {
		t.Fatalf("%q", got)
	}
}

// TestBindingOfSeveralInterfacesIsNotInThisRelease (unified audit R12-34):
// an offering that implements several interfaces is composition, refused
// as not in this release with the compose call as its next, never as a
// reference that pins no digest.
func TestBindingOfSeveralInterfacesIsNotInThisRelease(t *testing.T) {
	e := newCanonEnv(t)
	_, err := offeringPlanner{e.svc}.Plan(e.bindingCtx(t, nil), bindingChange("data-stack", map[string]any{implementsPath: "postgresql,cache"}))
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ArgumentInvalid || !strings.Contains(r.Message, "not in this release") || r.CLI != block.ComposeCLI || r.MCP != block.ComposeMCP {
		t.Fatalf("%+v %v", r, err)
	}
}

// TestNewImplementingOfferingNamesItsOwner: a binding that creates an
// offering implementing an interface names the team that owns it,
// OwnerRequired at owner otherwise, never an owner Pacto invents; an
// implements left empty (the interface was never read) is refused at
// implements, saying the offering implements no interface and what to do,
// on a new offering and a published one alike.
func TestNewImplementingOfferingNamesItsOwner(t *testing.T) {
	e := newCanonEnv(t)
	ctx := e.bindingCtx(t, nil)
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)})
	c.Owner = ""
	_, err := pl.Plan(ctx, c)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OwnerRequired || r.Path != "owner" || r.Message != "Name the team that owns pg: it is offered for the first time." {
		t.Errorf("a new offering with no owner: %v", err)
	}
	const none = "The offering implements no interface: import the interface from a reference, or pick another interface."
	for name, ref := range map[string]string{"pg": "", "fresh": " "} {
		_, err := pl.Plan(ctx, bindingChange(name, map[string]any{implementsPath: ref}))
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ParameterRequired || r.Path != implementsPath || r.Message != none {
			t.Errorf("%s with an empty implements: %v", name, err)
		}
	}
}

// TestBindingPublishedByAPersonDeclaresIt: a person's binding version
// carries a record whose declaration names that person as its asker
// (declaredBy), so the installation signer policy accepts it; a key's
// version writes none, and a later person's version keeps the record.
func TestBindingPublishedByAPersonDeclaresIt(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	publish := func(ctx context.Context, c block.Change, a block.Approval) *contract.InferredRecord {
		t.Helper()
		p, err := pl.Plan(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		p.Change = c
		ref, err := pl.Publish(ctx, p, a)
		if err != nil {
			t.Fatal(err)
		}
		b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
		if err != nil {
			t.Fatal(err)
		}
		rec, err := contract.ReadInferredRecord(b.FS)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	if rec := publish(e.bindingCtx(t, nil), bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}), block.Approval{}); rec != nil {
		t.Fatalf("a key's version declared: %+v", rec)
	}
	o := sigstoreRoot(t)
	tok := personToken("carol@acme.com")
	o.Login = func(context.Context) (string, error) { return tok, nil }
	person := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Signing = o })
	want := contract.InferredSigner{Subject: "carol@acme.com", Issuer: personIssuer, Class: contract.SignerClassHuman}
	for _, set := range []map[string]any{{"adapters.staging.ref": ociPinned(e.adapter)}, {"adapters.qa.ref": ociPinned(e.adapter)}} {
		rec := publish(person, bindingChange("pg", set), block.Approval{})
		if rec == nil || rec.Declaration == nil || rec.Declaration.State != contract.DeclarationDeclared || rec.Declaration.Asker != want {
			t.Fatalf("a person's version: %+v", rec)
		}
	}
}

// TestDeclareBindingRefusals: a record that does not parse, or a bundle
// that no longer validates with its declaration, is refused before
// anything is signed.
func TestDeclareBindingRefusals(t *testing.T) {
	s := &Service{}
	c := signerChoice{Identity: delivery.PublisherIdentity{Subject: "carol@acme.com", Issuer: personIssuer}}
	if err := s.declareBinding(map[string][]byte{contract.InferredRecordFile: []byte("format: [")}, c); !isRefusal(err, refusal.ContractInvalid) {
		t.Errorf("an unreadable record: %v", err)
	}
	if err := s.declareBinding(map[string][]byte{DefaultContractPath: []byte("service: [")}, c); !isRefusal(err, refusal.ContractInvalid) {
		t.Errorf("an invalid bundle: %v", err)
	}
}

// TestPersonBindingOfAnOldOfferingIsRefused: an offering older than
// pactoVersion 2.5 cannot carry the record a person's declaration needs,
// so a person's binding of it is refused before anything is signed.
func TestPersonBindingOfAnOldOfferingIsRefused(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	files := map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.4\"\nservice:\n  name: pg\n  version: 1.0.0\n  owner: {team: platform}\n  offering: pg\n")}
	e.pushFiles(t, e.registry+"/pg", "1.0.0", files, e.vendor)
	o := sigstoreRoot(t)
	tok := personToken("carol@acme.com")
	o.Login = func(context.Context) (string, error) { return tok, nil }
	person := e.bindingCtx(t, func(bc *BlockCaller) { bc.Declare.Signing = o })
	pl := offeringPlanner{e.svc}
	c := bindingChange("pg", map[string]any{"adapter": ociPinned(e.adapter)})
	p, err := pl.Plan(person, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	if _, err := pl.Publish(person, p, block.Approval{}); !isRefusal(err, refusal.ContractInvalid) || !strings.Contains(err.Error(), "2.5") {
		t.Fatalf("got %v", err)
	}
	if tags := e.tags(t, e.registry+"/pg"); len(tags) != 1 {
		t.Errorf("a refused publish tagged %v", tags)
	}
}
