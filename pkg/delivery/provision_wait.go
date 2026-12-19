package delivery

import (
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// ProvisionWait bounds how long a promote waits, once applied, for the
// resources its revision asks for before its verify window starts: past it
// the promote concludes ProvisionTimeout.
const ProvisionWait = 30 * time.Minute

// ProvisionsSettled judges the resources plan asks the provider for, from
// the signed provisioning reports, before a promote verifies the revision
// that needs them: a database the version reads is part of what verify
// judges, so the window starts only once each one it creates or updates
// reads Ready. failed names the first that reads Failed; pending says why
// the wait goes on (one not Ready yet, or reports not read: why); both empty
// is settled. A plan with no create or update settles at once, and so does a
// change whose newest report says the provider did not apply it (an
// unobserved outcome: nothing more comes, and verify judges the version as it
// runs, as on a refused provision).
func ProvisionsSettled(plan *ProvisionPlan, service string, reports []fleet.RawProvisioning, why string) (failed, pending string) {
	var waiting []string
	for _, c := range waitedChanges(plan) {
		r := newestReport(reports, plan, service, c)
		switch {
		case r != nil && r.Outcome != string(evidence.Observed):
		case r != nil && r.Phase == string(evidence.PhaseFailed):
			return "configuration " + c.Configuration + " (" + c.Name + ") reads Failed" + provisionReason(r.Reason), ""
		case r != nil && r.Phase == string(evidence.PhaseReady):
		case why != "":
			return "", "the provisioning reports could not be read: " + why
		case r == nil:
			waiting = append(waiting, c.Configuration+" ("+c.Name+") has no report yet")
		default:
			waiting = append(waiting, c.Configuration+" ("+c.Name+") reads "+r.Phase+provisionReason(r.Reason))
		}
	}
	if len(waiting) > 0 {
		return "", "waiting for the resources the revision asks for: " + strings.Join(waiting, "; ")
	}
	return "", ""
}

// WaitsOnProvisions reports whether a promote with plan waits for resources
// before it verifies: its revision creates or updates one.
func WaitsOnProvisions(plan *ProvisionPlan) bool { return len(waitedChanges(plan)) > 0 }

// waitedChanges are the changes of plan a verify waits on: each create and
// update (a delete leaves nothing the version reads).
func waitedChanges(plan *ProvisionPlan) []ProvisionChange {
	if plan == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(plan.Changes), func(c ProvisionChange) bool {
		return c.Action != ProvisionCreate && c.Action != ProvisionUpdate
	})
}

// newestReport is the newest verified report on configuration
// c.Configuration of service in the plan's environment, nil for none (the
// report names the configuration: a cluster-scoped composite's object name
// is the adapter's, not the change's). A create counts only a report about
// the plan's revision (any when the plan names none): the resource does not
// exist before it. An update counts the newest report of any revision: the
// resource serves the version while its change waits, for a person's
// approval or the provider.
func newestReport(reports []fleet.RawProvisioning, plan *ProvisionPlan, service string, c ProvisionChange) *fleet.RawProvisioning {
	var newest *fleet.RawProvisioning
	for i := range reports {
		r := &reports[i]
		if !r.Verified || r.Environment != plan.Environment ||
			r.Kind != "configuration" || r.Name != c.Configuration || r.Service != service ||
			(c.Action == ProvisionCreate && plan.Revision != "" && r.ContractRef != "" && r.ContractRef != plan.Revision) {
			continue
		}
		if newest == nil || reportAt(*r).After(reportAt(*newest)) {
			newest = r
		}
	}
	return newest
}

// provisionReason is ": reason", or "" for none.
func provisionReason(reason string) string {
	if reason == "" {
		return ""
	}
	return ": " + reason
}
