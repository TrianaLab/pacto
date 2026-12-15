/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package delivery runs the Pacto delivery promoter: the operation reconciler
// that carries one Operation from admission to conclusion, and the stage
// reconciler that raises automatic promotes and witnesses edits it did not
// make. Every decision comes from the pure core in pkg/delivery; this package
// only reads the cluster and the registry and writes status.
//
// It is NOT part of the observing operator. It is built into the separate
// pacto-delivery image and installed by the operator chart's opt-in delivery
// section with its own ServiceAccount, so the operator keeps its promise of
// never changing what runs. For the same reason it carries no kubebuilder RBAC
// markers: they would be merged into the operator's generated role. Its RBAC
// lives in the chart's templates/delivery.
package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/discovery"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ucond"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// Flux and Pacto kinds the promoter reads through unstructured objects, so the
// image carries no Flux or operator API dependency it does not need.
var (
	gvkOCIRepository = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"}
	gvkKustomization = schema.GroupVersionKind{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "KustomizationList"}
	gvkPactoList     = schema.GroupVersionKind{Group: "pacto.trianalab.io", Version: "v1", Kind: "PactoList"}
	gvkApplication   = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Application"}
)

// Cluster is the promoter's read and write access to everything that is not a
// delivery object.
type Cluster struct {
	// Client writes, and reads live: the promoter's manager client reads
	// unstructured objects from the apiserver, never from a cache.
	Client client.Client
	// Cache reads the OCIRepositories and Kustomizations the stage reconciler
	// watches (and the Applications, when it watches them), for every read no
	// pointer decision rests on. Nil reads them through Client.
	Cache client.Reader
	// CacheApplications says Cache holds the Argo CD Applications too.
	CacheApplications bool
	// NoFlux says Stages apply through no Flux OCIRepository or
	// Kustomization: the promoter neither watches nor reads them. It is
	// inverted so the zero value keeps Flux.
	NoFlux bool
	// FluxHelm says the promoter watches Flux HelmReleases, so Cache holds
	// them too.
	FluxHelm bool
	// Managers detects who manages a Stage's workloads, with the workload
	// manager fingerprints the installation configured (--fingerprints). The
	// zero value knows only the built-in ones.
	Managers workloadmanager.Detector
	// Registry returns a read-only registry client that reaches insecureHosts
	// over plain HTTP.
	Registry func(insecureHosts ...string) delivery.Registry
	// Upstream reads what a Stage in another cluster verified from its signed
	// records (deliveryrecord.Upstream with the promoter's upstream trust
	// config), refusing a stream that no longer holds seen and skipping the
	// stand-ins in acked (status.upstreamAcknowledged). Nil when the
	// promoter trusts no upstream key: such a Stage is not Ready and offers
	// nothing.
	Upstream func(ctx context.Context, r delivery.RemoteStage, seen delivery.RecordMark, acked []string) (*delivery.StageStatus, string)
	// PeerStages reads the Stages of a service in an environment that
	// other member clusters record, for pacto.waves (PeerStages); nil reads
	// none.
	PeerStages func(ctx context.Context, svc delivery.ServiceRef, env string) ([]delivery.StageObject, error)
	// Members reads what a promote in an environment projects onto beyond
	// this cluster's own Pactos: the clusters that joined it (PeerMembers).
	// Nil reads none.
	Members func(ctx context.Context, environment string, known map[string]bool) delivery.Members
	// Infra tells which kinds the manifest inspector reads as infrastructure
	// Crossplane manages (kubecluster.Infra over cached API discovery). Nil
	// tells them by group only.
	Infra delivery.InfraFunc
	// PromoterCRDs are the promoter fingerprints that name a CRD
	// (workloadmanager.Fingerprints.Split): while the cluster serves one,
	// Pacto only gates (GateOnly).
	PromoterCRDs []workloadmanager.Fingerprint
	// Discovery tells which APIs the cluster serves. Nil tells none: every
	// promoter CRD reads unknown and no applier kind reads served.
	Discovery *Discovery
	// Linked is the operator's detection ConfigMap, whose linked.json key
	// holds the workloads its linker evaluated with no Pacto. The
	// pacto.contract and pacto.runtime gates read the ones linked by image
	// digest beside the Pactos. Empty reads none.
	Linked types.NamespacedName
	// Offerings checks the signatures of the offerings a provision plan
	// names under the installation's publisher rules. Nil checks none, so
	// every offering's acceptance is unknown and a person decides.
	Offerings func(ctx context.Context, refs []string) []delivery.OfferingRevision
	// AdapterProofs reads the conformance proofs of the adapters a
	// provision binds under the installation's trust. Nil reads none, so
	// every adapter's conformance is unknown and a person decides.
	AdapterProofs func(ctx context.Context, refs []string) []delivery.AdapterProofs
	// Interfaces resolves the configurations a provision reads that
	// reference a canonical interface; nil reads no platform map, so each
	// of them is unknown and the provision asks a person.
	Interfaces func(ctx context.Context) delivery.InterfaceReader
	// Vulnerabilities reads the evidence attached to the images of a
	// promote's incoming revision into stage under the installation's
	// publisher rules and the pins of the Stage's service, and the
	// exceptions on its bundle. Nil reads none, so a Stage's
	// pacto.vulnerabilities gate is Unknown and a person decides.
	Vulnerabilities func(ctx context.Context, stage delivery.StageObject, to delivery.Revision) (vuln.Evidence, []vuln.Exception)
	// Budgets reads error budgets from the SLO sources and mira providers
	// of delivery.gates.providers. Nil reads none, so every budget is
	// unknown and pacto.errorbudget holds for a person.
	Budgets *delivery.Budgets
	// Provisioned reads the provisioning reports the providers' adapters
	// sent, and why they are read in part. Nil reads none: with no report
	// source pacto.impact cannot tell who else uses a resource.
	Provisioned func(ctx context.Context) ([]fleet.RawProvisioning, string)
	// AdapterSilence is how long a provisioning adapter may go without any
	// report before its reports read Unknown; zero keeps
	// fleet.DefaultAdapterSilence.
	AdapterSilence time.Duration
	// Place is where this cluster's Stages render: its uid, the hub's (its
	// own on a hub) and the producers each cluster reports installed. Nil
	// tells none, so every producer check reads Unknown.
	Place func(ctx context.Context) delivery.RenderPlace
	// Allowed are the installation's allowed domains, issuers and identity
	// providers (--allowed-*) a provision's values are judged against; nil
	// when none was configured, so every field closed against a list is
	// unchecked and a person decides.
	Allowed *validation.AllowedLists
}

// GateOnlyUnknown is the product GateOnly names when discovery could not
// tell whether a promoter CRD is served.
const GateOnlyUnknown = "unknown"

// GateOnly names the products whose promoter CRD (<plural>.<group>) the
// cluster serves. While it names any, another tool owns promotion: Pacto
// creates no Stage, namespace or applier and writes no pointer; it plans
// and gates only. It is [GateOnlyUnknown] when discovery could not tell for
// one of them, because failing to see a promoter never licenses a write,
// and nil only when every check succeeded and none matched.
func (c Cluster) GateOnly() []string {
	var owners []string
	for _, f := range c.PromoterCRDs {
		plural, group, _ := strings.Cut(f.CRD, ".")
		served, known := c.Discovery.Serves(group, func(_ string, r metav1.APIResource) bool { return r.Name == plural })
		switch {
		case !known:
			return []string{GateOnlyUnknown}
		case served && !slices.Contains(owners, f.Product):
			owners = append(owners, f.Product)
		}
	}
	return owners
}

// gateOnlyWhy is the sentence a Stage of a gate-only installation shows.
func gateOnlyWhy(owners []string) string {
	if slices.Equal(owners, []string{GateOnlyUnknown}) {
		return "Pacto could not check whether another tool owns promotion: it gates and writes no pointer until it can"
	}
	return "promotion owned by " + strings.Join(owners, ", ") + ": Pacto gates and writes no pointer"
}

// unserved says why Pacto creates none of objs: the first kind the cluster
// does not serve, or cannot tell it serves. A default never selects an
// applier the cluster did not advertise.
func (c Cluster) unserved(objs []map[string]any) string {
	for _, o := range objs {
		gv, _ := schema.ParseGroupVersion(o["apiVersion"].(string))
		kind := o["kind"].(string)
		served, known := c.Discovery.Serves(gv.Group, func(v string, r metav1.APIResource) bool { return v == gv.Version && r.Kind == kind })
		switch {
		case !known:
			return "Pacto could not tell whether the cluster serves " + kind + " (" + gv.String() + "), so it creates no applier"
		case !served:
			return "the cluster does not serve " + kind + " (" + gv.String() + "): " + delivery.NoApplierMessage
		}
	}
	return ""
}

// Discovery tells which APIs the cluster serves from Client, a discovery
// client. A cached one is invalidated on a miss at most every Refresh, so
// an API installed after the promoter started is seen within Refresh.
// ponytail: one refresh window for the process; a miss re-lists the
// cluster's APIs at most every Refresh, whatever asked.
type Discovery struct {
	Client  discovery.DiscoveryInterface
	Refresh time.Duration
	Now     func() time.Time

	mu        sync.Mutex
	refreshed time.Time
}

// Serves reports whether the cluster serves a resource of group that match
// picks by its version and itself, and whether it could tell: a group one of whose versions failed to
// list, or a discovery that failed, is unknown. A nil d tells nothing.
func (d *Discovery) Serves(group string, match func(version string, r metav1.APIResource) bool) (served, known bool) {
	if d == nil {
		return false, false
	}
	served, known = servesFrom(d.Client, group, match)
	cached, ok := d.Client.(discovery.CachedDiscoveryInterface)
	if served || !ok || !d.due() {
		return served, known
	}
	cached.Invalidate()
	return servesFrom(d.Client, group, match)
}

// due reports whether a refresh is due, and if so starts its window.
func (d *Discovery) due() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.Now()
	if now.Before(d.refreshed.Add(d.Refresh)) {
		return false
	}
	d.refreshed = now
	return true
}

// Kind is the group versions whose APIs serve kind, and whether discovery
// could tell: a discovery that failed with nothing found is unknown. A
// cached client is invalidated on a miss as Serves does. A nil d tells
// nothing.
func (d *Discovery) Kind(kind string) ([]schema.GroupVersion, bool) {
	if d == nil {
		return nil, false
	}
	gvs, known := kindFrom(d.Client, kind)
	cached, ok := d.Client.(discovery.CachedDiscoveryInterface)
	if len(gvs) > 0 || !ok || !d.due() {
		return gvs, known
	}
	cached.Invalidate()
	return kindFrom(d.Client, kind)
}

func kindFrom(dc discovery.DiscoveryInterface, kind string) ([]schema.GroupVersion, bool) {
	_, lists, err := dc.ServerGroupsAndResources()
	var out []schema.GroupVersion
	for _, l := range lists {
		gv, _ := schema.ParseGroupVersion(l.GroupVersion)
		if slices.ContainsFunc(l.APIResources, func(r metav1.APIResource) bool { return r.Kind == kind && !strings.Contains(r.Name, "/") }) {
			out = append(out, gv)
		}
	}
	return out, len(out) > 0 || err == nil
}

func servesFrom(dc discovery.DiscoveryInterface, group string, match func(string, metav1.APIResource) bool) (served, known bool) {
	_, lists, err := dc.ServerGroupsAndResources()
	for _, l := range lists {
		gv, _ := schema.ParseGroupVersion(l.GroupVersion)
		if gv.Group == group && slices.ContainsFunc(l.APIResources, func(r metav1.APIResource) bool { return match(gv.Version, r) }) {
			return true, true
		}
	}
	var failed *discovery.ErrGroupDiscoveryFailed
	switch {
	case err == nil:
	case !errors.As(err, &failed):
		return false, false
	default:
		for gv := range failed.Groups {
			if gv.Group == group {
				return false, false
			}
		}
	}
	return false, true
}

// remote reads the upstream Stage in another cluster that stage follows, or
// says why it cannot: no trusted key, records that cannot be read or verified,
// a stream that is not whole, or one that no longer holds the newest record
// the Stage already read (status.upstreamSeen).
func (c Cluster) remote(ctx context.Context, stage *dv1.Stage) (*delivery.StageStatus, string) {
	if c.Upstream == nil {
		return nil, noUpstreamTrust
	}
	return c.Upstream(ctx, *stage.Spec.Candidates.UpstreamRecords, stage.Status.UpstreamSeen, stage.Status.UpstreamAcknowledged)
}

const noUpstreamTrust = "the promoter trusts no key for the records of other clusters (promoter.upstreamTrust)"

// source is an OCI repository the promoter reads versions from: the apply
// repository of a Stage's applier or a candidate OCIRepository.
type source struct {
	obj      *unstructured.Unstructured
	repo     string
	insecure bool
	digest   string // spec.ref.digest; spec.source.targetRevision on Argo CD
	revision string // status.artifact.revision; status.sync.revision on Argo CD
	// verified is true when spec.verify names the publisher's identity and
	// Flux reports SourceVerified for the current artifact revision.
	verified bool
}

// applier is the Stage's applier object (a Flux OCIRepository, an Argo CD
// Application or a Flux HelmRelease) as the promoter sees it, with what
// differs between kinds.
type applier interface {
	// object is the object the Stage's applyRef names.
	object() *unstructured.Unstructured
	// src is the repository the applier takes versions from.
	src() *source
	// target names where the promoter writes the version, for messages.
	target() string
	// setDigest writes digest, the service version it carries ("" when
	// unread), and asks the applier to reconcile now.
	setDigest(ctx context.Context, c client.Client, digest, version string, now time.Time) error
	// applied reports whether the applier applied digest (Cluster.applied).
	applied(ctx context.Context, c Cluster, ns, digest string) (ok, failed bool, msg string, err error)
	// mediated is the Mediated condition of a labelled applier.
	mediated(ctx context.Context, c Cluster, ns string, spec delivery.StageSpec) (delivery.Condition, error)
	// notReady says what keeps a labelled applier from taking a version,
	// nil when nothing does; what names it in the message.
	notReady(what string) *delivery.Condition
}

// fluxApplier is a Flux OCIRepository applied by Kustomizations.
type fluxApplier struct{ *source }

// argoApplier is an Argo CD Application with one OCI spec.source.
type argoApplier struct{ *source }

func (a fluxApplier) object() *unstructured.Unstructured { return a.obj }
func (a fluxApplier) src() *source                       { return a.source }
func (a argoApplier) object() *unstructured.Unstructured { return a.obj }
func (a argoApplier) src() *source                       { return a.source }

// ApplyRefLabel marks the object a Stage applies through. Admission guards
// the pointer of a labelled object only, and lets the promoter write nothing
// else.
const ApplyRefLabel = "delivery.pacto.trianalab.io/apply-ref"

// scopeFrom is the scope of each kind: the built-in kinds first, so a mapper
// that calls a core cluster-scoped kind namespaced never turns it into one,
// then what m maps. A kind m cannot map is unknown.
func scopeFrom(m meta.RESTMapper) delivery.ScopeFunc {
	return delivery.ChainScope(delivery.BuiltinScope, func(group, kind string) (bool, bool) {
		mapping, err := m.RESTMapping(schema.GroupKind{Group: group, Kind: kind})
		if err != nil {
			return false, false
		}
		return mapping.Scope.Name() == meta.RESTScopeNameNamespace, true
	})
}

// cached is the reader of the watched kinds: Cache, or Client without one.
func (c Cluster) cached(kind string) client.Reader {
	if c.Cache == nil || kind == delivery.ApplierArgoCD && !c.CacheApplications || kind == delivery.ApplierHelmRelease && !c.FluxHelm {
		return c.Client
	}
	return c.Cache
}

// applier reads the Stage's applier object from the cache, which can lag the
// apiserver by a watch event. A decision on its digest reads freshApplier.
func (c Cluster) applier(ctx context.Context, ns string, ref delivery.ApplyRef) (applier, error) {
	return c.applierFrom(ctx, c.cached(ref.Kind), ns, ref)
}

// freshApplier reads the Stage's applier object from the apiserver: the
// foreign-writer check, the witnessed override and the ship path decide on
// its digest, and a stale one would freeze a Stage or record a move falsely.
func (c Cluster) freshApplier(ctx context.Context, ns string, ref delivery.ApplyRef) (applier, error) {
	return c.applierFrom(ctx, c.Client, ns, ref)
}

func (c Cluster) applierFrom(ctx context.Context, r client.Reader, ns string, ref delivery.ApplyRef) (applier, error) {
	if ref.Kind == delivery.ApplierHelmRelease {
		return helmRelease(ctx, r, ns, ref.Name)
	}
	if ref.Kind != delivery.ApplierArgoCD {
		s, err := ociRepository(ctx, r, ns, ref.Name)
		if err != nil {
			return nil, err
		}
		return fluxApplier{s}, nil
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkApplication)
	if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: ref.Name}, u); err != nil {
		return nil, err
	}
	// ponytail: one OCI spec.source; multi-source Applications (spec.sources)
	// are not supported until a team needs one.
	url, _, _ := unstructured.NestedString(u.Object, "spec", "source", "repoURL")
	digest, _, _ := unstructured.NestedString(u.Object, "spec", "source", "targetRevision")
	revision, _, _ := unstructured.NestedString(u.Object, "status", "sync", "revision")
	return argoApplier{&source{obj: u, repo: delivery.RepoFromURL(url), digest: digest, revision: revision}}, nil
}

func (a fluxApplier) target() string { return "spec.ref.digest of OCIRepository " + a.obj.GetName() }
func (a argoApplier) target() string {
	return "spec.source.targetRevision of Application " + a.obj.GetName()
}

func ociRepository(ctx context.Context, r client.Reader, ns, name string) (*source, error) {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCIRepository)
	if err := r.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, u); err != nil {
		return nil, err
	}
	url, _, _ := unstructured.NestedString(u.Object, "spec", "url")
	insecure, _, _ := unstructured.NestedBool(u.Object, "spec", "insecure")
	digest, _, _ := unstructured.NestedString(u.Object, "spec", "ref", "digest")
	revision, _, _ := unstructured.NestedString(u.Object, "status", "artifact", "revision")
	return &source{obj: u, repo: delivery.RepoFromURL(url), insecure: insecure, digest: digest, revision: revision,
		verified: pinsIdentity(u.Object) && sourceVerified(u.Object, delivery.RevisionDigest(revision))}, nil
}

// pinsIdentity reports whether spec.verify names whose signature counts: a
// secretRef holding the publisher's public key, or a matchOIDCIdentity for
// keyless signatures. Without either, Flux accepts a keyless signature from
// any identity, so anyone who can push could sign their own artifact. Flux
// reads issuer and subject as regular expressions, so each must be anchored
// (^...$) and must not match a foreign identity: ".*", or a subject left open
// at the end, would admit any keyless signer.
func pinsIdentity(obj map[string]any) bool {
	provider, _, _ := unstructured.NestedString(obj, "spec", "verify", "provider")
	secret, _, _ := unstructured.NestedString(obj, "spec", "verify", "secretRef", "name")
	ids, _, _ := unstructured.NestedSlice(obj, "spec", "verify", "matchOIDCIdentity")
	if provider == "" {
		return false
	}
	if secret != "" {
		return true
	}
	for _, id := range ids {
		m, _ := id.(map[string]any)
		issuer, _ := m["issuer"].(string)
		subject, _ := m["subject"].(string)
		if !delivery.PinnedPattern(issuer) || !delivery.PinnedPattern(subject) {
			return false
		}
	}
	return len(ids) > 0
}

// sourceVerified reports whether Flux's SourceVerified condition is True for
// digest: Flux names the revision it verified in the condition's message, and
// a revision whose signature fails never becomes the artifact.
func sourceVerified(obj map[string]any, digest string) bool {
	c := ucond.ByType(obj)["SourceVerified"]
	return c.Status == statusTrue && digest != "" && strings.Contains(c.Message, digest)
}

// host is the registry host of the apply repository.
func (a *source) host() string {
	host, _, _ := strings.Cut(a.repo, "/")
	return host
}

// setDigest sets spec.ref.digest and asks Flux to reconcile now. It and
// argoApplier.setDigest are the only digest writes the promoter makes to an
// object it does not own (helmReleaseApplier.setDigest calls it on the chart
// source). The other two writes are the source switches of a declared
// application, adoptSource and releaseSource, each behind its own promoter
// exception in the delivery admission policies.
func (a fluxApplier) setDigest(ctx context.Context, c client.Client, digest, version string, now time.Time) error {
	return mergePatch(ctx, c, a.obj, map[string]any{
		"metadata": promotedMeta(a.source, digest, version, map[string]string{"reconcile.fluxcd.io/requestedAt": now.Format(time.RFC3339Nano)}),
		"spec":     map[string]any{"ref": map[string]any{"digest": digest}},
	})
}

// setDigest sets spec.source.targetRevision and asks Argo CD to refresh.
func (a argoApplier) setDigest(ctx context.Context, c client.Client, digest, version string, _ time.Time) error {
	return mergePatch(ctx, c, a.obj, map[string]any{
		"metadata": promotedMeta(a.source, digest, version, map[string]string{"argocd.argoproj.io/refresh": "normal"}),
		"spec":     map[string]any{"source": map[string]any{"targetRevision": digest}},
	})
}

// promotedMeta is the metadata a digest write patches onto src's object:
// annotations, and on an object Pacto created (managed-by=pacto) the rest
// of the labelling contract (26c) for the version it now points at, the
// source annotation <repo>@<digest> and the block-version label when the
// version was read and is a valid label value. An object Pacto did not
// create keeps its labels: Pacto only writes its digest.
func promotedMeta(src *source, digest, version string, annotations map[string]string) map[string]any {
	out := map[string]any{"annotations": annotations}
	if src.obj.GetLabels()[delivery.ManagedLabel] != delivery.ManagedBy {
		return out
	}
	annotations[block.AnnotationSource] = src.repo + "@" + digest
	if version != "" && len(k8svalidation.IsValidLabelValue(version)) == 0 {
		out["labels"] = map[string]string{block.LabelBlockVersion: version}
	}
	return out
}

func mergePatch(ctx context.Context, c client.Client, obj client.Object, patch map[string]any) error {
	b, _ := json.Marshal(patch)
	return c.Patch(ctx, obj, client.RawPatch(types.MergePatchType, b))
}

// applied reports whether the applier a applied digest: failed is a
// confirmed failure, ok is a confirmed success, and neither means "not yet".
func (c Cluster) applied(ctx context.Context, ns string, a applier, digest string) (ok, failed bool, msg string, err error) {
	return a.applied(ctx, c, ns, digest)
}

// applied reports whether Flux applied digest from the apply repository:
// failed is a confirmed failure (Flux attempted digest and reports it not
// Ready for a reason other than progress), ok is a confirmed success, and
// neither means "not yet". It reads the Kustomizations live, as the ship path
// reads a.
func (a fluxApplier) applied(ctx context.Context, c Cluster, ns, digest string) (ok, failed bool, msg string, err error) {
	if delivery.RevisionDigest(a.revision) != digest {
		return false, false, "the OCIRepository has not fetched " + digest + " yet", nil
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkKustomization)
	if err := c.Client.List(ctx, list); err != nil {
		return false, false, "", err
	}
	found := 0
	for _, k := range list.Items {
		if !appliesRepo(&k, ns, a.obj.GetName()) {
			continue
		}
		found++
		if failed, msg := kustomizationApplied(&k, digest); msg != "" {
			return false, failed, msg, nil
		}
	}
	if found == 0 {
		return false, false, "no Kustomization applies OCIRepository " + a.obj.GetName(), nil
	}
	return true, false, "", nil
}

// kustomizationApplied reads whether the Kustomization k applied digest: an
// empty msg is a success, failed a confirmed failure and anything else says
// why it is "not yet".
func kustomizationApplied(k *unstructured.Unstructured, digest string) (failed bool, msg string) {
	applied, _, _ := unstructured.NestedString(k.Object, "status", "lastAppliedRevision")
	attempted, _, _ := unstructured.NestedString(k.Object, "status", "lastAttemptedRevision")
	ok, failed, msg := fluxOutcome(k, digest, fluxRevisions{kind: "Kustomization", verb: "apply", verbed: "applied",
		done: applied, attempted: attempted, unknownIsDone: true})
	if ok {
		return false, ""
	}
	return failed, msg
}

// fluxRevisions is what a Flux object reports about the revision it
// applied (done) and the one it last attempted, with the verb its messages
// use.
type fluxRevisions struct {
	kind            string
	verb, verbed    string
	done, attempted string
	// unknownIsDone reads Ready Unknown with done and attempted at the digest
	// as applied. Flux marks Ready Unknown (Progressing) at the start of every
	// reconcile, the periodic re-apply of a revision it already applied
	// included; reading it as "not yet" made a Stage, which that very status
	// patch wakes, see "not yet" on every Flux interval and never verify. A
	// Kustomization's lastAppliedRevision moves only on success, so it holds
	// there; a HelmRelease's history records failed releases too, so it
	// never does.
	unknownIsDone bool
}

// fluxProgress are the Ready reasons of a Flux object still working on a
// revision: never a confirmed failure.
var fluxProgress = map[string]bool{"Progressing": true, "ProgressingWithRetry": true, "DependencyNotReady": true}

// fluxOutcome reads whether the Flux object u applied digest: ok is a
// confirmed success (Ready True with done at digest), failed a confirmed
// failure (Ready False after an attempt at digest, for a reason other than
// progress) and anything else is "not yet", which msg explains. A Ready
// condition of an earlier generation counts: the promoter writes the digest
// on the source, never the object's spec.
func fluxOutcome(u *unstructured.Unstructured, digest string, r fluxRevisions) (ok, failed bool, msg string) {
	ready := ucond.ByType(u.Object)[conditionReady]
	done, attempted := delivery.RevisionDigest(r.done) == digest, delivery.RevisionDigest(r.attempted) == digest
	switch {
	case ready.Status == statusTrue && done, ready.Status == statusUnknown && r.unknownIsDone && done && attempted:
		return true, false, ""
	case ready.Status == statusFalse && attempted && !fluxProgress[ready.Reason]:
		return false, true, fmt.Sprintf("%s %s failed to %s %s: %s: %s", r.kind, u.GetName(), r.verb, digest, ready.Reason, ready.Message)
	}
	return false, false, r.kind + " " + u.GetName() + " has not " + r.verbed + " " + digest + " yet"
}

// applied reads whether Argo CD applied digest: Synced and Healthy at that
// revision is a success; a sync of digest that Failed or Errored, or the
// Application Degraded once Argo CD synced digest, is a confirmed failure;
// anything else is "not yet" (Progressing, OutOfSync or still at another
// revision). status.sync.revision is the revision Argo CD compared against,
// which moves to the target on a refresh before any sync, so Degraded counts
// only when the sync is Synced or a sync of digest Succeeded: before that the
// health still describes the previous version's workloads.
func (a argoApplier) applied(_ context.Context, _ Cluster, _, digest string) (ok, failed bool, msg string, err error) {
	name := a.obj.GetName()
	at := delivery.RevisionDigest(a.revision) == digest
	syncStatus, _, _ := unstructured.NestedString(a.obj.Object, "status", "sync", "status")
	health, _, _ := unstructured.NestedString(a.obj.Object, "status", "health", "status")
	phase, _, _ := unstructured.NestedString(a.obj.Object, "status", "operationState", "phase")
	opRev, _, _ := unstructured.NestedString(a.obj.Object, "status", "operationState", "syncResult", "revision")
	opMsg, _, _ := unstructured.NestedString(a.obj.Object, "status", "operationState", "message")
	switch {
	case (phase == "Failed" || phase == "Error") && delivery.RevisionDigest(opRev) == digest:
		return false, true, fmt.Sprintf("Application %s failed to sync %s: %s: %s", name, digest, phase, opMsg), nil
	case !at:
		return false, false, "Application " + name + " has not synced " + digest + " yet", nil
	case health == "Degraded" && (syncStatus == "Synced" || phase == "Succeeded" && delivery.RevisionDigest(opRev) == digest):
		healthMsg, _, _ := unstructured.NestedString(a.obj.Object, "status", "health", "message")
		return false, true, fmt.Sprintf("Application %s is Degraded at %s: %s", name, digest, healthMsg), nil
	case syncStatus == "Synced" && health == "Healthy":
		return true, false, "", nil
	}
	return false, false, fmt.Sprintf("Application %s at %s is %s and %s, not Synced and Healthy yet", name, digest, syncStatus, health), nil
}

// describe reads what digest carries on a Stage's own apply repository. The
// read is bounded by ResolveRevision.
func (c Cluster) describe(ctx context.Context, stage delivery.StageObject, digest string) delivery.Revision {
	a, err := c.applier(ctx, stage.Metadata.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		return delivery.Revision{Digest: digest, Err: "the applier: " + err.Error()}
	}
	return delivery.ResolveRevision(ctx, c.registryFor(a.src()), a.src().repo, digest)
}

// pactos lists every Pacto in the cluster through the stable read contract.
func (c Cluster) pactos(ctx context.Context) ([]delivery.PactoView, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkPactoList)
	if err := c.Client.List(ctx, list); err != nil {
		return nil, err
	}
	b, _ := list.MarshalJSON()
	return delivery.DecodePactos(b)
}

// kustomizations lists every Flux Kustomization, which places the consumers:
// where each Stage's version runs.
func (c Cluster) kustomizations(ctx context.Context) ([]delivery.KustomizationView, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkKustomization)
	if err := c.cached(delivery.ApplierFlux).List(ctx, list); err != nil {
		return nil, err
	}
	b, _ := list.MarshalJSON()
	return delivery.DecodeKustomizations(b)
}

// workload reads the live state of a workload a Pacto evaluated.
func (c Cluster) workload(ctx context.Context, ns string) func(kind, name string) *delivery.WorkloadState {
	return func(kind, name string) *delivery.WorkloadState {
		group, version := "apps", "v1"
		if kind == "Job" || kind == "CronJob" {
			group = "batch"
		}
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(schema.GroupVersionKind{Group: group, Version: version, Kind: kind})
		if err := c.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, u); err != nil {
			return nil
		}
		observed, found, _ := unstructured.NestedInt64(u.Object, "status", "observedGeneration")
		if !found {
			// ponytail: a kind with no observedGeneration (CronJob) counts as observed.
			observed = u.GetGeneration()
		}
		return &delivery.WorkloadState{UID: string(u.GetUID()), Generation: u.GetGeneration(), ObservedGeneration: observed}
	}
}
