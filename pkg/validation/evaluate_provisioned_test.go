package validation

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/finding"
)

func provisionedObs(phase evidence.ProvisionPhase, reason string) evidence.Observation {
	return evidence.NewResourceProvisioned(sr("configuration", "route"),
		evidence.ProvisionedObservation{Provider: "http-route", Phase: phase, Environment: "pr-482", Reason: reason}, prov())
}

func routeContract(required bool) contract.Contract {
	return contract.Contract{Service: contract.Service{Name: "payments"},
		Configurations: []contract.Configuration{{Name: "route", Required: required, Ref: "oci://r/http-route@sha256:x"}}}
}

// A configuration no binding gives the workload is judged by its provisioning report.
func TestEvaluate_ProvisionedConfiguration(t *testing.T) {
	insufficient, _ := evidence.NewUnobservedDetail(evidence.ResourceProvisioned, sr("configuration", "route"),
		evidence.Insufficient, prov(), "no provider has reported provisioning for this use")
	ready := []evidence.Observation{provisionedObs(evidence.PhaseReady, "")}
	failed := []evidence.Observation{provisionedObs(evidence.PhaseFailed, "quota exceeded")}
	provisioning := []evidence.Observation{provisionedObs(evidence.PhaseProvisioning, "")}
	present := evidence.NewConfigurationPresent(sr("configuration", "route"), true, true, prov())
	cases := []struct {
		name     string
		required bool
		obs      []evidence.Observation
		status   string
		msg      string
		cov      Coverage
	}{
		{"Ready satisfies it", true, ready, "Compliant", "", Coverage{1, 1, nil}},
		{"Failed contradicts it with the reason", true, failed, "NonCompliant",
			`required configuration "route" is not provisioned: its provider reports Failed: quota exceeded`,
			Coverage{1, 1, nil}},
		{"Deleting contradicts it", true, []evidence.Observation{provisionedObs(evidence.PhaseDeleting, "")}, "NonCompliant",
			`required configuration "route" is not provisioned: its provider reports Deleting`, Coverage{1, 1, nil}},
		{"Provisioning is Unknown", true, provisioning, "Unknown",
			"insufficient to satisfy or contradict the contract: its provider reports Provisioning", Coverage{0, 1, nil}},
		{"Requested is Unknown", true, []evidence.Observation{provisionedObs(evidence.PhaseRequested, "")}, "Unknown",
			"its provider reports Requested", Coverage{0, 1, nil}},
		{"no report is Unknown with why", true, []evidence.Observation{insufficient}, "Unknown",
			"no provider has reported provisioning for this use", Coverage{0, 1, nil}},
		{"an optional one still provisioning asserts nothing", false, provisioning, "Compliant", "", Coverage{}},
		{"a ConfigurationPresent observation wins", true, append([]evidence.Observation{present}, failed...),
			"Compliant", "", Coverage{1, 1, nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs, cov := Evaluate(routeContract(tc.required), es(tc.obs...))
			if got := DeriveStatus(fs, cov); got != tc.status {
				t.Errorf("status %s, want %s (%+v)", got, tc.status, fs)
			}
			if cov.Evaluated != tc.cov.Evaluated || cov.Required != tc.cov.Required {
				t.Errorf("coverage %+v, want %+v", cov, tc.cov)
			}
			if tc.msg != "" && (len(fs) != 1 || !strings.Contains(fs[0].Message, tc.msg)) {
				t.Errorf("findings %+v, want one containing %q", fs, tc.msg)
			}
		})
	}
}

// A dependency's provisioning report never judges a configuration of the same name.
func TestEvaluate_ProvisionedDependencyReportIgnored(t *testing.T) {
	dep := evidence.NewResourceProvisioned(sr("dependency", "route"),
		evidence.ProvisionedObservation{Provider: "p", Phase: evidence.PhaseReady}, prov())
	fs, cov := Evaluate(routeContract(true), es(dep))
	if len(fs) != 1 || fs[0].Code != finding.CodeEvidenceMissing || cov.Evaluated != 0 {
		t.Errorf("findings %+v coverage %+v", fs, cov)
	}
}
