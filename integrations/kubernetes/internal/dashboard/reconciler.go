/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package dashboard

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	rbacv1ac "k8s.io/client-go/applyconfigurations/rbac/v1"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/credentials"
)

// Reconciler manages the lifecycle of dashboard Kubernetes resources.
type Reconciler struct {
	client.Client

	// APIReader performs uncached reads straight against the API server. Required.
	//
	// cleanup() uses it so disabling the dashboard never starts a cluster-scoped
	// informer (ClusterRole/ClusterRoleBinding/ServiceAccount) whose list/watch the
	// chart only grants when the dashboard is enabled. A cached read would block
	// cache sync and crashloop the manager.
	//
	// EVERY Secret read goes through it too (INV-5, see PactoReconciler). A typed
	// Get on the embedded cached client lazily starts a corev1.Secret informer, and
	// the chart grants secrets list/watch cluster-scoped, so one such Get parks
	// every in-scope Secret's .Data in the operator's heap. It is also the only
	// form the teardown RBAC permits: the always-on grant for the managed secret is
	// get + delete by resourceName, with no list/watch to build an informer from.
	APIReader client.Reader

	Scheme *runtime.Scheme
	Config Config

	// Recorder emits the StaleClusterRBAC Warning on the dashboard Deployment when a scoped
	// dashboard cannot remove a ClusterRole left by a cluster-wide install.
	Recorder record.EventRecorder

	// warnedStale keeps that Warning to once per process: a scoped install that was never
	// cluster-wide holds no right to look, so every sync would otherwise repeat it.
	warnedStale bool

	// tickInterval overrides the periodic reconciliation interval (default 5m).
	// Exposed for testing only.
	tickInterval time.Duration
}

// Everything but the ClusterRole and its binding lives in the operator namespace
// ("system" is kustomize's placeholder for it), so those verbs are a namespaced
// Role there; the Evidence Server's Deployment and Service ride on the same rules.
// +kubebuilder:rbac:groups="",resources=serviceaccounts;secrets;services,verbs=get;create;update;patch;delete,namespace=system
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;create;update;patch;delete,namespace=system
// The ClusterRole and its binding are the dashboard's own, by name: the operator applies, reads
// and deletes them by name and never lists them, and it holds no escalate or bind, so the
// apiserver lets it grant only rights it already holds.
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=clusterroles;clusterrolebindings,verbs=get;create;update;patch;delete,resourceNames=pacto-dashboard
// The dashboard reads the delivery objects into one cache and asks which
// namespaces a signed-in person may read, so the operator must hold the
// rights it grants the dashboard's ClusterRole.
// +kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create
// +kubebuilder:rbac:groups=delivery.pacto.trianalab.io,resources=stages;operations,verbs=get;list;watch
// The dashboard lists the namespaces to ask where a signed-in person may list
// Stages, the same way: the operator holds the right it grants.
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=list
// The dashboard's live source names its cluster by the kube-system namespace
// UID, and the operator reads the same UID at start for the Evidence Server.
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get,resourceNames=kube-system

// Sync ensures dashboard resources match the desired state.
// When the feature is enabled, it creates/updates all dashboard resources.
// When disabled, it cleans up any resources it previously created.
func (r *Reconciler) Sync(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("dashboard")

	if !r.Config.Enabled {
		log.V(1).Info("Dashboard feature disabled, cleaning up resources")
		return r.cleanup(ctx)
	}

	log.Info("Reconciling dashboard resources", "image", r.Config.Image, "namespace", r.Config.Namespace)
	component.Relabel(ctx, "dashboard", r.APIReader, r.Client, r.Recorder, ComponentValue, r.workload())

	if err := r.reconcileServiceAccount(ctx); err != nil {
		return fmt.Errorf("service account: %w", err)
	}
	switch {
	case r.Config.ChartOwnsClusterRole:
		// Profile observe: Helm rendered the ClusterRole and binding; applying or pruning them
		// would be a cluster-scoped write.
	case r.Config.needsClusterRole():
		owner := r.namespaceOwner(ctx)
		if err := r.reconcileClusterRole(ctx, owner); err != nil {
			return fmt.Errorf("cluster role: %w", err)
		}
		if err := r.reconcileClusterRoleBinding(ctx, owner); err != nil {
			return fmt.Errorf("cluster role binding: %w", err)
		}
	default:
		if err := r.pruneStaleClusterRBAC(ctx); err != nil {
			return fmt.Errorf("stale cluster role: %w", err)
		}
	}
	if err := r.reconcileOCICredentials(ctx); err != nil {
		return fmt.Errorf("oci credentials: %w", err)
	}
	if err := r.reconcileDeployment(ctx); err != nil {
		return fmt.Errorf("deployment: %w", err)
	}
	if err := r.reconcileService(ctx); err != nil {
		return fmt.Errorf("service: %w", err)
	}

	log.Info("Dashboard resources reconciled successfully")
	return nil
}

// Start implements manager.Runnable.
func (r *Reconciler) Start(ctx context.Context) error {
	logf.FromContext(ctx).WithName("dashboard").Info("Starting dashboard reconciler",
		"enabled", r.Config.Enabled,
		"image", r.Config.Image,
		"namespace", r.Config.Namespace,
	)
	return component.Run(ctx, "dashboard", r.Config.Enabled, r.tickInterval, r.Sync)
}

func (r *Reconciler) reconcileServiceAccount(ctx context.Context) error {
	return r.Apply(ctx, serviceAccountAC(r.Config), client.FieldOwner(FieldManager), client.ForceOwnership)
}

func (r *Reconciler) reconcileClusterRole(ctx context.Context, owner *metav1ac.OwnerReferenceApplyConfiguration) error {
	role := clusterRoleAC(len(r.Config.WatchNamespaces) > 0).(*rbacv1ac.ClusterRoleApplyConfiguration)
	if owner != nil {
		role.WithOwnerReferences(owner)
	}
	return r.Apply(ctx, role, client.FieldOwner(FieldManager), client.ForceOwnership)
}

// namespaceOwner is the operator's Namespace as the owner of the dashboard's
// ClusterRole and binding: the API server holds no namespaced owner for a
// cluster-scoped object, and the Namespace is the installation's lifetime.
// Deleting it garbage-collects both, so nothing the operator applied by name
// outlives the installation and a reinstall, such as the exported chart's,
// finds none left behind to collide with. The operator lists namespaces
// wherever it applies the ClusterRole (it grants that list to the dashboard).
// nil when the Namespace cannot be read: the RBAC is then applied unowned.
func (r *Reconciler) namespaceOwner(ctx context.Context) *metav1ac.OwnerReferenceApplyConfiguration {
	var list corev1.NamespaceList
	err := r.APIReader.List(ctx, &list, client.MatchingFields{"metadata.name": r.Config.Namespace})
	if err != nil || len(list.Items) != 1 {
		logf.FromContext(ctx).WithName("dashboard").Info("Applying the dashboard ClusterRole without an owner: its namespace could not be read",
			"namespace", r.Config.Namespace, "error", err)
		return nil
	}
	ns := list.Items[0]
	return metav1ac.OwnerReference().WithAPIVersion("v1").WithKind("Namespace").WithName(ns.Name).WithUID(ns.UID)
}

// staleClusterRBACHint is the command that removes what a scoped dashboard could not.
const staleClusterRBACHint = "kubectl delete clusterrole,clusterrolebinding pacto-dashboard"

// pruneStaleClusterRBAC removes the ClusterRole and binding a cluster-wide install left behind.
// A scoped operator usually may not read or delete them; then it says so once, with the command,
// instead of leaving the old cluster-wide read in place silently.
func (r *Reconciler) pruneStaleClusterRBAC(ctx context.Context) error {
	reader := &forbiddenReader{Reader: r.APIReader}
	err := component.Prune(ctx, "dashboard", reader, r.Client, component.Owned(ComponentValue), []component.Resource{
		{Kind: "ClusterRoleBinding", Obj: &rbacv1.ClusterRoleBinding{}, Key: client.ObjectKey{Name: Name}},
		{Kind: "ClusterRole", Obj: &rbacv1.ClusterRole{}, Key: client.ObjectKey{Name: Name}},
	})
	if !reader.forbidden && !apierrors.IsForbidden(err) {
		return err
	}
	if !r.warnedStale {
		r.warnedStale = true
		msg := "The operator may not check for or remove a pacto-dashboard ClusterRole and ClusterRoleBinding " +
			"left by a cluster-wide install; if they exist, remove them with: " + staleClusterRBACHint
		logf.FromContext(ctx).WithName("dashboard").Info(msg)
		deploy := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: Name, Namespace: r.Config.Namespace}}
		r.Recorder.Event(deploy, corev1.EventTypeWarning, "StaleClusterRBAC", msg)
	}
	return nil
}

// forbiddenReader records whether any read was Forbidden, which component.Prune skips silently.
type forbiddenReader struct {
	client.Reader
	forbidden bool
}

func (f *forbiddenReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	err := f.Reader.Get(ctx, key, obj, opts...)
	f.forbidden = f.forbidden || apierrors.IsForbidden(err)
	return err
}

func (r *Reconciler) reconcileClusterRoleBinding(ctx context.Context, owner *metav1ac.OwnerReferenceApplyConfiguration) error {
	binding := clusterRoleBindingAC(r.Config).(*rbacv1ac.ClusterRoleBindingApplyConfiguration)
	if owner != nil {
		binding.WithOwnerReferences(owner)
	}
	return r.Apply(ctx, binding, client.FieldOwner(FieldManager), client.ForceOwnership)
}

// reconcileOCICredentials reads the configured OCI secrets, merges their credentials,
// and creates/updates a managed dockerconfigjson secret for the dashboard pod.
// If no OCI secrets are configured, it cleans up any previously-created managed secret.
// Both reads go through APIReader; see the field comment for why a cached one is a
// cluster-wide INV-5 violation.
func (r *Reconciler) reconcileOCICredentials(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("dashboard")
	secretNames := r.Config.OCISecrets

	if len(secretNames) == 0 {
		// Clean up managed secret if it exists
		existing := &corev1.Secret{}
		err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Config.Namespace, Name: ManagedSecretName}, existing)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return r.Delete(ctx, existing)
	}

	// Read all source secrets
	var sources []*corev1.Secret
	for _, name := range secretNames {
		secret := &corev1.Secret{}
		if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Config.Namespace, Name: name}, secret); err != nil {
			log.Error(err, "Failed to read OCI secret", "secret", name)
			return fmt.Errorf("reading OCI secret %q: %w", name, err)
		}
		sources = append(sources, secret)
	}

	// Merge credentials into a single dockerconfigjson
	merged, err := credentials.MergeToDockerConfigJSON(sources)
	if err != nil {
		return fmt.Errorf("merging OCI credentials: %w", err)
	}

	return r.Apply(ctx, ociSecretAC(r.Config, merged), client.FieldOwner(FieldManager), client.ForceOwnership)
}

func (r *Reconciler) reconcileDeployment(ctx context.Context) error {
	return r.Apply(ctx, deploymentAC(r.Config), client.FieldOwner(FieldManager), client.ForceOwnership)
}

func (r *Reconciler) reconcileService(ctx context.Context) error {
	return r.Apply(ctx, serviceAC(r.Config), client.FieldOwner(FieldManager), client.ForceOwnership)
}

// workload is the dashboard's namespaced resources, in reverse order of
// creation.
func (r *Reconciler) workload() []component.Resource {
	ns := r.Config.Namespace
	return []component.Resource{
		{Kind: "Service", Obj: &corev1.Service{}, Key: client.ObjectKey{Namespace: ns, Name: Name}},
		{Kind: "Deployment", Obj: &appsv1.Deployment{}, Key: client.ObjectKey{Namespace: ns, Name: Name}},
		{Kind: "Secret", Obj: &corev1.Secret{}, Key: client.ObjectKey{Namespace: ns, Name: ManagedSecretName}},
		{Kind: "ServiceAccount", Obj: &corev1.ServiceAccount{}, Key: client.ObjectKey{Namespace: ns, Name: Name}},
	}
}

// cleanup deletes all dashboard resources owned by the operator, in reverse
// order of creation.
func (r *Reconciler) cleanup(ctx context.Context) error {
	if err := component.Prune(ctx, "dashboard", r.APIReader, r.Client, component.Owned(ComponentValue), r.workload()); err != nil {
		return err
	}
	if r.Config.ChartOwnsClusterRole {
		// Profile observe: Helm owns the ClusterRole and binding, and a delete is a cluster-scoped write.
		return nil
	}
	// A scoped operator (hardened) may not remove what a cluster-wide one left:
	// it warns with the command instead of leaving the ClusterRole silently.
	return r.pruneStaleClusterRBAC(ctx)
}
