package validation

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
)

const vclusterRef = "oci://r/environment-vcluster:1.0.0"

// vclusterBundle is an environment offering at version: it produces a
// cluster unless plain, with one closed configuration.
func vclusterBundle(version string, plain bool) *contract.Bundle {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "environment-vcluster", Version: version, Offering: "environment-vcluster"},
		Configurations: []contract.Configuration{{Name: "environment", Schema: "env.json"}}}
	if !plain {
		c.Capabilities = []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}
	}
	return &contract.Bundle{Contract: c, FS: fstest.MapFS{"env.json": {Data: []byte(
		`{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","enum":["in-cluster"]},"size":{"type":"integer","maximum":4}}}`)}}}
}

// envOfferingConsumer declares a configuration db (no ref) and an environment
// pr-482 built from the offering at ref with values.
func envOfferingConsumer(ref string, values map[string]any) *contract.Contract {
	return &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "payments", Version: "0.9.0"},
		Configurations: []contract.Configuration{{Name: "db", Schema: "db.json"}},
		Environments: []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-30T18:00:00Z",
			Offering: &contract.EnvironmentOffering{Ref: ref, Compatibility: "^1.0.0", Values: values}}}}
}

// offeringStages resolves c's refs against bundles and runs the
// configuration-refs and environments stages.
func offeringStages(t *testing.T, c *contract.Contract, bundles map[string]*contract.Bundle, strict bool) (Stage, Stage, ConfigRefs) {
	t.Helper()
	refs, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(bundles), Strict: strict})
	return ConfigRefStage(c, refs, res, ConfigRefOptions{}), EnvironmentStageWith(c, nil, refs), refs
}

// TestEnvironmentOfferingNeeds26: a 2.5 contract that names an environment
// offering reads NEEDS_PACTO_2_6 at the key, never SCHEMA_VIOLATION.
func TestEnvironmentOfferingNeeds26(t *testing.T) {
	data := map[string]any{"pactoVersion": "2.5", "service": map[string]any{"name": "svc", "version": "1.0.0"},
		"environments": []any{map[string]any{"name": "pr-1", "file": "e.yaml", "offering": map[string]any{"ref": vclusterRef, "compatibility": "^1.0.0"}}}}
	var got []string
	for _, e := range ValidateStructural(data).Errors {
		got = append(got, e.Code+" "+e.Path)
	}
	if !slices.Equal(got, []string{"NEEDS_PACTO_2_6 environments.0.offering"}) {
		t.Fatalf("got %v", got)
	}
	data["pactoVersion"] = "2.6"
	if r := ValidateStructural(data); len(r.Errors) != 0 {
		t.Fatalf("2.6: %+v", r.Errors)
	}
}

// TestResolveConfigRefsEnvironmentOfferingKeptApart: a configuration and an
// environment both named db resolve to two entries.
func TestResolveConfigRefsEnvironmentOfferingKeptApart(t *testing.T) {
	c := refConsumer("2.6", pgRef, nil)
	c.Environments = []contract.Environment{{Name: "db", Offering: &contract.EnvironmentOffering{Ref: vclusterRef, Compatibility: "^1.0.0"}}}
	refs, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Strict: true,
		Resolver: pgResolver(map[string]*contract.Bundle{pgRef: pgBundle("16.1.0", provisioning), vclusterRef: vclusterBundle("1.0.0", false)})})
	if len(res.Errors) != 0 || refs["db"].ProviderName != "postgresql" || refs[EnvironmentOfferingKey("db")].ProviderName != "environment-vcluster" {
		t.Fatalf("%+v %+v", refs, res)
	}
}

// TestEnvironmentOfferingResolves: a resolved cluster-producing offering
// passes both stages; its version outside the compatibility fails.
func TestEnvironmentOfferingResolves(t *testing.T) {
	refStage, envStage, _ := offeringStages(t, envOfferingConsumer(vclusterRef, map[string]any{"target": "in-cluster"}),
		map[string]*contract.Bundle{vclusterRef: vclusterBundle("1.0.0", false)}, true)
	if refStage.Status != StagePass || envStage.Status != StagePass {
		t.Fatalf("%+v %+v", refStage, envStage)
	}
	refStage, _, _ = offeringStages(t, envOfferingConsumer(vclusterRef, nil), map[string]*contract.Bundle{vclusterRef: vclusterBundle("2.0.0", false)}, true)
	if got := findingCodes(ValidationResult{Errors: refStage.Errors}); got != "E:CONFIG_REF_VERSION_OUTSIDE_RANGE@environments[0].offering.ref" {
		t.Fatal(got)
	}
}

// TestEnvironmentOfferingUnresolvedIsNotAccepted: an offering ref that does
// not resolve fails a strict caller with CONFIG_REF_UNRESOLVED and warns a
// lenient one; the stage never passes with it unchecked.
func TestEnvironmentOfferingUnresolvedIsNotAccepted(t *testing.T) {
	for strict, want := range map[bool]string{true: "E:CONFIG_REF_UNRESOLVED@environments[0].offering.ref", false: "W:CONFIG_REF_UNVERIFIED@environments[0].offering.ref"} {
		refStage, envStage, refs := offeringStages(t, envOfferingConsumer(vclusterRef, nil), nil, strict)
		if got := findingCodes(ValidationResult{Errors: refStage.Errors, Warnings: refStage.Warnings}); got != want || refStage.Status == StagePass {
			t.Fatalf("strict %v: %s %+v", strict, got, refStage)
		}
		if r := refs[EnvironmentOfferingKey("pr-482")]; r.Err == nil || !strings.Contains(r.Err.Error(), "environment pr-482 offering:") || envStage.Status != StagePass {
			t.Fatalf("%+v %+v", r, envStage)
		}
	}
}

// TestEnvironmentOfferingNotClusterRefused: an offering that does not
// declare the cluster capability is ENVIRONMENT_OFFERING_NOT_CLUSTER.
func TestEnvironmentOfferingNotClusterRefused(t *testing.T) {
	_, envStage, _ := offeringStages(t, envOfferingConsumer(vclusterRef, map[string]any{"size": 9}), map[string]*contract.Bundle{vclusterRef: vclusterBundle("1.0.0", true)}, true)
	if got := findingCodes(ValidationResult{Errors: envStage.Errors}); got != "E:ENVIRONMENT_OFFERING_NOT_CLUSTER@environments[0].offering.ref" {
		t.Fatal(got)
	}
}

// TestEnvironmentOfferingValuesChecked: a value outside the offering's
// parameters is ParameterOutOfRange; a caller that judges offering values
// apart (with block.Check) gets none from the stage.
func TestEnvironmentOfferingValuesChecked(t *testing.T) {
	c := envOfferingConsumer(vclusterRef, map[string]any{"target": "in-cluster", "size": 9})
	bundles := map[string]*contract.Bundle{vclusterRef: vclusterBundle("1.0.0", false)}
	_, envStage, refs := offeringStages(t, c, bundles, true)
	if got := findingCodes(ValidationResult{Errors: envStage.Errors}); got != "E:ParameterOutOfRange@environments[0].offering.values" ||
		!strings.Contains(envStage.Errors[0].Message, "environment pr-482 offering: size") {
		t.Fatalf("%s %+v", got, envStage.Errors)
	}
	if st := environmentStage(c, nil, refs, true); st.Status != StagePass {
		t.Fatalf("apart: %+v", st)
	}
}

// TestExpiredOfferingEnvironmentWarnsRetirementPlanned: an expired
// environment built from an offering says its retirement is planned.
func TestExpiredOfferingEnvironmentWarnsRetirementPlanned(t *testing.T) {
	c := envOfferingConsumer(vclusterRef, nil)
	c.Environments = append(c.Environments, contract.Environment{Name: "pr-1", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-01T00:00:00Z"})
	got := ExpiredEnvironmentWarnings(c, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if len(got) != 2 || !strings.Contains(got[0].Message, "retirement through offering "+vclusterRef+" is planned") || !strings.Contains(got[1].Message, "nothing was deleted") {
		t.Fatalf("%+v", got)
	}
}

// TestDependencyCandidatesSkipEnvironmentOfferings: a field naming another
// configuration never offers an environment's offering as a candidate.
func TestDependencyCandidatesSkipEnvironmentOfferings(t *testing.T) {
	refs := ConfigRefs{EnvironmentOfferingKey("pr-1"): {Offering: vclusterBundle("1.0.0", false).Contract}}
	got := dependencyFindings("environment-vcluster", []string{"cluster"}, "nope", refs)
	if len(got) != 1 || strings.Contains(got[0].Next, "environments[") {
		t.Fatalf("%+v", got)
	}
}

// TestEnvironmentOfferingSelectionProblems: an offering with two
// configurations is ambiguous, an error from 2.4 on and a warning before.
func TestEnvironmentOfferingSelectionProblems(t *testing.T) {
	b := vclusterBundle("1.0.0", false)
	b.Contract.Configurations = append(b.Contract.Configurations, contract.Configuration{Name: "other", Schema: "env.json"})
	for version, want := range map[string]string{"2.6": "E:CONFIG_REF_AMBIGUOUS@environments[0].offering.ref", "2.3": "W:CONFIG_REF_AMBIGUOUS@environments[0].offering.ref"} {
		c := envOfferingConsumer(vclusterRef, nil)
		c.PactoVersion = version
		_, res := ResolveConfigRefs(t.Context(), c, nil, ConfigRefOptions{Resolver: pgResolver(map[string]*contract.Bundle{vclusterRef: b}), Strict: true})
		if got := findingCodes(res); got != want {
			t.Fatalf("%s: %s", version, got)
		}
	}
}
