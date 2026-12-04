package fleet

import (
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The states of an environment target (see [EnvironmentTarget.State]).
const (
	TargetAvailable   = "available"
	TargetRisk        = "risk"
	TargetUnavailable = "unavailable"
	TargetUnknown     = "unknown"
)

// EnvironmentTarget is one value of an environment offering's target
// parameter: the ProviderConfig it maps to and whether an environment can
// use it, with why and what a person does next.
type EnvironmentTarget struct {
	Parameter      string `json:"parameter" doc:"The configuration parameter whose enum lists the targets, in dot notation"`
	Name           string `json:"name" doc:"The target: the enum value, which names the ProviderConfig"`
	ProviderConfig string `json:"providerConfig" doc:"The ProviderConfig the target maps to, as <apiVersion>/<kind>/<name>"`
	State          string `json:"state" enum:"available,risk,unavailable,unknown" doc:"available: it exists with federated identity; risk: it holds static keys an admin allowed, or runs outside profile platform; unavailable: it is missing or holds static keys profile platform refuses; unknown: Pacto could not read it, which never counts as available"`
	Code           string `json:"code,omitempty" doc:"The refusal code of an unavailable target: ProviderConfigMissing or StaticCredentialsRefused"`
	Reason         string `json:"reason"`
	Next           string `json:"next,omitempty"`
}

// OfferingTargets are the targets of an environment offering's newest
// revision, judged against the ProviderConfigs the installations in the
// caller's view advertised, with when the oldest of those was read and
// whether every target could be judged.
type OfferingTargets struct {
	Items        []EnvironmentTarget `json:"items" nullable:"false"`
	AsOf         *time.Time          `json:"asOf,omitempty" doc:"When the oldest ProviderConfig read the states rest on was taken; absent when none was read"`
	Completeness Completeness        `json:"completeness" doc:"partial when some target is unknown"`
}

// EnvironmentTargets are the targets of offering (see [OfferingTargets])
// at its first provider, by key, whose newest readable revision produces a
// cluster; nil when none does or that revision marks no parameter with
// envoffering.KeywordProviderConfig (its targets need no ProviderConfig).
// ponytail: one provider speaks for an environment offering; judge each
// provider when one offering has several cluster-producing providers.
func (q *Query) EnvironmentTargets(offering string) *OfferingTargets {
	var keys []ServiceKey
	for k, s := range q.snap.Services {
		if offering != "" && s.Offering == offering && !s.Inferred() {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		if rev := newestReadable(q.revisionsOf(q.snap.Services[k])); rev != nil && envoffering.Produces(rev.Contract) {
			return q.revisionTargets(rev)
		}
	}
	return nil
}

// revisionTargets judges each target of rev's configuration schemas; nil
// when they mark no parameter. A schema that cannot be read, or whose mark
// is open, adds no target: acceptance refuses it already.
func (q *Query) revisionTargets(rev *ContractRevision) *OfferingTargets {
	var targets []envoffering.Target
	for _, cfg := range rev.Contract.Configurations {
		from, path := rev, cfg.Schema
		if cfg.Ref != "" {
			from, path = refSchemaFile(q.snap, rev, cfg.Name)
		}
		if doc, why := schemaDoc(from, path); why == "" {
			ts, _ := envoffering.TargetParameters(doc)
			targets = append(targets, ts...)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	out := &OfferingTargets{Items: make([]EnvironmentTarget, 0, len(targets)), Completeness: CompletenessComplete}
	for _, t := range targets {
		et := q.judgeTarget(t)
		if et.State == TargetUnknown {
			out.Completeness = CompletenessPartial
		}
		out.Items = append(out.Items, et)
	}
	for _, o := range q.snap.providerConfigs {
		if out.AsOf == nil || o.AsOf.Before(*out.AsOf) {
			at := o.AsOf
			out.AsOf = &at
		}
	}
	return out
}

// targetRank orders states from the best: the best any installation gives
// a target speaks for it.
var targetRank = []string{TargetAvailable, TargetRisk, TargetUnknown, TargetUnavailable}

// judgeTarget is t judged against every installation's observation: the
// best state any gives. No observation, or one hidden from the caller,
// leaves a target that is not available unknown, never missing.
// ponytail: the best installation speaks; pick the installation that
// provisions the environment when several advertise ProviderConfigs.
func (q *Query) judgeTarget(t envoffering.Target) EnvironmentTarget {
	ref := envoffering.KindOf(t.APIVersion, t.Kind) + "/" + t.Name
	best := EnvironmentTarget{State: TargetUnknown, Reason: "no installation in your view advertises the ProviderConfigs it read",
		Next: "list " + apiGroupOf(t.APIVersion) + " ProviderConfigs in platform.environments.providerConfigResources so the operator reads them"}
	seen := false
	for _, o := range q.snap.providerConfigs {
		et := observedTarget(t, o)
		if !seen || slices.Index(targetRank, et.State) < slices.Index(targetRank, best.State) {
			best, seen = et, true
		}
	}
	if q.snap.providerConfigsHidden && best.State != TargetAvailable && best.State != TargetRisk {
		best = EnvironmentTarget{State: TargetUnknown, Reason: "an installation outside your view may hold it",
			Next: "ask with a view that may read every installation"}
	}
	best.Parameter, best.Name, best.ProviderConfig = t.Parameter, t.Name, ref
	return best
}

// observedTarget is t judged against the one observation o.
func observedTarget(t envoffering.Target, o ProviderConfigObservation) EnvironmentTarget {
	kind := envoffering.KindOf(t.APIVersion, t.Kind)
	switch {
	case o.Stale:
		return EnvironmentTarget{State: TargetUnknown, Reason: "the ProviderConfigs read in cluster " + o.Cluster + " are stale",
			Next: "check the Pacto operator in cluster " + o.Cluster + " still detects"}
	case !slices.Contains(o.Kinds, kind):
		return EnvironmentTarget{State: TargetUnknown, Reason: "the operator in cluster " + o.Cluster + " did not list " + kind + " in full",
			Next: "list " + apiGroupOf(t.APIVersion) + " ProviderConfigs in platform.environments.providerConfigResources so the operator reads them"}
	}
	i := slices.IndexFunc(o.Rows, func(r envoffering.ProviderConfigRow) bool {
		return r.APIVersion == t.APIVersion && r.Kind == t.Kind && r.Name == t.Name
	})
	if i < 0 {
		return refusedTarget(refusal.ProviderConfigMissing, t.Name, "ProviderConfig "+t.Name+" does not exist in cluster "+o.Cluster)
	}
	switch r := o.Rows[i]; {
	case r.Federation == envoffering.Federated:
		return EnvironmentTarget{State: TargetAvailable, Reason: "it exists with federated identity (" + r.Source + ")"}
	case r.Federation == envoffering.Static && r.StaticAllowed:
		return EnvironmentTarget{State: TargetRisk, Reason: "it holds static keys, which an admin allowed in platform.environments.allowStaticCredentials",
			Next: "switch it to federated identity"}
	case r.Federation == envoffering.Static && o.Platform:
		return refusedTarget(refusal.StaticCredentialsRefused, t.Name, "it holds static keys, which profile platform refuses")
	case r.Federation == envoffering.Static:
		return EnvironmentTarget{State: TargetRisk, Reason: "it holds static keys; cluster " + o.Cluster + " runs outside profile platform",
			Next: "switch it to federated identity"}
	}
	return EnvironmentTarget{State: TargetUnknown, Reason: "its credential source '" + o.Rows[i].Source + "' is not one Pacto knows",
		Next: "switch it to a federated credential source"}
}

// refusedTarget is an unavailable target refused with code, the catalog's
// next step naming the ProviderConfig name.
func refusedTarget(code refusal.Code, name, reason string) EnvironmentTarget {
	e, _ := refusal.Lookup(code)
	return EnvironmentTarget{State: TargetUnavailable, Code: string(code), Reason: reason, Next: strings.ReplaceAll(e.Next, "<name>", name)}
}

// apiGroupOf is the API group of a ProviderConfig's apiVersion.
func apiGroupOf(apiVersion string) string {
	g, _, _ := strings.Cut(apiVersion, "/")
	return g
}
