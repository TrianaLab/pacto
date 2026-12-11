/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package settings reconciles the installation's signed settings
// declaration into the operator's own config: the newest declaration in
// <registry>/pacto-settings that verifies, written to the <deployment>-settings
// ConfigMap, with the operator Deployment rolled when a key the settings
// schema marks x-pacto-restart changed. A declaration that does not verify
// or changes a sensitive key no person signed is never applied: the last
// good one stays and the ConfigMap says why. A release a GitOps tool applies
// takes its settings the same way (OCIOps): the declaration in OCI wins, and
// the tool reads the chart keys from OCI, never from Git: Flux watches the
// ConfigMap through a HelmRelease's valuesFrom, and Argo CD reads the values
// the reconciler pushes to <registry>/pacto-settings-values, so a published
// change reaches the release with no helm upgrade.
package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/v4/pkg/block"
	core "github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
)

// The ConfigMap's keys and the Deployment's pod template annotation.
const (
	// ValuesKey holds the applied values document.
	ValuesKey = "values.yaml"
	// DigestAnnotation names the applied declaration on the ConfigMap, and
	// on the pod template the declaration the pods last rolled for.
	DigestAnnotation = "pacto.trianalab.io/settings-digest"
	// StateAnnotation says what the newest declaration did: applied, or
	// why it was not and which one stays.
	StateAnnotation = "pacto.trianalab.io/settings-state"
	// TagAnnotation names the settings-<n> tag the applied declaration was
	// signed for: a declaration of a lower n is never applied after it, so
	// deleting the newer tags rolls nothing back (sec-c p12 F1).
	TagAnnotation = "pacto.trianalab.io/settings-tag"
	// ValuesAnnotation names the declaration whose values were pushed to the
	// values repository a GitOps tool reads.
	ValuesAnnotation = "pacto.trianalab.io/settings-values"
	// FluxWatchLabel makes Flux's helm-controller reconcile a HelmRelease
	// whose valuesFrom names the ConfigMap as soon as it changes.
	FluxWatchLabel = "reconcile.fluxcd.io/watch"
	// FieldManager owns the ConfigMap.
	FieldManager = "pacto-settings"
	interval     = time.Minute
)

// Reconciler applies the newest verified settings declaration. Reader must
// be uncached: it adds no informer to the manager.
type Reconciler struct {
	Reader client.Reader
	Writer client.Client
	// Namespace and Deployment name the operator Deployment, which owns the
	// <Deployment>-settings ConfigMap.
	Namespace, Deployment string
	// Newest reads the newest declaration: its bundle and manifest digest,
	// "" when none is published.
	Newest func(context.Context) ([]byte, string, error)
	// Policy is the approver signers a declaration must verify under; nil
	// verifies none.
	Policy func(context.Context) (core.ClassPolicy, error)
	// PushValues, when set, pushes an applied values document to the values
	// repository a GitOps tool reads, and answers its digest.
	PushValues func(context.Context, []byte) (string, error)
	// Registry is the installation's registry, named in the command that
	// adopts Pacto's own release; Level the write level the operator runs
	// at (--profile), which a declared profile is reconciled against.
	Registry, Level string
}

// Start implements manager.Runnable. Runnables default to leader election,
// so only the leader writes.
func (r *Reconciler) Start(ctx context.Context) error {
	return component.Run(ctx, "settings", true, interval, r.Sync)
}

// configMap is the name of the ConfigMap the settings are applied to.
func (r *Reconciler) configMap() string { return r.Deployment + "-settings" }

// Sync applies the newest declaration once. A read or write failure is a
// state on the ConfigMap or a log line: settings never stop the operator.
func (r *Reconciler) Sync(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("settings")
	cm := &corev1.ConfigMap{}
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.configMap()}, cm); err != nil && !apierrors.IsNotFound(err) {
		log.Info("The settings wait to read what they applied before", "configMap", r.configMap(), "error", err.Error())
		return nil
	}
	deploy := &appsv1.Deployment{}
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.Deployment}, deploy); err != nil {
		log.Info("The settings wait for the operator Deployment", "deployment", r.Deployment, "error", err.Error())
		return nil
	}
	applied := cm.Annotations[DigestAnnotation]
	keep := "; keeping " + cmp.Or(applied, "the chart's values")
	bundle, digest, err := r.Newest(ctx)
	switch {
	case err != nil:
		r.write(ctx, deploy, cm, "unknown: the newest settings declaration could not be read ("+err.Error()+")"+keep)
		return nil
	case digest == "" && applied == "":
		r.write(ctx, deploy, cm, r.proposal(deploy))
		return nil
	case digest == "" || digest == applied:
		r.publish(ctx, deploy, cm)
		return nil
	}
	var was map[string]any
	_ = yaml.Unmarshal([]byte(cm.Data[ValuesKey]), &was) // only this reconciler writes it
	values, tag, changed, why := r.open(ctx, bundle, was)
	why = cmp.Or(why, older(tag, cm.Annotations[TagAnnotation]))
	if why != "" {
		r.write(ctx, deploy, cm, "refused "+digest+": "+why+keep)
		return nil
	}
	doc, _ := yaml.Marshal(values) // decoded values always marshal
	cm.Data = map[string]string{ValuesKey: string(doc)}
	cm.Annotations = map[string]string{DigestAnnotation: digest, TagAnnotation: tag}
	if !r.write(ctx, deploy, cm, "applied "+digest+r.pending(deploy, values)) {
		return nil
	}
	r.publish(ctx, deploy, cm)
	if restart := block.Covered(block.RestartKeys(block.DocumentOf(block.KindSettings)), changed); len(restart) > 0 {
		patch := fmt.Appendf(nil, `{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`, DigestAnnotation, digest)
		if err := r.Writer.Patch(ctx, deploy, client.RawPatch(types.MergePatchType, patch)); err != nil {
			log.Error(err, "Rolling the operator for its settings failed", "keys", restart)
		}
	}
	return nil
}

// open verifies bundle under the approver signers, as an approver the
// policy names, and decodes its values: the tag it was signed for, the keys
// they change against was, or why the declaration is not applied. An agent's declaration (signed by
// the approver it acts for) never changes a sensitive key.
func (r *Reconciler) open(ctx context.Context, bundle []byte, was map[string]any) (map[string]any, string, []string, string) {
	var policy core.ClassPolicy
	var err error
	if r.Policy != nil {
		policy, err = r.Policy(ctx)
	}
	if err == nil && len(policy.Signers) == 0 {
		err = errors.New("no approver signer is configured")
	}
	if err != nil {
		return nil, "", nil, "the approver signers could not be read: " + err.Error()
	}
	d, err := Verified(bundle, "", policy)
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	if err != nil {
		return nil, "", nil, "it does not verify: " + err.Error()
	}
	changed := block.ChangedKeys(was, values)
	if needs := block.Covered(block.SensitiveKeys(block.DocumentOf(block.KindSettings)), changed); len(needs) > 0 && d.Agent {
		return nil, "", nil, string(refusal.SettingNeedsPerson) + ": only a person changes " + strings.Join(needs, ", ") + ", and an agent published it on behalf of " + cmp.Or(d.OnBehalfOf, "nobody")
	}
	return values, d.Tag, changed, ""
}

// Verified opens bundle as the declaration of kind ("" for the settings)
// once a signer of policy signed it as an approver the policy names.
func Verified(bundle []byte, kind string, policy core.ClassPolicy) (core.SettingsDeclaration, error) {
	var who core.PublisherIdentity
	d, err := core.OpenDeclaration(bundle, kind, func(b []byte) error {
		var errs []error
		for _, s := range policy.Signers {
			id, _, err := signing.VerifyPerson(b, s.Issuer, s.TrustedRoot)
			if err == nil {
				who = id
				return nil
			}
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	})
	var source core.ClassSource
	if err == nil {
		_, source, err = core.ApproverIdentity(who.Issuer, who.Subject, policy)
	}
	if err == nil && source != core.ClassByUser {
		err = errors.New(who.Subject + " is no approver the policy names")
	}
	return d, err
}

// older is why the declaration signed for tag is not applied after the one
// signed for applied: its sequence is not higher, "" when it is or nothing
// was applied yet.
func older(tag, applied string) string {
	if applied == "" || core.TagSeq(tag) > core.TagSeq(applied) {
		return ""
	}
	return string(refusal.DeclarationReplayed) + ": " + tag + " is not newer than the applied " + applied + ": a rollback publishes the old values again at a higher number"
}

// chartRef is the chart a person upgrades Pacto's release from.
const chartRef = "oci://ghcr.io/trianalab/charts/pacto-operator"

// proposal is what the operator says on first start, before any settings
// declaration is published: it adopts its own release only through a
// person, since the values it reads are inferred and an inferred
// declaration never clears the settings gate. A release a GitOps tool
// applies is adopted the same way.
func (r *Reconciler) proposal(deploy *appsv1.Deployment) string {
	return "proposed: no settings declaration is published, so Pacto does not manage its own release yet" + gitopsOwned(deploy) +
		". A person adopts the values it runs with by publishing them: pacto block publish settings --detected k8s:" + r.Namespace + "/" + r.Deployment +
		" --registry " + cmp.Or(r.Registry, "<registry>")
}

// publish pushes the applied values to the values repository once per
// applied declaration and records which on the ConfigMap; a failed push is
// logged and tried again on the next pass.
func (r *Reconciler) publish(ctx context.Context, deploy *appsv1.Deployment, cm *corev1.ConfigMap) {
	applied := cm.Annotations[DigestAnnotation]
	if r.PushValues == nil || applied == "" || cm.Annotations[ValuesAnnotation] == applied {
		return
	}
	if _, err := r.PushValues(ctx, []byte(cm.Data[ValuesKey])); err != nil {
		logf.FromContext(ctx).WithName("settings").Error(err, "Pushing the applied settings values failed", "declaration", applied)
		return
	}
	cm.Annotations[ValuesAnnotation] = applied
	r.apply(ctx, deploy, cm, cm.Annotations[StateAnnotation])
}

// pending is, appended to an applied state, what the declaration still
// needs from whoever applies Pacto's release: how a GitOps tool reads it,
// else the write level a person raises or lowers with helm.
func (r *Reconciler) pending(deploy *appsv1.Deployment, values map[string]any) string {
	if m, ok := gitopsManager(deploy); ok {
		return "; " + m.Product + " applies Pacto's release: " +
			core.SettingsGitOpsPath(m.Product, r.Namespace, r.Deployment, oci.InstallationRepository(cmp.Or(r.Registry, "<registry>"), oci.SettingsValuesRepository))
	}
	return r.levelPending(deploy, values)
}

// levelPending is, appended to an applied state, the write level the
// declaration sets when the operator runs at another: the chart renders
// each level's RBAC and the operator holds no bind or escalate, so the
// person runs the upgrade that grants a raise, and runs a lowering's after
// what Pacto managed was handed over (the plan refused it until then), so
// RBAC shrinks after the handover. "" when the levels agree.
func (r *Reconciler) levelPending(deploy *appsv1.Deployment, values map[string]any) string {
	want, _ := values["profile"].(string)
	want = cmp.Or(want, "govern")
	if r.Level == "" || want == r.Level {
		return ""
	}
	release := cmp.Or(deploy.Annotations["meta.helm.sh/release-name"], deploy.Name)
	return "; profile " + want + " is declared and the operator runs at " + r.Level + ": its RBAC changes with helm upgrade " + release + " " +
		chartRef + " -n " + r.Namespace + " --reuse-values --set profile=" + want
}

// gitopsOwned names, as a clause, the GitOps tool that applies Pacto's
// release, "" when none does.
func gitopsOwned(deploy *appsv1.Deployment) string {
	if m, ok := gitopsManager(deploy); ok {
		return "; " + m.Product + " applies Pacto's release"
	}
	return ""
}

// gitopsManager is the GitOps tool that applies Pacto's release.
func gitopsManager(deploy *appsv1.Deployment) (workloadmanager.Manager, bool) {
	return workloadmanager.GitOps(workloadmanager.Object{Group: "apps", Kind: "Deployment", Namespace: deploy.Namespace, Name: deploy.Name,
		Labels: deploy.Labels, Annotations: deploy.Annotations})
}

// write applies cm's values, applied digest and pushed values with state,
// owned by the operator Deployment and labelled for Flux to watch, and
// reports whether the ConfigMap says it; cm then carries what it says. A
// failure is logged.
func (r *Reconciler) write(ctx context.Context, deploy *appsv1.Deployment, cm *corev1.ConfigMap, state string) bool {
	if cm.Annotations[StateAnnotation] == state && cm.Labels[FluxWatchLabel] == "Enabled" {
		return true
	}
	return r.apply(ctx, deploy, cm, state)
}

// apply is write without the check that the ConfigMap already says it.
func (r *Reconciler) apply(ctx context.Context, deploy *appsv1.Deployment, cm *corev1.ConfigMap, state string) bool {
	ann := map[string]string{StateAnnotation: state}
	for _, k := range []string{DigestAnnotation, TagAnnotation, ValuesAnnotation} {
		if v := cm.Annotations[k]; v != "" {
			ann[k] = v
		}
	}
	owner := metav1ac.OwnerReference().WithAPIVersion("apps/v1").WithKind("Deployment").WithName(deploy.Name).WithUID(deploy.UID)
	err := r.Writer.Apply(ctx, corev1ac.ConfigMap(r.configMap(), r.Namespace).
		WithLabels(map[string]string{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/component": "settings", detect.ManagedByLabel: detect.ManagedBy,
			FluxWatchLabel: "Enabled"}).
		WithAnnotations(ann).WithOwnerReferences(owner).WithData(cm.Data),
		client.FieldOwner(FieldManager), client.ForceOwnership)
	if err != nil {
		logf.FromContext(ctx).WithName("settings").Error(err, "Writing the settings failed", "configMap", r.configMap())
		return false
	}
	cm.Annotations, cm.Labels = ann, map[string]string{FluxWatchLabel: "Enabled"}
	return true
}

// Newest reads the newest settings-<n> declaration of repo: its bundle and
// manifest digest, "" when the repository holds none.
func Newest(repo *remote.Repository) func(context.Context) ([]byte, string, error) {
	return NewestOf(repo, core.SettingsTagPrefix)
}

// NewestOf reads the newest <prefix><n> declaration in repo: its bundle
// and manifest digest, "" when none is published.
func NewestOf(repo *remote.Repository, prefix string) func(context.Context) ([]byte, string, error) {
	return func(ctx context.Context) ([]byte, string, error) {
		tags, err := ocireferrer.Tags(ctx, repo, prefix)
		if ocireferrer.RepositoryNotFound(err) {
			return nil, "", nil
		}
		tag, _ := core.NewestTag(tags, prefix)
		if err != nil || tag == "" {
			return nil, "", err
		}
		return FetchDeclaration(ctx, repo, tag)
	}
}

// FetchDeclaration reads the declaration tag names in repo: its bundle and
// manifest digest. A declaration signed for another tag (an older one, or
// another document's, re-tagged) is refused: the signature the reader
// checks next covers the tag it was published under.
func FetchDeclaration(ctx context.Context, repo *remote.Repository, tag string) ([]byte, string, error) {
	bundle, desc, err := ocireferrer.Fetch(ctx, repo, tag, core.SettingsArtifactType, 2*core.MaxSettingsBytes)
	if err == nil {
		err = core.CheckDeclarationTag(bundle, tag)
	}
	if err != nil {
		return nil, "", err
	}
	return bundle, desc.Digest.String(), nil
}

// AppliedList is the string list at the dotted key of the values this
// reconciler last applied to <deployment>-settings, and whether that
// declaration sets it: a key it leaves unset, a ConfigMap that cannot be
// read and no deployment keep the flag the chart rendered.
func AppliedList(ctx context.Context, r client.Reader, namespace, deployment, key string) ([]string, bool) {
	cm := &corev1.ConfigMap{}
	if deployment == "" || r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: deployment + "-settings"}, cm) != nil {
		return nil, false
	}
	var node any
	if yaml.Unmarshal([]byte(cm.Data[ValuesKey]), &node) != nil {
		return nil, false
	}
	for k := range strings.SplitSeq(key, ".") {
		m, _ := node.(map[string]any)
		if node = m[k]; node == nil {
			return nil, false
		}
	}
	list, ok := node.([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, isString := v.(string)
		if !isString {
			return nil, false
		}
		out = append(out, s)
	}
	return out, ok
}

// Seed reads the settings another installation starts with: the newest
// declaration newest returns for its registry, verified under the approver
// signers of policy as the reconciler verifies its own. It returns the
// values and the declaration's digest, nil and "" when the registry holds
// none, or why a published declaration is not taken (it does not verify,
// or an agent set a sensitive key). The provider adapter seeds a child
// installation's chart values with it.
func Seed(newest func(ctx context.Context, registry string) ([]byte, string, error),
	policy func(context.Context) (core.ClassPolicy, error)) func(context.Context, string) (map[string]any, string, string, error) {
	r := &Reconciler{Policy: policy}
	return func(ctx context.Context, registry string) (map[string]any, string, string, error) {
		bundle, digest, err := newest(ctx, registry)
		if err != nil || digest == "" {
			return nil, "", "", err
		}
		values, _, _, why := r.open(ctx, bundle, nil)
		if why != "" {
			return nil, "", "the settings declaration " + digest + " in " + registry + " is not taken: " + why, nil
		}
		return values, digest, "", nil
	}
}
