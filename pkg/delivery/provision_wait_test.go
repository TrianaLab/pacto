package delivery

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func TestProvisionsSettled(t *testing.T) {
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	plan := &ProvisionPlan{Environment: "staging", Revision: "oci://r/orders@sha256:new", Changes: []ProvisionChange{
		{Action: ProvisionCreate, Configuration: "database", Namespace: "team-a", Name: "orders-database-staging"},
		{Action: ProvisionUpdate, Configuration: "backups", Namespace: "team-a", Name: "orders-backups-staging"},
		{Action: ProvisionDelete, Configuration: "cache", Namespace: "team-a", Name: "orders-cache-staging"},
	}}
	report := func(cfg, phase, reason, contract string, observed time.Time) fleet.RawProvisioning {
		return fleet.RawProvisioning{Verified: true, Outcome: string(evidence.Observed), Environment: "staging", Service: "orders",
			Kind: "configuration", Name: cfg, Phase: phase, Reason: reason, ContractRef: contract, ObservedAt: observed}
	}
	db := func(phase, reason string) fleet.RawProvisioning {
		return report("database", phase, reason, plan.Revision, at)
	}
	// A cluster-scoped composite's report names the adapter's object, not
	// the change's, and an update counts an earlier revision's report.
	backups := report("backups", string(evidence.PhaseReady), "", "oci://r/orders@sha256:old", at)
	backups.ExternalRef = "Backup team-a-orders-backups-staging-fbd445ee"
	ready := string(evidence.PhaseReady)
	for name, c := range map[string]struct {
		plan            *ProvisionPlan
		reports         []fleet.RawProvisioning
		why             string
		failed, pending string
	}{
		"no plan":         {plan: nil},
		"only a delete":   {plan: &ProvisionPlan{Environment: "staging", Changes: plan.Changes[2:]}},
		"all ready":       {plan: plan, reports: []fleet.RawProvisioning{db(ready, ""), backups}},
		"one failed":      {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseFailed), "out of disk"), backups}, failed: "database (orders-database-staging) reads Failed: out of disk"},
		"failed no cause": {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseFailed), ""), backups}, failed: "reads Failed"},
		"provisioning":    {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseProvisioning), "creating"), backups}, pending: "database (orders-database-staging) reads Provisioning: creating"},
		"no report":       {plan: plan, reports: []fleet.RawProvisioning{backups}, pending: "database (orders-database-staging) has no report yet"},
		"unread":          {plan: plan, why: "the Evidence Server is off", pending: "could not be read: the Evidence Server is off"},
		"newest wins": {plan: plan, reports: []fleet.RawProvisioning{
			db(string(evidence.PhaseProvisioning), ""),
			report("database", ready, "", plan.Revision, at.Add(time.Minute)),
			report("database", string(evidence.PhaseFailed), "", plan.Revision, at.Add(-time.Minute)), backups}},
		// The adapter did not apply the create (an unobserved report):
		// nothing more comes, so the wait ends on it.
		"not applied": {plan: plan, reports: []fleet.RawProvisioning{backups,
			{Verified: true, Outcome: string(evidence.Insufficient), Environment: "staging", Service: "orders", Kind: "configuration", Name: "database", ContractRef: plan.Revision, ObservedAt: at}}},
		"others ignored": {plan: plan, reports: []fleet.RawProvisioning{
			{Verified: false, Outcome: string(evidence.Observed), Environment: "staging", Service: "orders", Kind: "configuration", Name: "database", Phase: ready},
			report("database", ready, "", "oci://r/orders@sha256:old", at), // a create counts only its own revision
			{Verified: true, Outcome: string(evidence.Observed), Environment: "production", Service: "orders", Kind: "configuration", Name: "database", Phase: ready},
			{Verified: true, Outcome: string(evidence.Observed), Environment: "staging", Service: "billing", Kind: "configuration", Name: "database", Phase: ready},
			{Verified: true, Outcome: string(evidence.Observed), Environment: "staging", Service: "orders", Kind: "environment", Name: "database", Phase: ready},
			backups}, pending: "has no report yet"},
	} {
		failed, pending := ProvisionsSettled(c.plan, "orders", c.reports, c.why)
		if (c.failed == "") != (failed == "") || !strings.Contains(failed, c.failed) {
			t.Errorf("%s: failed %q, want %q", name, failed, c.failed)
		}
		if (c.pending == "") != (pending == "") || !strings.Contains(pending, c.pending) {
			t.Errorf("%s: pending %q, want %q", name, pending, c.pending)
		}
	}
	if !WaitsOnProvisions(plan) || WaitsOnProvisions(nil) || WaitsOnProvisions(&ProvisionPlan{Changes: plan.Changes[2:]}) {
		t.Error("WaitsOnProvisions: a create or update waits, a delete or no plan does not")
	}
}
