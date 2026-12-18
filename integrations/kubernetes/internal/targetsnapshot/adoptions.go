/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package targetsnapshot

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	opdelivery "github.com/trianalab/pacto/integrations/kubernetes/v7/internal/delivery"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/ucond"
)

// adoptionKinds are the kinds that carry a declaration, with their list kind.
var adoptionKinds = []struct {
	kind string
	list schema.GroupVersionKind
}{
	{core.KindApplication, schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "ApplicationList"}},
	{core.KindKustomization, schema.GroupVersionKind{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Kind: "KustomizationList"}},
	{core.KindHelmRelease, schema.GroupVersionKind{Group: "helm.toolkit.fluxcd.io", Version: "v2", Kind: "HelmReleaseList"}},
}

// pactoPlugin is the name the GitOps guide gives the Pacto CMP plugin; an
// Application rendered by another plugin also reports sourceType Plugin.
// ponytail: fixed name, a chart value when someone renames the plugin.
const pactoPlugin = "pacto"

// blockedMessage starts the render error of a gate the plugin refused.
const blockedMessage = "pacto impact: BLOCKED"

// publishAdoptions reads the declarations and pushes them, signed, to
// adoptions-<uid> beside the snapshot. The objects it listed are remembered,
// so a later Argo CD render can be told to have seen them. Only then does it
// ask Argo CD to refresh the Applications whose gate changed: a render that
// ran before the push would read the earlier statement and be cached.
func (p *TargetPublisher) publishAdoptions(ctx context.Context) error {
	now := p.Now().UTC()
	a := p.adoptions(ctx, now)
	bundle, err := core.SignTargetAdoptions(ctx, p.Signer, core.NewTargetAdoptionsStatement(a))
	if err != nil {
		return err
	}
	if _, err := deliveryrecord.PushTargetAdoptions(ctx, p.Repo, p.ClusterID, bundle); err != nil {
		return err
	}
	for _, r := range p.refreshes {
		p.refreshGate(ctx, r.app, r.mark)
	}
	listed := make(map[core.DeclaredObject]time.Time, len(a.Adoptions))
	for _, ad := range a.Adoptions {
		listed[ad.Object] = cmp.Or(p.listed[ad.Object], now)
	}
	p.listed = listed
	p.Log.V(1).Info("adoptions statement published", "adoptions", len(a.Adoptions), "completeness", a.Sources[0].Completeness)
	return nil
}

// adoptions lists the Applications, Kustomizations and HelmReleases that
// declare a step, with the gate verdict each reads. A kind the cluster does
// not serve is skipped with a limitation and leaves the section complete;
// any other read that fails, a namespace list the selector needs included,
// turns it partial, so a reader never takes an unread object for an
// undeclared one.
func (p *TargetPublisher) adoptions(ctx context.Context, now time.Time) core.TargetAdoptions {
	asOf := now.Format(time.RFC3339)
	sec := core.SnapshotSource{Kind: core.SourceKindKubernetesAdoptions, AsOf: asOf, Completeness: fleet.CompletenessComplete}
	out := core.TargetAdoptions{Cluster: p.ClusterID, AsOf: asOf, Adoptions: []core.Adoption{}}
	if p.Judge != nil {
		p.Verdict = p.Judge(ctx)
	}
	p.refreshes = nil
	selectedNS := p.selectedNamespaces(ctx, &sec)
	for _, k := range adoptionKinds {
		items, err := p.list(ctx, k.list)
		switch {
		case meta.IsNoMatchError(err):
			sec.Limitations = append(sec.Limitations, fleet.Limitation{Code: core.LimitationAdoptionKindNotServed, Source: k.kind,
				Message: "the cluster serves no " + k.kind + " (" + k.list.Group + "), so no " + k.kind + " declares a step"})
			continue
		case err != nil:
			p.limit(&sec, k.kind+"s", err)
			continue
		}
		for _, u := range items {
			if a, ok := p.adoption(ctx, k.kind, u, selectedNS, asOf); ok {
				out.Adoptions = append(out.Adoptions, a)
			}
		}
	}
	if len(p.Namespaces) > 0 {
		sec.Completeness = fleet.CompletenessPartial
		sec.Limitations = append(sec.Limitations, fleet.Limitation{Code: fleet.LimitationTargetSnapshotScoped,
			Message: "read only namespaces " + strings.Join(p.Namespaces, ", ")})
	}
	slices.SortFunc(out.Adoptions, func(a, b core.Adoption) int {
		return cmp.Or(cmp.Compare(a.Object.Kind, b.Object.Kind), cmp.Compare(a.Object.Namespace, b.Object.Namespace), cmp.Compare(a.Object.Name, b.Object.Name))
	})
	out.Sources = []core.SnapshotSource{sec}
	out.Bound()
	return out
}

// selectedNamespaces maps each namespace the namespace selector matches to
// the time its matching labels were last set. With no selector it is empty;
// a list that fails marks sec partial.
func (p *TargetPublisher) selectedNamespaces(ctx context.Context, sec *core.SnapshotSource) map[string]time.Time {
	out := map[string]time.Time{}
	items, err := p.Scope.Namespaces(ctx, p.Client)
	if err != nil {
		p.limit(sec, "namespaces", err)
		return out
	}
	for _, ns := range items {
		out[ns.GetName()] = fieldTime(ns.GetManagedFields(), "labels", selectorKeys(p.Scope.Namespace))
	}
	return out
}

// adoption is u's declaration and gate verdict; false when u declares no
// step. A declared Flux object reads what the Flux gate last read and did,
// unverified when no gate judged it.
func (p *TargetPublisher) adoption(ctx context.Context, kind string, u unstructured.Unstructured, selectedNS map[string]time.Time, asOf string) (core.Adoption, bool) {
	o := core.DeclaredObject{Kind: kind, Namespace: u.GetNamespace(), Name: u.GetName()}
	selected := p.Scope.Selected(u.GetLabels())
	nsAt, nsSelected := selectedNS[o.Namespace]
	step, by, r := core.ParseDeclaration(o, u.GetAnnotations(), selected, nsSelected)
	var verdict core.GateVerdict
	if kind == core.KindApplication {
		if step != core.AdoptionObserve && p.Verdict != nil {
			verdict = p.Verdict(ctx, o)
		}
		p.queueRefresh(u, gateMark(step, verdict))
	}
	if step == core.AdoptionObserve {
		return p.gateRemoved(kind, o, u, asOf)
	}
	a := core.Adoption{Object: o, Step: step, DeclaredBy: by, Refusal: r, AsOf: asOf,
		Gate: core.GateVerdictUnverified, GateReason: string(core.GateVerdictUnverified)}
	if kind != core.KindApplication {
		if g, ok := p.fluxGate(o); ok {
			a.Gate, a.GateReason = g.Gate, g.GateReason
			a.Refusal = cmp.Or(a.Refusal, g.Refusal)
		}
		return a, true
	}
	declaredAt := nsAt
	switch by {
	case core.DeclaredByAnnotation:
		declaredAt = fieldTime(u.GetManagedFields(), "annotations", []string{core.AnnotationGate, core.AnnotationDelivery})
	case core.DeclaredBySelector:
		declaredAt = fieldTime(u.GetManagedFields(), "labels", selectorKeys(p.Scope.Object))
	}
	p.argoVerdict(&a, u, declaredAt, verdict)
	return a, true
}

// gateRemoved is the record of u, which declares no step any more, when it
// left the gate since the operator last saw it (SEC-C-019): an Application
// still carrying the refresh mark the operator wrote for its gate value, or
// a Flux object whose hold the Flux gate just lifted. The removal is a
// finding in the signed statement, attributed to the manager that last
// wrote the annotations; false when u never held a gate.
// ponytail: listed in the cycle that sees the removal only; a durable
// history is the signed statements themselves.
func (p *TargetPublisher) gateRemoved(kind string, o core.DeclaredObject, u unstructured.Unstructured, asOf string) (core.Adoption, bool) {
	if kind != core.KindApplication {
		a, ok := p.fluxGate(o)
		return a, ok && a.Step == core.AdoptionObserve
	}
	if u.GetAnnotations()[core.AnnotationGateRefreshed] == "" {
		return core.Adoption{}, false
	}
	return core.Adoption{Object: o, Step: core.AdoptionObserve, AsOf: asOf, Gate: core.GateVerdictUnverified,
		GateReason: core.GateRemovedReason(opdelivery.AnnotationsWriter(u.GetManagedFields()))}, true
}

// gateRefresh is an Application to hard-refresh once the statement is
// pushed, and the gate mark to record on it.
type gateRefresh struct {
	app  unstructured.Unstructured
	mark string
}

// gateMark is everything that decides how the Pacto plugin gates an
// Application's render, as the value of core.AnnotationGateRefreshed: the
// step it declares, whatever declared it (annotation, object label or
// namespace label), and the operator's own impact read of it. It is "" when
// the Application declares no step.
func gateMark(step core.AdoptionStep, verdict core.GateVerdict) string {
	mark := ""
	switch step {
	case core.AdoptionGate:
		mark = core.DeclaredGateImpact
	case core.AdoptionOCI:
		mark = core.DeliveryOCI
	default:
		return ""
	}
	if verdict != "" {
		mark += ":" + string(verdict)
	}
	return mark
}

// queueRefresh queues one hard refresh of the live Application u when its
// gate mark differs from the one the operator last refreshed it for
// (core.AnnotationGateRefreshed), so Argo CD never serves a render it cached
// before u's gate changed, whether an annotation, a selector match or the
// verdict changed it. The same patch records the mark, so the operator asks
// once per mark: a parent Application that self-heals carries no mark and
// declares the same gate, so it never makes the operator ask again.
func (p *TargetPublisher) queueRefresh(u unstructured.Unstructured, mark string) {
	refreshed, had := u.GetAnnotations()[core.AnnotationGateRefreshed]
	if p.Refresher == nil || mark == "" && !had || mark != "" && refreshed == mark {
		return
	}
	p.refreshes = append(p.refreshes, gateRefresh{app: u, mark: mark})
}

// refreshGate patches Application u with a hard refresh and mark, dropping
// the mark when it is "". A patch that fails is logged and asked again at
// the next cycle.
func (p *TargetPublisher) refreshGate(ctx context.Context, u unstructured.Unstructured, mark string) {
	var value any = mark
	if mark == "" {
		value = nil // the gate is gone: drop the mark with it
	}
	body, _ := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": map[string]any{
		core.AnnotationArgoRefresh: "hard", core.AnnotationGateRefreshed: value}}}) // plain data always marshals
	u.SetGroupVersionKind(adoptionKinds[0].list.GroupVersion().WithKind(core.KindApplication))
	if err := p.Refresher.Patch(ctx, &u, client.RawPatch(types.MergePatchType, body)); err != nil {
		p.Log.Error(err, "could not ask Argo CD to refresh an Application whose gate changed", "namespace", u.GetNamespace(), "name", u.GetName())
	}
}

// fluxGate is what the Flux gate last did for o; false without a gate.
func (p *TargetPublisher) fluxGate(o core.DeclaredObject) (core.Adoption, bool) {
	if p.FluxGate == nil {
		return core.Adoption{}, false
	}
	return p.FluxGate(o)
}

// argoVerdict sets a's verdict from Application u. Argo CD status alone
// gives only blocked (the plugin's BLOCKED render error) and GateNotReachable
// (rendered without the plugin). Clear needs the Pacto plugin, a render after
// the declaration and after a published statement listed it, no render error
// and the operator's own impact read (verdict) clear. Everything else is
// unverified.
func (p *TargetPublisher) argoVerdict(a *core.Adoption, u unstructured.Unstructured, declaredAt time.Time, verdict core.GateVerdict) {
	a.ReconciledAt, _, _ = unstructured.NestedString(u.Object, "status", "reconciledAt")
	failed, blocked := renderErrors(u)
	switch how := notReachable(u); {
	case blocked:
		a.Gate, a.GateReason = core.GateVerdictBlocked, string(core.GateVerdictBlocked)+": "+string(refusal.GateFailed)
	case how != "":
		a.GateReason = string(core.GateVerdictUnverified) + ": " + string(refusal.GateNotReachable)
		if a.Refusal == nil {
			a.Refusal = refusal.New(refusal.GateNotReachable, "spec.source",
				fmt.Sprintf("Application %s/%s renders with %s, so the Pacto plugin never judges it", a.Object.Namespace, a.Object.Name, how))
		}
	case !failed && p.rendersAfter(a.Object, u, a.ReconciledAt, declaredAt) && verdict == core.GateVerdictClear:
		a.Gate, a.GateReason = core.GateVerdictClear, string(core.GateVerdictClear)
	}
}

// renderErrors says whether u holds a ComparisonError condition, and whether
// one is the plugin's BLOCKED. The condition text never leaves this function.
func renderErrors(u unstructured.Unstructured) (failed, blocked bool) {
	for _, c := range ucond.List(u.Object) {
		if c.Type != "ComparisonError" {
			continue
		}
		failed = true
		if strings.Contains(c.Message, blockedMessage) {
			blocked = true
		}
	}
	return failed, blocked
}

// notReachable is how u renders when it is not through a plugin: an explicit
// helm, kustomize or directory source, or the source type Argo CD detected;
// empty when it renders through a plugin or Pacto cannot tell.
func notReachable(u unstructured.Unstructured) string {
	for _, k := range []string{"helm", "kustomize", "directory"} {
		if _, ok, _ := unstructured.NestedMap(u.Object, "spec", "source", k); ok {
			return "an explicit " + k + " source"
		}
	}
	switch t, _, _ := unstructured.NestedString(u.Object, "status", "sourceType"); t {
	case "Helm", "Kustomize", "Directory":
		return "source type " + t
	}
	return ""
}

// rendersAfter says whether u is rendered by the Pacto plugin at reconciledAt,
// later than the declaration (declaredAt) and than the first published
// statement that listed o, so the render saw the declaration.
func (p *TargetPublisher) rendersAfter(o core.DeclaredObject, u unstructured.Unstructured, reconciledAt string, declaredAt time.Time) bool {
	name, _, _ := unstructured.NestedString(u.Object, "spec", "source", "plugin", "name")
	at, err := time.Parse(time.RFC3339, reconciledAt)
	listed, ok := p.listed[o]
	return name == pactoPlugin && err == nil && !declaredAt.IsZero() && at.After(declaredAt) && ok && at.After(listed)
}

// selectorKeys are the label keys sel reads.
func selectorKeys(sel labels.Selector) []string {
	reqs, _ := sel.Requirements()
	keys := make([]string, len(reqs))
	for i, r := range reqs {
		keys[i] = r.Key()
	}
	return keys
}

// fieldTime is the latest time a managedFields entry set one of keys under
// metadata.<field> (annotations or labels); zero when no entry says, which
// leaves the gate unverified.
func fieldTime(entries []metav1.ManagedFieldsEntry, field string, keys []string) time.Time {
	var at time.Time
	for _, e := range entries {
		if e.Time == nil || e.FieldsV1 == nil {
			continue
		}
		var fields map[string]any
		_ = json.Unmarshal(e.FieldsV1.GetRawBytes(), &fields) // an unreadable entry says nothing
		md, _ := fields["f:metadata"].(map[string]any)
		set, _ := md["f:"+field].(map[string]any)
		for _, k := range keys {
			if _, ok := set["f:"+k]; ok && e.Time.After(at) {
				at = e.Time.Time
			}
		}
	}
	return at
}
