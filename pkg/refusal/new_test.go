package refusal

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestNewFillsNextFromCatalog(t *testing.T) {
	r := New(NoRegistry, "--registry", "m")
	e := entry(t, NoRegistry)
	if r.Code != NoRegistry || r.Path != "--registry" || r.Message != "M." || r.CLI != e.Next || r.MCP != e.MCP {
		t.Fatalf("got %+v", r)
	}
	for _, e := range catalog {
		if e.Family == FamilyInfo {
			continue // a note never builds a refusal (TestInfoCodesNeverRefuse)
		}
		if r := New(e.Code, "p", "m"); r.CLI == "" {
			t.Errorf("%s left with no next step", e.Code)
		}
	}
}

func TestNewPanicsOnUnknownCode(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	_ = New("NoSuchCode", "p", "m")
}

func TestWithCLIReplacesNext(t *testing.T) {
	r := New(NoRegistry, "--registry", "m").WithCLI("pacto block plan service --start workload:x --registry ghcr.io/o").WithMCP(`pacto_block_plan {"kind":"service"}`).WithSubject("x")
	if r.CLI != "pacto block plan service --start workload:x --registry ghcr.io/o" || r.MCP != `pacto_block_plan {"kind":"service"}` || r.Subject != "x" {
		t.Fatalf("got %+v", r)
	}
	// An empty value keeps what the catalog gave.
	if r := New(NoRegistry, "p", "m").WithCLI("").WithMCP("").WithClosest("").WithSubject(""); r.CLI != entry(t, NoRegistry).Next || r.MCP != entry(t, NoRegistry).MCP {
		t.Fatalf("empty replaced the catalog next: %+v", r)
	}
}

func TestWithClosestNoOpOnScopeCodes(t *testing.T) {
	for _, e := range catalog {
		if e.Family == FamilyInfo {
			continue
		}
		r := New(e.Code, "p", "m").WithClosest("hidden")
		if e.NoClosest && r.Closest != "" {
			t.Errorf("%s named a closest value", e.Code)
		}
		if !e.NoClosest && r.Closest != "hidden" {
			t.Errorf("%s dropped its closest value", e.Code)
		}
	}
}

func TestTextMatchesDecision5Example(t *testing.T) {
	r := New(TierNotTunable, "environments/production.yaml", "postgresql.class is a contract field of offering postgresql 16.1.0").
		WithSubject("invoices 0.3.0 in production").
		WithClosest("storageGB, backupRetentionDays").
		WithCLI("set postgresql.class in configurations[].values and publish a new version")
	want := "refused invoices 0.3.0 in production: TierNotTunable\n" +
		"  environments/production.yaml: postgresql.class is a contract field of offering postgresql 16.1.0.\n" +
		"  valid: storageGB, backupRetentionDays\n" +
		"  Next: set postgresql.class in configurations[].values and publish a new version"
	if got := r.Text(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTextWithoutSubjectOrClosest(t *testing.T) {
	want := "refused: NoRegistry\n  --registry: M.\n  Next: " + entry(t, NoRegistry).Next
	if got := New(NoRegistry, "--registry", "m").Text(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseRejectsUnknown(t *testing.T) {
	if c, ok := Parse("PlanStale"); !ok || c != PlanStale {
		t.Fatalf("PlanStale: %q %v", c, ok)
	}
	for _, s := range []string{"", "NoSuchCode", "planstale"} {
		if _, ok := Parse(s); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestUncataloguedKeepsRawCode(t *testing.T) {
	r := Uncatalogued("NewerWriterCode", FamilyApply, "manifests", "the applier refused")
	gen := entry(t, ManifestRefused)
	if r.Code != "NewerWriterCode" || r.CLI != gen.Next || r.MCP != gen.MCP || r.Path != "manifests" {
		t.Fatalf("got %+v", r)
	}
	if !strings.HasSuffix(r.Message, "code not in this Pacto's catalog ("+CatalogVersion+").") || !strings.HasPrefix(r.Message, "The applier refused") {
		t.Fatalf("message %q", r.Message)
	}
	if r := Uncatalogued("X", FamilyProvision, "p", "m"); r.CLI != "pacto delivery explain <operation>" || r.MCP != "pacto_delivery_explain" {
		t.Fatalf("provision: %+v", r)
	}
	// A member code reads why the member refused, never plans again.
	if r := Uncatalogued("X", FamilyMember, "p", "m"); r.CLI != entry(t, Refused).Next || r.MCP != entry(t, Refused).MCP {
		t.Fatalf("member: %+v", r)
	}
	// A family with no generic entry takes its first entry's next step.
	first := catalog[slices.IndexFunc(catalog, func(e Entry) bool { return e.Family == FamilyWrite })]
	if r := Uncatalogued("X", FamilyWrite, "p", "m"); r.CLI != first.Next {
		t.Fatalf("write: %+v", r)
	}
}

func TestFromAPIStatus(t *testing.T) {
	if got := FromAPIStatus("NotFound"); got != NotFound {
		t.Errorf("NotFound: %s", got)
	}
	for _, reason := range []string{"Forbidden", "Conflict", "Invalid", "AlreadyExists", "Unauthorized", "BadRequest", "MethodNotAllowed"} {
		if got := FromAPIStatus(reason); got != ClusterRefused {
			t.Errorf("%q: %s", reason, got)
		}
	}
	// Whether a write landed is unknown: read back before a retry.
	for _, reason := range []string{"Timeout", "ServerTimeout", "InternalError", "ServiceUnavailable", "TooManyRequests", "Unknown", ""} {
		if got := FromAPIStatus(reason); got != CallFailed {
			t.Errorf("%q: %s", reason, got)
		}
	}
}

func TestAs(t *testing.T) {
	r := New(NoRegistry, "--registry", "m")
	if got, ok := As(fmt.Errorf("wrapped: %w", r)); !ok || got != r {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := As(errors.New("plain")); ok {
		t.Fatal("plain error read as a refusal")
	}
}

func TestRecordedKeepsAnUncataloguedCode(t *testing.T) {
	if r := Recorded("RawInfraInArtifact", FamilyApply, "prod/x", "m"); r.Code != RawInfraInArtifact || r.Message != "M." {
		t.Errorf("catalogued: %+v", r)
	}
	if r := Recorded("FutureCode", FamilyApply, "prod/x", "m"); r.Code != "FutureCode" || r.CLI != entry(t, ManifestRefused).Next || !strings.Contains(r.Message, CatalogVersion) {
		t.Errorf("uncatalogued: %+v", r)
	}
}

func TestStalePlanSaysItOnce(t *testing.T) {
	r := StalePlan("intent_digest", "sha256:old", "sha256:new")
	if r.Code != PlanStale || r.Path != "intent_digest" || r.Message != "The plan changed since intent sha256:old was reviewed; it is now sha256:new: review the new plan." {
		t.Errorf("%+v", r)
	}
}

// TestOf: a refusal is itself, a "Code: why" error names its catalog
// refusal with no path, and anything else, an informational code included,
// is no refusal.
func TestOf(t *testing.T) {
	r := New(NotPublished, "to", "none")
	if got, ok := Of(fmt.Errorf("wrapped: %w", r)); !ok || got != r {
		t.Fatalf("a wrapped refusal: %+v %v", got, ok)
	}
	if got, ok := Of(errors.New("StageFrozen: a rollback failed")); !ok || got.Code != StageFrozen || got.Path != "" || got.Message != "A rollback failed." {
		t.Fatalf("a coded message: %+v %v", got, ok)
	}
	for _, err := range []error{nil, errors.New("no code here"), errors.New("NoSuchCode: x"), errors.New(string(AllowedListUnchecked) + ": x")} {
		if got, ok := Of(err); ok || got != nil {
			t.Errorf("%v: %+v", err, got)
		}
	}
}

// AtRegistry fills the registry placeholder of both next steps with the
// registry the call read; "" keeps them as they are.
func TestAtRegistryFillsThePlaceholder(t *testing.T) {
	r := New(RegistryUnreadable, "--registry", "m").AtRegistry("ghcr.io/acme")
	if strings.Contains(r.CLI+r.MCP, RegistryPlaceholder) || !strings.Contains(r.CLI, "ghcr.io/acme") || !strings.Contains(r.MCP, "ghcr.io/acme") {
		t.Fatalf("next steps = %q %q", r.CLI, r.MCP)
	}
	if r := New(RegistryUnreadable, "--registry", "m").AtRegistry(""); !strings.Contains(r.CLI, RegistryPlaceholder) || !strings.Contains(r.MCP, RegistryPlaceholder) {
		t.Fatalf("an empty registry changed the next steps: %q %q", r.CLI, r.MCP)
	}
}
