/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"os"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// SetupWithManager registers the operation reconciler. An Approval wakes the
// operation it names, and Approvals are indexed by that operation's uid.
func (r *OperationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.heldChecks = &sync.Map{}
	err := mgr.GetFieldIndexer().IndexField(context.Background(), &dv1.Approval{}, approvalOperationUID, approvalUID)
	return errors.Join(err, ctrl.NewControllerManagedBy(mgr).Named("delivery-operation").For(&dv1.Operation{}).
		WithOptions(controller.Options{MaxConcurrentReconciles: r.Workers}).
		Watches(&dv1.Approval{}, handler.EnqueueRequestsFromMapFunc(approvalToOperation)).
		Complete(r))
}

// approvalOperationUID indexes Approvals by the uid of the operation they answer.
const approvalOperationUID = "spec.operationUID"

func approvalUID(obj client.Object) []string { return []string{obj.(*dv1.Approval).Spec.OperationUID} }

// SetupWithManager registers the stage reconciler. A Stage reconciles when
// something it reads changes: its operations, its upstream Stage, its apply
// and candidate OCIRepositories and the Kustomizations that apply them (unless
// Cluster.NoFlux) and, when
// Cluster.CacheApplications, its Application or, when Cluster.FluxHelm, its
// HelmRelease. A Flux kind whose CRD is not
// installed when the promoter starts is not watched. Resync reconciles every
// Stage anyway, for what no watch covers.
func (r *StageReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.seen = &sync.Map{}
	if err := mgr.GetFieldIndexer().IndexField(context.Background(), &dv1.Stage{}, stageRefs, stageRefKeys); err != nil {
		return err
	}
	b := ctrl.NewControllerManagedBy(mgr).Named("delivery-stage").For(&dv1.Stage{}).
		WithOptions(controller.Options{MaxConcurrentReconciles: r.Workers}).
		Watches(&dv1.Operation{}, handler.EnqueueRequestsFromMapFunc(operationToStage)).
		Watches(&dv1.Stage{}, handler.EnqueueRequestsFromMapFunc(r.stagesReading(stageKeys))).
		Watches(&dv1.Stage{}, handler.Funcs{DeleteFunc: r.stageDeleted})
	watch := func(gvk schema.GroupVersionKind, keys func(client.Object) []string) {
		if _, err := mgr.GetRESTMapper().RESTMapping(gvk.GroupKind(), gvk.Version); err != nil {
			// ponytail: a Flux installed later is read on Resync until the promoter restarts.
			mgr.GetLogger().Info("not watching a kind the cluster does not serve", "kind", gvk.Kind, "reason", err.Error())
			return
		}
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvk)
		b.Watches(u, handler.EnqueueRequestsFromMapFunc(r.stagesReading(keys)))
	}
	if !r.Cluster.NoFlux {
		watch(gvkOCIRepository, ociRepositoryKeys)
		watch(schema.GroupVersionKind{Group: gvkKustomization.Group, Version: gvkKustomization.Version, Kind: "Kustomization"}, kustomizationKeys)
	}
	if r.Cluster.CacheApplications {
		watch(gvkApplication, applicationKeys)
	}
	// ponytail: the HelmRelease's chart OCIRepository is not indexed; helm-controller
	// updates the HelmRelease when its chart changes, and Resync covers the rest.
	if r.Cluster.FluxHelm {
		watch(gvkHelmRelease, helmReleaseKeys)
	}
	return b.Complete(r)
}

const kindOCIRepository = "OCIRepository"

// stageRefs indexes Stages by the objects they read (refKey).
const stageRefs = "delivery.refs"

func refKey(ns, kind, name string) string { return ns + "/" + kind + "/" + name }

func stageRefKeys(obj client.Object) []string {
	s := obj.(*dv1.Stage)
	kind := s.Spec.ApplyRef.Kind
	if kind != delivery.ApplierArgoCD && kind != delivery.ApplierHelmRelease {
		kind = kindOCIRepository
	}
	keys := []string{refKey(s.Namespace, kind, s.Spec.ApplyRef.Name)}
	if c := s.Spec.Candidates.OCIRepositoryRef; c != nil {
		keys = append(keys, refKey(s.Namespace, kindOCIRepository, c.Name))
	}
	if up := s.Spec.Candidates.UpstreamStage; up != nil {
		keys = append(keys, refKey(cmp.Or(up.Namespace, s.Namespace), "Stage", up.Name))
	}
	return keys
}

func stageKeys(o client.Object) []string {
	return []string{refKey(o.GetNamespace(), "Stage", o.GetName())}
}

func ociRepositoryKeys(o client.Object) []string {
	return []string{refKey(o.GetNamespace(), kindOCIRepository, o.GetName())}
}

// kustomizationKeys names the OCIRepository a Kustomization applies.
func kustomizationKeys(o client.Object) []string {
	srcNS, name, ok := appliedRepo(o.(*unstructured.Unstructured))
	if !ok {
		return nil
	}
	return []string{refKey(srcNS, kindOCIRepository, name)}
}

// appliedRepo is the namespace and name of the OCIRepository the Kustomization
// k applies: its sourceRef, in k's own namespace unless the sourceRef names
// another. ok is false when k applies no OCIRepository.
func appliedRepo(k *unstructured.Unstructured) (srcNS, name string, ok bool) {
	kind, _, _ := unstructured.NestedString(k.Object, "spec", "sourceRef", "kind")
	name, _, _ = unstructured.NestedString(k.Object, "spec", "sourceRef", "name")
	srcNS, _, _ = unstructured.NestedString(k.Object, "spec", "sourceRef", "namespace")
	return cmp.Or(srcNS, k.GetNamespace()), name, kind == kindOCIRepository
}

// appliesRepo reports whether the Kustomization k applies OCIRepository ns/name.
func appliesRepo(k *unstructured.Unstructured, ns, name string) bool {
	srcNS, n, ok := appliedRepo(k)
	return ok && srcNS == ns && n == name
}

func applicationKeys(o client.Object) []string {
	return []string{refKey(o.GetNamespace(), delivery.ApplierArgoCD, o.GetName())}
}

func helmReleaseKeys(o client.Object) []string {
	return []string{refKey(o.GetNamespace(), delivery.ApplierHelmRelease, o.GetName())}
}

// stagesReading wakes every Stage that reads one of the objects keys names.
func (r *StageReconciler) stagesReading(keys func(client.Object) []string) handler.MapFunc {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		var out []reconcile.Request
		for _, k := range keys(obj) {
			list := &dv1.StageList{}
			if err := r.List(ctx, list, client.MatchingFields{stageRefs: k}); err != nil {
				continue // ponytail: a failed cache read waits for Resync
			}
			for _, s := range list.Items {
				out = append(out, reconcile.Request{NamespacedName: types.NamespacedName{Namespace: s.Namespace, Name: s.Name}})
			}
		}
		return out
	}
}

func approvalToOperation(_ context.Context, obj client.Object) []reconcile.Request {
	a := obj.(*dv1.Approval)
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: a.Namespace, Name: a.Spec.Operation}}}
}

// operationToStage wakes the Stage an operation acts on; an environment
// operation has none, and wakes the environment pass instead (environmentToPass).
func operationToStage(_ context.Context, obj client.Object) []reconcile.Request {
	o := obj.(*dv1.Operation)
	if o.Spec.Environment != "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: o.Namespace, Name: o.Spec.Stage}}}
}

// environmentToPass wakes the installation-wide environment pass for an
// environment operation, so a concluded one lets the next be raised.
func environmentToPass(ctx context.Context, obj client.Object) []reconcile.Request {
	if obj.(*dv1.Operation).Spec.Environment == "" {
		return nil
	}
	return onePass(ctx, obj)
}

// registryFor returns a registry client for the apply repository, reaching it
// over plain HTTP when the OCIRepository says so.
func (c Cluster) registryFor(a *source) delivery.Registry {
	if a.insecure {
		return c.Registry(a.host())
	}
	return c.Registry()
}

// ServiceAccountUser is the apiserver username of a service account.
func ServiceAccountUser(namespace, name string) string {
	return "system:serviceaccount:" + namespace + ":" + name
}

// SplitList splits a comma-separated flag value, dropping blanks.
func SplitList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// LoadClassPolicy reads the ClassPolicy the chart's delivery section publishes, mounted
// from its ConfigMap, and makes controllerUser its own; an empty path keeps
// the defaults. The promoter runs with exactly what clients read.
func LoadClassPolicy(path, controllerUser string) (delivery.ClassPolicy, error) {
	p := delivery.DefaultClassPolicy()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return delivery.ClassPolicy{}, err
		}
		if p, err = delivery.ParseClassPolicy(b); err != nil {
			return delivery.ClassPolicy{}, err
		}
	}
	p.ControllerUser = controllerUser
	return p, nil
}

// BindAllowed registers --allowed-domains, --allowed-issuers,
// --allowed-identity-providers and --allowed-models on fs, each a
// comma-separated list of names written into *lists. *lists stays nil until
// one is given: no list read, which checks nothing and passes nothing.
// Given, an empty value allows nothing (the chart passes all four under
// profile platform).
func BindAllowed(fs *flag.FlagSet, lists **validation.AllowedLists) {
	for _, f := range []struct {
		name, what string
		field      func(*validation.AllowedLists) *[]string
	}{
		{"allowed-domains", "DNS names a host must equal or sit under",
			func(l *validation.AllowedLists) *[]string { return &l.Domains }},
		{"allowed-issuers", "certificate issuer names",
			func(l *validation.AllowedLists) *[]string { return &l.Issuers }},
		{"allowed-identity-providers", "identity provider names",
			func(l *validation.AllowedLists) *[]string { return &l.IdentityProviders }},
		{"allowed-models", "model classes",
			func(l *validation.AllowedLists) *[]string { return &l.Models }},
	} {
		fs.Func(f.name, "Comma-separated installation list of "+f.what+" (platform.allowed): an offering field "+
			"closed against it takes only these; empty allows nothing, and leaving all four out checks nothing.",
			func(v string) error {
				if *lists == nil {
					*lists = &validation.AllowedLists{Domains: []string{}, Issuers: []string{}, IdentityProviders: []string{}, Models: []string{}}
				}
				*f.field(*lists) = append([]string{}, SplitList(v)...)
				return nil
			})
	}
}
