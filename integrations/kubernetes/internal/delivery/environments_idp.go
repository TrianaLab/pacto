/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
)

// The kinds of the objects other than Stages Pacto creates from the
// installation ladder, as the private state records them.
const (
	kindNamespace      = "Namespace"
	kindServiceAccount = "ServiceAccount"
	kindRoleBinding    = "RoleBinding"
	kindSecret         = "Secret"
)

// trustedRootKey is the key Flux reads a trusted root from.
const trustedRootKey = "trusted_root.json"

// fluxKinds are the Flux objects Pacto creates for a service no applier runs.
var fluxKinds = []string{delivery.ApplierFlux, "Kustomization", delivery.ApplierHelmRelease}

// unmanaged reports whether m says no applier runs the service's workload:
// none was found, or it has no manager.
func unmanaged(m workloadmanager.Manager) bool {
	return m.Name == "" || m.Name == workloadmanager.None
}

// deployArtifact is the deploy artifact of the accepted contract c, whose
// bundle carries the record rec: the artifact its publish.deploy names (zero
// when none of its artifacts has that name), else, for a contract that
// declares no publish section, the one its derived section published, which
// rec names. False when it publishes no deploy artifact.
func deployArtifact(c *contract.Contract, rec *contract.InferredRecord) (contract.PublishArtifact, bool) {
	if c.Publish == nil {
		return rec.DerivedDeploy()
	}
	i := slices.IndexFunc(c.Publish.Artifacts, func(a contract.PublishArtifact) bool { return a.Name == c.Publish.Deploy })
	if i < 0 {
		return contract.PublishArtifact{}, c.Publish.Deploy != ""
	}
	return c.Publish.Artifacts[i], true
}

// deployInput is what the Flux objects of service would apply: the
// manifests or chart artifact a, verified against the keyless identity its
// accepted version was signed by. Nil when a is neither or the version
// carries no keyless identity.
func deployInput(service string, a contract.PublishArtifact, id *delivery.PublisherIdentity) *delivery.FluxApplierInput {
	if id == nil || id.Issuer == "" || id.Subject == "" || (a.Type != contract.ArtifactManifests && a.Type != contract.ArtifactChart) {
		return nil
	}
	return &delivery.FluxApplierInput{Service: service, URL: a.Ref, Chart: a.Type == contract.ArtifactChart, Publisher: *id}
}

// ensureNamespace makes sure the namespace p names exists, with the
// objects the platform map's limits of environment give it, or says why the
// environment waits. With delivery.environments.createNamespaces a declared
// or observed placement gets its namespace at once; any other only once a
// person's ladder record bound it among the candidates (pacto delivery
// ladder confirm --create-namespaces). Until then it is a candidate, listed
// only in PlacementsConfigMap. Outside profile platform nothing could apply in a
// namespace Pacto created, so it creates none.
func (r *EnvironmentReconciler) ensureNamespace(ctx context.Context, st *placementState, svc delivery.ServiceRef, environment string, p *delivery.Placement) string {
	ns := p.Namespace
	switch {
	case st.namespaces[ns] || !r.CreateNamespaces || !r.CreateAppliers:
		return "" // finishPlacement refused a missing one without createNamespaces; applierOf says none applies
	case p.Confirm && !slices.Contains(st.state.AllowedNamespaces, ns):
		st.candidates[ns] = true
		return "waiting: confirm namespace " + ns + " with pacto delivery ladder confirm --create-namespaces or create it"
	}
	limits := r.limitObjects(st, environment, ns)
	n := &corev1.Namespace{}
	n.SetName(ns)
	n.SetLabels(map[string]string{delivery.ManagedLabel: delivery.ManagedBy})
	n.SetAnnotations(map[string]string{delivery.KeepAnnotation: "true"})
	if len(limits) > 0 { // the environment's namespace labels and node selector
		meta := limits[0]["metadata"].(map[string]any)
		for k, v := range meta["labels"].(map[string]any) {
			n.Labels[k] = v.(string)
		}
		if a, ok := meta["annotations"].(map[string]any); ok {
			for k, v := range a {
				n.Annotations[k] = v.(string)
			}
		}
		limits = limits[1:]
	}
	if why := r.createOwned(ctx, &st.state, n, kindNamespace, svc, environment); why != "" {
		return why
	}
	st.namespaces[ns] = true
	for _, o := range limits {
		if why := r.createOwned(ctx, &st.state, &unstructured.Unstructured{Object: o}, o["kind"].(string), svc, environment); why != "" {
			return why
		}
	}
	return ""
}

// limitObjects are the objects the platform map's limits of environment
// give namespace ns, the namespace first: its quota, limit range and
// default deny, created with the namespace under profile platform. None
// without a map or limits for environment.
func (r *EnvironmentReconciler) limitObjects(st *placementState, environment, ns string) []block.Object {
	if st.platform == nil || !slices.ContainsFunc(st.platform.Environments, func(e block.MapEnvironment) bool { return e.Name == environment && e.Limits != nil }) {
		return nil
	}
	return block.EnvironmentObjects(environment, *st.platform, block.Placement{Environment: environment, Target: block.PlacementTarget{Namespace: ns}})
}

// ensureAppliers creates, under profile platform, the suspended Flux objects of
// e, an environment of svc no applier runs, and its deployer identity once
// its placement is declared or a person confirmed it. It returns the
// ApplyRef of the Stage, or why there is none.
func (r *EnvironmentReconciler) ensureAppliers(ctx context.Context, st *placementState, svc delivery.ServiceRef, e placedEnv, name string) (delivery.ApplyRef, string) {
	p := e.row.Placement
	if e.deploy == nil {
		return delivery.ApplyRef{}, "nothing applies " + svc.Name + " in " + p.Namespace + " yet, and its accepted version names no manifests or chart " +
			"in publish.deploy signed by a keyless publisher identity, so Pacto creates no Flux objects for it"
	}
	in := *e.deploy
	in.Environment, in.Namespace = e.row.Environment, p.Namespace
	host, _, _ := strings.Cut(delivery.RepoFromURL(in.URL), "/")
	in.Insecure = slices.Contains(r.RecordOptions.Insecure, host)
	if len(r.TrustedRoot) > 0 {
		in.TrustedRootSecret = delivery.TrustedRootSecretName
	}
	objs := delivery.FluxApplierObjects(in)
	if why := r.Cluster.unserved(objs); why != "" {
		return delivery.ApplyRef{}, why
	}
	if !p.Confirm || st.state.confirmed(p.Namespace, name) {
		if why := r.ensureDeployer(ctx, &st.state, svc, p.Namespace); why != "" {
			return delivery.ApplyRef{}, why
		}
	}
	if len(r.TrustedRoot) > 0 {
		if why := r.ensureTrustedRoot(ctx, &st.state, p.Namespace); why != "" {
			return delivery.ApplyRef{}, why
		}
	}
	for _, o := range objs {
		if why := r.createOwned(ctx, &st.state, &unstructured.Unstructured{Object: o}, o["kind"].(string), svc, e.row.Environment); why != "" {
			return delivery.ApplyRef{}, why
		}
	}
	if in.Chart {
		return delivery.ApplyRef{Kind: delivery.ApplierHelmRelease, Name: name}, ""
	}
	return delivery.ApplyRef{Kind: delivery.ApplierFlux, Name: name}, ""
}

// ensureDeployer creates the deployer identity of svc in ns: the account
// its Flux objects apply as and its RoleBinding to DeployerRole.
func (r *EnvironmentReconciler) ensureDeployer(ctx context.Context, s *managedState, svc delivery.ServiceRef, ns string) string {
	for _, o := range delivery.DeployerObjects(svc.Name, ns, r.DeployerRole) {
		if why := r.createOwned(ctx, s, &unstructured.Unstructured{Object: o}, o["kind"].(string), svc, ""); why != "" {
			return why
		}
	}
	return ""
}

// ensureTrustedRoot makes sure the Secret delivery.TrustedRootSecretName in
// ns holds TrustedRoot: created when missing and recorded with no service
// (every pointer in ns shares it), patched back when one Pacto created
// drifted (a rotated root, or a tampered one), and never touched when one
// Pacto did not create exists: then it says why, and no pointer is created.
// Only a namespace the chart grants the promoter a Role in
// (delivery.publishers.trustedRootNamespaces) holds one: no ClusterRole
// names Secrets.
func (r *EnvironmentReconciler) ensureTrustedRoot(ctx context.Context, s *managedState, ns string) string {
	what := kindSecret + " " + delivery.TrustedRootSecretName + " in " + ns
	cur := &corev1.Secret{}
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: ns, Name: delivery.TrustedRootSecretName}, cur)
	switch {
	case apierrors.IsNotFound(err):
		return r.createOwned(ctx, s, &unstructured.Unstructured{Object: delivery.TrustedRootObject(ns, r.TrustedRoot)},
			kindSecret, delivery.ServiceRef{}, "")
	case apierrors.IsForbidden(err):
		return "the promoter may not read the " + what + ": add " + ns + " to delivery.publishers.trustedRootNamespaces"
	case err != nil:
		return "the " + what + " could not be read: " + err.Error()
	case !s.owns(cur.UID):
		return "a " + what + " not created by Pacto exists"
	case bytes.Equal(cur.Data[trustedRootKey], r.TrustedRoot):
		return ""
	}
	if err := mergePatch(ctx, r.Client, cur, map[string]any{"data": map[string]any{trustedRootKey: r.TrustedRoot}}); err != nil {
		return "the " + what + " could not be updated: " + err.Error()
	}
	return ""
}

// syncTrustedRoot runs on every pass, whatever applies each workload now:
// ensureAppliers no longer visits a pointer once its Kustomization applied
// the workload. With a root, the Secret of each namespace holding a pointer
// Pacto created holds it and each such pointer that still verifies names it.
// Without one, the pointers drop the fixed Secret and the Secrets Pacto
// recorded are deleted, so removing the root removes it everywhere; a
// namespace where a pointer could not drop it keeps its Secret, so no
// pointer names a Secret that is gone. What fails goes to missed and is
// retried on the next pass.
func (r *EnvironmentReconciler) syncTrustedRoot(ctx context.Context, st *placementState) {
	if !r.CreateAppliers {
		return
	}
	byNS := map[string][]managedObject{}
	stillNamed := map[string]bool{}
	for _, o := range st.state.Objects {
		if o.Kind == delivery.ApplierFlux {
			byNS[o.Namespace] = append(byNS[o.Namespace], o)
		}
	}
	for _, ns := range slices.Sorted(maps.Keys(byNS)) {
		if len(r.TrustedRoot) > 0 {
			if why := r.ensureTrustedRoot(ctx, &st.state, ns); why != "" {
				st.missed = append(st.missed, why)
				continue
			}
		}
		for _, o := range byNS[ns] {
			if why := r.syncRootRef(ctx, o); why != "" {
				st.missed = append(st.missed, why)
				stillNamed[ns] = true
			}
		}
	}
	if len(r.TrustedRoot) == 0 {
		r.dropTrustedRoots(ctx, st, stillNamed)
	}
}

// dropTrustedRoots deletes every trusted root Secret the state records, once
// no root is configured, and forgets the ones gone. It keeps the Secret of
// each namespace in keep, where a pointer may still name it.
func (r *EnvironmentReconciler) dropTrustedRoots(ctx context.Context, st *placementState, keep map[string]bool) {
	for _, o := range slices.Clone(st.state.Objects) {
		if o.Kind != kindSecret || o.Name != delivery.TrustedRootSecretName || keep[o.Namespace] {
			continue
		}
		if err := r.deleteOwned(ctx, o); err != nil {
			st.missed = append(st.missed, "the "+kindSecret+" "+o.Name+" in "+o.Namespace+" could not be deleted: "+err.Error())
			continue
		}
		st.state.drop(o)
	}
}

// syncRootRef sets exactly spec.verify.trustedRootSecretRef on o, a pointer
// Pacto created: to the fixed Secret when a root is configured and the
// pointer names none, or clears it when none is and the pointer names the
// fixed Secret. A reference break-glass set to another Secret is left as it
// is. A pointer with no spec.verify had it removed by break-glass, the only
// one admission lets change it: that is final, Pacto never verifies it
// again (a patch would recreate verify with the CRD default provider).
// ponytail: one read of each pointer per pass; fold it into the pass's
// reads if the apiserver load ever matters.
func (r *EnvironmentReconciler) syncRootRef(ctx context.Context, o managedObject) string {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCIRepository)
	what := o.Kind + " " + o.Name + " in " + o.Namespace
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u)
	switch {
	case apierrors.IsNotFound(err):
		return "" // gone: retirement forgets it
	case err != nil:
		return "the " + what + " could not be read: " + err.Error()
	case u.GetUID() != o.UID:
		return "" // not the one Pacto created: never touched
	}
	verify, _, _ := unstructured.NestedMap(u.Object, "spec", "verify")
	have, _, _ := unstructured.NestedString(verify, "trustedRootSecretRef", "name")
	var ref any // JSON null drops the key
	switch {
	case verify == nil:
		return ""
	case len(r.TrustedRoot) > 0 && have == "":
		ref = map[string]any{"name": delivery.TrustedRootSecretName}
	case len(r.TrustedRoot) > 0 || have != delivery.TrustedRootSecretName:
		return ""
	}
	if err := mergePatch(ctx, r.Client, u, map[string]any{"spec": map[string]any{"verify": map[string]any{"trustedRootSecretRef": ref}}}); err != nil {
		return "the " + what + " could not be updated: " + err.Error()
	}
	return ""
}

// createOwned creates o, of kind, and records its UID in s, unless it
// exists: one s records is Pacto's and is left as it is, any other was not
// created by Pacto and is never touched. It says why o is not there.
// ponytail: an object created whose state write then fails reads as not
// created by Pacto from the next pass: Pacto stops acting on it, never the
// other way round.
func (r *EnvironmentReconciler) createOwned(ctx context.Context, s *managedState, o client.Object, kind string, svc delivery.ServiceRef, environment string) string {
	what := kind + " " + o.GetName()
	if o.GetNamespace() != "" {
		what += " in " + o.GetNamespace()
	}
	cur := o.DeepCopyObject().(client.Object)
	err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(o), cur)
	switch {
	case err == nil && s.owns(cur.GetUID()):
		return ""
	case err == nil:
		return "a " + what + " not created by Pacto exists"
	case !apierrors.IsNotFound(err):
		return "the " + what + " could not be read: " + err.Error()
	case len(s.Objects) >= maxManagedObjects:
		return fmt.Sprintf("Pacto keeps at most %d objects it created; it creates no more", maxManagedObjects)
	}
	labels := pactoLabels(svc, environment)
	maps.Copy(labels, o.GetLabels())
	o.SetLabels(labels)
	if err := r.Client.Create(ctx, o); err != nil {
		return "the " + what + " could not be created: " + err.Error()
	}
	s.Objects = append(s.Objects, managedObject{Kind: kind, Namespace: o.GetNamespace(), Name: o.GetName(), UID: o.GetUID(),
		Service: svc.Name, Domain: svc.Domain, Environment: environment})
	return ""
}

// pactoLabels are the labels of the labelling contract on an object the
// promoter creates for svc in environment: managed by Pacto, of the service
// block, its service and its environment. An object every service shares
// (a trusted root) names no service, and one every environment shares no
// environment.
// ponytail: no block-version label: a pointer moves from version to version
// with each promote, so the version is the digest the Stage shows.
func pactoLabels(svc delivery.ServiceRef, environment string) map[string]string {
	out := map[string]string{block.LabelManagedBy: block.ManagedBy}
	if svc.Name != "" {
		out[block.LabelBlock], out[block.LabelService] = svc.Name, svc.Name
	}
	if environment != "" {
		out[block.LabelEnvironment] = environment
	}
	return out
}

// confirmPlacement runs on every reconcile of a running operation of a
// managed Stage once its digest is written, before the applier is asked
// whether it applied it. For a Stage whose Flux objects Pacto created and
// still holds suspended, it confirms the placement with the operation's
// counted approval (ApprovalRecord.By: an approval the promoter did not
// count never reaches it), creates the deployer identity, unsuspends the
// objects whose UIDs the private state records and records the confirmation
// there, then shows it on the Stage. A placement that needs a person and has
// no counted approval unsuspends nothing: the operation waits, and runs out
// of time. A declared placement needs no person. Nothing is read from an
// annotation.
func (r *EnvironmentReconciler) confirmPlacement(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) error {
	if r == nil || r.Off || stage.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s, rows, err := r.readPrivate(ctx)
	if err != nil {
		return err
	}
	appliers := s.fluxObjects(stage.Namespace, stage.Name)
	if !s.owns(stage.UID) || len(appliers) == 0 || s.confirmed(stage.Namespace, stage.Name) {
		return nil
	}
	by := ""
	if n := len(op.Status.Approvals); n > 0 && op.Status.Approvals[n-1].Decision != delivery.Reject {
		by = op.Status.Approvals[n-1].By
	}
	i := slices.IndexFunc(rows, func(row delivery.PlacementRow) bool { return row.Stage == stage.Namespace+"/"+stage.Name })
	switch {
	case unsettled(rows, i):
		return errors.New("the placement of Stage " + stage.Name + " is not known: nothing it applies through is unsuspended")
	case rows[i].Placement.Confirm && (by == "" || !strings.HasPrefix(op.Spec.Reason, delivery.PlacementQuestion(stage.Spec.Service.Name, *rows[i].Placement))):
		// Only an approval of a promote that asked this very placement
		// confirms it: one that did not name it, or named another, never does.
		return errors.New(delivery.PlacementQuestion(stage.Spec.Service.Name, *rows[i].Placement) +
			" A person's approval of a promote that asks it confirms it: until then nothing it applies through is unsuspended")
	case by == "":
		by = op.Spec.Actor.User
	}
	err = r.unlock(ctx, &s, stage, appliers)
	if err == nil {
		s.Confirmations = append(s.Confirmations, placementConfirmation{Stage: stage.UID, Operation: op.Name, By: by, At: r.Now().UTC().Format(time.RFC3339)})
	}
	// The deployer objects it created are recorded whatever else failed.
	if err := errors.Join(err, r.writeState(ctx, s)); err != nil {
		return err
	}
	return mergePatch(ctx, r.Client, stage, map[string]any{"metadata": map[string]any{"annotations": map[string]string{delivery.PlacementConfirmedByAnnotation: by}}})
}

// wireConnections sets the patches of the Kustomization Pacto created for
// the managed Stage to the connection patch of the revision a, its applier,
// now points at: none when that revision gives no Secret, and an error,
// leaving the patches as they are, when Pacto cannot read the Secrets it
// gives or its workload's containers, or the workload has several and none
// named like the service. A failed read never removes a patch. A write also
// sets its commonMetadata to the Stage's environment label, as it does on a
// HelmRelease Pacto created, which takes no connection patch.
// Only a Kustomization whose UID the private state records is written, so a
// hand-written one is never touched, and outside platform mode Pacto created
// none: there the plan prints the patch instead.
func (r *EnvironmentReconciler) wireConnections(ctx context.Context, stage *dv1.Stage, a applier) error {
	if r == nil || r.Off || stage.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s, _, err := r.readPrivate(ctx)
	if err != nil {
		return err
	}
	for _, o := range s.fluxObjects(stage.Namespace, stage.Name) {
		if o.Kind == delivery.ApplierFlux {
			continue
		}
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(fluxGVK(o.Kind))
		if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u); err != nil || u.GetUID() != o.UID {
			return fmt.Errorf("the %s %s in %s Pacto created could not be read as created: %v", o.Kind, o.Name, o.Namespace, err)
		}
		if o.Kind == delivery.ApplierHelmRelease {
			// A chart takes no connection patch: only the environment label is written.
			if err := r.stampEnvironment(ctx, u, stage.Spec.Environment); err != nil {
				return err
			}
			continue
		}
		patch, refused := r.Cluster.connectionPatch(ctx, a, stage.Namespace, stage.Spec)
		if refused != nil {
			return refused
		}
		cur, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "patches")
		env, _, _ := unstructured.NestedString(u.Object, "spec", "commonMetadata", "labels", delivery.EnvironmentLabel)
		if env == stage.Spec.Environment && (onlyPatch(u, patch) || patch == nil && empty(cur)) {
			continue
		}
		var patches any
		if patch != nil {
			patches = []any{patch}
		}
		// A Kustomization created before Pacto stamped the environment gets it here.
		spec := map[string]any{"patches": patches, "commonMetadata": delivery.EnvironmentMetadata(stage.Spec.Environment)}
		if err := mergePatch(ctx, r.Client, u, map[string]any{"spec": spec}); err != nil {
			return err
		}
	}
	return nil
}

// stampEnvironment sets the commonMetadata of u, a HelmRelease Pacto created,
// to the environment label, unless it already names env.
func (r *EnvironmentReconciler) stampEnvironment(ctx context.Context, u *unstructured.Unstructured, env string) error {
	if cur, _, _ := unstructured.NestedString(u.Object, "spec", "commonMetadata", "labels", delivery.EnvironmentLabel); cur == env {
		return nil
	}
	return mergePatch(ctx, r.Client, u, map[string]any{"spec": map[string]any{"commonMetadata": delivery.EnvironmentMetadata(env)}})
}

// unlock creates the deployer identity of the managed Stage's service and
// unsuspends appliers, the Flux objects Pacto created for it.
func (r *EnvironmentReconciler) unlock(ctx context.Context, s *managedState, stage *dv1.Stage, appliers []managedObject) error {
	if why := r.ensureDeployer(ctx, s, stage.Spec.Service, stage.Namespace); why != "" {
		return errors.New(why)
	}
	for _, o := range appliers {
		if err := r.unsuspend(ctx, o); err != nil {
			return err
		}
	}
	return nil
}

// fluxObjects are the Flux objects the state records Pacto created for the
// managed Stage ns/name.
func (s managedState) fluxObjects(ns, name string) []managedObject {
	var out []managedObject
	for _, o := range s.Objects {
		if o.Namespace == ns && o.Name == name && slices.Contains(fluxKinds, o.Kind) {
			out = append(out, o)
		}
	}
	return out
}

// unsuspend sets spec.suspend false on o, the Flux object Pacto created,
// when the object of that name is still the one it created.
func (r *EnvironmentReconciler) unsuspend(ctx context.Context, o managedObject) error {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(fluxGVK(o.Kind))
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u); err != nil {
		return fmt.Errorf("reading %s %s: %w", o.Kind, o.Name, err)
	}
	if u.GetUID() != o.UID {
		return fmt.Errorf("%s %s in %s is not the one Pacto created: it is left suspended", o.Kind, o.Name, o.Namespace)
	}
	return mergePatch(ctx, r.Client, u, map[string]any{"spec": map[string]any{"suspend": false}})
}

// fluxGVK is the kind of a Flux object Pacto creates.
func fluxGVK(kind string) schema.GroupVersionKind {
	switch kind {
	case "Kustomization":
		return gvkKustomization.GroupVersion().WithKind(kind)
	case delivery.ApplierHelmRelease:
		return gvkHelmRelease
	}
	return gvkOCIRepository
}

// writeState merge-patches the private state alone into
// PlacementsConfigMap, which the pass wrote before.
func (r *EnvironmentReconciler) writeState(ctx context.Context, s managedState) error {
	cm := &corev1.ConfigMap{}
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: delivery.PlacementsConfigMap}, cm); err != nil {
		return err
	}
	b, _ := json.Marshal(s) // ponytail: plain strings: Marshal cannot fail
	patch := client.MergeFrom(cm.DeepCopy())
	cm.Data[stateKey] = string(b)
	return r.Client.Patch(ctx, cm, patch)
}

// question is the placement sentence a promote or trust question of the
// managed Stage starts with while its placement waits for a person, "" when
// it does not: the Stage is not one the private state records, its
// placement needs no person or one confirmed it. A private state that cannot
// be read is an error, so no question is raised without the sentence.
func (r *EnvironmentReconciler) question(ctx context.Context, stage *dv1.Stage) (string, error) {
	if r == nil || r.Off || stage.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		return "", nil
	}
	s, rows, err := r.readPrivate(ctx)
	if err != nil {
		return "", fmt.Errorf("whether the placement of Stage %s waits for a person could not be read: %w", stage.Name, err)
	}
	if !s.owns(stage.UID) || s.confirmed(stage.Namespace, stage.Name) {
		return "", nil
	}
	i := slices.IndexFunc(rows, func(row delivery.PlacementRow) bool { return row.Stage == stage.Namespace+"/"+stage.Name })
	if unsettled(rows, i) && len(s.fluxObjects(stage.Namespace, stage.Name)) > 0 {
		// A pass that could not read every source reads the placement
		// unknown for a while: a question raised then would lack the
		// sentence a later pass asks for, and its approval would confirm
		// nothing. The reconcile fails and is retried.
		return "", errors.New("the placement of Stage " + stage.Name + " is not known yet, so no question is raised without it")
	}
	if i < 0 || rows[i].Placement == nil || !rows[i].Placement.Confirm {
		return "", nil
	}
	return delivery.PlacementQuestion(stage.Spec.Service.Name, *rows[i].Placement), nil
}

// unsettled reports whether row i of rows places nothing yet: no row, no
// placement or one that reads unknown.
func unsettled(rows []delivery.PlacementRow, i int) bool {
	return i < 0 || rows[i].Placement == nil || rows[i].Placement.Provenance == delivery.PlacementUnknown
}
