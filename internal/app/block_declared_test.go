package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestSeedDeclarationListsEveryInstallationKind: a declaration seeded for
// each installation kind is listed by its kind, under its name; a kind
// with no installation document is no seed.
func TestSeedDeclarationListsEveryInstallationKind(t *testing.T) {
	e := newSettingsEnv(t)
	k := e.svc.BlockKernel()
	signer := signing.Keyed(newKeypair(t), "")
	for kind, name := range map[block.Kind]string{block.KindPolicy: "freeze", block.KindStage: "staging", block.KindLadder: "ladder", block.KindPlacement: "dev"} {
		if err := e.svc.SeedDeclaration(t.Context(), signer, kind, e.registry, name, "seeded: true\n"); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		page, err := k.List(WithBlockCaller(t.Context(), e.person), block.ListQuery{Kind: kind, Registry: e.registry})
		if err != nil || len(page.Blocks) != 1 || page.Blocks[0].Name != name {
			t.Fatalf("%s: %+v %v", kind, page, err)
		}
		listedRowIsReadable(t, e, k, page.Blocks[0])
	}
	if err := e.svc.SeedDeclaration(t.Context(), signer, block.KindService, e.registry, "x", "a: 1\n"); err == nil {
		t.Fatal("a service is no installation document")
	}
}

// TestLadderAndGatesPublishSignedAndReadBack: a person publishes a gate
// and the platform map through the kernel; the installation then reads
// the map (with its digest) and each gate's type, a second gate of that
// type on a step is GateAlreadyOnStep, and a map published over a map the
// plan did not read is VersionConflict.
func TestLadderAndGatesPublishSignedAndReadBack(t *testing.T) {
	e := newSettingsEnv(t)
	k := e.svc.BlockKernel()
	publish := func(bc BlockCaller, c block.Change) (block.Ref, error) {
		t.Helper()
		c.Registry = e.registry
		ctx := WithBlockCaller(t.Context(), bc)
		p, err := k.PlanChange(ctx, c)
		if err != nil {
			return block.Ref{}, err
		}
		return k.Publish(ctx, p, block.Approval{OnBehalfOf: "dana"})
	}
	gate := func(name string, v map[string]any) block.Change {
		return block.Change{Kind: block.KindPolicy, Name: name, Edit: &block.Edit{Values: v}}
	}
	if r, err := publish(e.person, gate("release", map[string]any{"type": "approval", "approvers": []any{"team:release"}})); err != nil || r.Version != "release-1" || r.Repo != e.registry+"/"+oci.GatesRepository {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := publish(e.person, gate("score", map[string]any{"type": "readiness", "minScore": 80})); err != nil {
		t.Fatal(err)
	}
	if _, err := publish(e.person, gate("", map[string]any{"type": "readiness", "minScore": 1})); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a gate with no name: %v", err)
	}
	if r, err := publish(e.agent, gate("cab", map[string]any{"type": "approval", "approvers": []any{"team:cab"}})); codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("an agent published a gate: %+v %v", r, err)
	}
	// past the kernel's gate the declaration itself still asks a person for
	// a key one must decide
	if _, err := e.svc.publishDeclaration(WithBlockCaller(t.Context(), e.agent), ladderStore(e.registry), map[string]any{}, DocumentPlan{NeedsPerson: []string{"steps"}}, block.Approval{}); codeOf(err) != refusal.SettingNeedsPerson {
		t.Fatalf("a key published what a person decides: %v", err)
	}
	gates, err := e.svc.InstalledGates(t.Context(), e.registry)
	if err != nil || len(gates) != 2 || gates["release"] != "approval" || gates["score"] != "readiness" {
		t.Fatalf("%v %v", gates, err)
	}
	gateDeleted(t, e, publish)
	ladderPublished(t, e, publish, gates)
}

// gateDeleted deletes the score gate no ladder step uses by publishing its
// empty declaration, and reads only the release gate back.
func gateDeleted(t *testing.T, e *settingsEnv, publish func(BlockCaller, block.Change) (block.Ref, error)) {
	t.Helper()
	removed := e.person
	removed.Map = &block.PlatformMap{} // no step references score
	if r, err := publish(removed, block.Change{Kind: block.KindPolicy, Name: "score", Action: block.ActionDelete}); err != nil || r.Version != "score-2" {
		t.Fatalf("deleting a gate no step uses: %+v %v", r, err)
	}
	if after, err := e.svc.InstalledGates(t.Context(), e.registry); err != nil || len(after) != 1 || after["release"] != "approval" {
		t.Fatalf("after the delete: %v %v", after, err)
	}
}

// ladderSetPublished: a --set-only plan of the map (Values nil) publishes
// the map the plan produced, never an empty declaration.
func ladderSetPublished(t *testing.T, e *settingsEnv, publish func(BlockCaller, block.Change) (block.Ref, error), bc BlockCaller, gates map[string]string) {
	t.Helper()
	bc.Gates = gates
	ladderGateReferencesResolved(t, e, bc)
	set := block.Change{Kind: block.KindLadder, Edit: &block.Edit{Set: map[string]any{"ladders.web.gates.dev>prod": []any{"release"}}}}
	if r, err := publish(bc, set); err != nil || r.Version != "ladder-2" {
		t.Fatalf("a set-only map plan: %+v %v", r, err)
	}
	got, _, err := e.svc.InstalledMap(t.Context(), e.registry)
	if err != nil || got == nil || len(got.Ladders) != 1 || !slices.Equal(got.Ladders[0].Gates["dev>prod"], []string{"release"}) {
		t.Fatalf("the set-only plan publishes the map it produced: %+v %v", got, err)
	}
}

// ladderPublished publishes a map that puts the gates on one step, reads
// it back, and refuses a second approval gate there and a map published
// over one the plan did not read.
func ladderPublished(t *testing.T, e *settingsEnv, publish func(BlockCaller, block.Change) (block.Ref, error), gates map[string]string) {
	t.Helper()
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}, {Name: "prod"}},
		Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev", "prod"}, Gates: map[string][]string{"dev>prod": {"release", "score"}}}}}
	bc := e.person
	bc.Gates = gates
	ladder := block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: m.Values()}}
	r, err := publish(bc, ladder)
	if err != nil || r.Version != "ladder-1" {
		t.Fatalf("%+v %v", r, err)
	}
	got, base, err := e.svc.InstalledMap(t.Context(), e.registry)
	if err != nil || got == nil || base != r.Digest || got.Ladders[0].Gates["dev>prod"][1] != "score" {
		t.Fatalf("%+v %s %v", got, base, err)
	}

	twice := m
	twice.Ladders = []block.MapLadder{{Name: "web", Path: []string{"dev", "prod"}, Gates: map[string][]string{"dev>prod": {"release", "score", "release2"}}}}
	bc.Gates = map[string]string{"release": "approval", "score": "readiness", "release2": "approval"}
	bc.Map, bc.MapBase = got, base
	if _, err := publish(bc, block.Change{Kind: block.KindLadder, Edit: &block.Edit{Values: twice.Values()}}); codeOf(err) != refusal.GateAlreadyOnStep {
		t.Fatalf("two approval gates on dev>prod: %v", err)
	}
	ladderSetPublished(t, e, publish, bc, gates)
	stale := e.person
	stale.Gates = gates // planned as if no map were published
	if _, err := publish(stale, ladder); codeOf(err) != refusal.VersionConflict {
		t.Fatalf("a map published over one the plan did not read: %v", err)
	}
}

// listedRowIsReadable: every row a listing answers is read by pacto block
// get, by its pinned reference and by kind/name, through the reader the
// listing and the planner use (unified audit W23): never refused as an
// unreadable registry.
func listedRowIsReadable(t *testing.T, e *settingsEnv, k *block.Kernel, row block.Block) {
	t.Helper()
	ctx := WithBlockCaller(t.Context(), e.person)
	r, err := k.RefOf(ctx, e.registry, string(row.Kind)+"/"+row.Name)
	if err != nil || r != row.Ref {
		t.Fatalf("%s/%s resolves to %+v: %v", row.Kind, row.Name, r, err)
	}
	b, _, err := k.Get(ctx, r)
	if err != nil || b.Kind != row.Kind || b.Name != row.Name || b.Values()["seeded"] != true {
		t.Fatalf("pacto block get %s/%s: %+v %v", row.Kind, row.Name, b, err)
	}
}

// TestGetRefusesAnUndecodableDeclarationAsSuch: an artifact in an
// installation repository that is no declaration of its kind is
// BlockUndecodable, naming the listing of that kind, never
// RegistryUnreadable with a registry and credentials hint.
func TestGetRefusesAnUndecodableDeclarationAsSuch(t *testing.T) {
	e := newSettingsEnv(t)
	signer := signing.Keyed(newKeypair(t), "")
	wrong := stageStore(e.registry, "staging")
	wrong.kind = string(block.KindPolicy) // a gate written where the Stages live declares the wrong kind
	tag, dgst, err := e.svc.writeDeclaration(t.Context(), signer, wrong, "", delivery.SettingsDeclaration{Values: "seeded: true\n"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithBlockCaller(t.Context(), e.person)
	_, _, err = e.svc.BlockKernel().Get(ctx, block.Ref{Repo: wrong.repo, Version: tag, Digest: dgst})
	re, ok := refusal.As(err)
	if !ok || re.Code != refusal.BlockUndecodable || !strings.Contains(re.CLI, "--kind stage --registry "+e.registry) {
		t.Fatalf("%v", err)
	}
}

// ladderGateReferencesResolved: a set that puts a gate no registry
// publishes on a step is refused at that step, naming the published gates,
// and a plan lists every reference it removes (unified audit W26): the
// existing gates never drop silently.
func ladderGateReferencesResolved(t *testing.T, e *settingsEnv, bc BlockCaller) {
	t.Helper()
	ctx := WithBlockCaller(t.Context(), bc)
	set := block.Change{Kind: block.KindLadder, Registry: e.registry, Edit: &block.Edit{Set: map[string]any{"ladders.web.gates.dev>prod": []any{"no-such-gate-xyz"}}}}
	p, _ := e.svc.BlockKernel().PlanChange(ctx, set)
	if len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.NotFound || p.Refusals[0].Path != "ladders.web.gates.dev>prod" || !strings.Contains(p.Refusals[0].Message, "release, score") {
		t.Fatalf("an unpublished gate on a step: %+v", p.Refusals)
	}
	d, _ := p.Detail.(DocumentPlan)
	removed := []block.MapReference{{Kind: block.KindPolicy, Name: "release", At: "ladders.web.gates.dev>prod"}, {Kind: block.KindPolicy, Name: "score", At: "ladders.web.gates.dev>prod"}}
	if !slices.Equal(d.Removes, removed) || len(d.Adds) != 1 || d.Adds[0].Name != "no-such-gate-xyz" {
		t.Fatalf("the plan lists what it adds and removes: %+v %+v", d.Adds, d.Removes)
	}
}

// TestSeedProducerPublishesASignedProducer: the seed's producer is
// written, signed and tagged with its version, so it reads back as a
// producer block.
func TestSeedProducerPublishesASignedProducer(t *testing.T) {
	e := newSettingsEnv(t)
	d := producer.Doc{Kind: "Producer", Name: "provider-aws", Version: "1.14.0", Spec: producer.Spec{Type: producer.TypeProvider, Package: awsPackage}}
	ref, err := e.svc.SeedProducer(t.Context(), signing.Keyed(newKeypair(t), ""), e.registry, d)
	if err != nil || ref.Digest == "" || ref.Version != "1.14.0" || ref.Repo != producer.Repository(e.registry, d.Name) {
		t.Fatalf("%+v %v", ref, err)
	}
	if b, err := (blockRegistry{e.svc}).Resolve(WithBlockCaller(t.Context(), e.person), ref); err != nil || b.Kind != block.KindProducer {
		t.Fatalf("%+v %v", b, err)
	}
}

// TestDocumentWithNoDeclarationIsNotFound: a settings ref whose tag the
// registry does not hold resolves to ErrNotFound, never an empty block.
func TestDocumentWithNoDeclarationIsNotFound(t *testing.T) {
	e := newSettingsEnv(t)
	_, err := (blockRegistry{e.svc}).Resolve(WithBlockCaller(t.Context(), e.person), block.Ref{Repo: e.repo, Version: "settings-9"})
	if !errors.Is(err, block.ErrNotFound) {
		t.Fatalf("%v", err)
	}
}
