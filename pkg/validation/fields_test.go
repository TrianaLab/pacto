package validation

import (
	"strings"
	"testing"
)

// TestFieldRules (R15-forms): each field rule refuses what it must with its
// code and lets what it must through; an unknown rule is refused.
func TestFieldRules(t *testing.T) {
	for _, c := range []struct {
		rule       FieldRule
		what, v    string
		code, frag string
		held       []string
	}{
		{RuleName, "cluster", "", "ParameterRequired", "give the cluster a name", nil},
		{RuleName, "cluster", strings.Repeat("a", 64), "NameInvalid", "at most 63 characters", nil},
		{RuleName, "cluster", "EU_West", "NameInvalid", `"EU_West" is no cluster name`, nil},
		{RuleName, "cluster", "eu-west", "", "", nil},
		{RuleReason, "why you reject it", "  ", "ReasonRequired", "say why you reject it", nil},
		{RuleReason, "why you reject it", strings.Repeat("é", MaxReason+1), "ArgumentInvalid", "at most 500 characters", nil},
		{RuleReason, "why you reject it", "ok", "", "", nil},
		{RuleSelector, "the clusters", "region", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "region=eu=x", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "re gion=eu", "ParameterOutOfRange", "label=value", nil},
		{RuleSelector, "the clusters", "region=eu", "", "", nil},
		{RuleName, "cluster", " eu-west ", "NameTaken", "EU-West already names another cluster", []string{"hub", "EU-West"}},
		{RuleName, "cluster", "eu-west-2", "", "", []string{"eu-west"}},
		{RuleVersion, "the offering", " ", "VersionRequired", "give the offering a version", nil},
		{RuleVersion, "the offering", "1.0", "VersionConflict", "1.0 is no release version", nil},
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
		{RuleLabel, "saved view", "prod errors", "NameTaken", "Prod errors already names another saved view", []string{"Prod errors"}},
		{RuleLabel, "saved view", "prod errors", "", "", []string{"prod"}},
		{RuleEntity, "team", "billing", "NotFound", "no team is called billing", []string{"payments"}},
		{RuleEntity, "team", "Payments", "", "", []string{"payments"}},
		{RuleEntity, "team", " ", "", "", nil},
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
	}
}
