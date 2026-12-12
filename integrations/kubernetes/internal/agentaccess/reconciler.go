/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package agentaccess reconciles the installation's signed agent-access
// grant (the agent-access block in <registry>/pacto-agent-access): it binds
// each agent identity the newest verified grant names to the chart's
// read-only ClusterRole in each namespace it names (a ClusterRoleBinding
// for "*") and prunes the bindings a newer grant no longer names. A grant
// that does not verify, is older than the applied one, or that an agent
// published to widen it is never applied: the last good one stays and the
// <deployment>-agent-access ConfigMap says why. The bindings are applied
// again on every pass, so a binding deleted by hand comes back.
package agentaccess

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	"github.com/trianalab/pacto/v5/pkg/block"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// FieldManager owns the bindings and the state ConfigMap.
const FieldManager = "pacto-agent-access"

// ForKey is the key of the state ConfigMap naming the person the applied
// grant was published for: the person who signed it, or the one an agent
// published it on behalf of. The change recorder writes "<agent> for
// <person>" of a write an identity it names makes.
const ForKey = "for"

// interval is how often the grant is read again.
const interval = time.Minute

// Reconciler applies the newest verified agent-access grant. Reader must
// be uncached: it adds no informer to the manager.
type Reconciler struct {
	Reader client.Reader
	Writer client.Client
	// Namespace and Deployment name the operator Deployment: the state
	// lives in <Deployment>-agent-access and the identities bind to the
	// ClusterRole <Deployment>-agent-read the chart renders.
	Namespace, Deployment string
	// Newest reads the newest grant: its bundle and manifest digest, ""
	// when none is published.
	Newest func(context.Context) ([]byte, string, error)
	// Policy is the approver signers a grant must verify under.
	Policy func(context.Context) (core.ClassPolicy, error)
}

// Start implements manager.Runnable; only the leader writes.
func (r *Reconciler) Start(ctx context.Context) error {
	return component.Run(ctx, "agent-access", true, interval, r.Sync)
}

func (r *Reconciler) configMap() string { return r.Deployment + "-agent-access" }

// Role is the read-only ClusterRole the grant binds identities to.
func (r *Reconciler) Role() string { return r.Deployment + "-agent-read" }

// Sync applies the newest grant once, or keeps the applied one, and makes
// the bindings match it. Failures are a state or a log line.
func (r *Reconciler) Sync(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("agent-access")
	cm := &corev1.ConfigMap{}
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.configMap()}, cm); err != nil && !apierrors.IsNotFound(err) {
		log.Info("The agent access waits to read what it applied before", "configMap", r.configMap(), "error", err.Error())
		return nil
	}
	var applied map[string]any
	_ = yaml.Unmarshal([]byte(cm.Data[settings.ValuesKey]), &applied) // only this reconciler writes it
	digest, tag, state := r.next(ctx, cm, applied)
	if state.values != nil {
		applied = state.values
		doc, _ := yaml.Marshal(applied) // decoded values always marshal
		cm.Data = map[string]string{settings.ValuesKey: string(doc), ForKey: state.person}
		cm.Annotations = map[string]string{settings.DigestAnnotation: digest, settings.TagAnnotation: tag}
	}
	r.write(ctx, cm, state.text)
	if err := r.bind(ctx, applied); err != nil {
		log.Error(err, "Binding the agent identities failed")
	}
	return nil
}

// verdict is what the newest grant did: the values to apply (nil keeps the
// applied ones) and the state to say.
type verdict struct {
	values map[string]any
	person string
	text   string
}

// next reads and judges the newest grant against the applied one: its
// digest and tag and the verdict.
func (r *Reconciler) next(ctx context.Context, cm *corev1.ConfigMap, applied map[string]any) (string, string, verdict) {
	was := cm.Annotations[settings.DigestAnnotation]
	keep := "; keeping " + cmp.Or(was, "no grant: agents read nothing")
	bundle, digest, err := r.Newest(ctx)
	switch {
	case err != nil:
		return "", "", verdict{text: "unknown: the newest agent-access grant could not be read (" + err.Error() + ")" + keep}
	case digest == "" || digest == was:
		return "", "", verdict{text: cmp.Or(cm.Annotations[settings.StateAnnotation], "no agent-access grant is published: agents read nothing")}
	}
	values, tag, person, why := r.open(ctx, bundle, applied)
	if why == "" && was != "" && core.TagSeq(tag) <= core.TagSeq(cm.Annotations[settings.TagAnnotation]) {
		why = string(refusal.DeclarationReplayed) + ": " + tag + " is not newer than the applied " + cm.Annotations[settings.TagAnnotation]
	}
	if why != "" {
		return "", "", verdict{text: "refused " + digest + ": " + why + keep}
	}
	return digest, tag, verdict{values: values, person: person, text: "applied " + digest}
}

// open verifies bundle as an agent-access grant an approver signed and
// decodes it: its values, tag and the person it was published for, or why
// it is not applied. An agent's grant only narrows.
func (r *Reconciler) open(ctx context.Context, bundle []byte, applied map[string]any) (map[string]any, string, string, string) {
	var policy core.ClassPolicy
	var err error
	if r.Policy != nil {
		policy, err = r.Policy(ctx)
	}
	if err == nil && len(policy.Signers) == 0 {
		err = errors.New("no approver signer is configured")
	}
	if err != nil {
		return nil, "", "", "the approver signers could not be read: " + err.Error()
	}
	d, signer, err := settings.VerifiedBy(bundle, string(block.KindAgentAccess), policy)
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &values)
	}
	if err != nil {
		return nil, "", "", "it does not verify: " + err.Error()
	}
	if wider := block.AgentAccessWidening(jsonValues(applied), jsonValues(values)); d.Agent && len(wider) > 0 {
		return nil, "", "", string(refusal.SettingNeedsPerson) + ": only a person widens " + strings.Join(wider, ", ") + ", and an agent published it on behalf of " + cmp.Or(d.OnBehalfOf, "nobody")
	}
	return values, d.Tag, cmp.Or(d.OnBehalfOf, signer), ""
}

// jsonValues is v as JSON decodes it, so lists read as []any.
func jsonValues(v map[string]any) map[string]any {
	if v == nil {
		return nil
	}
	raw, _ := json.Marshal(v) // decoded YAML values always marshal
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// bind applies the bindings values declares and deletes the labelled ones
// it no longer declares.
func (r *Reconciler) bind(ctx context.Context, values map[string]any) error {
	want := block.AgentAccessBindings(jsonValues(values), r.Role())
	keep := map[string]bool{}
	var errs []error //nolint:prealloc // a capacity from the declared values is an allocation CodeQL flags as overflowing
	for _, o := range want {
		u := &unstructured.Unstructured{Object: o}
		keep[u.GetKind()+"/"+u.GetNamespace()+"/"+u.GetName()] = true
		errs = append(errs, r.Writer.Apply(ctx, client.ApplyConfigurationFromUnstructured(u), client.FieldOwner(FieldManager), client.ForceOwnership))
	}
	sel := client.MatchingLabels{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: string(block.KindAgentAccess)}
	var rbs rbacv1.RoleBindingList
	var crbs rbacv1.ClusterRoleBindingList
	errs = append(errs, r.Reader.List(ctx, &rbs, sel), r.Reader.List(ctx, &crbs, sel))
	var stale []client.Object
	for i := range rbs.Items {
		if !keep["RoleBinding/"+rbs.Items[i].Namespace+"/"+rbs.Items[i].Name] {
			stale = append(stale, &rbs.Items[i])
		}
	}
	for i := range crbs.Items {
		if !keep["ClusterRoleBinding//"+crbs.Items[i].Name] {
			stale = append(stale, &crbs.Items[i])
		}
	}
	for _, o := range stale {
		errs = append(errs, client.IgnoreNotFound(r.Writer.Delete(ctx, o)))
	}
	return errors.Join(slices.DeleteFunc(errs, func(e error) bool { return e == nil })...)
}

// write applies the state ConfigMap with state, owned by nobody (the
// operator Deployment's lifetime is the release's). A failure is logged.
func (r *Reconciler) write(ctx context.Context, cm *corev1.ConfigMap, state string) {
	if cm.Annotations[settings.StateAnnotation] == state && cm.ResourceVersion != "" {
		return
	}
	ann := map[string]string{settings.StateAnnotation: state}
	for _, k := range []string{settings.DigestAnnotation, settings.TagAnnotation} {
		if v := cm.Annotations[k]; v != "" {
			ann[k] = v
		}
	}
	err := r.Writer.Apply(ctx, corev1ac.ConfigMap(r.configMap(), r.Namespace).
		WithLabels(map[string]string{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/component": "agent-access", detect.ManagedByLabel: detect.ManagedBy}).
		WithAnnotations(ann).WithData(cm.Data), client.FieldOwner(FieldManager), client.ForceOwnership)
	if err != nil {
		logf.FromContext(ctx).WithName("agent-access").Error(err, "Writing the agent access state failed", "configMap", r.configMap())
	}
}
