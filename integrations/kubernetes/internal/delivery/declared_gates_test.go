package delivery

import (
	"context"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
)

// signedGate is values signed keyless by ana@acme.com as a gate block.
func signedGate(t *testing.T, ss *sigtest.Sigstore, values map[string]any, agent bool) []byte {
	t.Helper()
	signer, err := signing.Keyless(ss.Fulcio, ss.TSA, "", func(context.Context) (string, error) { return sigtest.Token("ana@acme.com", personIssuer), nil }, ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := yaml.Marshal(values)
	b, err := delivery.SignSettings(t.Context(), signer, delivery.SettingsDeclaration{Values: string(doc), Kind: string(block.KindPolicy), Agent: agent})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestDeclaredGateHoldsAPromote: the promoter plans the approval gate the
// staging>prod step lists, holds the promote for its approvers and keeps
// the verdict, cited by the block, in the operation's verdicts the
// signed record carries.
func TestDeclaredGateHoldsAPromote(t *testing.T) {
	ss := sigtest.New(t)
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}, {Name: "prod"}},
		Ladders: []block.MapLadder{{Name: "default", Path: []string{"staging", "prod"}, Gates: map[string][]string{"staging>prod": {"prod-approval"}}}}}
	approval := signedGate(t, ss, map[string]any{"type": "approval", "approvers": []string{"platform"}}, false)
	e := baseEnv(t, nil)
	e.op.Environments = &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss),
		Platform: func(context.Context) ([]byte, string, error) {
			return signedMap(t, ss, m, string(block.KindLadder), false), "sha256:m", nil
		},
		Gate: func(context.Context, string) ([]byte, string, error) {
			return approval, "reg/pacto-gates@sha256:a", nil
		}}
	e.create(bind(opObj("p1", delivery.TypePromote, dA, dB, bot), e.getStage()))
	o := e.drive("p1")
	v := verdictOf(o.Status.Verdicts, "prod-approval")
	if o.Status.Phase != delivery.PhaseHeld || v.Citation["block"] != "reg/pacto-gates@sha256:a" || !slices.Contains(o.Status.Plan.Floor.Owners, "platform") {
		t.Fatalf("%s %+v %+v", o.Status.Phase, o.Status.Verdicts, o.Status.Plan)
	}
	// A runtime gate reads pacto.runtime on the upstream Stage, none without one.
	s := e.getStage()
	if v := e.op.upstreamRuntime(t.Context(), s, dB); v != nil {
		t.Fatalf("no upstream Stage, no runtime verdict: %+v", v)
	}
	s.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: "gone"}
	if v := e.op.upstreamRuntime(t.Context(), s, dB); v != nil {
		t.Fatalf("an unread upstream Stage, no runtime verdict: %+v", v)
	}
	s.Spec.Candidates.UpstreamStage.Name = s.Name
	if v := e.op.upstreamRuntime(t.Context(), s, dA); v == nil || v.Gate != delivery.GateRuntime {
		t.Fatalf("the upstream Stage's runtime verdict: %+v", v)
	}
}

// TestDeclaredGateVerdictIsAReferrer: a promote into production on the
// web ladder plans the gate blocks its staging>production step lists,
// each read from its signed declaration and cited repo@digest; a block
// not published or published by an agent is Unknown, never missing; a
// step listing none, a service on another ladder and no map plan none,
// and an unread map is one Unknown gate.
// wantProductionGates: the approval block reads from its signed
// declaration and cites repo@digest; the missing and agent-published blocks
// are Unknown.
func wantProductionGates(t *testing.T, gs []delivery.DeclaredGate) {
	t.Helper()
	if len(gs) != 3 || gs[0].Unread != "" || gs[0].Ref != "reg/pacto-gates@sha256:a" || gs[0].Values["type"] != "approval" ||
		!strings.Contains(gs[1].Unread, "none is published") || !strings.Contains(gs[2].Unread, "published by an agent") {
		t.Fatalf("%+v", gs)
	}
}

func TestDeclaredGateVerdictIsAReferrer(t *testing.T) {
	ss := sigtest.New(t)
	m := twoLadders
	m.Ladders = []block.MapLadder{{Name: "web", Path: []string{"dev", "staging", "production"},
		Gates: map[string][]string{"staging>production": {"prod-approval", "missing", "by-agent"}}}, m.Ladders[1]}
	approval := signedGate(t, ss, map[string]any{"type": "approval", "approvers": []string{"platform"}}, false)
	byAgent := signedGate(t, ss, map[string]any{"type": "impact"}, true)
	r := &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss),
		Platform: func(context.Context) ([]byte, string, error) {
			return signedMap(t, ss, m, string(block.KindLadder), false), "sha256:m", nil
		},
		Gate: func(_ context.Context, name string) ([]byte, string, error) {
			switch name {
			case "prod-approval":
				return approval, "reg/pacto-gates@sha256:a", nil
			case "by-agent":
				return byAgent, "reg/pacto-gates@sha256:b", nil
			}
			return nil, "", nil
		}}
	prod := &dv1.Stage{}
	prod.Spec.Environment = "production"
	shop := &contract.Contract{Service: contract.Service{Name: "cart", Domain: "shop"}}
	wantProductionGates(t, r.declaredGates(t.Context(), prod, shop))
	dev := &dv1.Stage{}
	dev.Spec.Environment = "dev"
	data := &contract.Contract{Service: contract.Service{Name: "etl", Domain: "data"}}
	if gs := r.declaredGates(t.Context(), dev, shop); gs != nil {
		t.Fatalf("the first step has no upstream gates: %+v", gs)
	}
	if gs := r.declaredGates(t.Context(), prod, data); gs != nil {
		t.Fatalf("the data ladder lists no gates: %+v", gs)
	}
	if gs := r.declaredGates(t.Context(), prod, nil); len(gs) != 1 || gs[0].Name != gatePlatformMap {
		t.Fatalf("an unread contract leaves the ladder unknown: %+v", gs)
	}
	r.Platform = func(context.Context) ([]byte, string, error) { return []byte("x"), "sha256:x", nil }
	if gs := r.declaredGates(t.Context(), prod, shop); len(gs) != 1 || gs[0].Name != gatePlatformMap || gs[0].Unread == "" {
		t.Fatalf("an unread map is an Unknown gate: %+v", gs)
	}
	r.Platform = nil
	if gs := r.declaredGates(t.Context(), prod, shop); gs != nil {
		t.Fatalf("no map, no declared gates: %+v", gs)
	}
	if gs := (*EnvironmentReconciler)(nil).declaredGates(t.Context(), prod, shop); gs != nil {
		t.Fatal(gs)
	}
	if g := (&EnvironmentReconciler{}).gateBlock(t.Context(), "x"); !strings.Contains(g.Unread, "no registry") {
		t.Fatal(g)
	}
}

// TestDeclaredRuntimeGateReadsTheUpstreamStage: a runtime gate block is
// judged by pacto.runtime on the Stage the version comes from, in the
// promoted Stage's namespace when the reference names none; an upstream
// Stage whose contract check cannot run judges nothing, and a gate block
// that does not verify is Unknown.
func TestDeclaredRuntimeGateReadsTheUpstreamStage(t *testing.T) {
	ss := sigtest.New(t)
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging"}, {Name: "prod"}},
		Ladders: []block.MapLadder{{Name: "default", Path: []string{"staging", "prod"}, Gates: map[string][]string{"staging>prod": {"runs", "broken"}}}}}
	runtime := signedGate(t, ss, map[string]any{"type": "runtime"}, false)
	e := baseEnv(t, nil)
	e.op.Environments = &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss),
		Platform: func(context.Context) ([]byte, string, error) {
			return signedMap(t, ss, m, string(block.KindLadder), false), "sha256:m", nil
		},
		Gate: func(_ context.Context, name string) ([]byte, string, error) {
			if name == "broken" {
				return []byte("x"), "reg/pacto-gates@sha256:x", nil
			}
			return runtime, "reg/pacto-gates@sha256:r", nil
		}}
	s := e.getStage()
	s.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: s.Name}
	gs := e.op.declaredGates(t.Context(), s, delivery.Revision{Bundle: &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "payments"}}}, Digest: dA})
	if len(gs) != 2 || gs[0].Judged == nil || gs[0].Judged.Gate != delivery.GateRuntime || !strings.Contains(gs[1].Unread, "does not verify") || gs[1].Judged != nil {
		t.Fatalf("%+v", gs)
	}
	up := e.getStage().DeepCopy()
	up.Name, up.ResourceVersion, up.Spec.ApplyRef.Name = "up", "", "missing"
	e.create(up)
	s.Spec.Candidates.UpstreamStage = &delivery.StageRef{Name: "up"}
	if v := e.op.upstreamRuntime(t.Context(), s, dA); v != nil {
		t.Fatalf("an upstream Stage whose check cannot run: %+v", v)
	}
}

// TestInterfacesReadTheVerifiedMap: the promoter resolves interface
// references through the platform map it verifies, and an unverified map
// reads none and says why.
func TestInterfacesReadTheVerifiedMap(t *testing.T) {
	ss := sigtest.New(t)
	m := block.PlatformMap{Environments: []block.MapEnvironment{{Name: "staging", Interfaces: map[string]string{"postgresql": "postgresql-shared"}}}}
	r := &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss), Registry: "reg.example",
		Platform: func(context.Context) ([]byte, string, error) {
			return signedMap(t, ss, m, string(block.KindLadder), false), "sha256:m", nil
		}}
	if got := r.Interfaces(t.Context(), nil); got.Map == nil || got.Map.Environments[0].Interfaces["postgresql"] != "postgresql-shared" || got.Newest == nil || got.Resolve == nil {
		t.Fatalf("%+v", got)
	}
	r = &EnvironmentReconciler{Policy: withSigners(delivery.ClassPolicy{}, ss),
		Platform: func(context.Context) ([]byte, string, error) { return []byte("x"), "sha256:x", nil }}
	if got := r.Interfaces(t.Context(), nil); got.Map != nil || !strings.Contains(got.Why, "does not verify") {
		t.Fatalf("%+v", got)
	}
}
