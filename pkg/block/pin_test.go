package block

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// unpinnedConsumer consumes the postgresql offering by tag (database),
// pinned (pinned), locally (local) and a service that is no offering
// (config), with a dependency on each repository.
func unpinnedConsumer() (*contract.Contract, validation.ConfigRefs) {
	pg := &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql"}}
	c := &contract.Contract{
		Configurations: []contract.Configuration{
			{Name: "database", Ref: "oci://reg.io/acme/postgresql:1.0.0"},
			{Name: "pinned", Ref: "oci://reg.io/acme/redis:7.0.0@sha256:r"},
			{Name: "local", Ref: "../pg"},
			{Name: "config", Ref: "oci://reg.io/acme/shared:1.0.0"},
			{Name: "unresolved", Ref: "oci://reg.io/acme/gone:1.0.0"},
		},
		Dependencies: []contract.Dependency{
			{Name: "postgresql", Ref: "oci://reg.io/acme/postgresql", Compatibility: "^1.0.0"},
			{Name: "postgresql-pinned", Ref: "oci://reg.io/acme/postgresql:1.0.0@sha256:p", Compatibility: "^1.0.0"},
			{Name: "redis", Ref: "oci://reg.io/acme/redis", Compatibility: "^7.0.0"},
			{Name: "shared", Ref: "oci://reg.io/acme/shared", Compatibility: "^1.0.0"},
			{Name: "byname"},
		},
	}
	redis := &contract.Contract{Service: contract.Service{Name: "redis", Offering: "redis"}}
	refs := validation.ConfigRefs{"database": {Offering: pg}, "pinned": {Offering: redis}, "local": {Offering: pg},
		"config": {Provider: &contract.Contract{}}}
	return c, refs
}

func TestUnpinnedRefErrorUnderIdp(t *testing.T) {
	c, refs := unpinnedConsumer()
	found, refused := UnpinnedOfferings(c, refs, Facts{Profile: ProfilePlatform})
	var at []string
	for _, r := range found {
		if r.Code != refusal.OfferingRefNotPinned {
			t.Fatal(r)
		}
		at = append(at, r.Path)
	}
	if !refused || !slices.Equal(at, []string{"configurations[0].ref", "dependencies[0].ref", "dependencies[2].ref"}) {
		t.Fatalf("%v %v", refused, found)
	}
	if found[0].Message != "Configuration database names offering postgresql by oci://reg.io/acme/postgresql:1.0.0, which pins no digest." ||
		found[1].Message != "Dependency postgresql names offering postgresql by oci://reg.io/acme/postgresql, which pins no digest." {
		t.Fatal(found)
	}
}

func TestUnpinnedRefWarningElsewhere(t *testing.T) {
	c, refs := unpinnedConsumer()
	for _, profile := range []string{"", "hardened"} {
		if found, refused := UnpinnedOfferings(c, refs, Facts{Profile: profile}); refused || len(found) != 3 {
			t.Fatalf("%q: %v %v", profile, refused, found)
		}
	}
}

// TestKernelKeepsPlannerPersonCodes: the codes a planner says need a
// person join the kind's own.
func TestKernelKeepsPlannerPersonCodes(t *testing.T) {
	k := NewKernel(Options{Planners: map[Kind]Planner{KindGoldenPath: heldPlanner{}}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindGoldenPath, Name: "invoices"})
	if err == nil || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.BlockSignatureUnverified}) || p.IntentDigest != "" {
		t.Fatalf("%+v %v", p, err)
	}
}

// heldPlanner holds every plan for a person.
type heldPlanner struct{}

func (heldPlanner) Plan(context.Context, Change) (Plan, error) {
	r := refusal.New(refusal.BlockSignatureUnverified, "golden path", "held")
	return Plan{NeedsPerson: []refusal.Code{r.Code}, Refusals: []refusal.Refusal{*r}}, r
}

func (heldPlanner) Publish(context.Context, Plan, Approval) (Ref, error) { return Ref{}, nil }

// TestProfileError: the chart's profiles, alone or comma separated, and
// none read are accepted; any other name is refused with the accepted ones.
func TestProfileError(t *testing.T) {
	for _, ok := range []string{"", "platform", "govern", "observe", "platform,namespace"} {
		if why := ProfileError(ok); why != "" {
			t.Errorf("%q: %s", ok, why)
		}
	}
	for _, bad := range []string{"Platform", "idp", "default", "hardened", "platform,ipd", "platform,"} {
		if why := ProfileError(bad); why == "" {
			t.Errorf("%q accepted", bad)
		}
	}
	for old, want := range map[string]string{"idp": "now platform", "default": "now govern", "hardened": "now scope namespace"} {
		if why := ProfileError(old); !strings.Contains(why, want) {
			t.Errorf("%s names no new spelling: %s", old, why)
		}
	}
}

// TestUnpinnedEditRefs: a registry reference an edit writes into a block
// with no digest is BlockRefNotPinned at its edit path on every kind; a
// pinned one, a service's (its profile rule) and an offering's adapters
// (the binding's check) are not (unified audit U50).
func TestUnpinnedEditRefs(t *testing.T) {
	gp := Change{Kind: KindGoldenPath, Edit: &Edit{Set: map[string]any{
		"dependencies.cache": map[string]any{"ref": "oci://r/acme/cache:2.1.0", "compatibility": "^2.0.0"},
		"dependencies.db":    map[string]any{"ref": "oci://r/acme/postgresql:1.2.0@sha256:ab"},
		"list":               []any{"oci://r/x:1"},
	}}}
	got := UnpinnedEditRefs(gp)
	if len(got) != 2 || got[0].Path != "edit.dependencies.cache" || got[0].Code != refusal.BlockRefNotPinned || got[1].Path != "edit.list" {
		t.Fatalf("%+v", got)
	}
	for _, c := range []Change{{Kind: KindService, Edit: gp.Edit}, {Kind: KindOffering, Edit: &Edit{Set: map[string]any{"adapter": "oci://r/a:1", "implements": "oci://r/i:1"}}}, {Kind: KindGoldenPath}} {
		if got := UnpinnedEditRefs(c); got != nil {
			t.Errorf("%s: %+v", c.Kind, got)
		}
	}
}
