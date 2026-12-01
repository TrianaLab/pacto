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
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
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

// reasonAdoptWaiting is the Adopted reason while the adopt waits for a person.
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
type recordedSource struct {
	Stage  types.UID          `json:"stage"`
	Source delivery.SourceRef `json:"source"`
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
// and records what each got.
func (r *EnvironmentReconciler) adoptPass(ctx context.Context, st *placementState, production []string) {
	st.adoptions = []delivery.Adoption{}
	for _, o := range slices.SortedFunc(maps.Keys(st.declared), compareDeclared) {
		st.adoptions = append(st.adoptions, r.adoptOne(ctx, st, o, production))
	}
}

// adoptOne plans the switch of o and raises its adopt, or says why not.
func (r *EnvironmentReconciler) adoptOne(ctx context.Context, st *placementState, o delivery.DeclaredObject, production []string) delivery.Adoption {
	a := delivery.Adoption{Object: o, Step: delivery.AdoptionOCI, DeclaredBy: delivery.DeclaredByAnnotation, AsOf: r.Now().UTC().Format(time.RFC3339)}
	what := o.Kind + " " + o.Namespace + "/" + o.Name
	path := "metadata.annotations[" + delivery.AnnotationDelivery + "]"
	t, ok := st.adoptTargets[o]
	switch {
	case !ok:
		a.Refusal = refusal.New(refusal.NoStage, path, what+" applies no workload of a service Pacto places here, so there is no Stage to switch it in").WithSubject(what)
		return a
	case len(st.gateOnly) > 0:
		a.Refusal = refusal.New(refusal.PromotionOwned, path, gateOnlyWhy(st.gateOnly)).WithSubject(what)
		return a
	case t.e.row.Stage == "":
		a.Refusal = refusal.New(refusal.NoStage, path, what+": "+cmp.Or(t.e.row.Reason, "environment "+t.e.row.Environment+" is not placed")).WithSubject(what)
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
	if why := st.recordSource(stage.UID, plan.Source.From); why != "" {
		a.Refusal = refusal.New(refusal.Unplannable, "spec.source", why).WithSubject(what)
		r.setAdopted(ctx, st, stage, string(a.Refusal.Code), why)
		return a
	}
	r.keepAdoptObjects(stage, plan.Objects)
	name, err := r.raiseAdopt(ctx, stage, plan)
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
	repo, _ := contract.SplitOCIDigest(strings.TrimPrefix(t.e.artifact, "oci://"))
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

// recordSource records from as the source the managed Stage uid returns to
// on release, unless one is recorded already: the first switch's source
// stays. why says why it cannot be recorded.
func (st *placementState) recordSource(uid types.UID, from delivery.SourceRef) string {
	if slices.ContainsFunc(st.state.Sources, func(s recordedSource) bool { return s.Stage == uid }) {
		return ""
	}
	if b, _ := json.Marshal(from); len(b) > maxRecordedSource {
		return fmt.Sprintf("the source is %d bytes; Pacto records at most %d to return to", len(b), maxRecordedSource)
	}
	st.state.Sources = append(st.state.Sources, recordedSource{Stage: uid, Source: from})
	return ""
}

// keepAdoptObjects keeps the objects diff the pass read for stage, which the
// adopt's plan shows.
func (r *EnvironmentReconciler) keepAdoptObjects(stage *dv1.Stage, d *delivery.ObjectsDiff) {
	r.adoptMu.Lock()
	defer r.adoptMu.Unlock()
	if r.adoptObjects == nil {
		r.adoptObjects = map[types.NamespacedName]*delivery.ObjectsDiff{}
	}
	r.adoptObjects[client.ObjectKeyFromObject(stage)] = d
}

// AdoptionObjects is the objects diff the last adoption pass read for the
// Stage key, nil when none did: the plan then reads it unknown.
// ponytail: in memory, so a promoter that restarts plans an adopt with its
// objects unknown until the next pass.
func (r *EnvironmentReconciler) AdoptionObjects(key types.NamespacedName) *delivery.ObjectsDiff {
	if r == nil {
		return nil
	}
	r.adoptMu.Lock()
	defer r.adoptMu.Unlock()
	return r.adoptObjects[key]
}

// raiseAdopt raises the one open adopt of stage, named after its intent, and
// returns its name; an adopt still open on the Stage is kept, whatever it
// switches to.
func (r *EnvironmentReconciler) raiseAdopt(ctx context.Context, stage *dv1.Stage, plan delivery.AdoptionPlan) (string, error) {
	ops, err := stageOps(ctx, r.APIReader, stage.Namespace, stage.Name)
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(ops, func(o dv1.Operation) bool {
		return o.Spec.Type == delivery.TypeAdopt && o.Status.Phase != delivery.PhaseConcluded
	}); i >= 0 {
		return ops[i].Name, nil
	}
	spec := delivery.OperationSpec{Type: delivery.TypeAdopt, Stage: stage.Name, Facet: delivery.FacetSource, Source: plan.Source,
		Params: delivery.Params{To: plan.Source.To.Revision}, Actor: delivery.Actor{User: r.Policy.ControllerUser},
		Reason: plan.Declaration}
	name := stage.Name + "-adopt-" + strings.TrimPrefix(delivery.IntentDigest(spec, stage.Spec), "sha256:")[:10]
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
