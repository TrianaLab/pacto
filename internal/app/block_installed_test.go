package app

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestInstalledReadsNeverReadUnreadableAsNone: no map published is none;
// a map that does not parse and a registry that cannot be read are
// RegistryUnreadable; gates read no registry without one, skip tags no
// gate declaration carries, and refuse a gate that cannot be read.
func TestInstalledReadsNeverReadUnreadableAsNone(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := t.Context()
	if m, dgst, err := e.svc.InstalledMap(ctx, e.registry); m != nil || dgst != "" || err != nil {
		t.Fatalf("none published: %+v %q %v", m, dgst, err)
	}
	signer := signing.Keyed(newKeypair(t), "")
	write := func(st declStore, values string) {
		t.Helper()
		if _, _, err := e.svc.writeDeclaration(ctx, signer, st, "", delivery.SettingsDeclaration{Values: values}); err != nil {
			t.Fatal(err)
		}
	}
	write(ladderStore(e.registry), "ladders: not-a-list\n")
	if _, _, err := e.svc.InstalledMap(ctx, e.registry); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("a map that does not parse: %v", err)
	}
	if gates, err := e.svc.InstalledGates(ctx, ""); err != nil || len(gates) != 0 {
		t.Fatalf("no registry: %v %v", gates, err)
	}
	gates := installationRepo(e.registry, oci.GatesRepository)
	write(declStore{repo: gates, prefix: "x", kind: "policy"}, "type: runtime\n")       // x1: no gate name
	write(declStore{repo: gates, prefix: "foo-bar", kind: "policy"}, "type: runtime\n") // foo-bar1: no number
	if got, err := e.svc.InstalledGates(ctx, e.registry); err != nil || len(got) != 0 {
		t.Fatalf("tags no gate carries: %v %v", got, err)
	}
	write(declStore{repo: gates, prefix: "odd-", kind: "ladder"}, "type: runtime\n")
	if _, err := e.svc.InstalledGates(ctx, e.registry); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("a gate that cannot be read: %v", err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if _, _, err := e.svc.InstalledMap(ctx, e.registry); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("an unreadable registry: %v", err)
	}
	if _, err := e.svc.InstalledGates(ctx, e.registry); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("unreadable gates: %v", err)
	}
}

// TestLadderAndGatePublishReplanFirst: a ladder or gate plan whose intent
// moved is PlanStale, and a gate whose newest declaration cannot be read
// at publish is RegistryUnreadable.
func TestLadderAndGatePublishReplanFirst(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := WithBlockCaller(t.Context(), e.person)
	lp := ladderPlanner{documentPlanner{block.KindLadder}, nil, e.svc}
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev"}}, Ladders: []block.MapLadder{{Name: "web", Path: []string{"dev"}}}}
	pl, err := lp.Plan(ctx, block.Change{Kind: block.KindLadder, Registry: e.registry, Edit: &block.Edit{Values: m.Values()}})
	if err != nil {
		t.Fatal(err)
	}
	pl.Change = block.Change{Kind: block.KindLadder, Registry: e.registry, Edit: &block.Edit{Values: m.Values()}}
	pl.IntentDigest = "sha256:moved"
	if _, err := lp.Publish(ctx, pl, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("ladder: %v", err)
	}
	pp := policyPlanner{documentPlanner{block.KindPolicy}, e.svc}
	c := block.Change{Kind: block.KindPolicy, Name: "score", Registry: e.registry, Edit: &block.Edit{Values: map[string]any{"type": "readiness", "minScore": 80}}}
	gp, err := pp.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	gp.Change = c
	moved := gp
	moved.IntentDigest = "sha256:moved"
	if _, err := pp.Publish(ctx, moved, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Fatalf("gate: %v", err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if _, err := pp.Publish(ctx, gp, block.Approval{}); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("an unreadable gate: %v", err)
	}
}

// TestWriteDeclarationReadsTheNewestFirst: a newest declaration the
// registry lists but cannot resolve publishes nothing.
func TestWriteDeclarationReadsTheNewestFirst(t *testing.T) {
	var fail atomic.Bool
	inner := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	srv := probedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() && r.Method == http.MethodHead && strings.Contains(r.URL.Path, "/manifests/") {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	svc := &Service{sys: sysDeps{refusalRepo: anonRepo}}
	st := settingsStore(strings.TrimPrefix(srv.URL, "http://") + "/acme")
	signer := signing.Keyed(newKeypair(t), "")
	if _, _, err := svc.writeDeclaration(t.Context(), signer, st, "", delivery.SettingsDeclaration{Values: "a: 1\n"}); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	if _, _, err := svc.writeDeclaration(t.Context(), signer, st, "", delivery.SettingsDeclaration{Values: "a: 2\n"}); err == nil || !strings.Contains(err.Error(), "reading") {
		t.Fatalf("an unresolvable newest: %v", err)
	}
}

// TestAvailabilityReadsThePlatformMap: availability is the platform map the
// caller read, else the one published under the caller's registry; with no
// registry, none published or a registry that cannot be read it is
// unknown, never "offers none".
func TestAvailabilityReadsThePlatformMap(t *testing.T) {
	e := newSettingsEnv(t)
	ctx := t.Context()
	if _, err := e.svc.availability(ctx); !errors.Is(err, errNoPlatformMap) {
		t.Fatalf("no registry: %v", err)
	}
	at := WithBlockCaller(ctx, BlockCaller{Declare: DeclareRequest{Registry: e.registry}})
	if _, err := e.svc.availability(at); err == nil || !strings.Contains(err.Error(), "no platform map is published under") {
		t.Fatalf("none published: %v", err)
	}
	m := "environments: [{name: dev, offerings: [postgresql]}]\nladders: [{name: web, path: [dev]}]\n"
	if _, _, err := e.svc.writeDeclaration(ctx, signing.Keyed(newKeypair(t), ""), ladderStore(e.registry), "", delivery.SettingsDeclaration{Values: m}); err != nil {
		t.Fatal(err)
	}
	if av, err := e.svc.availability(at); err != nil || len(av["web"]) != 1 || av["web"][0].Offerings[0] != "postgresql" {
		t.Fatalf("published: %+v %v", av, err)
	}
	read := WithBlockCaller(ctx, BlockCaller{Map: &block.PlatformMap{Ladders: []block.MapLadder{{Name: "data", Path: []string{"dev"}}}}})
	if av, err := e.svc.availability(read); err != nil || !av["data"][0].Unlisted {
		t.Fatalf("the map the caller read: %+v %v", av, err)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if _, err := e.svc.availability(at); codeOf(err) != refusal.RegistryUnreadable {
		t.Fatalf("an unreadable registry: %v", err)
	}
}
