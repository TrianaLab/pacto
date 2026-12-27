package validation

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The field rules (R15-forms, RC05): the one judge of a name and of a
// reason, whichever surface takes the value. A write refuses with them, the
// CLI and MCP run them, and the dashboard's field check (POST
// /api/field-check) serves them as a person types, so no surface keeps a
// copy of its own.

// FieldRule names one field rule.
type FieldRule string

// The field rules.
const (
	// RuleName is a Kubernetes name (an RFC 1123 label): a cluster, an
	// environment, a service, a team, a data source.
	RuleName FieldRule = "name"
	// RuleReason is the reason a record keeps: an exception, a rejection, a
	// VEX statement, a day-2 operation.
	RuleReason FieldRule = "reason"
	// RuleSelector is a cluster label selector, label=value: where an
	// environment runs when no cluster is named.
	RuleSelector FieldRule = "selector"
)

// FieldRules is every field rule, in order.
var FieldRules = []FieldRule{RuleName, RuleReason, RuleSelector}

// MaxReason is the longest reason a record keeps, in characters.
const MaxReason = 500

// NameRefusal refuses v as the name of what (a cluster, an environment):
// empty, longer than 63 characters or not lower-case letters, digits and
// dashes starting and ending with a letter or digit. nil when it holds.
func NameRefusal(path, what, v string) *refusal.Refusal {
	t := strings.TrimSpace(v)
	switch {
	case t == "":
		return refusal.New(refusal.ParameterRequired, path, "give the "+what+" a name")
	case len(t) > k8sname.MaxLabel:
		return refusal.New(refusal.NameInvalid, path, fmt.Sprintf("a %s name has at most %d characters, and this one has %d", what, k8sname.MaxLabel, len(t)))
	case !k8sname.Label(t):
		return refusal.New(refusal.NameInvalid, path, fmt.Sprintf("%q is no %s name: use lower-case letters, digits and dashes, starting and ending with a letter or digit", t, what))
	}
	return nil
}

// ReasonRefusal refuses v as the reason a record keeps: empty or longer
// than MaxReason characters. ask is what the reason answers (why the
// vulnerability is accepted). nil when it holds.
func ReasonRefusal(path, ask, v string) *refusal.Refusal {
	t := strings.TrimSpace(v)
	switch {
	case t == "":
		return refusal.New(refusal.ReasonRequired, path, "say "+ask+": the record keeps it")
	case utf8.RuneCountInString(t) > MaxReason:
		return refusal.New(refusal.ArgumentInvalid, path, fmt.Sprintf("say %s in at most %d characters", ask, MaxReason))
	}
	return nil
}

// SelectorRefusal refuses v as a cluster label selector: one label and one
// value, label=value, neither empty nor holding a space. what names what the
// selector picks (the clusters an environment runs on). nil when it holds.
func SelectorRefusal(path, what, v string) *refusal.Refusal {
	label, value, ok := strings.Cut(strings.TrimSpace(v), "=")
	if !ok || label == "" || value == "" || strings.Contains(value, "=") || strings.ContainsAny(label+value, " \t\n") {
		return refusal.New(refusal.ParameterOutOfRange, path, fmt.Sprintf("name %s as label=value, such as region=eu, not %q", what, strings.TrimSpace(v)))
	}
	return nil
}

// CheckField is rule's verdict on v, at path, for what (a name's subject or
// a reason's question): none when it holds, else its one refusal.
func CheckField(rule FieldRule, path, what, v string) []refusal.Refusal {
	var r *refusal.Refusal
	switch rule {
	case RuleName:
		r = NameRefusal(path, what, v)
	case RuleReason:
		r = ReasonRefusal(path, what, v)
	case RuleSelector:
		r = SelectorRefusal(path, what, v)
	default:
		r = refusal.New(refusal.ArgumentInvalid, "rule", fmt.Sprintf("%q is no field rule", rule))
	}
	if r == nil {
		return nil
	}
	return []refusal.Refusal{*r}
}
