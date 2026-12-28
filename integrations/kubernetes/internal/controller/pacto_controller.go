/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/google/go-containerregistry/pkg/authn"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	pactov1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/v1"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/credentials"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/metrics"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/observer"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidenceingest"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ContractLoader abstracts contract loading and tag listing.
type ContractLoader interface {
	Load(ctx context.Context, ociRef, inline string, authOverride *authn.AuthConfig) (*loader.LoadResult, error)
	ListTags(ctx context.Context, ociRef string, authOverride *authn.AuthConfig) ([]string, error)
}

// ConfigRefLoader is a [ContractLoader] that also resolves the configuration refs of a contract it
// loaded from contractRef with auth, whose credentials credID names. A loader without it leaves
// every configuration ref unverified.
type ConfigRefLoader interface {
	ConfigRefResolver(contractRef string, auth *authn.AuthConfig, credID string) validation.BundleResolver
}

// PactoReconciler reconciles a Pacto object.
type PactoReconciler struct {
	client.Client
	// APIReader reads straight from the API server, bypassing the manager's cache.
	// SetupWithManager wires it; every Secret read goes through it (the pull Secret and the
	// configuration Secret metadata), so no Secret informer starts: a Secret's values are never
	// held in an informer store (INV-5), and a namespaced or name-scoped get grant is enough.
	//
	// INV-5 is module-wide, not controller-local: the dashboard reconciler reads its
	// OCI Secrets through its own APIReader for the same reason, and a typed Get on
	// EITHER cached client is enough to break it cluster-wide.
	APIReader           client.Reader
	Scheme              *runtime.Scheme
	Recorder            record.EventRecorder
	Loader              ContractLoader
	StabilizationWindow time.Duration
	// Probing and MetricsObservation run on, off or auto; auto resolves per target namespace from
	// observer.LabelObserve (observeSettings).
	Probing                           observer.Mode
	MetricsObservation                observer.Mode
	EnableInterfaceNameMatchDiscovery bool
	// KernelEvidence merges the node agent's NodeRuntimeObservations (read from
	// KernelEvidenceNamespace) into the runtime evidence. Those objects are not
	// watched: they change every publish interval, so the periodic requeue reads
	// them. KernelEvidenceStaleness zero means three publish intervals.
	KernelEvidence          bool
	KernelEvidenceNamespace string
	KernelEvidenceStaleness time.Duration
	// AdapterSilence is how long a provisioning adapter may go without any
	// report before its reports read Unknown; zero keeps
	// fleet.DefaultAdapterSilence.
	AdapterSilence time.Duration
	// CallerIgnoreNamespaces are extra namespaces whose host-network pods leave caller coverage complete.
	CallerIgnoreNamespaces []string
	// Scoped is true when the operator watches a namespace list. It picks the grant hint of a
	// Secret the operator may not read: only a scoped install is told about controller.watchNamespaces.
	Scoped bool
	// ServiceEntries turns on the Istio ServiceEntry reader of status.externals; main sets it when the
	// cluster serves networking.istio.io/v1 ServiceEntry at startup.
	ServiceEntries bool
	// CiliumPolicies turns on the Cilium toFQDNs reader of status.externals; main sets it when the
	// cluster serves cilium.io/v2 CiliumNetworkPolicy at startup.
	CiliumPolicies bool
	// GatewayLogs names calls through an Istio egress gateway from its access log; main builds it once, only
	// when a person set controller.egressGatewayLogs=on, because every reconcile builds a new Observer and
	// the reader's cache must outlive it. Nil reads no gateway.
	GatewayLogs *observer.GatewayLogs
	// Owners judges a running bundle's owner change (OwnerVerified); nil sets no such condition.
	Owners *OwnerCheck
	// Linked lists the workloads the linker matched to a published contract with no Pacto CR, for the
	// dependency resolution of every observer the reconciler builds; nil lists none.
	Linked func() []observer.LinkedSibling
	// EvidenceURL is the Evidence Server the operator runs, "" while it is off: a required configuration no
	// binding gives the workload is observed through the signed provisioning reports it serves. Nil reads none.
	EvidenceURL func() string
	// HelmCommonMetadata says why the cluster's HelmRelease cannot label what a chart applies with its
	// environment, "" when it can (HelmCommonMetadata); nil assumes it can.
	HelmCommonMetadata func(context.Context) string
}

// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=pactos,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=pactos/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=pactos/finalizers,verbs=update
// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=pactorevisions,verbs=get;list;watch;create
// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=pactorevisions/status,verbs=get;update;patch
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get,namespace=system
// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;watch
// +kubebuilder:rbac:groups=networking.istio.io,resources=serviceentries,verbs=get;list;watch
// +kubebuilder:rbac:groups=cilium.io,resources=ciliumnetworkpolicies;ciliumclusterwidenetworkpolicies,verbs=list
// +kubebuilder:rbac:groups=apps,resources=deployments;statefulsets;replicasets;daemonsets,verbs=get;list;watch
// +kubebuilder:rbac:groups=batch,resources=jobs;cronjobs,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get
// +kubebuilder:rbac:groups=pacto.trianalab.io,resources=noderuntimeobservations,verbs=get;list;watch
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch
// +kubebuilder:rbac:groups=gateway.networking.k8s.io,resources=httproutes,verbs=get;list;watch
// +kubebuilder:rbac:groups=argoproj.io,resources=applications,verbs=list
// +kubebuilder:rbac:groups=kustomize.toolkit.fluxcd.io,resources=kustomizations,verbs=list
// +kubebuilder:rbac:groups=helm.toolkit.fluxcd.io,resources=helmreleases,verbs=list
// +kubebuilder:rbac:groups=source.toolkit.fluxcd.io,resources=gitrepositories,verbs=list

func (r *PactoReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	// 1. Fetch the Pacto CR
	pacto := &pactov1.Pacto{}
	if err := r.Get(ctx, req.NamespacedName, pacto); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Capture the prior readiness condition before the status is reset, so
	// readiness gate transition events fire only on a change of state.
	prevReadiness := meta.FindStatusCondition(pacto.Status.Conditions, pactov1.ConditionReadinessSatisfied)
	readinessWasUnmet := prevReadiness != nil && prevReadiness.Status == metav1.ConditionFalse

	// Same for the whole status, which judge resets: the value
	// read from the API server is the one the previous reconciliation persisted.
	// Every terminal path threads it back, so the contract status event fires and
	// the status is written only on a change. An empty contract status means
	// never reconciled.
	prev := pacto.Status.DeepCopy()

	// 2-15. Judge the Pacto, then persist what was judged.
	if failure := r.judge(ctx, pacto, readinessWasUnmet, true); failure != nil {
		return r.failReconciliation(ctx, pacto, failure.msg, failure.validation, prev, failure.status, failure.reason)
	}
	return r.finishReconciliation(ctx, pacto, prev)
}

// EvaluateDetached judges p, a Pacto that is never stored, exactly as Reconcile judges a stored one,
// and writes nothing: no status update, no PactoRevision, no event and no metric. The verdict is left
// in p.Status. p.Status.ObservationWindows carries the caller's windows in and the updated ones out.
func (r *PactoReconciler) EvaluateDetached(ctx context.Context, p *pactov1.Pacto) {
	if failure := r.judge(ctx, p, false, false); failure != nil {
		r.markFailure(p, failure)
	}
	now := metav1.Now()
	p.Status.LastReconciledAt = &now
}

// judge is the reconcile body without its writes (steps 2 to 15): it fills pacto's status, or returns
// why no contract could be judged. persisted is true for a stored Pacto: only then are readiness events
// and metrics emitted and the PactoRevision ensured. readinessWasUnmet is the ReadinessSatisfied
// condition before this reconciliation.
func (r *PactoReconciler) judge(ctx context.Context, pacto *pactov1.Pacto, readinessWasUnmet, persisted bool) *loadFailure {
	prev := pacto.Status.DeepCopy()

	// 2. Reset all derived status fields so no stale data survives.
	//    Fields will be repopulated by each step below.
	r.resetDerivedStatus(pacto)

	// 3-5. Load the contract, apply overrides and validate the effective contract.
	ec, failure := r.loadEffectiveContract(ctx, pacto)
	if failure != nil {
		return failure
	}
	effectiveContract := ec.effective.Contract

	r.setCondition(pacto, pactov1.ConditionContractValid, metav1.ConditionTrue,
		pactov1.ReasonContractParsed,
		fmt.Sprintf("Contract %s v%s is valid", effectiveContract.Service.Name, effectiveContract.Service.Version))

	// 6. Populate contract-derived status fields (from effective contract)
	pacto.Status.ContractVersion = effectiveContract.Service.Version
	ownerShown := r.verifyOwner(ctx, pacto, ec, prev)
	r.populateContractStatus(pacto, &ec.effective, ec.configRefs)
	if !ownerShown {
		pacto.Status.Contract.Owner, pacto.Status.Contract.OwnerDisplay = nil, ""
	}

	// Mark overridden keys in configuration status
	for i := range pacto.Status.Configurations {
		pacto.Status.Configurations[i].OverriddenKeys = ec.overriddenKeys[pacto.Status.Configurations[i].Name]
	}

	// 6b. Evaluate declared readiness (separate dimension from compliance).
	//     Runs for both reference-only and target contracts.
	if persisted {
		r.reconcileReadiness(pacto, effectiveContract, readinessWasUnmet)
		// 7. Ensure PactoRevision for current version
		r.recordRevision(ctx, pacto, ec)
	} else {
		r.setReadiness(pacto, effectiveContract)
	}

	// Mirroring every registry tag into a PactoRevision is NOT a step of this
	// reconcile: it costs one ListTags plus one Load per tag, and Reconcile is
	// re-entered on every write to every watched workload. RevisionMirror runs it
	// on its own ticker instead.

	// 8. Reference-only: skip runtime validation
	if pacto.IsReference() {
		r.setCondition(pacto, pactov1.ConditionContractValid, metav1.ConditionTrue,
			pactov1.ReasonReferenceOnly,
			fmt.Sprintf("Reference contract %s v%s is valid", effectiveContract.Service.Name, effectiveContract.Service.Version))
		pacto.Status.ContractStatus = pactov1.ContractStatusReference
		pacto.Status.Summary = &pactov1.Summary{}
		return nil
	}

	// 9-15. Observe the target and judge the contract against what was observed.
	r.evaluateRuntime(ctx, pacto, ec)
	return nil
}

// recordRevision ensures the PactoRevision of the loaded contract and points status.currentRevision
// at it; a failure is logged and leaves the previous revision standing.
func (r *PactoReconciler) recordRevision(ctx context.Context, pacto *pactov1.Pacto, ec *effectiveContract) {
	revisionName, revErr := r.ensureRevision(ctx, pacto, ec.loaded)
	if revErr != nil {
		logf.FromContext(ctx).Error(revErr, "Failed to ensure PactoRevision")
		return
	}
	pacto.Status.CurrentRevision = revisionName
}

// effectiveContract is the loaded contract with the CR's overrides applied and validated.
type effectiveContract struct {
	loaded         *loader.LoadResult
	effective      loader.LoadResult
	overriddenKeys map[string][]string
	validation     validation.ValidationResult
	// configRefs is what each configuration that names its schema by ref resolved to; nil when the
	// contract names none.
	configRefs validation.ConfigRefs
	// auth is the CR's pull credentials, nil for the operator's own.
	auth *authn.AuthConfig
}

// loadFailure is why no effective contract could be produced, phrased for failReconciliation.
type loadFailure struct {
	msg        string
	validation *pactov1.ValidationResult
	status     string
	// reason is the ContractValid reason; empty picks the status's default.
	reason string
}

// loadEffectiveContract resolves the pull secret, loads the contract, applies the configuration overrides
// and validates the result (steps 3 to 5). status.validation and status.resolutionPolicy are set on the way.
func (r *PactoReconciler) loadEffectiveContract(ctx context.Context, pacto *pactov1.Pacto) (*effectiveContract, *loadFailure) {
	// 3. Resolve pull secret credentials (if specified)
	var ociAuth *authn.AuthConfig
	var credID string
	if secretName := pacto.Spec.ContractRef.PullSecretRef; secretName != "" {
		auth, id, secretErr := r.resolveOCIAuthID(ctx, pacto.Namespace, secretName, pacto.Spec.ContractRef.OCI)
		if notGranted, ok := errors.AsType[*pullSecretNotGrantedError](secretErr); ok {
			return nil, &loadFailure{
				msg:        notGranted.hint(r.Scoped),
				validation: invalidAt("spec.contractRef.pullSecretRef", secretErr),
				status:     pactov1.ContractStatusUnknown,
				reason:     pactov1.ReasonPullSecretNotGranted,
			}
		}
		if secretErr != nil {
			return nil, &loadFailure{
				msg:        fmt.Sprintf("failed to read pull secret %q: %v", secretName, secretErr),
				validation: invalidAt("spec.contractRef.pullSecretRef", secretErr),
				status:     pactov1.ContractStatusUnknown,
			}
		}
		ociAuth, credID = auth, id
	}

	// 4. Determine resolution policy and load the contract
	ociRef := pacto.Spec.ContractRef.OCI
	pacto.Status.ResolutionPolicy = resolutionPolicy(ociRef)

	loadResult, err := r.Loader.Load(ctx, ociRef, pacto.Spec.ContractRef.Inline, ociAuth)
	if err != nil {
		return nil, &loadFailure{msg: err.Error(), validation: invalidAt("", err), status: classifyLoadError(err), reason: loadErrorReason(err)}
	}
	// Recorded before validation, so an Invalid verdict is tied to its contract
	// and its service too: the promoter's verify gate finds the Pacto that
	// judged a version by status.contract.serviceName, and without it read
	// "no Pacto checks this service" for an Invalid version. The owner waits
	// for populateContractStatus, which fills the rest once the contract is valid.
	pacto.Status.EvaluatedRevision = &pactov1.EvaluatedRevision{ContractDigest: loadResult.ResolvedDigest}
	if c := loadResult.Contract; c != nil {
		pacto.Status.Contract = &pactov1.ContractInfo{ServiceName: c.Service.Name, Version: c.Service.Version, ResolvedRef: loadResult.ResolvedRef}
	}

	// 4b. Apply configuration overrides (if specified)
	effectiveLR, overriddenKeys, overrideErr := applyOverrides(loadResult, pacto.Spec.Overrides)
	if overrideErr != nil {
		return nil, &loadFailure{
			msg:        fmt.Sprintf("override error: %s", overrideErr.Error()),
			validation: invalidAt("spec.overrides", overrideErr),
			status:     pactov1.ContractStatusInvalid,
		}
	}

	// 5. Structural + cross-field + policy validation (on effective contract), and the
	//    configuration-refs stage against the resolved provider schemas.
	contractResult, configRefs := r.validateEffective(ctx, effectiveLR, ociRef, ociAuth, credID)
	pacto.Status.Validation = mapValidationResult(contractResult)
	if len(contractResult.Errors) > 0 {
		return nil, &loadFailure{
			msg:        formatValidationErrors(contractResult.Errors),
			validation: pacto.Status.Validation,
			status:     pactov1.ContractStatusInvalid,
		}
	}

	return &effectiveContract{loaded: loadResult, effective: effectiveLR, overriddenKeys: overriddenKeys, validation: contractResult, configRefs: configRefs, auth: ociAuth}, nil
}

// configRefTimeout bounds the configuration-ref resolution of one reconcile, so a registry
// that answers slowly, or hop after hop, cannot hold a reconcile worker.
const configRefTimeout = 2 * time.Minute

// validateEffective validates the effective contract. A contract that names a configuration by ref
// has it resolved, leniently, through the loader: values the resolved schema rejects are errors,
// and a ref that cannot be pulled is a CONFIG_REF_UNVERIFIED warning. A contract without one keeps
// the local-only validation.
func (r *PactoReconciler) validateEffective(ctx context.Context, lr loader.LoadResult, ociRef string, auth *authn.AuthConfig, credID string) (validation.ValidationResult, validation.ConfigRefs) {
	if !slices.ContainsFunc(lr.Contract.Configurations, func(c contract.Configuration) bool { return c.Ref != "" }) {
		return validation.Validate(lr.Contract, lr.RawYAML, lr.BundleFS), nil
	}
	ctx, cancel := context.WithTimeout(ctx, configRefTimeout)
	defer cancel()
	opts := validation.ConfigRefOptions{Now: time.Now()}
	if rl, ok := r.Loader.(ConfigRefLoader); ok {
		opts.Resolver = rl.ConfigRefResolver(ociRef, auth, credID)
	}
	res := validation.Merged(validation.ValidateDocumentStagesWith(ctx, lr.Contract, contract.DecodeDocument(lr.RawYAML), lr.BundleFS, opts))
	if !res.IsValid() {
		return res, nil
	}
	// ponytail: resolved a second time for the observer and status; the resolver's pull cache answers it.
	refs, _ := validation.ResolveConfigRefs(ctx, lr.Contract, lr.BundleFS, opts)
	return res, refs
}

// invalidAt is the one-issue validation result of a contract that could not be obtained or overridden.
func invalidAt(path string, err error) *pactov1.ValidationResult {
	return &pactov1.ValidationResult{
		Valid:  false,
		Errors: []pactov1.ValidationIssue{{Path: path, Message: err.Error()}},
	}
}

// evaluateRuntime collects the target's runtime evidence and judges the effective contract against it
// (steps 9 to 15), filling the runtime half of the status.
func (r *PactoReconciler) evaluateRuntime(ctx context.Context, pacto *pactov1.Pacto, ec *effectiveContract) {
	effectiveContract := ec.effective.Contract
	obs := observer.New(r.Client).WithReader(r.APIReader).WithGatewayLogs(r.GatewayLogs).WithLinked(r.Linked)

	// 10. Collect runtime evidence (spec section 9.1).
	probing, metricsObs, readErr := r.observeSettings(ctx, pacto.Namespace)
	input := r.buildCollectInput(pacto, ec, probing, metricsObs)
	input.Environment, input.Provisioned = r.provisionedSource(ctx, pacto, effectiveContract.Service.Name)
	input.EarlierRevision = r.earlierRevision(ec)
	evidenceSet, windowUpdates, collectErr := obs.Collect(ctx, input)
	if e := pacto.Status.EvaluatedRevision; e != nil {
		e.KernelCoverage = obs.KernelCoverage()
	}
	pacto.Status.ObservedCallers, pacto.Status.ObservedCallersCoverage = obs.ObservedCallers(pacto.Status.ObservedCallers)
	pacto.Status.Externals, pacto.Status.ExternalsCoverage = obs.Externals()
	pacto.Status.ExternalCatalog = observer.ExternalCatalog()
	pacto.Status.ObservedEgress, pacto.Status.ObservedEgressCoverage = obs.ObservedEgress(pacto.Status.ObservedEgress)
	coverages := []*pactov1.CallerCoverage{pacto.Status.ObservedCallersCoverage, pacto.Status.ExternalsCoverage}
	if e := pacto.Status.ObservedEgressCoverage; e != nil {
		coverages = append(coverages, &e.CallerCoverage)
	}
	for _, c := range coverages {
		if c != nil {
			c.RefreshSeconds = int32(r.requeueInterval(pacto) / time.Second)
		}
	}

	// Apply window updates (spec section 9.5): upsert by (Kind, Subject); nil resets the entry; windows for
	// assertions no longer declared by the effective contract are pruned.
	r.applyObservationWindowUpdates(pacto, windowUpdates, declaredWindowKeys(effectiveContract))

	// 11-12. Lean observed runtime and resources status (backward compat for dashboard).
	obsErr := r.observeBackCompat(ctx, obs, pacto)

	// A Collect failure already covers the workload read the back-compat view shares with it. A transient
	// label read failure is a gap in this collection too.
	r.setRuntimeObservedCondition(pacto, errors.Join(cmp.Or(collectErr, obsErr), readErr), observeMessage(probing, metricsObs))

	// 13. Evaluate: contract × evidence → findings + coverage; contract-only structural findings first.
	findings, cov := validation.Evaluate(*effectiveContract, evidenceSet)
	allFindings := append(ec.validation.Findings(), findings...)
	pacto.Status.Findings = mapFindings(allFindings)

	// 14. Copy EvaluationCoverage. Reported metadata: the engine charges a required
	//     assertion and emits its Unknown finding in the same branch, so a coverage
	//     gap never outranks what the findings already say.
	pacto.Status.EvaluationCoverage = &pactov1.EvaluationCoverage{
		Evaluated:  int32(cov.Evaluated),
		Required:   int32(cov.Required),
		Unverified: capUnverified(cov.Unverified),
	}

	// 15. Count the findings; rank them with the SHARED ladder. Deriving it here too is
	//     what made one contract read Warning in kubectl and Compliant in the dashboard.
	summary := summarizeFindings(allFindings)
	pacto.Status.Summary = &summary
	pacto.Status.ContractStatus = validation.DeriveStatus(allFindings, cov)
}

// provisionedSource is where the observer reads the provisioning reports of pacto's revision: the Evidence
// Server's (evidenceingest.ProvisionedReader, the reader the promoter and every client plan with) and the
// environment a report must name, nil while no Evidence Server runs.
func (r *PactoReconciler) provisionedSource(ctx context.Context, pacto *pactov1.Pacto,
	service string) (string, func(context.Context) ([]fleet.RawProvisioning, string)) {
	url := ""
	if r.EvidenceURL != nil {
		url = r.EvidenceURL()
	}
	if url == "" {
		return "", nil
	}
	env, why := r.environment(ctx, pacto, service)
	if why != "" {
		// Guessing would let one environment's report speak for another's: no report counts.
		return "", func(context.Context) ([]fleet.RawProvisioning, string) { return nil, why }
	}
	return env, evidenceingest.ProvisionedReader(&http.Client{Timeout: 10 * time.Second}, url)
}

// earlierRevision reads an earlier revision of ec's repository by digest, with ec's pull credentials, so a
// provisioning report about it can cover this revision's unchanged request; nil for an inline contract.
func (r *PactoReconciler) earlierRevision(ec *effectiveContract) func(context.Context, string) *contract.Bundle {
	if ec.loaded.ResolvedRef == "" {
		return nil
	}
	repo := contract.OCIRepository(ec.loaded.ResolvedRef)
	return func(ctx context.Context, digest string) *contract.Bundle {
		lr, err := r.Loader.Load(ctx, "oci://"+repo+"@"+digest, "", ec.auth)
		if err != nil || lr.Contract == nil {
			return nil // the report then reads as the earlier revision's: Unknown, never covered
		}
		return &contract.Bundle{Contract: lr.Contract, FS: lr.BundleFS}
	}
}

// environment is the environment pacto's workload runs in: its environment label, which Pacto stamps on
// what it applies (delivery.FluxApplierObjects), else, for a workload applied by hand, the environment the
// Stages of service in its namespace deliver to (the Stages whose verify gate judges this Pacto), else the
// default environment "". Stages it cannot list place it nowhere either. why names the Stages when they
// deliver to several environments: then the environment is unknown.
// ponytail: one uncached Stage list per reconcile while the Evidence Server runs; a cached read if it costs.
func (r *PactoReconciler) environment(ctx context.Context, pacto *pactov1.Pacto, service string) (env, why string) {
	if env := pacto.Labels[fleet.TargetEnvironmentLabel]; env != "" {
		return env, ""
	}
	var stages dv1.StageList
	if err := r.APIReader.List(ctx, &stages, client.InNamespace(pacto.Namespace)); err != nil {
		return "", ""
	}
	var found []string
	envs := map[string]bool{}
	chart := false
	for _, s := range stages.Items {
		if s.Spec.Service.Name == service {
			found = append(found, s.Name+" ("+s.Spec.Environment+")")
			envs[s.Spec.Environment], env = true, s.Spec.Environment
			chart = chart || s.Spec.ApplyRef.Kind == delivery.ApplierHelmRelease
		}
	}
	// A chart Stage labels its workload through HelmRelease commonMetadata: on a Flux without it, the
	// fallback would read the environment silently instead of the label that never came.
	if chart && r.HelmCommonMetadata != nil {
		if why := r.HelmCommonMetadata(ctx); why != "" {
			return "", "the environment of Pacto " + pacto.Name + " is unknown: " + why
		}
	}
	if len(envs) > 1 {
		slices.Sort(found)
		return "", "the environment of Pacto " + pacto.Name + " is unknown: Stages " + strings.Join(found, ", ") +
			" of " + service + " in " + pacto.Namespace + " deliver to several environments; label it " +
			fleet.TargetEnvironmentLabel
	}
	return env, ""
}

// buildCollectInput maps the resolved target, its bindings and the persisted observation windows onto the
// observer's input (spec section 9.1).
func (r *PactoReconciler) buildCollectInput(pacto *pactov1.Pacto, ec *effectiveContract, probing, metricsObs observer.Setting) observer.CollectInput {
	workloadName, workloadKind := pacto.ResolvedWorkload()
	workloadRef := pacto.Spec.Target.WorkloadRef

	interfaceBindings := make([]observer.InterfaceBinding, len(pacto.Spec.Target.InterfaceBindings))
	for i, b := range pacto.Spec.Target.InterfaceBindings {
		interfaceBindings[i] = observer.InterfaceBinding{Interface: b.Interface, ServicePort: b.ServicePort}
	}

	observationWindows := make(map[string]*metav1.Time)
	for _, w := range pacto.Status.ObservationWindows {
		observationWindows[fmt.Sprintf("%s/%s", w.Kind, w.Subject)] = &w.FirstObservedNegativeAt
	}

	return observer.CollectInput{
		Namespace:                         pacto.Namespace,
		ServiceName:                       pacto.Spec.Target.ServiceName,
		WorkloadName:                      workloadName,
		WorkloadKind:                      workloadKind,
		ContractRef:                       ec.loaded.ResolvedRef,
		WorkloadExplicit:                  workloadRef != nil && workloadRef.Name != "" && workloadRef.Kind != "",
		Contract:                          ec.effective.Contract,
		PublishedContract:                 ec.loaded.Contract,
		BundleFS:                          ec.loaded.BundleFS,
		BundleDigest:                      ec.loaded.ResolvedDigest,
		ConfigRefs:                        ec.configRefs,
		InterfaceBindings:                 interfaceBindings,
		ConfigBindings:                    pacto.Spec.Target.ConfigBindings,
		StabilizationWindow:               r.StabilizationWindow,
		ObservationWindows:                observationWindows,
		Now:                               time.Now(),
		EnableMetricsObservation:          metricsObs.On,
		EnableProbing:                     probing.On,
		EnableInterfaceNameMatchDiscovery: r.EnableInterfaceNameMatchDiscovery,
		KernelEvidence:                    r.KernelEvidence,
		KernelEvidenceNamespace:           r.KernelEvidenceNamespace,
		KernelEvidenceStaleness:           r.KernelEvidenceStaleness,
		AdapterSilence:                    r.AdapterSilence,
		CallerWindow:                      r.requeueInterval(pacto),
		CallerIgnoreNamespaces:            r.CallerIgnoreNamespaces,
		Scoped:                            r.Scoped,
		ServiceEntries:                    r.ServiceEntries,
		CiliumPolicies:                    r.CiliumPolicies,
	}
}

// observeBackCompat fills status.observedRuntime and status.resources, the lean runtime view the dashboard
// reads, and returns the observation error.
func (r *PactoReconciler) observeBackCompat(ctx context.Context, obs *observer.Observer, pacto *pactov1.Pacto) error {
	workloadName, workloadKind := pacto.ResolvedWorkload()
	serviceName := pacto.Spec.Target.ServiceName
	snapshot, obsErr := obs.Observe(ctx, pacto.Namespace, serviceName, workloadName, workloadKind)
	if snapshot == nil {
		snapshot = &observer.RuntimeSnapshot{}
	}
	if snapshot.WorkloadExists && pacto.Status.EvaluatedRevision != nil {
		pacto.Status.EvaluatedRevision.Workload = &pactov1.EvaluatedWorkload{
			Kind: workloadKind, Name: workloadName, UID: snapshot.WorkloadUID, Generation: snapshot.WorkloadGeneration,
		}
	}
	if snapshot.WorkloadExists {
		pacto.Status.ObservedRuntime = &pactov1.ObservedRuntime{
			WorkloadKind:                   snapshot.WorkloadKind,
			DeploymentStrategy:             snapshot.DeploymentStrategy,
			PodManagementPolicy:            snapshot.PodManagementPolicy,
			TerminationGracePeriodSeconds:  snapshot.TerminationGracePeriod,
			ContainerImages:                snapshot.ContainerImages,
			HasPVC:                         snapshot.HasPVC,
			HasEmptyDir:                    snapshot.HasEmptyDir,
			HealthProbeInitialDelaySeconds: snapshot.HealthProbeInitialDelay,
		}
	}

	if serviceName == "" && workloadName == "" {
		return obsErr
	}
	pacto.Status.Resources = &pactov1.ResourcesStatus{}
	if serviceName != "" {
		pacto.Status.Resources.Service = &pactov1.ResourceStatus{Name: serviceName, Exists: snapshot.ServiceExists}
	}
	if workloadName != "" {
		pacto.Status.Resources.Workload = &pactov1.ResourceStatus{Name: workloadName, Kind: workloadKind, Exists: snapshot.WorkloadExists}
	}
	return obsErr
}

// mapFindings copies engine findings into their status form.
func mapFindings(findings []finding.Finding) []pactov1.FindingStatus {
	out := make([]pactov1.FindingStatus, 0, len(findings))
	for _, f := range findings {
		st := pactov1.FindingStatus{
			Code:         string(f.Code),
			Severity:     string(f.Severity),
			Category:     string(f.Category),
			Subject:      fmt.Sprintf("%s/%s", f.Subject.Kind, f.Subject.Name),
			ContractPath: f.ContractPath,
			Message:      f.Message,
		}
		for _, er := range f.EvidenceRefs {
			st.EvidenceRefs = append(st.EvidenceRefs, pactov1.EvidenceRefStatus{
				Source:     er.Source,
				ObservedAt: er.ObservedAt,
				Collector:  er.Collector,
				DetectedAt: er.DetectedAt,
			})
		}
		out = append(out, st)
	}
	return out
}

// resetDerivedStatus clears all status fields that are recomputed each reconciliation.
// This prevents stale data from a previous reconciliation from surviving.
func (r *PactoReconciler) resetDerivedStatus(pacto *pactov1.Pacto) {
	pacto.Status.StatusFormat = 0
	pacto.Status.ContractStatus = ""
	pacto.Status.ResolutionPolicy = ""
	pacto.Status.Summary = nil
	pacto.Status.ContractVersion = ""
	pacto.Status.Contract = nil
	pacto.Status.Validation = nil
	pacto.Status.Resources = nil
	pacto.Status.Interfaces = nil
	pacto.Status.Configurations = nil
	pacto.Status.Dependencies = nil
	pacto.Status.Policies = nil
	pacto.Status.ObservedRuntime = nil
	pacto.Status.EvaluatedRevision = nil
	pacto.Status.Readiness = nil
	pacto.Status.Metadata = nil
	// Conditions are intentionally NOT wiped: they are sticky observations managed
	// by meta.SetStatusCondition (via setCondition), which preserves each condition's
	// LastTransitionTime while the status is unchanged and stamps ObservedGeneration
	// so a not-re-set condition is detectably stale. Wiping them reset every
	// LastTransitionTime to now on every reconcile.
	pacto.Status.Findings = nil
	pacto.Status.Capabilities = nil
	pacto.Status.EvaluationCoverage = nil
	pacto.Status.Externals = nil
	pacto.Status.ExternalsCoverage = nil
	pacto.Status.ExternalCatalog = ""
	// Callers are kept for their FirstSeen; until a runtime evaluation rewrites them, a coverage that was
	// reported reads unavailable, never as the complete list of an older evaluation. It keeps the refresh
	// interval, so delivery reads it as not evaluated rather than as a status the operator stopped writing.
	if c := pacto.Status.ObservedCallersCoverage; c != nil {
		pacto.Status.ObservedCallersCoverage = &pactov1.CallerCoverage{State: pactov1.CallerCoverageUnavailable, Reason: "not-evaluated", RefreshSeconds: c.RefreshSeconds}
	}
	// Egress is kept for its FirstSeen the same way, its coverage reading not evaluated with its node counts.
	if c := pacto.Status.ObservedEgressCoverage; c != nil {
		pacto.Status.ObservedEgressCoverage = &pactov1.EgressCoverage{
			CallerCoverage: pactov1.CallerCoverage{State: pactov1.CallerCoverageUnavailable, Reason: "not-evaluated", RefreshSeconds: c.RefreshSeconds},
			Nodes:          c.Nodes, NodesWithAgent: c.NodesWithAgent,
		}
	}
	// Preserve: CurrentRevision (set in step 7), ObservationWindows (temporal state, spec 9.5), LastReconciledAt/ObservedGeneration (set in finish)
}

// failReconciliation handles the common pattern for contract-level failures with phase-classified status
// (spec section 9.8): Invalid vs Unknown. The status parameter drives condition reason + summary;
// reason, when set, overrides the status's default ContractValid reason.
// prev is the status persisted by the previous reconciliation; its contract status gates the
// transition event (see emitContractStatusEvent) and the whole of it gates the write (see writeStatus).
func (r *PactoReconciler) failReconciliation(ctx context.Context, pacto *pactov1.Pacto, msg string, valResult *pactov1.ValidationResult, prev *pactov1.PactoStatus, status, reason string) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	r.markFailure(pacto, &loadFailure{msg: msg, validation: valResult, status: status, reason: reason})
	status = pacto.Status.ContractStatus

	if statusErr := r.writeStatus(ctx, pacto, prev); statusErr != nil {
		log.Error(statusErr, "Failed to update status")
		return ctrl.Result{}, statusErr
	}

	eventReason := pactov1.EventContractInvalid
	if status == pactov1.ContractStatusUnknown {
		eventReason = pactov1.EventContractUnavailable
	}
	r.emitContractStatusEvent(pacto, prev.ContractStatus, eventReason, msg)

	// Emit metrics
	metrics.RecordContractStatus(pacto.Namespace, pacto.Name, pacto.Status.ContractStatus)

	return ctrl.Result{RequeueAfter: r.requeueInterval(pacto)}, nil
}

// markFailure is the status half of failReconciliation: the ContractValid condition, the summary,
// the validation result and the contract status of a contract that could not be judged.
func (r *PactoReconciler) markFailure(pacto *pactov1.Pacto, f *loadFailure) {
	status := f.status
	switch status {
	case pactov1.ContractStatusInvalid:
		r.setCondition(pacto, pactov1.ConditionContractValid, metav1.ConditionFalse,
			cmp.Or(f.reason, pactov1.ReasonContractInvalid), f.msg)
		pacto.Status.Summary = &pactov1.Summary{ErrorCount: 1}
		// The contract was loaded and judged invalid -> record the validation result.
		pacto.Status.Validation = f.validation
	case pactov1.ContractStatusUnknown:
		r.setCondition(pacto, pactov1.ConditionContractValid, metav1.ConditionUnknown,
			cmp.Or(f.reason, pactov1.ReasonContractUnavailable), f.msg)
		pacto.Status.Summary = &pactov1.Summary{UnknownCount: 1}
		// Transient obtain-failure (spec section 9.8): the contract was never loaded, so leave
		// status.validation nil rather than asserting the contract IS invalid.
	default:
		// Fallback for unexpected status
		r.setCondition(pacto, pactov1.ConditionContractValid, metav1.ConditionFalse,
			pactov1.ReasonContractInvalid, f.msg)
		pacto.Status.Summary = &pactov1.Summary{ErrorCount: 1}
		pacto.Status.Validation = f.validation
		status = pactov1.ContractStatusInvalid
	}
	pacto.Status.ContractStatus = status
}

// loadErrorReason names a load failure the ContractValid condition reports with
// its own reason: a contract that leaves its pactoVersion, service.name or
// service.version implied is ContractUndeclared.
func loadErrorReason(err error) string {
	if errors.Is(err, contract.ErrUndeclaredContract) {
		return pactov1.ReasonContractUndeclared
	}
	return ""
}

// classifyLoadError maps OCI load errors to Invalid vs Unknown (spec section 9.8).
// Only the transient obtain-failures are enumerated; everything else — malformed ref,
// corrupt bundle, unsatisfiable constraint, any error pkg/oci grows later — is Invalid.
// Listing the Invalid side too was a second closed enumeration the compiler could not
// check, so a new transient type would have missed BOTH arms and still read Invalid.
func classifyLoadError(err error) string {
	var (
		unreachable *oci.RegistryUnreachableError
		unauthed    *oci.AuthenticationError
		notFound    *oci.ArtifactNotFoundError
	)
	if errors.As(err, &unreachable) || errors.As(err, &unauthed) || errors.As(err, &notFound) {
		return pactov1.ContractStatusUnknown
	}
	return pactov1.ContractStatusInvalid // fail-closed
}

// applyObservationWindowUpdates persists window updates into status.observationWindows (spec section 9.5).
// Upsert by (Kind, Subject); a nil FirstObservedNegativeAt removes/resets the entry. Windows whose key is
// NOT in declaredKeys (the assertion set of the CURRENT effective contract) are pruned, so removing an
// assertion drops its stale window instead of leaving it to fire a premature confirmed-negative or to grow
// status unbounded under churn. Still-declared entries that had no update this cycle are preserved.
func (r *PactoReconciler) applyObservationWindowUpdates(pacto *pactov1.Pacto, updates []observer.ObservationWindowUpdate, declaredKeys map[string]bool) {
	// Build a map of current windows keyed by (Kind/Subject)
	windowMap := make(map[string]*pactov1.ObservationWindow)
	for i := range pacto.Status.ObservationWindows {
		w := &pacto.Status.ObservationWindows[i]
		key := fmt.Sprintf("%s/%s", w.Kind, w.Subject)
		windowMap[key] = w
	}

	// Apply updates
	for _, u := range updates {
		key := fmt.Sprintf("%s/%s", u.Kind, u.Subject)
		if u.FirstObservedNegativeAt == nil {
			// Reset: remove the entry
			delete(windowMap, key)
		} else {
			// Upsert
			if existing, ok := windowMap[key]; ok {
				existing.FirstObservedNegativeAt = *u.FirstObservedNegativeAt
			} else {
				windowMap[key] = &pactov1.ObservationWindow{
					Kind:                    u.Kind,
					Subject:                 u.Subject,
					FirstObservedNegativeAt: *u.FirstObservedNegativeAt,
				}
			}
		}
	}

	// Prune windows for assertions no longer declared by the contract.
	for key := range windowMap {
		if !declaredKeys[key] {
			delete(windowMap, key)
		}
	}

	// Rebuild the slice from the map
	windows := make([]pactov1.ObservationWindow, 0, len(windowMap))
	for _, w := range windowMap {
		windows = append(windows, *w)
	}
	pacto.Status.ObservationWindows = windows
}

// declaredWindowKeys returns the set of observation-window keys (Kind/Subject) for every assertion the
// effective contract currently declares. Only these dimensions ever open a window, so any status window
// whose key is absent belongs to an assertion that was removed and must be pruned.
func declaredWindowKeys(c *contract.Contract) map[string]bool {
	keys := make(map[string]bool)
	for _, iface := range c.Interfaces {
		keys["interface/"+iface.Name] = true
	}
	for _, dep := range c.Dependencies {
		keys["dependency/"+dep.Name] = true
	}
	for _, cap := range c.Capabilities {
		keys["capability/"+cap.AssertionKey()] = true
	}
	for _, cfg := range c.Configurations {
		keys["configuration/"+cfg.Name] = true
	}
	return keys
}

// contractStatusDegraded reports whether a contract status is one a promotion gate
// should block on. Compliant and Reference are the healthy terminal states; the
// empty string means "not evaluated yet" and is deliberately NOT degraded, so a
// Pacto that is born non-compliant still emits its first warning event.
func contractStatusDegraded(status string) bool {
	switch status {
	case "", pactov1.ContractStatusCompliant, pactov1.ContractStatusReference:
		return false
	default:
		return true
	}
}

// contractStatusMessage renders the event body for a completed evaluation. Summary
// is set by every path that reaches finishReconciliation, but a nil one must still
// produce an event rather than silently drop the transition.
func contractStatusMessage(pacto *pactov1.Pacto) string {
	summary := pacto.Status.Summary
	if summary == nil {
		summary = &pactov1.Summary{}
	}
	return fmt.Sprintf("ContractStatus: %s, %s, %s",
		pacto.Status.ContractStatus, words.Count(summary.ErrorCount, "error", "errors"), words.Count(summary.WarningCount, "warning", "warnings"))
}

// emitContractStatusEvent records a contract-status event only when the status
// CHANGED since the reconciliation that last persisted it (prev, captured before
// resetDerivedStatus wiped it). The controller watches Deployments, ReplicaSets,
// StatefulSets, Jobs, CronJobs and Services, so an unguarded event fires once per
// workload status write — a rolling update alone produces dozens. warnReason is
// the reason for the degraded direction; recovery always uses EventContractRecovered.
// This mirrors the readiness gate guard (see reconcileReadiness).
func (r *PactoReconciler) emitContractStatusEvent(pacto *pactov1.Pacto, prev, warnReason, msg string) {
	current := pacto.Status.ContractStatus
	switch {
	case contractStatusDegraded(current) && current != prev:
		// Includes escalation between degraded states (Warning -> NonCompliant).
		r.Recorder.Event(pacto, corev1.EventTypeWarning, warnReason, msg)
	case !contractStatusDegraded(current) && contractStatusDegraded(prev):
		r.Recorder.Event(pacto, corev1.EventTypeNormal, pactov1.EventContractRecovered, msg)
	}
}

// finishReconciliation sets final metadata, persists status, and emits metrics.
// prev is the status persisted by the previous reconciliation; its contract
// status gates the transition event (see emitContractStatusEvent) and the whole
// of it gates the write (see writeStatus).
func (r *PactoReconciler) finishReconciliation(ctx context.Context, pacto *pactov1.Pacto, prev *pactov1.PactoStatus) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	if statusErr := r.writeStatus(ctx, pacto, prev); statusErr != nil {
		log.Error(statusErr, "Failed to update status")
		return ctrl.Result{}, statusErr
	}

	r.emitContractStatusEvent(pacto, prev.ContractStatus,
		pactov1.EventValidationFailed, contractStatusMessage(pacto))

	// Emit Prometheus metrics
	metrics.RecordContractStatus(pacto.Namespace, pacto.Name, pacto.Status.ContractStatus)

	log.Info("Reconciliation complete", "contractStatus", pacto.Status.ContractStatus)
	return ctrl.Result{RequeueAfter: r.requeueInterval(pacto)}, nil
}

// writeStatus persists the status only when it differs from prev, the status the
// previous reconciliation persisted, or when lastReconciledAt is older than half
// the check interval. Reconcile is re-entered on every write to every watched
// workload, so stamping lastReconciledAt unconditionally wrote the status on each
// of those events. The heartbeat keeps lastReconciledAt within one check interval
// of now, which is what delivery and the fleet read as a live operator. The
// evidence times each finding carries are stamped at observation, so they are
// left out of the comparison too and refresh with the heartbeat: compared, they
// wrote the status on every reconcile that fell in a new second.
func (r *PactoReconciler) writeStatus(ctx context.Context, pacto *pactov1.Pacto, prev *pactov1.PactoStatus) error {
	pacto.Status.ObservedGeneration = pacto.Generation
	now := metav1.Now()
	if prev != nil && prev.LastReconciledAt != nil && now.Sub(prev.LastReconciledAt.Time) < r.requeueInterval(pacto)/2 {
		pacto.Status.LastReconciledAt = prev.LastReconciledAt
		if equality.Semantic.DeepEqual(withoutEvidenceTimes(&pacto.Status), withoutEvidenceTimes(prev)) {
			return nil
		}
	}
	pacto.Status.LastReconciledAt = &now
	return r.Status().Update(ctx, pacto)
}

// withoutEvidenceTimes is a copy of st with every finding's evidence times blanked.
func withoutEvidenceTimes(st *pactov1.PactoStatus) *pactov1.PactoStatus {
	st = st.DeepCopy()
	for i := range st.Findings {
		for j := range st.Findings[i].EvidenceRefs {
			st.Findings[i].EvidenceRefs[j].ObservedAt = ""
			st.Findings[i].EvidenceRefs[j].DetectedAt = ""
		}
	}
	return st
}

func (r *PactoReconciler) requeueInterval(pacto *pactov1.Pacto) time.Duration {
	if pacto.Spec.CheckIntervalSeconds > 0 {
		return time.Duration(pacto.Spec.CheckIntervalSeconds) * time.Second
	}
	return 5 * time.Minute
}

// resolutionPolicy determines the OCI resolution policy from the ref shape.
// Returns empty string for inline contracts (no OCI ref).
func resolutionPolicy(ociRef string) string {
	if ociRef == "" {
		return ""
	}
	if oci.HasExplicitTag(ociRef) {
		if strings.Contains(ociRef, "@") {
			return pactov1.ResolutionPolicyPinnedDigest
		}
		return pactov1.ResolutionPolicyPinnedTag
	}
	return pactov1.ResolutionPolicyLatest
}

// --- Override application ---

// resolveOCIAuth reads a Secret and extracts OCI registry credentials.
// Supports opaque secrets (token or username+password) and kubernetes.io/dockerconfigjson secrets.
// For dockerconfigjson secrets, the registry is extracted from the OCI reference to select the
// matching auth entry.
// The read goes through APIReader (uncached, straight to the API server): a typed Get on
// the manager's client would lazily start a Secret informer, which holds every Secret's
// values (INV-5) and needs list and watch the operator is not granted.
func (r *PactoReconciler) resolveOCIAuth(ctx context.Context, namespace, secretName, ociRef string) (*authn.AuthConfig, error) {
	auth, _, err := r.resolveOCIAuthID(ctx, namespace, secretName, ociRef)
	return auth, err
}

// resolveOCIAuthID is [PactoReconciler.resolveOCIAuth] that also names the credentials it read,
// `<namespace>/<secret>@<resourceVersion>`, so a cache keyed by it never serves one Secret's pull to
// another, nor to the same Secret after it changed.
func (r *PactoReconciler) resolveOCIAuthID(ctx context.Context, namespace, secretName, ociRef string) (*authn.AuthConfig, string, error) {
	secret := &corev1.Secret{}
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: secretName}, secret); err != nil {
		if apierrors.IsForbidden(err) {
			return nil, "", &pullSecretNotGrantedError{Namespace: namespace, Name: secretName}
		}
		return nil, "", fmt.Errorf("secret %q not found: %w", secretName, err)
	}

	registry := credentials.RegistryFromRef(ociRef)
	auth, err := credentials.FromSecret(secret, registry)
	return auth, fmt.Sprintf("%s/%s@%s", namespace, secretName, secret.ResourceVersion), err
}

// pullSecretNotGrantedError is a pull Secret the operator has no grant to read.
type pullSecretNotGrantedError struct{ Namespace, Name string }

func (e *pullSecretNotGrantedError) Error() string {
	return fmt.Sprintf("the operator may not read Secret %s/%s", e.Namespace, e.Name)
}

// hint is the error with the grant that would let the operator read the Secret. A cluster-wide
// install is only told about controller.secretGrants, so it is never asked to narrow its fleet. A
// scoped operator only reconciles watched namespaces, where the chart grants secrets get, so the
// missing grant is that Role or its binding.
func (e *pullSecretNotGrantedError) hint(scoped bool) string {
	ref := e.Namespace + "/" + e.Name
	if scoped {
		return fmt.Sprintf("%s although it watches %s: check the chart's watch Role and RoleBinding in %s or list %s in controller.secretGrants", e, e.Namespace, e.Namespace, ref)
	}
	return fmt.Sprintf("%s: list %s in controller.secretGrants", e, ref)
}

// SetupWithManager sets up the controller with the Manager. Secrets are not watched: a watch needs
// list and watch on every Secret in scope, which a name-scoped grant cannot give. Every reconcile
// requeues after its check interval, so a rotated pull Secret is read within one interval.
func (r *PactoReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.APIReader = mgr.GetAPIReader()
	return ctrl.NewControllerManagedBy(mgr).
		// Generation only: a status write, the operator's own included, is not a
		// reason to reconcile again. Without the filter every write re-entered
		// Reconcile at once, which is why statuses were written in pairs.
		For(&pactov1.Pacto{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Owns(&pactov1.PactoRevision{}).
		Watches(&corev1.Service{}, enqueueForTarget(mgr.GetClient())).
		Watches(&appsv1.Deployment{}, enqueueForTarget(mgr.GetClient())).
		Watches(&appsv1.StatefulSet{}, enqueueForTarget(mgr.GetClient())).
		Watches(&appsv1.ReplicaSet{}, enqueueForTarget(mgr.GetClient())).
		Watches(&batchv1.Job{}, enqueueForTarget(mgr.GetClient())).
		Watches(&batchv1.CronJob{}, enqueueForTarget(mgr.GetClient())).
		Named("pacto").
		Complete(r)
}
