package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
	"gopkg.in/yaml.v3"
)

// Declarative adoption: two annotations a person commits next to an Argo CD
// Application, a Flux Kustomization or a Flux HelmRelease, which the operator
// reads and which removing reverts.
const (
	// AnnotationGate declares the impact gate on the object.
	AnnotationGate = "pacto.trianalab.io/gate"
	// AnnotationDelivery declares the move of the object's source to its
	// signed OCI bundle.
	AnnotationDelivery = "pacto.trianalab.io/delivery"
	// DeclaredGateImpact is the one value AnnotationGate accepts (GateImpact
	// is the pacto.impact gate id).
	DeclaredGateImpact = "impact"
	// DeliveryOCI is the one value AnnotationDelivery accepts.
	DeliveryOCI = "oci"
)

// The kinds that carry a declaration.
const (
	KindApplication   = "Application"
	KindKustomization = "Kustomization"
	KindHelmRelease   = "HelmRelease"
)

// AdoptionStep is how far an object is adopted: observed only, gated by
// impact, or delivered from its signed OCI bundle.
type AdoptionStep string

// The adoption steps.
const (
	AdoptionObserve AdoptionStep = "observe"
	AdoptionGate    AdoptionStep = "gate"
	AdoptionOCI     AdoptionStep = "oci"
)

// DeclaredBy says what declared a step: the object's annotation, the chart's
// object-label selector or its namespace-label selector.
type DeclaredBy string

// The declaration sources.
const (
	DeclaredByAnnotation DeclaredBy = "annotation"
	DeclaredBySelector   DeclaredBy = "selector"
	DeclaredByNamespace  DeclaredBy = "namespace"
)

// DeclaredObject is the object that declares a step.
type DeclaredObject struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// Words is how o reads in a sentence (workloadmanager.ObjectWords): the one
// way a switch's reason, the declaration sentence, names it.
func (o DeclaredObject) Words() string {
	return workloadmanager.ObjectWords(o.Kind, o.Namespace, o.Name)
}

// NamedIn reports whether sentence, a switch's reason, names o: it ends with
// o's words or names them before a comma. It reads the sentence Words
// writes, so a reader finds the switch of o whatever words name it.
func (o DeclaredObject) NamedIn(sentence string) bool {
	what := " " + o.Words()
	return strings.HasSuffix(sentence, what) || strings.Contains(sentence, what+",")
}

// ParseDeclaration is the step o declares, from its annotations and whether
// the chart's object-label selector (selected) or namespace-label selector
// (namespaceSelected) matches it. The OCI switch wins over the gate, and only
// the annotation declares it. A namespace match declares the gate whatever the
// annotations say, so an editor of the object cannot remove it. A value Pacto
// does not accept is an AdoptionDeclarationInvalid refusal, and the object is
// then gated, never switched: an unreadable declaration never removes a gate.
func ParseDeclaration(o DeclaredObject, annotations map[string]string, selected, namespaceSelected bool) (AdoptionStep, DeclaredBy, *refusal.Refusal) {
	gate, hasGate := annotations[AnnotationGate]
	deliver, hasDelivery := annotations[AnnotationDelivery]
	var r *refusal.Refusal
	switch {
	case hasDelivery && deliver == DeliveryOCI:
		return AdoptionOCI, DeclaredByAnnotation, nil
	case hasDelivery:
		r = invalidDeclaration(o, AnnotationDelivery, deliver, DeliveryOCI)
	case hasGate && gate != DeclaredGateImpact:
		r = invalidDeclaration(o, AnnotationGate, gate, DeclaredGateImpact)
	}
	switch {
	case namespaceSelected:
		return AdoptionGate, DeclaredByNamespace, r
	case hasGate || r != nil:
		return AdoptionGate, DeclaredByAnnotation, r
	case selected:
		return AdoptionGate, DeclaredBySelector, nil
	}
	return AdoptionObserve, "", nil
}

// adoptionAPI is the API group and version of each kind that carries a
// declaration.
var adoptionAPI = map[string]string{
	KindApplication:   "argoproj.io/v1alpha1",
	KindKustomization: fluxKustomizeAPI,
	KindHelmRelease:   fluxHelmAPI,
}

// DeclarationPatch is the YAML merge patch a person commits next to o to
// declare step: it changes metadata.annotations only, and observe removes
// both keys. The OCI step moves ownership of the source to Pacto, so it also
// marks the object relation=adopted (block.AnnotationRelation), which the
// inventory lists it under; every other step drops the mark. It never
// carries argocd.argoproj.io/refresh: a parent Application that self-heals
// would apply it again after every refresh, a loop. The operator asks Argo
// CD for the hard refresh on the live object instead, once per gate mark
// (AnnotationGateRefreshed).
func DeclarationPatch(o DeclaredObject, step AdoptionStep) string {
	return objectYAML(o, map[string]any{"annotations": AdoptionAnnotations(step)}, nil)
}

// AdoptionAnnotations are the annotations that declare step on an object,
// as a merge patch: a nil value removes the key. Observe removes them all.
func AdoptionAnnotations(step AdoptionStep) map[string]any {
	annotations := map[string]any{AnnotationGate: nil, AnnotationDelivery: nil, block.AnnotationRelation: nil}
	switch step {
	case AdoptionGate:
		annotations[AnnotationGate] = DeclaredGateImpact
	case AdoptionOCI:
		delete(annotations, AnnotationGate)
		annotations[AnnotationDelivery] = DeliveryOCI
		annotations[block.AnnotationRelation] = string(block.RelationAdopted)
	}
	return annotations
}

// AdoptionDeclarationKind is the kind a signed adoption declaration
// carries (SettingsDeclaration.Kind), so no other document reads as one.
const AdoptionDeclarationKind = "adoption"

// AnnotationAdoptionTag names, on the live object, the tag of the adoption
// declaration the operator applied last: one of a lower sequence is never
// applied after it.
const AnnotationAdoptionTag = "pacto.trianalab.io/adoption-tag"

// AdoptionTagPrefix is the tag prefix of o's adoption declarations in
// <registry>/pacto-adoptions: <kind>.<namespace>.<name>-, the kind lower
// case, so one tag list names every adopted object.
func AdoptionTagPrefix(o DeclaredObject) string {
	return strings.ToLower(o.Kind) + "." + o.Namespace + "." + o.Name + "-"
}

// AdoptionAPIVersion is the apiVersion of an adoptable kind, "" for any
// other kind.
func AdoptionAPIVersion(kind string) string { return adoptionAPI[kind] }

// AnnotationArgoRefresh asks Argo CD to refresh an Application; "hard" also
// drops the repo-server's cached render.
const AnnotationArgoRefresh = "argocd.argoproj.io/refresh"

// AnnotationGateRefreshed is the gate mark the operator last asked Argo CD
// to hard-refresh a live Application for: the step it declares (impact or
// oci) and, after a colon, the operator's own impact read of it, such as
// impact:clear (the step alone before any read), and empty when it declares
// nothing. It is
// written only on the live object, beside the refresh, never in Git, so the
// operator asks once per mark and a parent that self-heals never asks again.
const AnnotationGateRefreshed = "pacto.trianalab.io/gate-refreshed"

// objectYAML is o as a YAML document holding its identity, meta merged into
// its metadata and spec when set.
func objectYAML(o DeclaredObject, meta, spec map[string]any) string {
	m := map[string]any{"name": o.Name, "namespace": o.Namespace}
	for k, v := range meta {
		m[k] = v
	}
	doc := map[string]any{"apiVersion": adoptionAPI[o.Kind], "kind": o.Kind, "metadata": m}
	if spec != nil {
		doc["spec"] = spec
	}
	b, _ := yaml.Marshal(doc) // plain data; marshalling cannot fail
	return string(b)
}

// parentLabels are the Flux labels naming the Kustomization or HelmRelease
// that applied an object.
var parentLabels = []string{"kustomize.toolkit.fluxcd.io/name", "kustomize.toolkit.fluxcd.io/namespace",
	"helm.toolkit.fluxcd.io/name", "helm.toolkit.fluxcd.io/namespace"}

// ParentOf is the reconciler that applies the declared object self from Git,
// when a strong signal names one other than self: an Argo CD tracking id
// naming another Application, the Flux labels naming another Kustomization
// or HelmRelease, or a controller ownerReference of kind ApplicationSet. It
// never reads managedFields or the instance label: the applier's own
// controllers write those on self, so they would name a parent nearly
// everywhere. Two signals naming different reconcilers are a parent too.
func ParentOf(o workloadmanager.Object, self DeclaredObject) (workloadmanager.Manager, bool) {
	strong := workloadmanager.Object{Group: cmp.Or(o.Group, groupOf(adoptionAPI[self.Kind])), Kind: self.Kind,
		Namespace: self.Namespace, Name: self.Name, Labels: map[string]string{}, Annotations: map[string]string{}}
	for _, k := range parentLabels {
		if v, ok := o.Labels[k]; ok {
			strong.Labels[k] = v
		}
	}
	if v, ok := o.Annotations["argocd.argoproj.io/tracking-id"]; ok {
		strong.Annotations["argocd.argoproj.io/tracking-id"] = v
	}
	if o.Controller != nil && o.Controller.Kind == "ApplicationSet" {
		strong.Controller = o.Controller
	}
	m := workloadmanager.Detect(strong)
	switch {
	case m.Name == workloadmanager.Ambiguous:
		return m, true
	case m.OwnerName == "":
		return workloadmanager.Manager{}, false
	case m.OwnerKind == self.Kind && m.OwnerName == self.Name && (m.OwnerNamespace == self.Namespace || m.Name == workloadmanager.ArgoCD && m.OwnerNamespace == ""):
		return workloadmanager.Manager{}, false
	}
	return m, true
}

// invalidDeclaration is the refusal of value at annotation key of o.
func invalidDeclaration(o DeclaredObject, key, value, want string) *refusal.Refusal {
	r := refusal.New(refusal.AdoptionDeclarationInvalid, "metadata.annotations["+key+"]",
		fmt.Sprintf("On the %s %s/%s, %q is not a value of %s; the accepted value is %q", o.Kind, o.Namespace, o.Name, value, key, want))
	r.Closest = want
	return r
}

// GateVerdict is what the impact gate of a declared object reads: clear only
// when everything Pacto checked reads clear, blocked when the gate refused,
// unverified otherwise.
type GateVerdict string

// The gate verdicts.
const (
	GateVerdictClear      GateVerdict = "clear"
	GateVerdictBlocked    GateVerdict = "blocked"
	GateVerdictUnverified GateVerdict = "unverified"
)

// Adoption is one declared object, the step it declares and, for the gate,
// its verdict as the operator read it. GateReason is a closed set, the
// verdict word alone or followed by ": " and a catalog code, never condition
// text: the statement is read by every CI and fleet reader.
type Adoption struct {
	Object       DeclaredObject   `json:"object"`
	Step         AdoptionStep     `json:"step"`
	DeclaredBy   DeclaredBy       `json:"declaredBy,omitempty"`
	Gate         GateVerdict      `json:"gate,omitempty"`
	GateReason   string           `json:"gateReason,omitempty"`
	ReconciledAt string           `json:"reconciledAt,omitempty"`
	Stage        string           `json:"stage,omitempty"`
	Operation    string           `json:"operation,omitempty"`
	Refusal      *refusal.Refusal `json:"refusal,omitempty"`
	AsOf         string           `json:"asOf"`
}

// The adoptions statement: the declared objects of one cluster, signed with
// the installation key beside the cluster's target snapshot. The snapshot body
// stays as it is, so a reader that predates adoption never fetches this one.
const (
	// TargetAdoptionsPredicate is the predicate type of a signed adoptions
	// statement.
	TargetAdoptionsPredicate = "delivery.pacto.trianalab.io/target-adoptions/v1"
	// TargetAdoptionsArtifactType is the artifact type of the manifest that
	// carries one.
	TargetAdoptionsArtifactType = "application/vnd.pacto.target-adoptions.v1+json"
	// TargetAdoptionsTagPrefix starts the tag of an adoptions statement. It
	// is not TargetSnapshotTagPrefix, so a reader listing cluster-* tags never
	// takes it for a snapshot.
	TargetAdoptionsTagPrefix = "adoptions-"
	// SourceKindKubernetesAdoptions is the one section of the statement.
	SourceKindKubernetesAdoptions = "kubernetes-adoptions"
	// MaxSnapshotAdoptions bounds the declared objects one statement lists.
	MaxSnapshotAdoptions = 500
	// LimitationAdoptionKindNotServed: the cluster serves no CRD of a kind
	// that carries a declaration, so none of that kind declares a step. The
	// section stays complete.
	LimitationAdoptionKindNotServed = "ADOPTION_KIND_NOT_SERVED"
)

// TargetAdoptions is delivery.pacto.trianalab.io/target-adoptions/v1.
type TargetAdoptions struct {
	// Cluster is the cluster UID, as in the target snapshot.
	Cluster string `json:"cluster"`
	// AsOf is when the declarations were read (RFC 3339).
	AsOf string `json:"asOf"`
	// Adoptions are the objects that declare a step, at most
	// MaxSnapshotAdoptions.
	Adoptions []Adoption `json:"adoptions"`
	// Sources holds the one kubernetes-adoptions section: when it was read,
	// how completely and what could not be read.
	Sources []SnapshotSource `json:"sources"`
}

// TargetAdoptionsTag is the tag of cluster's adoptions statement,
// adoptions-<uid>.
func TargetAdoptionsTag(cluster string) (string, error) {
	if _, err := TargetSnapshotTag(cluster); err != nil {
		return "", err
	}
	return TargetAdoptionsTagPrefix + cluster, nil
}

// Bound cuts the adoptions to MaxSnapshotAdoptions and marks the section
// partial with a limitation when it cut any.
func (a *TargetAdoptions) Bound() {
	if len(a.Adoptions) <= MaxSnapshotAdoptions {
		return
	}
	n := len(a.Adoptions)
	a.Adoptions = a.Adoptions[:MaxSnapshotAdoptions]
	for i := range a.Sources {
		a.Sources[i].Completeness = fleet.CompletenessPartial
		a.Sources[i].Limitations = append(a.Sources[i].Limitations, fleet.Limitation{Code: fleet.LimitationTargetSnapshotBound,
			Source: SourceKindKubernetesAdoptions, Message: fmt.Sprintf("%s a step; the statement lists the first %d", words.Count(n, "object", "objects", "declares", "declare"), MaxSnapshotAdoptions)})
	}
}

// GateReasonCodes are the catalog codes each verdict's reason may name, the
// one list the operator writes reasons from (GateReasonOf) and Check accepts.
var GateReasonCodes = map[GateVerdict][]refusal.Code{
	GateVerdictClear:      nil,
	GateVerdictBlocked:    {refusal.GateFailed},
	GateVerdictUnverified: {refusal.GateNotReachable, refusal.GateRemoved},
}

// GateReasonOf is the reason of verdict v naming code c: the verdict word
// alone when c is "", else followed by ": " and c. Check accepts it only
// when GateReasonCodes lists c for v.
func GateReasonOf(v GateVerdict, c refusal.Code) string {
	if c == "" {
		return string(v)
	}
	return string(v) + ": " + string(c)
}

// Check refuses a statement a reader could not place: a cluster that cannot
// sit in a tag, an asOf that is not RFC 3339, anything but one
// kubernetes-adoptions section, more than MaxSnapshotAdoptions entries, or an
// entry of another kind, step or verdict, or whose reason is not the verdict
// word and a code GateReasonCodes lists for it.
func (a TargetAdoptions) Check() error {
	if _, err := TargetSnapshotTag(a.Cluster); err != nil {
		return err
	}
	if checkRead(a.AsOf, fleet.CompletenessComplete) != nil {
		return fmt.Errorf("asOf %q: want RFC 3339", a.AsOf)
	}
	if len(a.Sources) != 1 || a.Sources[0].Kind != SourceKindKubernetesAdoptions {
		return errors.New("sources: want one " + SourceKindKubernetesAdoptions + " section")
	}
	if err := checkRead(a.Sources[0].AsOf, a.Sources[0].Completeness); err != nil {
		return fmt.Errorf("source %s: %w", SourceKindKubernetesAdoptions, err)
	}
	if len(a.Adoptions) > MaxSnapshotAdoptions {
		return fmt.Errorf("%s, over the %d bound", words.Count(len(a.Adoptions), "adoption", "adoptions"), MaxSnapshotAdoptions)
	}
	for i, ad := range a.Adoptions {
		if err := ad.check(); err != nil {
			return fmt.Errorf("adoptions[%d]: %w", i, err)
		}
	}
	return nil
}

// check refuses an entry of another kind, step or verdict, and a reason
// outside the closed set.
func (ad Adoption) check() error {
	switch {
	case !slices.Contains([]string{KindApplication, KindKustomization, KindHelmRelease}, ad.Object.Kind):
		return fmt.Errorf("kind %q", ad.Object.Kind)
	case !slices.Contains([]AdoptionStep{AdoptionObserve, AdoptionGate, AdoptionOCI}, ad.Step):
		return fmt.Errorf("step %q", ad.Step)
	case ad.Gate == "" && ad.GateReason == "":
		return nil
	}
	codes, ok := GateReasonCodes[ad.Gate]
	if ok && slices.ContainsFunc(append([]refusal.Code{""}, codes...), func(c refusal.Code) bool { return GateReasonOf(ad.Gate, c) == ad.GateReason }) {
		return nil
	}
	return fmt.Errorf("gate %q with reason %q: want the verdict word, then a code GateReasonCodes lists for it", ad.Gate, ad.GateReason)
}

// TargetAdoptionsStatement is an in-toto Statement v1 carrying an adoptions
// statement.
type TargetAdoptionsStatement = PredicateStatement[TargetAdoptions]

// NewTargetAdoptionsStatement builds the statement of a: its subject is the
// cluster's adoptions tag, by the sha256 of the adoptions JSON.
func NewTargetAdoptionsStatement(a TargetAdoptions) TargetAdoptionsStatement {
	body, _ := json.Marshal(a) // plain data; marshalling cannot fail
	return TargetAdoptionsStatement{Type: StatementType,
		Subject:       []Subject{{Name: TargetSnapshotRepository + ":" + TargetAdoptionsTagPrefix + a.Cluster, Digest: map[string]string{"sha256": sha256Hex(body)}}},
		PredicateType: TargetAdoptionsPredicate, Predicate: a}
}

// SignTargetAdoptions signs st and returns the bundle.
func SignTargetAdoptions(ctx context.Context, s Signer, st TargetAdoptionsStatement) ([]byte, error) {
	bundle, _, err := signStatement(ctx, s, st)
	return bundle, err
}

// OpenTargetAdoptions decodes an adoptions statement bundle tolerantly, checks
// it and verifies it as OpenTargetSnapshot does a snapshot: with the record
// keys of trust that cover its cluster's snapshot stream, scoped keys first.
// A nil trust verifies nothing and is no error.
func OpenTargetAdoptions(bundle []byte, trust *TrustConfig, open func(TrustedKey) (func([]byte) error, error)) (TargetAdoptionsStatement, TargetSnapshotVerdict, error) {
	var st TargetAdoptionsStatement
	if _, err := openTolerantStatement(bundle, TargetAdoptionsPredicate, &st); err != nil {
		return TargetAdoptionsStatement{}, TargetSnapshotVerdict{}, err
	}
	if err := st.Predicate.Check(); err != nil {
		return TargetAdoptionsStatement{}, TargetSnapshotVerdict{}, err
	}
	v, err := verifyClusterStatement(bundle, "the adoptions statement", st.Predicate.Cluster, trust, open)
	return st, v, err
}

// verifyClusterStatement verifies bundle (what, a statement of cluster) with the
// record keys of trust that cover the cluster's snapshot stream: the keys
// scoped to the cluster first, then the others. A nil trust verifies nothing
// and is no error.
func verifyClusterStatement(bundle []byte, what, cluster string, trust *TrustConfig, open func(TrustedKey) (func([]byte) error, error)) (TargetSnapshotVerdict, error) {
	if trust == nil {
		return TargetSnapshotVerdict{}, nil
	}
	stream := TargetSnapshotStream(cluster)
	var scoped, unscoped []TrustedKey
	for _, k := range trust.Keys {
		switch {
		case k.Role != "" || !covers(k.Streams, stream):
		case scopedTo(k.Streams, cluster, stream):
			scoped = append(scoped, k)
		default:
			unscoped = append(unscoped, k)
		}
	}
	err := fmt.Errorf("no trusted key may sign %s of cluster %q", what, cluster)
	for i, keys := range [][]TrustedKey{scoped, unscoped} {
		for _, k := range keys {
			verify, verr := TrustConfig{Keys: []TrustedKey{k}, RequirePostQuantum: trust.RequirePostQuantum}.Verifier(open)
			if verr == nil {
				verr = verify(stream, 0, bundle)
			}
			if verr == nil {
				return TargetSnapshotVerdict{Verified: true, Scoped: i == 0, Key: k}, nil
			}
			err = verr
		}
	}
	return TargetSnapshotVerdict{}, fmt.Errorf("signature: %w", err)
}

// AdoptionRow is one declared object as the adoption list answers it: the
// declaration and what the operator placed beside it (Stage, open
// Operation), the service its Stage delivers, the approval the open switch
// waits for and how to revert.
type AdoptionRow struct {
	Adoption
	Service  string `json:"service,omitempty" doc:"The service the Stage beside the object delivers; empty before the operator placed one"`
	Approval string `json:"approval,omitempty" doc:"The approval the open source switch waits for; empty with none open"`
	Revert   string `json:"revert" doc:"How to revert the declared step"`
}

// AdoptionList is the declared objects a reader may list, when they were
// read, how completely, and what was left out: Unlisted names each kind or
// namespace the reader may not list, whose objects are absent, never
// counted. Reason says why the list is empty or unknown (no Argo CD or Flux
// kind served, no cluster read).
type AdoptionList struct {
	Adoptions    []AdoptionRow `json:"adoptions"`
	AsOf         string        `json:"asOf"`
	Completeness string        `json:"completeness" enum:"complete,partial,unknown"`
	Unlisted     []string      `json:"unlisted,omitempty" doc:"The kinds and namespaces you may not list; their objects are left out"`
	Reason       string        `json:"reason,omitempty" doc:"Why the list is empty or unknown"`
}

// GateRemoved is the record of o, whose gate annotation was removed while
// Pacto gated it: the removal is a finding, never a pass, read unverified
// with the GateRemoved code. Its refusal attributes it to who, the manager
// that last wrote the object's annotations (SEC-C-019), so the reason stays
// in the closed set.
func GateRemoved(o DeclaredObject, who, asOf string) Adoption {
	return Adoption{Object: o, Step: AdoptionObserve, AsOf: asOf, Gate: GateVerdictUnverified,
		GateReason: GateReasonOf(GateVerdictUnverified, refusal.GateRemoved),
		Refusal: refusal.New(refusal.GateRemoved, "metadata.annotations["+AnnotationGate+"]",
			"the "+AnnotationGate+" annotation was removed, last written by "+cmp.Or(who, "an unknown manager")+
				"; the object no longer waits on the impact gate")}
}
