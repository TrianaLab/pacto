package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestLevelChangeSaysWhatTheNextLevelAddsAndTheLowerStops: raising names
// what each level above starts doing with its RBAC, lowering what stops,
// and keeping the level (or naming none of the scale) is no change.
func TestLevelChangeSaysWhatTheNextLevelAddsAndTheLowerStops(t *testing.T) {
	up := levelChange(map[string]any{"profile": "observe"}, map[string]any{"profile": "platform"})
	if up == nil || up.From != "observe" || up.To != "platform" || len(up.Adds) != 2 || len(up.Stops) != 0 ||
		!strings.HasPrefix(up.Adds[0], "govern: ") || !strings.Contains(up.Adds[1], "RBAC: the delivery ClusterRoles") {
		t.Fatalf("%+v", up)
	}
	down := levelChange(map[string]any{"profile": "platform"}, map[string]any{})
	if down == nil || down.To != "govern" || len(down.Stops) != 1 || !strings.HasPrefix(down.Stops[0], "platform: ") {
		t.Fatalf("%+v", down)
	}
	if lc := levelChange(map[string]any{}, map[string]any{"profile": "govern"}); lc != nil {
		t.Fatalf("same level: %+v", lc)
	}
	if lc := levelChange(map[string]any{"profile": "hardened"}, map[string]any{"profile": "govern"}); lc != nil {
		t.Fatalf("no level of the scale: %+v", lc)
	}
}

// TestLoweringTheLevelHandsObjectsOverFirst: a lowering refuses BlockInUse
// naming what Pacto still manages, and also when that cannot be read (no
// inventory, a read error, a partial page); nothing managed lowers, and a
// raise never asks.
func TestLoweringTheLevelHandsObjectsOverFirst(t *testing.T) {
	down := levelChange(map[string]any{"profile": "platform"}, map[string]any{"profile": "observe"})
	at := func(read func(context.Context) (block.TouchedPage, error)) *refusal.Refusal {
		return handOver(WithBlockCaller(t.Context(), BlockCaller{Managed: read}), down)
	}
	page := func(p block.TouchedPage, err error) func(context.Context) (block.TouchedPage, error) {
		return func(context.Context) (block.TouchedPage, error) { return p, err }
	}
	objs := make([]block.TouchedObject, 12)
	for i := range objs {
		objs[i] = block.TouchedObject{GVK: block.GVK{Kind: "OCIRepository"}, Namespace: "payments", Name: "pay-" + string(rune('a'+i)), Relation: block.RelationManaged}
	}
	for want, read := range map[string]func(context.Context) (block.TouchedPage, error){
		"no inventory":                 nil,
		"could not be read (down)":     page(block.TouchedPage{}, errors.New("down")),
		"cut short":                    page(block.TouchedPage{Partial: "cut short"}, nil),
		"OCIRepository payments/pay-a": page(block.TouchedPage{Objects: objs}, nil),
		"2 more: hand each over":       page(block.TouchedPage{Objects: objs}, nil),
	} {
		if r := at(read); r == nil || r.Code != refusal.BlockInUse || r.Path != "profile" || !strings.Contains(r.Message, want) {
			t.Errorf("%s: %+v", want, r)
		}
	}
	if r := at(page(block.TouchedPage{}, nil)); r != nil {
		t.Fatalf("nothing managed: %+v", r)
	}
	if r := handOver(t.Context(), levelChange(map[string]any{"profile": "observe"}, map[string]any{"profile": "govern"})); r != nil {
		t.Fatalf("a raise: %+v", r)
	}
	if r := at(page(block.TouchedPage{Objects: objs[:1], Next: "1"}, nil)); r == nil || !strings.Contains(r.Message, "pay-a, 1 more:") {
		t.Fatalf("a next page: %+v", r)
	}
}

// TestSettingsPlanLoweringTheLevel: against the published declaration, a
// settings plan that lowers the profile says what stops and refuses until
// what Pacto manages is handed over; one with no declaration to diff
// against names no level change, since where it moves from is unknown.
func TestSettingsPlanLoweringTheLevel(t *testing.T) {
	e := newSettingsEnv(t)
	if _, _, err := e.publish(t, e.person, block.Approval{}, settingsValues(map[string]any{"profile": "platform"})); err != nil {
		t.Fatal(err)
	}
	plan := func(bc BlockCaller, v map[string]any) (block.Plan, error) {
		return e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), bc), block.Change{Kind: block.KindSettings, Registry: e.registry, Edit: &block.Edit{Values: v}})
	}
	if _, err := plan(e.person, map[string]any{"profile": "observe"}); !strings.Contains(fmtErr(err), "BlockInUse") || !strings.Contains(fmtErr(err), "not lowered to observe") {
		t.Fatalf("%v", err)
	}
	bc := e.person
	bc.Managed = func(context.Context) (block.TouchedPage, error) { return block.TouchedPage{}, nil }
	if p, err := plan(bc, map[string]any{"profile": "observe"}); err != nil || len(p.Detail.(DocumentPlan).Level.Stops) != 2 {
		t.Fatalf("nothing managed: %v %+v", err, p.Detail)
	}
	none := *e
	none.registry = strings.TrimSuffix(e.registry, "/acme") + "/empty"
	pn, err := none.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), e.person), block.Change{Kind: block.KindSettings, Registry: none.registry,
		Edit: &block.Edit{Values: map[string]any{"profile": "observe"}}})
	if err != nil || len(pn.Refusals) != 0 || pn.Detail.(DocumentPlan).Level != nil {
		t.Fatalf("no declaration: %v %+v %+v", err, pn.Refusals, pn.Detail)
	}
}

// fmtErr is err's code and message, "" for none.
func fmtErr(err error) string {
	if r, ok := refusal.As(err); ok {
		return string(r.Code) + ": " + r.Message
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// TestLoweringWithOrphanConfirmedByAPerson: with --orphan a lowering is not
// refused; the plan lists what is left unmanaged (and what could not be
// listed), needs a person, and its intent digest differs from one that
// orphans nothing.
func TestLoweringWithOrphanConfirmedByAPerson(t *testing.T) {
	down := func() *LevelChange {
		return levelChange(map[string]any{"profile": "platform"}, map[string]any{"profile": "govern"})
	}
	orphan := BlockCaller{Declare: DeclareRequest{Orphan: true}, Managed: func(context.Context) (block.TouchedPage, error) {
		return block.TouchedPage{Objects: []block.TouchedObject{{GVK: block.GVK{Kind: "HelmRelease"}, Namespace: "team", Name: "web"}}, Partial: "composites unlisted"}, nil
	}}
	lc := down()
	if r := handOver(WithBlockCaller(t.Context(), orphan), lc); r != nil || strings.Join(lc.Orphans, ";") != "HelmRelease team/web;unknown: composites unlisted" {
		t.Fatalf("%+v %+v", r, lc)
	}
	if lc := down(); handOver(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Orphan: true}}), lc) != nil || lc.Orphans[0] != "unknown: no inventory of what Pacto manages was read" {
		t.Fatalf("no inventory: %+v", lc)
	}

	e := newSettingsEnv(t)
	if _, _, err := e.publish(t, e.person, block.Approval{}, settingsValues(map[string]any{"profile": "platform"})); err != nil {
		t.Fatal(err)
	}
	plan := func(bc BlockCaller) (block.Plan, error) {
		return e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), bc), block.Change{Kind: block.KindSettings, Registry: e.registry,
			Edit: &block.Edit{Values: map[string]any{"profile": "govern"}}})
	}
	bc := e.person
	bc.Managed, bc.Declare.Orphan = orphan.Managed, true
	p, err := plan(bc)
	if err != nil || !slices.Contains(p.NeedsPerson, refusal.DestructiveNeedsPerson) || len(p.Detail.(DocumentPlan).Level.Orphans) != 2 {
		t.Fatalf("%v %+v %+v", err, p.NeedsPerson, p.Detail)
	}
	bc.Managed, bc.Declare.Orphan = func(context.Context) (block.TouchedPage, error) { return block.TouchedPage{}, nil }, false
	if clean, err := plan(bc); err != nil || clean.IntentDigest == p.IntentDigest || slices.Contains(clean.NeedsPerson, refusal.DestructiveNeedsPerson) {
		t.Fatalf("nothing to orphan: %v %+v", err, clean)
	}
}
