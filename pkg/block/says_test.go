package block

import (
	"reflect"
	"testing"
)

// TestPlanSaysWhatItDoes: a new service's plan says it creates the service
// with its owner and no workload, each configuration it adds with the
// offering it claims, what each head uses and the golden path it offers;
// a plan of a published service says only what it adds, and a plan of
// another kind says nothing.
func TestPlanSaysWhatItDoes(t *testing.T) {
	cfgs := "  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/head:1.0.0@sha256:h', values: {storage: telemetry}}\n" +
		"  - {name: telemetry, required: true, ref: 'oci://reg.io/acme/bucket:1.0.0@sha256:b'}\n"
	plan := func(reg *fakeRegistry, svc string) Plan {
		decl := "pactoVersion: \"2.6\"\nservice: {name: s, version: 1.0.0, " + svc + "}\nconfigurations:\n" + cfgs
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
		p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "s", Registry: "reg.io/acme"})
		return p
	}
	want := []string{"Create s, owned by payments, a service that runs no workload", "Add lgtm, a head, with the values it sets", "Add telemetry, a bucket",
		"lgtm uses telemetry", "Offer s to teams: a new service starts from it as a golden path"}
	if got := plan(slotRegistry(), "owner: {team: payments}, template: {}"); !reflect.DeepEqual(got.Says, want) {
		t.Fatalf("%q", got.Says)
	}
	if got := plan(slotRegistry(), "template: {}"); len(got.Says) == 0 || got.Says[0] != "Create s, a service that runs no workload" {
		t.Fatalf("no owner: %q", got.Says)
	}
	// published with lgtm and the template already: the plan adds telemetry alone
	head := "pactoVersion: \"2.6\"\nservice: {name: s, version: 0.9.0, template: {}}\nconfigurations:\n  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/head:1.0.0@sha256:h'}\n"
	reg := slotRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/s", Digest: "sha256:s"}, Kind: KindService, Name: "s", Files: map[string][]byte{"pacto.yaml": []byte(head)}})
	if got := plan(reg, "template: {}"); !reflect.DeepEqual(got.Says, []string{"Add telemetry, a bucket", "lgtm uses telemetry"}) {
		t.Fatalf("published: %q", got.Says)
	}
	off := Plan{Kind: KindOffering}
	NewKernel(Options{}).planSays(t.Context(), &off)
	if off.Says != nil {
		t.Fatalf("offering: %q", off.Says)
	}
}
