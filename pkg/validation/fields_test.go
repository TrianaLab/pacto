package validation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestFieldRules (R15-forms): each field rule refuses what it must with its
// code and lets what it must through; an unknown rule is refused. Every
// refusal is a sentence, said by the server (TestFieldMessagesAreSentences).
func TestFieldRules(t *testing.T) {
	for _, c := range []struct {
		rule       FieldRule
		what, v    string
		code, frag string
		held       []string
	}{
		{RuleName, "cluster", "", "ParameterRequired", "Give the cluster a name.", nil},
		{RuleName, "cluster", strings.Repeat("a", 64), "NameInvalid", "at most 63 characters", nil},
		{RuleName, "cluster", "EU_West", "NameInvalid", `The name "EU_West" is no cluster name`, nil},
		{RuleName, "cluster", "eu-west", "", "", nil},
		{RuleReason, "why you reject it", "  ", "ReasonRequired", "Say why you reject it", nil},
		{RuleReason, "why you reject it", strings.Repeat("é", MaxReason+1), "ArgumentInvalid", "at most 500 characters", nil},
		{RuleReason, "why you reject it", "ok", "", "", nil},
		{RuleSelector, "the clusters", "region", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "region=eu=x", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "re gion=eu", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "region=eu", "", "", nil},
		{RuleName, "cluster", " eu-west ", "NameTaken", "Another cluster is called EU-West already", []string{"hub", "EU-West"}},
		{RuleName, "cluster", "eu-west-2", "", "", []string{"eu-west"}},
		{RuleVersion, "the offering", " ", "VersionRequired", "Give the offering a version", nil},
		{RuleVersion, "the offering", "1.0", "VersionConflict", "The version 1.0 is no release version", nil},
		{RuleVersion, "the offering", "1.0.0-rc.1", "VersionConflict", "no release version", nil},
		{RuleVersion, "the offering", "1.2.3", "", "", nil},
		{RuleOCIRef, "the adapter", "postgres", "ArgumentInvalid", "names its registry and repository", nil},
		{RuleOCIRef, "the adapter", "acme/postgres", "ArgumentInvalid", "names its registry and repository", nil},
		{RuleOCIRef, "the adapter", "oci://ghcr.io/acme/adapters/pg@sha256:" + strings.Repeat("a", 64), "", "", nil},
		{RuleOCIRef, "the adapter", "localhost/acme/pg:1.0.0", "", "", nil},
		{RuleChartRepo, "", "ghcr.io/acme/charts", "ArgumentInvalid", "no oci://<registry>/<path>", nil},
		{RuleChartRepo, "", "oci://ghcr.io/acme/charts:1.0.0", "ArgumentInvalid", "without a tag or digest", nil},
		{RuleChartRepo, "", "oci://ghcr.io/Acme/charts", "ArgumentInvalid", "lowercase", nil},
		{RuleChartRepo, "", "oci://ghcr.io/acme/charts", "", "", nil},
		{RuleChartRef, "", "not a chart", "OfferingWithoutProducer", "Pacto cannot read a chart in not a chart: write the repository and the name, for example bitnami/redis:19.0.1, or an oci:// address.", nil},
		{RuleChartRef, "", " bitnami/redis ", "ProducerVersionMissing", `Add a version, for example bitnami/redis:1.0.0. Pacto never follows "latest".`, nil},
		{RuleChartRef, "", "bitnami/redis:latest", "ProducerVersionMissing", "Add a version, for example bitnami/redis:1.0.0.", nil},
		{RuleChartRef, "", "bitnami/Redis:v19.0.1", "", "", nil},
		{RuleChartRef, "", "oci://ghcr.io/acme/charts/web:1.2.3", "", "", nil},
		{RuleLabel, "saved view", strings.Repeat("é", MaxLabel+1), "ArgumentInvalid", "at most 60 characters", nil},
		{RuleLabel, "saved view", "prod errors", "NameTaken", "Another saved view is called Prod errors already", []string{"Prod errors"}},
		{RuleLabel, "saved view", "prod errors", "", "", []string{"prod"}},
		{RuleEntity, "team", "billing", "NotFound", "No team is called billing", []string{"payments"}},
		{RuleEntity, "team", "Payments", "", "", []string{"payments"}},
		{RuleEntity, "team", " ", "", "", nil},
		{RulePinnedRef, "the environment offering", "vcluster", "ArgumentInvalid", "names its registry and repository", nil},
		{RulePinnedRef, "the environment offering", "ghcr.io/acme/offerings/vcluster:1.0.0", "BlockRefNotPinned", "Name the environment offering by its digest", nil},
		{RulePinnedRef, "the environment offering", "ghcr.io/acme/offerings/vcluster@sha256:" + strings.Repeat("a", 64), "", "", nil},
		{RuleRunsOn, "", " ", "", "", nil},
		{RuleRunsOn, "", "region=eu", "", "", nil},
		{RuleRunsOn, "", "region=", "ParameterOutOfRange", "label=value", nil},
		{RuleRunsOn, "", "ghcr.io/acme/offerings/vcluster:1.0.0", "BlockRefNotPinned", "by its digest", nil},
		{RuleRunsOn, "", "ghcr.io/acme/offerings/vcluster@sha256:" + strings.Repeat("a", 64), "", "", nil},
		{RuleRunsOn, "", "eu", "ParameterOutOfRange", "label=value, such as region=eu, or an environment offering", nil},
		{RuleQuantity, "CPU", "", "", "", nil},
		{RuleQuantity, "CPU", "500m", "", "", nil},
		{RuleQuantity, "memory", "64Gi", "", "", nil},
		{RuleQuantity, "memory", "1.5e3", "", "", nil},
		{RuleQuantity, "pods", ".5", "", "", nil},
		{RuleQuantity, "CPU", "lots", "ParameterOutOfRange", `The value "lots" is no quantity for CPU`, nil},
		{RuleQuantity, "memory", "64GB", "ParameterOutOfRange", "no quantity", nil},
		{RuleLifetime, "", "", "", "", nil},
		{RuleLifetime, "", "14d", "", "", nil},
		{RuleLifetime, "", "9999d", "", "", nil},
		{RuleLifetime, "", "10000d", "ParameterOutOfRange", "at most 9999d", nil},
		{RuleLifetime, "", "0d", "ParameterOutOfRange", "such as 14d", nil},
		{RuleLifetime, "", "2w", "ParameterOutOfRange", "such as 14d", nil},
		{FieldRule("nope"), "", "", "ArgumentInvalid", "no field rule", nil},
	} {
		got, path := CheckField(c.rule, "value", c.what, c.v, c.held...), "value"
		if c.rule == "nope" {
			path = "rule"
		}
		switch {
		case c.code == "" && len(got) != 0:
			t.Errorf("%s %q: refused %+v", c.rule, c.v, got)
		case c.code != "" && (len(got) != 1 || string(got[0].Code) != c.code || !strings.Contains(got[0].Message, c.frag) || got[0].Path != path):
			t.Errorf("%s %q: got %+v, want %s %q", c.rule, c.v, got, c.code, c.frag)
		}
		for _, r := range got {
			if !isSentence(r.Message) {
				t.Errorf("%s %q: %q is no sentence: start with a capital letter (a word, never a quoted value) and end with a full stop", c.rule, c.v, r.Message)
			}
		}
	}
}

// TestPlatformMapPatternsAreTheFieldRules: the platform map's limits and
// maxLifetime (ladder.schema.json) carry the quantity and lifetime field
// rules' own patterns, so a plan and a field check of one value agree.
func TestPlatformMapPatternsAreTheFieldRules(t *testing.T) {
	raw, err := os.ReadFile("../block/schema/ladder.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var quantities, lifetimes int
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if p, ok := x["pattern"].(string); ok {
				switch {
				case strings.Contains(p, "[KMGTPE]") || strings.Contains(p, "[eE]"):
					quantities++
					if p != quantity.String() {
						t.Errorf("a limit's pattern %q is not the quantity rule %q", p, quantity.String())
					}
				case strings.HasSuffix(p, "d$"):
					lifetimes++
					if p != lifetime.String() {
						t.Errorf("maxLifetime's pattern %q is not the lifetime rule %q", p, lifetime.String())
					}
				}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	walk(doc)
	if quantities != 5 || lifetimes != 1 {
		t.Fatalf("read %d quantity and %d lifetime patterns, want 5 and 1", quantities, lifetimes)
	}
}

// isSentence: a field message a form shows as it is, a word with a capital
// letter first and a full stop last.
func isSentence(m string) bool {
	return len(m) > 1 && m[0] >= 'A' && m[0] <= 'Z' && strings.HasSuffix(m, ".")
}

// TestFieldMessagesAreSentences: every field rule's refusal of a hostile
// value (a quote, a space, an empty one, a long one) is a sentence, so the
// one validator says it whole and no client renders it into one.
func TestFieldMessagesAreSentences(t *testing.T) {
	values := []string{"", " ", `"Bad Name"`, "Bad Name", "x", "1.0", "a=b=c", "acme/x:latest", strings.Repeat("é", 600), "oci://Acme/x:1"}
	for _, rule := range append(FieldRules, "nope") {
		for _, v := range values {
			for _, r := range CheckField(rule, "value", "thing", v, "Bad Name", "x") {
				if !isSentence(r.Message) {
					t.Errorf("%s %q: %q is no sentence", rule, v, r.Message)
				}
			}
		}
	}
}
