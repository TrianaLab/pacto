/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package adoptdecl applies the signed adoption declarations a person
// publishes through the adoption block (<registry>/pacto-adoptions, one
// <kind>.<namespace>.<name>-<n> tag per step) to the annotations of the Argo
// CD Application, Flux Kustomization or Flux HelmRelease each names: the
// newest declaration per object that verifies as a person an approver policy
// names. The rest of adoption reads those annotations as before, so Git holds
// no declaration and a revert is a published step back. A declaration that
// does not verify, an agent published, names another object than its tag or
// is older than the one applied is never applied, and the
// <deployment>-adoptions ConfigMap says why.
package adoptdecl

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// FieldManager owns the state ConfigMap.
const FieldManager = "pacto-adoptions"

// MaxObjects bounds the objects one pass applies declarations to; the rest
// wait for the next pass, and the state says so.
const MaxObjects = 500

const interval = time.Minute

// Reconciler applies the newest verified adoption declaration of each
// object. Reader must be uncached.
type Reconciler struct {
	Reader client.Reader
	Writer client.Client
	// Namespace and Deployment name the operator Deployment; the state lives
	// in <Deployment>-adoptions.
	Namespace, Deployment string
	// Tags lists the repository's tags, none when it holds none; Fetch reads
	// the declaration a tag names and its manifest digest.
	Tags  func(context.Context) ([]string, error)
	Fetch func(context.Context, string) ([]byte, string, error)
	// Policy is the approver signers a declaration must verify under.
	Policy func(context.Context) (core.ClassPolicy, error)
}

// Start implements manager.Runnable; only the leader writes.
func (r *Reconciler) Start(ctx context.Context) error {
	return component.Run(ctx, "adoptions", true, interval, r.Sync)
}

func (r *Reconciler) configMap() string { return r.Deployment + "-adoptions" }

// Sync applies each object's newest declaration once and writes what each
// did. Failures are a state or a log line.
func (r *Reconciler) Sync(ctx context.Context) error {
	tags, err := r.Tags(ctx)
	if err != nil {
		r.write(ctx, map[string]string{"registry": "unknown: the adoption declarations could not be read (" + err.Error() + ")"})
		return nil
	}
	var policy core.ClassPolicy
	if r.Policy != nil {
		policy, err = r.Policy(ctx)
	}
	if err == nil && len(policy.Signers) == 0 {
		err = errors.New("no approver signer is configured")
	}
	states := map[string]string{}
	prefixes := objectPrefixes(tags)
	if len(prefixes) > MaxObjects {
		states["registry"] = fmt.Sprintf("%s an adoption, more than %d: the rest wait for the next pass", words.Count(len(prefixes), "object", "objects", "declares", "declare"), MaxObjects)
		prefixes = prefixes[:MaxObjects]
	}
	for _, prefix := range prefixes {
		key := strings.TrimSuffix(prefix, "-")
		if err != nil {
			states[key] = "unknown: the approver signers could not be read: " + err.Error()
			continue
		}
		tag, _ := core.NewestTag(tags, prefix)
		states[key] = r.apply(ctx, policy, prefix, tag)
	}
	r.write(ctx, states)
	return nil
}

// apply applies the declaration tag names to its object: what it did.
func (r *Reconciler) apply(ctx context.Context, policy core.ClassPolicy, prefix, tag string) string {
	bundle, digest, err := r.Fetch(ctx, tag)
	if err != nil {
		return "unknown: " + tag + " could not be read: " + err.Error()
	}
	d, err := settings.Verified(bundle, core.AdoptionDeclarationKind, policy)
	var v struct{ Kind, Namespace, Name, Step string }
	if err == nil {
		err = yaml.Unmarshal([]byte(d.Values), &v)
	}
	o := core.DeclaredObject{Kind: v.Kind, Namespace: v.Namespace, Name: v.Name}
	switch {
	case err != nil:
		return "refused " + digest + ": it does not verify: " + err.Error()
	case d.Agent:
		return "refused " + digest + ": " + string(refusal.SettingNeedsPerson) + ": only a person publishes an adoption step, and an agent published it on behalf of " + cmp.Or(d.OnBehalfOf, "nobody")
	case core.AdoptionAPIVersion(o.Kind) == "" || core.AdoptionTagPrefix(o) != prefix:
		return "refused " + digest + ": " + string(refusal.AdoptionDeclarationInvalid) + ": it declares " + o.Kind + " " + o.Namespace + "/" + o.Name + " under the tag " + tag
	}
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(core.AdoptionAPIVersion(o.Kind))
	u.SetKind(o.Kind)
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.Name}, u); err != nil {
		if apierrors.IsNotFound(err) {
			return "waiting " + digest + ": " + o.Kind + " " + o.Namespace + "/" + o.Name + " does not exist yet"
		}
		return "unknown " + digest + ": reading " + o.Kind + " " + o.Namespace + "/" + o.Name + ": " + err.Error()
	}
	live := u.GetAnnotations()
	if applied := live[core.AnnotationAdoptionTag]; applied != "" && core.TagSeq(tag) < core.TagSeq(applied) {
		return "refused " + digest + ": " + string(refusal.DeclarationReplayed) + ": " + tag + " is older than the applied " + applied
	}
	want := core.AdoptionAnnotations(core.AdoptionStep(v.Step))
	want[core.AnnotationAdoptionTag] = tag
	if matches(live, want) {
		return "applied " + digest + ": " + v.Step
	}
	patch, _ := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": want}}) // plain values always marshal
	if err := r.Writer.Patch(ctx, u, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return "unknown " + digest + ": patching " + o.Kind + " " + o.Namespace + "/" + o.Name + ": " + err.Error()
	}
	return "applied " + digest + ": " + v.Step
}

// matches says live already holds every annotation of want: a nil value is
// an absent key.
func matches(live map[string]string, want map[string]any) bool {
	for k, v := range want {
		got, ok := live[k]
		if s, set := v.(string); set != ok || set && got != s {
			return false
		}
	}
	return true
}

// objectPrefixes are the <kind>.<namespace>.<name>- prefixes the
// <prefix><n> tags carry, sorted.
func objectPrefixes(tags []string) []string {
	seen := map[string]bool{}
	for _, t := range tags {
		i := strings.LastIndex(t, "-")
		if _, err := strconv.Atoi(t[i+1:]); i > 0 && err == nil && strings.Count(t[:i], ".") >= 2 {
			seen[t[:i+1]] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// write applies the state ConfigMap, one key per object. A failure is
// logged.
func (r *Reconciler) write(ctx context.Context, states map[string]string) {
	cm := &corev1.ConfigMap{}
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: r.configMap()}, cm); err == nil && maps.Equal(cm.Data, states) {
		return
	}
	err := r.Writer.Apply(ctx, corev1ac.ConfigMap(r.configMap(), r.Namespace).
		WithLabels(map[string]string{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/component": "adoptions", detect.ManagedByLabel: detect.ManagedBy}).
		WithData(states), client.FieldOwner(FieldManager), client.ForceOwnership)
	if err != nil {
		logf.FromContext(ctx).WithName("adoptions").Error(err, "Writing the adoption state failed", "configMap", r.configMap())
	}
}
