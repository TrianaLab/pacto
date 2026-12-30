package contract

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// InferredRecordFile is the bundle file that holds what Pacto completed for a
// service: generated with the bundle, never committed and never part of
// pacto.yaml.
const InferredRecordFile = "pacto.inferred.yaml"

// InferredRecordFormat is the only format value an inferred record carries.
const InferredRecordFormat = "pacto.inferred/v1"

// ConfidenceLikely marks an inferred value a file in the repository states.
// "observed" stays reserved for runtime evidence.
const ConfidenceLikely = "likely"

// ConfidencePossible marks an inferred value read from a convention, such as
// a values-<env>.yaml file name, rather than stated by a file.
const ConfidencePossible = "possible"

// InferredImplementsField is the record field of an inferred offering that
// lists, best first and comma separated, the canonical interfaces its
// source object may implement: the candidates an acceptance as an adapter
// starts from (pacto block plan adapter/<name> --implements).
const InferredImplementsField = "service.implements"

// InferredClassOwnerFile marks an owner read from CODEOWNERS or
// catalog-info.yaml: which file it came from, never that it was verified.
const InferredClassOwnerFile = "ownerFile"

// InferredRecord is what Pacto inferred from a service's folder beside its
// declared contract, with the inputs it came from, the files discovery
// recognized but could not read (Findings, at most a bound, FindingsDropped
// counting the rest).
type InferredRecord struct {
	Format          string            `json:"format" yaml:"format"`
	Inputs          InferredInputs    `json:"inputs" yaml:"inputs"`
	Fields          []Inferred        `json:"fields" yaml:"fields"`
	Findings        []InferredFinding `json:"findings,omitempty" yaml:"findings,omitempty"`
	FindingsDropped int               `json:"findingsDropped,omitempty" yaml:"findingsDropped,omitempty"`
	// Declaration names who declared the service from this record, from
	// which inferred service and with which ranges they accepted: absent on
	// a record a folder or a cluster draft completed alone.
	Declaration *InferredDeclaration `json:"declaration,omitempty" yaml:"declaration,omitempty"`
	// Coverage is how completely a cluster read saw each source, one row per
	// source in CoverageSources order: set only with Inputs.Cluster.
	Coverage []InferredCoverage `json:"coverage,omitempty" yaml:"coverage,omitempty"`
	// Hidden counts what a viewer may not read, never naming it: set only
	// with Inputs.Cluster, absent when both counts are 0.
	Hidden *InferredHidden `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	// Migrations are the contracts pacto ci raised in memory before it
	// published them: never a contract field, and absent when none was.
	Migrations []InferredMigration `json:"migrations,omitempty" yaml:"migrations,omitempty"`
	// Surface is what Pacto sees of the external system an inferred contract
	// under pacto-inferred describes: absent on every other record. It names
	// no consumer.
	Surface *InferredSurface `json:"surface,omitempty" yaml:"surface,omitempty"`
}

// InferredSurface is the projection of one external system the fleet sees:
// its identity, class, when it was computed and how completely, the catalog
// entry that classified it and the hosts, ports and client majors seen, each
// with the fleet sources that saw it.
type InferredSurface struct {
	Identity     string                `json:"identity" yaml:"identity"`
	Class        string                `json:"class" yaml:"class"`
	AsOf         string                `json:"asOf" yaml:"asOf"`
	Completeness *SurfaceCompleteness  `json:"completeness" yaml:"completeness"`
	Catalog      *InferredCatalogMatch `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	Hosts        []SurfaceValue        `json:"hosts,omitempty" yaml:"hosts,omitempty"`
	Ports        []SurfaceValue        `json:"ports,omitempty" yaml:"ports,omitempty"`
	Clients      []SurfaceValue        `json:"clients,omitempty" yaml:"clients,omitempty"`
}

// SurfaceCompleteness says whether the snapshot a surface was computed from
// was complete or partial, with the limitation codes that made it partial.
type SurfaceCompleteness struct {
	State       string   `json:"state" yaml:"state"`
	Limitations []string `json:"limitations,omitempty" yaml:"limitations,omitempty"`
}

// InferredCatalogMatch is the external catalog entry that classified a
// surface: the catalog's origin and digest and the entry's id.
type InferredCatalogMatch struct {
	Origin string `json:"origin" yaml:"origin"`
	Digest string `json:"digest" yaml:"digest"`
	Entry  string `json:"entry" yaml:"entry"`
}

// SurfaceValue is one host[:port], port or <sdk>/<major> a surface lists,
// the fleet source ids that saw it, the digest of the catalog that
// classified it and when it was first and last seen (both empty when no
// source dated it).
type SurfaceValue struct {
	Value     string   `json:"value" yaml:"value"`
	Sources   []string `json:"sources" yaml:"sources"`
	Catalog   string   `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	FirstSeen string   `json:"firstSeen,omitempty" yaml:"firstSeen,omitempty"`
	LastSeen  string   `json:"lastSeen,omitempty" yaml:"lastSeen,omitempty"`
}

// The classes a surface may carry: the external catalog's.
var surfaceClasses = []string{"vendor-api", "managed-cloud", "legacy", "unclassified"}

var (
	surfacePortRE   = regexp.MustCompile(`^[0-9]{1,5}$`)
	surfaceClientRE = regexp.MustCompile(`^[A-Za-z0-9@._~:/-]+/[0-9]{1,9}$`)
	surfaceSourceRE = regexp.MustCompile(`^[^\s\x00-\x1f\x7f]+$`)
)

// Long bounds are length checks, not bounded repeats: a repeat like {1,253}
// compiles to a program hundreds of instructions long, and regexp compiles it
// recursing once per instruction, which overflows the call stack of a WebKit
// worker and stopped the WASM demo loading. The surface, cluster and fleet
// patterns all follow this rule; TestPatternsStayShallow holds it.

// validSurfaceClient reports whether s is <1 to 500 client characters>/<port>.
// The port has no slash, so the client is everything before the last one.
func validSurfaceClient(s string) bool {
	return surfaceClientRE.MatchString(s) && strings.LastIndexByte(s, '/') <= 500
}

// validSurfaceSource reports whether s is 1 to 253 printable non-space runes.
func validSurfaceSource(s string) bool {
	return surfaceSourceRE.MatchString(s) && utf8.RuneCountInString(s) <= 253
}

// checkSurface is why s cannot be a record's surface, or nil: an identity
// that is no external identity, another class, a missing or malformed asOf
// or completeness, a malformed catalog match or a malformed list value.
func checkSurface(s *InferredSurface) error {
	switch {
	case s == nil:
		return nil
	case !validIdentity(s.Identity):
		return errors.New("surface.identity is not an external identity")
	case !slices.Contains(surfaceClasses, s.Class):
		return fmt.Errorf("surface.class is %q, want vendor-api, managed-cloud, legacy or unclassified", s.Class)
	case !validAsOf(s.AsOf):
		return fmt.Errorf("surface.asOf is %q, want an RFC 3339 UTC time in seconds", s.AsOf)
	case s.Completeness == nil || (s.Completeness.State != CoverageComplete && s.Completeness.State != CoveragePartial):
		return errors.New("surface.completeness.state must be complete or partial")
	case !validCatalogMatch(s.Catalog):
		return errors.New("surface.catalog needs an origin default or organization, a sha256 digest and an entry")
	}
	for _, l := range []struct {
		name string
		ok   func(string) bool
		vals []SurfaceValue
	}{{"hosts", inferredHostRE.MatchString, s.Hosts}, {"ports", surfacePortRE.MatchString, s.Ports}, {"clients", validSurfaceClient, s.Clients}} {
		if err := checkSurfaceValues(l.ok, l.vals); err != nil {
			return fmt.Errorf("surface.%s%w", l.name, err)
		}
	}
	return nil
}

// validCatalogMatch reports whether m is absent or names an origin, a
// sha256 digest and an entry.
func validCatalogMatch(m *InferredCatalogMatch) bool {
	return m == nil || (m.Origin == "default" || m.Origin == "organization") && digest.Valid(m.Digest) && m.Entry != ""
}

// checkSurfaceValues is why vals cannot be one surface list whose values ok
// accepts, as a suffix of "surface.<list>", or nil.
func checkSurfaceValues(ok func(string) bool, vals []SurfaceValue) error {
	seen := make(map[string]bool, len(vals))
	for i, v := range vals {
		switch {
		case !ok(v.Value):
			return fmt.Errorf("[%d].value is malformed", i)
		case seen[v.Value]:
			return fmt.Errorf("[%d].value %q is listed twice", i, v.Value)
		case len(v.Sources) == 0 || slices.ContainsFunc(v.Sources, func(src string) bool { return !validSurfaceSource(src) }):
			return fmt.Errorf("[%d].sources must name at least one fleet source id", i)
		case v.Catalog != "" && !digest.Valid(v.Catalog):
			return fmt.Errorf("[%d].catalog is not a sha256 digest", i)
		case (v.FirstSeen == "") != (v.LastSeen == ""):
			return fmt.Errorf("[%d] needs both firstSeen and lastSeen, or neither", i)
		case v.FirstSeen != "" && (!validAsOf(v.FirstSeen) || !validAsOf(v.LastSeen)):
			return fmt.Errorf("[%d] firstSeen and lastSeen must be RFC 3339 UTC times in seconds", i)
		case v.FirstSeen > v.LastSeen:
			return fmt.Errorf("[%d].firstSeen is after lastSeen", i)
		}
		seen[v.Value] = true
	}
	return nil
}

// sortedSurface is a copy of s with every list and source sorted.
func sortedSurface(s *InferredSurface) *InferredSurface {
	if s == nil {
		return nil
	}
	out := *s
	if s.Completeness != nil {
		c := *s.Completeness
		c.Limitations = slices.Sorted(slices.Values(c.Limitations))
		out.Completeness = &c
	}
	sorted := func(vals []SurfaceValue) []SurfaceValue {
		vals = slices.Clone(vals)
		for i := range vals {
			vals[i].Sources = slices.Sorted(slices.Values(vals[i].Sources))
		}
		slices.SortFunc(vals, func(a, b SurfaceValue) int { return strings.Compare(a.Value, b.Value) })
		return vals
	}
	out.Hosts, out.Ports, out.Clients = sorted(s.Hosts), sorted(s.Ports), sorted(s.Clients)
	return &out
}

// InferredMigration is one contract file published at another pactoVersion
// than it was written with: the version it declared, the version it was
// published as, the bundle file and the Pacto that raised it.
type InferredMigration struct {
	From   string `json:"from" yaml:"from"`
	To     string `json:"to" yaml:"to"`
	Source string `json:"source" yaml:"source"`
	By     string `json:"by" yaml:"by"`
}

// InferredClusterInput is the cluster read a record was completed from: when
// it ran, the workload it drafted as "<ns>/<Kind>/<name>", the window of
// runtime calls it read and the item bound of each source (0 when unbounded).
type InferredClusterInput struct {
	AsOf       string `json:"asOf" yaml:"asOf"`
	Object     string `json:"object" yaml:"object"`
	CallWindow string `json:"callWindow" yaml:"callWindow"`
	MaxItems   int    `json:"maxItems,omitempty" yaml:"maxItems,omitempty"`
}

// InferredCoverage is how completely a cluster read saw one source: its
// state and, unless complete, a fixed reason that names no object.
type InferredCoverage struct {
	Source string `json:"source" yaml:"source"`
	State  string `json:"state" yaml:"state"`
	Reason string `json:"reason,omitempty" yaml:"reason,omitempty"`
}

// InferredHidden counts, for a read on behalf of a viewer, the distinct
// Services the workload called and the distinct pods calling it that the
// viewer may not read.
type InferredHidden struct {
	Services int `json:"services" yaml:"services,omitempty"`
	Callers  int `json:"callers" yaml:"callers,omitempty"`
}

// The states of a coverage row.
const (
	CoverageComplete = "complete"
	CoveragePartial  = "partial"
	CoverageFailed   = "failed"
)

// CoverageSources are the sources a cluster read covers, in the order a
// record lists them.
var CoverageSources = []string{"workloads", "pods", "replicasets", "jobs", "services", "endpointslices", "pactos", "runtime-calls"}

// clusterPrefix marks a field read from a cluster rather than a file.
const clusterPrefix = "cluster:"

// clusterBundleRefusal is why a bundle's record may carry no cluster fact.
const clusterBundleRefusal = "cluster facts reach a bundle only through a signed declaration"

// InferredFinding is one thing discovery recognized but could not read, or
// read as ambiguous: a code, its "<path>[:<line>]" and a fixed message that
// never quotes the file.
type InferredFinding struct {
	Code    string `json:"code" yaml:"code"`
	Source  string `json:"source" yaml:"source"`
	Message string `json:"message" yaml:"message"`
}

// InferredFindingTruncated is the finding that says discovery stopped early:
// it orders first, since every other result is partial under it.
const InferredFindingTruncated = "DISCOVERY_TRUNCATED"

// InferredChartDependency is one Helm chart dependency Chart.lock pins.
type InferredChartDependency struct {
	Chart      string `json:"chart" yaml:"chart"`
	Name       string `json:"name" yaml:"name"`
	Version    string `json:"version" yaml:"version"`
	Repository string `json:"repository,omitempty" yaml:"repository,omitempty"`
	Digest     string `json:"digest" yaml:"digest"`
}

// InferredInputs names what a record was completed from: the commit (absent
// when unknown), the Pacto that completed it, the discovery version and every
// file a field cites, with its digest.
type InferredInputs struct {
	Commit    string               `json:"commit,omitempty" yaml:"commit,omitempty"`
	Pacto     string               `json:"pacto" yaml:"pacto"`
	Discovery string               `json:"discovery" yaml:"discovery"`
	Sources   []InferredSourceFile `json:"sources" yaml:"sources"`
	// ChartDependencies are the chart dependencies Chart.lock pins.
	ChartDependencies []InferredChartDependency `json:"chartDependencies,omitempty" yaml:"chartDependencies,omitempty"`
	// Catalog is each external catalog completion classified with, as
	// "<origin> <digest>": the default first, then the organization's.
	Catalog []string `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	// Cluster is the cluster read a draft was completed from, absent when
	// the record was completed from a folder alone.
	Cluster *InferredClusterInput `json:"cluster,omitempty" yaml:"cluster,omitempty"`
	// Acceptances are the signed acceptances pacto ci carried into this
	// bundle: a range one pins its fields into pacto.yaml, a break one
	// keeps the record in the service's lookup set.
	Acceptances []CitedAcceptance `json:"acceptances,omitempty" yaml:"acceptances,omitempty"`
	// Declaration is the registry declaration pacto ci carried fields from
	// into this bundle, absent when it carried none.
	Declaration *CitedDeclaration `json:"declaration,omitempty" yaml:"declaration,omitempty"`
}

// CitedAcceptance is one carried acceptance: where the record is
// (<repository>@sha256:<hex>), who signed it and what it carried (the
// pinned field keys, or the accepted break as <provider>@<version>).
type CitedAcceptance struct {
	Record string `json:"record" yaml:"record"`
	Signer string `json:"signer" yaml:"signer"`
	Fields string `json:"fields" yaml:"fields"`
}

// CitedDeclaration is the carried registry declaration: the declaration
// bundle (<repository>@sha256:<64 hex>), who signed it ("<subject>
// (<issuer>)") and the record keys pacto ci carried from it into pacto.yaml,
// comma-separated and sorted: service.owner, dependencies[<name>] or
// dependencies[<name>].compatibility. It sits beside inputs.acceptances
// because a bundle digest is no acceptance record.
type CitedDeclaration struct {
	Record string `json:"record" yaml:"record"`
	Signer string `json:"signer" yaml:"signer"`
	Fields string `json:"fields" yaml:"fields"`
}

// InferredExternal is a system outside the cluster a folder names: its
// identity, the origin of the catalog that classified it (none for an
// unclassified host), every place the folder names it and, when read, the
// client library and the managed resource.
type InferredExternal struct {
	Identity string                   `json:"identity" yaml:"identity"`
	Catalog  string                   `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	Sources  []InferredExternalSource `json:"sources" yaml:"sources"`
	Client   *InferredClient          `json:"client,omitempty" yaml:"client,omitempty"`
	Resource *InferredResource        `json:"resource,omitempty" yaml:"resource,omitempty"`
}

// InferredExternalSource is one place a folder names an external: what kind
// of source, the file, the line (0 when unknown), the key it sits under and
// the host and port at most, never the value it was read from.
type InferredExternalSource struct {
	Kind string `json:"kind" yaml:"kind"`
	Path string `json:"path" yaml:"path"`
	Line int    `json:"line,omitempty" yaml:"line,omitempty"`
	Key  string `json:"key,omitempty" yaml:"key,omitempty"`
	Host string `json:"host,omitempty" yaml:"host,omitempty"`
}

// Confidence is how strongly s names its external, whose field has the
// confidence field: a client library, a provisioned resource or a key name
// alone is possible; a host or a Crossplane object takes the field's.
func (s InferredExternalSource) Confidence(field string) string {
	if s.Kind == "sdk" || s.Kind == "terraform" || (s.Host == "" && s.Kind != "crossplane") {
		return ConfidencePossible
	}
	return field
}

// InferredClient is the client library a manifest lists for an external and
// its major version, nil when unknown: never guessed.
type InferredClient struct {
	SDK   string `json:"sdk" yaml:"sdk"`
	Major *int   `json:"major,omitempty" yaml:"major,omitempty"`
}

// InferredResource is the managed resource a folder provisions for an
// external, with the identity parts it could not read.
type InferredResource struct {
	Type    string   `json:"type" yaml:"type"`
	Name    string   `json:"name,omitempty" yaml:"name,omitempty"`
	Missing []string `json:"missing,omitempty" yaml:"missing,omitempty"`
}

// InferredExternalKinds are the kinds of source an external is read from.
var InferredExternalKinds = []string{"env", "configMap", "secretKeyRef", "secretRef", "helmValues", "compose", "kustomize", "sdk", "terraform", "crossplane"}

var (
	inferredHostRE    = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]{1,5})?$`)
	inferredKeyRE     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	inferredCatalogRE = regexp.MustCompile(`^(default|organization) sha256:[0-9a-f]{64}$`)
	// identitySegmentRE is one segment of an external identity, which
	// validIdentity allows one to five of. pkg/contract imports no other Pacto
	// package, so this is externalid's segment rule; the fleet parses it in full.
	identitySegmentRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,61}[a-z0-9])?$`)
	// clusterObjectRE is a workload inside one cluster read: <ns>/<Kind>/<name>.
	// The name's 253-byte bound is checked in validClusterObject.
	clusterObjectRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?/[A-Z][A-Za-z]{0,62}/[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	// clusterLabelKeyRE is a Kubernetes label key, with an optional prefix.
	// The prefix's 253-byte bound is checked in validClusterLabelKey.
	clusterLabelKeyRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9.-]*[a-z0-9])?/)?[A-Za-z0-9]([A-Za-z0-9._-]{0,61}[A-Za-z0-9])?$`)
	// clusterVersionsRE is the comma-separated versions a fleet reported.
	clusterVersionsRE = regexp.MustCompile(`^[0-9A-Za-z.+-]+(, [0-9A-Za-z.+-]+)*$`)
	// coverageReasonRE is every fixed coverage reason: none names a
	// namespace or an object, so a viewer never learns a hidden name.
	coverageReasonRE = regexp.MustCompile(`^(stopped at the item bound \([0-9]+\)|forbidden|not found|timed out|the continue token expired|` +
		`listing failed \(([0-9]{3}|malformed observation|no response)\)|[0-9]+ of [0-9]+ nodes observed|no node runtime observations|[0-9]+ called services you may not read|` +
		`the pods were not all read|no running pods observed)$`)
)

// InferredSourceFile is one file a record cites, with its sha256: a bundle
// path, or "repository:<path>" for a repository file outside the bundle.
type InferredSourceFile struct {
	Path   string `json:"path" yaml:"path"`
	Digest string `json:"digest" yaml:"digest"`
}

// ParseInferredRecord decodes a record strictly: an unknown key, another
// format, a field with no field name or source, a field named twice, a
// confidence other than likely or possible, a class other than ownerFile or
// on a field other than service.owner, a finding with no code or source, a
// source that is absolute, leaves its root or carries a prefix other than
// "repository:", or an input without a sha256 digest is an error naming it.
// A cluster fact must take one of the fixed "cluster:" source forms naming
// the record's inputs.cluster object, with its asOf; completeness is only on
// a runtime or fleet fact, proposed only a range on a
// dependencies[<name>].compatibility field, and coverage and hidden only
// with inputs.cluster. A declaration follows checkDeclaration's rules, and a
// surface checkSurface's.
func ParseInferredRecord(data []byte) (*InferredRecord, error) {
	var r InferredRecord
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	if r.Format != InferredRecordFormat {
		return nil, fmt.Errorf("%s: format is %q, want %q", InferredRecordFile, r.Format, InferredRecordFormat)
	}
	if err := checkClusterRecord(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	if err := checkDeclaration(r.Declaration); err != nil {
		return nil, fmt.Errorf("%s: declaration%w", InferredRecordFile, err)
	}
	if err := checkInferredFields(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	for i, f := range r.Findings {
		if f.Code == "" || !validSource(f.Source) {
			return nil, fmt.Errorf("%s: findings[%d] needs a code and a relative source, has %q at %q", InferredRecordFile, i, f.Code, f.Source)
		}
	}
	for i, c := range r.Inputs.Catalog {
		if !inferredCatalogRE.MatchString(c) {
			return nil, fmt.Errorf("%s: inputs.catalog[%d] is %q, want \"<default|organization> sha256:<64 hex>\"", InferredRecordFile, i, c)
		}
	}
	if err := checkInferredInputs(&r); err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	if err := checkSurface(r.Surface); err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	return &r, nil
}

// checkInferredFields is why one of r's fields is malformed, or nil.
func checkInferredFields(r *InferredRecord) error {
	seen := make(map[string]bool, len(r.Fields))
	for i, f := range r.Fields {
		err := checkInferredField(f, seen)
		if err == nil {
			err = checkClusterField(f, r.Inputs.Cluster)
		}
		if err == nil {
			err = checkProposalKey(f)
		}
		if err != nil {
			return fmt.Errorf("fields[%d]%s", i, err)
		}
		seen[f.Field] = true
	}
	return nil
}

// checkInferredInputs is why r's migrations or input sources are malformed,
// or nil.
func checkInferredInputs(r *InferredRecord) error {
	seenSource := make(map[string]bool, len(r.Migrations))
	for i, m := range r.Migrations {
		if err := checkInferredMigration(m, seenSource); err != nil {
			return fmt.Errorf("migrations[%d]%w", i, err)
		}
		seenSource[m.Source] = true
	}
	for i, s := range r.Inputs.Sources {
		if !digest.Valid(s.Digest) {
			return fmt.Errorf("inputs.sources[%d].digest is %q, want sha256:<64 hex>", i, s.Digest)
		}
		if !validPath(s.Path) {
			return fmt.Errorf("inputs.sources[%d].path %q is not a relative path", i, s.Path)
		}
	}
	if err := checkCitedDeclaration(r.Inputs.Declaration); err != nil {
		return fmt.Errorf("inputs.declaration%w", err)
	}
	return nil
}

// carriedKeyRE is the grammar of a key a declaration carries.
var carriedKeyRE = regexp.MustCompile(`^(service\.owner|dependencies\[[^\[\],\s]+\](\.compatibility)?)$`)

// checkCitedDeclaration is why d cannot be a record's inputs.declaration, as
// a suffix of "inputs.declaration", or nil: the record is pinned by digest,
// the signer is named and the fields are carried keys, sorted, each once.
func checkCitedDeclaration(d *CitedDeclaration) error {
	if d == nil {
		return nil
	}
	if !strings.Contains(d.Record, "@sha256:") || !sourceForms["registry:"].MatchString("registry:"+d.Record) {
		return fmt.Errorf(".record is %q, want <repository>@sha256:<64 hex>", d.Record)
	}
	if d.Signer == "" {
		return errors.New(".signer is empty")
	}
	keys := strings.Split(d.Fields, ",")
	for i, k := range keys {
		if !carriedKeyRE.MatchString(k) {
			return fmt.Errorf(".fields has %q, want service.owner, dependencies[<name>] or dependencies[<name>].compatibility", k)
		}
		if i > 0 && keys[i-1] >= k {
			return fmt.Errorf(".fields is %q, want the keys sorted, each once", d.Fields)
		}
	}
	return nil
}

// checkInferredMigration is why m cannot be in a record whose migrations
// seen holds by source, as a suffix of "migrations[i]", or nil.
func checkInferredMigration(m InferredMigration, seen map[string]bool) error {
	switch {
	case m.From == "" || !Known(m.From):
		return fmt.Errorf(".from %q is not a supported pactoVersion", m.From)
	case m.To == "" || !Known(m.To):
		return fmt.Errorf(".to %q is not a supported pactoVersion", m.To)
	case slices.Index(SupportedVersions, m.From) >= slices.Index(SupportedVersions, m.To):
		return fmt.Errorf(".from %q is not older than to %q", m.From, m.To)
	case !validPath(m.Source):
		return fmt.Errorf(".source %q is not a relative path", m.Source)
	case seen[m.Source]:
		return fmt.Errorf(".source %q is listed twice", m.Source)
	case m.By == "":
		return errors.New(".by is empty")
	}
	return nil
}

// checkInferredField is why f cannot be in a record whose fields seen holds,
// as a suffix of "fields[i]", or nil.
func checkInferredField(f Inferred, seen map[string]bool) error {
	switch {
	case seen[f.Field]:
		return fmt.Errorf(".field %q is listed twice", f.Field)
	case f.Field == "":
		return errors.New(".field is empty")
	case f.Source == "":
		return errors.New(".source is empty")
	case !validFieldSource(f.Source):
		return fmt.Errorf(".source %q is not a relative path, a cluster fact or a registry: or flag: source", f.Source)
	case f.Confidence != ConfidenceLikely && f.Confidence != ConfidencePossible:
		return fmt.Errorf(".confidence is %q, want likely or possible", f.Confidence)
	case f.Class != "" && (f.Class != InferredClassOwnerFile || f.Field != "service.owner"):
		return fmt.Errorf(".class is %q, want none or ownerFile on service.owner", f.Class)
	}
	for _, o := range f.Outranks {
		if !validSource(o) {
			return fmt.Errorf(".outranks %q is not a relative path", o)
		}
	}
	if f.External != nil {
		if !strings.HasPrefix(f.Field, "dependencies[") {
			return fmt.Errorf(".external is on %q, want a dependencies[<name>] field", f.Field)
		}
		if err := checkInferredExternal(f.External); err != nil {
			return fmt.Errorf(".external%s", err)
		}
	}
	return nil
}

// checkClusterRecord is why r's cluster input, coverage or hidden counts
// cannot be in a record, or nil. A zero hidden is dropped.
func checkClusterRecord(r *InferredRecord) error {
	if r.Hidden != nil && *r.Hidden == (InferredHidden{}) {
		r.Hidden = nil
	}
	c := r.Inputs.Cluster
	switch {
	case c == nil && (len(r.Coverage) > 0 || r.Hidden != nil):
		return errors.New("coverage and hidden need inputs.cluster")
	case c == nil:
		return nil
	case !validAsOf(c.AsOf):
		return fmt.Errorf("inputs.cluster.asOf is %q, want an RFC 3339 UTC time in seconds", c.AsOf)
	case !validClusterObject(c.Object):
		return errors.New("inputs.cluster.object is not <namespace>/<Kind>/<name>")
	case !validDuration(c.CallWindow):
		return fmt.Errorf("inputs.cluster.callWindow is %q, want a duration", c.CallWindow)
	case c.MaxItems < 0:
		return errors.New("inputs.cluster.maxItems is negative")
	case r.Hidden != nil && (r.Hidden.Services < 0 || r.Hidden.Callers < 0):
		return errors.New("hidden counts a negative number")
	}
	return checkCoverage(r.Coverage)
}

// checkCoverage is why rows cannot be a record's coverage, or nil: a source
// outside CoverageSources or listed twice, another state, or no fixed reason
// on a partial or failed row.
func checkCoverage(rows []InferredCoverage) error {
	seen := map[string]bool{}
	for i, c := range rows {
		switch {
		case !slices.Contains(CoverageSources, c.Source) || seen[c.Source]:
			return fmt.Errorf("coverage[%d].source %q is not a cluster source or is listed twice", i, c.Source)
		case c.State != CoverageComplete && c.State != CoveragePartial && c.State != CoverageFailed:
			return fmt.Errorf("coverage[%d].state is %q, want complete, partial or failed", i, c.State)
		case c.State != CoverageComplete && c.Reason == "":
			return fmt.Errorf("coverage[%d] is %s with no reason", i, c.State)
		case c.Reason != "" && !coverageReasonRE.MatchString(c.Reason):
			return fmt.Errorf("coverage[%d].reason is not a fixed coverage reason", i)
		}
		seen[c.Source] = true
	}
	return nil
}

// checkClusterField is why f's cluster source, asOf, completeness or
// proposal cannot be in a record read from cluster input c, as a suffix of
// "fields[i]", or nil.
func checkClusterField(f Inferred, c *InferredClusterInput) error {
	rest, cluster := strings.CutPrefix(f.Source, clusterPrefix)
	switch {
	case !cluster && f.AsOf != "":
		return errors.New(".asOf is only on a cluster fact")
	case !cluster:
	case c == nil:
		return errors.New(".source is a cluster fact, which needs inputs.cluster")
	case !validClusterSource(f.Source, c.Object):
		return errors.New(".source is not a cluster source form naming inputs.cluster.object")
	case !validAsOf(f.AsOf):
		return fmt.Errorf(".asOf is %q, want an RFC 3339 UTC time in seconds", f.AsOf)
	}
	kind, _, _ := strings.Cut(rest, " ")
	if err := checkFactExtras(f, cluster && (kind == "runtime" || kind == "fleet")); err != nil {
		return err
	}
	if f.Proposed != "" && (!cluster || kind != "fleet") && !strings.HasPrefix(f.Source, SourceSnapshot) {
		return errors.New(".proposed is only on a cluster:fleet fact or a snapshot: source")
	}
	return nil
}

// checkFactExtras is why f's completeness or proposal cannot be in a record,
// where runtime says whether f is a cluster runtime or fleet fact, or nil.
func checkFactExtras(f Inferred, runtime bool) error {
	switch {
	case f.Completeness != "" && !runtime:
		return errors.New(".completeness is only on a cluster runtime or fleet fact")
	case f.Completeness != "" && f.Completeness != CoverageComplete && f.Completeness != CoveragePartial:
		return fmt.Errorf(".completeness is %q, want complete or partial", f.Completeness)
	case f.Proposed != "" && (!strings.HasPrefix(f.Field, "dependencies[") || !strings.HasSuffix(f.Field, "].compatibility")):
		return fmt.Errorf(".proposed is on %q, want a dependencies[<name>].compatibility field", f.Field)
	case f.Proposed != "":
		if _, err := ParseRange(f.Proposed); err != nil {
			return errors.New(".proposed is not a semver range")
		}
	}
	return nil
}

// validClusterObject reports whether s is <namespace>/<Kind>/<name> with a
// name of at most 253 bytes, the part after the last slash.
func validClusterObject(s string) bool {
	return clusterObjectRE.MatchString(s) && len(s)-strings.LastIndexByte(s, '/')-1 <= 253
}

// validClusterLabelKey reports whether s is a label key whose optional
// prefix, the part before its one slash, is at most 253 bytes.
func validClusterLabelKey(s string) bool {
	return clusterLabelKeyRE.MatchString(s) && strings.IndexByte(s, '/') <= 253
}

// validClusterSource reports whether src is one of the five cluster source
// forms, naming obj as the object read: a manifest line, a label key, the
// pods or calls of obj, or the versions a fleet reported.
func validClusterSource(src, obj string) bool {
	if rest, ok := strings.CutPrefix(src, "cluster:fleet reported versions "); ok {
		return len(src) <= 256 && clusterVersionsRE.MatchString(rest)
	}
	if src == "cluster:runtime pods of "+obj || src == "cluster:runtime calls from "+obj {
		return true
	}
	if rest, ok := strings.CutPrefix(src, "cluster:label "+obj+" "); ok {
		return validClusterLabelKey(rest)
	}
	if rest, ok := strings.CutPrefix(src, "cluster:manifest "+obj+" "); ok {
		file := sourceFile(rest) // the line is left out when the reader could not find it
		return !strings.ContainsAny(file, ": ") && fs.ValidPath(file)
	}
	return false
}

// validAsOf reports whether s is an RFC 3339 time in UTC, to the second.
func validAsOf(s string) bool {
	t, err := time.Parse(time.RFC3339, s)
	return err == nil && t.UTC().Format(time.RFC3339) == s
}

// validDuration reports whether s is a positive Go duration.
func validDuration(s string) bool {
	d, err := time.ParseDuration(s)
	return err == nil && d > 0
}

// checkInferredExternal is why x cannot be in a record, as a suffix of
// "fields[i].external", or nil. A host with userinfo, a path that leaves the
// folder or a key that is a URL is refused, so a hand-edited record never
// carries a credential, and no error quotes the refused value: the fleet
// shows it in a limitation.
func checkInferredExternal(x *InferredExternal) error {
	if !validIdentity(x.Identity) {
		return errors.New(".identity is not an external identity")
	}
	if x.Catalog != "" && x.Catalog != "default" && x.Catalog != "organization" {
		return fmt.Errorf(".catalog is %q, want default or organization", x.Catalog)
	}
	if len(x.Sources) == 0 {
		return errors.New(".sources is empty")
	}
	for i, s := range x.Sources {
		if err := checkExternalSource(s); err != nil {
			return fmt.Errorf(".sources[%d]%s", i, err)
		}
	}
	return checkClientResource(x.Client, x.Resource)
}

// checkClientResource is why an external's client c or resource r cannot be
// in a record, or nil.
func checkClientResource(c *InferredClient, r *InferredResource) error {
	switch {
	case c != nil && (c.SDK == "" || (c.Major != nil && *c.Major < 0)):
		return errors.New(".client needs an sdk and a major that is not negative")
	case r == nil:
		return nil
	case r.Type == "":
		return errors.New(".resource.type is empty")
	case slices.ContainsFunc(r.Missing, func(m string) bool { return m != "account" && m != "region" && m != "id" }):
		return fmt.Errorf(".resource.missing is %q, want account, region or id", r.Missing)
	}
	return nil
}

// checkExternalSource is why s cannot be an external's source, or nil.
func checkExternalSource(s InferredExternalSource) error {
	switch {
	case !slices.Contains(InferredExternalKinds, s.Kind):
		return errors.New(".kind is not a source kind")
	case !validPath(s.Path) || strings.ContainsAny(s.Path, "?#"):
		return errors.New(".path is not a relative path with no query")
	case s.Line < 0:
		return errors.New(".line is negative")
	case s.Key != "" && !inferredKeyRE.MatchString(s.Key):
		return errors.New(".key is not a key name")
	case s.Host != "" && !inferredHostRE.MatchString(s.Host):
		return errors.New(".host is not a host and port")
	}
	return nil
}

// externalPaths are the files the external on f cites, none when f has none.
func externalPaths(f Inferred) []string {
	if f.External == nil {
		return nil
	}
	out := make([]string, 0, len(f.External.Sources))
	for _, s := range f.External.Sources {
		out = append(out, s.Path)
	}
	return out
}

// sourceForms are the field sources outside the folder, which
// inputs.sources never lists: the verified registry baseline a derived value
// came from (a repository, pinned by digest when it holds a version), the
// command-line flag that supplied one, and what pacto ci proposes from: the
// organization index entry a ref came from (index:<repo>:<tag>), the pinned
// target snapshot a range came from (snapshot:<repo>@sha256:<hex>) and the
// commit time a break expiry counts from (commit:<12 hex> +30d). Any other
// value under one of these prefixes is invalid.
var sourceForms = map[string]*regexp.Regexp{
	"registry:": regexp.MustCompile(`^registry:[a-z0-9][a-z0-9._:/-]*[a-z0-9](@sha256:[0-9a-f]{64})?$`),
	"flag:":     regexp.MustCompile(`^flag:--[a-z][a-z-]*$`),
	"index:":    regexp.MustCompile(`^index:[a-z0-9][a-z0-9._:/-]*[a-z0-9]:[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`),
	"snapshot:": regexp.MustCompile(`^snapshot:[a-z0-9][a-z0-9._:/-]*[a-z0-9]@sha256:[0-9a-f]{64}$`),
	"commit:":   regexp.MustCompile(`^commit:[0-9a-f]{12} \+30d$`),
}

// The proposal source prefixes and the one field family each may sit on.
const (
	SourceIndex    = "index:"
	SourceSnapshot = "snapshot:"
	SourceCommit   = "commit:"
)

var (
	depRefKeyRE        = regexp.MustCompile(`^dependencies\[[^\[\]]+\]\.ref$`)
	depCompatKeyRE     = regexp.MustCompile(`^dependencies\[[^\[\]]+\]\.compatibility$`)
	breakExpiresKeyRE  = regexp.MustCompile(`^breaks\[[0-9]+\]\.expires$`)
	breakExpiresDateRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// checkProposalKey is why f's proposal source sits on a field it cannot
// propose, as a suffix of "fields[i]", or nil: an index: source only on a
// dependencies[<name>].ref, a snapshot: source only on a proposed
// dependencies[<name>].compatibility, and a breaks[<i>].expires field only
// from a commit: source, with a date.
func checkProposalKey(f Inferred) error {
	switch {
	case strings.HasPrefix(f.Source, SourceIndex) && !depRefKeyRE.MatchString(f.Field):
		return fmt.Errorf(".source is an index: source on %q, want a dependencies[<name>].ref field", f.Field)
	case strings.HasPrefix(f.Source, SourceSnapshot) && (!depCompatKeyRE.MatchString(f.Field) || f.Proposed == ""):
		return fmt.Errorf(".source is a snapshot: source on %q, want a proposed dependencies[<name>].compatibility field", f.Field)
	case strings.HasPrefix(f.Source, SourceCommit) != breakExpiresKeyRE.MatchString(f.Field):
		return fmt.Errorf(".field %q and a commit: source go together: breaks[<i>].expires from commit:<12 hex> +30d", f.Field)
	case breakExpiresKeyRE.MatchString(f.Field) && !breakExpiresDateRE.MatchString(f.Value):
		return fmt.Errorf(".value %q is not a YYYY-MM-DD date", f.Value)
	}
	return nil
}

// sourceForm reports whether s carries one of the sourceForms prefixes, and
// whether it is valid under it.
func sourceForm(s string) (valid, outside bool) {
	for prefix, re := range sourceForms {
		if strings.HasPrefix(s, prefix) {
			return re.MatchString(s), true
		}
	}
	return false, false
}

// validFieldSource reports whether s is a valid field source: a cluster fact,
// whose form checkClusterField checks, one of the sourceForms, or
// "<path>[:<line>]".
func validFieldSource(s string) bool {
	if strings.HasPrefix(s, clusterPrefix) {
		return true
	}
	if valid, outside := sourceForm(s); outside {
		return valid
	}
	return validSource(s)
}

// validSource reports whether s is "<path>[:<line>]" with a valid path.
func validSource(s string) bool { return validPath(sourceFile(s)) }

// validPath reports whether p is a clean relative slash path ("." for the
// folder itself), prefixed by "repository:" or by nothing.
func validPath(p string) bool {
	p = strings.TrimPrefix(p, repositoryPrefix)
	return fs.ValidPath(p) && !strings.Contains(p, ":")
}

// repositoryPrefix marks a source read from the repository root, outside the
// bundle.
const repositoryPrefix = "repository:"

// Proposed is the value r proposes for field, "" when r is nil or
// proposes none.
func (r *InferredRecord) Proposed(field string) string {
	if r == nil {
		return ""
	}
	for _, f := range r.Fields {
		if f.Field == field {
			return f.Proposed
		}
	}
	return ""
}

// Marshal writes the record with its fields sorted by field then source, its
// findings truncation first then by code and source, its sources by path, its
// migrations by source then from, a declaration's ranges by field, a
// surface's values by value with their sources sorted, and no timestamp, so
// the same inputs give the same bytes.
func (r *InferredRecord) Marshal() []byte {
	out := *r
	out.Fields = slices.Clone(r.Fields)
	slices.SortFunc(out.Fields, func(a, b Inferred) int {
		return cmp.Or(strings.Compare(a.Field, b.Field), strings.Compare(a.Source, b.Source))
	})
	for i, f := range out.Fields {
		if f.External != nil {
			x := *f.External
			x.Sources = slices.Clone(x.Sources)
			slices.SortFunc(x.Sources, func(a, b InferredExternalSource) int {
				return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), strings.Compare(a.Key, b.Key),
					strings.Compare(a.Kind, b.Kind), strings.Compare(a.Host, b.Host))
			})
			out.Fields[i].External = &x
		}
	}
	out.Findings = slices.Clone(r.Findings)
	slices.SortFunc(out.Findings, func(a, b InferredFinding) int {
		return cmp.Or(-cmp.Compare(boolInt(a.Code == InferredFindingTruncated), boolInt(b.Code == InferredFindingTruncated)),
			strings.Compare(a.Code, b.Code), strings.Compare(a.Source, b.Source))
	})
	out.Inputs.Sources = slices.Clone(r.Inputs.Sources)
	slices.SortFunc(out.Inputs.Sources, func(a, b InferredSourceFile) int { return strings.Compare(a.Path, b.Path) })
	out.Coverage = slices.Clone(r.Coverage)
	slices.SortStableFunc(out.Coverage, func(a, b InferredCoverage) int {
		return cmp.Compare(slices.Index(CoverageSources, a.Source), slices.Index(CoverageSources, b.Source))
	})
	if r.Hidden != nil && *r.Hidden == (InferredHidden{}) {
		out.Hidden = nil
	}
	if r.Declaration != nil {
		d := *r.Declaration
		d.Accepted, d.Requested = sortedAcceptances(d.Accepted), sortedAcceptances(d.Requested)
		d.Adapters = slices.Sorted(slices.Values(d.Adapters))
		out.Declaration = &d
	}
	out.Migrations = slices.Clone(r.Migrations)
	slices.SortFunc(out.Migrations, func(a, b InferredMigration) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.From, b.From))
	})
	out.Surface = sortedSurface(r.Surface)
	data, _ := yaml.Marshal(&out) // strings and slices of them always encode
	return data
}

// DeployArtifactField is the record field that names, by artifact name
// (manifests or chart), the deploy artifact a derived publish section
// published. The section lives only in memory, so the bundle of a contract
// that declares none carries its deploy artifact here for a reader that
// delivers it.
func DeployArtifactField(name string) string { return "publish.artifacts[" + name + "].ref" }

// DerivedDeploy is the manifests or chart artifact r says a derived publish
// section published, false when r is nil or names none.
func (r *InferredRecord) DerivedDeploy() (PublishArtifact, bool) {
	if r == nil {
		return PublishArtifact{}, false
	}
	for _, f := range r.Fields {
		for _, t := range []string{ArtifactManifests, ArtifactChart} {
			if f.Field == DeployArtifactField(t) && strings.HasPrefix(f.Value, OCIScheme) {
				return PublishArtifact{Name: t, Type: t, Ref: f.Value}, true
			}
		}
	}
	return PublishArtifact{}, false
}

// WithMigration is a copy of r holding m in place of any migration of the
// same source. A nil r is a record of inputs in that holds only m.
func (r *InferredRecord) WithMigration(m InferredMigration, in InferredInputs) *InferredRecord {
	if r == nil {
		return &InferredRecord{Format: InferredRecordFormat, Inputs: in, Migrations: []InferredMigration{m}}
	}
	out := *r
	out.Migrations = append(slices.DeleteFunc(slices.Clone(r.Migrations), func(x InferredMigration) bool { return x.Source == m.Source }), m)
	return &out
}

// ReadInferredRecord reads and parses the record in fsys: nil and no error
// when fsys is nil or holds none.
func ReadInferredRecord(fsys fs.FS) (*InferredRecord, error) {
	if fsys == nil {
		return nil, nil
	}
	data, err := fs.ReadFile(fsys, InferredRecordFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", InferredRecordFile, err)
	}
	return ParseInferredRecord(data)
}

// VerifyInferredRecord checks the record against the bundle it sits in: every
// source exists in fsys with its digest (the record itself is never a source),
// and every field cites, in its source and its outranks, files the sources
// list, and every migration names a file in fsys that declares the
// pactoVersion it was published as. A repository file outside
// the bundle (a "repository:" source) cannot be checked here: its digest only
// tells two records' inputs apart. A stale or hand-edited record fails here
// instead of reading as authoritative. A cluster fact, cluster input,
// coverage or hidden count fails too, unless the record carries a
// declaration: no unsigned path puts one in a bundle, and the record cannot
// prove its signer, so a reader shows them only once it checked the
// bundle's signature names the declaration's asker.
func VerifyInferredRecord(fsys fs.FS, rec *InferredRecord) error {
	if rec.Declaration == nil {
		if err := refuseClusterFacts(rec); err != nil {
			return err
		}
	}
	listed := make(map[string]bool, len(rec.Inputs.Sources))
	for i, s := range rec.Inputs.Sources {
		if s.Path == InferredRecordFile {
			return fmt.Errorf("inputs.sources[%d] cites %s itself", i, InferredRecordFile)
		}
		listed[s.Path] = true
		if strings.HasPrefix(s.Path, repositoryPrefix) {
			continue
		}
		data, err := fs.ReadFile(fsys, s.Path)
		if err != nil {
			return fmt.Errorf("inputs.sources[%d]: %s is not in the bundle", i, s.Path)
		}
		if got := digest.Of(data); got != s.Digest {
			return fmt.Errorf("inputs.sources[%d]: %s has digest %s, the record says %s", i, s.Path, got, s.Digest)
		}
	}
	for i, f := range rec.Fields {
		for _, src := range append(append([]string{f.Source}, f.Outranks...), externalPaths(f)...) {
			if _, outside := sourceForm(src); outside || strings.HasPrefix(src, clusterPrefix) {
				continue // a cluster fact names no bundle file; refuseClusterFacts kept it out without a declaration
			}
			if file := sourceFile(src); !listed[file] {
				return fmt.Errorf("fields[%d] (%s) cites %s, which inputs.sources does not list", i, f.Field, file)
			}
		}
	}
	for i, m := range rec.Migrations {
		if err := verifyMigration(fsys, m); err != nil {
			return fmt.Errorf("migrations[%d]: %s %w", i, m.Source, err)
		}
	}
	return checkCitedAcceptances(rec.Inputs.Acceptances)
}

// checkCitedAcceptances is why a cited acceptance does not name its
// record as <repository>@sha256:<64 hex>, or nil.
func checkCitedAcceptances(list []CitedAcceptance) error {
	for i, a := range list {
		if repo, d, ok := strings.Cut(a.Record, "@"); !ok || repo == "" || !digest.Valid(d) {
			return fmt.Errorf("inputs.acceptances[%d].record is %q, want <repository>@sha256:<64 hex>", i, a.Record)
		}
	}
	return nil
}

// verifyMigration is why m does not match the bundle fsys, or nil: its source
// must be in fsys and declare m.To.
func verifyMigration(fsys fs.FS, m InferredMigration) error {
	data, err := fs.ReadFile(fsys, m.Source)
	if err != nil {
		return errors.New("is not in the bundle")
	}
	node, err := versionNode(data)
	if err != nil {
		return fmt.Errorf("is unreadable: %w", err)
	}
	var got string
	if node != nil {
		got = node.Value
	}
	if got != m.To {
		return fmt.Errorf("declares pactoVersion %q, the record says it was published as %q", got, m.To)
	}
	return nil
}

// refuseClusterFacts is why rec, read from a bundle, carries a cluster fact,
// naming where, or nil.
func refuseClusterFacts(rec *InferredRecord) error {
	switch {
	case rec.Inputs.Cluster != nil:
		return errors.New("inputs.cluster: " + clusterBundleRefusal)
	case len(rec.Coverage) > 0:
		return errors.New("coverage: " + clusterBundleRefusal)
	case rec.Hidden != nil:
		return errors.New("hidden: " + clusterBundleRefusal)
	}
	for i, s := range rec.Inputs.Sources {
		if strings.HasPrefix(s.Path, clusterPrefix) {
			return fmt.Errorf("inputs.sources[%d]: %s", i, clusterBundleRefusal)
		}
	}
	for i, f := range rec.Fields {
		// A snapshot: proposal is pinned by digest, so it may sit in a bundle.
		if strings.HasPrefix(f.Source, clusterPrefix) || f.Proposed != "" && !strings.HasPrefix(f.Source, SourceSnapshot) {
			return fmt.Errorf("fields[%d] (%s): %s", i, f.Field, clusterBundleRefusal)
		}
	}
	return nil
}

// WithoutDeclaration is a copy of r with no declaration and nothing only a
// declaration may carry (a cluster field, source or input, coverage, a
// hidden count, a proposal outside a snapshot): what a new version keeps of
// the record of the version it edits, which never vouches for it. r is
// never changed.
func (r *InferredRecord) WithoutDeclaration() *InferredRecord {
	c := *r
	c.Declaration, c.Inputs.Cluster, c.Coverage, c.Hidden = nil, nil, nil, nil
	c.Inputs.Sources = slices.DeleteFunc(slices.Clone(r.Inputs.Sources), func(s InferredSourceFile) bool { return strings.HasPrefix(s.Path, clusterPrefix) })
	c.Fields = slices.DeleteFunc(slices.Clone(r.Fields), func(f Inferred) bool {
		return strings.HasPrefix(f.Source, clusterPrefix) || f.Proposed != "" && !strings.HasPrefix(f.Source, SourceSnapshot)
	})
	return &c
}

// sourceFile is the file a "<path>:<line>" or "<path>" source names.
func sourceFile(source string) string {
	i := strings.LastIndexByte(source, ':')
	if i < 0 || i == len(source)-1 || strings.Trim(source[i+1:], "0123456789") != "" {
		return source
	}
	return source[:i]
}

// WithInferredRecord is fsys serving data as pacto.inferred.yaml, in place
// of any copy fsys holds, without copying the rest: a local read overlays the
// record it computed on the folder it read.
func WithInferredRecord(fsys fs.FS, data []byte) fs.FS {
	return recordFS{base: fsys, name: InferredRecordFile, record: fstest.MapFS{InferredRecordFile: {Data: data, Mode: 0o644}}}
}

// WithoutInferredRecord is fsys with no pacto.inferred.yaml: what a local
// hash reads, since the record names the commit and would move it on every
// commit.
func WithoutInferredRecord(fsys fs.FS) fs.FS { return WithoutFile(fsys, InferredRecordFile) }

// WithoutFile is fsys with no root file name, without copying the rest.
func WithoutFile(fsys fs.FS, name string) fs.FS {
	return recordFS{base: fsys, name: name, record: fstest.MapFS{}}
}

// recordFS is base with its root file name taken from record.
type recordFS struct {
	base   fs.FS
	name   string
	record fstest.MapFS // holds the file, or nothing to hide it
}

func (r recordFS) Open(name string) (fs.File, error) {
	if name == r.name {
		return r.record.Open(name)
	}
	return r.base.Open(name)
}

func (r recordFS) Stat(name string) (fs.FileInfo, error) {
	if name == r.name {
		return r.record.Stat(name)
	}
	return fs.Stat(r.base, name)
}

func (r recordFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(r.base, name)
	if name != "." || err != nil {
		return entries, err
	}
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return e.Name() == r.name })
	if info, err := r.record.Stat(r.name); err == nil {
		entries = append(entries, fs.FileInfoToDirEntry(info))
		slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	}
	return entries, nil
}

// InferredUnchanged reports whether next differs from prev only in its
// inferred record with the same cited inputs, so it needs no republish. what
// names the inputs that differ ("discovery 1 -> 2", "commit 4e1a9c0 ->
// 77c0b2e") whenever the declared parts match, and is empty when they do not.
// Both records are read from the bundles' files and verified against them, so
// a stale or forged record never reads as a record-only change; digest
// computes a bundle's digest, here over its files without the record.
func InferredUnchanged(prev, next *Bundle, digest func(*Bundle) (string, error)) (unchanged bool, what string) {
	declared := func(b *Bundle) (string, *InferredRecord, error) {
		rec, err := ReadInferredRecord(b.FS)
		if err == nil && rec != nil {
			err = VerifyInferredRecord(b.FS, rec)
		}
		if err != nil {
			return "", nil, err
		}
		d, err := digest(&Bundle{Contract: b.Contract, FS: WithoutInferredRecord(b.FS)})
		return d, cmp.Or(rec, &InferredRecord{}), err
	}
	pd, pr, perr := declared(prev)
	nd, nr, nerr := declared(next)
	if perr != nil || nerr != nil || pd != nd {
		return false, ""
	}
	var diffs []string
	for _, in := range [][3]string{
		{"discovery", pr.Inputs.Discovery, nr.Inputs.Discovery},
		{"pacto", pr.Inputs.Pacto, nr.Inputs.Pacto},
		{"commit", shortCommit(pr.Inputs.Commit), shortCommit(nr.Inputs.Commit)},
	} {
		if in[1] != in[2] {
			diffs = append(diffs, in[0]+" "+cmp.Or(in[1], "none")+" -> "+cmp.Or(in[2], "none"))
		}
	}
	if a, b := strings.Join(pr.Inputs.Catalog, ", "), strings.Join(nr.Inputs.Catalog, ", "); a != b {
		diffs = append(diffs, "catalog "+cmp.Or(a, "none")+" -> "+cmp.Or(b, "none"))
	}
	unchanged = slices.Equal(pr.Inputs.Sources, nr.Inputs.Sources)
	if !unchanged {
		diffs = append(diffs, "sources")
	}
	return unchanged, cmp.Or(strings.Join(diffs, ", "), "fields")
}

// boolInt is 1 for true.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// shortCommit is a commit as git abbreviates it.
func shortCommit(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// The states of a declaration: a person's signed declaration, or a draft
// another signer proposed for a person to accept.
const (
	DeclarationDeclared = "declared"
	DeclarationDraft    = "draft"
)

// FirstDeclaredVersion is the version of a service's first declaration: one
// whose bundle repository holds no version yet, and a claim of an outside
// system no contract stands for, which starts its own series.
const FirstDeclaredVersion = "0.1.0"

// The signer classes a declaration names (delivery's actor classes; human
// is the person) and the issuer of an unsigned draft.
const (
	SignerClassHuman = "human"
	SignerClassAgent = "agent"
	SignerClassCI    = "ci"
	SignerUnsigned   = "none"
)

// InferredDeclaration is who declared a service from a record and how: the
// state, the identity that signed (Asker), the person an agent drafted for
// (OnBehalfOf, asserted, drafts only), the inferred service it came from as
// fleet.K8sCaller("", ns, kind, name), the kube-system namespace uid of the
// cluster read ("" when unread), the baseline it reuses, the proposed ranges
// the signer accepted (declared only) or requested (drafts only), for an
// accepted draft the draft it came from and, when a source named it, the
// service's source repository and folder with how each was found.
type InferredDeclaration struct {
	State        string               `json:"state" yaml:"state"`
	Asker        InferredSigner       `json:"asker" yaml:"asker"`
	OnBehalfOf   string               `json:"onBehalfOf,omitempty" yaml:"onBehalfOf,omitempty"`
	InferredFrom string               `json:"inferredFrom,omitempty" yaml:"inferredFrom,omitempty"`
	Cluster      string               `json:"cluster,omitempty" yaml:"cluster,omitempty"`
	Baseline     *InferredBaseline    `json:"baseline,omitempty" yaml:"baseline,omitempty"`
	Accepted     []InferredAcceptance `json:"accepted,omitempty" yaml:"accepted,omitempty"`
	Requested    []InferredAcceptance `json:"requested,omitempty" yaml:"requested,omitempty"`
	Draft        *InferredDraft       `json:"draft,omitempty" yaml:"draft,omitempty"`
	// Adapters are the adapters (repository@digest) of an offering binding
	// the declarer vouches for: those the declared version adds or changes,
	// those a person-declared base vouched for and those the plan named
	// for the person to acknowledge. A provision gate lets an adapter's own
	// publisher attest it only when the declaration lists it.
	Adapters []string `json:"adapters,omitempty" yaml:"adapters,omitempty"`
	// Repository is absent when no source named one: unknown is never
	// written as a value.
	Repository *InferredSourceRepository `json:"repository,omitempty" yaml:"repository,omitempty"`
}

// InferredSourceRepository is where a declared service's source lives and
// how it was found: the repository URL as https://<host>/<path>, the rung of
// the ladder that named it (RepositoryRungs), the CI signer whose
// certificate attested it (signed-provenance only), the folder inside the
// repository ("." for its root) and the rung that named the folder
// (FolderRungs). No object or namespace name is ever written.
type InferredSourceRepository struct {
	URL        string `json:"url" yaml:"url"`
	Rung       string `json:"rung" yaml:"rung"`
	Signer     string `json:"signer,omitempty" yaml:"signer,omitempty"`
	Folder     string `json:"folder" yaml:"folder"`
	FolderRung string `json:"folderRung" yaml:"folderRung"`
}

// The rung that named a repository: the person's own flag, a verified CI
// signature or provenance attestation, a GitOps source, the image's
// org.opencontainers.image.source label or a repository map entry.
const (
	RepositoryRungGiven      = "given"
	RepositoryRungSigned     = "signed-provenance"
	RepositoryRungGitOps     = "gitops"
	RepositoryRungImageLabel = "image-label"
	RepositoryRungMap        = "repository-map"
	FolderRungDefault        = "default"
	maxRepositoryURLBytes    = 512
	maxRepositoryFolderBytes = 256
	maxRepositorySignerBytes = 512
)

// RepositoryRungs and FolderRungs are the vocabularies of a repository's
// rung and folderRung.
var (
	RepositoryRungs = []string{RepositoryRungGiven, RepositoryRungSigned, RepositoryRungGitOps, RepositoryRungImageLabel, RepositoryRungMap}
	FolderRungs     = []string{RepositoryRungGiven, RepositoryRungGitOps, RepositoryRungMap, FolderRungDefault}
	repositoryURLRE = regexp.MustCompile(`^https?://[a-z0-9.-]+(:[0-9]+)?/[^?#@\s]+$`)
)

// InferredSigner is the identity that signed a declaration or a draft and
// its class; an unsigned draft's is {"", none, agent}.
type InferredSigner struct {
	Subject string `json:"subject" yaml:"subject"`
	Issuer  string `json:"issuer" yaml:"issuer"`
	Class   string `json:"class" yaml:"class"`
}

// InferredBaseline is the published version a declaration starts from: its
// version, its bundle and its deploy artifact (empty when it has none), each
// pinned by digest.
type InferredBaseline struct {
	Version string `json:"version" yaml:"version"`
	Bundle  string `json:"bundle" yaml:"bundle"`
	Deploy  string `json:"deploy,omitempty" yaml:"deploy,omitempty"`
}

// InferredAcceptance is one proposed range a signer accepted or requested:
// the record field "dependencies[<name>].compatibility" and the range.
type InferredAcceptance struct {
	Field string `json:"field" yaml:"field"`
	Range string `json:"range" yaml:"range"`
}

// InferredDraft is the draft an accepted declaration came from: its tag, its
// bundle pinned by digest, who signed it and whom it was drafted for.
type InferredDraft struct {
	Tag        string         `json:"tag" yaml:"tag"`
	Digest     string         `json:"digest" yaml:"digest"`
	Asker      InferredSigner `json:"asker" yaml:"asker"`
	OnBehalfOf string         `json:"onBehalfOf,omitempty" yaml:"onBehalfOf,omitempty"`
}

var (
	// inferredFromRE is fleet.K8sCaller's form: "k8s:", an optional escaped
	// cluster id, then namespace/kind/name. pkg/contract imports no fleet, so
	// a fleet test keeps the two in step.
	inferredFromRE = regexp.MustCompile(`^k8s:([^/\s]+/)?[^/\s]+/[^/\s]+/[^/\s]+$`)
	// acceptanceFieldRE is the record field a range is accepted on.
	acceptanceFieldRE = regexp.MustCompile(`^dependencies\[[^\[\]]+\]\.compatibility$`)
	draftTagRE        = regexp.MustCompile(`^draft-[1-9][0-9]*$`)
)

// externalInferredPrefix is the inferredFrom form of a claimed external
// system, the fleet's external subject.
const externalInferredPrefix = "external:"

// ExternalInferredFrom is the inferredFrom of a claim of the external
// system id.
func ExternalInferredFrom(id string) string { return externalInferredPrefix + id }

// InferredFromExternal is the external identity s claims, and whether s is
// that form. The identity is checked in code, never by widening
// inferredFromRE: a nested identity pattern overflows the WebKit worker
// stack (TestPatternsStayShallow).
func InferredFromExternal(s string) (string, bool) {
	id, ok := strings.CutPrefix(s, externalInferredPrefix)
	return id, ok && validIdentity(id)
}

// offeringInferredPrefix is the inferredFrom form of an offering accepted
// from a producer's inferred offering.
const offeringInferredPrefix = "offering:"

// OfferingInferredFrom is the inferredFrom of an offering accepted from
// producer's inferred offering service, contributed as digest.
func OfferingInferredFrom(producer, service, digest string) string {
	return offeringInferredPrefix + producer + "/" + service + "@" + digest
}

// InferredFromOffering is the producer, service and contribution digest an
// accepted offering's inferredFrom (offering:<producer>/<service>@sha256:<hex>)
// names, and whether s is that form. Like the external form it is checked in
// code, never by widening inferredFromRE.
func InferredFromOffering(s string) (producer, service, d string, ok bool) {
	rest, ok := strings.CutPrefix(s, offeringInferredPrefix)
	name, d, at := strings.Cut(rest, "@")
	producer, service, slash := strings.Cut(name, "/")
	if !ok || !at || !slash || !validProducer(producer) || !ValidServiceName(service) || !digest.Valid(d) {
		return "", "", "", false
	}
	return producer, service, d, true
}

// validInferredFrom reports whether s is a workload (k8s:), an external
// system (external:) or an accepted offering (offering:) inferredFrom.
func validInferredFrom(s string) bool {
	_, external := InferredFromExternal(s)
	_, _, _, offering := InferredFromOffering(s)
	return external || offering || inferredFromRE.MatchString(s)
}

// checkDeclaration is why d cannot be a record's declaration, as a suffix of
// "declaration", or nil: another state; a declared record not signed by a
// person or a draft signed by one; an unsigned asker other than
// {"", none, agent}; onBehalfOf or requested off a draft, accepted or a
// draft reference off a declared record; a malformed range, inferredFrom,
// baseline, draft reference or cluster uid.
func checkDeclaration(d *InferredDeclaration) error {
	if d == nil {
		return nil
	}
	if err := checkDeclarationState(d); err != nil {
		return err
	}
	if err := checkAcceptances(".accepted", d.Accepted); err != nil {
		return err
	}
	if err := checkAcceptances(".requested", d.Requested); err != nil {
		return err
	}
	switch {
	case d.InferredFrom != "" && !validInferredFrom(d.InferredFrom):
		return errors.New(".inferredFrom is not k8s:[<cluster>/]<namespace>/<Kind>/<name>, external:<identity> or offering:<producer>/<service>@sha256:<hex>")
	case len(d.Cluster) > 64:
		return errors.New(".cluster is longer than 64 bytes")
	}
	if err := checkBaseline(d.Baseline); err != nil {
		return err
	}
	if err := checkDraftRef(d.Draft); err != nil {
		return err
	}
	if err := checkAdapters(d); err != nil {
		return err
	}
	return checkRepository(d.Repository)
}

// checkRepository is why r cannot be a declaration's repository, or nil: a
// URL other than https?://<lowercase host>[:port]/<path> with no
// credentials, query, fragment, control character, trailing ".git" or "/"
// (at most 512 bytes); a rung or folderRung off its vocabulary; a signer off
// signed-provenance, or missing on it (at most 512 bytes); a folder that is
// not a clean relative slash path ("." for the root, no "..", at most 256
// bytes).
func checkRepository(r *InferredSourceRepository) error {
	switch {
	case r == nil:
		return nil
	case !ValidRepositoryURL(r.URL):
		return errors.New(".repository.url is not https://<host>/<path> (no credentials, query, fragment or .git, at most 512 bytes)")
	case !slices.Contains(RepositoryRungs, r.Rung):
		return fmt.Errorf(".repository.rung is %q, want one of %s", r.Rung, strings.Join(RepositoryRungs, ", "))
	case !slices.Contains(FolderRungs, r.FolderRung):
		return fmt.Errorf(".repository.folderRung is %q, want one of %s", r.FolderRung, strings.Join(FolderRungs, ", "))
	case (r.Signer != "") != (r.Rung == RepositoryRungSigned):
		return errors.New(".repository.signer is set exactly when rung is signed-provenance")
	case len(r.Signer) > maxRepositorySignerBytes || hasControl(r.Signer):
		return errors.New(".repository.signer is longer than 512 bytes or holds a control character")
	case !ValidRepositoryFolder(r.Folder):
		return errors.New(`.repository.folder is not a clean relative slash path ("." for the root, no "..", at most 256 bytes)`)
	}
	return nil
}

// ValidRepositoryURL reports whether u is a repository URL a record holds:
// https?://<lowercase host>[:port]/<path> with no credentials, query,
// fragment, control character, trailing ".git" or "/", at most 512 bytes.
func ValidRepositoryURL(u string) bool {
	return len(u) <= maxRepositoryURLBytes && repositoryURLRE.MatchString(u) && !hasControl(u) &&
		!strings.HasSuffix(u, ".git") && !strings.HasSuffix(u, "/")
}

// ValidRepositoryFolder reports whether f is a repository folder a record
// holds: "." or a clean relative slash path with no ".." segment, no
// backslash or control character, at most 256 bytes.
func ValidRepositoryFolder(f string) bool {
	return len(f) <= maxRepositoryFolderBytes && path.Clean(f) == f && !strings.HasPrefix(f, "/") &&
		!slices.Contains(strings.Split(f, "/"), "..") && !strings.ContainsRune(f, '\\') && !hasControl(f)
}

// hasControl reports whether s holds an ASCII control character.
func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// checkDeclarationState is why d's state, asker and the members its state
// allows do not agree, or nil.
func checkDeclarationState(d *InferredDeclaration) error {
	if err := checkSigner(".asker", d.Asker); err != nil {
		return err
	}
	switch d.State {
	case DeclarationDeclared:
		switch {
		case d.Asker.Class != SignerClassHuman || d.Asker.Subject == "":
			return errors.New(": a declared record is signed by a person (asker.class human, with a subject)")
		case d.OnBehalfOf != "":
			return errors.New(".onBehalfOf is only on a draft")
		case len(d.Requested) > 0:
			return errors.New(".requested is only on a draft")
		}
	case DeclarationDraft:
		switch {
		case d.Asker.Class == SignerClassHuman:
			return errors.New(": a draft is never signed by a person (asker.class human)")
		case len(d.Accepted) > 0:
			return errors.New(".accepted is only on a declared record")
		case d.Draft != nil:
			return errors.New(".draft is only on a declared record")
		}
	default:
		return fmt.Errorf(".state is %q, want declared or draft", d.State)
	}
	return nil
}

// checkSigner is why s cannot be the signer at path, or nil: another class,
// no issuer, or an unsigned signer other than {"", none, agent}.
func checkSigner(path string, s InferredSigner) error {
	switch {
	case s.Class != SignerClassHuman && s.Class != SignerClassAgent && s.Class != SignerClassCI:
		return fmt.Errorf("%s.class is %q, want human, agent or ci", path, s.Class)
	case s.Issuer == "":
		return fmt.Errorf("%s.issuer is empty", path)
	case s.Issuer == SignerUnsigned && (s.Subject != "" || s.Class != SignerClassAgent):
		return fmt.Errorf("%s of an unsigned draft is exactly {subject: \"\", issuer: none, class: agent}", path)
	}
	return nil
}

// checkAcceptances is why list cannot be the ranges at path, or nil.
func checkAcceptances(path string, list []InferredAcceptance) error {
	seen := map[string]bool{}
	for i, a := range list {
		switch {
		case !acceptanceFieldRE.MatchString(a.Field):
			return fmt.Errorf("%s[%d].field is %q, want dependencies[<name>].compatibility", path, i, a.Field)
		case seen[a.Field]:
			return fmt.Errorf("%s[%d].field %q is listed twice", path, i, a.Field)
		}
		if _, err := ParseRange(a.Range); err != nil {
			return fmt.Errorf("%s[%d].range is not a semver range", path, i)
		}
		seen[a.Field] = true
	}
	return nil
}

// MaxDeclarationAdapters bounds the adapters one declaration vouches for.
const MaxDeclarationAdapters = 64

// checkAdapters is why d's adapters cannot be a declaration's, or nil: on
// a draft, more than MaxDeclarationAdapters, one listed twice or one that
// is not repository@digest.
func checkAdapters(d *InferredDeclaration) error {
	switch {
	case len(d.Adapters) == 0:
		return nil
	case d.State != DeclarationDeclared:
		return errors.New(".adapters is only on a declared record")
	case len(d.Adapters) > MaxDeclarationAdapters:
		return fmt.Errorf(".adapters lists %s, over the %d bound", words.Count(len(d.Adapters), "adapter", "adapters"), MaxDeclarationAdapters)
	}
	for i, a := range d.Adapters {
		switch {
		case !pinnedRef(a) || strings.HasPrefix(a, OCIScheme):
			return fmt.Errorf(".adapters[%d] %q is not <repository>@<digest>", i, a)
		case slices.Contains(d.Adapters[:i], a):
			return fmt.Errorf(".adapters[%d] %q is listed twice", i, a)
		}
	}
	return nil
}

// checkBaseline is why b cannot be a declaration's baseline, or nil.
func checkBaseline(b *InferredBaseline) error {
	if b == nil {
		return nil
	}
	if _, err := semver.Parse(b.Version, semver.Strict); err != nil {
		return fmt.Errorf(".baseline.version %q is not a version", b.Version)
	}
	if !pinnedRef(b.Bundle) || (b.Deploy != "" && !pinnedRef(b.Deploy)) {
		return errors.New(".baseline.bundle and .deploy are <repository>@sha256:<64 hex>")
	}
	return nil
}

// pinnedRef reports whether ref is a repository pinned by a sha256 digest,
// with no tag: <repository>@sha256:<64 hex>.
func pinnedRef(ref string) bool {
	r, err := ParseOCIReference(ref)
	return err == nil && r.Tag == "" && r.RequireDigest() == nil
}

// checkDraftRef is why r cannot name the draft a declaration accepted, or nil.
func checkDraftRef(r *InferredDraft) error {
	switch {
	case r == nil:
		return nil
	case !draftTagRE.MatchString(r.Tag):
		return fmt.Errorf(".draft.tag is %q, want draft-<n>", r.Tag)
	case !pinnedRef(r.Digest):
		return errors.New(".draft.digest is <repository>@sha256:<64 hex>")
	case r.Asker.Class == SignerClassHuman:
		return errors.New(".draft.asker: a draft is never signed by a person")
	}
	return checkSigner(".draft.asker", r.Asker)
}

// sortedAcceptances is a copy of list sorted by field.
func sortedAcceptances(list []InferredAcceptance) []InferredAcceptance {
	out := slices.Clone(list)
	slices.SortFunc(out, func(a, b InferredAcceptance) int { return strings.Compare(a.Field, b.Field) })
	return out
}
