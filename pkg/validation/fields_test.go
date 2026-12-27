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
	}{
		{RuleName, "cluster", "", "ParameterRequired", "give the cluster a name"},
		{RuleName, "cluster", strings.Repeat("a", 64), "NameInvalid", "at most 63 characters"},
		{RuleName, "cluster", "EU_West", "NameInvalid", `"EU_West" is no cluster name`},
		{RuleName, "cluster", "eu-west", "", ""},
		{RuleReason, "why you reject it", "  ", "ReasonRequired", "say why you reject it"},
		{RuleReason, "why you reject it", strings.Repeat("é", MaxReason+1), "ArgumentInvalid", "at most 500 characters"},
		{RuleReason, "why you reject it", "ok", "", ""},
		{RuleSelector, "the clusters", "region", "ParameterOutOfRange", "label=value"},
		{RuleSelector, "the clusters", "region=eu=x", "ParameterOutOfRange", "label=value"},
		{RuleSelector, "the clusters", "re gion=eu", "ParameterOutOfRange", "label=value"},
		{RuleSelector, "the clusters", "region=eu", "", ""},
		{FieldRule("nope"), "", "", "ArgumentInvalid", "no field rule"},
	} {
		got, path := CheckField(c.rule, "value", c.what, c.v), "value"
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
