package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// DeliveryGroup is the API group of the delivery CRDs.
const DeliveryGroup = "delivery.pacto.trianalab.io"

// Delivery resources the client reads and writes.
var (
	gvrOCIRepository = schema.GroupVersionResource{Group: "source.toolkit.fluxcd.io", Version: "v1", Resource: "ocirepositories"}
	gvrKustomization = schema.GroupVersionResource{Group: "kustomize.toolkit.fluxcd.io", Version: "v1", Resource: "kustomizations"}
	gvrHelmRelease   = schema.GroupVersionResource{Group: "helm.toolkit.fluxcd.io", Version: "v2", Resource: "helmreleases"}
	gvrApplication   = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "applications"}
	gvrSelfAccess    = schema.GroupVersionResource{Group: "authorization.k8s.io", Version: "v1", Resource: "selfsubjectaccessreviews"}
	gvrSubjectAccess = schema.GroupVersionResource{Group: "authorization.k8s.io", Version: "v1", Resource: "subjectaccessreviews"}
	gvrSelfRules     = schema.GroupVersionResource{Group: "authorization.k8s.io", Version: "v1", Resource: "selfsubjectrulesreviews"}
	gvrNamespaces    = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
	gvrConfigMaps    = schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}
	gvrLeases        = schema.GroupVersionResource{Group: "coordination.k8s.io", Version: "v1", Resource: "leases"}
)

// recordFinalizer is the finalizer admission requires on every Operation.
const recordFinalizer = "delivery.pacto.trianalab.io/record"

// DeliveryRegistry is the registry access a delivery client needs: the
// promoter's read-only access, plus listing and resolving tags so a refusal
// can name the digest a tag points at and an interface reference reads an
// offering's newest release. *oci.Client implements it.
type DeliveryRegistry = delivery.OfferingRegistry

// Delivery is the client side of Pacto delivery: plan, propose, get, cancel and
// approve against a cluster running the pacto-delivery promoter. It computes
// plans with the same pure function the promoter runs, so a plan predicts what
// the promoter will do with the same cluster and registry state.
type Delivery struct {
	Dynamic dynamic.Interface
	// PodLog reads the newest tail lines of pod in ns as the caller (the
	// pod's log subresource); nil reads none.
	PodLog func(ctx context.Context, ns, pod string, tail int) (string, error)
	// Registry returns a registry client that reaches insecureHosts over HTTP.
	Registry func(insecureHosts ...string) DeliveryRegistry
	// Policy classifies the caller when the promoter's policy is not
	// published; ControllerUser is unused on the client.
	Policy delivery.ClassPolicy
	// PolicyNamespace is where the chart's delivery section publishes the promoter's
	// ClassPolicy (delivery.PolicyConfigMap); empty uses Policy as is.
	PolicyNamespace string
	// Detected is what the operator detected (--detected): k8s:<ns>/<name>
	// of its ConfigMap or a file. Its advertised installation key is the
	// operator's signer, which never makes a publisher; "" reads none.
	Detected string
	Now      func() time.Time
	// Records opens repositories to read operation records from; nil reads
	// none, and history comes from the cluster only.
	Records RecordRepo
	// Trust verifies records; nil lists them unverified and says so.
	Trust *delivery.TrustConfig
	// Streams caches verified record streams across calls; nil reads them
	// afresh every time. A long-lived host (the dashboard) keeps one.
	Streams *StreamCache
	// Scope says which kinds the cluster serves namespaced, behind
	// delivery.BuiltinScope (DiscoveryScope); nil knows only the built-in
	// kinds.
	Scope delivery.ScopeFunc
	// Infra tells which kinds are infrastructure Crossplane manages
	// (DiscoveryScope); nil tells them by group only.
	Infra delivery.InfraFunc
	// Versions maps an API group (DeliveryGroup, k8sclient.PactoGroup) to the
	// version the cluster serves; a group it leaves out is addressed at v1.
	// A chart-6 cluster serves only v1alpha1.
	Versions map[string]string
	// ServedVersions answers Versions on first use when Versions is nil, so
	// a client that never reaches the cluster never asks discovery.
	ServedVersions func() map[string]string
	// Members are the hub's members a promote in an environment projects
	// onto beyond the hub's own Pactos (Service.PlanMembers); nil reads
	// none.
	Members func(ctx context.Context, environment string, known map[string]bool) delivery.Members
	// PeerStages are the Stages of a service in an environment the hub's
	// members record, read as the promoter reads them for pacto.waves
	// (Service.PlanPeerStages); nil reads none.
	PeerStages func(ctx context.Context, svc delivery.ServiceRef, environment string) ([]delivery.StageObject, error)
	// Offerings checks the signatures of the offerings a provision plan
	// names, as the promoter does; nil checks none, so every offering's
	// acceptance is unknown and the plan asks a person.
	Offerings func(ctx context.Context, refs []string) []delivery.OfferingRevision
	// AdapterProofs reads the conformance proofs of the adapters a
	// provision plan binds, under the installation's trust; nil reads none,
	// so every adapter's conformance is unknown and the plan asks a person.
	AdapterProofs func(ctx context.Context, refs []string) []delivery.AdapterProofs
	// Interfaces resolves the configurations a provision plan reads that
	// reference a canonical interface, as the promoter does; nil reads no
	// platform map, so each of them is unknown and the plan asks a person.
	Interfaces func(ctx context.Context) delivery.InterfaceReader
	// Vulnerabilities reads the evidence attached to the images of a
	// promote's incoming revision and the exceptions that cover it, as the
	// promoter does; nil reads none, so a gated promote is Unknown.
	Vulnerabilities func(ctx context.Context, to delivery.Revision) (vuln.Evidence, []vuln.Exception)
	// ApplierSources reads the data source instances the installation's
	// registry holds (Service.ApplierSources), for the applier overlaps a
	// status row names; nil reads none.
	ApplierSources func(ctx context.Context) ([]block.Source, error)
	// TrustedRoot is the Sigstore trusted_root.json file CheckOfferings
	// verifies offering signatures with, the installation's
	// delivery.publishers.trustedRoot the promoter verifies with; empty is
	// public-good Sigstore.
	TrustedRoot string
	// Provisioned reads the provisioning reports and why they are read in
	// part; nil reads none, so the plan cannot tell who else uses a
	// resource.
	Provisioned func(ctx context.Context) ([]fleet.RawProvisioning, string)
	// ClusterID reads the uid of the cluster Dynamic reads with the server's
	// own credentials, for a caller whose token may not read kube-system: the
	// promoter names that cluster in every change it plans, so a client plan
	// without it would never match the digest. nil, or not ok, reads it with
	// the caller's token.
	ClusterID func(ctx context.Context) (string, bool)
	// Namespaces lists the cluster's namespace names with the server's own
	// credentials, for a caller who may list neither Stages nor namespaces
	// cluster-wide: a walk then reads each namespace as the caller and
	// leaves out, without naming them, those the caller may not list Stages
	// in, as the dashboard's delivery views do. nil walks only the
	// namespaces the caller may list.
	Namespaces func(ctx context.Context) ([]string, error)
}

// gvr is resource of group at the version the cluster serves (Versions).
func (d *Delivery) gvr(group, resource string) schema.GroupVersionResource {
	versions := d.Versions
	if versions == nil && d.ServedVersions != nil {
		versions = d.ServedVersions()
	}
	return schema.GroupVersionResource{Group: group, Version: cmp.Or(versions[group], "v1"), Resource: resource}
}

// Caller is who the apiserver says is calling, and when they last logged in.
type Caller = delivery.Caller

// WhoAmI asks the apiserver who the caller is (a SelfSubjectReview), so an
// operation's actor is exactly what admission will compare it with.
func (d *Delivery) WhoAmI(ctx context.Context) (Caller, error) {
	// The policy is read while the apiserver says who the caller is: a new
	// person's first view waited on the two one after the other.
	type read struct {
		p   delivery.ClassPolicy
		err error
	}
	policy := make(chan read, 1)
	go func() { p, err := d.classPolicy(ctx); policy <- read{p, err} }()
	who, extra, err := authn.ReviewSelf(ctx, d.Dynamic)
	if err != nil {
		return Caller{}, fmt.Errorf("asking the apiserver who you are: %w", err)
	}
	pr := <-policy
	if pr.err != nil {
		logging.LoggerFromContext(ctx).Warn("the delivery identity policy is not readable; classifying with the defaults",
			"namespace", d.PolicyNamespace, "configMap", delivery.PolicyConfigMap, "error", pr.err)
	}
	c := Caller{Identity: delivery.Identity{User: who.User, Groups: who.Groups}, Policy: pr.p}
	if pr.err != nil {
		c.PolicyErr = pr.err.Error()
		if apierrors.IsNotFound(pr.err) {
			c.PolicyErr += "; the ConfigMap " + delivery.PolicyConfigMap + " is not in " + d.PolicyNamespace +
				": pass --delivery-namespace with the namespace the chart's delivery.namespace names"
		}
	}
	c.Class, c.ClassSource = c.Policy.ClassifyBy(c.Identity)
	if v := extra[authn.AuthTimeExtra]; len(v) > 0 {
		c.AuthTime = v[0]
	}
	return c, nil
}

// Can asks the apiserver whether the caller may verb resource of the
// delivery API group in ns: a SelfSubjectAccessReview, which anyone may ask.
func (d *Delivery) Can(ctx context.Context, verb, resource, ns string) (bool, error) {
	review := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectAccessReview",
		"spec": map[string]any{"resourceAttributes": map[string]any{
			"namespace": ns, "verb": verb, "group": DeliveryGroup, "resource": resource}},
	}}
	out, err := d.Dynamic.Resource(gvrSelfAccess).Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return false, fmt.Errorf("asking the apiserver whether you may %s %s in %s: %w", verb, resource, ns, err)
	}
	allowed, _, _ := unstructured.NestedBool(out.Object, "status", "allowed")
	return allowed, nil
}

// WorkloadAccess asks the apiserver whether the caller may update w in ns,
// the default approver rule: a SelfSubjectAccessReview with the caller's own
// credentials. A review that fails, one the authorizers could not evaluate,
// or a kind with no resource, is unverified, never allowed.
func (d *Delivery) WorkloadAccess(ctx context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	a, group := delivery.AccessFor(delivery.StageSpec{Workload: &w}, ns)
	if a.Unverified != "" {
		return a
	}
	return d.selfReview(ctx, a, group)
}

// selfReview asks the apiserver whether the caller may do a, a resource of
// group: allowed, refused, or unverified with why.
func (d *Delivery) selfReview(ctx context.Context, a delivery.WorkloadAccess, group string) delivery.WorkloadAccess {
	ns := a.Namespace
	a.Source = delivery.AccessBySelfReview
	review := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectAccessReview",
		"spec": map[string]any{"resourceAttributes": map[string]any{
			"namespace": ns, "verb": "update", "group": group, "resource": a.Resource, "name": a.Name}},
	}}
	out, err := d.Dynamic.Resource(gvrSelfAccess).Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		a.Unverified = "the SelfSubjectAccessReview failed: " + err.Error()
		return a
	}
	a.Allowed, _, _ = unstructured.NestedBool(out.Object, "status", "allowed")
	// An authorizer that errored may have allowed: a refusal that carries an
	// evaluation error is no answer.
	if e, _, _ := unstructured.NestedString(out.Object, "status", "evaluationError"); !a.Allowed && e != "" {
		a.Unverified = "the SelfSubjectAccessReview could not be evaluated: " + e
		return a
	}
	a.At = d.Now().UTC().Format(time.RFC3339)
	return a
}

// WorkloadAccessByNamespace is WorkloadAccess for many workloads: one
// SelfSubjectRulesReview per namespace answers every workload there, so a
// view that names hundreds of workloads asks once per namespace. Where the
// rules may be incomplete (an authorizer that cannot list them, such as a
// webhook) or the review fails, each workload is asked with WorkloadAccess.
// ponytail: one lock across the review, per-namespace waiting if callers
// ever ask many namespaces at once.
func (d *Delivery) WorkloadAccessByNamespace() func(ctx context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
	var mu sync.Mutex
	byNS := map[string][]resourceRule{}
	return func(ctx context.Context, ns string, w delivery.WorkloadRef) delivery.WorkloadAccess {
		mu.Lock()
		rules, asked := byNS[ns]
		if !asked {
			rules = d.resourceRules(ctx, ns)
			byNS[ns] = rules
		}
		mu.Unlock()
		a, group := delivery.AccessFor(delivery.StageSpec{Workload: &w}, ns)
		if rules == nil || a.Unverified != "" {
			return d.WorkloadAccess(ctx, ns, w)
		}
		a.Source, a.At = delivery.AccessBySelfReview, d.Now().UTC().Format(time.RFC3339)
		a.Allowed = slices.ContainsFunc(rules, func(r resourceRule) bool { return r.allows("update", group, a.Resource, a.Name) })
		return a
	}
}

// resourceRule is one RBAC rule a SelfSubjectRulesReview returns.
type resourceRule struct {
	Verbs         []string `json:"verbs"`
	APIGroups     []string `json:"apiGroups"`
	Resources     []string `json:"resources"`
	ResourceNames []string `json:"resourceNames"`
}

// allows matches the way RBAC does: "*" matches any verb, group or
// resource, and no resourceNames matches every name.
func (r resourceRule) allows(verb, group, resource, name string) bool {
	in := func(vs []string, v string) bool { return slices.Contains(vs, v) || slices.Contains(vs, "*") }
	return in(r.Verbs, verb) && in(r.APIGroups, group) && in(r.Resources, resource) &&
		(len(r.ResourceNames) == 0 || slices.Contains(r.ResourceNames, name))
}

// resourceRules are the caller's rules in ns, or nil when only a
// SelfSubjectAccessReview can answer: the review failed, could not be
// evaluated or may be incomplete.
func (d *Delivery) resourceRules(ctx context.Context, ns string) []resourceRule {
	out, err := d.Dynamic.Resource(gvrSelfRules).Create(ctx, &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectRulesReview", "spec": map[string]any{"namespace": ns}}}, metav1.CreateOptions{})
	if err != nil {
		return nil
	}
	var st struct {
		ResourceRules   []resourceRule `json:"resourceRules"`
		Incomplete      bool           `json:"incomplete"`
		EvaluationError string         `json:"evaluationError"`
	}
	if raw, ok := out.Object["status"].(map[string]any); !ok || runtime.DefaultUnstructuredConverter.FromUnstructured(raw, &st) != nil ||
		st.Incomplete || st.EvaluationError != "" {
		return nil
	}
	return append([]resourceRule{}, st.ResourceRules...) // never nil: nil means ask each workload
}

// classPolicy is the promoter's published ClassPolicy, or Policy when it is
// not published or, with the reason, cannot be read. Admission and the
// promoter decide anyway; this only shapes what a client offers.
// ponytail: read on every WhoAmI; cache it if the extra GET ever shows up.
func (d *Delivery) classPolicy(ctx context.Context) (delivery.ClassPolicy, error) {
	if d.PolicyNamespace == "" {
		return d.Policy, nil
	}
	var cm struct {
		Data map[string]string `json:"data"`
	}
	err := getInto(ctx, d.Dynamic.Resource(gvrConfigMaps).Namespace(d.PolicyNamespace), delivery.PolicyConfigMap, &cm)
	if err == nil {
		var p delivery.ClassPolicy
		if p, err = delivery.ParseClassPolicy([]byte(cm.Data[delivery.PolicyKey])); err == nil {
			return p, nil
		}
	}
	return d.Policy, err
}

func getInto[T any](ctx context.Context, ri dynamic.ResourceInterface, name string, into *T) error {
	u, err := ri.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return err
	}
	b, _ := u.MarshalJSON()
	return json.Unmarshal(b, into)
}

// listInto lists what in ns ("" for every namespace), only the objects
// fieldSelector (when set) matches.
func listInto[T any](ctx context.Context, r dynamic.NamespaceableResourceInterface, ns, what string, fieldSelector ...string) ([]T, error) {
	var ri dynamic.ResourceInterface = r
	if ns != "" {
		ri = r.Namespace(ns)
	}
	list, err := ri.List(ctx, metav1.ListOptions{FieldSelector: strings.Join(fieldSelector, ",")})
	if err != nil {
		return nil, clusterRefusal(strings.ToLower(what), "listing "+what+" in "+cmp.Or(ns, "every namespace"), err)
	}
	// Converted from the decoded objects, not written back to JSON and read
	// again: on a list of thousands that round trip was most of the work.
	out := make([]T, len(list.Items))
	for i := range list.Items {
		_ = runtime.DefaultUnstructuredConverter.FromUnstructured(list.Items[i].Object, &out[i]) // a malformed item stays partly read, as before
	}
	return out, nil
}

// Stages lists the Stages in a namespace, or in every namespace for "".
func (d *Delivery) Stages(ctx context.Context, ns string) ([]delivery.StageObject, error) {
	return listInto[delivery.StageObject](ctx, d.Dynamic.Resource(d.gvr(DeliveryGroup, "stages")), ns, "Stages")
}

// OperationsNotSucceeded lists the Operations in ns ("" for all) that did
// not conclude Succeeded: held, in flight, failed, errored, rejected or
// cancelled. On a cluster that has run delivery a while, the ones it leaves
// out are nearly all of them.
func (d *Delivery) OperationsNotSucceeded(ctx context.Context, ns string) ([]delivery.OperationObject, error) {
	return d.operationsWhere(ctx, ns, fields.OneTermNotEqualSelector("status.outcome", string(delivery.Succeeded)),
		func(o delivery.OperationObject) bool { return o.Status.Outcome != delivery.Succeeded })
}

// operationsWhere lists the Operations in ns that keep says yes to, asking
// the apiserver to filter with sel, the same test over a selectable field of
// the Operation CRD. A cluster whose CRD predates that field refuses the
// selector; the whole list is then filtered here, so the answer is the same
// either way.
func (d *Delivery) operationsWhere(ctx context.Context, ns string, sel fields.Selector, keep func(delivery.OperationObject) bool) ([]delivery.OperationObject, error) {
	r := d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations"))
	ops, err := listInto[delivery.OperationObject](ctx, r, ns, "Operations", sel.String())
	if apierrors.IsBadRequest(err) {
		ops, err = listInto[delivery.OperationObject](ctx, r, ns, "Operations")
	}
	return slices.DeleteFunc(ops, func(o delivery.OperationObject) bool { return !keep(o) }), err
}

// Describe reads what one of a Stage's artifact digests carries: the
// contract it names and that contract. Failures are in Revision.Err.
func (d *Delivery) Describe(ctx context.Context, stage *delivery.StageObject, digest string) delivery.Revision {
	repo, reg, err := d.applyRegistry(ctx, stage)
	if err != nil {
		return delivery.Revision{Digest: digest, Err: err.Error()}
	}
	return delivery.ResolveRevision(ctx, reg, repo, digest)
}

// Stage reads one Stage. A Stage the cluster does not hold is NoStage, and
// the error still wraps the apiserver's NotFound.
func (d *Delivery) Stage(ctx context.Context, ns, name string) (*delivery.StageObject, error) {
	s := &delivery.StageObject{}
	if err := getInto(ctx, d.Dynamic.Resource(d.gvr(DeliveryGroup, "stages")).Namespace(ns), name, s); err != nil {
		if apierrors.IsNotFound(err) {
			err = fmt.Errorf("%w (%w)", refusal.New(refusal.NoStage, "stage", "no Stage "+name+" in namespace "+ns), err)
		}
		return nil, fmt.Errorf("reading Stage %s/%s: %w", ns, name, err)
	}
	return s, nil
}

// Get reads one Operation.
func (d *Delivery) Get(ctx context.Context, ns, name string) (*delivery.OperationObject, error) {
	o := &delivery.OperationObject{}
	if err := getInto(ctx, d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations")).Namespace(ns), name, o); err != nil {
		return nil, fmt.Errorf("reading Operation %s/%s: %w", ns, name, err)
	}
	return o, nil
}

// PlanStaleError is a propose refused because its intent digest is not the
// one this request has now. Plan is the fresh plan; Differs names the
// parameter that explains the difference when Pacto can tell (the propose
// passes a reason or an on-behalf-of person the plan did not have), and
// Spec is what the request asks now.
type PlanStaleError struct {
	Plan    delivery.PlanAnswer
	Spec    delivery.OperationSpec
	Differs string
}

func (e *PlanStaleError) Error() string {
	if e.Differs != "" {
		return string(refusal.PlanStale) + ": you planned with no " + e.Differs + ", and this propose passes one. The intent digest binds the " +
			e.Differs + ", so pass the same value you planned with, or propose with the fresh plan's intent digest " + e.Plan.IntentDigest
	}
	behalf := ""
	if e.Spec.OnBehalfOf != nil {
		behalf = e.Spec.OnBehalfOf.User
	}
	return fmt.Sprintf(string(refusal.PlanStale)+": the intent digest you passed is not this request's (now %s). It binds the type, Stage, from, to, "+
		"reason, on-behalf-of person and the Stage's policy. This request passes reason %q and on-behalf-of %q: if you planned "+
		"with other values, propose with those; otherwise the Stage changed since you planned, so review the fresh plan and propose again",
		e.Plan.IntentDigest, e.Spec.Reason, behalf)
}

// PrincipalError is the client's own refusal of an agent proposal that names
// no person it acts for, itself, a service account, a system user or the promoter: the
// promoter would reject it, so it never reaches the cluster.
// It is the catalog refusal at --on-behalf-of, whose code is the one
// delivery.AdmitPrincipal answered.
type PrincipalError struct {
	*refusal.Refusal
	Agent string
}

func (e *PrincipalError) Error() string {
	return fmt.Sprintf("refused: an agent (%s) proposed this change; %s\n  fix: pass the person who asked for it with --on-behalf-of (MCP on_behalf_of)", e.Agent, e.Message)
}

// Unwrap is the refusal, so refusal.As finds it.
func (e *PrincipalError) Unwrap() error { return e.Refusal }

// Plan builds the operation a request describes and plans it, with what the
// plan means for the caller.
func (d *Delivery) Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, delivery.OperationSpec, error) {
	req, err := d.local(ctx, req)
	if err != nil {
		return delivery.PlanAnswer{}, delivery.OperationSpec{}, err
	}
	plan, spec, _, _, err := d.plan(ctx, req)
	return plan, spec, err
}

// local is req on this cluster: a member request (delivery.LocalRequest)
// promotes this cluster's one Stage of its service and environment, the
// cluster its own only member; any other request is unchanged. Callers
// that read a hub's members plan member requests over them instead.
func (d *Delivery) local(ctx context.Context, req delivery.Request) (delivery.Request, error) {
	if !req.MemberMode() {
		return req, nil
	}
	stages, err := d.Stages(ctx, req.Namespace)
	if err != nil {
		return req, err
	}
	return delivery.LocalRequest(req, stages)
}

// plan is Plan, plus the Stage it planned against and the caller it planned
// as.
func (d *Delivery) plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, delivery.OperationSpec, *delivery.StageObject, Caller, error) {
	stage, err := d.Stage(ctx, req.Namespace, req.Stage)
	if err != nil {
		return delivery.PlanAnswer{}, delivery.OperationSpec{}, nil, Caller{}, err
	}
	caller, err := d.WhoAmI(ctx)
	if err != nil {
		return delivery.PlanAnswer{}, delivery.OperationSpec{}, nil, Caller{}, err
	}
	spec, err := d.spec(ctx, req, stage, caller)
	if err != nil {
		return delivery.PlanAnswer{}, delivery.OperationSpec{}, nil, Caller{}, err
	}
	// An unreadable policy leaves whether the promoter inspects unknown: the
	// plan says so, and never plans as if the inspector were off.
	in, err := delivery.AssemblePlanInput(ctx, planSources{d: d, stage: stage}, spec, *stage, caller.Class, d.Now(), caller.Policy.ManifestInspector || caller.PolicyErr != "")
	if err != nil {
		return delivery.PlanAnswer{}, delivery.OperationSpec{}, nil, Caller{}, err
	}
	in.Managed = stage.Metadata.Labels[delivery.ManagedLabel] == delivery.ManagedBy
	if caller.PolicyErr != "" && in.Manifests != nil {
		in.Manifests = func(context.Context) delivery.ManifestInspection {
			return delivery.ManifestInspection{Namespace: stage.Metadata.Namespace,
				Unread: []string{"the published policy could not be read, so whether the manifest inspector runs is unknown: " + caller.PolicyErr}}
		}
	}
	in.RequireOwnerTeam, in.Gates, in.RefuseRawInfra = caller.Policy.RequireOwnerTeam, caller.Policy.PlanGates(), caller.Policy.RefuseRawInfra
	in.VulnerabilityDefaults = caller.Policy.Vulnerabilities
	in.BreakGlassMinutes = caller.Policy.BreakGlassMinutes
	// Production reads the declared ladder the promoter publishes (the
	// platform map, or the chart seed until one is published), as the
	// promoter does. A ladder the caller cannot read is unknown: the floor
	// then asks a person, as the promoter does without one.
	view, _ := d.ladderView(ctx, cmp.Or(d.PolicyNamespace, delivery.PolicyNamespace)) //nolint:errcheck // unknown, never an error
	in.ProductionEnvironments = slices.Concat(caller.Policy.ProductionEnvironments, view.Production())
	if caller.PolicyErr != "" {
		in.ProductionUnknown = "the delivery policy is unreadable: " + caller.PolicyErr
	}
	if spec.Type == delivery.TypeProvision {
		in.Production, in.Ladder = view.Production(), view.Rungs()
	}
	plan := delivery.PlanFor(ctx, in)
	if delivery.HandsOffIntent(spec.Type) && plan.Provision != nil && spec.Params.PlanDigest == "" {
		// The approval binds the exact changes, as on a provision the promoter raises.
		spec.Params.PlanDigest = delivery.ProvisionPlanDigest(plan.Provision.Changes)
		spec.IntentDigest = delivery.IntentDigest(spec, stage.Spec)
		plan.IntentDigest = spec.IntentDigest
	}
	if spec.Facet == delivery.FacetPointer && spec.Params.To != "" {
		plan.Precedent = d.precedent(ctx, stage, spec.Params.To)
	}
	return delivery.AnswerPlan(plan, caller.Class, stage.Spec), spec, stage, caller, nil
}

// Candidates lists the versions a Stage may be promoted to, newest first:
// what its candidate source offers that pacto publish published, with the
// version each contract declares.
func (d *Delivery) Candidates(ctx context.Context, ns, name string) (*delivery.CandidateVersions, error) {
	stage, err := d.Stage(ctx, ns, name)
	if err != nil {
		return nil, err
	}
	c, err := d.candidates(ctx, stage)
	return &c, err
}

func (d *Delivery) candidates(ctx context.Context, stage *delivery.StageObject) (delivery.CandidateVersions, error) {
	up, why, err := planSources{d: d}.Upstream(ctx, *stage)
	if err != nil {
		return delivery.CandidateVersions{}, err
	}
	return delivery.ListCandidates(ctx, *stage, up, why, func(ctx context.Context, digest string) delivery.Revision {
		return d.Describe(ctx, stage, digest)
	}), nil
}

// planSources is delivery.PlanSources over the client's own reads, so a plan
// gathers its input exactly as the promoter does.
// planSources reads a plan's input through d; stage, when set, is the Stage
// the plan is for, whose status names the promoter's cluster.
type planSources struct {
	d     *Delivery
	stage *delivery.StageObject
}

// ReplicaMax is the most replicas the Stage's namespace has room for under
// its tightest pod quota (delivery.ReplicaBound), the bound the day-2 facts
// read serves as max: false with no quota bounding pods, or none read.
func (p planSources) ReplicaMax(ctx context.Context, stage delivery.StageObject) (int, bool) {
	q, err := p.d.Quota(ctx, stage.Metadata.Namespace, stage.Spec.WorkloadOf())
	if err != nil || q == nil {
		return 0, false
	}
	return q.MaxReplicas(), true
}

// Backups lists the backups in ns, so the restore gate reads the inventory
// the restore dialog lists (delivery.BackupSource).
func (p planSources) Backups(ctx context.Context, ns string) ([]delivery.Backup, error) {
	return p.d.Backups(ctx, ns)
}

// ContinuousLogs lists the continuous logs in ns, so the restore gate
// judges a point in time by the record the restore dialog reads.
func (p planSources) ContinuousLogs(ctx context.Context, ns string) ([]fleet.ContinuousLog, error) {
	return p.d.ContinuousLogs(ctx, ns)
}

func (p planSources) Revisions(ctx context.Context, stage delivery.StageObject, from, to string) (delivery.Revision, delivery.Revision) {
	repo, reg, err := p.d.applyRegistry(ctx, &stage)
	if err != nil {
		return delivery.Revision{Digest: from, Err: err.Error()}, delivery.Revision{Digest: to, Err: err.Error()}
	}
	return delivery.ResolveRevision(ctx, reg, repo, from), delivery.ResolveRevision(ctx, reg, repo, to)
}

func (p planSources) Pactos(ctx context.Context) ([]delivery.PactoView, error) {
	return p.d.pactos(ctx)
}

// Contract reads a consumer contract reference with the registry client of
// the Stage's apply repository, as the promoter does.
// LastProvisioned is what the Stage's last succeeded provision handed off.
func (p planSources) LastProvisioned(ctx context.Context, stage delivery.StageObject) (string, error) {
	ops, err := p.d.operationsWhere(ctx, stage.Metadata.Namespace, fields.AndSelectors(
		fields.OneTermEqualSelector("spec.stage", stage.Metadata.Name), fields.OneTermEqualSelector("status.outcome", string(delivery.Succeeded))),
		func(o delivery.OperationObject) bool {
			return o.Spec.Stage == stage.Metadata.Name && o.Status.Outcome == delivery.Succeeded && o.Spec.Type == delivery.TypeProvision && o.Spec.Params.Sandbox == nil &&
				o.Metadata.Annotations[delivery.NoIntentAnnotation] == ""
		})
	if err != nil {
		return "", err
	}
	last, seq := "", int64(-1)
	for _, o := range ops {
		if o.Status.Seq > seq {
			last, seq = o.Spec.Params.To, o.Status.Seq
		}
	}
	return last, nil
}

// noEvidenceReader is why a client plan read no vulnerability evidence.
const noEvidenceReader = "this client reads no vulnerability evidence"

// Vulnerabilities reads to's evidence with Delivery.Vulnerabilities; with
// none configured it is unread, never clean.
func (p planSources) Vulnerabilities(ctx context.Context, _ delivery.StageObject, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	if p.d.Vulnerabilities == nil {
		return vuln.Evidence{Err: noEvidenceReader}, nil
	}
	return p.d.Vulnerabilities(ctx, to)
}

// ErrorBudget is the budget the promoter last read for the Stage
// (status.errorBudget) when it is from source, or source is "": a client
// holds no SLO source credentials, so it reads none of its own, and any
// other budget is unknown.
func (p planSources) ErrorBudget(_ context.Context, stage delivery.StageObject, source string) delivery.ErrorBudget {
	if b := stage.Status.ErrorBudget; b != nil && (source == "" || source == b.Source) {
		return *b
	}
	what := "the error budget"
	if source != "" {
		what += " from " + source
	}
	return delivery.ErrorBudget{Completeness: delivery.BudgetUnknown, Provenance: "observed", AsOf: p.d.Now().UTC().Format(time.RFC3339),
		Why: "the promoter has not read " + what + " for this Stage, and this client reads no SLO source"}
}

// Namespace reads a restore's target namespace with the caller's own
// credentials: what the caller may not read is unknown, never empty.
func (p planSources) Namespace(ctx context.Context, name string) delivery.NamespaceView {
	if _, err := p.d.Dynamic.Resource(schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}).Get(ctx, name, metav1.GetOptions{}); err != nil {
		if apierrors.IsNotFound(err) {
			return delivery.NamespaceView{}
		}
		return delivery.NamespaceView{Why: refusal.Cause(ctx, err)}
	}
	v := delivery.NamespaceView{Exists: true}
	for _, k := range delivery.RestoreKinds {
		l, err := p.d.Dynamic.Resource(schema.GroupVersionResource{Group: k.Group, Version: k.Version, Resource: k.Resource}).Namespace(name).List(ctx, metav1.ListOptions{})
		if err != nil {
			return delivery.NamespaceView{Exists: true, Why: "listing " + k.Resource + ": " + refusal.Cause(ctx, err)}
		}
		for _, o := range l.Items {
			v.Objects = append(v.Objects, k.Kind+"/"+o.GetName())
		}
	}
	return v
}

func (p planSources) Contract(ctx context.Context, stage delivery.StageObject, ref string) delivery.Revision {
	_, reg, err := p.d.applyRegistry(ctx, &stage)
	if err != nil {
		return delivery.Revision{ContractRef: ref, Err: err.Error()}
	}
	return delivery.ResolveContract(ctx, reg, ref)
}

// noProvisioningReports is why a client plan reads no provisioning reports.
const noProvisioningReports = "this client reads no provisioning reports"

// AdapterProofs reads the adapters' conformance proofs with the
// configured reader; with none every adapter's conformance is unknown.
func (p planSources) AdapterProofs(ctx context.Context, _ delivery.StageObject, refs []string) []delivery.AdapterProofs {
	if p.d.AdapterProofs == nil {
		return delivery.UnreadProofs(refs, "this client reads no conformance proofs, and the promoter reads them once the operation is proposed")
	}
	return p.d.AdapterProofs(ctx, refs)
}

// DetectedInterfaces is Delivery.Interfaces for the installation the
// operator's detection at ref advertises: its platform map and the
// offerings published under its registry, read through reg with the
// promoter's resolver (delivery.RegistryInterfaces); nil without ref.
func DetectedInterfaces(dyn dynamic.Interface, ref string, reg DeliveryRegistry, now func() time.Time) func(context.Context) delivery.InterfaceReader {
	if ref == "" {
		return nil
	}
	return func(ctx context.Context) delivery.InterfaceReader {
		registry, err := AdvertisedRegistry(ctx, dyn, ref, now)
		switch {
		case err != nil:
			return delivery.InterfaceReader{Why: refusal.Cause(ctx, err)}
		case registry == "":
			return delivery.InterfaceReader{Why: "the detection " + ref + " advertises no registry"}
		}
		// ponytail: the client reads the newest map without checking its
		// approver signature, which the promoter checks: a forged map can
		// skew a prediction, never a provision. Verify here if a client
		// plan ever gates.
		m, _, err := NewService(nil, nil).InstalledMap(ctx, registry)
		why := ""
		if err != nil {
			why = err.Error()
		}
		return delivery.RegistryInterfaces(m, why, registry, reg)
	}
}

// Interfaces reads with Delivery.Interfaces; with none every interface
// reference is unknown.
func (p planSources) Interfaces(ctx context.Context, _ delivery.StageObject) delivery.InterfaceReader {
	if p.d.Interfaces == nil {
		return delivery.InterfaceReader{Why: "this client reads no platform map"}
	}
	return p.d.Interfaces(ctx)
}

// Offerings checks the offerings' signatures with Delivery.Offerings; with
// none it checks nothing, which reads acceptance unknown.
func (p planSources) Offerings(ctx context.Context, _ delivery.StageObject, refs []string) []delivery.OfferingRevision {
	if p.d.Offerings == nil || len(refs) == 0 {
		return nil
	}
	return p.d.Offerings(ctx, refs)
}

// Provisioned reads the provisioning reports with Delivery.Provisioned;
// with none they are unread, never an empty complete answer.
func (p planSources) Provisioned(ctx context.Context) ([]fleet.RawProvisioning, string) {
	if p.d.Provisioned == nil {
		return nil, noProvisioningReports
	}
	return p.d.Provisioned(ctx)
}

// AdapterSilence keeps fleet.DefaultAdapterSilence: pacto delivery exposes
// no freshness knob either.
func (planSources) AdapterSilence() time.Duration { return 0 }

// CheckOfferings makes d's provision plans check each offering's signature
// as the fleet checks a bundle's, judged under what the installation trusts
// (InstallationTrust), so a client plan reads the acceptance the promoter
// will; under the same trust its promotes read the incoming revision's
// vulnerability evidence. It returns d.
// Signatures are verified with TrustedRoot, so on a private Sigstore the
// plan agrees with the promoter.
func (d *Delivery) CheckOfferings() *Delivery { return d.checkOfferings(NewProvenanceChecker()) }

func (d *Delivery) checkOfferings(p *ProvenanceChecker) *Delivery {
	p.Trust, p.TrustedRoot = d.InstallationTrust, d.TrustedRoot
	d.Offerings, d.Vulnerabilities = offeringSignatures(p), p.RevisionEvidence
	return d
}

// offeringSignatures is a Delivery.Offerings over p. A reference that pins
// no digest is not checked.
func offeringSignatures(p *ProvenanceChecker) func(ctx context.Context, refs []string) []delivery.OfferingRevision {
	return func(ctx context.Context, refs []string) []delivery.OfferingRevision {
		out := make([]delivery.OfferingRevision, 0, len(refs))
		for _, ref := range refs {
			o := delivery.OfferingRevision{Ref: ref}
			if _, _, o.Digest = contract.SplitOCIRef(ref); o.Digest == "" {
				o.Err = ref + " pins no digest"
			} else {
				o.Signature = p.Check(ctx, "oci", ref, nil)
			}
			out = append(out, o)
		}
		return out
	}
}

// Manifests inspects the deploy artifact digest as the promoter does: from
// the Stage's apply repository, into the target the applier object and the
// Kustomizations give.
func (p planSources) Manifests(ctx context.Context, stage delivery.StageObject, digest string) delivery.ManifestInspection {
	d, ns := p.d, stage.Metadata.Namespace
	repo, reg, err := d.applyRegistry(ctx, &stage)
	if err == nil {
		var obj *unstructured.Unstructured
		if obj, err = d.applierObject(ctx, ns, stage.Spec.ApplyRef); err == nil {
			ks, ksErr := d.kustomizations(ctx)
			target := delivery.ManifestTargetOf(stage, obj.Object, ks, refusal.CauseErr(ctx, ksErr))
			target.Infra = d.Infra
			scope := delivery.BuiltinScope
			if d.Scope != nil {
				scope = delivery.ChainScope(delivery.BuiltinScope, d.Scope)
			}
			return delivery.InspectRevision(ctx, reg, repo, digest, target, scope)
		}
	}
	return delivery.ManifestInspection{Namespace: ns, Unread: []string{"the applier: " + refusal.Cause(ctx, err)}}
}

// applierObject reads the object the Stage's applyRef names.
func (d *Delivery) applierObject(ctx context.Context, ns string, ref delivery.ApplyRef) (*unstructured.Unstructured, error) {
	gvr := gvrOCIRepository
	switch ref.Kind {
	case delivery.ApplierArgoCD:
		gvr = gvrApplication
	case delivery.ApplierHelmRelease:
		gvr = gvrHelmRelease
	}
	return d.Dynamic.Resource(gvr).Namespace(ns).Get(ctx, ref.Name, metav1.GetOptions{})
}

// Place is the cluster the client reads, by uid: the one the Stage's
// promoter publishes in its status (status.cluster.id), which a caller bound
// in the Stage's namespace reads, else as the server reads it (ClusterID),
// else with the caller's token. A client cannot tell the hub it joined nor
// read the producer inventory, so a control-plane change and every
// producer's presence read unknown, naming the promoter, which reads it.
func (p planSources) Place(ctx context.Context) delivery.RenderPlace {
	return delivery.RenderPlace{Cluster: p.cluster(ctx), Unread: unreadByClient, ReadOnPropose: true}
}

// unreadByClient is why a client plan reads no producer inventory and no
// conformance proofs: the promoter reads both once the operation is
// proposed, so proposing it is how a person gets the question.
const unreadByClient = "this client cannot read it, and the promoter reads it once the operation is proposed"

// cluster is Place's cluster uid, "" when none can be read.
func (p planSources) cluster(ctx context.Context) string {
	if p.stage != nil && p.stage.Status.Cluster.ID != "" {
		return p.stage.Status.Cluster.ID
	}
	if p.d.ClusterID != nil {
		if id, ok := p.d.ClusterID(ctx); ok {
			return id
		}
	}
	if p.d.Dynamic == nil {
		return ""
	}
	id, _ := kubecluster.ID(ctx, p.d.Dynamic) // unreadable reads no cluster, which plans Unknown
	return id
}

func (p planSources) Members(ctx context.Context, environment string, known map[string]bool) delivery.Members {
	if p.d.Members == nil {
		return delivery.Members{}
	}
	return p.d.Members(ctx, environment, known)
}

// PeerStages reads the Stages other member clusters record for the Stage's
// service and environment with Delivery.PeerStages, through the promoter's
// own reader, so a client never predicts a wave proceeds where the promoter
// waits; none without it.
func (p planSources) PeerStages(ctx context.Context, stage delivery.StageObject) ([]delivery.StageObject, error) {
	if p.d.PeerStages == nil {
		return nil, nil
	}
	return p.d.PeerStages(ctx, stage.Spec.Service, stage.Spec.Environment)
}

func (p planSources) Stages(ctx context.Context) ([]delivery.StageObject, error) {
	return p.d.readableStages(ctx)
}

func (p planSources) Kustomizations(ctx context.Context) ([]delivery.KustomizationView, error) {
	return p.d.kustomizations(ctx)
}

func (p planSources) Describe(ctx context.Context, stage delivery.StageObject, digest string) delivery.Revision {
	return p.d.Describe(ctx, &stage, digest)
}

// Upstream reads the status of the Stage this one takes its candidates from,
// as the promoter does: nil with why when it does not exist or may not be
// read, which the published gate refuses, and any other read error returned,
// so the plan fails instead of predicting without it. An upstream in another
// cluster is read from its signed records, and only with a trust config:
// unverified history never admits a version, and neither does a stream cut
// before the newest record the Stage read.
func (p planSources) Upstream(ctx context.Context, stage delivery.StageObject) (*delivery.StageStatus, string, error) {
	d := p.d
	if r := stage.Spec.Candidates.UpstreamRecords; r != nil {
		if d.Records == nil || d.Trust == nil {
			return nil, "no trust config was given (pass --trust with the key of the upstream recorder), so its records are not read", nil
		}
		repo, err := d.Records(r.Repository)
		if err != nil {
			return nil, err.Error(), nil
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		s, why := deliveryrecord.Upstream(ctx, repo, r.Stream, d.RecordVerifier(), stage.Status.UpstreamSeen, stage.Status.UpstreamAcknowledged)
		return s, why, nil
	}
	up := stage.Spec.Candidates.UpstreamStage
	if up == nil {
		return nil, "", nil
	}
	ns := cmp.Or(up.Namespace, stage.Metadata.Namespace)
	s, err := d.Stage(ctx, ns, up.Name)
	switch {
	case deliveryOff(err) || apierrors.IsForbidden(err):
		return nil, "the upstream Stage " + ns + "/" + up.Name + " cannot be read: " + err.Error(), nil
	case err != nil:
		return nil, "", err
	}
	return &s.Status, "", nil
}

// spec turns a request into the intent the promoter will admit.
// ponytail: the plan input it feeds is shared with the promoter
// (delivery.AssemblePlanInput), but this request-to-spec assembly, the level
// case included, is a client-side copy. Move it into pkg/delivery beside
// AssemblePlanInput when a second caller needs it.
func (d *Delivery) spec(ctx context.Context, req delivery.Request, stage *delivery.StageObject, caller Caller) (delivery.OperationSpec, error) {
	typ := req.Type
	if typ == "" {
		typ = delivery.TypePromote
	}
	t, ok := delivery.TypeByID(typ)
	if !ok {
		return delivery.OperationSpec{}, refusal.New(refusal.UnknownType, "type", fmt.Sprintf("unknown operation type %q; see `pacto delivery types`", typ))
	}
	if err := delivery.CheckCorrelationID(req.CorrelationID); err != nil {
		return delivery.OperationSpec{}, err
	}
	if req.Sandbox != nil && t.Facet != delivery.FacetProvision {
		return delivery.OperationSpec{}, refusal.New(refusal.ArgumentInvalid, "sandbox", fmt.Sprintf("a sandbox is a %s, not a %s", delivery.TypeProvision, typ))
	}
	spec := delivery.OperationSpec{Type: typ, Stage: req.Stage, Facet: t.Facet, Reason: req.Reason, CorrelationID: req.CorrelationID,
		IdempotencyKey: req.IdempotencyKey, Actor: delivery.Actor{User: caller.User, Groups: caller.Groups}, Cause: req.Cause}
	if req.OnBehalfOf != "" {
		spec.OnBehalfOf = &delivery.Principal{User: req.OnBehalfOf}
	}
	params, err := d.params(ctx, req, stage, t)
	if err != nil {
		return delivery.OperationSpec{}, err
	}
	spec.Params = params
	spec.IntentDigest = delivery.IntentDigest(spec, stage.Spec)
	return spec, nil
}

// params are the parameters of an operation of type t the request asks for
// on stage, defaulted from where the Stage is now.
func (d *Delivery) params(ctx context.Context, req delivery.Request, stage *delivery.StageObject, t delivery.OperationType) (delivery.Params, error) {
	var p delivery.Params
	switch {
	case delivery.IsDay2(t.ID):
		p = day2Params(req, stage, t)
	case t.ID == delivery.TypeRollback:
		cited, err := d.Get(ctx, req.Namespace, req.Undoes)
		if err != nil {
			return delivery.Params{}, fmt.Errorf("a rollback undoes one operation: %w", err)
		}
		p = delivery.Params{From: cited.Status.Pointer.After, To: cited.Status.Pointer.Before, Undoes: cited.Metadata.UID}
	case t.ID == delivery.TypeFreeze:
		p = delivery.Params{From: stage.Status.Pointer}
	case t.ID == delivery.TypeAcknowledge:
		p = delivery.Params{Record: req.Record}
	case t.Facet == delivery.FacetLevel:
		// --to names the level; from is the level the Stage is on now.
		p = delivery.Params{From: string(delivery.CurrentLevel(stage.Spec, stage.Status)), To: req.To}
		if req.From != "" {
			p.From = req.From
		}
	case t.Facet == delivery.FacetProvision:
		return d.provisionParams(ctx, req, stage)
	case t.ID == delivery.TypeDeleteData:
		// What the retire kept comes from the provider's report, never from
		// the revision that runs now: a delete-data names no revision.
		p = delivery.Params{DeleteData: req.DeleteData}
	case t.Facet == delivery.FacetRestore:
		p, err := d.runningParams(ctx, delivery.Request{To: req.To}, stage)
		p.Restore = req.Restore
		return p, err
	case t.Facet == delivery.FacetPointer:
		return d.pointerParams(ctx, req, stage)
	}
	return p, nil
}

// day2Params are a day-2 operation's parameters, as the request names them;
// a break-glass elevates in the Stage's namespace unless it names another.
func day2Params(req delivery.Request, stage *delivery.StageObject, t delivery.OperationType) delivery.Params {
	var p delivery.Params
	if req.Params != nil {
		p = *req.Params
	}
	if t.ID == delivery.TypeBreakGlass && p.Namespace == "" {
		p.Namespace = stage.Metadata.Namespace // it elevates only there
	}
	return p
}

// pointerParams are a pointer move's parameters: to is the digest the
// request names, from defaults to where the Stage points now.
func (d *Delivery) pointerParams(ctx context.Context, req delivery.Request, stage *delivery.StageObject) (delivery.Params, error) {
	to, err := d.digest(ctx, stage, req.To)
	if err != nil {
		return delivery.Params{}, err
	}
	p := delivery.Params{From: stage.Status.Pointer, To: to}
	if req.From != "" {
		p.From = req.From
	}
	return p, nil
}

// provisionParams are a provision's parameters: a sandbox names no
// revision; otherwise from defaults to the revision the Stage's last
// succeeded provision handed off.
func (d *Delivery) provisionParams(ctx context.Context, req delivery.Request, stage *delivery.StageObject) (delivery.Params, error) {
	if req.Sandbox != nil {
		if req.From != "" || req.To != "" {
			return delivery.Params{}, errors.New("a sandbox provisions no consumer revision: name neither from nor to")
		}
		return delivery.Params{Sandbox: req.Sandbox}, nil
	}
	p, err := d.runningParams(ctx, req, stage)
	if err == nil && p.From == "" {
		p.From, err = planSources{d: d}.LastProvisioned(ctx, *stage)
	}
	return p, err
}

// runningParams are a provision's or restore's from and to: to defaults to
// the contract revision running in the Stage's environment. A provision's
// from defaults to the one the Stage's last succeeded provision handed off.
func (d *Delivery) runningParams(ctx context.Context, req delivery.Request, stage *delivery.StageObject) (delivery.Params, error) {
	p := delivery.Params{From: req.From, To: req.To}
	if p.To == "" {
		src := planSources{d: d}
		var pointer delivery.Revision
		if stage.Status.Pointer != "" {
			_, pointer = src.Revisions(ctx, *stage, stage.Status.Pointer, stage.Status.Pointer)
		}
		pactos, err := src.Pactos(ctx)
		running, why := delivery.RunningRevision(*stage, pointer, pactos)
		if why != "" && err != nil {
			why += "; the Pactos could not be listed: " + err.Error()
		}
		if why != "" {
			return p, fmt.Errorf("the revision running in %s is unknown: %s; name it with to <repository>@sha256:<digest> (--to on the CLI)", stage.Spec.Environment, why)
		}
		p.To = running
	}
	return p, nil
}

// digest turns to into the manifest digest the operation moves to. A digest
// is taken as is: the published gate judges it. A version or a tag must name
// exactly one of the Stage's candidates, the versions pacto publish published
// that its candidate source offers; anything else is refused with the reason.
func (d *Delivery) digest(ctx context.Context, stage *delivery.StageObject, to string) (string, error) {
	if _, err := delivery.ParseDigest(to); err == nil {
		return to, nil
	}
	if to == "" {
		return "", refusal.New(refusal.ParameterRequired, "to", "The argument to is required: name the version to move to, as a version (3.0.0), a tag or a sha256 digest; "+delivery.CandidatesHint)
	}
	to = strings.TrimPrefix(to, ":")
	c, err := d.candidates(ctx, stage)
	if err != nil {
		return "", err
	}
	resolved, err := c.Resolve(to, d.tagDigest(ctx, stage, to))
	if r, ok := refusal.As(err); ok {
		r.WithMessage(refusal.Clause(r.Message) + "; " + delivery.CandidatesHint)
		return "", r
	}
	return resolved, nil
}

// tagDigest is the digest tag points at in the Stage's apply repository, or
// "" when it names no tag there or cannot be read: only a digest that is
// also a candidate counts, so an unread tag only narrows what matches.
func (d *Delivery) tagDigest(ctx context.Context, stage *delivery.StageObject, tag string) string {
	repo, reg, err := d.applyRegistry(ctx, stage)
	if err != nil {
		return ""
	}
	bounded, cancel := delivery.WithRegistryTimeout(ctx)
	defer cancel()
	resolved, err := reg.Resolve(bounded, repo+":"+tag)
	if err != nil {
		return ""
	}
	return resolved
}

// applyRegistry reads the repository the Stage's applier fetches from and a
// registry client that honours spec.insecure.
func (d *Delivery) applyRegistry(ctx context.Context, stage *delivery.StageObject) (string, DeliveryRegistry, error) {
	repo, insecure, err := d.applyRepo(ctx, stage)
	if err != nil {
		return "", nil, err
	}
	return repo, d.Registry(insecure...), nil
}

// applyRepo reads the repository the Stage's applier fetches versions from,
// as the promoter does: the OCIRepository itself, an Argo CD Application's
// spec.source.repoURL or the OCIRepository a HelmRelease's spec.chartRef
// names in the Stage's namespace. The host comes back when spec.insecure says
// to reach it over plain HTTP.
func (d *Delivery) applyRepo(ctx context.Context, stage *delivery.StageObject) (string, []string, error) {
	ns, ref := stage.Metadata.Namespace, stage.Spec.ApplyRef
	switch ref.Kind {
	case delivery.ApplierArgoCD:
		u, err := d.Dynamic.Resource(gvrApplication).Namespace(ns).Get(ctx, ref.Name, metav1.GetOptions{})
		if err != nil {
			return "", nil, fmt.Errorf("reading the apply Application %s: %w", ref.Name, err)
		}
		url, _, _ := unstructured.NestedString(u.Object, "spec", "source", "repoURL")
		return delivery.RepoFromURL(url), nil, nil
	case delivery.ApplierHelmRelease:
		u, err := d.Dynamic.Resource(gvrHelmRelease).Namespace(ns).Get(ctx, ref.Name, metav1.GetOptions{})
		if err != nil {
			return "", nil, fmt.Errorf("reading the apply HelmRelease %s: %w", ref.Name, err)
		}
		kind, _, _ := unstructured.NestedString(u.Object, "spec", "chartRef", "kind")
		chart, _, _ := unstructured.NestedString(u.Object, "spec", "chartRef", "name")
		chartNS, _, _ := unstructured.NestedString(u.Object, "spec", "chartRef", "namespace")
		if kind != "OCIRepository" || chartNS != "" && chartNS != ns {
			return "", nil, fmt.Errorf("the HelmRelease %s names no OCIRepository in the Stage namespace in spec.chartRef", ref.Name)
		}
		return d.ociRepo(ctx, ns, chart)
	}
	return d.ociRepo(ctx, ns, ref.Name)
}

// ociRepo reads the OCIRepository ns/name: its repository, and its host when
// spec.insecure says to reach it over plain HTTP.
func (d *Delivery) ociRepo(ctx context.Context, ns, name string) (string, []string, error) {
	u, err := d.Dynamic.Resource(gvrOCIRepository).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", nil, fmt.Errorf("reading the apply OCIRepository %s: %w", name, err)
	}
	url, _, _ := unstructured.NestedString(u.Object, "spec", "url")
	insecure, _, _ := unstructured.NestedBool(u.Object, "spec", "insecure")
	repo := delivery.RepoFromURL(url)
	if insecure {
		host, _, _ := strings.Cut(repo, "/")
		return repo, []string{host}, nil
	}
	return repo, nil, nil
}

func (d *Delivery) pactos(ctx context.Context) ([]delivery.PactoView, error) {
	list, err := d.Dynamic.Resource(d.gvr(k8sclient.PactoGroup, k8sclient.PactosGVR.Resource)).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	b, _ := list.MarshalJSON()
	return delivery.DecodePactos(b)
}

// kustomizations lists every Flux Kustomization, which places the consumers:
// where each Stage's version runs.
func (d *Delivery) kustomizations(ctx context.Context) ([]delivery.KustomizationView, error) {
	list, err := d.Dynamic.Resource(gvrKustomization).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	b, _ := list.MarshalJSON()
	return delivery.DecodeKustomizations(b)
}

// Propose plans the request and creates the Operation. With an intent digest
// from an earlier plan, it refuses with a *PlanStaleError if anything moved. A
// plan predicted to be rejected is still proposed: the promoter's refusal is a
// decision too, and it leaves a record.
func (d *Delivery) Propose(ctx context.Context, req delivery.Request) (*delivery.OperationObject, delivery.PlanAnswer, error) {
	req, err := d.local(ctx, req)
	if err != nil {
		return nil, delivery.PlanAnswer{}, err
	}
	plan, spec, stage, caller, err := d.plan(ctx, req)
	if err != nil {
		return nil, plan, err
	}
	if code, why := delivery.AdmitPrincipal(spec, caller.Class, caller.Policy); code != "" {
		return nil, plan, &PrincipalError{Refusal: refusal.New(code, "--on-behalf-of", why.String()), Agent: caller.User}
	}
	// Admission refuses an agent's type it may not raise; say so before
	// creating an Operation the plan already predicts Rejected.
	if caller.Class == delivery.ClassAgent && !delivery.MayRaise(spec.Type, caller.Class, spec.Witnessed) {
		return nil, plan, refusal.New(refusal.NotPermitted, "--type", delivery.ClassPhrase(caller.Class)+" may not raise "+spec.Type+": ask a person to propose it")
	}
	if envs, ok := block.AgentEnvironmentsFrom(ctx); ok && !slices.Contains(envs, stage.Spec.Environment) {
		return nil, plan, refusal.New(refusal.NotPermitted, "stage", "the agent-access grant that names "+caller.User+" does not reach the environment "+stage.Spec.Environment+": ask a person to propose it, or to widen the grant's environments")
	}
	if req.IntentDigest != "" && req.IntentDigest != plan.IntentDigest {
		return nil, plan, &PlanStaleError{Plan: plan, Spec: spec, Differs: delivery.IntentDiffers(spec, stage.Spec, req.IntentDigest)}
	}
	op, err := d.createOperation(ctx, req.Namespace, req.Name, req.Stage, map[string]any{"delivery.pacto.trianalab.io/stage": req.Stage}, spec)
	return op, plan, err
}

// ProposeEnvironment creates the Stage-less provision operation spec
// names, in the delivery namespace, with the caller as its actor (an agent
// names the person it acts for): the promoter plans it again and the
// floor decides who approves it. The identity decides the actor class: an
// agent's proposal is recorded as an agent's.
func (d *Delivery) ProposeEnvironment(ctx context.Context, spec delivery.OperationSpec) (*delivery.OperationObject, error) {
	caller, err := d.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	spec.Actor = delivery.Actor{User: caller.User, Groups: caller.Groups}
	if code, why := delivery.AdmitPrincipal(spec, caller.Class, caller.Policy); code != "" {
		return nil, &PrincipalError{Refusal: refusal.New(code, "--on-behalf-of", why.String()), Agent: caller.User}
	}
	if envs, ok := block.AgentEnvironmentsFrom(ctx); ok && !slices.Contains(envs, spec.Environment) {
		return nil, refusal.New(refusal.NotPermitted, "environment", "the agent-access grant that names "+caller.User+" does not reach the environment "+spec.Environment+": ask a person to propose it, or to widen the grant's environments")
	}
	ns := cmp.Or(d.PolicyNamespace, delivery.PolicyNamespace)
	return d.createOperation(ctx, ns, "", spec.Environment, map[string]any{delivery.EnvironmentOperationLabel: spec.Environment}, spec)
}

// createOperation creates the Operation spec in ns, named name or else
// generated from prefix and the type, with labels and the record
// finalizer.
func (d *Delivery) createOperation(ctx context.Context, ns, name, prefix string, labels map[string]any, spec delivery.OperationSpec) (*delivery.OperationObject, error) {
	meta := map[string]any{"namespace": ns, "finalizers": []any{recordFinalizer}, "labels": labels}
	if name != "" {
		meta["name"] = name
	} else {
		meta["generateName"] = prefix + "-" + strings.TrimPrefix(spec.Type, "delivery.pacto.trianalab.io/") + "-"
	}
	specJSON, _ := json.Marshal(spec)
	var specMap map[string]any
	_ = json.Unmarshal(specJSON, &specMap)
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": d.gvr(DeliveryGroup, "operations").GroupVersion().String(), "kind": "Operation", "metadata": meta, "spec": specMap,
	}}
	created, err := d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations")).Namespace(ns).Create(ctx, obj, metav1.CreateOptions{})
	if err != nil {
		return nil, clusterRefusal(ns+"/"+cmp.Or(name, prefix), "creating the Operation", err)
	}
	op := &delivery.OperationObject{}
	b, _ := created.MarshalJSON()
	_ = json.Unmarshal(b, op)
	return op, nil
}

// Cancel deletes an Operation. The promoter concludes it Cancelled if nothing
// moved yet. Admission refuses once the pointer moved, and refuses an agent
// cancelling an operation it did not propose itself.
func (d *Delivery) Cancel(ctx context.Context, ns, name string) error {
	if err := d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations")).Namespace(ns).Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
		return clusterRefusal(ns+"/"+name, "cancelling Operation "+ns+"/"+name, err)
	}
	return nil
}

// clusterRefusal is err of a write the API server answered (RBAC,
// admission) as a typed refusal (sec-c p12 fixL): the reason in the message,
// and the server's message, which names the identity it judged, as the
// cause a remote caller reads in fixed words, refused at the Operation
// (path, namespace/name). It still wraps err, so a server answers the API
// server's status code. Any other err is what as context.
func clusterRefusal(path, what string, err error) error {
	var api apierrors.APIStatus
	if !errors.As(err, &api) {
		return fmt.Errorf("%s: %w", what, err)
	}
	st := api.Status()
	r := refusal.New(refusal.FromAPIStatus(string(st.Reason)), path, what+": "+strings.ToLower(string(st.Reason))).WithCause(err)
	return refusedCall{r, err}
}

// refusedCall is a typed refusal that wraps the call error behind it.
type refusedCall struct {
	*refusal.Refusal
	call error
}

func (e refusedCall) Unwrap() []error { return []error{e.Refusal, e.call} }

// Freshness is the login freshness the Stage of operation name publishes:
// how old a login the promoter counts an approval from, zero when any login
// does.
func (d *Delivery) Freshness(ctx context.Context, ns, name string) (time.Duration, error) {
	op, err := d.Get(ctx, ns, name)
	if err != nil {
		return 0, err
	}
	if environmentOperation(op.Spec) {
		return 0, nil // no Stage publishes a freshness for it
	}
	st, err := d.Stage(ctx, ns, op.Spec.Stage)
	if err != nil {
		return 0, err
	}
	return delivery.PublishedFreshness(st.Status.AuthFreshness), nil
}

// environmentResource is the virtual resource whose update on an
// environment's name the promoter asks of a person who approves its
// Stage-less operation; no CRD serves it.
const environmentResource = "environments"

// environmentOperation reports whether op is a Stage-less environment
// operation.
func environmentOperation(op delivery.OperationSpec) bool {
	return op.Stage == "" && op.Environment != ""
}

// approvalAccess is the caller's access to decide op in ns, as the promoter
// asks it, and the login freshness its Stage publishes: update on the
// environment for a Stage-less environment operation, else on the Stage's
// workload (every listed Stage's for a service-wide raise). A Stage it
// cannot read leaves the freshness unknown: an error, rather than a
// decision the promoter may not count.
func (d *Delivery) approvalAccess(ctx context.Context, ns string, op delivery.OperationSpec) (delivery.WorkloadAccess, time.Duration, error) {
	if environmentOperation(op) {
		a := delivery.WorkloadAccess{Resource: environmentResource, Name: op.Environment, Namespace: ns}
		return d.selfReview(ctx, a, DeliveryGroup), 0, nil
	}
	st, err := d.Stage(ctx, ns, op.Stage)
	if err != nil {
		return delivery.WorkloadAccess{}, 0, err
	}
	memo := delivery.AccessMemo(append([]delivery.StageObject{*st}, delivery.RampStages(ctx, op, d.Stage)...), d.WorkloadAccess)
	return delivery.OperationAccess(ctx, memo, ns, op), delivery.PublishedFreshness(st.Status.AuthFreshness), nil
}

// Approve records a person's decision on one operation, bound to its uid and
// intent digest. Only a person who may update the Stage's workload may:
// admission refuses agents and the promoter counts nobody else. Where the
// Stage publishes a login freshness, the login must be that recent too.
func (d *Delivery) Approve(ctx context.Context, ns, name string, decision delivery.Decision, note string) (string, error) {
	op, err := d.Get(ctx, ns, name)
	if err != nil {
		return "", err
	}
	caller, err := d.WhoAmI(ctx)
	if err != nil {
		return "", err
	}
	if caller.Class == delivery.ClassAgent {
		return "", errors.New("agents cannot approve: Pacto delivery asks a person, and there is no approve tool for agents")
	}
	if r := delivery.DecisionNoteRefusal(decision, note); r != nil {
		return "", r
	}
	access, freshness, err := d.approvalAccess(ctx, ns, op.Spec)
	if err != nil {
		return "", err
	}
	if freshness > 0 && caller.AuthTime == "" {
		return "", errors.New("approving needs a fresh interactive login, and the apiserver reports no login time " +
			"(userInfo.extra[" + authn.AuthTimeExtra + "]); log in again through your identity provider")
	}
	spec := delivery.ApprovalSpec{Operation: name, OperationUID: op.Metadata.UID, IntentDigest: op.Spec.IntentDigest,
		Decision: decision, Note: note, By: caller.User, AuthTime: caller.AuthTime, Groups: caller.Groups}
	switch code, why := delivery.ApprovalRefusal(op.Spec, op.Status, op.Metadata.UID, spec, d.Now(), caller.Policy, freshness, access); code {
	case "":
	case refusal.CannotUpdateWorkload:
		return "", errors.New("you cannot " + access.Phrase() + ", and only people who may update the workload decide its changes; no decision was recorded")
	default:
		return "", errors.New("the promoter would not count this decision, so none was recorded: " + why)
	}
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": d.gvr(DeliveryGroup, "approvals").GroupVersion().String(), "kind": "Approval",
		"metadata": map[string]any{"namespace": ns, "generateName": name + "-",
			"ownerReferences": []any{map[string]any{"apiVersion": d.gvr(DeliveryGroup, "operations").GroupVersion().String(), "kind": "Operation",
				"name": name, "uid": op.Metadata.UID}}},
		"spec": map[string]any{"operation": name, "operationUID": op.Metadata.UID, "intentDigest": op.Spec.IntentDigest,
			"decision": string(decision), "note": note, "by": caller.User, "groups": anyOf(caller.Groups)},
	}}
	if caller.AuthTime != "" { // a login the cluster cannot date is not dated
		obj.Object["spec"].(map[string]any)["authTime"] = caller.AuthTime
	}
	created, err := d.Dynamic.Resource(d.gvr(DeliveryGroup, "approvals")).Namespace(ns).Create(ctx, obj, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("creating the Approval: %w", err)
	}
	return created.GetName(), nil
}
