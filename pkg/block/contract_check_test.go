package block

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// newServiceFrom is a new service a golden path started, with or without
// the digest its origin needs.
func newServiceFrom(origin string) string {
	return "pactoVersion: \"2.6\"\nservice: {name: notify, version: 0.1.0, owner: {team: payments}, origin: {" + origin + "}}\n"
}

// TestPlanRefusesAnInvalidContract: the review runs the validation the fleet
// runs on a published revision, so a draft the fleet would mark invalid is
// refused ContractInvalid at its path, with the next step; a valid one, a
// kind no contract describes and declarations that are no contract plan.
func TestPlanRefusesAnInvalidContract(t *testing.T) {
	ref := `ref: "oci://reg.io/acme/http-service:1.0.0"`
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: newServiceFrom(ref)}}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "notify"})
	r, _ := refusal.As(err)
	if r == nil || r.Code != refusal.ContractInvalid || r.Path != "service.origin" || len(p.Refusals) != 1 ||
		!strings.Contains(r.Message, "digest") || !strings.HasSuffix(r.Message, "fix service.origin and plan again.") {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	pinned := ref + `, digest: "sha256:` + strings.Repeat("0", 64) + `"`
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: newServiceFrom(pinned)}}})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "notify"}); err != nil || len(p.Refusals) != 0 {
		t.Fatalf("a valid contract: %+v %v", p.Refusals, err)
	}
	if out := k.contractRefusals(t.Context(), specOf(KindLadder), Plan{Declarations: []byte(newServiceFrom(ref))}); out != nil {
		t.Fatalf("a ladder is no contract: %v", out)
	}
	if out := k.contractRefusals(t.Context(), specOf(KindService), Plan{Kind: KindService, Declarations: []byte(`{"accepted": [1]}`)}); out != nil {
		t.Fatalf("an acceptance record is another engine's to check: %v", out)
	}
}

// filesPlanner plans a service whose whole bundle is files.
type filesPlanner struct{ files map[string][]byte }

func (f filesPlanner) Plan(context.Context, Change) (Plan, error) {
	return Plan{Declarations: f.files["pacto.yaml"], Files: f.files, IntentDigest: "sha256:intent"}, nil
}

func (filesPlanner) Publish(context.Context, Plan, Approval) (Ref, error) { return Ref{}, nil }

// TestPlanRunsTheFleetsFullValidation (cold test 11 B2): a plan that carries
// its whole bundle runs the validation the fleet records on a published
// revision, its configuration refs resolved through the kernel's registry:
// an environment that sets a field the offering sets once in the contract is
// refused TierNotTunable at the environment, before the publish, where the
// status would call it invalid after the delivery; set once, it plans.
func TestPlanRunsTheFleetsFullValidation(t *testing.T) {
	const off = "reg.io/acme/route"
	schema := `{"type":"object","properties":{"host":{"type":"string","x-pacto-tier":"contract"},"path":{"type":"string","x-pacto-tier":"tunable"}}}`
	offering := Block{Ref: Ref{Repo: off, Version: "1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)}, Files: map[string][]byte{
		"pacto.yaml":                             []byte("pactoVersion: \"2.6\"\nservice: {name: route, version: 1.0.0, offering: route, owner: {team: platform}}\nconfigurations:\n  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}\n"),
		"configuration/provisioning.schema.json": []byte(schema)}}
	ref := "oci://" + off + ":1.0.0@" + offering.Ref.Digest
	svc := func(env string) map[string][]byte {
		return map[string][]byte{
			"pacto.yaml":             []byte("pactoVersion: \"2.6\"\nservice: {name: pay, version: 1.1.0, owner: {team: payments}}\nconfigurations:\n  - {name: web, ref: \"" + ref + "\", required: true, values: {host: pay.apps.example.io}}\nenvironments:\n  - {name: prod, file: environments/prod.yaml}\n"),
			"environments/prod.yaml": []byte(env)}
	}
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(offering), Planners: map[Kind]Planner{KindService: filesPlanner{svc("web:\n  host: pay.prod.apps.example.io\n")}}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "pay"})
	r, _ := refusal.As(err)
	if r == nil || r.Code != refusal.TierNotTunable || !strings.HasPrefix(r.Path, "environments[0]") || !strings.Contains(r.Message, "web.host") || len(p.Refusals) != 1 {
		t.Fatalf("an environment setting a field set once: %+v %v", p.Refusals, err)
	}
	k = NewKernel(Options{Registry: (&fakeRegistry{}).add(offering), Planners: map[Kind]Planner{KindService: filesPlanner{svc("web:\n  path: /in\n")}}})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "pay"}); err != nil || len(p.Refusals) != 0 {
		t.Fatalf("a tunable field per environment plans: %+v %v", p.Refusals, err)
	}
	// a ref the registry cannot read, or reads as no contract, resolves to nothing
	if _, err := (kernelBundles{NewKernel(Options{Registry: &fakeRegistry{}})}).ResolveBundle(t.Context(), ref); err == nil {
		t.Fatal("an unknown block resolves")
	}
	broken := offering
	broken.Files = map[string][]byte{"pacto.yaml": []byte("{")}
	if _, err := (kernelBundles{NewKernel(Options{Registry: (&fakeRegistry{}).add(broken)})}).ResolveBundle(t.Context(), ref); err == nil {
		t.Fatal("a block that is no contract resolves")
	}
}
