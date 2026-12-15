package delivery

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/envoffering"
)

// TestProvisionIntentStagelessOnlyForEnvironment: an intent with no Stage
// verifies only when it provisions one environment as one change that
// produces a cluster.
func TestProvisionIntentStagelessOnlyForEnvironment(t *testing.T) {
	env := ProvisionChange{Action: ProvisionCreate, Configuration: "environment", Produces: envoffering.ProducesCluster}
	db := ProvisionChange{Action: ProvisionCreate, Configuration: "db"}
	intent := func(stage, environment string, cs ...ProvisionChange) ProvisionIntent {
		p := ProvisionIntent{Stage: stage, Environment: environment, PlanDigest: ProvisionPlanDigest(cs)}
		for _, c := range cs {
			p.Changes = append(p.Changes, ProvisionIntentChange{ProvisionChange: c})
		}
		return p
	}
	for name, tc := range map[string]struct {
		p  ProvisionIntent
		ok bool
	}{
		"environment":            {intent("", "pr-482", env), true},
		"stage":                  {intent("payments-prod", "production", db), true},
		"no environment":         {intent("", "", env), false},
		"not a cluster":          {intent("", "pr-482", db), false},
		"two changes":            {intent("", "pr-482", env, env), false},
		"stage keeps old intent": {intent("payments-prod", "production", env), true},
	} {
		if err := tc.p.Verify(); (err == nil) != tc.ok {
			t.Errorf("%s: Verify = %v, want ok %v", name, err, tc.ok)
		}
	}
}

func TestEnvironmentStream(t *testing.T) {
	if got := EnvironmentStream("uid/1", "pr 482"); got != "environments/uid%2F1/pr%20482" {
		t.Errorf("EnvironmentStream = %q", got)
	}
}

// TestEnvironmentCreated: creation facts come from the create, the offering
// and values from the newest change, and a delete leaves nothing.
func TestEnvironmentCreated(t *testing.T) {
	create := EnvironmentApplied{Action: ProvisionCreate, Lifetime: "temporary", Expires: later, Offering: "oci://reg/vcluster@sha256:a", OfferingDigest: "sha256:a", Values: `{"size":1}`}
	update := EnvironmentApplied{Action: ProvisionUpdate, Lifetime: "persistent", OfferingDigest: "sha256:b", Values: `{"size":2}`}
	del := EnvironmentApplied{Action: ProvisionDelete}
	if EnvironmentCreated(nil) != nil || EnvironmentCreated([]EnvironmentApplied{create, del}) != nil {
		t.Fatal("nothing created or deleted must read nil")
	}
	c := EnvironmentCreated([]EnvironmentApplied{create, update})
	if c.Lifetime != "temporary" || c.Expires != later || c.Offering != "oci://reg/vcluster@sha256:a" || c.OfferingDigest != "sha256:b" || c.Values["size"] != float64(2) {
		t.Errorf("created = %+v", c)
	}
	if c := EnvironmentCreated([]EnvironmentApplied{update}); c == nil || c.Lifetime != "persistent" {
		t.Errorf("an update with no create known reads as created by it: %+v", c)
	}
	if c := EnvironmentCreated([]EnvironmentApplied{{Action: ProvisionCreate, Values: "not json"}}); c == nil || c.Values != nil {
		t.Errorf("values that are no JSON read none: %+v", c)
	}
}

// TestEnvironmentAppliedOf: a create carries the owner's declaration and
// the values as canonical JSON, a delete only its action and digest.
func TestEnvironmentAppliedOf(t *testing.T) {
	in := *envIn("pr-482", accepted("payments", now, preview("pr-482", later, map[string]any{"size": 2}))).Environment
	plan := PlanEnvironment(in)
	got, ok := EnvironmentAppliedOf(in, plan)
	if !ok || got.Action != ProvisionCreate || got.Lifetime != "temporary" || got.Expires != later || got.Owner != "team-payments" || got.Values != `{"size":2}` ||
		got.Offering == "" {
		t.Errorf("create = %+v, %v", got, ok)
	}
	if _, ok := EnvironmentAppliedOf(in, ProvisionPlan{}); ok {
		t.Error("a plan with no change hands off nothing")
	}
	del := ProvisionPlan{Changes: []ProvisionChange{{Action: ProvisionDelete, OfferingDigest: "sha256:a"}}}
	if got, _ := EnvironmentAppliedOf(in, del); got.Values != "" || got.Lifetime != "" || got.OfferingDigest != "sha256:a" {
		t.Errorf("delete = %+v", got)
	}
}

// TestPlanEnvironmentNumbersCompareAsJSON: values YAML decoded as integers
// and the same values read back from JSON are no update.
func TestPlanEnvironmentNumbersCompareAsJSON(t *testing.T) {
	in := *envIn("pr-482", accepted("payments", now, preview("pr-482", later, map[string]any{"size": 2}))).Environment
	applied, _ := EnvironmentAppliedOf(in, PlanEnvironment(in))
	in.Created = EnvironmentCreated([]EnvironmentApplied{applied})
	if p := PlanEnvironment(in); len(p.Changes) != 0 {
		t.Errorf("unchanged values planned %+v", p.Changes)
	}
}

func TestEnvironmentIntentOf(t *testing.T) {
	c := ProvisionChange{Action: ProvisionCreate, Configuration: "environment", Produces: envoffering.ProducesCluster}
	by := &PublisherIdentity{Subject: "agent@acme", Class: ClassAgent}
	op := OperationObject{Metadata: ObjectMeta{Name: "pr-482-provision-x", Namespace: "pacto-delivery"},
		Spec: OperationSpec{Environment: "pr-482", RequestedBy: by, Params: Params{To: "oci://r/p@sha256:p", PlanDigest: ProvisionPlanDigest([]ProvisionChange{c})}},
		Status: OperationStatus{Plan: &Plan{Provision: &ProvisionPlan{Changes: []ProvisionChange{c}}},
			Environment: &EnvironmentApplied{Action: ProvisionCreate, Values: `{"size":2}`}, Times: Times{Finished: later}}}
	p, err := EnvironmentIntentOf("uid", op)
	if err != nil || p.Stage != "" || p.Environment != "pr-482" || p.RequestedBy != by || p.Changes[0].Values["size"] != float64(2) || p.Verify() != nil {
		t.Fatalf("intent = %+v, %v", p, err)
	}
	del := op
	del.Status.Plan = &Plan{Provision: &ProvisionPlan{Changes: []ProvisionChange{{Action: ProvisionDelete, Configuration: "environment", Produces: envoffering.ProducesCluster}}}}
	del.Spec.Params.PlanDigest = ProvisionPlanDigest(del.Status.Plan.Provision.Changes)
	if p, err := EnvironmentIntentOf("uid", del); err != nil || p.Changes[0].Values != nil {
		t.Errorf("a delete carries no values: %+v, %v", p, err)
	}
	stale := op
	stale.Spec.Params.PlanDigest = "sha256:other"
	if _, err := EnvironmentIntentOf("uid", stale); err == nil || !strings.Contains(err.Error(), "approved for") {
		t.Errorf("stale: %v", err)
	}
	none := op
	none.Status.Environment = nil
	if _, err := EnvironmentIntentOf("uid", none); err == nil {
		t.Error("no declaration: want an error")
	}
	two := op
	two.Status.Plan = &Plan{Provision: &ProvisionPlan{Changes: []ProvisionChange{c, c}}}
	if _, err := EnvironmentIntentOf("uid", two); err == nil || !strings.Contains(err.Error(), "2 changes") {
		t.Errorf("two changes: %v", err)
	}
}

func TestParseEnvironmentOfferings(t *testing.T) {
	got, err := ParseEnvironmentOfferings([]byte("staging:\n  ref: oci://r/o:1.0.0@sha256:a\n  compatibility: ^1.0.0\n  values: {size: 2}\n"))
	if err != nil || got["staging"].Ref != "oci://r/o:1.0.0@sha256:a" || got["staging"].Values["size"] != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := ParseEnvironmentOfferings([]byte("staging: {ref: oci://r/o}\n")); err == nil {
		t.Error("a rung with no compatibility: want an error")
	}
	if _, err := ParseEnvironmentOfferings([]byte("- a\n")); err == nil {
		t.Error("a list: want an error")
	}
	if got, err := ParseEnvironmentOfferings(nil); err != nil || len(got) != 0 {
		t.Errorf("empty = %v, %v", got, err)
	}
}
