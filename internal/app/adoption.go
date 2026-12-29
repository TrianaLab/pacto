package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/strictjson"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// AdoptQuery names the declared object an adoption plan previews: its name,
// its kind (any of the three when empty), its namespace (every namespace
// when empty) and the step (gate, oci or revert; the next one when empty).
type AdoptQuery struct {
	Name      string `json:"-"`
	Kind      string `json:"kind,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Step      string `json:"step,omitempty"`
}

// The steps an adoption plan asks for, beside the one it plans by default.
const (
	adoptStepGate   = "gate"
	adoptStepOCI    = "oci"
	adoptStepRevert = "revert"
)

var (
	gvrAppProject  = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "appprojects"}
	gvrGitSource   = schema.GroupVersionResource{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "gitrepositories"}
	adoptableKinds = []struct {
		kind string
		gvr  schema.GroupVersionResource
	}{{delivery.KindApplication, gvrApplication}, {delivery.KindKustomization, gvrKustomization}, {delivery.KindHelmRelease, gvrHelmRelease}}
)

// AdoptPlan previews one adoption step of the object q names and writes
// nothing: the declaration to commit and the plan it produces. It reads,
// with the caller's credentials, the object, the Stage the operator placed
// beside it and its open adopt or release Operation (then the source and the
// objects diff are that Operation's, as the operator planned them). Without
// one the signed bundle stays unknown: only the operator verifies who
// published it. A name that matches more than one object is
// AdoptionTargetAmbiguous, none NotFound.
// ponytail: the chart's gate selectors are not read here, so a gate they
// declare reads as observe; the adoptions statement says so per object.
func (d *Delivery) AdoptPlan(ctx context.Context, q AdoptQuery) (*delivery.AdoptionPlan, error) {
	u, err := d.adoptTarget(ctx, q)
	if err != nil {
		return nil, err
	}
	o := delivery.DeclaredObject{Kind: u.GetKind(), Namespace: u.GetNamespace(), Name: u.GetName()}
	current, _, _ := delivery.ParseDeclaration(o, u.GetAnnotations(), false, false)
	now := d.Now
	if now == nil {
		now = time.Now
	}
	in := delivery.AdoptionInput{Object: o, Obj: u.Object, StageNamespace: o.Namespace, Now: now()}
	if m, ok := delivery.ParentOf(objectOf(u), o); ok {
		in.Parent = &m
	}
	in.Source = d.adoptSource(ctx, o, u)
	in.Live, in.LiveUnread = liveInventory(o.Kind, u)
	op, stage, err := d.adoptStage(ctx, o, u, &in)
	if err != nil {
		return nil, err
	}
	in.Step = stepOf(current, q.Step, op)
	if o.Kind == delivery.KindApplication {
		in.ProjectSourceRepos, in.ProjectRead = d.projectRepos(ctx, u)
		in.Values = delivery.SelectedValues(delivery.ApplyRef{Kind: delivery.ApplierArgoCD, Name: o.Name}, u.Object, nil, o.Namespace, in.Environment)
	}
	p := delivery.PlanAdoption(in)
	if stage == nil {
		p.Stage = "" // the operator names it when it places the service
	}
	if op != nil && (op.Spec.Type == delivery.TypeAdopt) == (in.Step == delivery.AdoptionOCI) {
		fromOperation(&p, op)
	}
	if stage != nil {
		p.Refusals = append(p.Refusals, operatorRefusal(o, stage)...)
	}
	return &p, nil
}

// stepOf is the step asked, or with none the step the open switch op
// carries (an adopt the OCI step, a release the step declared now), else
// the next one after current: observe moves to the gate, the gate to OCI,
// and OCI back to the gate (its revert).
func stepOf(current delivery.AdoptionStep, asked string, op *delivery.OperationObject) delivery.AdoptionStep {
	switch {
	case asked == "" && op != nil && op.Spec.Type == delivery.TypeAdopt:
		return delivery.AdoptionOCI
	case asked == "" && op != nil:
		return current
	case asked == adoptStepGate:
		return delivery.AdoptionGate
	case asked == adoptStepOCI:
		return delivery.AdoptionOCI
	case current == delivery.AdoptionOCI:
		return delivery.AdoptionGate
	case asked == adoptStepRevert:
		return delivery.AdoptionObserve
	case current == delivery.AdoptionGate:
		return delivery.AdoptionOCI
	}
	return delivery.AdoptionGate
}

// adoptTarget is the one Application, Kustomization or HelmRelease q names.
// A kind the cluster does not serve holds none; any other failed read is an
// error, so a missed match never reads as unambiguous.
func (d *Delivery) adoptTarget(ctx context.Context, q AdoptQuery) (*unstructured.Unstructured, error) {
	var found []*unstructured.Unstructured
	for _, k := range adoptableKinds {
		if q.Kind != "" && q.Kind != k.kind {
			continue
		}
		list, err := d.Dynamic.Resource(k.gvr).Namespace(q.Namespace).List(ctx, metav1.ListOptions{})
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			continue
		}
		if err != nil {
			return nil, errors.New("reading the " + k.kind + "s: " + err.Error())
		}
		for i := range list.Items {
			if list.Items[i].GetName() == q.Name {
				list.Items[i].SetKind(k.kind)
				found = append(found, &list.Items[i])
			}
		}
	}
	where := cmp.Or(q.Namespace, "any namespace")
	switch len(found) {
	case 0:
		return nil, refusal.New(refusal.NotFound, "name", "no "+cmp.Or(q.Kind, "Application, Kustomization or HelmRelease")+" named "+q.Name+" in "+where)
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, u := range found {
		names[i] = u.GetKind() + " " + u.GetNamespace() + "/" + u.GetName()
	}
	return nil, refusal.New(refusal.AdoptionTargetAmbiguous, "name", q.Name+" names "+strings.Join(names, ", ")+": name one with --kind and --namespace").
		WithCLI("pacto block plan adoption/" + q.Name + " --kind " + found[0].GetKind() + " --namespace " + found[0].GetNamespace())
}

// objectOf is u as the workload manager detection reads it.
func objectOf(u *unstructured.Unstructured) workloadmanager.Object {
	o := workloadmanager.Object{Group: u.GroupVersionKind().Group, Kind: u.GetKind(), Namespace: u.GetNamespace(), Name: u.GetName(),
		Labels: u.GetLabels(), Annotations: u.GetAnnotations()}
	for _, ref := range u.GetOwnerReferences() {
		if ref.Controller != nil && *ref.Controller {
			o.Controller = &workloadmanager.OwnerRef{Kind: ref.Kind, Name: ref.Name}
		}
	}
	return o
}

// adoptSource is the GitRepository a Flux object's sourceRef names; nil for
// an Application, another kind of source or one that cannot be read.
func (d *Delivery) adoptSource(ctx context.Context, o delivery.DeclaredObject, u *unstructured.Unstructured) map[string]any {
	at := []string{"spec", "sourceRef"}
	switch o.Kind {
	case delivery.KindApplication:
		return nil
	case delivery.KindHelmRelease:
		at = []string{"spec", "chart", "spec", "sourceRef"}
	}
	ref, _, _ := unstructured.NestedStringMap(u.Object, at...)
	if ref["kind"] != "GitRepository" {
		return nil
	}
	src, err := d.Dynamic.Resource(gvrGitSource).Namespace(cmp.Or(ref["namespace"], o.Namespace)).Get(ctx, ref["name"], metav1.GetOptions{})
	if err != nil {
		return nil
	}
	return src.Object
}

// projectRepos is the sourceRepos of the AppProject Application u names,
// read in its namespace then in argocd, as the operator reads it; false when
// it could not be read.
func (d *Delivery) projectRepos(ctx context.Context, u *unstructured.Unstructured) ([]string, bool) {
	name, _, _ := unstructured.NestedString(u.Object, "spec", "project")
	for _, ns := range slices.Compact([]string{u.GetNamespace(), "argocd"}) {
		if p, err := d.Dynamic.Resource(gvrAppProject).Namespace(ns).Get(ctx, cmp.Or(name, "default"), metav1.GetOptions{}); err == nil {
			repos, _, _ := unstructured.NestedStringSlice(p.Object, "spec", "sourceRepos")
			return repos, true
		}
	}
	return nil, false
}

// liveInventory is the identities of the objects u applies now (Argo CD
// status.resources, Flux status.inventory.entries) and why they are not
// whole. Their documents are not read: content compares on the operator.
func liveInventory(kind string, u *unstructured.Unstructured) ([]delivery.ManifestObject, []string) {
	var objs []delivery.ManifestObject
	switch kind {
	case delivery.KindApplication:
		res, _, _ := unstructured.NestedSlice(u.Object, "status", "resources")
		for _, x := range res {
			m, _ := x.(map[string]any)
			s := func(k string) string { v, _ := m[k].(string); return v }
			objs = append(objs, delivery.ManifestObject{Kind: s("kind"), Namespace: s("namespace"), Name: s("name")})
		}
	case delivery.KindKustomization:
		entries, _, _ := unstructured.NestedSlice(u.Object, "status", "inventory", "entries")
		for _, x := range entries {
			m, _ := x.(map[string]any)
			id, _ := m["id"].(string)
			if p := strings.Split(id, "_"); len(p) == 4 {
				objs = append(objs, delivery.ManifestObject{Kind: p[3], Namespace: p[0], Name: p[1]})
			}
		}
	default:
		return nil, []string{"a HelmRelease lists no inventory Pacto reads"}
	}
	if len(objs) == 0 {
		return objs, []string{"the " + kind + " lists no applied objects yet"}
	}
	return objs, nil
}

// adoptStage reads the Stage the operator placed beside o and the newest
// open source switch of o, and fills what in learns from them: delivery on,
// the service and environment, the bundle (from an open adopt) and the
// source to return to (an open release's, else the newest applied adopt's).
// A cluster that serves no Stage has delivery off.
// ponytail: an Operation names its object only in its reason (the
// declaration sentence), so the switches of o are matched by it.
func (d *Delivery) adoptStage(ctx context.Context, o delivery.DeclaredObject, u *unstructured.Unstructured, in *delivery.AdoptionInput) (*delivery.OperationObject, *delivery.StageObject, error) {
	stages, err := d.Stages(ctx, o.Namespace)
	if deliveryOff(err) {
		in.CandidateUnread = "delivery is off, so no Stage carries the switch"
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	in.DeliveryOn = true
	open, adopted, err := d.switchesOf(ctx, o)
	if err != nil {
		return nil, nil, err
	}
	stage := placedStage(stages, o, u, open)
	if stage != nil {
		in.Service, in.Environment = stage.Spec.Service.Name, stage.Spec.Environment
	}
	switch {
	case open != nil && open.Spec.Type == delivery.TypeAdopt:
		to := open.Spec.Source.To
		in.Candidate = &delivery.AdoptionCandidate{URL: to.URL, Digest: to.Revision, Signed: true} // the operator raises an adopt only for a signed bundle
	case open != nil:
		in.Recorded = &open.Spec.Source.To
	case adopted != nil:
		in.Recorded = &adopted.Spec.Source.From
	}
	if in.Candidate == nil {
		in.CandidateUnread = "the operator verifies the signed bundle when it plans the switch; until then the target is unknown"
	}
	return open, stage, nil
}

// switchesOf is the open source switch of o and the newest applied adopt
// of o, nil when there is none.
func (d *Delivery) switchesOf(ctx context.Context, o delivery.DeclaredObject) (open, adopted *delivery.OperationObject, _ error) {
	ops, err := listInto[delivery.OperationObject](ctx, d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations")), o.Namespace, "Operations")
	if err != nil {
		return nil, nil, err
	}
	for i := range ops {
		op := &ops[i]
		switch {
		case !switches(op, o):
		case op.Status.Phase != delivery.PhaseConcluded:
			open = op
		case op.Spec.Type == delivery.TypeAdopt && op.Status.Applied && (adopted == nil || op.Metadata.CreationTimestamp > adopted.Metadata.CreationTimestamp):
			adopted = op
		}
	}
	return open, adopted, nil
}

// switches says op is a source switch of o: its reason, the declaration
// sentence, ends with o or names it before a comma.
func switches(op *delivery.OperationObject, o delivery.DeclaredObject) bool {
	what := " " + o.Kind + " " + o.Namespace + "/" + o.Name
	r := op.Spec.Reason
	return op.Spec.Facet == delivery.FacetSource && op.Spec.Source != nil && (strings.HasSuffix(r, what) || strings.Contains(r, what+","))
}

// placedStage is the Stage beside o: the open switch's, the one o's apply-ref
// label names, or for an Application the Stage that applies through it; nil
// when the operator placed none yet.
func placedStage(stages []delivery.StageObject, o delivery.DeclaredObject, u *unstructured.Unstructured, open *delivery.OperationObject) *delivery.StageObject {
	for i := range stages {
		s := &stages[i]
		switch {
		case open != nil && s.Metadata.Name == open.Spec.Stage,
			open == nil && s.Metadata.Name == u.GetLabels()[delivery.ApplyRefLabel],
			open == nil && o.Kind == delivery.KindApplication && s.Spec.ApplyRef.Kind == delivery.ApplierArgoCD && s.Spec.ApplyRef.Name == o.Name:
			return s
		}
	}
	return nil
}

// fromOperation makes p the plan of the open switch op as the operator
// planned it: its Stage, its source and its objects diff.
func fromOperation(p *delivery.AdoptionPlan, op *delivery.OperationObject) {
	p.Operation, p.Stage, p.Source = op.Metadata.Name, op.Spec.Stage, op.Spec.Source
	if op.Status.Plan != nil && op.Status.Plan.Objects != nil {
		p.Objects = op.Status.Plan.Objects
	}
	p.Completeness = string(fleet.CompletenessComplete)
	if p.Objects == nil || p.Objects.Completeness != string(fleet.CompletenessComplete) || p.Project == "unknown" || p.Source.To.URL == "" {
		p.Completeness = string(fleet.CompletenessPartial)
	}
}

// operatorRefusal is why the operator plans no switch of o on stage, as its
// Adopted condition says with a catalog code; none while a switch waits.
func operatorRefusal(o delivery.DeclaredObject, stage *delivery.StageObject) []*refusal.Refusal {
	for _, c := range stage.Status.Conditions {
		if code, ok := refusal.Parse(c.Reason); ok && c.Type == "Adopted" && c.Status == "False" {
			return []*refusal.Refusal{refusal.New(code, "metadata.annotations["+delivery.AnnotationDelivery+"]", c.Message).
				WithSubject(o.Kind + " " + o.Namespace + "/" + o.Name)}
		}
	}
	return nil
}

// adoptionPlanner plans the adoption kind: a preview of one step, read
// with the caller's delivery client, and the signed declaration a person
// publishes to <registry>/pacto-adoptions, which the operator applies to
// the object's annotations. A revert is the same: a published step back.
type adoptionPlanner struct{ s *Service }

// adoptionStore holds o's adoption declarations: <kind>.<namespace>.<name>-<n>
// of <registry>/pacto-adoptions.
func adoptionStore(registry string, o delivery.DeclaredObject) declStore {
	return declStore{repo: installationRepo(registry, oci.AdoptionsRepository), prefix: delivery.AdoptionTagPrefix(o), kind: delivery.AdoptionDeclarationKind}
}

// maxAdoptionTag bounds the tag an adoption declaration is published under.
const maxAdoptionTag = 120

// Plan previews the adoption step c names: the declarations are the signed
// document the operator applies (the object and the step), the refusals the
// plan's and the detail the whole plan, with the annotation patch the
// operator applies.
// Every step needs a person: it moves what delivers the object.
func (p adoptionPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	q, err := adoptQueryOf(c)
	if err != nil {
		return block.Plan{}, err
	}
	d := BlockCallerOf(ctx).Delivery
	if d == nil || d.Dynamic == nil {
		return block.Plan{}, refusal.New(refusal.ClusterUnreachable, "name", "an adoption plan reads the cluster the object lives in, and no kubeconfig client is set")
	}
	ap, err := d.AdoptPlan(ctx, q)
	if err != nil {
		return block.Plan{}, err
	}
	values := adoptionValues(ap)
	doc, _ := yaml.Marshal(values) // decoded values always marshal
	out := block.Plan{Name: ap.Object.Name, Declarations: doc, Detail: ap, NeedsPerson: []refusal.Code{refusal.SettingNeedsPerson}}
	for _, r := range ap.Refusals {
		out.Refusals = append(out.Refusals, *r)
	}
	if prefix := delivery.AdoptionTagPrefix(ap.Object); len(prefix)+8 > maxAdoptionTag {
		out.Refusals = append(out.Refusals, *refusal.New(refusal.ArgumentInvalid, "name", "the declaration of "+ap.Object.Kind+" "+ap.Object.Namespace+"/"+ap.Object.Name+" is published under the tag "+prefix+"<n>, longer than an OCI tag holds"))
	}
	out.IntentDigest = filesDigest(map[string][]byte{"adoption.yaml": doc})
	return out, nil
}

// adoptionValues is the declaration of plan p: the object and the step.
func adoptionValues(p *delivery.AdoptionPlan) map[string]any {
	return map[string]any{"kind": p.Object.Kind, "namespace": p.Object.Namespace, "name": p.Object.Name, "step": string(p.Step)}
}

// Publish signs the step as the caller, a person, and pushes it as the
// next declaration of the object, planned again so it publishes only while
// nothing moved.
func (p adoptionPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	ap := fresh.Detail.(*delivery.AdoptionPlan)
	st := adoptionStore(pl.Change.Registry, ap.Object)
	base := ""
	if st.repo != "" {
		if _, base, err = p.s.readDeclaration(ctx, st, ""); err != nil {
			return block.Ref{}, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the newest adoption declaration in "+st.repo+": "+err.Error())
		}
	}
	return p.s.publishDeclaration(ctx, st, adoptionValues(ap), DocumentPlan{Changed: []string{"step"}, NeedsPerson: []string{"step"}, Base: base}, a)
}

// adoptQueryOf is the query c names: its name and its closed values (kind,
// namespace, step). Anything else is ArgumentInvalid.
func adoptQueryOf(c block.Change) (AdoptQuery, error) {
	q := AdoptQuery{Name: c.Name}
	if c.Name == "" {
		return q, refusal.New(refusal.ArgumentInvalid, "name", "Name the Application, Kustomization or HelmRelease to plan: adoption/<name>.")
	}
	if c.Start != nil || c.Edit != nil && (c.Edit.Block != nil || c.Edit.Environments != nil || c.Edit.Accept != nil) {
		return q, refusal.New(refusal.ArgumentInvalid, "start", "An adoption plan takes a name and its values kind, namespace and step, nothing else.")
	}
	if c.Edit != nil && c.Edit.Values != nil {
		raw, _ := json.Marshal(c.Edit.Values) // decoded JSON values always marshal
		if err := strictjson.Unmarshal(raw, &q); err != nil {
			return q, refusal.New(refusal.ArgumentInvalid, "values", validation.Sentence("An adoption plan takes kind, namespace and step: "+err.Error()))
		}
	}
	switch {
	case !slices.Contains([]string{"", delivery.KindApplication, delivery.KindKustomization, delivery.KindHelmRelease}, q.Kind):
		return q, refusal.New(refusal.ArgumentInvalid, "values.kind", "The kind "+q.Kind+" carries no declaration: use Application, Kustomization or HelmRelease.")
	case !slices.Contains([]string{"", adoptStepGate, adoptStepOCI, adoptStepRevert}, q.Step):
		return q, refusal.New(refusal.ArgumentInvalid, "values.step", "There is no step "+q.Step+": use gate, oci or revert.")
	}
	return q, nil
}
