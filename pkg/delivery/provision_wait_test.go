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
		{Action: ProvisionUpdate, Configuration: "cluster", Name: "orders-cluster-staging"}, // cluster-scoped
		{Action: ProvisionDelete, Configuration: "cache", Namespace: "team-a", Name: "orders-cache-staging"},
	}}
	report := func(ref, phase, reason, contract string, observed time.Time) fleet.RawProvisioning {
		return fleet.RawProvisioning{Verified: true, Outcome: string(evidence.Observed), Environment: "staging",
			ExternalRef: ref, Phase: phase, Reason: reason, ContractRef: contract, ObservedAt: observed}
	}
	db := func(phase, reason string) fleet.RawProvisioning {
		return report("PostgreSQL team-a/orders-database-staging", phase, reason, plan.Revision, at)
	}
	cluster := report("VCluster orders-cluster-staging", string(evidence.PhaseReady), "", "", at)
	for name, c := range map[string]struct {
		plan            *ProvisionPlan
		reports         []fleet.RawProvisioning
		why             string
		failed, pending string
	}{
		"no plan":         {plan: nil},
		"only a delete":   {plan: &ProvisionPlan{Environment: "staging", Changes: plan.Changes[2:]}},
		"all ready":       {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseReady), ""), cluster}},
		"one failed":      {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseFailed), "out of disk"), cluster}, failed: "database (orders-database-staging) reads Failed: out of disk"},
		"failed no cause": {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseFailed), ""), cluster}, failed: "reads Failed"},
		"provisioning":    {plan: plan, reports: []fleet.RawProvisioning{db(string(evidence.PhaseProvisioning), "creating"), cluster}, pending: "database (orders-database-staging) reads Provisioning: creating"},
		"no report":       {plan: plan, reports: []fleet.RawProvisioning{cluster}, pending: "database (orders-database-staging) has no report yet"},
		"unread":          {plan: plan, why: "the Evidence Server is off", pending: "could not be read: the Evidence Server is off"},
		"newest wins": {plan: plan, reports: []fleet.RawProvisioning{
			db(string(evidence.PhaseProvisioning), ""),
			report("PostgreSQL team-a/orders-database-staging", string(evidence.PhaseReady), "", plan.Revision, at.Add(time.Minute)),
			report("PostgreSQL team-a/orders-database-staging", string(evidence.PhaseFailed), "", plan.Revision, at.Add(-time.Minute)), cluster}},
		"others ignored": {plan: plan, reports: []fleet.RawProvisioning{
			{Verified: false, Outcome: string(evidence.Observed), Environment: "staging", ExternalRef: "PostgreSQL team-a/orders-database-staging", Phase: string(evidence.PhaseReady)},
			{Verified: true, Outcome: string(evidence.Insufficient), Environment: "staging", ExternalRef: "PostgreSQL team-a/orders-database-staging", Phase: string(evidence.PhaseReady)},
			report("PostgreSQL team-a/orders-database-staging", string(evidence.PhaseReady), "", "oci://r/orders@sha256:old", at),
			{Verified: true, Outcome: string(evidence.Observed), Environment: "production", ExternalRef: "PostgreSQL team-a/orders-database-staging", Phase: string(evidence.PhaseReady)},
			cluster}, pending: "has no report yet"},
	} {
		failed, pending := ProvisionsSettled(c.plan, c.reports, c.why)
		if (c.failed == "") != (failed == "") || !strings.Contains(failed, c.failed) {
			t.Errorf("%s: failed %q, want %q", name, failed, c.failed)
		}
		if (c.pending == "") != (pending == "") || !strings.Contains(pending, c.pending) {
			t.Errorf("%s: pending %q, want %q", name, pending, c.pending)
		}
	}
	// An update counts the resource's report of any revision; a composite
	// the change names in a namespace may be cluster-scoped (name alone).
	update := &ProvisionPlan{Environment: "staging", Revision: plan.Revision, Changes: []ProvisionChange{
		{Action: ProvisionUpdate, Configuration: "backups", Namespace: "team-a", Name: "orders-backups-staging"}}}
	old := report("Backup orders-backups-staging", string(evidence.PhaseReady), "", "oci://r/orders@sha256:old", at)
	if failed, pending := ProvisionsSettled(update, []fleet.RawProvisioning{old}, ""); failed != "" || pending != "" {
		t.Errorf("an update served by the resource's earlier report waits: %q %q", failed, pending)
	}
	if !WaitsOnProvisions(plan) || WaitsOnProvisions(nil) || WaitsOnProvisions(&ProvisionPlan{Changes: plan.Changes[2:]}) {
		t.Error("WaitsOnProvisions: a create or update waits, a delete or no plan does not")
	}
}
