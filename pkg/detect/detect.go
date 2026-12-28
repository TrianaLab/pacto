// Package detect is the wire format of what the Pacto operator detects in a
// cluster: the registry most namespaces pull from, the cloud, a sign-in
// provider, an exposure controller, the Prometheus Operator and the node
// kernels. The operator writes one Result into its <fullname>-detected
// ConfigMap; the fleet, the dashboard and the CLI read it back as inferred
// provider rows. Everything here is a proposal: nothing in it turns a feature
// on, and it never makes an answer partial.
package detect

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// SchemaVersion is the major version of the format this package writes. A
// Result of another major is refused; unknown fields of this one are ignored.
const SchemaVersion = "1"

// The ConfigMap the operator writes: the key that holds the Result, the field
// manager it applies with and the label it sets. A reader trusts a ConfigMap
// only when that manager owns its data and the label is set.
const (
	ConfigMapKey   = "detected.json"
	FieldManager   = "pacto-detection"
	ManagedByLabel = "app.kubernetes.io/managed-by"
	ManagedBy      = "pacto"
	// LegacyManagedBy is the managed-by value releases before core 5 wrote;
	// a reader still trusts it. ponytail: drop it at core 6.
	LegacyManagedBy = "pacto-operator"
)

// IsManagedBy reports whether v is a managed-by value the operator writes,
// the current one or the legacy one.
func IsManagedBy(v string) bool { return v == ManagedBy || v == LegacyManagedBy }

// StaleAfter is how old a Result may be before its rows read stale: three
// detection intervals.
const StaleAfter = 15 * time.Minute

// MaxFutureSkew is how far ahead of the reader's clock a Result's AsOf may be
// before the reader refuses it as invalid.
const MaxFutureSkew = 2 * time.Minute

// Completeness of one entry.
const (
	Complete = "complete"
	Partial  = "partial"
	Unknown  = "unknown"
)

// Bounds a hand-edited ConfigMap cannot exceed once decoded.
const (
	MaxEntries = 26
	MaxDetails = 5
	MaxRunes   = 256
	// MaxNamed caps the namespaces and the objects of one entry.
	MaxNamed = 50
	// MaxManagedResources caps the managed resources of one Result, about
	// 400 bytes each inside the 1 MiB ConfigMap; past it
	// ManagedResourcesTotal counts the rest. ponytail: one ConfigMap per
	// cluster, page into more ConfigMaps if real clusters hit the cap.
	MaxManagedResources = 500
	// MaxSecretRefs caps the Secret refs of one Result, about 120 bytes
	// each. ponytail: same ceiling and upgrade path as MaxManagedResources.
	MaxSecretRefs = 2000
	// MaxBrownfieldTargets bounds Result.Brownfield.
	MaxBrownfieldTargets = 500
	// MaxOfferingResources caps the offering resources of one Result, about
	// 250 bytes each. ponytail: same ceiling and upgrade path as
	// MaxManagedResources.
	MaxOfferingResources = 500
)

// Result is one detection run.
type Result struct {
	// FromCluster is whether the reader read this Result from the
	// operator's ConfigMap in the cluster, never from a file; the bytes
	// cannot set it (sec-c SEC-C3-AGENT-04).
	FromCluster   bool      `json:"-"`
	SchemaVersion string    `json:"schemaVersion"`
	AsOf          time.Time `json:"asOf"`
	// Cluster is the id of the cluster the operator read.
	Cluster string `json:"cluster,omitempty"`
	// ClusterName is the cluster's display name, so a row read with no
	// Kubernetes source to name the cluster still reads as a name.
	ClusterName string `json:"clusterName,omitempty"`
	// Namespaces is the watched scope of a namespace-list install, empty when
	// the operator reads every namespace.
	Namespaces []string `json:"namespaces,omitempty"`
	Entries    []Entry  `json:"entries"`
	// Installation is what the operator was configured with; nil from an
	// operator that predates it.
	Installation *Installation `json:"installation,omitempty"`
	// ManagedResources are the managed cloud resources the operator read,
	// names only, at most [MaxManagedResources].
	ManagedResources []fleet.RawManagedResource `json:"managedResources,omitempty"`
	// ManagedResourcesTotal is how many managed resources the operator
	// found, more than ManagedResources when the list is capped.
	ManagedResourcesTotal int `json:"managedResourcesTotal,omitempty"`
	// ManagedResourcesUnclassified is how many managed resources the
	// operator skipped because no catalog row names their kind or type.
	ManagedResourcesUnclassified int `json:"managedResourcesUnclassified,omitempty"`
	// SecretRefs are the Secret names the running pods reference, names
	// only, at most [MaxSecretRefs].
	SecretRefs []fleet.RawSecretRef `json:"secretRefs,omitempty"`
	// SecretRefsTotal is how many Secret refs the operator found, more than
	// SecretRefs when the list is capped; a run that sampled the pods
	// counts at least one more, since it did not read them all.
	SecretRefsTotal int `json:"secretRefsTotal,omitempty"`
	// Brownfield are the composite kinds the cluster's XRDs define, each
	// with the hashes of its XRD and Compositions as read now, at most
	// [MaxBrownfieldTargets]: what a brownfield conformance proof is judged
	// against for drift. Hashes only, never a spec.
	Brownfield []fleet.BrownfieldTarget `json:"brownfield,omitempty"`
	// OfferingResources are the Crossplane XRs and claims the operator read,
	// each under the offering slug of its XRD, names only, at most
	// [MaxOfferingResources].
	OfferingResources []fleet.RawOfferingResource `json:"offeringResources,omitempty"`
	// OfferingResourcesTotal is how many the operator found, more than
	// OfferingResources when the list is capped.
	OfferingResourcesTotal int `json:"offeringResourcesTotal,omitempty"`
}

// ManagedCapped is whether res found more managed resources than it lists.
func (res Result) ManagedCapped() bool {
	return res.ManagedResourcesTotal > len(res.ManagedResources)
}

// OfferingResourcesCapped is whether res found more offering resources than it lists.
func (res Result) OfferingResourcesCapped() bool {
	return res.OfferingResourcesTotal > len(res.OfferingResources)
}

// SecretRefsCapped is whether res found more Secret refs than it lists.
func (res Result) SecretRefsCapped() bool {
	return res.SecretRefsTotal > len(res.SecretRefs)
}

// Entry is one thing the operator detected. Kind is an open string:
// registry, cloud, sign-in, exposure, metrics and nodes today.
type Entry struct {
	Kind         string `json:"kind"`
	Value        string `json:"value,omitempty"`
	Evidence     string `json:"evidence,omitempty"`
	Source       string `json:"source,omitempty"`
	Completeness string `json:"completeness"`
	Reason       string `json:"reason,omitempty"`
	// Hint is a command, value or configuration snippet for a person to
	// review; nothing runs it.
	Hint    string   `json:"hint,omitempty"`
	Details []string `json:"details,omitempty"`
	// Namespaces are the namespaces the entry's facts come from.
	Namespaces []string `json:"namespaces,omitempty"`
	// Objects are the namespaced objects the entry names, such as a Gateway.
	Objects []Object `json:"objects,omitempty"`
	// Scope is fleet.ScopeCluster for an entry built from a cluster-wide read;
	// an entry with no scope keeps its facts in its namespaces and objects.
	Scope string `json:"scope,omitempty"`
	// Endpoint is the in-cluster Service URL a live reader asks (see
	// [CheckEndpoint]); empty when the entry has none.
	Endpoint string `json:"endpoint,omitempty"`
}

// Object is one object an entry names.
type Object struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

// Decode reads a Result. Unknown fields are ignored, another major version is
// refused, and every string is cleaned of control and bidi characters and
// truncated, every list capped, so a hand-edited ConfigMap cannot flood an
// answer or a terminal.
func Decode(data []byte) (Result, error) {
	var res Result
	if err := json.Unmarshal(data, &res); err != nil {
		return Result{}, fmt.Errorf("decoding detection: %w", err)
	}
	if major, _, _ := strings.Cut(res.SchemaVersion, "."); major != SchemaVersion {
		return Result{}, fmt.Errorf("detection schema version %q is not %s", clean(res.SchemaVersion), SchemaVersion)
	}
	if err := checkInstallation(res.Installation); err != nil {
		return Result{}, err
	}
	sanitize(&res)
	return res, nil
}

// Encode writes res as the operator stores it: entries sorted by kind and
// every string cleaned the way [Decode] cleans it. A list longer than its
// bound is an error, so the operator never writes what a reader would cut.
func Encode(res Result) ([]byte, error) {
	if len(res.Entries) > MaxEntries {
		return nil, fmt.Errorf("detection has %s, more than %d", words.Count(len(res.Entries), "entry", "entries"), MaxEntries)
	}
	if err := checkResourceBounds(res); err != nil {
		return nil, err
	}
	for _, e := range res.Entries {
		if len(e.Details) > MaxDetails || len(e.Namespaces) > MaxNamed || len(e.Objects) > MaxNamed {
			return nil, fmt.Errorf("detection entry %q names more than its bounds allow", e.Kind)
		}
	}
	if err := checkInstallation(res.Installation); err != nil {
		return nil, err
	}
	if res.Installation != nil {
		// Decode only caps the profile, so an older reader keeps a newer
		// operator's Result; the operator never writes more than the cap.
		if n := len(res.Installation.Profile); n > MaxProfiles {
			return nil, fmt.Errorf("detection installation names %s, more than %d", words.Count(n, "profile", "profiles"), MaxProfiles)
		}
		if inst := res.Installation; len(inst.ProviderConfigs) > envoffering.MaxProviderConfigs || len(inst.ProviderConfigKinds) > envoffering.MaxProviderConfigs {
			return nil, fmt.Errorf("detection installation names %d ProviderConfigs and %s, more than %d",
				len(inst.ProviderConfigs), words.Count(len(inst.ProviderConfigKinds), "kind", "kinds"), envoffering.MaxProviderConfigs)
		}
		if o := res.Installation.Offerings; o != nil && len(o.Observed) > MaxObservedOfferings {
			return nil, fmt.Errorf("detection installation advertises %s, more than %d", words.Count(len(o.Observed), "offering", "offerings"), MaxObservedOfferings)
		}
		res.Installation = cloneInstallation(*res.Installation)
	}
	res.SchemaVersion = SchemaVersion
	res.ManagedResources = slices.Clone(res.ManagedResources)
	res.SecretRefs = slices.Clone(res.SecretRefs)
	res.OfferingResources = slices.Clone(res.OfferingResources)
	res.Entries = slices.Clone(res.Entries)
	slices.SortStableFunc(res.Entries, func(a, b Entry) int { return strings.Compare(a.Kind, b.Kind) })
	sanitize(&res)
	return json.Marshal(res)
}

// checkResourceBounds refuses res when a resource list is longer than its bound.
func checkResourceBounds(res Result) error {
	if len(res.ManagedResources) > MaxManagedResources || len(res.SecretRefs) > MaxSecretRefs || len(res.OfferingResources) > MaxOfferingResources {
		return fmt.Errorf("detection has %d managed resources, %d Secret refs and %d offering resources, more than %d, %d and %d",
			len(res.ManagedResources), len(res.SecretRefs), len(res.OfferingResources), MaxManagedResources, MaxSecretRefs, MaxOfferingResources)
	}
	return nil
}

// cloneInstallation copies inst deep enough that sanitize, which writes
// through these fields, never edits the caller's Result.
func cloneInstallation(inst Installation) *Installation {
	inst.Pushes = slices.Clone(inst.Pushes)
	inst.Profile = slices.Clone(inst.Profile)
	inst.ProviderConfigs = slices.Clone(inst.ProviderConfigs)
	inst.ProviderConfigKinds = slices.Clone(inst.ProviderConfigKinds)
	if inst.LastPush != nil {
		lp := *inst.LastPush
		inst.LastPush = &lp
	}
	if inst.Offerings != nil {
		o := *inst.Offerings
		o.Observed = slices.Clone(o.Observed)
		inst.Offerings = &o
	}
	if inst.Allowed != nil {
		a := *inst.Allowed // sanitize replaces the lists, never edits them
		inst.Allowed = &a
	}
	if inst.Blocks != nil {
		b := *inst.Blocks // sanitize replaces the list, never edits it
		inst.Blocks = &b
	}
	return &inst
}

// UnknownEntry is an entry of kind that could not be read, and why.
func UnknownEntry(kind, reason string) Entry {
	return Entry{Kind: kind, Completeness: Unknown, Reason: reason}
}

// sanitize cleans every string of res and caps every list.
func sanitize(res *Result) {
	res.Cluster, res.ClusterName = clean(res.Cluster), clean(res.ClusterName)
	res.Namespaces = cleanAll(res.Namespaces, MaxNamed)
	res.Entries = capped(res.Entries, MaxEntries)
	sanitizeInstallation(res.Installation)
	sanitizeManaged(res)
	for i := range res.Entries {
		e := &res.Entries[i]
		for _, s := range []*string{&e.Kind, &e.Value, &e.Evidence, &e.Source, &e.Completeness, &e.Reason, &e.Hint, &e.Scope, &e.Endpoint} {
			*s = clean(*s)
		}
		if e.Endpoint != "" && CheckEndpoint(e.Endpoint) != nil {
			e.Endpoint = ""
			if e.Completeness != Unknown {
				e.Completeness = Partial
			}
			e.Reason = strings.TrimPrefix(e.Reason+"; "+notInCluster, "; ")
		}
		e.Details = cleanAll(e.Details, MaxDetails)
		e.Namespaces = cleanAll(e.Namespaces, MaxNamed)
		e.Objects = capped(e.Objects, MaxNamed)
		for j := range e.Objects {
			o := &e.Objects[j]
			o.Kind, o.Namespace, o.Name = clean(o.Kind), clean(o.Namespace), clean(o.Name)
		}
	}
}

// sanitizeManaged caps the managed resources, the offering resources and the Secret refs of res and
// cleans every string of each; ManagedResourcesTotal never drops below what
// was read, so a hand-edited list past the cap still reads capped.
func sanitizeManaged(res *Result) {
	res.ManagedResourcesTotal = max(res.ManagedResourcesTotal, len(res.ManagedResources))
	res.ManagedResourcesUnclassified = max(res.ManagedResourcesUnclassified, 0)
	res.ManagedResources = capped(res.ManagedResources, MaxManagedResources)
	for i := range res.ManagedResources {
		m := &res.ManagedResources[i]
		for _, s := range []*string{&m.Source, &m.Identity, &m.Entry, &m.Catalog, &m.Type, &m.Cluster, &m.ClusterName,
			&m.Namespace, &m.Name, &m.Location, &m.Claim, &m.Engine, &m.EngineRequested} {
			*s = clean(*s)
		}
		m.Missing = cleanAll(m.Missing, MaxNamed)
		m.ConnectionSecrets = cleanAll(m.ConnectionSecrets, MaxNamed)
	}
	res.OfferingResourcesTotal = max(res.OfferingResourcesTotal, len(res.OfferingResources))
	res.OfferingResources = capped(res.OfferingResources, MaxOfferingResources)
	for i := range res.OfferingResources {
		o := &res.OfferingResources[i]
		for _, s := range []*string{&o.Offering, &o.Type, &o.Cluster, &o.ClusterName, &o.Namespace, &o.Name, &o.Ready} {
			*s = clean(*s)
		}
		o.ConnectionSecrets = cleanAll(o.ConnectionSecrets, MaxNamed)
	}
	res.SecretRefsTotal = max(res.SecretRefsTotal, len(res.SecretRefs))
	res.SecretRefs = capped(res.SecretRefs, MaxSecretRefs)
	for i := range res.SecretRefs {
		r := &res.SecretRefs[i]
		for _, s := range []*string{&r.Cluster, &r.ClusterName, &r.Namespace, &r.Kind, &r.Name, &r.Secret} {
			*s = clean(*s)
		}
	}
}

// notInCluster is why an entry lost an endpoint [CheckEndpoint] refused.
const notInCluster = "the endpoint is not an in-cluster Service URL"

// inCluster matches http://<service>.<namespace>.svc[.cluster.local]:<port>.
var inCluster = regexp.MustCompile(`^http://[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?\.svc(\.cluster\.local)?:[0-9]{1,5}$`)

// CheckEndpoint accepts only an in-cluster Service URL,
// http://<service>.<namespace>.svc[.cluster.local]:<port>, with no userinfo,
// path, query or fragment, so a detected endpoint never sends a read outside
// the cluster.
func CheckEndpoint(endpoint string) error {
	if !inCluster.MatchString(endpoint) {
		return fmt.Errorf("%q is not an in-cluster Service URL", endpoint)
	}
	if _, port, _ := strings.Cut(strings.TrimPrefix(endpoint, "http://"), ":"); port[0] == '0' || len(port) == 5 && port > "65535" {
		return fmt.Errorf("%q has no valid port", endpoint)
	}
	return nil
}

// capped is s with at most n elements.
func capped[T any](s []T, n int) []T {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// cleanAll is the first n of ss, each cleaned.
func cleanAll(ss []string, n int) []string {
	ss = capped(ss, n)
	for i := range ss {
		ss[i] = clean(ss[i])
	}
	return ss
}

// clean drops C0 and C1 control characters and the Unicode bidi controls from
// s, then keeps its first MaxRunes runes.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || (r >= 0x200E && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > MaxRunes {
		return string(r[:MaxRunes])
	}
	return s
}
