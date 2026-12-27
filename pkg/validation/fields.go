package validation

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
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
	// RuleVersion is a release version, MAJOR.MINOR.PATCH: what an
	// accepted offering or a new block publishes as.
	RuleVersion FieldRule = "version"
	// RuleOCIRef is an OCI reference naming its registry and repository,
	// with an optional tag or digest: what an import copies.
	RuleOCIRef FieldRule = "ociRef"
	// RuleChartRepo is where a chart is pushed: oci://<registry>/<path>,
	// with no tag or digest (pacto export helm --push).
	RuleChartRepo FieldRule = "chartRepo"
	// RuleChartRef is a Helm chart a wrap starts from:
	// <repository>/<name>:<version> or oci://<host>/<path>/<name>:<version>,
	// with a version Pacto pins.
	RuleChartRef FieldRule = "chartRef"
	// RuleLabel is a label a person gives what they keep (a saved view):
	// at most MaxLabel characters.
	RuleLabel FieldRule = "label"
	// RuleEntity is a value that names an entity Pacto reads (a team, a
	// cluster, an environment, a service, an offering): judged against the
	// names the caller passes as held, the ones the reader reads.
	RuleEntity FieldRule = "entity"
)

// FieldRules is every field rule, in order.
var FieldRules = []FieldRule{RuleName, RuleReason, RuleSelector, RuleVersion, RuleOCIRef, RuleChartRepo, RuleChartRef, RuleLabel, RuleEntity}

// MaxReason is the longest reason a record keeps, in characters.
const MaxReason = 500

// MaxLabel is the longest label a person gives what they keep, in
// characters.
const MaxLabel = 60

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

// VersionRefusal refuses v as the release version what publishes as: empty,
// or anything but MAJOR.MINOR.PATCH (no prerelease, no build). nil when it
// holds.
func VersionRefusal(path, what, v string) *refusal.Refusal {
	t := strings.TrimSpace(v)
	if t == "" {
		return refusal.New(refusal.VersionRequired, path, "give "+what+" a version: MAJOR.MINOR.PATCH, such as 1.0.0")
	}
	if sv, err := semver.Parse(t, semver.Strict); err != nil || sv.Prerelease() != "" || sv.Metadata() != "" {
		return refusal.New(refusal.VersionConflict, path, fmt.Sprintf("%s is no release version: write MAJOR.MINOR.PATCH, such as 1.0.0", t))
	}
	return nil
}

// OCIRefRefusal refuses v as the OCI reference of what: one that names no
// registry and repository (oci:// optional, a tag or digest after it).
// nil when it holds.
func OCIRefRefusal(path, what, v string) *refusal.Refusal {
	t := contract.TrimOCIScheme(strings.TrimSpace(v))
	if _, err := contract.ParseOCIReference(t); err != nil || !strings.ContainsAny(t[:strings.Index(t, "/")], ".:") && !strings.HasPrefix(t, "localhost/") {
		return refusal.New(refusal.ArgumentInvalid, path, fmt.Sprintf("an OCI reference of %s names its registry and repository, such as ghcr.io/acme/adapters/postgresql@sha256:…, not %q", what, t))
	}
	return nil
}

// ChartRepoRefusal refuses v as where a chart is pushed: anything but
// oci://<registry>/<path> with no tag or digest (the chart is pushed as
// <path>/<name>:<version>). nil when it holds.
func ChartRepoRefusal(path, v string) *refusal.Refusal {
	t := strings.TrimSpace(v)
	loc, ok := strings.CutPrefix(t, contract.OCIScheme)
	if ref, err := contract.ParseOCIReference(loc); !ok || err != nil || ref.Tag != "" || ref.Digest != "" || loc != strings.ToLower(loc) {
		return refusal.New(refusal.ArgumentInvalid, path, fmt.Sprintf("%q is no oci://<registry>/<path> in lowercase without a tag or digest: the chart is pushed as <path>/<name>:<version>", t))
	}
	return nil
}

// chartRef reads a chart reference: the repository (oci:// optional), the
// chart's name and its version, a leading v aside.
var chartRef = regexp.MustCompile(`(?i)^((?:oci://)?[^\s:@]+)/([a-z0-9][a-z0-9._-]*)(?::v?([\w.+-]+))?$`)

// ChartRefRefusal refuses v as the Helm chart a wrap starts from: one that
// names no repository and chart (OfferingWithoutProducer), or no version
// starting with a digit (ProducerVersionMissing: Pacto pins a version and
// never follows latest). nil when it holds.
func ChartRefRefusal(path, v string) *refusal.Refusal {
	t := strings.TrimSpace(v)
	m := chartRef.FindStringSubmatch(t)
	switch {
	case m == nil:
		return refusal.New(refusal.OfferingWithoutProducer, path, "Pacto cannot read a chart in "+t+": write the repository and the name, for example bitnami/redis:19.0.1, or an oci:// address.")
	case m[3] == "" || m[3][0] < '0' || m[3][0] > '9':
		return refusal.New(refusal.ProducerVersionMissing, path, "Add a version, for example "+m[1]+"/"+m[2]+`:1.0.0. Pacto never follows "latest".`)
	}
	return nil
}

// LabelRefusal refuses v as a label a person gives what they keep: longer
// than MaxLabel characters. nil when it holds.
func LabelRefusal(path, v string) *refusal.Refusal {
	if n := utf8.RuneCountInString(strings.TrimSpace(v)); n > MaxLabel {
		return refusal.New(refusal.ArgumentInvalid, path, fmt.Sprintf("use at most %d characters, not %d", MaxLabel, n))
	}
	return nil
}

// SameName is the one name identity: names compare trimmed and case
// folded, so a near miss (staging-2) is another name and Staging is staging.
func SameName(a, b string) bool {
	a = strings.TrimSpace(a)
	return a != "" && strings.EqualFold(a, strings.TrimSpace(b))
}

// TakenRefusal refuses v as the name of a new what when held holds it
// already (SameName). nil when it is free.
func TakenRefusal(path, what, v string, held []string) *refusal.Refusal {
	if i := slices.IndexFunc(held, func(h string) bool { return SameName(h, v) }); i >= 0 {
		return refusal.New(refusal.NameTaken, path, fmt.Sprintf("%s already names another %s: pick a new name", strings.TrimSpace(held[i]), what))
	}
	return nil
}

// EntityRefusal refuses v as the name of a what Pacto reads when known,
// every name it reads, holds no such name. An empty v is no name yet.
func EntityRefusal(path, what, v string, known []string) *refusal.Refusal {
	if strings.TrimSpace(v) == "" || slices.ContainsFunc(known, func(k string) bool { return SameName(k, v) }) {
		return nil
	}
	return refusal.New(refusal.NotFound, path, fmt.Sprintf("no %s is called %s: pick one Pacto reads", what, strings.TrimSpace(v)))
}

// CheckField is rule's verdict on v, at path, for what (a name's subject or
// a reason's question): none when it holds, else its one refusal. held are
// the names already taken, for a name or a label (NameTaken), and the names
// Pacto reads, for an entity.
func CheckField(rule FieldRule, path, what, v string, held ...string) []refusal.Refusal {
	var r *refusal.Refusal
	switch rule {
	case RuleName:
		r = cmpRefusal(NameRefusal(path, what, v), TakenRefusal(path, what, v, held))
	case RuleReason:
		r = ReasonRefusal(path, what, v)
	case RuleSelector:
		r = SelectorRefusal(path, what, v)
	case RuleVersion:
		r = VersionRefusal(path, what, v)
	case RuleOCIRef:
		r = OCIRefRefusal(path, what, v)
	case RuleChartRepo:
		r = ChartRepoRefusal(path, v)
	case RuleChartRef:
		r = ChartRefRefusal(path, v)
	case RuleLabel:
		r = cmpRefusal(LabelRefusal(path, v), TakenRefusal(path, what, v, held))
	case RuleEntity:
		r = EntityRefusal(path, what, v, held)
	default:
		r = refusal.New(refusal.ArgumentInvalid, "rule", fmt.Sprintf("%q is no field rule", rule))
	}
	if r == nil {
		return nil
	}
	return []refusal.Refusal{*r}
}

// cmpRefusal is the first refusal that is not nil.
func cmpRefusal(rs ...*refusal.Refusal) *refusal.Refusal {
	for _, r := range rs {
		if r != nil {
			return r
		}
	}
	return nil
}
