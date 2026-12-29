package block

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestPlanGroupsPartsByHead: a service plan names the ten parts of its
// head, sorted, under the head.
func TestPlanGroupsPartsByHead(t *testing.T) {
	p, err := planRetire(t, "", stackDecl(true, ""), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Parts, map[string][]string{"lgtm": stackParts}) {
		t.Fatalf("%v", p.Parts)
	}
}

// slotRegistry holds a head interface requiring a bucket at storage (and
// optionally a database), a bucket offering at reg.io/acme/bucket and a
// part offering.
func slotRegistry() *fakeRegistry {
	params := schemax.Doc{"required": []any{"storage"}, "properties": map[string]any{
		"storage":  map[string]any{schemax.DependencyKeyword: "bucket"},
		"database": map[string]any{schemax.DependencyKeyword: "postgresql"}}}
	return (&fakeRegistry{}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/head", Digest: "sha256:h"}, Kind: KindOffering, Name: "head", Params: params}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/bucket", Version: "1.0.0", Digest: "sha256:b"}, Kind: KindOffering, Name: "bucket"})
}

// slotPlan plans service s declaring configurations cfgs over reg.
func slotPlan(t *testing.T, reg *fakeRegistry, cfgs string) Plan {
	t.Helper()
	decl := "pactoVersion: \"2.6\"\nservice: {name: s, version: 1.0.0}\nconfigurations:\n" + cfgs
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "s", Registry: "reg.io/acme"})
	return p
}

// TestEmptySlotNamesTheCallThatFillsIt: a required need left unset is an
// empty slot whose next adds a configuration of the offering at the
// registry's newest version and sets the need; an optional one is none.
func TestEmptySlotNamesTheCallThatFillsIt(t *testing.T) {
	p := slotPlan(t, slotRegistry(), "  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/head:1.0.0@sha256:h', values: {x: 1}}\n")
	want := []EmptySlot{{Configuration: "lgtm", Path: "storage", Needs: "bucket",
		Next: &refusal.Call{AddConfigurationRefs: "bucket=oci://reg.io/acme/bucket:1.0.0@sha256:b", Set: "lgtm.storage=bucket"}}}
	if !reflect.DeepEqual(p.Slots, want) {
		t.Fatalf("%+v", p.Slots)
	}
}

// TestEmptySlotUsesAnUnneededSibling: a sibling of the needed offering
// nothing needs yet fills the slot by a set alone; a taken name and an
// offering the registry lacks name another configuration and a
// placeholder ref.
func TestEmptySlotUsesAnUnneededSibling(t *testing.T) {
	head := "  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/head:1.0.0@sha256:h', values: {x: 1}}\n"
	p := slotPlan(t, slotRegistry(), head+"  - {name: telemetry, required: true, ref: 'oci://reg.io/acme/bucket:1.0.0@sha256:b'}\n")
	if len(p.Slots) != 1 || !reflect.DeepEqual(*p.Slots[0].Next, refusal.Call{Set: "lgtm.storage=telemetry"}) {
		t.Fatalf("%+v", p.Slots)
	}
	reg := slotRegistry()
	delete(reg.blocks, "reg.io/acme/bucket@sha256:b")
	reg.order = reg.order[:1]
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/other", Digest: "sha256:o"}, Kind: KindOffering, Name: "other"})
	p = slotPlan(t, reg, head+"  - {name: bucket, required: true, ref: 'oci://reg.io/acme/other:1.0.0@sha256:o'}\n")
	if len(p.Slots) != 1 || !reflect.DeepEqual(*p.Slots[0].Next, refusal.Call{AddConfigurationRefs: "lgtm-storage=<bucket ref>", Set: "lgtm.storage=lgtm-storage"}) {
		t.Fatalf("%+v", p.Slots)
	}
	off := Plan{Kind: KindOffering}
	NewKernel(Options{}).planSlots(t.Context(), &off)
	if off.Parts != nil || off.Slots != nil {
		t.Fatalf("an offering plan: %+v", off)
	}
	if got := NewKernel(Options{}).offeringRef(t.Context(), "reg.io/acme", "bucket"); got != "<bucket ref>" {
		t.Fatal(got)
	}
}

// TestSummary: an offering's summary is its needs, the serves of the
// interface it implements and the rows they read as; an interface serves
// its own; an unparsed bundle and a service with neither serve nothing.
func TestSummary(t *testing.T) {
	reg := slotRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/telemetry-store", Digest: "sha256:obs"}, Kind: KindInterface, Files: map[string][]byte{"pacto.yaml": []byte(obsIface)}})
	k := NewKernel(Options{Registry: reg})
	serves := []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Allow: "ingest.allow"}}
	off := reg.blocks["reg.io/acme/head@sha256:h"]
	off.Files = map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: head, version: 1.0.0, implements: {ref: 'oci://reg.io/acme/telemetry-store:1.0.0@sha256:obs'}}\n")}
	sum := k.Summary(t.Context(), off)
	if !reflect.DeepEqual(sum.Needs, []Need{{Path: "database", Offering: "postgresql"}, {Path: "storage", Offering: "bucket", Required: true}}) || !reflect.DeepEqual(sum.Serves, serves) ||
		!reflect.DeepEqual(sum.Rows, []string{"Needs: a postgresql and a bucket", "Serves: otlp (to services you allow)"}) {
		t.Fatalf("%+v", sum)
	}
	if _, got := k.needsAndServes(t.Context(), reg.blocks["reg.io/acme/telemetry-store@sha256:obs"]); !reflect.DeepEqual(got, serves) {
		t.Fatalf("interface: %+v", got)
	}
	plain := Block{Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: p, version: 1.0.0}\n")}}
	if n, s := k.needsAndServes(t.Context(), plain); n != nil || s != nil {
		t.Fatalf("plain: %+v %+v", n, s)
	}
	if _, s := k.needsAndServes(t.Context(), Block{Files: map[string][]byte{"pacto.yaml": []byte(": [")}}); s != nil {
		t.Fatalf("unparsed: %+v", s)
	}
}

// TestUseNotAllowedCarriesTheAllowDraft: a refused use names the draft of
// the used service that admits the consumer: the same-environment entry,
// or the consumer's environment after @ for a use reaching another one; a
// consumer with no domain gets none.
func TestUseNotAllowedCarriesTheAllowDraft(t *testing.T) {
	for _, c := range []struct{ allow, backend, envs, set string }{
		{"payments/checkout@dev", "obs-x", "[{name: prod}]", "stack.ingest.allow+=payments/checkout"},
		{"payments/checkout", "obs-x@ops", "[{name: dev}]", "stack.ingest.allow+=payments/checkout@dev"},
	} {
		var r *refusal.Refusal
		if err := allowPlan(t, c.allow, c.backend, c.envs); !errors.As(err, &r) || r.Next == nil || r.Next.Draft != "service/obs-x" || r.Next.Set != c.set || r.Next.Service != "obs-x" || !strings.HasSuffix(c.set, "+="+r.Next.Entry) {
			t.Fatalf("%s: %v %+v", c.backend, err, r)
		}
		// the edit writes the configuration again with the entry appended, the list it held kept
		var e struct {
			Add []contract.Configuration `json:"add_configuration_refs"`
		}
		_ = json.Unmarshal([]byte(r.Next.Edit), &e)
		if len(e.Add) != 1 || e.Add[0].Name != "stack" {
			t.Fatalf("%s: edit %s", c.backend, r.Next.Edit)
		}
		if allow, _ := e.Add[0].Values["ingest"].(map[string]any)["allow"].([]any); len(allow) != 2 || allow[1] != r.Next.Entry {
			t.Fatalf("%s: allow %+v", c.backend, allow)
		}
	}
	decl := strings.Replace(checkoutService("obs-x"), ", domain: payments", "", 1)
	reg := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-x", Digest: "sha256:obs-x"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-x", "payments/checkout", "stack"))}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	var r *refusal.Refusal
	if _, err := k.PlanChange(context.Background(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"}); !errors.As(err, &r) || r.Next != nil {
		t.Fatalf("no domain: %v %+v", err, r)
	}
}
