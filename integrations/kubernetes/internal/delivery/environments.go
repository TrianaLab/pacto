/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/words"
	"github.com/trianalab/pacto/v5/pkg/workloadmanager"
)

// ladderSource is where a declared installation ladder rung comes from.
const ladderSource = "the chart value delivery.environments.ladder"

// EnvironmentReconciler publishes the installation ladder: the declared chain
// (Ladder) and the rungs Pacto proposes from the cluster's namespaces, the
// services its Pactos describe and the environments the cluster advertises.
// It writes only EnvironmentsConfigMap in Namespace and touches no Stage.
// One pass runs whenever a Namespace or a Pacto changes, and every Resync.
type EnvironmentReconciler struct {
	Client    client.Client
	APIReader client.Reader
	// Namespace is the delivery namespace, where the view is written.
	Namespace string
	ClusterID string
	// Marks are the accepted marks every acceptance in this process raises
	// (Publishers.Marks), kept in delivery.AcceptedConfigMap; nil keeps none.
	Marks *fleet.AcceptedMarks
	// ClusterName and NameSource are the cluster's display name and how it
	// was found (kubecluster.Identify).
	ClusterName string
	NameSource  string
	// Ladder is the declared installation ladder, in promotion order: the
	// ladder every service follows, or the platform map's ladder "default"
	// when the map holds none.
	Ladder []string
	// Platform reads the newest platform map declaration in
	// <registry>/pacto-ladder (settings.NewestOf): its bundle and digest,
	// "" when none is published; nil reads none.
	Platform func(context.Context) ([]byte, string, error)
	// Placements reads the newest declaration of each placement in
	// <registry>/pacto-placements, by placement name; nil reads none.
	Placements func(context.Context) (map[string][]byte, error)
	// Stages reads the newest declaration of each Stage block in
	// <registry>/pacto-stages, by block name; nil reads none.
	Stages func(context.Context) (map[string]StageDeclaration, error)
	// Gate reads the newest declaration of the gate block name in
	// <registry>/pacto-gates: its bundle and repo@digest, "" when none is
	// published; nil reads none.
	Gate func(ctx context.Context, name string) ([]byte, string, error)
	// Off publishes nothing (--environments=false).
	Off    bool
	Now    func() time.Time
	Resync time.Duration
	// Policy names the approver signers a ladder record must verify under.
	Policy delivery.ClassPolicy
	// LadderRepository is the approvals repository (host/path) the ladder
	// records sit in, read with RecordOptions. Empty reads none.
	LadderRepository string
	RecordOptions    ocireferrer.Options
	// Registry is the installation registry (host/path): the organization
	// index is its pacto-index repository, read with RecordOptions. Empty
	// places no service.
	Registry string
	// Cluster reads the workloads placement checks and pulls bundles.
	Cluster Cluster
	// Accepted is the verdict on the newest version of a service in its
	// bundle repository the publisher check accepts (Publishers.NewestAccepted):
	// nil and why when none is, an error when the check could not run; nil
	// accepts none.
	Accepted func(ctx context.Context, svc delivery.ServiceRef, repo string) (*delivery.PublisherVerdict, string, error)
	// AdoptCandidate is the deploy artifact of version in repo, the version a
	// declared application runs, when an accepted publisher signed it
	// (Publishers.AcceptedVersion): nil and why when none did, an error when
	// the check could not run; nil plans every switch with no signed bundle.
	AdoptCandidate func(ctx context.Context, svc delivery.ServiceRef, repo, version string) (*delivery.AdoptionCandidate, string, error)
	// Placement is the verified placement policy and why it could not be
	// read (Publishers.VerifiedPlacement); nil reads none.
	Placement func(ctx context.Context) (*delivery.PlacementPolicy, string)
	// Peers finds the member that runs an upstream rung this cluster does
	// not host; nil follows none.
	Peers *Peers
	// CreateAppliers (profile platform) creates, for a service no applier runs
	// yet, the suspended Flux objects of each placed environment and its
	// deployer identity, bound to the ClusterRole DeployerRole.
	CreateAppliers bool
	DeployerRole   string
	// InstallerRole is the ClusterRole the composition's installer account
	// is bound to in each environment's own namespace; empty binds none.
	InstallerRole string
	// TrustedRoot is delivery.publishers.trustedRoot, the private Sigstore
	// root the pointers it creates verify against through the Secret
	// delivery.TrustedRootSecretName in their namespace. Empty uses
	// public-good Sigstore and writes no Secret.
	TrustedRoot []byte
	// CreateNamespaces creates the namespace a service is placed in when it
	// does not exist: at once for a declared or observed placement, once a
	// person's ladder record allows it for any other.
	CreateNamespaces bool
	// RetireAfter is how long a managed Stage whose environment stopped being
	// desired, or expired, is kept before it is retired.
	RetireAfter time.Duration
	// EnvironmentOfferings are the rungs of the installation ladder an
	// offering builds (delivery.environments.offerings), by rung name.
	EnvironmentOfferings map[string]contract.EnvironmentOffering
	// ProvisionEnvironments raises the provision operations of the
	// environments declared on an offering (profile platform).
	ProvisionEnvironments bool
	// Events and CDEvents report each managed Stage created and deleted;
	// the StageReconciler and the recorder report only hand-written ones.
	Events   record.EventRecorder
	CDEvents *Events

	// mu serializes a pass and a placement confirmation, which both write
	// the private state.
	// ponytail: one lock for the installation; a confirmation waits for a
	// running pass. Split the state per service if passes get long.
	mu sync.Mutex

	// ladderReads is what the ladder reads keep across passes.
	ladderReads ladderReads
	// maxServices lowers orgindex.MaxServices in tests.
	maxServices int
	// declMu guards declared, what the last pass read the environment
	// declarations from, which the operation reconciler reads.
	declMu   sync.Mutex
	declared declared
	// adopted is what the last adoption pass read, by managed Stage, which
	// the adopt's plan shows (AdoptionObjects) and a Flux switch creates from.
	adopted adoptReads
	// kept is the newest platform map and gate blocks that verified, which
	// stay when a newer one cannot be read or does not verify.
	kept keptDeclarations
}

// SetupWithManager registers the pass on Namespace and, when the cluster
// serves it, Pacto changes. Every event requeues the one installation-wide
// pass. Off registers nothing.
func (r *EnvironmentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.Off {
		return nil
	}
	b := ctrl.NewControllerManagedBy(mgr).Named("delivery-environments").
		Watches(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(onePass)).
		Watches(&dv1.Operation{}, handler.EnqueueRequestsFromMapFunc(environmentToPass))
	pacto := schema.GroupVersionKind{Group: gvkPactoList.Group, Version: gvkPactoList.Version, Kind: "Pacto"}
	if _, err := mgr.GetRESTMapper().RESTMapping(pacto.GroupKind(), pacto.Version); err == nil {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(pacto)
		b.Watches(u, handler.EnqueueRequestsFromMapFunc(onePass))
	}
	return b.Complete(r)
}

// onePass maps every event to the single installation-wide request.
func onePass(context.Context, client.Object) []reconcile.Request {
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Name: delivery.EnvironmentsConfigMap}}}
}

// Reconcile runs one pass: it reads the namespaces and the Pactos, proposes
// rungs and writes the view. A read that fails leaves the view partial with
// the reason, and the proposal is built from what was read.
func (r *EnvironmentReconciler) Reconcile(ctx context.Context, _ reconcile.Request) (reconcile.Result, error) {
	if r.Off {
		return reconcile.Result{}, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	view := delivery.EnvironmentsView{AsOf: r.Now().UTC().Format(time.RFC3339), Completeness: fleet.CompletenessComplete}
	var in delivery.LadderInput
	var unread []string
	namespaces := &corev1.NamespaceList{}
	if err := r.Client.List(ctx, namespaces); err != nil {
		unread = append(unread, "the namespaces: "+err.Error())
	}
	for _, n := range namespaces.Items {
		in.Namespaces = append(in.Namespaces, n.Name)
	}
	unreadSteps := map[string]string{}
	pactos, err := Cluster{Client: r.Client}.pactos(ctx)
	if err != nil {
		unread = append(unread, "the Pactos: "+err.Error())
		unreadSteps[delivery.PlacementFromPacto] = "the Pactos could not be listed"
	}
	services := map[string]bool{}
	for _, p := range pactos {
		if c := p.Status.Contract; c != nil && c.ServiceName != "" {
			services[c.ServiceName] = true
		}
	}
	in.Services = slices.Sorted(maps.Keys(services))
	in.Advertised = delivery.AdvertisedEnvironments(pactos, r.ClusterName, r.NameSource)
	lr := r.ladderReader().readLadder(ctx)
	if lr.unread != "" {
		unread = append(unread, lr.unread)
	}
	view.Confirmed, view.Notes = lr.rungs, lr.notes
	var known []string
	for _, c := range lr.rungs {
		known = append(known, c.Name)
	}
	if f := lr.from; f != nil {
		view.Record, view.ConfirmedBy, view.ConfirmedAt = f.Ref, f.User, f.SignedAt.UTC().Format(time.RFC3339)
		known = append(known, f.Record.Dropped...) // a person dropped them: never asked again
		view.Dropped = f.Record.Dropped
	}
	view.LadderUnread = lr.unread
	if r.LadderRepository != "" {
		view.Repository, view.Stream = r.LadderRepository, delivery.LadderStream(r.ClusterID)
	}
	seeded := r.declaredRungs()
	st := placementState{namespaces: map[string]bool{}, pactos: pactos, occupants: map[string][]delivery.NamespaceOccupant{},
		ladder: slices.Concat(seeded, view.Confirmed), candidates: map[string]bool{},
		desired: map[string]string{}, unsure: map[string]bool{}, complete: lr.unread == "", unreadSteps: unreadSteps,
		partial:  slices.DeleteFunc([]string{lr.unread}, func(s string) bool { return s == "" }),
		gateOnly: r.Cluster.GateOnly()}
	view.PromotionOwnedBy = st.gateOnly
	unread = r.platformReader().usePlatform(ctx, &st, unread)
	view.Declared, view.Seed = st.declaredLadder(seeded, r.Ladder)
	view.Proposal = delivery.ProposeLadder(append(known, rungNames(view.Declared)...), in)
	view.ProposalDigest = delivery.ProposalDigest(view.Proposal)
	if lr.from != nil {
		st.namespacesDigest = lr.from.Record.NamespacesDigest
	}
	unread = append(unread, r.stageBlockPass(ctx, st.gateOnly)...)
	placed, err := r.place(ctx, &view, st, in.Namespaces)
	if err != nil {
		return reconcile.Result{}, err
	}
	unread = append(unread, placed...)
	if len(unread) > 0 {
		view.Completeness = fleet.CompletenessPartial
		view.CompletenessReason = "could not read " + strings.Join(unread, "; ")
	}
	return reconcile.Result{RequeueAfter: r.Resync}, r.writeView(ctx, view)
}

// declaredRungs is the declared installation ladder as a chain of rungs.
func (r *EnvironmentReconciler) declaredRungs() []delivery.LadderRung {
	out := make([]delivery.LadderRung, 0, len(r.Ladder))
	for i, name := range r.Ladder {
		rung := delivery.LadderRung{Name: name, Source: ladderSource, Provenance: delivery.RungDeclared}
		if i > 0 {
			rung.Upstream = r.Ladder[i-1]
		}
		out = append(out, rung)
	}
	return out
}

// writeView writes v as view.json of EnvironmentsConfigMap, then keeps the
// accepted marks.
func (r *EnvironmentReconciler) writeView(ctx context.Context, v delivery.EnvironmentsView) error {
	b, _ := json.Marshal(v) // ponytail: plain strings, slices and ints: Marshal cannot fail
	if err := r.writeConfigMap(ctx, delivery.EnvironmentsConfigMap, map[string]string{"view.json": string(b)}); err != nil {
		return err
	}
	return r.keepAcceptedMarks(ctx)
}

// keepAcceptedMarks raises the accepted marks in delivery.AcceptedConfigMap
// with Marks: every version the one acceptance judged accepted in this
// process (fleet.AcceptedMarks), whether a placement pass, the provision
// gate or an environment's offering judged it. The operator carries them
// in its signed target snapshot as the floor of every edit's base (R7-2).
// A mark is never lowered: marks that cannot be read write nothing, and an
// unchanged mark writes nothing.
func (r *EnvironmentReconciler) keepAcceptedMarks(ctx context.Context) error {
	accepted := r.Marks.Marks()
	if len(accepted) == 0 {
		return nil
	}
	cm := &corev1.ConfigMap{}
	var stored map[string]string
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: delivery.AcceptedConfigMap}, cm)
	switch {
	case err == nil:
		_ = json.Unmarshal([]byte(cm.Data[delivery.AcceptedMarksKey]), &stored) // ponytail: only the promoter writes it; a corrupt one is raised again from what this process judged
	case !apierrors.IsNotFound(err):
		return err
	}
	marks := map[string]string{}
	maps.Copy(marks, stored)
	before := maps.Clone(marks)
	for repo, v := range accepted {
		fleet.RaiseMark(marks, repo, v)
	}
	if err == nil && maps.Equal(before, marks) {
		return nil
	}
	b, _ := json.Marshal(marks) // strings only
	return r.writeConfigMap(ctx, delivery.AcceptedConfigMap, map[string]string{delivery.AcceptedMarksKey: string(b)})
}

// ladder is the rungs that end the installation ladder this reconciler
// publishes and every rung of it (delivery.EnvironmentsView.Production and
// Rungs); nil with no reconciler or a view it cannot read, and then the
// provision floor asks a person.
func (r *EnvironmentReconciler) ladder(ctx context.Context) (production, rungs []string) {
	if r == nil {
		return nil, nil
	}
	cm := &corev1.ConfigMap{}
	if r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: delivery.EnvironmentsConfigMap}, cm) != nil {
		return nil, nil
	}
	var v delivery.EnvironmentsView
	if json.Unmarshal([]byte(cm.Data["view.json"]), &v) != nil {
		return nil, nil
	}
	return v.Production(), v.Rungs()
}

// writeConfigMap creates the ConfigMap name in the delivery namespace holding
// data, or merge-patches it to data when it exists. It reads through
// APIReader, so the promoter caches no ConfigMap and needs get on this one
// name only.
func (r *EnvironmentReconciler) writeConfigMap(ctx context.Context, name string, data map[string]string) error {
	cm := &corev1.ConfigMap{}
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: name}, cm)
	if apierrors.IsNotFound(err) {
		return r.Client.Create(ctx, &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: r.Namespace, Name: name},
			Data:       data})
	}
	if err != nil {
		return err
	}
	patch := client.MergeFrom(cm.DeepCopy())
	cm.Data = data
	return r.Client.Patch(ctx, cm, patch)
}

// reviewUser asks the apiserver c reaches whether user, with no groups, may
// do res. A review the authorizers could not evaluate is an error, never a
// refusal or a grant.
func reviewUser(ctx context.Context, c client.Client, user string, res authorizationv1.ResourceAttributes) (bool, error) {
	sar := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{User: user, ResourceAttributes: &res}}
	ctx, cancel := context.WithTimeout(ctx, accessTimeout)
	defer cancel()
	if err := c.Create(ctx, sar); err != nil {
		return false, err
	}
	if !sar.Status.Allowed && sar.Status.EvaluationError != "" {
		return false, errors.New("the review could not be evaluated: " + sar.Status.EvaluationError)
	}
	return sar.Status.Allowed, nil
}

// maxPlacementRows bounds the private placement rows: a ConfigMap holds at
// most 1 MiB. A var so tests lower it.
// ponytail: 2000 rows (the index's own MaxServices); more mark the answer
// partial. Shard the rows over ConfigMaps if an installation delivers more.
var maxPlacementRows = 2000

// indexReadTimeout bounds one read of the organization index.
const indexReadTimeout = 30 * time.Second

// placementState is what one pass places every delivered service from: the
// installation ladder and the rungs this cluster hosts, the cluster's
// namespaces, Pactos, hand-written Stages and GitOps objects, the verified
// placement rules, and the occupants of each namespace read so far; and what
// it keeps: every Stage by namespace/name and the reconciler's private state.
type placementState struct {
	ladder     []delivery.LadderRung
	hosted     []string
	advertised []delivery.AdvertisedEnvironment
	namespaces map[string]bool
	pactos     []delivery.PactoView
	stages     []delivery.StageObject
	// handWritten are the Stages neither a placement nor a Stage block
	// created: they refuse their environment until a block adopts them.
	handWritten []delivery.StageObject
	byName      map[string]*dv1.Stage
	state       managedState
	gitops      []delivery.GitOpsTarget
	policy      []delivery.PlacementRule
	occupants   map[string][]delivery.NamespaceOccupant
	unread      []string
	// missed are the objects of delivered services this pass could not
	// read, update or retire. They name services and namespaces, so they go
	// to PlacementsConfigMap alone; the view counts them.
	missed []string
	// unreadSteps is, by placement step source, why what it reads could not
	// be read (delivery.PlacementInput.Unread).
	unreadSteps map[string]string
	// namespacesDigest is the NamespacesDigest the counted ladder record
	// binds; candidates collects the namespaces this pass would create once
	// a person allows it.
	namespacesDigest string
	candidates       map[string]bool
	// desired holds, by envKey, each environment a service read in full
	// should run in here, with when it expired ("" while it has not);
	// unsure, by envKey with no environment, the services whose accepted
	// contract could not be read. complete is false when the index or the
	// installation ladder was read in part: nothing is then retired.
	desired  map[string]string
	unsure   map[string]bool
	complete bool
	// partial says why complete is false: what was read in part.
	partial []string
	// accepted is the newest accepted revision of each service read: what
	// environments are declared on an offering by.
	accepted []delivery.AcceptedRevision
	// events are what the pass reports once it wrote the state.
	events []envEvent
	// platform is the verified platform map, nil with none; platformUnread
	// why a published one is not used.
	platform       *block.PlatformMap
	platformUnread string
	// gateOnly names the products that own promotion here
	// (Cluster.GateOnly): the pass then creates, updates and retires no
	// Stage, namespace or applier.
	gateOnly []string
	// declared are the objects declaring the OCI switch, adoptTargets the
	// environment each applies, and adoptions what the adoption pass did.
	declared     map[delivery.DeclaredObject]*unstructured.Unstructured
	adoptTargets map[delivery.DeclaredObject]adoptTarget
	adoptions    []delivery.Adoption
	// bundles is the newest published bundle of each service of the
	// index, by service key: where a use's network reads the used service.
	bundles map[string]string
}

// place reads the organization index and places each delivered service in
// each hosted rung it should run in, writes the rows to PlacementsConfigMap
// and counts the unplaced ones in view. No registry, or an index that cannot
// be read, leaves the promoter idle with the reason and the last rows as
// they are. It returns what could not be read.
func (r *EnvironmentReconciler) place(ctx context.Context, view *delivery.EnvironmentsView, st placementState, namespaces []string) ([]string, error) {
	if r.Registry == "" {
		view.Idle = "no registry is configured (the chart value registry), so Pacto reads no organization index and places no service"
		return nil, nil
	}
	repo := r.Registry + "/" + orgindex.RepositoryName
	entries, unread, err := r.readIndex(ctx, repo)
	if err != nil {
		view.Idle = "the organization index at " + repo + " could not be read (" + err.Error() + "), so Pacto places no service"
		return []string{"the organization index: " + err.Error()}, nil
	}
	st.complete = st.complete && len(unread) == 0
	st.partial = append(st.partial, unread...)
	for _, ns := range namespaces {
		st.namespaces[ns] = true
	}
	st.advertised = delivery.AdvertisedEnvironments(nil, r.ClusterName, r.NameSource)
	st.hosted = delivery.HostedRungs(st.ladder, st.advertised)
	if st.state, err = r.store().readState(ctx); err != nil {
		view.Idle = "the private state in " + delivery.PlacementsConfigMap + " could not be read (" + err.Error() + "), so Pacto places no service"
		return append(unread, "the private state: "+err.Error()), nil
	}
	if d := st.namespacesDigest; d != "" && d == delivery.NamespacesDigest(st.state.candidates) {
		st.state.AllowedNamespaces = slices.Compact(slices.Sorted(slices.Values(slices.Concat(st.state.AllowedNamespaces, st.state.candidates))))
	}
	if err = r.readStages(ctx, &st); err != nil {
		view.Idle = "the Stages could not be listed (" + err.Error() + "), so Pacto places no service"
		return append(unread, "the Stages: "+err.Error()), nil
	}
	st.unread = unread
	r.readDeclared(ctx, &st)
	st.gitops = r.gitOps(ctx, &st)
	r.readPlacementPolicy(ctx, &st)
	r.platformReader().usePlacements(ctx, &st)
	st.bundles = map[string]string{}
	for _, e := range entries {
		st.bundles[e.Service] = e.Bundle
	}
	rows := []delivery.PlacementRow{}
	for _, e := range entries {
		rows = append(rows, r.placeService(ctx, &st, e)...)
	}
	if len(rows) > maxPlacementRows {
		st.unread = append(st.unread, fmt.Sprintf("%d placement rows; only the first %d are kept", len(rows), maxPlacementRows))
		rows = rows[:maxPlacementRows]
	}
	view.UnplacedCount += countUnplaced(rows)
	view.NamespaceCandidates = len(st.candidates)
	r.adoptPass(ctx, &st, view.Production())
	err = r.finishPass(ctx, rows, &st)
	if n := len(st.missed); n > 0 {
		st.unread = append(st.unread, fmt.Sprintf("%s of delivered services (%s lists them under %s)", words.Count(n, "object", "objects"), delivery.PlacementsConfigMap, unreadKey))
	}
	return st.unread, err
}

// readPlacementPolicy keeps the rules of the placement policy, if one is
// configured, and records why it could not be read in full.
func (r *EnvironmentReconciler) readPlacementPolicy(ctx context.Context, st *placementState) {
	if r.Placement == nil {
		return
	}
	pol, why := r.Placement(ctx)
	if pol != nil {
		st.policy = pol.Rules
	}
	if why == "" {
		return
	}
	st.unread = append(st.unread, why)
	if pol == nil {
		st.unreadSteps[delivery.PlacementFromPolicy] = "the placement policy could not be read"
	}
}

// countUnplaced is how many rows place no stage.
func countUnplaced(rows []delivery.PlacementRow) int {
	n := 0
	for _, row := range rows {
		if row.Stage == "" {
			n++
		}
	}
	return n
}

// finishPass raises the provision operations of declared environments,
// keeps the trusted root of the pointers Pacto created, retires
// what is due (nothing while another tool owns promotion), bounds the private state, writes it with rows and then
// reports the environment events it records.
func (r *EnvironmentReconciler) finishPass(ctx context.Context, rows []delivery.PlacementRow, st *placementState) error {
	r.raiseEnvironments(ctx, st)
	r.syncTrustedRoot(ctx, st)
	if len(st.gateOnly) == 0 {
		r.retirer().retireManaged(ctx, st)
	}
	st.bound()
	if err := r.writePlacements(ctx, rows, st); err != nil {
		return err
	}
	r.retirer().emitFromState(ctx, st.events)
	return nil
}

// maxNamedEntries is how many refused index entries a pass names by tag.
const maxNamedEntries = 3

// readIndex reads the newest entry of each service the index repo lists,
// at most orgindex.MaxServices of them, through the shared entry reader.
// unread says what a bound cut or which entries were refused.
// ponytail: one entry at a time, every pass; read orgindex.Workers at once
// and keep entries by manifest digest if a large index makes a pass slow.
func (r *EnvironmentReconciler) readIndex(ctx context.Context, repo string) ([]orgindex.Entry, []string, error) {
	rr, err := ocireferrer.Open(repo, r.RecordOptions)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, indexReadTimeout)
	defer cancel()
	tags, err := ocireferrer.Tags(ctx, rr, "")
	if err != nil {
		return nil, nil, err
	}
	newest, _ := orgindex.Newest(tags)
	prefixes := slices.Sorted(maps.Keys(newest))
	var unread []string
	if bound := cmp.Or(r.maxServices, orgindex.MaxServices); len(prefixes) > bound {
		unread = append(unread, fmt.Sprintf("the organization index lists %s; only the first %d were read", words.Count(len(prefixes), "service", "services"), bound))
		prefixes = prefixes[:bound]
	}
	var entries []orgindex.Entry
	var refused []string
	for _, p := range prefixes {
		e, err := orgindex.ReadEntry(ctx, rr, repo, newest[p], nil)
		if err != nil {
			refused = append(refused, newest[p])
			continue
		}
		entries = append(entries, e)
	}
	if n := len(refused); n > 0 {
		// The tags alone, never the content of an entry refused.
		named := strings.Join(refused[:min(n, maxNamedEntries)], ", ")
		if n > maxNamedEntries {
			named += fmt.Sprintf(" and %d more", n-maxNamedEntries)
		}
		unread = append(unread, fmt.Sprintf("%d organization index entries could not be read or were refused: %s", n, named))
	}
	return entries, unread, nil
}

// acceptedBundle is the bundle of the version of bundleRepo whose publisher
// verdict is accepted, with that verdict, or why the service waits instead:
// no publisher check, no accepted verdict, a check or a pull that failed (the
// last two noted as missed reads of st).
func (r *EnvironmentReconciler) acceptedBundle(ctx context.Context, st *placementState, svc delivery.ServiceRef, bundleRepo string) (*contract.Bundle, *delivery.PublisherVerdict, string) {
	if r.Accepted == nil {
		return nil, nil, "waiting: publisher not trusted yet (the promoter has no publisher check)"
	}
	v, why, err := r.Accepted(ctx, svc, bundleRepo)
	switch {
	case err != nil:
		st.missed = append(st.missed, "the publisher check of "+bundleRepo+": "+err.Error())
		return nil, nil, "the publisher check could not run: " + err.Error()
	case v == nil:
		return nil, nil, "waiting: publisher not trusted yet (" + why + ")"
	}
	b, err := r.Cluster.Registry().Pull(ctx, bundleRepo+"@"+v.Digest)
	if err != nil {
		st.missed = append(st.missed, "the accepted bundle "+bundleRepo+"@"+v.Digest+": "+err.Error())
		return nil, nil, "the accepted bundle " + bundleRepo + "@" + v.Digest + " could not be read: " + err.Error()
	}
	return b, v, ""
}

// placeService is the rows of the service e names: one waiting row when no
// version of its bundle repository has an accepted publisher verdict, an
// unplaced row per environment this cluster hosts that its accepted
// contract declares while it deploys nothing (none when it declares none),
// else one per environment it should run in that this cluster hosts.
func (r *EnvironmentReconciler) placeService(ctx context.Context, st *placementState, e orgindex.Entry) []delivery.PlacementRow {
	domain, name := fleet.ParseServiceKey(fleet.ServiceKey(e.Service))
	svc := delivery.ServiceRef{Domain: domain, Name: name}
	bundleRepo, _ := contract.SplitOCIDigest(e.Bundle)
	waiting := func(why string) []delivery.PlacementRow {
		st.unsure[envKey(domain, name, "")] = true
		return []delivery.PlacementRow{{Service: name, Domain: domain, Reason: why}}
	}
	b, v, wait := r.acceptedBundle(ctx, st, svc, bundleRepo)
	if wait != "" {
		return waiting(wait)
	}
	c := b.Contract
	if c == nil || c.Service.Name != name {
		st.unsure[envKey(domain, name, "")] = true
		return nil
	}
	st.accepted = append(st.accepted, acceptedRevision(svc, bundleRepo, v, c))
	markAccepted(ctx, r.Cluster.Offerings, bundleRepo, v.Digest, b)
	rec, _ := contract.ReadInferredRecord(b.FS)
	artifact, ok := deployArtifact(c, rec)
	var bind *contract.Bindings
	if !ok {
		var err error
		if bind, err = contract.ReadBindings(b.FS); err != nil || bind == nil { // checked when the block was planned
			r.prunePactos(ctx, st, svc, nil)
			return st.undeployable(svc, c) // Pacto delivers only what publishes a deploy artifact
		}
	}
	in := r.placementInput(st, svc, c, bundleRepo, rec, v)
	deploy := deployInput(c.Service.Name, artifact, v.Identity) // nil with no deploy artifact
	var envs []placedEnv
	rungs, why := st.rungsFor(c.Service)
	if why != "" {
		return waiting(why)
	}
	desired := delivery.DesiredEnvironments(rungs, c.Environments, r.Now())
	if st.platform != nil {
		delivery.CapLifetime(desired, c.Environments, st.platform.Lifetime(), func(env string) (time.Time, bool) { return st.state.createdAt(svc, env) }, r.Now())
	}
	for _, d := range desired {
		if st.hosts(d.Name) { // else another cluster's
			st.desired[envKey(domain, name, d.Name)] = d.RetireFrom
			e := r.placeEnvironment(ctx, st, &in, d, desired)
			e.deploy, e.artifact = deploy, artifact.Ref
			own := ""
			if e.row != nil && e.row.Placement != nil {
				own = e.row.Placement.Namespace
			}
			e.podLabels, e.network = r.networkOf(ctx, st, domain, c, d.Name, own)
			envs = append(envs, e)
		}
	}
	return r.finishService(ctx, st, svc, bundleRepo+"@"+v.Digest, bind, envs)
}

// finishService acts on envs, the placed environments of svc whose accepted
// revision is ref, and returns their rows: with bindings, svc publishes no
// deploy artifact and is only checked (checkOnly); else its Stages are
// managed and no Pacto resource of its bindings is left.
func (r *EnvironmentReconciler) finishService(ctx context.Context, st *placementState, svc delivery.ServiceRef, ref string, bind *contract.Bindings, envs []placedEnv) []delivery.PlacementRow {
	if bind != nil {
		r.checkOnly(ctx, st, svc, ref, bind, envs)
	} else {
		r.prunePactos(ctx, st, svc, nil)
		r.manageService(ctx, st, svc, envs)
	}
	rows := make([]delivery.PlacementRow, 0, len(envs))
	for _, e := range envs {
		rows = append(rows, *e.row)
	}
	return rows
}

// undeployable is an unplaced row for each environment this cluster hosts
// that c, the accepted contract of svc, declares while it publishes no
// deploy artifact: nothing is placed, and the row says why. A contract that
// declares no environment, such as a catalog block, gets none.
func (st *placementState) undeployable(svc delivery.ServiceRef, c *contract.Contract) []delivery.PlacementRow {
	var rows []delivery.PlacementRow
	for _, env := range c.Environments {
		if st.hosts(env.Name) {
			rows = append(rows, delivery.PlacementRow{Service: svc.Name, Domain: svc.Domain, Environment: env.Name, Source: delivery.DesiredFromContract,
				Reason: "not placed: the accepted contract " + c.Service.Version + " declares " + env.Name +
					" but publishes no deploy artifact (publish.deploy), so there is nothing to place"})
		}
	}
	return rows
}

// placementInput is what placing svc, whose accepted version v of
// bundleRepo carries contract c and inferred record rec, decides from.
func (r *EnvironmentReconciler) placementInput(st *placementState, svc delivery.ServiceRef, c *contract.Contract,
	bundleRepo string, rec *contract.InferredRecord, v *delivery.PublisherVerdict) delivery.PlacementInput {
	in := delivery.PlacementInput{Service: svc, Owner: c.Service.Owner.Team, HostedRungs: st.hosted, ClusterUID: r.ClusterID,
		Policy: st.policy, Pactos: st.pactos, Stages: st.stages, HandWritten: st.handWritten, BundleRepository: bundleRepo, GitOps: st.gitops,
		Namespaces: st.namespaces, SystemNamespaces: []string{r.Namespace, "flux-system", "argocd"}, Taken: map[string]string{},
		CreateNamespaces: r.CreateNamespaces, Unread: st.unreadSteps}
	if rec != nil && rec.Declaration != nil {
		in.InferredFrom = rec.Declaration.InferredFrom
	}
	if v.Identity != nil {
		in.Repository = v.Identity.Repository
	}
	return in
}

// placeEnvironment is the row of d, one of the service's desired
// environments this cluster hosts: why it is not placed, or where it is
// placed and who applies the service there.
func (r *EnvironmentReconciler) placeEnvironment(ctx context.Context, st *placementState, in *delivery.PlacementInput, d delivery.DesiredEnvironment, desired []delivery.DesiredEnvironment) placedEnv {
	row := &delivery.PlacementRow{Service: in.Service.Name, Domain: in.Service.Domain, Environment: d.Name, Source: d.Source}
	e := placedEnv{row: row, upstream: d.Upstream}
	switch {
	case d.RetireFrom != "":
		row.Reason = "expired at " + d.RetireFrom + ": retiring"
	case d.Upstream != "" && !slices.ContainsFunc(desired, func(o delivery.DesiredEnvironment) bool { return o.Name == d.Upstream }):
		row.Reason = "the contract opts out of " + d.Upstream + ", which feeds " + d.Name + ": add " + d.Upstream + " to its environments[], since Pacto never skips an upstream gate"
	case d.Upstream != "" && !slices.Contains(st.hosted, d.Upstream):
		if e.remote, row.Reason = r.Peers.upstream(ctx, in.Service, d.Upstream, st.policy); e.remote != nil {
			r.placeIn(ctx, st, in, d.Name, &e)
		}
	default:
		r.placeIn(ctx, st, in, d.Name, &e)
	}
	return e
}

// placeIn places e in rung.
func (r *EnvironmentReconciler) placeIn(ctx context.Context, st *placementState, in *delivery.PlacementInput, rung string, e *placedEnv) {
	in.Rung = rung
	var p delivery.Placement
	p, e.manager, e.workload = r.resolve(ctx, st, *in)
	e.row.Placement = &p
	if p.Placed() {
		in.Taken[p.Namespace] = rung
	}
}

// hosts reports whether this cluster hosts environment name: a ladder rung
// when HostedRungs names it, an environment only the contract declares when
// the cluster's name advertises none or advertises it.
func (st *placementState) hosts(name string) bool {
	if slices.ContainsFunc(st.ladder, func(r delivery.LadderRung) bool { return r.Name == name }) {
		return slices.Contains(st.hosted, name)
	}
	return len(delivery.HostedRungs([]delivery.LadderRung{{Name: name}}, st.advertised)) == 1
}

// resolve places in, then reads who manages the service's workload in the
// namespace it chose and who else runs there, and places it again with
// that: the order never depends on them, only the guard and refusal do. It
// also returns that manager and the workload, nil for the Deployment named
// after the service.
func (r *EnvironmentReconciler) resolve(ctx context.Context, st *placementState, in delivery.PlacementInput) (delivery.Placement, workloadmanager.Manager, *delivery.WorkloadRef) {
	p := delivery.ResolvePlacement(in)
	ns := p.Namespace
	if ns == "" || p.Source == delivery.PlacementFromStage || p.Source == delivery.PlacementFromHandWritten {
		return p, workloadmanager.Manager{}, nil
	}
	in.Managers = map[string]workloadmanager.Manager{}
	m, w, found := r.serviceManager(ctx, st, in, ns)
	occupants := provisioned(r.occupants(ctx, st, ns), in)
	if found {
		in.Managers[ns] = m
		occupants = ownWorkload(occupants, w, in)
	}
	if slices.ContainsFunc(st.state.Objects, func(o managedObject) bool {
		return o.Kind == kindPacto && o.Namespace == ns && o.Name == in.Service.Name && o.Service == in.Service.Name && o.Domain == in.Service.Domain
	}) { // the one checkOnly wrote, its owner unknown until the operator reads its contract
		occupants = credited(occupants, "Pacto "+in.Service.Name, in)
	}
	in.Occupants = map[string][]delivery.NamespaceOccupant{ns: occupants}
	return delivery.ResolvePlacement(in), m, w
}

// ownWorkload is occupants with the service's own workload, the one
// serviceManager found (w, nil for the Deployment named after it), credited
// to the service and its team: a namespace only the service occupies passes.
func ownWorkload(occupants []delivery.NamespaceOccupant, w *delivery.WorkloadRef, in delivery.PlacementInput) []delivery.NamespaceOccupant {
	self := "Deployment/" + in.Service.Name
	if w != nil {
		self = w.Kind + "/" + w.Name
	}
	return credited(occupants, self, in)
}

// credited is occupants with self, when no team is known for it, credited
// to in's service and its team.
func credited(occupants []delivery.NamespaceOccupant, self string, in delivery.PlacementInput) []delivery.NamespaceOccupant {
	out := slices.Clone(occupants)
	for i, o := range out {
		if o.Workload == self && o.Team == "" {
			out[i].Service, out[i].Team = in.Service.Name, in.Owner
		}
	}
	return out
}

// provisioned is occupants with each workload the labelling contract names
// as in's service (its service label), when no team is
// known for it, credited to in's team: what the service's own provisioned
// resources composed in the namespace, such as a cache chart's StatefulSet
// (a chart's objects carry the service label, not managed-by: Helm owns it).
// ponytail: trusts the labels, which only ever let the service's own
// placement pass where they stand; check the composite's owner chain if a
// label alone turns out to be too weak.
func provisioned(occupants []delivery.NamespaceOccupant, in delivery.PlacementInput) []delivery.NamespaceOccupant {
	out := slices.Clone(occupants)
	for i, o := range out {
		if o.Team == "" && o.Service == in.Service.Name && !strings.HasPrefix(o.Workload, "Pacto ") {
			out[i].Team = in.Owner
		}
	}
	return out
}

// serviceManager detects the manager of the service's workload in ns: the
// one its Pacto there targets, else the one its contract was inferred from,
// else the Deployment named after it (w nil). found is false when there is
// none. A workload that cannot be read reads ambiguous, so nothing is
// created.
func (r *EnvironmentReconciler) serviceManager(ctx context.Context, st *placementState, in delivery.PlacementInput, ns string) (m workloadmanager.Manager, w *delivery.WorkloadRef, found bool) {
	kind, name := "Deployment", in.Service.Name
	if _, ins, k, n, ok := fleet.ParseK8sCaller(in.InferredFrom); ok && ins == ns {
		kind, name = k, n
	}
	for _, p := range delivery.PactosFor(st.pactos, ns, in.Service.Name) {
		if w := p.Spec.Target.Workload(); w != nil {
			kind, name = w.Kind, w.Name
		}
	}
	if kind != "Deployment" || name != in.Service.Name {
		w = &delivery.WorkloadRef{Kind: kind, Name: name}
	}
	o, err := r.Cluster.workloadObject(ctx, ns, kind, name)
	switch {
	case apierrors.IsNotFound(err):
		return workloadmanager.Manager{}, w, false
	case err != nil:
		st.missed = append(st.missed, kind+" "+ns+"/"+name+": "+err.Error())
		return workloadmanager.Manager{Name: workloadmanager.Ambiguous, Evidence: "it could not be read"}, w, true
	}
	return r.Cluster.Managers.Detect(o), w, true
}

// workloadKinds are the workloads whose owner a namespace's refusal checks.
// ponytail: Deployments, StatefulSets and DaemonSets; add batch kinds if a
// bare Job turns out to hold a namespace.
var workloadKinds = []string{"DeploymentList", "StatefulSetList", "DaemonSetList"}

// occupants are the Pactos and workloads of ns and whom each belongs to: a
// Pacto's own service and team, and an unknown owner for a workload no Pacto
// there targets. A namespace that cannot be read holds an unknown owner.
func (r *EnvironmentReconciler) occupants(ctx context.Context, st *placementState, ns string) []delivery.NamespaceOccupant {
	if o, ok := st.occupants[ns]; ok {
		return o
	}
	var out []delivery.NamespaceOccupant
	targeted := map[string]bool{}
	for _, p := range st.pactos {
		if p.Metadata.Namespace != ns {
			continue
		}
		o := delivery.NamespaceOccupant{Workload: "Pacto " + p.Metadata.Name}
		if c := p.Status.Contract; c != nil && c.Owner != nil {
			o.Service, o.Team = c.ServiceName, c.Owner.Team
		}
		if w := p.Spec.Target.Workload(); w != nil {
			targeted[w.Kind+"/"+w.Name] = true
		}
		out = append(out, o)
	}
	for _, kind := range workloadKinds {
		list := &metav1.PartialObjectMetadataList{}
		list.SetGroupVersionKind(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: kind})
		if err := r.APIReader.List(ctx, list, client.InNamespace(ns)); err != nil {
			st.missed = append(st.missed, "the workloads in "+ns+": "+err.Error())
			out = append(out, delivery.NamespaceOccupant{Workload: "unreadable " + strings.TrimSuffix(kind, "List") + "s"})
			continue
		}
		for _, w := range list.Items {
			if what := strings.TrimSuffix(kind, "List") + "/" + w.Name; !targeted[what] {
				out = append(out, delivery.NamespaceOccupant{Workload: what, Service: w.Labels[block.LabelService]})
			}
		}
	}
	st.occupants[ns] = out
	return out
}

// readStages lists the cluster's Stages live, so a Stage this pass or the
// last created is never missed: the ones whose UID the state holds are
// Pacto's, a Stage block's place as declared, every other is hand-written,
// whatever its labels say. A Stage the
// state holds that is gone leaves the state (noteStages).
func (r *EnvironmentReconciler) readStages(ctx context.Context, st *placementState) error {
	list := &dv1.StageList{}
	if err := r.APIReader.List(ctx, list); err != nil {
		return err
	}
	st.byName = map[string]*dv1.Stage{}
	live := map[types.UID]*dv1.Stage{}
	for i := range list.Items {
		s := &list.Items[i]
		st.byName[s.Namespace+"/"+s.Name], live[s.UID] = s, s
		o := delivery.StageObject{Metadata: delivery.ObjectMeta{Name: s.Name, Namespace: s.Namespace, Labels: s.Labels}, Spec: s.Spec}
		switch {
		case st.state.owns(s.UID):
		case st.state.ownsBlock(s.UID):
			st.stages = append(st.stages, o)
		default:
			st.handWritten = append(st.handWritten, o)
		}
	}
	st.noteStages(live)
	return nil
}

var (
	gvkApplicationList   = gvkApplication.GroupVersion().WithKind("ApplicationList")
	gvkGitRepositoryList = schema.GroupVersionKind{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "GitRepositoryList"}
)

// gitOps are the Argo CD Applications (when the promoter watches them) and
// Flux Kustomizations with a targetNamespace (unless it runs with
// --flux=false), each with the Git repositories it deploys. A kind the
// cluster does not serve has none; one that cannot be listed is unread.
func (r *EnvironmentReconciler) gitOps(ctx context.Context, st *placementState) []delivery.GitOpsTarget {
	var out []delivery.GitOpsTarget
	list := func(gvk schema.GroupVersionKind) []unstructured.Unstructured {
		l := &unstructured.UnstructuredList{}
		l.SetGroupVersionKind(gvk)
		err := r.APIReader.List(ctx, l)
		if err != nil && !meta.IsNoMatchError(err) {
			st.unread = append(st.unread, "the "+strings.TrimSuffix(gvk.Kind, "List")+"s: "+err.Error())
			st.unreadSteps[delivery.PlacementFromGitOps] = "the " + strings.TrimSuffix(gvk.Kind, "List") + "s could not be listed"
		}
		return l.Items
	}
	if r.Cluster.CacheApplications {
		for _, a := range list(gvkApplicationList) {
			g := delivery.GitOpsTarget{Kind: "Application", Namespace: a.GetNamespace(), Name: a.GetName()}
			g.Destination, _, _ = unstructured.NestedString(a.Object, "spec", "destination", "namespace")
			if u, _, _ := unstructured.NestedString(a.Object, "spec", "source", "repoURL"); u != "" {
				g.Repositories = append(g.Repositories, u)
			}
			srcs, _, _ := unstructured.NestedSlice(a.Object, "spec", "sources")
			for _, src := range srcs {
				if m, ok := src.(map[string]any); ok {
					if u, _ := m["repoURL"].(string); u != "" {
						g.Repositories = append(g.Repositories, u)
					}
				}
			}
			out = append(out, g)
		}
	}
	if r.Cluster.NoFlux {
		return out
	}
	urls := map[string]string{}
	for _, g := range list(gvkGitRepositoryList) {
		urls[g.GetNamespace()+"/"+g.GetName()], _, _ = unstructured.NestedString(g.Object, "spec", "url")
	}
	for _, k := range list(gvkKustomization) {
		g := delivery.GitOpsTarget{Kind: "Kustomization", Namespace: k.GetNamespace(), Name: k.GetName()}
		g.Destination, _, _ = unstructured.NestedString(k.Object, "spec", "targetNamespace")
		kind, _, _ := unstructured.NestedString(k.Object, "spec", "sourceRef", "kind")
		name, _, _ := unstructured.NestedString(k.Object, "spec", "sourceRef", "name")
		ns, _, _ := unstructured.NestedString(k.Object, "spec", "sourceRef", "namespace")
		if u := urls[cmp.Or(ns, k.GetNamespace())+"/"+name]; kind == "GitRepository" && u != "" {
			g.Repositories = []string{u}
		}
		out = append(out, g)
	}
	return out
}

// unreadKey is the key of PlacementsConfigMap that lists the objects of
// delivered services the last pass could not read, update or retire.
const unreadKey = "unread.json"

// writePlacements writes rows as rows.json, the private state as
// stages.json, the namespace candidates as NamespaceCandidatesKey and the
// objects missed as unreadKey of PlacementsConfigMap, which only the
// promoter writes and no reader binding names.
func (r *EnvironmentReconciler) writePlacements(ctx context.Context, rows []delivery.PlacementRow, st *placementState) error {
	st.state.DeclarationTags = r.kept.keptTags(st.state.DeclarationTags)
	b, _ := json.Marshal(rows)     // ponytail: plain strings and bools: Marshal cannot fail
	s, _ := json.Marshal(st.state) // and plain strings
	n, _ := json.Marshal(append([]string{}, slices.Sorted(maps.Keys(st.candidates))...))
	u, _ := json.Marshal(append([]string{}, st.missed...))
	a, _ := json.Marshal(append([]delivery.Adoption{}, st.adoptions[:min(len(st.adoptions), delivery.MaxSnapshotAdoptions)]...))
	return r.writeConfigMap(ctx, delivery.PlacementsConfigMap, map[string]string{"rows.json": string(b), stateKey: string(s),
		delivery.NamespaceCandidatesKey: string(n), unreadKey: string(u), adoptionsKey: string(a)})
}
