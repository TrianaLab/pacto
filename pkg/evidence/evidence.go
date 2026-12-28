// Package evidence defines the Option A observation model: a discriminated Observation carrying an Outcome
// and a single json.RawMessage payload set iff Outcome == Observed. Assertion identity lives on SubjectRef
// (INV-1b); the Kind<->Subject.Kind pairing is enforced by validate() (INV-1c). Spec section 3.
package evidence

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// SubjectRef identifies the specific entity an observation is about. For per-assertion kinds it names the
// assertion (capability type, interface name, dependency name, configuration name); for service-scoped
// kinds (workload, persistence) it names the service (c.Service.Name). Identity lives here, not in the
// payload, so a non-Observed observation is still attributable. Environment is set only on a
// non-Observed ResourceProvisioned observation, which has no payload to name the consumer environment in.
type SubjectRef struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Environment string `json:"environment,omitempty"`
}

// ExtensionSubject reports whether s names an extension capability. An extension capability ref is
// namespaced (it holds a "/"); health and metrics never do.
func ExtensionSubject(s SubjectRef) bool {
	return s.Kind == "capability" && strings.Contains(s.Name, "/")
}

// Provenance tracks how an observation was collected.
type Provenance struct {
	Collector  string    `json:"collector"`
	DetectedAt time.Time `json:"detectedAt"`
}

// ObservationKind enumerates observation types.
type ObservationKind string

const (
	CapabilityObserved   ObservationKind = "CapabilityObserved"
	WorkloadObserved     ObservationKind = "WorkloadObserved"
	InterfaceObserved    ObservationKind = "InterfaceObserved"
	DependencyReachable  ObservationKind = "DependencyReachable"
	ConfigurationPresent ObservationKind = "ConfigurationPresent"
	PersistenceObserved  ObservationKind = "PersistenceObserved"
	ResourceProvisioned  ObservationKind = "ResourceProvisioned"
	ResourceUsage        ObservationKind = "ResourceUsage"
)

// Known reports whether k is an observation kind this build understands.
func (k ObservationKind) Known() bool { return len(k.subjectKinds()) > 0 }

// ProviderReported reports whether k is a kind a provider adapter reports about
// the resource a consumer asked for (ResourceProvisioned and ResourceUsage),
// never about the consumer's own runtime. A key reports these only when its
// allowlist lists them.
func (k ObservationKind) ProviderReported() bool {
	return k == ResourceProvisioned || k == ResourceUsage
}

// Outcome is the collection verdict. Exactly Observed carries a payload. There is NO OutcomeAbsent.
type Outcome string

const (
	Observed     Outcome = "Observed"     // collected; Value present
	Unsupported  Outcome = "Unsupported"  // collector cannot observe this dimension
	Failed       Outcome = "Failed"       // collection attempted and errored
	Stale        Outcome = "Stale"        // last known data too old to trust
	Insufficient Outcome = "Insufficient" // partial/ambiguous, not conclusive (incl. within-window negatives)
)

// Valid reports whether o is one of the five outcomes.
func (o Outcome) Valid() bool {
	switch o {
	case Observed, Unsupported, Failed, Stale, Insufficient:
		return true
	}
	return false
}

// Typed payloads carry observed FACTS only; identity is on SubjectRef (INV-1b migration).
type CapabilityObservation struct {
	Present bool `json:"present"`
	// Healthy is what the capability's own check reported when it answered: false when a declared health
	// endpoint answered 5xx or a declared readiness probe on it is failing; nil when not reported. It
	// requires Present == true: an absent capability reports no health.
	Healthy *bool `json:"healthy,omitempty"`
	// Details is the producer's own free-form account of an extension capability (for a backup
	// operator, the time of the last backup). It is allowed only on an extension subject, must be a
	// JSON object of at most MaxCapabilityDetailsBytes and is never interpreted by Pacto.
	Details json.RawMessage `json:"details,omitempty"`
}

// MaxCapabilityDetailsBytes bounds CapabilityObservation.Details in bytes.
const MaxCapabilityDetailsBytes = 2048

// ValidCapabilityDetails reports why raw is not acceptable as CapabilityObservation.Details: it must be
// a JSON object of at most MaxCapabilityDetailsBytes.
func ValidCapabilityDetails(raw json.RawMessage) error {
	if len(raw) > MaxCapabilityDetailsBytes {
		return fmt.Errorf("details exceed %s", words.Count(MaxCapabilityDetailsBytes, "byte", "bytes"))
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return errors.New("details must be a JSON object")
	}
	return nil
}

type WorkloadObservation struct {
	Type string `json:"type"`
}
type InterfaceObservation struct {
	Type    string `json:"type"`
	Present bool   `json:"present"` // AVAILABILITY / reachability (B1)
	// Protocol is the wire protocol family a probe saw on the port; empty = not probed or no answer.
	Protocol Protocol `json:"protocol,omitempty"`
	// Exposure is how far the interface is reachable from; empty = unknown.
	Exposure Exposure `json:"exposure,omitempty"`
}
type DependencyObservation struct {
	Reachable bool `json:"reachable"`
	// Version is the provider's deployed contract version; empty = unknown.
	Version string `json:"version,omitempty"`
	// Undeclared marks a peer the producer resolved to a Pacto-managed service that matches no declared
	// dependency. Subject.Name then names that service, not a contract dependency.
	Undeclared bool `json:"undeclared,omitempty"`
}
type ConfigurationObservation struct {
	Present    bool `json:"present"`
	Conformant bool `json:"conformant"` // meaningful only when Present==true AND conformance was evaluated
	// Mismatches names each running value outside the parameter space of the offering the
	// configuration consumes, by parameter code and path, never by value (INV-5).
	Mismatches []ParameterMismatch `json:"mismatches,omitempty"`
}

// ParameterMismatch is one running value outside an offering's parameter space: the catalog's
// parameter code (ParameterOutOfRange, ParameterNotDeclared and the rest) and the path of the value.
type ParameterMismatch struct {
	Code string `json:"code"`
	Path string `json:"path"`
}
type PersistenceObservation struct {
	Durable bool `json:"durable"`
	// Shared is true when one durable claim is mounted by more than one replica, false for per-replica
	// claims or a single replica, nil when unknown.
	Shared *bool `json:"shared,omitempty"`
}

// ProvisionPhase is the provisioning state a provider reports for a requested resource.
type ProvisionPhase string

const (
	PhaseRequested    ProvisionPhase = "Requested"    // the provider accepted the request
	PhaseProvisioning ProvisionPhase = "Provisioning" // the provider is creating or updating the resource
	PhaseReady        ProvisionPhase = "Ready"        // the resource exists and is usable
	PhaseFailed       ProvisionPhase = "Failed"       // the provider could not provision the resource
	PhaseDeleting     ProvisionPhase = "Deleting"     // the provider is retiring the resource
)

func (p ProvisionPhase) valid() bool {
	switch p {
	case PhaseRequested, PhaseProvisioning, PhaseReady, PhaseFailed, PhaseDeleting:
		return true
	}
	return false
}

// ProvisionedObservation is a provider's report on the resource a consumer asked for. It is limited by
// design: Provider is a free slug (no product enum) and strict decode rejects any other key. ExternalRef is
// an opaque handle the adapter chooses and every viewer of the consumer reads, so the adapter keeps it
// free of secrets; validation refuses a URL that carries credentials.
// UsageNotReported is the reporter's own statement that it reports no
// ResourceUsage for this resource, so a reader tells it apart from a gap.
// Mismatches are the dot paths where the resource the provider observed after
// apply differs from the request: paths only, never values, at most
// [MaxProvisionMismatches].
type ProvisionedObservation struct {
	Provider         string         `json:"provider"`
	ExternalRef      string         `json:"externalRef,omitempty"`
	Phase            ProvisionPhase `json:"phase"`
	Environment      string         `json:"environment,omitempty"`
	UsageNotReported bool           `json:"usageNotReported,omitempty"`
	Mismatches       []string       `json:"mismatches,omitempty"`
	// Wrap is set on a report about a wrapped workload the provider adopted
	// read-only: WrapObserve while its render differs from what runs
	// (Mismatches holds the paths) or has matched fewer times than the
	// provider needs, WrapReadyToManage once it matched every time, and
	// WrapValuesUnobservable for a Helm release whose values its provider
	// does not report (Mismatches then holds where the render differs from
	// the values captured at draft).
	Wrap string `json:"wrap,omitempty"`
	// ConnectionSecret is the name of the Secret the provider writes the
	// resource's connection keys to in the consumer's namespace, set only when
	// the offering gives its keys to the workload. The fleet reads from it
	// whether the workload references that Secret. A name, never a value.
	ConnectionSecret string `json:"connectionSecret,omitempty"`
	// ExpiresAt is when the provider says the resource stops being usable
	// unless renewed, such as a certificate's end of validity.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Reason is the provider's own words on why the resource is not Ready: at
	// most [MaxProvisionReasonBytes] printable bytes, never a URL with
	// credentials.
	Reason string `json:"reason,omitempty"`
	// Cluster is, on the report of an environment whose offering produces a
	// cluster, the identity that cluster exposes once Ready; nil until the
	// provider read every field.
	Cluster *ProducedCluster `json:"cluster,omitempty"`
	// Composed is what the resource composed in its own namespace, each
	// object as Kind[.group]/name, at most [MaxProvisionComposed]: on a
	// Ready report what it composes now, and on the Deleting report of a
	// delete that kept them (deletionPolicy Orphan) what the delete kept,
	// which only a delete-data operation removes.
	Composed []string `json:"composed,omitempty"`
	// Objects are the native objects the resource composed, each with one
	// condition, at most [MaxProvisionObjects].
	Objects []ProvisionedObject `json:"objects,omitempty"`
	// Status are the values the resource's status holds at the paths its
	// interface declares in outputs.status, by core status path: never a
	// path its schema marks secret, at most [MaxProvisionStatus] values of
	// at most [MaxProvisionStatusBytes] bytes each. A use's x-pacto-fills
	// reads them.
	Status map[string]string `json:"status,omitempty"`
}

// Bounds on the status values of one provisioning report.
const (
	MaxProvisionStatus      = 16
	MaxProvisionStatusBytes = 512
)

// ValidStatusValue reports whether v fits in a provisioning report's
// status: printable, at most MaxProvisionStatusBytes bytes and never a URL
// with credentials.
func ValidStatusValue(v string) bool {
	return len(v) <= MaxProvisionStatusBytes && !credentialURL.MatchString(v) &&
		!strings.ContainsFunc(v, func(r rune) bool { return !unicode.IsPrint(r) })
}

// MaxProvisionComposed bounds the composed objects of one provisioning
// report.
const MaxProvisionComposed = 50

// ComposedRef matches one composed object, Kind[.group]/name: a kind, an
// optional API group and a Kubernetes object name.
// The pattern holds the shape and the code the lengths (kind 63, group and
// name 253), so the pattern stays shallow.
var ComposedRef composedRef

type composedRef struct{}

var composedRefShape = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(\.[a-z0-9]([-a-z0-9.]*[a-z0-9])?)?/[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

// MatchString reports whether s is one composed object, Kind[.group]/name.
func (composedRef) MatchString(s string) bool {
	head, name, _ := strings.Cut(s, "/")
	kind, group, _ := strings.Cut(head, ".")
	return len(kind) <= 63 && len(group) <= 253 && len(name) <= 253 && composedRefShape.MatchString(s)
}

// ProvisionedObject is one native object a provisioned resource composed, as
// its provider read it: the kind, the namespace/name (name alone for a
// cluster-scoped object), a hash of its spec and the one condition that says
// whether it works. A NetworkPolicy's condition is Enforced, True only when
// the provider found a CNI that enforces policies, Unknown otherwise.
type ProvisionedObject struct {
	Kind      string                     `json:"kind" enum:"Gateway,HTTPRoute,GRPCRoute,NetworkPolicy,Certificate,DNSEndpoint,Claim"`
	Name      string                     `json:"name"`
	Hash      string                     `json:"hash" doc:"sha256:<hex> of the object's spec, so a client sees the object changed"`
	Condition ProvisionedCondition       `json:"condition" enum:"Programmed,Accepted,ResolvedRefs,Enforced,Ready,Synced"`
	Status    ProvisionedConditionStatus `json:"status" enum:"True,False,Unknown"`
}

// ProvisionedCondition names the condition a [ProvisionedObject] reports.
type ProvisionedCondition string

// The conditions of a provisioned object, by kind: Gateway Programmed,
// HTTPRoute and GRPCRoute Accepted then ResolvedRefs (the first that is not
// True, else ResolvedRefs), NetworkPolicy Enforced, Certificate and the
// claim Ready, DNSEndpoint Synced.
const (
	ConditionProgrammed   ProvisionedCondition = "Programmed"
	ConditionAccepted     ProvisionedCondition = "Accepted"
	ConditionResolvedRefs ProvisionedCondition = "ResolvedRefs"
	ConditionEnforced     ProvisionedCondition = "Enforced"
	ConditionReady        ProvisionedCondition = "Ready"
	ConditionSynced       ProvisionedCondition = "Synced"
)

// ProvisionedConditionStatus is a condition's status, as Kubernetes writes it.
type ProvisionedConditionStatus string

// The statuses of a provisioned object's condition.
const (
	ConditionTrue    ProvisionedConditionStatus = "True"
	ConditionFalse   ProvisionedConditionStatus = "False"
	ConditionUnknown ProvisionedConditionStatus = "Unknown"
)

// MaxProvisionObjects bounds the objects of one provisioning report.
const MaxProvisionObjects = 32

// provisionedKinds are the kinds a provisioned object may name, each with
// the conditions it may report.
var provisionedKinds = map[string][]ProvisionedCondition{
	"Gateway": {ConditionProgrammed}, "HTTPRoute": {ConditionAccepted, ConditionResolvedRefs},
	"GRPCRoute": {ConditionAccepted, ConditionResolvedRefs}, "NetworkPolicy": {ConditionEnforced},
	"Certificate": {ConditionReady}, "DNSEndpoint": {ConditionSynced}, "Claim": {ConditionReady},
}

// objectHash is the hash form of a provisioned object.
var objectHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Validate checks one provisioned object.
func (o ProvisionedObject) Validate() error {
	conds, ok := provisionedKinds[o.Kind]
	switch {
	case !ok:
		return fmt.Errorf("object kind %q is not one Pacto reads", o.Kind)
	case !slices.Contains(conds, o.Condition):
		return fmt.Errorf("a %s reports no condition %q", o.Kind, o.Condition)
	case o.Status != ConditionTrue && o.Status != ConditionFalse && o.Status != ConditionUnknown:
		return fmt.Errorf("condition status %q is not True, False or Unknown", o.Status)
	case o.Kind == "NetworkPolicy" && o.Status == ConditionFalse:
		return errors.New("a NetworkPolicy reads Enforced True or Unknown, never False")
	case !objectHash.MatchString(o.Hash):
		return fmt.Errorf("object hash %q must be sha256:<64 hex>", o.Hash)
	case len(o.Name) > maxObjectNameBytes || !objectName.MatchString(o.Name):
		return fmt.Errorf("object name %q must be namespace/name or name", o.Name)
	}
	return nil
}

// maxObjectNameBytes bounds a provisioned object's name: a namespace, a
// slash and an object name.
const maxObjectNameBytes = 63 + 1 + 253

// objectName is a Kubernetes object name, optionally after its namespace.
var objectName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?/)?[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// ProducedCluster is the identity of a cluster an environment offering
// produced, as its provider read it: the cluster's uid, the OIDC issuer of
// its service account tokens, the id of the key its member Pacto signs with
// and the namespace/name of the Secret holding its kubeconfig, which Pacto
// names and never reads. Each field is at most [MaxProducedClusterBytes]
// printable bytes, never a URL with credentials. IssuerCA, when the
// offering reports it, is the PEM certificate authority the issuer serves
// its discovery document and JWKS with, at most [MaxIssuerCABytes]: what a
// stack's ingest verifies the issuer with.
type ProducedCluster struct {
	UID              string `json:"uid"`
	OIDCIssuer       string `json:"oidcIssuer"`
	MemberKeyID      string `json:"memberKeyID"`
	KubeconfigSecret string `json:"kubeconfigSecret"`
	IssuerCA         string `json:"issuerCA,omitempty"`
}

// MaxProducedClusterBytes bounds each field of a produced cluster.
const MaxProducedClusterBytes = 253

// MaxIssuerCABytes bounds a produced cluster's issuer CA bundle.
const MaxIssuerCABytes = 16384

// Validate checks every field of c is set, bounded, printable and free of
// URL credentials, and that the kubeconfig Secret is namespace/name.
func (c ProducedCluster) Validate() error {
	for _, f := range []struct{ name, v string }{{"uid", c.UID}, {"oidcIssuer", c.OIDCIssuer},
		{"memberKeyID", c.MemberKeyID}, {"kubeconfigSecret", c.KubeconfigSecret}} {
		switch {
		case f.v == "":
			return fmt.Errorf("cluster.%s is empty", f.name)
		case len(f.v) > MaxProducedClusterBytes:
			return fmt.Errorf("cluster.%s exceeds %s", f.name, words.Count(MaxProducedClusterBytes, "byte", "bytes"))
		case strings.ContainsFunc(f.v, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) }):
			return fmt.Errorf("cluster.%s must be printable text with no space", f.name)
		case credentialURL.MatchString(f.v):
			return fmt.Errorf("cluster.%s must not carry URL credentials", f.name)
		}
	}
	if ns, name, ok := strings.Cut(c.KubeconfigSecret, "/"); !ok || !k8sname.Label(ns) || name == "" || strings.Contains(name, "/") {
		return fmt.Errorf("cluster.kubeconfigSecret %q must be namespace/name", c.KubeconfigSecret)
	}
	if c.IssuerCA != "" && (len(c.IssuerCA) > MaxIssuerCABytes || !pemCertificates(c.IssuerCA)) {
		return fmt.Errorf("cluster.issuerCA must be PEM certificates of at most %s", words.Count(MaxIssuerCABytes, "byte", "bytes"))
	}
	return nil
}

// The wrap states of a provisioning report about a wrapped workload.
// WrapValuesUnobservable is a wrapped Helm release, whose provider reports
// no values while it is observe-only: it never reads ready-to-manage, and
// its mismatches are where the values the wrap renders differ from the
// ones captured when the draft was made, evidence only.
const (
	WrapObserve            = "observe"
	WrapReadyToManage      = "ready-to-manage"
	WrapValuesUnobservable = "values-unobservable"
)

// pemCertificates reports whether s holds only PEM CERTIFICATE blocks, at
// least one.
func pemCertificates(s string) bool {
	rest, n := []byte(s), 0
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			return n > 0 && strings.TrimSpace(string(rest)) == ""
		}
		if b.Type != "CERTIFICATE" {
			return false
		}
		n++
	}
}

// MaxProvisionMismatches bounds the mismatch paths of one provisioning report.
const MaxProvisionMismatches = 20

// MaxProvisionReasonBytes bounds the reason of one provisioning report.
const MaxProvisionReasonBytes = 256

// BoundProvisionReason makes text a valid provisioning reason: control and
// format characters become spaces, the result is trimmed and cut to
// [MaxProvisionReasonBytes] on a rune boundary, and text that carries URL
// credentials is dropped.
func BoundProvisionReason(text string) string {
	if credentialURL.MatchString(text) {
		return ""
	}
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, text))
	for len(s) > MaxProvisionReasonBytes {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// mismatchPath is one mismatch entry: a dot path with optional indexes, so a
// value (after a colon, an equals sign or a space) never fits, of at most 253 bytes.
// The length is checked in code: a {1,253} repeat compiles to about 500 instructions, which overflows a WebKit
// worker's call stack at package init and stops the WASM demo loading (pkg/contract TestPatternsStayShallow).
var mismatchPath = regexp.MustCompile(`^[A-Za-z0-9_.\[\]-]+$`)

// credentialURL matches a URL with userinfo, such as postgres://user:password@host.
var credentialURL = regexp.MustCompile(`://[^/@]*@`)

// Bounds on a ResourceProvisioned payload.
const (
	maxSlugBytes        = k8sname.MaxLabel
	maxExternalRefBytes = 253
)

// secretNamePattern is the DNS subdomain rule a Kubernetes Secret name follows.
var secretNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

func validSecretName(s string) bool {
	return len(s) <= maxExternalRefBytes && secretNamePattern.MatchString(s)
}

// ValidEnvironment reports whether s is a valid environment name in a provisioning report.
func ValidEnvironment(s string) bool { return k8sname.Label(s) }

// ProvisionedEnvironment is the consumer environment a ResourceProvisioned observation is about: the
// payload's for an Observed one, the subject's otherwise.
func (o Observation) ProvisionedEnvironment() string {
	if p, err := o.GetProvisionedObservation(); err == nil {
		return p.Environment
	}
	return o.Subject.Environment
}

// UsageEnvironment is the consumer environment a ResourceUsage observation is
// about: the payload's for an Observed one, the subject's otherwise.
func (o Observation) UsageEnvironment() string {
	if p, err := o.GetUsageObservation(); err == nil {
		return p.Environment
	}
	return o.Subject.Environment
}

// ValidateProvisioned checks a ResourceProvisioned payload beyond its shape. The
// fleet applies it again to every provisioning record it ingests.
func ValidateProvisioned(p ProvisionedObservation) error {
	switch {
	case !k8sname.Label(p.Provider):
		return fmt.Errorf("provider %q must be a lowercase slug of at most %s", p.Provider, words.Count(maxSlugBytes, "byte", "bytes"))
	case !p.Phase.valid():
		return fmt.Errorf("unknown phase %q", p.Phase)
	case p.Wrap != "" && p.Wrap != WrapObserve && p.Wrap != WrapReadyToManage && p.Wrap != WrapValuesUnobservable:
		return fmt.Errorf("unknown wrap state %q", p.Wrap)
	case p.ConnectionSecret != "" && !validSecretName(p.ConnectionSecret):
		return fmt.Errorf("connectionSecret %q must be a Kubernetes object name of at most %s", p.ConnectionSecret, words.Count(maxExternalRefBytes, "byte", "bytes"))
	}
	if err := validProvisionLists(p.Mismatches, p.Composed); err != nil {
		return err
	}
	if err := validProvisionedObjects(p.Objects); err != nil {
		return err
	}
	if err := validProvisionStatus(p.Status); err != nil {
		return err
	}
	if err := validProvisionReason(p.Reason); err != nil {
		return err
	}
	if p.Cluster != nil {
		if err := p.Cluster.Validate(); err != nil {
			return err
		}
	}
	return validResourceRef(p.ExternalRef, p.Environment)
}

// validProvisionLists bounds a provisioning report's mismatches and composed
// objects and checks the shape of each.
func validProvisionLists(mismatches, composed []string) error {
	if len(mismatches) > MaxProvisionMismatches {
		return fmt.Errorf("%s exceed the limit of %d", words.Count(len(mismatches), "mismatch", "mismatches"), MaxProvisionMismatches)
	}
	if len(composed) > MaxProvisionComposed {
		return fmt.Errorf("%d composed objects exceed the limit of %d", len(composed), MaxProvisionComposed)
	}
	for _, c := range composed {
		if !ComposedRef.MatchString(c) {
			return fmt.Errorf("composed %q must be Kind[.group]/name", c)
		}
	}
	for _, m := range mismatches {
		if len(m) > 253 || !mismatchPath.MatchString(m) {
			return fmt.Errorf("mismatch %q must be a dot path of at most 253 bytes, with no value", m)
		}
	}
	return nil
}

// validProvisionedObjects bounds a provisioning report's composed objects:
// at most MaxProvisionObjects, each valid.
func validProvisionedObjects(objs []ProvisionedObject) error {
	if len(objs) > MaxProvisionObjects {
		return fmt.Errorf("%s exceed the limit of %d", words.Count(len(objs), "object", "objects"), MaxProvisionObjects)
	}
	for _, o := range objs {
		if err := o.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// validProvisionStatus bounds a provisioning report's status values: at
// most MaxProvisionStatus, each at a dot path and a ValidStatusValue.
func validProvisionStatus(status map[string]string) error {
	if len(status) > MaxProvisionStatus {
		return fmt.Errorf("%d status values exceed the limit of %d", len(status), MaxProvisionStatus)
	}
	for k, v := range status {
		switch {
		case !mismatchPath.MatchString(k):
			return fmt.Errorf("status path %q must be a dot path of at most 253 bytes", k)
		case !ValidStatusValue(v):
			return fmt.Errorf("status %s must be printable text of at most %s with no URL credentials", k, words.Count(MaxProvisionStatusBytes, "byte", "bytes"))
		}
	}
	return nil
}

// validProvisionReason bounds a provisioning report's reason: printable text
// with no URL credentials.
func validProvisionReason(reason string) error {
	switch {
	case len(reason) > MaxProvisionReasonBytes:
		return fmt.Errorf("reason exceeds %s", words.Count(MaxProvisionReasonBytes, "byte", "bytes"))
	case strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }):
		return errors.New("reason must be printable text")
	case credentialURL.MatchString(reason):
		return errors.New("reason must not carry URL credentials")
	}
	return nil
}

// validResourceRef applies the rules a provisioning and a usage report share to
// the external reference and the environment.
func validResourceRef(externalRef, environment string) error {
	switch {
	case len(externalRef) > maxExternalRefBytes:
		return fmt.Errorf("externalRef exceeds %s", words.Count(maxExternalRefBytes, "byte", "bytes"))
	case strings.ContainsFunc(externalRef, func(r rune) bool { return !unicode.IsPrint(r) }):
		return errors.New("externalRef must be printable text")
	case credentialURL.MatchString(externalRef):
		return errors.New("externalRef must not carry URL credentials")
	case environment != "" && !k8sname.Label(environment):
		return fmt.Errorf("environment %q must be a lowercase slug of at most %s", environment, words.Count(maxSlugBytes, "byte", "bytes"))
	}
	return nil
}

// UsageObservation is a provider's report on how much of the resource a
// consumer asked for is used, and what it costs. Like ProvisionedObservation it
// is limited by design: strict decode rejects any other key, a report carries
// at least one metric or a cost, and Pacto never sums or converts the figures.
type UsageObservation struct {
	Provider    string        `json:"provider"`
	ExternalRef string        `json:"externalRef,omitempty"`
	Environment string        `json:"environment,omitempty"`
	Metrics     []UsageMetric `json:"metrics,omitempty"`
	Cost        *UsageCost    `json:"cost,omitempty"`
}

// UsageMetric is one measured quantity, such as storage-used 31 Gi.
type UsageMetric struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
}

// UsageCost is what the resource costs over Period: Amount is a decimal string,
// Currency an ISO 4217 code and Period an ISO 8601 duration of one unit from
// P1D to P1Y.
type UsageCost struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Period   string `json:"period"`
}

// Bounds on a ResourceUsage payload.
const (
	maxUsageMetrics = 16
	// maxMetricValue keeps a figure readable and far from float64's edge.
	maxMetricValue = 1e18
)

var (
	unitPattern     = regexp.MustCompile(`^[!-~]{1,16}$`)
	amountPattern   = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,6})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	periodPattern   = regexp.MustCompile(`^P([0-9]{1,3})([DWMY])$`)
)

// periodDays is the approximate length of one unit of a cost period, in days.
var periodDays = map[string]int{"D": 1, "W": 7, "M": 30, "Y": 365}

// ValidateUsage checks a ResourceUsage payload beyond its shape. The fleet
// applies it again to every usage record it ingests.
func ValidateUsage(p UsageObservation) error {
	switch {
	case !k8sname.Label(p.Provider):
		return fmt.Errorf("provider %q must be a lowercase slug of at most %s", p.Provider, words.Count(maxSlugBytes, "byte", "bytes"))
	case len(p.Metrics) == 0 && p.Cost == nil:
		return errors.New("a usage report carries at least one metric or a cost")
	case len(p.Metrics) > maxUsageMetrics:
		return fmt.Errorf("a usage report carries at most %s", words.Count(maxUsageMetrics, "metric", "metrics"))
	}
	if err := validResourceRef(p.ExternalRef, p.Environment); err != nil {
		return err
	}
	seen := make(map[string]bool, len(p.Metrics))
	for _, m := range p.Metrics {
		if err := validateMetric(m); err != nil {
			return err
		}
		if seen[m.Name] {
			return fmt.Errorf("metric %q is reported twice", m.Name)
		}
		seen[m.Name] = true
	}
	if p.Cost != nil {
		return validateCost(*p.Cost)
	}
	return nil
}

func validateMetric(m UsageMetric) error {
	switch {
	case !k8sname.Label(m.Name):
		return fmt.Errorf("metric name %q must be a lowercase slug of at most %s", m.Name, words.Count(maxSlugBytes, "byte", "bytes"))
	case m.Unit != "" && !unitPattern.MatchString(m.Unit):
		return fmt.Errorf("metric %q unit must be at most 16 printable ASCII bytes", m.Name)
	// The negated range also refuses NaN, which fails every comparison.
	case !(m.Value >= 0 && m.Value <= maxMetricValue):
		return fmt.Errorf("metric %q value must be a number from 0 to %g", m.Name, maxMetricValue)
	}
	return nil
}

func validateCost(c UsageCost) error {
	switch {
	case !amountPattern.MatchString(c.Amount):
		return fmt.Errorf("cost amount %q must be a decimal such as 212.40", c.Amount)
	case !currencyPattern.MatchString(c.Currency):
		return fmt.Errorf("cost currency %q must be an ISO 4217 code such as USD", c.Currency)
	}
	// ponytail: one unit per period (P30D, P1M, P1Y); a combined duration such as
	// P1M15D is refused. Add a full ISO 8601 parser if an adapter needs one.
	m := periodPattern.FindStringSubmatch(c.Period)
	if m == nil {
		return fmt.Errorf("cost period %q must be an ISO 8601 duration such as P30D", c.Period)
	}
	n, _ := strconv.Atoi(m[1]) // at most three digits, so it parses
	if days := n * periodDays[m[2]]; days < 1 || days > 365 {
		return fmt.Errorf("cost period %q must be from P1D to P1Y", c.Period)
	}
	return nil
}

// Observation is a single observed fact. Value holds the typed payload as raw JSON and is set iff
// Outcome == Observed. The Observed-implies-one-payload invariant is enforced by validate() at every
// JSON boundary.
type Observation struct {
	Kind       ObservationKind
	Subject    SubjectRef
	Outcome    Outcome
	Value      json.RawMessage // set iff Outcome == Observed
	Provenance Provenance
	// Detail says why a non-Observed outcome happened, in Pacto's own words
	// (for example the grant the operator lacks). It is in-process only and
	// never serialized: no wire form, signed envelope or OCI referrer carries
	// it, so no remote producer can write text into an Unknown finding.
	Detail string
}

// MaxObservationDetail bounds Observation.Detail in bytes.
const MaxObservationDetail = 256

type observationJSON struct {
	Kind       ObservationKind `json:"kind"`
	Subject    SubjectRef      `json:"subject"`
	Outcome    Outcome         `json:"outcome"`
	Value      json.RawMessage `json:"value,omitempty"`
	Provenance Provenance      `json:"provenance"`
}

// EvidenceSet is a timestamped collection of observations about a service. Subject is the runtime TARGET
// identity (e.g. namespace/service) — never substituted for a per-observation assertion identity.
type EvidenceSet struct {
	Subject      SubjectRef
	ContractRef  string
	Source       string
	ObservedAt   time.Time
	Observations []Observation
}

// subjectKinds lists the Subject.Kind values an ObservationKind pairs with (INV-1c). Per-assertion kinds
// name their assertion; workload/persistence are service-scoped; ResourceProvisioned names the consumer's
// configuration or dependency entry that asked for the resource. Empty means the kind is unknown.
func (k ObservationKind) subjectKinds() []string {
	switch k {
	case CapabilityObserved:
		return []string{"capability"}
	case InterfaceObserved:
		return []string{"interface"}
	case DependencyReachable:
		return []string{"dependency"}
	case ConfigurationPresent:
		return []string{"configuration"}
	case WorkloadObserved, PersistenceObserved:
		return []string{"service"}
	case ResourceProvisioned, ResourceUsage:
		return []string{"configuration", "dependency"}
	}
	return nil
}

// validate enforces: Kind/Outcome known; Subject.Kind pairs with Kind (INV-1c); Observed <=> exactly one
// payload present AND decodable as the declared kind; non-Observed => no payload.
func (o Observation) validate() error {
	want := o.Kind.subjectKinds()
	if len(want) == 0 {
		return fmt.Errorf("unknown observation kind: %q", o.Kind)
	}
	if !o.Outcome.Valid() {
		return fmt.Errorf("unknown outcome: %q", o.Outcome)
	}
	if !slices.Contains(want, o.Subject.Kind) {
		return fmt.Errorf("kind %s requires Subject.Kind %q, got %q (INV-1c)", o.Kind, strings.Join(want, `" or "`), o.Subject.Kind)
	}
	if err := o.checkSubjectEnvironment(); err != nil {
		return err
	}
	if o.Outcome == Observed {
		if o.Detail != "" {
			return errors.New("outcome Observed must not carry a detail")
		}
		if len(o.Value) == 0 {
			return fmt.Errorf("outcome Observed requires a value payload for kind %s", o.Kind)
		}
		return o.checkKind()
	}
	if len(o.Value) != 0 {
		return fmt.Errorf("outcome %s must not carry a value payload", o.Outcome)
	}
	if len(o.Detail) > MaxObservationDetail {
		return fmt.Errorf("detail exceeds %s", words.Count(MaxObservationDetail, "byte", "bytes"))
	}
	return nil
}

// checkSubjectEnvironment allows Subject.Environment only where a payload cannot carry it: on a
// non-Observed provider-reported observation, as a lowercase slug.
func (o Observation) checkSubjectEnvironment() error {
	switch env := o.Subject.Environment; {
	case env == "":
		return nil
	case !o.Kind.ProviderReported():
		return fmt.Errorf("kind %s takes no subject environment", o.Kind)
	case o.Outcome == Observed:
		return fmt.Errorf("an Observed %s observation names its environment in the payload", o.Kind)
	case !ValidEnvironment(env):
		return fmt.Errorf("subject environment %q must be a lowercase slug of at most %s", env, words.Count(maxSlugBytes, "byte", "bytes"))
	}
	return nil
}

// verdictKeys lists the payload keys an Observed value must carry per kind. A missing or null key would
// decode to the zero value and read as a confirmed negative (`{}` would become Present=false), so it is
// rejected instead. ConfigurationPresent's conformant is only required when present is true: it is
// meaningless for an absent configuration. Optional keys (protocol, version, shared...) stay optional.
var verdictKeys = map[ObservationKind][]string{
	CapabilityObserved:   {"present"},
	WorkloadObserved:     {"type"},
	InterfaceObserved:    {"type", "present"},
	DependencyReachable:  {"reachable"},
	ConfigurationPresent: {"present"},
	PersistenceObserved:  {"durable"},
	ResourceProvisioned:  {"provider", "phase"},
	ResourceUsage:        {"provider"},
}

// checkKind proves Value decodes as the payload type for Kind. Rejects EXTRA fields and any payload that
// omits a verdict-bearing key (verdictKeys).
func (o Observation) checkKind() error {
	if err := o.checkVerdictKeys(); err != nil {
		return fmt.Errorf("value does not match kind %s: %w", o.Kind, err)
	}
	var err error
	switch o.Kind {
	case CapabilityObserved:
		err = o.checkCapability()
	case WorkloadObserved:
		_, err = decode[WorkloadObservation](o.Value)
	case InterfaceObserved:
		_, err = decode[InterfaceObservation](o.Value)
	case DependencyReachable:
		_, err = decode[DependencyObservation](o.Value)
	case ConfigurationPresent:
		_, err = decode[ConfigurationObservation](o.Value)
	case PersistenceObserved:
		_, err = decode[PersistenceObservation](o.Value)
	case ResourceProvisioned, ResourceUsage:
		err = o.checkProviderPayload()
	}
	if err != nil {
		return fmt.Errorf("value does not match kind %s: %w", o.Kind, err)
	}
	return nil
}

// checkCapability decodes a CapabilityObserved payload. A standard capability may report health and
// carries no details; an extension capability reports present only, with optional bounded details.
func (o Observation) checkCapability() error {
	p, err := decode[CapabilityObservation](o.Value)
	switch {
	case err != nil:
		return err
	case ExtensionSubject(o.Subject) && p.Healthy != nil:
		return errors.New("an extension capability reports present only")
	case ExtensionSubject(o.Subject) && len(p.Details) != 0:
		return ValidCapabilityDetails(p.Details)
	case !ExtensionSubject(o.Subject) && len(p.Details) != 0:
		return errors.New("only an extension capability carries details")
	case p.Healthy != nil && !p.Present:
		return errors.New("an absent capability reports no health")
	}
	return nil
}

// checkProviderPayload decodes and validates a provider-reported payload.
func (o Observation) checkProviderPayload() error {
	if o.Kind == ResourceProvisioned {
		p, err := decode[ProvisionedObservation](o.Value)
		if err != nil {
			return err
		}
		return ValidateProvisioned(p)
	}
	if err := CheckMetricValues(o.Value); err != nil {
		return err
	}
	p, err := decode[UsageObservation](o.Value)
	if err != nil {
		return err
	}
	return ValidateUsage(p)
}

func (o Observation) checkVerdictKeys() error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(o.Value, &keys); err != nil {
		return err
	}
	required := verdictKeys[o.Kind]
	if o.Kind == ConfigurationPresent && string(keys["present"]) == "true" {
		required = append(required, "conformant")
	}
	for _, k := range required {
		if v, ok := keys[k]; !ok || string(v) == "null" {
			return fmt.Errorf("missing required key %q", k)
		}
	}
	return nil
}

// CheckMetricValues rejects a usage metric with no value in raw, a JSON object
// with a "metrics" array: a missing value would decode as 0 and read as a
// confirmed zero usage.
func CheckMetricValues(raw json.RawMessage) error {
	var p struct {
		Metrics []map[string]json.RawMessage `json:"metrics"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	for i, m := range p.Metrics {
		if v, ok := m["value"]; !ok || string(v) == "null" {
			return fmt.Errorf("metrics[%d]: missing required key \"value\"", i)
		}
	}
	return nil
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(&v)
	return v, err
}

// MarshalJSON implements custom JSON marshaling for Observation, running validate() and omitting value for
// non-Observed outcomes.
func (o Observation) MarshalJSON() ([]byte, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	j := observationJSON{Kind: o.Kind, Subject: o.Subject, Outcome: o.Outcome, Provenance: o.Provenance}
	if o.Outcome == Observed {
		j.Value = o.Value
	}
	return json.Marshal(j)
}

// UnmarshalJSON implements custom JSON unmarshaling for Observation, running validate() after decode.
func (o *Observation) UnmarshalJSON(data []byte) error {
	// A custom UnmarshalJSON does NOT inherit the outer decoder's
	// DisallowUnknownFields, so decode strictly here too — otherwise an unknown
	// field inside an observation is silently dropped even through a strict decode
	// of the enclosing EvidenceSet.
	var j observationJSON
	if err := strictjson.Unmarshal(data, &j); err != nil {
		return fmt.Errorf("unmarshal observation: %w", err)
	}
	*o = Observation{Kind: j.Kind, Subject: j.Subject, Outcome: j.Outcome, Value: j.Value, Provenance: j.Provenance}
	return o.validate()
}

// mustMarshal marshals a payload struct. The current payload types are closed structs of primitives, so
// json.Marshal cannot fail today — but a future payload with a non-marshalable field must fail LOUDLY
// (a programmer bug), never silently produce empty/invalid evidence.
func mustMarshal(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("evidence: marshal payload: %v", err))
	}
	return b
}

// NewCapabilityObserved constructs an Observed capability observation.
func NewCapabilityObserved(subject SubjectRef, present bool, prov Provenance) Observation {
	return Observation{Kind: CapabilityObserved, Subject: subject, Outcome: Observed,
		Value: mustMarshal(CapabilityObservation{Present: present}), Provenance: prov}
}

// NewCapabilityFailing constructs an Observed capability observation for a capability that answered but
// reports it is not healthy (a 5xx from its health endpoint, or a failing readiness probe on it).
func NewCapabilityFailing(subject SubjectRef, prov Provenance) Observation {
	unhealthy := false
	return Observation{Kind: CapabilityObserved, Subject: subject, Outcome: Observed,
		Value: mustMarshal(CapabilityObservation{Present: true, Healthy: &unhealthy}), Provenance: prov}
}

// NewWorkloadObserved constructs an Observed workload observation.
func NewWorkloadObserved(subject SubjectRef, wType string, prov Provenance) Observation {
	return Observation{Kind: WorkloadObserved, Subject: subject, Outcome: Observed,
		Value: mustMarshal(WorkloadObservation{Type: wType}), Provenance: prov}
}

// NewInterfaceObserved constructs an Observed interface observation carrying availability only.
func NewInterfaceObserved(subject SubjectRef, iType string, present bool, prov Provenance) Observation {
	return NewInterfaceObservation(subject, InterfaceObservation{Type: iType, Present: present}, prov)
}

// NewInterfaceObservation constructs an Observed interface observation from a full payload, for producers
// that also report Protocol or Exposure.
func NewInterfaceObservation(subject SubjectRef, p InterfaceObservation, prov Provenance) Observation {
	return Observation{Kind: InterfaceObserved, Subject: subject, Outcome: Observed,
		Value: mustMarshal(p), Provenance: prov}
}

// NewDependencyReachable constructs an Observed dependency observation carrying reachability only.
func NewDependencyReachable(subject SubjectRef, reachable bool, prov Provenance) Observation {
	return NewDependencyObservation(subject, DependencyObservation{Reachable: reachable}, prov)
}

// NewDependencyObservation constructs an Observed dependency observation from a full payload, for
// producers that also report Version or Undeclared.
func NewDependencyObservation(subject SubjectRef, p DependencyObservation, prov Provenance) Observation {
	return Observation{Kind: DependencyReachable, Subject: subject, Outcome: Observed,
		Value: mustMarshal(p), Provenance: prov}
}

// NewConfigurationPresent constructs an Observed configuration observation. When present is true,
// conformant indicates whether the config passed schema validation (meaningful only when evaluated),
// and mismatches name the values outside an offering's parameter space.
func NewConfigurationPresent(subject SubjectRef, present bool, conformant bool, prov Provenance, mismatches ...ParameterMismatch) Observation {
	return Observation{Kind: ConfigurationPresent, Subject: subject, Outcome: Observed,
		Value: mustMarshal(ConfigurationObservation{Present: present, Conformant: conformant, Mismatches: mismatches}), Provenance: prov}
}

// NewPersistenceObserved constructs an Observed persistence observation carrying durability only.
func NewPersistenceObserved(subject SubjectRef, durable bool, prov Provenance) Observation {
	return NewPersistenceObservation(subject, PersistenceObservation{Durable: durable}, prov)
}

// NewPersistenceObservation constructs an Observed persistence observation from a full payload, for
// producers that also report Shared.
func NewPersistenceObservation(subject SubjectRef, p PersistenceObservation, prov Provenance) Observation {
	return Observation{Kind: PersistenceObserved, Subject: subject, Outcome: Observed,
		Value: mustMarshal(p), Provenance: prov}
}

// NewResourceProvisioned constructs an Observed provisioning report. The payload is validated when the
// observation is marshalled or checked with ValidateEvidenceSet.
func NewResourceProvisioned(subject SubjectRef, p ProvisionedObservation, prov Provenance) Observation {
	return Observation{Kind: ResourceProvisioned, Subject: subject, Outcome: Observed,
		Value: mustMarshal(p), Provenance: prov}
}

// NewResourceUsage constructs an Observed usage report. The payload must pass
// ValidateUsage first: a non-finite value cannot be marshalled.
func NewResourceUsage(subject SubjectRef, p UsageObservation, prov Provenance) Observation {
	return Observation{Kind: ResourceUsage, Subject: subject, Outcome: Observed,
		Value: mustMarshal(p), Provenance: prov}
}

// NewUnobserved builds a payload-less observation for any non-Observed outcome. Identity is carried on
// subject so the observation stays attributable (INV-1b); the Kind<->Subject.Kind pairing is enforced.
func NewUnobserved(kind ObservationKind, subject SubjectRef, outcome Outcome, prov Provenance) (Observation, error) {
	return NewUnobservedDetail(kind, subject, outcome, prov, "")
}

// NewUnobservedDetail is NewUnobserved with a Detail that says why the outcome
// happened. The detail stays in process (see Observation.Detail).
func NewUnobservedDetail(kind ObservationKind, subject SubjectRef, outcome Outcome, prov Provenance, detail string) (Observation, error) {
	if outcome == Observed {
		return Observation{}, fmt.Errorf("NewUnobserved requires a non-Observed outcome, got %s", outcome)
	}
	o := Observation{Kind: kind, Subject: subject, Outcome: outcome, Provenance: prov, Detail: detail}
	if err := o.validate(); err != nil {
		return Observation{}, err
	}
	return o, nil
}

func get[T any](o Observation, want ObservationKind) (T, error) {
	var zero T
	if o.Outcome != Observed {
		return zero, fmt.Errorf("observation outcome is %s (not Observed): no payload", o.Outcome)
	}
	if o.Kind != want {
		return zero, fmt.Errorf("observation kind is %s, not %s", o.Kind, want)
	}
	return decode[T](o.Value)
}

// GetCapabilityObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetCapabilityObservation() (CapabilityObservation, error) {
	return get[CapabilityObservation](o, CapabilityObserved)
}

// GetWorkloadObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetWorkloadObservation() (WorkloadObservation, error) {
	return get[WorkloadObservation](o, WorkloadObserved)
}

// GetInterfaceObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetInterfaceObservation() (InterfaceObservation, error) {
	return get[InterfaceObservation](o, InterfaceObserved)
}

// GetDependencyObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetDependencyObservation() (DependencyObservation, error) {
	return get[DependencyObservation](o, DependencyReachable)
}

// GetConfigurationObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetConfigurationObservation() (ConfigurationObservation, error) {
	return get[ConfigurationObservation](o, ConfigurationPresent)
}

// GetPersistenceObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetPersistenceObservation() (PersistenceObservation, error) {
	return get[PersistenceObservation](o, PersistenceObserved)
}

// GetProvisionedObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetProvisionedObservation() (ProvisionedObservation, error) {
	return get[ProvisionedObservation](o, ResourceProvisioned)
}

// GetUsageObservation returns the typed payload iff Outcome == Observed and Kind matches.
func (o Observation) GetUsageObservation() (UsageObservation, error) {
	return get[UsageObservation](o, ResourceUsage)
}

// ValidateEvidenceSet checks structural validity of an EvidenceSet: top-level identity/source/timestamp
// and each observation (Subject/Provenance non-empty plus the Observation invariant via validate()).
func ValidateEvidenceSet(es EvidenceSet) []error {
	var errs []error
	if es.Subject.Kind == "" {
		errs = append(errs, errors.New("subject kind is empty"))
	}
	if es.Subject.Name == "" {
		errs = append(errs, errors.New("subject name is empty"))
	}
	if es.Subject.Environment != "" {
		errs = append(errs, errors.New("the evidence set subject takes no environment"))
	}
	if es.ContractRef == "" {
		errs = append(errs, errors.New("contract ref is empty"))
	}
	if es.Source == "" {
		errs = append(errs, errors.New("source is empty"))
	}
	if es.ObservedAt.IsZero() {
		errs = append(errs, errors.New("observed at is zero"))
	}
	// Assertion identity (ObservationKind + Subject.Kind + Subject.Name) must appear at most once, so
	// findObservation is deterministic and contradictory evidence cannot hide behind array ordering
	// (INV-3). Workload and persistence share a service Subject but differ in Kind, so they do not collide.
	seen := make(map[[3]string]bool, len(es.Observations))
	for i, obs := range es.Observations {
		if obs.Subject.Kind == "" || obs.Subject.Name == "" {
			errs = append(errs, fmt.Errorf("observation[%d]: subject kind or name is empty", i))
			continue
		}
		key := [3]string{string(obs.Kind), obs.Subject.Kind, obs.Subject.Name}
		if seen[key] {
			errs = append(errs, fmt.Errorf("observation[%d]: duplicate assertion identity %s/%s/%s", i, obs.Kind, obs.Subject.Kind, obs.Subject.Name))
			continue
		}
		seen[key] = true
		if obs.Provenance.Collector == "" {
			errs = append(errs, fmt.Errorf("observation[%d]: provenance collector is empty", i))
			continue
		}
		if obs.Provenance.DetectedAt.IsZero() {
			errs = append(errs, fmt.Errorf("observation[%d]: provenance detected at is zero", i))
			continue
		}
		if err := obs.validate(); err != nil {
			errs = append(errs, fmt.Errorf("observation[%d]: %w", i, err))
		}
	}
	return errs
}
