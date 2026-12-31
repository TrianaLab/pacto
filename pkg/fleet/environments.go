package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// environmentSynonyms canonicalizes an environment name found in a cluster or
// namespace name, so a cluster named eu-prod hosts production.
var environmentSynonyms = map[string]string{"prod": "production", "stage": "staging", "dev": "development"}

// CanonicalEnvironment is name with a synonym read as its canonical form:
// prod is production, stage staging and dev development.
func CanonicalEnvironment(name string) string {
	if c, ok := environmentSynonyms[name]; ok {
		return c
	}
	return name
}

// EnvironmentSynonyms is each synonym and its canonical form (prod is
// production), a copy: the words the dashboard's state table serves for
// CanonicalEnvironment (R15-fields).
func EnvironmentSynonyms() map[string]string { return maps.Clone(environmentSynonyms) }

// ProductionNames are the names production is called by on its own (its
// canonical form and each synonym of it), sorted: the words the dashboard's
// state table serves as production (R15-fields).
func ProductionNames() []string {
	out := []string{"production"}
	for k, v := range environmentSynonyms {
		if v == "production" {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// ProductionEnvironment says whether the environment name is production: its
// canonical form, or that of any dash-separated segment (prod-eu, eu-prod), is
// production or the canonical form of an entry of production (the published
// ClassPolicy.ProductionEnvironments, the last rung of the installation
// ladder among them). It is the one production predicate: the readiness gate,
// the provisioning floor and the fleet affected answer all read it.
// ponytail: name and chain based (PlanFor adds the chain end); if an
// organization calls production something that is neither its last rung nor
// a chain end, the upgrade path is a ladder rung flag.
func ProductionEnvironment(name string, production []string) bool {
	prod := func(n string) bool {
		c := CanonicalEnvironment(n)
		return c == "production" || slices.ContainsFunc(production, func(p string) bool { return p != "" && CanonicalEnvironment(p) == c })
	}
	return prod(name) || slices.ContainsFunc(strings.Split(name, "-"), prod)
}

// Environment check statuses (see [EnvironmentResult.Status]).
const (
	EnvironmentPass       = "pass"
	EnvironmentFail       = "fail"
	EnvironmentUnverified = "unverified"
	EnvironmentSkip       = "skip"
)

// notReadReason is why nothing was checked for a revision whose contract
// document could not be read at Build.
const notReadReason = "the contract document was not read, so nothing was checked"

// ValidationStage is one stage of the validation run Build performed on a
// revision: structural, cross-field, policy or environments. Reason says why a
// skipped stage did not run, or what it could not verify.
type ValidationStage struct {
	Name   string `json:"name"`
	Status string `json:"status" enum:"pass,fail,skip"`
	Reason string `json:"reason,omitempty"`
	// Unverified marks a skip from a stage that ran but could not check
	// everything: Reason says what it could not verify. A stage that never
	// ran is skipped without it.
	Unverified bool `json:"unverified,omitempty"`
}

// LocatedFinding is a validation finding about one environment, with the line
// and column it points at in the environment's values file when known.
type LocatedFinding struct {
	Code     finding.Code     `json:"code"`
	Severity finding.Severity `json:"severity"`
	Path     string           `json:"path"`
	Message  string           `json:"message"`
	File     string           `json:"file,omitempty"`
	Line     int              `json:"line,omitempty"`
	Column   int              `json:"column,omitempty"`
}

// LocatedFindingsPreview is a bounded preview of one environment's findings.
type LocatedFindingsPreview struct {
	Total     int              `json:"total"`
	Count     int              `json:"count"`
	Truncated bool             `json:"truncated"`
	Items     []LocatedFinding `json:"items"`
}

// EnvironmentResult is one declared environment (pactoVersion 2.3), the values
// file it names and what checking those values found. Status is pass when
// every value set was checked and none failed, fail on any error, unverified
// when a value set could not be checked (a missing observation, never a pass)
// and skip when the check did not run, with Reason saying why. Lifetime,
// Expires and Owner are declared (pactoVersion 2.4); Expired is inferred
// against an answer's asOf by [MarkExpired].
type EnvironmentResult struct {
	Name     string                 `json:"name"`
	File     string                 `json:"file"`
	Status   string                 `json:"status" enum:"pass,fail,unverified,skip"`
	Reason   string                 `json:"reason,omitempty"`
	Findings LocatedFindingsPreview `json:"findings"`
	Lifetime string                 `json:"lifetime" enum:"temporary,persistent,not-declared" doc:"Declared lifetime; not-declared when the environment declares none, never read as persistent"`
	Expires  string                 `json:"expires,omitempty" doc:"Declared RFC 3339 time a temporary environment is meant to end"`
	Owner    *contract.Owner        `json:"owner,omitempty" doc:"Declared owner of this environment"`
	Expired  bool                   `json:"expired,omitempty" doc:"Inferred: expires is at or before this answer's asOf. Nothing is deleted"`
	Offering string                 `json:"offering,omitempty" doc:"The declared reference of the offering that produces this environment's cluster; empty when no offering produces it"`
	// Sets and SetsUnread are read from the values file on a revision page
	// request only (see [withEnvironmentSets]); every other answer leaves them out.
	Sets       []EnvironmentSet `json:"sets,omitempty" doc:"Declared: each configuration value path this environment's values file sets, never the value; at most 200"`
	SetsTotal  int              `json:"setsTotal,omitempty" doc:"How many value paths the values file sets, when more than sets holds"`
	SetsUnread string           `json:"setsUnread,omitempty" doc:"Why the values file could not be read; which values it sets is then unknown"`
}

// EnvironmentSet is one configuration value path an environment's values file
// sets. It names the path only: the value itself, which may be a secret, is
// never carried.
type EnvironmentSet struct {
	Configuration string `json:"configuration"`
	Path          string `json:"path" doc:"Dotted path inside the configuration, as the schema properties name it"`
}

// LifetimeNotDeclared is [EnvironmentResult.Lifetime] for an environment that
// declares none.
const LifetimeNotDeclared = "not-declared"

// MarkExpired is a copy of rs with Expired set on each result whose expires is
// at or before asOf. A malformed or absent expires is never expired. Each
// owner is copied too, so the result never reaches the snapshot.
func MarkExpired(rs []EnvironmentResult, asOf time.Time) []EnvironmentResult {
	if rs == nil {
		return nil
	}
	out := make([]EnvironmentResult, len(rs))
	for i, r := range rs {
		r.Expired = contract.Environment{Expires: r.Expires}.ExpiredAt(asOf)
		r.Owner = cloneOwnerPtr(r.Owner)
		out[i] = r
	}
	return out
}

// cloneOwnerPtr deep-copies an optional owner.
func cloneOwnerPtr(o *contract.Owner) *contract.Owner {
	if o == nil {
		return nil
	}
	c := cloneOwner(*o)
	return &c
}

// EnvironmentsPreview is a bounded preview of a revision's environments.
type EnvironmentsPreview struct {
	Total     int                 `json:"total"`
	Count     int                 `json:"count"`
	Truncated bool                `json:"truncated"`
	Items     []EnvironmentResult `json:"items"`
	// Failed, Unverified and Skipped count EVERY environment by status, not
	// the preview, so a summary never reads a truncated list as all passed.
	Failed     int `json:"failed"`
	Unverified int `json:"unverified"`
	Skipped    int `json:"skipped"`
}

// StageSummaries drops each stage's findings: they are already the revision's
// Validation, and the summary only says which stage ran and how it ended.
func StageSummaries(stages []validation.Stage) []ValidationStage {
	out := make([]ValidationStage, len(stages))
	for i, st := range stages {
		out[i] = ValidationStage{Name: st.Name, Status: st.Status, Reason: st.Reason,
			Unverified: st.Status == validation.StageSkip && len(st.Warnings) > 0}
	}
	return out
}

// EnvironmentResults reads each declared environment's verdict back out of the
// validation stages: every finding whose path is under environments[i], from
// any stage, belongs to environment i. The environments stage did not run when
// it is skipped with nothing reported; a run that could not verify a value set
// is skipped too, but it always carries the ENVIRONMENT_VALUES_UNVERIFIED
// warning that says so. A nil stages means the document was never validated.
func EnvironmentResults(envs []contract.Environment, stages []validation.Stage) []EnvironmentResult {
	if len(envs) == 0 {
		return nil
	}
	ran, reason := false, notReadReason
	if n := len(stages); n > 0 {
		last := stages[n-1]
		ran = last.Status != validation.StageSkip || len(last.Warnings) > 0
		reason = last.Reason
	}
	out := make([]EnvironmentResult, len(envs))
	for i, env := range envs {
		prefix := fmt.Sprintf("environments[%d]", i)
		var located []LocatedFinding
		failed, unverified := false, false
		for _, st := range stages {
			for _, e := range st.Errors {
				if underPath(e.Path, prefix) {
					failed = true
					located = append(located, LocatedFinding{Code: finding.Code(e.Code), Severity: finding.SeverityFor(finding.Code(e.Code), true),
						Path: e.Path, Message: e.Message, File: e.File, Line: e.Line, Column: e.Column})
				}
			}
			for _, w := range st.Warnings {
				if underPath(w.Path, prefix) {
					unverified = unverified || w.Code == string(finding.CodeEnvironmentValuesUnverified)
					located = append(located, LocatedFinding{Code: finding.Code(w.Code), Severity: finding.SeverityFor(finding.Code(w.Code), true),
						Path: w.Path, Message: w.Message})
				}
			}
		}
		r := EnvironmentResult{Name: env.Name, File: env.File, Status: EnvironmentPass,
			Lifetime: cmp.Or(env.Lifetime, LifetimeNotDeclared), Expires: env.Expires, Owner: cloneOwnerPtr(env.Owner)}
		if env.Offering != nil {
			r.Offering = env.Offering.Ref
		}
		switch {
		case failed:
			r.Status = EnvironmentFail
		case !ran:
			r.Status, r.Reason = EnvironmentSkip, reason
		case unverified:
			r.Status = EnvironmentUnverified
		}
		items, total, trunc := boundSlice(located, MaxDetailPreview)
		r.Findings = LocatedFindingsPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
		out[i] = r
	}
	return out
}

// underPath reports whether path is prefix itself or a field or element under it.
func underPath(path, prefix string) bool {
	rest, ok := strings.CutPrefix(path, prefix)
	return ok && (rest == "" || rest[0] == '.' || rest[0] == '[')
}

// environmentsPreview bounds a revision's environments, copying each one's
// findings so a caller cannot reach the snapshot through them.
func environmentsPreview(rs []EnvironmentResult) EnvironmentsPreview {
	items, total, trunc := boundSlice(rs, MaxDetailPreview)
	for i := range items {
		items[i].Findings.Items = append([]LocatedFinding{}, items[i].Findings.Items...)
		items[i].Owner = cloneOwnerPtr(items[i].Owner)
	}
	p := EnvironmentsPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
	for _, r := range rs {
		switch r.Status {
		case EnvironmentFail:
			p.Failed++
		case EnvironmentUnverified:
			p.Unverified++
		case EnvironmentSkip:
			p.Skipped++
		}
	}
	return p
}

// withEnvironmentSets reads each environment's values file from rev's bundle
// and records which configuration value paths it sets (never the values), so
// a page can tell a value set by the file from a schema default. An
// environment with no file sets nothing; a file that cannot be read or parsed
// says why, and its sets are unknown. rs must already be a copy (see
// [environmentsPreview]).
func withEnvironmentSets(rev *ContractRevision, rs []EnvironmentResult) {
	for i := range rs {
		if rs[i].File == "" {
			continue
		}
		data, reason := readBundleFile(rev, rs[i].File, maxSchemaBytes)
		var values map[string]any
		if reason == "" {
			var err error
			if values, err = contract.ParseEnvironmentValues(data); err != nil {
				reason = "the values file could not be parsed: " + err.Error()
			}
		}
		if reason != "" {
			rs[i].SetsUnread = capLen(reason, maxRuntimeValueLen)
			continue
		}
		var sets []EnvironmentSet
		for _, cfg := range slices.Sorted(maps.Keys(values)) {
			for _, path := range valuePaths("", values[cfg]) {
				sets = append(sets, EnvironmentSet{Configuration: capLen(cfg, maxRuntimeKeyLen), Path: capLen(path, maxRuntimeKeyLen)})
			}
		}
		var trunc bool
		rs[i].Sets, rs[i].SetsTotal, trunc = boundSlice(sets, MaxDetailPreview)
		if !trunc {
			rs[i].SetsTotal = 0
		}
	}
}

// valuePaths is every leaf path of a values tree in dotted form, sorted, the
// way schema properties are flattened (a nested object recurses, anything
// else is a leaf).
// ponytail: walks the whole file; it is already bounded by maxSchemaBytes.
func valuePaths(prefix string, v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		if prefix == "" {
			return nil
		}
		return []string{prefix}
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, valuePaths(strings.TrimPrefix(prefix+"."+k, "."), m[k])...)
	}
	return out
}
