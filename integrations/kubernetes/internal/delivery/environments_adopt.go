/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// The adoption pass: after the ladder pass placed every delivered service,
// each Application, Kustomization or HelmRelease declaring
// pacto.trianalab.io/delivery: oci gets one adopt Operation on the managed
// Stage beside it, planned with delivery.PlanAdoption and waiting for a
// person. The pass writes nothing to the declared object.

// ConditionAdopted is the Stage condition the adoption pass sets on the
// managed Stage of a declared application: False with a refusal code as its
// reason when Pacto cannot plan the switch, or while the adopt waits.
const ConditionAdopted = "Adopted"

// reasonAdoptWaiting is the Adopted reason while the adopt or the release
// waits for a person.
const reasonAdoptWaiting = "AwaitingApproval"

// adoptionsKey is the key of PlacementsConfigMap listing, per declared
// object, the Stage and adopt Operation of its switch or why there is none.
// They name namespaces, so they stay private.
const adoptionsKey = "adoptions.json"

// maxRecordedSource bounds the source the private state records per Stage.
const maxRecordedSource = 2048

// recordedSource is the source a declared application applied from when its
// adopt was raised, keyed by the managed Stage UID: what a release returns to.
// Only the private state holds it, so whoever edits a Stage cannot change it.
// Object is the declared object, Spec the spec fields a release patches back
// (nil values remove what the adopt added) and Pointer the UID of the
// pointer OCIRepository a Flux switch created, which a release deletes.
type recordedSource struct {
	Stage   types.UID               `json:"stage"`
	Object  delivery.DeclaredObject `json:"object"`
	Source  delivery.SourceRef      `json:"source"`
	Spec    map[string]any          `json:"spec,omitempty"`
	Pointer types.UID               `json:"pointer,omitempty"`
}

// adoptionKinds are the kinds that declare a switch, with the flag that
// lets the promoter read them.
var adoptionKinds = []struct {
	kind string
	gvk  schema.GroupVersionKind
	on   func(Cluster) bool
}{
	{delivery.KindApplication, gvkApplicationList, func(c Cluster) bool { return c.CacheApplications }},
	{delivery.KindKustomization, gvkKustomization, func(c Cluster) bool { return !c.NoFlux }},
	{delivery.KindHelmRelease, gvkHelmRelease.GroupVersion().WithKind("HelmReleaseList"), func(c Cluster) bool { return c.FluxHelm }},
}

// managerKind is the declaring kind of each manager that applies a workload.
var managerKind = map[string]string{workloadmanager.ArgoCD: delivery.KindApplication,
	workloadmanager.FluxKustomization: delivery.KindKustomization, workloadmanager.FluxHelmRelease: delivery.KindHelmRelease}

// adoptTarget is the placed environment whose workload a declared object
// applies.
type adoptTarget struct {
	svc delivery.ServiceRef
	e   placedEnv
}

// readDeclared lists, uncached, the objects of the kinds the promoter reads
// that declare the OCI switch. A kind the cluster does not serve declares
// none; a list that fails is unread.
func (r *EnvironmentReconciler) readDeclared(ctx context.Context, st *placementState) {
	st.declared, st.adoptTargets = map[delivery.DeclaredObject]*unstructured.Unstructured{}, map[delivery.DeclaredObject]adoptTarget{}
	for _, k := range adoptionKinds {
		if !k.on(r.Cluster) {
			continue
		}
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(k.gvk)
		if err := r.APIReader.List(ctx, list); err != nil {
			if !meta.IsNoMatchError(err) {
				st.unread = append(st.unread, "the "+k.kind+"s declaring adoption: "+err.Error())
			}
			continue
		}
		for i := range list.Items {
			u := &list.Items[i]
			o := delivery.DeclaredObject{Kind: k.kind, Namespace: u.GetNamespace(), Name: u.GetName()}
			if step, _, _ := delivery.ParseDeclaration(o, u.GetAnnotations(), false, false); step == delivery.AdoptionOCI {
				st.declared[o] = u
			}
		}
	}
}

// declaredBy is the declared object that applies the workload m manages.
// ponytail: an Argo CD tracking id without a namespace matches the first
// Application of that name; the plan then refuses it outside the Stage
// namespace.
func (st *placementState) declaredBy(m workloadmanager.Manager) (delivery.DeclaredObject, bool) {
	kind := managerKind[m.Name]
	for _, o := range slices.SortedFunc(maps.Keys(st.declared), compareDeclared) {
		if kind != "" && o.Kind == kind && o.Name == m.OwnerName &&
			(o.Namespace == m.OwnerNamespace || m.OwnerNamespace == "" && kind == delivery.KindApplication) {
			return o, true
		}
	}
	return delivery.DeclaredObject{}, false
}

// noteAdoptions remembers which environment of svc each declared object
// applies, for the adoption pass.
func (st *placementState) noteAdoptions(svc delivery.ServiceRef, envs []placedEnv) {
	for _, e := range envs {
		if o, ok := st.declaredBy(e.manager); ok {
			st.adoptTargets[o] = adoptTarget{svc: svc, e: e}
		}
	}
}

// adoptsFlux is the ApplyRef a Stage of e takes when a Kustomization that
// applies e's workload from Git declares the switch: the pointer Pacto
// creates when the switch is approved.
func (st *placementState) adoptsFlux(e placedEnv, name string) (delivery.ApplyRef, bool) {
	if o, ok := st.declaredBy(e.manager); ok && o.Kind == delivery.KindKustomization {
		return delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: name}, true
	}
	return delivery.ApplyRef{}, false
}

func compareDeclared(a, b delivery.DeclaredObject) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
}

// adoptPass plans the switch of every declared object, in a stable order,
// then the release of every switched one whose declaration is gone, and
// records what each got.
func (r *EnvironmentReconciler) adoptPass(ctx context.Context, st *placementState, production []string) {
	st.adoptions = []delivery.Adoption{}
	for _, o := range slices.SortedFunc(maps.Keys(st.declared), compareDeclared) {
		st.adoptions = append(st.adoptions, r.adoptOne(ctx, st, o, production))
	}
	keep := st.state.Sources[:0]
	for _, rec := range slices.Clone(st.state.Sources) {
		if _, declared := st.declared[rec.Object]; declared {
			keep = append(keep, rec)
			continue
		}
		a, kept := r.releaseOne(ctx, st, rec)
		if kept {
			keep = append(keep, rec)
		}
		if a != nil {
			st.adoptions = append(st.adoptions, *a)
		}
	}
	st.state.Sources = keep
}

// adoptOne plans the switch of o and raises its adopt, or says why not.
func (r *EnvironmentReconciler) adoptOne(ctx context.Context, st *placementState, o delivery.DeclaredObject, production []string) delivery.Adoption {
	a := delivery.Adoption{Object: o, Step: delivery.AdoptionOCI, DeclaredBy: delivery.DeclaredByAnnotation, AsOf: r.Now().UTC().Format(time.RFC3339)}
	what := o.Kind + " " + o.Namespace + "/" + o.Name
	path := "metadata.annotations[" + delivery.AnnotationDelivery + "]"
	t, ok := st.adoptTargets[o]
	switch {
	case !ok:
		a.Refusal = refusal.New(refusal.NoStage, path, "The "+what+" applies no workload of a service Pacto places here, so there is no Stage to switch it in").WithSubject(what)
		return a
	case len(st.gateOnly) > 0:
		a.Refusal = refusal.New(refusal.PromotionOwned, path, gateOnlyWhy(st.gateOnly)).WithSubject(what)
		return a
	case t.e.row.Stage == "" && t.e.row.Placement != nil && t.e.row.Placement.Namespace != "" && o.Namespace != t.e.row.Placement.Namespace:
		// No Stage is created beside an applier outside the workload's
		// namespace, so the refusal says where the declared object belongs.
		ns := t.e.row.Placement.Namespace
		a.Refusal = refusal.New(refusal.ApplierOutsideStageNamespace, "metadata.namespace", "The "+o.Kind+" "+o.Name+" lives in "+o.Namespace+
			", and its Stage lives in "+ns+", where the workload runs: move it there (Applications in any namespace for Argo CD)").WithClosest(ns).WithSubject(what)
		return a
	case t.e.row.Stage == "":
		a.Refusal = refusal.New(refusal.NoStage, path, "The "+what+" has no Stage: "+cmp.Or(t.e.row.Reason, "environment "+t.e.row.Environment+" is not placed")).WithSubject(what)
		return a
	}
	stage := st.byName[t.e.row.Stage]
	a.Stage = t.e.row.Stage
	u := st.declared[o]
	if u.GetLabels()[delivery.ApplyRefLabel] == stage.Name && isSwitched(o.Kind, u) {
		return a // switched already: nothing to plan
	}
	plan := delivery.PlanAdoption(r.adoptionInput(ctx, st, t, o, u, stage, production))
	if len(plan.Refusals) > 0 {
		a.Refusal = plan.Refusals[0]
		r.setAdopted(ctx, st, stage, string(a.Refusal.Code), a.Refusal.Message)
		return a
	}
	if o.Kind != delivery.KindApplication && t.e.deploy == nil {
		a.Refusal = refusal.New(refusal.NoSignedBundle, "publish.deploy", "the accepted version of "+t.svc.Name+
			" names no deploy artifact signed by a keyless publisher identity, which the pointer Pacto creates verifies").WithSubject(what)
		r.setAdopted(ctx, st, stage, string(a.Refusal.Code), a.Refusal.Message)
		return a
	}
	if why := st.recordSource(recordedSource{Stage: stage.UID, Object: o, Source: plan.Source.From, Spec: restoreSpec(o.Kind, u)}); why.String() != "" {
		a.Refusal = refusal.New(refusal.Unplannable, "spec.source", why.String()).WithSubject(what)
		r.setAdopted(ctx, st, stage, string(a.Refusal.Code), why.String())
		return a
	}
	r.adopted.keep(stage, plan.Objects, t.e.deploy)
	name, err := r.raiseSwitch(ctx, stage, delivery.TypeAdopt, plan)
	if err != nil {
		st.missed = append(st.missed, "the adopt of "+what+": "+err.Error())
		return a
	}
	a.Operation = name
	r.setAdopted(ctx, st, stage, reasonAdoptWaiting, "the adopt "+name+" waits for a person to approve the switch to "+plan.Source.To.URL)
	return a
}

// isSwitched says whether u applies from an OCI source already.
func isSwitched(kind string, u *unstructured.Unstructured) bool {
	switch kind {
	case delivery.KindApplication:
		s, _, _ := unstructured.NestedString(u.Object, "spec", "source", "repoURL")
		return strings.HasPrefix(s, "oci://")
	case delivery.KindHelmRelease:
		s, _, _ := unstructured.NestedString(u.Object, "spec", "chartRef", "kind")
		return s == "OCIRepository"
	}
	s, _, _ := unstructured.NestedString(u.Object, "spec", "sourceRef", "kind")
	return s == "OCIRepository"
}

// adoptionInput is what PlanAdoption reads for the declared object u, whose
// switch the managed Stage stage carries.
func (r *EnvironmentReconciler) adoptionInput(ctx context.Context, st *placementState, t adoptTarget, o delivery.DeclaredObject,
	u *unstructured.Unstructured, stage *dv1.Stage, production []string) delivery.AdoptionInput {
	env := t.e.row.Environment
	in := delivery.AdoptionInput{Object: o, Step: delivery.AdoptionOCI, Obj: u.Object, Service: t.svc.Name, StageNamespace: stage.Namespace,
		Environment: env, Production: slices.Contains(production, env), DeliveryOn: true, Now: r.Now()}
	if m, ok := delivery.ParentOf(declaredObject(u), o); ok {
		in.Parent = &m
	}
	in.Source = r.gitSource(ctx, o, u)
	if o.Kind == delivery.KindApplication {
		in.ProjectSourceRepos, in.ProjectRead = r.projectRepos(ctx, u)
		in.Values = delivery.SelectedValues(delivery.ApplyRef{Kind: delivery.ApplierArgoCD, Name: o.Name}, u.Object, nil, stage.Namespace, env)
	}
	in.Live, in.LiveDocs, in.LiveUnread = r.liveObjects(ctx, o.Kind, u)
	repo, _ := contract.SplitOCIDigest(contract.TrimOCIScheme(t.e.artifact))
	in.Candidate = r.candidate(ctx, st, t, repo)
	if c := in.Candidate; c != nil && repo != "" {
		ins := delivery.InspectRevision(ctx, r.Cluster.Registry(), repo, c.Digest, delivery.ManifestTarget{Namespace: stage.Namespace},
			scopeFrom(r.Client.RESTMapper()))
		in.Bundle = &ins
	}
	return in
}

// candidate is the signed deploy artifact of the version the service runs
// in the Stage namespace (its Pacto's contract version), by exact version;
// nil when nothing names the version or no accepted publisher signed it.
func (r *EnvironmentReconciler) candidate(ctx context.Context, st *placementState, t adoptTarget, repo string) *delivery.AdoptionCandidate {
	ns := t.e.row.Placement.Namespace
	var version string
	for _, p := range delivery.PactosFor(st.pactos, ns, t.svc.Name) {
		version = cmp.Or(version, p.Status.Contract.Version)
	}
	if version == "" || repo == "" || r.AdoptCandidate == nil {
		return nil
	}
	c, _, err := r.AdoptCandidate(ctx, t.svc, repo, version)
	if err != nil {
		st.missed = append(st.missed, "the signed bundle of "+t.svc.Name+" "+version+": "+err.Error())
		return nil
	}
	return c
}

// declaredObject is u as the workload manager detection reads it.
func declaredObject(u *unstructured.Unstructured) workloadmanager.Object {
	o := workloadmanager.Object{Group: u.GroupVersionKind().Group, Kind: u.GetKind(), Namespace: u.GetNamespace(), Name: u.GetName(),
		Labels: u.GetLabels(), Annotations: u.GetAnnotations()}
	for _, ref := range u.GetOwnerReferences() {
		if ref.Controller != nil && *ref.Controller {
			o.Controller = &workloadmanager.OwnerRef{Kind: ref.Kind, Name: ref.Name}
		}
	}
	return o
}

// gitSource is the object a Flux Kustomization's sourceRef, or a
// HelmRelease's chart sourceRef, names; nil for an Application or when it
// cannot be read.
func (r *EnvironmentReconciler) gitSource(ctx context.Context, o delivery.DeclaredObject, u *unstructured.Unstructured) map[string]any {
	at := []string{"spec", "sourceRef"}
	switch o.Kind {
	case delivery.KindApplication:
		return nil
	case delivery.KindHelmRelease:
		at = []string{"spec", "chart", "spec", "sourceRef"}
	}
	ref, _, _ := unstructured.NestedStringMap(u.Object, at...)
	src := &unstructured.Unstructured{}
	src.SetGroupVersionKind(schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: ref["kind"]})
	if ref["kind"] == "" || r.APIReader.Get(ctx, client.ObjectKey{Namespace: cmp.Or(ref["namespace"], o.Namespace), Name: ref["name"]}, src) != nil {
		return nil
	}
	return src.Object
}

// gvkAppProject is the Argo CD AppProject an Application names.
var gvkAppProject = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "AppProject"}

// projectRepos is the sourceRepos of the AppProject Application u names,
// read in the namespaces Argo CD keeps AppProjects in; false when it could
// not be read.
// ponytail: the AppProject is read in the Application's namespace, then in
// argocd; a chart value when an install keeps them elsewhere.
func (r *EnvironmentReconciler) projectRepos(ctx context.Context, u *unstructured.Unstructured) ([]string, bool) {
	name, _, _ := unstructured.NestedString(u.Object, "spec", "project")
	for _, ns := range slices.Compact([]string{u.GetNamespace(), "argocd"}) {
		p := &unstructured.Unstructured{}
		p.SetGroupVersionKind(gvkAppProject)
		if r.APIReader.Get(ctx, client.ObjectKey{Namespace: ns, Name: cmp.Or(name, "default")}, p) == nil {
			repos, _, _ := unstructured.NestedStringSlice(p.Object, "spec", "sourceRepos")
			return repos, true
		}
	}
	return nil, false
}

// liveObjects are the objects u applies now, from its inventory (Argo CD
// status.resources, Flux status.inventory.entries), and their live documents
// read through APIReader, for the kinds the promoter may read; unread says
// why the list is not whole.
func (r *EnvironmentReconciler) liveObjects(ctx context.Context, kind string, u *unstructured.Unstructured) ([]delivery.ManifestObject, func(delivery.ManifestObject) (map[string]any, bool), []string) {
	gvks := map[delivery.ManifestObject]schema.GroupVersionKind{}
	switch kind {
	case delivery.KindApplication:
		res, _, _ := unstructured.NestedSlice(u.Object, "status", "resources")
		for _, x := range res {
			m, _ := x.(map[string]any)
			s := func(k string) string { v, _ := m[k].(string); return v }
			gvks[delivery.ManifestObject{Kind: s("kind"), Namespace: s("namespace"), Name: s("name")}] = schema.GroupVersionKind{Group: s("group"), Version: s("version"), Kind: s("kind")}
		}
	case delivery.KindKustomization:
		entries, _, _ := unstructured.NestedSlice(u.Object, "status", "inventory", "entries")
		for _, x := range entries {
			m, _ := x.(map[string]any)
			id, _ := m["id"].(string)
			v, _ := m["v"].(string)
			if p := strings.Split(id, "_"); len(p) == 4 {
				gvks[delivery.ManifestObject{Kind: p[3], Namespace: p[0], Name: p[1]}] = schema.GroupVersionKind{Group: p[2], Version: v, Kind: p[3]}
			}
		}
	default:
		return nil, nil, []string{"a HelmRelease lists no inventory Pacto reads"}
	}
	objs := slices.SortedFunc(maps.Keys(gvks), func(a, b delivery.ManifestObject) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	doc := func(m delivery.ManifestObject) (map[string]any, bool) {
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(gvks[m])
		if r.APIReader.Get(ctx, client.ObjectKey{Namespace: m.Namespace, Name: m.Name}, live) != nil {
			return nil, false
		}
		return live.Object, true
	}
	if len(objs) == 0 {
		return objs, doc, []string{"the " + kind + " lists no applied objects yet"}
	}
	return objs, doc, nil
}

// recordSource records rec, the source its managed Stage returns to on
// release, unless one is recorded already: the first switch's source stays.
// why says why it cannot be recorded.
func (st *placementState) recordSource(rec recordedSource) refusal.Text {
	if slices.ContainsFunc(st.state.Sources, func(s recordedSource) bool { return s.Stage == rec.Stage }) {
		return refusal.Text{}
	}
	if b, _ := json.Marshal(rec); len(b) > maxRecordedSource {
		return refusal.Sentence(fmt.Sprintf("the source is %s; Pacto records at most %d to return to", words.Count(len(b), "byte", "bytes"), maxRecordedSource))
	}
	st.state.Sources = append(st.state.Sources, rec)
	return refusal.Text{}
}

// restoreSpec is the spec fields of u a release patches back: the Argo CD
// source, the Flux sourceRef and path, or the HelmRelease chart. A field u
// does not set is nil, so the patch removes what the adopt added.
func restoreSpec(kind string, u *unstructured.Unstructured) map[string]any {
	field := func(path ...string) any {
		v, ok, _ := unstructured.NestedFieldCopy(u.Object, append([]string{"spec"}, path...)...)
		if !ok {
			return nil
		}
		return v
	}
	switch kind {
	case delivery.KindApplication:
		return map[string]any{"source": map[string]any{"repoURL": field("source", "repoURL"),
			"targetRevision": field("source", "targetRevision"), "path": field("source", "path")}}
	case delivery.KindHelmRelease:
		return map[string]any{"chart": field("chart"), "chartRef": nil}
	}
	ref, _ := field("sourceRef").(map[string]any)
	if _, ok := ref["namespace"]; ref != nil && !ok {
		ref["namespace"] = nil // the adopt's pointer is in the object's namespace
	}
	return map[string]any{"sourceRef": ref, "path": field("path")}
}

// adoptRead is what the last adoption pass read for a managed Stage: the
// objects diff the plan shows and the pointer a Flux switch creates.
type adoptRead struct {
	objects *delivery.ObjectsDiff
	pointer *delivery.FluxApplierInput
}

// adoptReads is, by managed Stage, what the last adoption pass read: the objects diff the adopt's plan shows and
// the pointer input a Flux switch creates from. The zero value is ready.
type adoptReads struct {
	mu    sync.Mutex
	stage map[types.NamespacedName]adoptRead
}

// keep keeps what the pass read for stage: the objects diff the
// adopt's plan shows and the pointer input a Flux switch creates from.
func (a *adoptReads) keep(stage *dv1.Stage, d *delivery.ObjectsDiff, pointer *delivery.FluxApplierInput) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stage == nil {
		a.stage = map[types.NamespacedName]adoptRead{}
	}
	a.stage[client.ObjectKeyFromObject(stage)] = adoptRead{objects: d, pointer: pointer}
}

// pointer is a copy of the pointer input the last pass read for the
// Stage key, nil when none did: the switch then waits for the next pass.
// ponytail: in memory, so a promoter that restarts waits one pass.
func (a *adoptReads) pointer(key types.NamespacedName) *delivery.FluxApplierInput {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.stage[key].pointer
	if p == nil {
		return nil
	}
	c := *p
	return &c
}

// objects is the objects diff the last pass read for the Stage key, nil when none did.
func (a *adoptReads) objects(key types.NamespacedName) *delivery.ObjectsDiff {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stage[key].objects
}

// AdoptionObjects is the objects diff the last adoption pass read for the
// Stage key, nil when none did: the plan then reads it unknown.
// ponytail: in memory, so a promoter that restarts plans an adopt with its
// objects unknown until the next pass.
func (r *EnvironmentReconciler) AdoptionObjects(key types.NamespacedName) *delivery.ObjectsDiff {
	if r == nil {
		return nil
	}
	return r.adopted.objects(key)
}

// raiseSwitch raises the one open adopt or release (typ) of stage, named
// after its intent, and returns its name; a source switch still open on the
// Stage is kept, whatever it switches to. An adopt names the bundle digest
// it moves to; a release the digest that runs, which stays.
func (r *EnvironmentReconciler) raiseSwitch(ctx context.Context, stage *dv1.Stage, typ string, plan delivery.AdoptionPlan) (string, error) {
	ops, err := stageOps(ctx, r.APIReader, stage.Namespace, stage.Name)
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(ops, func(o dv1.Operation) bool {
		return o.Spec.Facet == delivery.FacetSource && o.Status.Phase != delivery.PhaseConcluded
	}); i >= 0 {
		return ops[i].Name, nil
	}
	params, word := delivery.Params{To: plan.Source.To.Revision}, "-adopt-"
	if typ == delivery.TypeRelease {
		params, word = delivery.Params{From: plan.Source.From.Revision, To: plan.Source.From.Revision}, "-release-"
	}
	spec := delivery.OperationSpec{Type: typ, Stage: stage.Name, Facet: delivery.FacetSource, Source: plan.Source,
		Params: params, Actor: delivery.Actor{User: r.Policy.ControllerUser}, Reason: plan.Declaration}
	name := stage.Name + word + strings.TrimPrefix(delivery.IntentDigest(spec, stage.Spec), "sha256:")[:10]
	squat, err := raiseOperation(ctx, r.Client, stage, name, spec)
	if err != nil {
		return "", err
	}
	if squat != "" {
		return "", fmt.Errorf("%s", squat)
	}
	return name, nil
}

// raiseOperation creates the controller-class operation name on stage, bound
// by its intent digest, or finds the one raised under that name before.
// squat says why a name someone else took cannot be raised; the
// StageReconciler freezes the Stage for it.
func raiseOperation(ctx context.Context, c client.Client, stage *dv1.Stage, name string, spec delivery.OperationSpec) (squat string, _ error) {
	op := &dv1.Operation{}
	op.Namespace, op.Name = stage.Namespace, name
	op.Labels = map[string]string{StageLabel: stage.Name}
	controllerutil.AddFinalizer(op, dv1.RecordFinalizer)
	spec.IntentDigest = delivery.IntentDigest(spec, stage.Spec)
	op.Spec = spec
	return createRaised(ctx, c, op)
}

// setAdopted sets the Adopted condition of stage to False with reason and
// message; a write that fails is missed, and the next pass sets it again.
func (r *EnvironmentReconciler) setAdopted(ctx context.Context, st *placementState, stage *dv1.Stage, reason, message string) {
	c := delivery.Condition{Type: ConditionAdopted, Status: statusFalse, Reason: reason, Message: message}
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		fresh := &dv1.Stage{}
		if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(stage), fresh); err != nil {
			return err
		}
		conds, changed := delivery.SetCondition(fresh.Status.Conditions, c, r.Now())
		if !changed {
			return nil
		}
		fresh.Status.Conditions = conds
		return r.Client.Status().Update(ctx, fresh)
	})
	if err != nil {
		st.missed = append(st.missed, "the Stage "+stage.Namespace+"/"+stage.Name+" condition "+ConditionAdopted+": "+err.Error())
	}
}

// releaseOne raises the release of the switched object rec records, whose
// declaration is gone, from the source recorded when it was adopted. kept
// says rec stays recorded: an object that is gone or was never switched
// forgets it, so nothing is released.
func (r *EnvironmentReconciler) releaseOne(ctx context.Context, st *placementState, rec recordedSource) (*delivery.Adoption, bool) {
	var stage *dv1.Stage
	for _, s := range st.byName {
		if s.UID == rec.Stage {
			stage = s
		}
	}
	if stage == nil {
		return nil, true // bound() forgets it once Pacto no longer owns the Stage
	}
	o := rec.Object
	what := o.Kind + " " + o.Namespace + "/" + o.Name
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(declaredGVK(o.Kind))
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u)
	switch {
	case apierrors.IsNotFound(err):
		return nil, false
	case err != nil:
		st.missed = append(st.missed, "the released "+what+": "+err.Error())
		return nil, true
	case u.GetLabels()[delivery.ApplyRefLabel] != stage.Name || !isSwitched(o.Kind, u):
		return nil, false // never switched: an open adopt finds no declaration and switches nothing
	}
	step, by, _ := delivery.ParseDeclaration(o, u.GetAnnotations(), false, false)
	a := &delivery.Adoption{Object: o, Step: step, DeclaredBy: by, Stage: stage.Namespace + "/" + stage.Name, AsOf: r.Now().UTC().Format(time.RFC3339)}
	if step == delivery.AdoptionObserve {
		a.DeclaredBy = ""
	}
	in := delivery.AdoptionInput{Object: o, Step: step, Obj: u.Object, Service: stage.Spec.Service.Name, StageNamespace: stage.Namespace,
		Environment: stage.Spec.Environment, DeliveryOn: true, Now: r.Now(), Recorded: &rec.Source}
	in.Live, in.LiveDocs, in.LiveUnread = r.liveObjects(ctx, o.Kind, u)
	plan := delivery.PlanAdoption(in)
	if from, err := r.adoptedFrom(ctx, stage); err != nil {
		st.missed = append(st.missed, "the adopt of "+what+": "+err.Error())
		return a, true
	} else if from != nil && *from != rec.Source {
		plan.Refusals = append(plan.Refusals, refusal.New(refusal.AdoptionSourceMismatch, "source.to",
			"Pacto recorded "+rec.Source.URL+" to return to, and the adopt it ran switched from "+from.URL).WithSubject(what))
	}
	if len(plan.Refusals) > 0 {
		a.Refusal = plan.Refusals[0]
		r.setAdopted(ctx, st, stage, string(a.Refusal.Code), a.Refusal.Message)
		return a, true
	}
	r.adopted.keep(stage, plan.Objects, nil)
	name, err := r.raiseSwitch(ctx, stage, delivery.TypeRelease, plan)
	if err != nil {
		st.missed = append(st.missed, "the release of "+what+": "+err.Error())
		return a, true
	}
	a.Operation = name
	r.setAdopted(ctx, st, stage, reasonAdoptWaiting, "the release "+name+" waits for a person to approve the return to "+rec.Source.URL)
	return a, true
}

// adoptedFrom is the source the newest adopt that switched stage moved from,
// as its spec, which the recorder signs, holds; nil when no such adopt is
// kept.
// ponytail: an adopt the recorded TTL deleted is not compared; reading its
// signed record would cover that.
func (r *EnvironmentReconciler) adoptedFrom(ctx context.Context, stage *dv1.Stage) (*delivery.SourceRef, error) {
	ops, err := stageOps(ctx, r.APIReader, stage.Namespace, stage.Name)
	if err != nil {
		return nil, err
	}
	var from *delivery.SourceRef
	var at time.Time
	for _, o := range ops {
		if o.Spec.Type == delivery.TypeAdopt && o.Status.Applied && o.Spec.Source != nil && !o.CreationTimestamp.Time.Before(at) {
			from, at = &o.Spec.Source.From, o.CreationTimestamp.Time
		}
	}
	return from, nil
}
