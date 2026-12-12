/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package crossplaneadapter holds the Crossplane rules of the provider
// adapter: from one change of a signed provision intent and the cluster's
// XRDs, the object to apply (Render), whether Pacto may write it (Writable),
// how to delete it (DeleteOptions) and what differs once it is applied
// (Mismatches, Phase). It is pure: unstructured objects in and out, no
// client.
package crossplaneadapter

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/xrdoffering"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// FieldManager is the server-side apply field manager of every write.
const FieldManager = "pacto-crossplane-adapter"

// The labels that tie an object to the one use of an offering it serves.
const (
	LabelDomain        = "pacto.trianalab.io/domain"
	LabelService       = "pacto.trianalab.io/service"
	LabelConfiguration = "pacto.trianalab.io/configuration"
	LabelEnvironment   = "pacto.trianalab.io/environment"
	LabelOffering      = "pacto.trianalab.io/offering"
	// LabelExpires marks the object of a sandbox instance with when the
	// adapter deletes it, in UTC as expiresLayout: a label value holds no
	// colon, so RFC 3339 does not fit.
	LabelExpires = adapterkit.LabelExpires
)

// expiresLayout is the basic ISO 8601 form of LabelExpires.
const expiresLayout = adapterkit.ExpiresLayout

// The annotations of every object the adapter writes.
const (
	AnnotationDeletionPolicy = "pacto.trianalab.io/deletion-policy"
	AnnotationIntentSeq      = "pacto.trianalab.io/intent-seq"
	// AnnotationIntentStream is the intent stream whose intent wrote the
	// object: only that stream updates or deletes it, and its intent-seq
	// orders that stream's intents alone.
	AnnotationIntentStream = "pacto.trianalab.io/intent-stream"
	AnnotationIntentRecord = "pacto.trianalab.io/intent-record"
)

// ponytail: the Crossplane field paths are constants; P12 Step 0 checks them
// against the CRD Crossplane generates from the kind fixture XRD (the
// vendored crossplane.yaml holds no CRD). Change them there if they moved.
var (
	// A Claim of a legacy (v1) XRD that names claimNames.
	claimCompositionRef = []string{"spec", "compositionRef", "name"}
	claimSecretRef      = []string{"spec", "writeConnectionSecretToRef", "name"}
	// A namespaced XR of a v2 XRD. Crossplane v2 dropped XR connection
	// Secrets (its Composition composes one) and its CRD prunes
	// spec.crossplane.writeConnectionSecretToRef, so the XR names none.
	xrCompositionRef = []string{"spec", "crossplane", "compositionRef", "name"}
)

// classKey is the configuration value that selects the Composition.
const classKey = "class"

// restoreKey is where a restore change renders onto the claim: spec.restore
// {snapshot | pointInTime, targetNamespace, record}. The offering's
// Composition composes the restore from it (a Velero Restore, a
// CloudNativePG recovery or an RDS restore, each into a new resource).
const restoreKey = "restore"

// restoreSpec is spec.restore for r.
func restoreSpec(r delivery.RestoreParams) map[string]any {
	m := map[string]any{"targetNamespace": r.TargetNamespace}
	if r.Snapshot != "" {
		m["snapshot"] = r.Snapshot
	}
	if r.PointInTime != "" {
		m["pointInTime"] = r.PointInTime
	}
	return m
}

// Errors of Render.
var (
	ErrNoXRD           = errors.New("no XRD maps to the offering or defines the adapter's target")
	ErrAmbiguousSlug   = errors.New("two XRDs map to the offering")
	ErrClassNotOffered = errors.New("the class is not in the offering's class enum")
	ErrNotNamespaced   = errors.New("the XRD serves no namespaced kind")
	ErrNoVersion       = errors.New("the XRD serves no referenceable version")
)

// Render is the object one intent change asks for: a Claim when the XRD that
// maps to change.Offering names claimNames (legacy v1), else a namespaced XR
// of a v2 XRD. classes is the class enum of the offering the intent pins: the
// class selects the Composition only when it is listed there. ad is the
// producers file of the adapter the change renders through, nil for a
// standalone offering: the XRD is then the one of its target kind, the
// Composition its classes entry (an absent class reads as default) and
// every value lands where its fields map says (Spec). values is the
// rendered request; every value but the class goes under spec. The object
// carries the labels of this use, its deletion policy and the intent seq and
// record that wrote it, and, for a Claim, names its connection Secret like the resource.
func Render(change delivery.ProvisionChange, values map[string]any, classes []string, ad *producer.Binding, svc delivery.ServiceRef,
	env string, seq int64, record string, xrds []unstructured.Unstructured) (*unstructured.Unstructured, error) {
	f, err := formOf(change.Offering, target(ad), xrds)
	if err != nil {
		return nil, err
	}
	composition, err := compositionOf(change.Class, classes, ad)
	if err != nil {
		return nil, err
	}
	spec, err := specOf(values, ad)
	if err != nil {
		return nil, err
	}
	if r := change.Restore; r != nil {
		spec[restoreKey] = restoreSpec(*r)
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	obj.SetAPIVersion(f.gvr.GroupVersion().String())
	obj.SetKind(f.kind)
	obj.SetNamespace(change.Namespace)
	obj.SetName(change.Name)
	obj.SetLabels(Labels(change, svc, env))
	obj.SetAnnotations(map[string]string{AnnotationDeletionPolicy: change.DeletionPolicy,
		AnnotationIntentSeq: strconv.FormatInt(seq, 10), AnnotationIntentRecord: record})
	// The paths are fixed and spec is a map, so setting a string never fails.
	_ = unstructured.SetNestedField(obj.Object, composition, f.compositionRef...)
	if f.secretRef != nil {
		_ = unstructured.SetNestedField(obj.Object, connectionSecret(change, svc, env), f.secretRef...)
	}
	return obj, nil
}

// compositionOf is the Composition class picks: for an adapter ad, class
// itself when it already names one of ad's Compositions (the plan resolves
// it), else ad's classes entry for it (an absent class reads as default);
// for a standalone offering, class when classes lists it.
func compositionOf(class string, classes []string, ad *producer.Binding) (string, error) {
	switch {
	case ad == nil && slices.Contains(classes, class):
		return class, nil
	case ad == nil:
	case slices.Contains(slices.Collect(maps.Values(ad.Classes)), class):
		return class, nil
	case ad.Composition(class) != "":
		return ad.Composition(class), nil
	}
	return "", fmt.Errorf("%w: %q", ErrClassNotOffered, class)
}

// specOf is the spec content values render as for the adapter ad (nil for
// a standalone offering: every value but the class at its own key),
// through adapterkit.Spec, the mapping the conformance kit proves.
func specOf(values map[string]any, ad *producer.Binding) (map[string]any, error) {
	if ad == nil {
		return adapterkit.Spec(values, producer.Binding{})
	}
	return adapterkit.Spec(values, *ad)
}

// landing is where, relative to spec, the source path src lands for the
// adapter ad: the target of its longest fields entry that is src or holds
// it, else src itself.
func landing(src string, ad *producer.Binding) string {
	for p := src; ad != nil; {
		if f, ok := ad.Fields[p]; ok {
			return strings.TrimPrefix(f.To, "spec.") + strings.TrimPrefix(src, p)
		}
		i := strings.LastIndex(p, ".")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return src
}

// target is the composite kind the adapter ad writes, nil for none.
func target(ad *producer.Binding) *producer.AdapterTarget {
	if ad == nil {
		return nil
	}
	return ad.Target
}

// BindIdentity is values with the claim field at the dot path field set to
// serviceAccount, the consuming workload's ServiceAccount, for an offering
// whose producers file gives an identity output; values as they are when
// field is empty. Nothing is injected into the workload. It answers why
// when the intent names no ServiceAccount to bind.
func BindIdentity(values map[string]any, field, serviceAccount string) (map[string]any, string) {
	if field == "" {
		return values, ""
	}
	if serviceAccount == "" {
		return nil, "the offering binds the workload's ServiceAccount at " + field + ", and the intent names none"
	}
	out := runtime.DeepCopyJSON(values)
	if err := unstructured.SetNestedField(out, serviceAccount, strings.Split(field, ".")...); err != nil {
		return nil, "the offering binds the workload's ServiceAccount at " + field + ", where a value that is no object is set: " + err.Error()
	}
	return out, ""
}

// ComposedOutsideAllowlist is the kinds the composed resources of obj, a
// Ready XR, hold that creates, the offering's allowlist as group/kind,
// does not list, or that grant access or are a Secret whatever it lists,
// each as the mismatch path resources.<group>.<kind> (resources.<kind> for
// the core group), sorted. The one Secret allowed is connection, the
// connection Secret the offering's outputs declare (none when ""), the
// rule of producer.ComposedSecretAllowed that producer.Allowed and the
// conformance kit apply too. With no allowlist nothing is compared. known is false
// when obj carries no composed resource refs Pacto reads: a Claim, whose
// refs sit on its composite (ClaimComposite names it, and the caller passes
// that composite as obj), or an XR that names none.
func ComposedOutsideAllowlist(obj *unstructured.Unstructured, creates []string, connection string) (extra []string, known bool) {
	if len(creates) == 0 {
		return nil, true
	}
	refs, found, _ := unstructured.NestedSlice(obj.Object, "spec", "crossplane", "resourceRefs")
	if !found {
		refs, found, _ = unstructured.NestedSlice(obj.Object, "spec", "resourceRefs")
	}
	if !found {
		return nil, false
	}
	for _, r := range refs {
		m, _ := r.(map[string]any)
		apiVersion, _ := m["apiVersion"].(string)
		kind, _ := m["kind"].(string)
		gv, _ := schema.ParseGroupVersion(apiVersion)
		g := producer.GVK{Group: gv.Group, Version: gv.Version, Kind: kind}
		name, _ := m["name"].(string)
		if g.Group == "" && kind == "Secret" && producer.ComposedSecretAllowed(name, connection) {
			continue
		}
		if name := producer.KindName(g); !slices.Contains(creates, name) || producer.Denied(g) != "" {
			extra = append(extra, cleanPath("resources."+strings.ReplaceAll(name, "/", ".")))
		}
	}
	slices.Sort(extra)
	return slices.Compact(extra), true
}

// ClaimComposite is the resource and name of the composite the Claim obj is
// bound to (its spec.resourceRef), the resource read from the XRD of xrds
// that defines the composite's kind; ok is false when obj is bound to none
// (a v2 XR, or a Claim Crossplane has not bound yet) or no XRD defines it.
// The composite is cluster-scoped, and its spec.resourceRefs name what it
// composed.
func ClaimComposite(obj *unstructured.Unstructured, xrds []unstructured.Unstructured) (gvr schema.GroupVersionResource, name string, ok bool) {
	apiVersion, _, _ := unstructured.NestedString(obj.Object, "spec", "resourceRef", "apiVersion")
	kind, _, _ := unstructured.NestedString(obj.Object, "spec", "resourceRef", "kind")
	name, _, _ = unstructured.NestedString(obj.Object, "spec", "resourceRef", "name")
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil || kind == "" || name == "" {
		return schema.GroupVersionResource{}, "", false
	}
	for i := range xrds {
		group, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "group")
		k, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "names", "kind")
		plural, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "names", "plural")
		if group == gv.Group && k == kind && plural != "" {
			return gv.WithResource(plural), name, true
		}
	}
	return schema.GroupVersionResource{}, "", false
}

// Resource is the API resource and kind of the object Render writes for
// offering, or for the adapter target t when the change renders through
// one: the one its update and delete read.
func Resource(offering string, t *producer.AdapterTarget, xrds []unstructured.Unstructured) (schema.GroupVersionResource, string, error) {
	f, err := formOf(offering, t, xrds)
	return f.gvr, f.kind, err
}

// form is what the XRD of an offering makes Render write: the resource and
// kind, and the Composition and connection Secret path (a Claim only).
type form struct {
	gvr                       schema.GroupVersionResource
	kind                      string
	compositionRef, secretRef []string
}

// formOf is the form of the one XRD that maps to offering, or of the one
// that defines the adapter target t, at t's version: the slug names the XRD
// of a standalone offering only.
func formOf(offering string, t *producer.AdapterTarget, xrds []unstructured.Unstructured) (form, error) {
	if t != nil {
		return formOfTarget(*t, xrds)
	}
	xrd, err := xrdFor(offering, xrds)
	if err != nil {
		return form{}, err
	}
	return formOfXRD(xrd)
}

// formOfTarget is the form of the XRD whose group and kind (composite or
// claim) t names, written at t's version.
func formOfTarget(t producer.AdapterTarget, xrds []unstructured.Unstructured) (form, error) {
	gv, err := schema.ParseGroupVersion(t.APIVersion)
	if err != nil {
		return form{}, fmt.Errorf("%w: the adapter target %s: %w", ErrNoXRD, t.APIVersion, err)
	}
	for i := range xrds {
		group, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "group")
		kind, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "names", "kind")
		claim, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "claimNames", "kind")
		if group != gv.Group || (kind != t.Kind && claim != t.Kind) {
			continue
		}
		f, err := shape(&xrds[i])
		if err != nil {
			return form{}, err
		}
		f.gvr.Group, f.gvr.Version = gv.Group, gv.Version
		return f, nil
	}
	return form{}, fmt.Errorf("%w %s %s", ErrNoXRD, t.APIVersion, t.Kind)
}

// formOfXRD is the form xrd makes Render write.
func formOfXRD(xrd *unstructured.Unstructured) (form, error) {
	f, err := shape(xrd)
	if err != nil {
		return form{}, err
	}
	version := referenceableVersion(xrd)
	if version == "" {
		return form{}, fmt.Errorf("%w: %s", ErrNoVersion, xrd.GetName())
	}
	f.gvr.Group, _, _ = unstructured.NestedString(xrd.Object, "spec", "group")
	f.gvr.Version = version
	return f, nil
}

// xrdFor is the one XRD whose slug is offering.
func xrdFor(offering string, xrds []unstructured.Unstructured) (*unstructured.Unstructured, error) {
	var found []*unstructured.Unstructured
	for i := range xrds {
		if xrdoffering.Slug(&xrds[i]) == offering {
			found = append(found, &xrds[i])
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("%w %q", ErrNoXRD, offering)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("%w %q", ErrAmbiguousSlug, offering)
}

// shape is the kind and resource to render for xrd and its Composition and
// connection Secret paths; the caller fills the group and version.
func shape(xrd *unstructured.Unstructured) (form, error) {
	if claim, _, _ := unstructured.NestedString(xrd.Object, "spec", "claimNames", "kind"); claim != "" {
		plural, _, _ := unstructured.NestedString(xrd.Object, "spec", "claimNames", "plural")
		return form{gvr: schema.GroupVersionResource{Resource: plural}, kind: claim,
			compositionRef: claimCompositionRef, secretRef: claimSecretRef}, nil
	}
	scope, _, _ := unstructured.NestedString(xrd.Object, "spec", "scope")
	if xrd.GetAPIVersion() != "apiextensions.crossplane.io/v2" || (scope != "" && scope != "Namespaced") {
		return form{}, fmt.Errorf("%w: %s", ErrNotNamespaced, xrd.GetName())
	}
	kind, _, _ := unstructured.NestedString(xrd.Object, "spec", "names", "kind")
	plural, _, _ := unstructured.NestedString(xrd.Object, "spec", "names", "plural")
	return form{gvr: schema.GroupVersionResource{Resource: plural}, kind: kind,
		compositionRef: xrCompositionRef}, nil
}

// referenceableVersion is the name of the XRD version that is served and
// referenceable, the one its kind is written at.
func referenceableVersion(xrd *unstructured.Unstructured) string {
	versions, _, _ := unstructured.NestedSlice(xrd.Object, "spec", "versions")
	for _, v := range versions {
		m, _ := v.(map[string]any)
		served, _, _ := unstructured.NestedBool(m, "served")
		ref, _, _ := unstructured.NestedBool(m, "referenceable")
		if served && ref {
			name, _, _ := unstructured.NestedString(m, "name")
			return name
		}
	}
	return ""
}

// Labels are the labels of the object serving one use: the consumer's
// domain, service, configuration and environment and the offering.
func Labels(change delivery.ProvisionChange, svc delivery.ServiceRef, env string) map[string]string {
	return map[string]string{
		LabelDomain:        labelValue(svc.Domain),
		LabelService:       labelValue(svc.Name),
		LabelConfiguration: labelValue(change.Configuration),
		LabelEnvironment:   labelValue(env),
		LabelOffering:      labelValue(change.Offering),
	}
}

// labelBlock adds the kernel's labelling contract to obj, the object written
// for the offering change pins at version, serving svc in env: the
// managed-by, block, block-version, service and environment labels and the
// source annotation. It answers why obj could not be labelled whole (a
// version the offering does not declare), "" when it was.
func labelBlock(obj *unstructured.Unstructured, change delivery.ProvisionChange, svc delivery.ServiceRef, env, version string) string {
	b := block.Block{Ref: block.Ref{Repo: change.OfferingRepository, Digest: change.OfferingDigest}, Name: change.Offering, Version: version}
	want := block.Labels(b, svc.Name, env)
	for k, v := range want {
		want[k] = labelValue(v)
	}
	labels, ann := obj.GetLabels(), obj.GetAnnotations()
	maps.Copy(labels, want)
	maps.Copy(ann, block.Annotations(b))
	obj.SetLabels(labels)
	obj.SetAnnotations(ann)
	if svc.Name == "" {
		// A Stage-less environment intent names no service: the environment
		// is its subject (delivery.EnvironmentIntentOf), so no service label
		// is owed.
		delete(want, block.LabelService)
	}
	if refused := block.CheckLabels([]block.Object{obj.Object}, want); len(refused) > 0 {
		return refused[0].Error()
	}
	return ""
}

// labelExpires adds LabelExpires to obj when change is a sandbox instance's,
// and answers why it could not (an expires that is no RFC 3339 time).
func labelExpires(obj *unstructured.Unstructured, change delivery.ProvisionChange) string {
	if change.Expires == "" {
		return ""
	}
	at, err := time.Parse(time.RFC3339, change.Expires)
	if err != nil {
		return "the change's expires is no RFC 3339 time: " + change.Expires
	}
	labels := obj.GetLabels()
	labels[LabelExpires] = at.UTC().Format(expiresLayout)
	obj.SetLabels(labels)
	return ""
}

// labelValue is v when it is a label value, else a 16-hex hash of it (a
// domain such as ghcr.io/acme is no label value).
func labelValue(v string) string {
	if len(k8svalidation.IsValidLabelValue(v)) == 0 {
		return v
	}
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:8])
}
