/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	ocidigest "github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// notPublished starts the refusal of a version the published gate failed.
const notPublished = "NotPublished: "

// applierUnknown starts the refusal of a plan whose applier Pacto could not tell.
const applierUnknown = "ApplierUnknown: "

func planRefusal(p delivery.Plan) string {
	for _, v := range p.Verdicts {
		switch {
		case v.Result == delivery.Fail && v.Gate == delivery.GatePublished:
			return notPublished + v.Message
		case v.Result == delivery.Fail && v.Gate == delivery.GateApplier:
			return "ApplierConflict: " + v.Message
		case v.Refuses():
			return "GateFailed: " + v.Gate + ": " + v.Message
		}
	}
	return p.Conflicts[0]
}

// newerPromote returns the name of a newer promote on the same Stage that has
// not moved the pointer, ordered by (creationTimestamp, uid).
func (r *OperationReconciler) newerPromote(ctx context.Context, op *dv1.Operation) (string, error) {
	ops, err := stageOps(ctx, r.Client, op.Namespace, op.Spec.Stage)
	if err != nil {
		return "", err
	}
	for _, o := range ops {
		if o.Spec.Type != delivery.TypePromote || o.Status.Applied || o.Status.Phase == delivery.PhaseConcluded || o.UID == op.UID {
			continue
		}
		if c := o.CreationTimestamp.Compare(op.CreationTimestamp.Time); c > 0 || c == 0 && o.UID > op.UID {
			return o.Name, nil
		}
	}
	return "", nil
}

// plan gathers plan()'s inputs from the cluster and the registry and runs it.
// A refusal is final, so it is never decided on a cached Stage that lags the
// apiserver: a refused plan reads the Stage uncached and, if it moved, plans
// again on it, updating stage in place.
func (r *OperationReconciler) plan(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (delivery.Plan, error) {
	if op.Spec.Environment != "" {
		return r.planEnvironment(ctx, op)
	}
	p, err := r.planOn(ctx, op, stage)
	if err != nil || p.Predicted != delivery.PredictRejected {
		return p, err
	}
	fresh := &dv1.Stage{}
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(stage), fresh); err != nil {
		return delivery.Plan{}, err
	}
	if fresh.ResourceVersion == stage.ResourceVersion {
		return p, nil
	}
	*stage = *fresh
	return r.planOn(ctx, op, stage)
}

func (r *OperationReconciler) planOn(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (delivery.Plan, error) {
	in, err := delivery.AssemblePlanInput(ctx, planSources{r.Cluster}, op.Spec, stageObject(stage), op.Status.ActorClass, r.now(), r.Policy.ManifestInspector)
	if err != nil {
		return delivery.Plan{}, err
	}
	in.RequireOwnerTeam, in.Gates, in.RefuseRawInfra, in.Allowed = r.Policy.RequireOwnerTeam, r.Gates, r.Policy.RefuseRawInfra, r.Cluster.Allowed
	in.VulnerabilityDefaults = r.Policy.Vulnerabilities
	in.ProductionEnvironments, in.BreakGlassMinutes = r.Environments.withProduction(ctx, r.Policy).ProductionEnvironments, r.Policy.BreakGlassMinutes
	if op.Spec.Type == delivery.TypeAutonomyRamp {
		owns, err := ownedBy(ctx, r.Environments)
		if err != nil {
			return delivery.Plan{}, err
		}
		in.Owned = func(s delivery.StageObject) bool { return owns(types.UID(s.Metadata.UID)) }
	}
	if op.Spec.Type == delivery.TypeProvision {
		in.Production, in.Ladder = r.Environments.ladder(ctx)
	}
	if op.Spec.Type == delivery.TypeAdopt || op.Spec.Type == delivery.TypeRelease {
		in.AdoptionObjects = r.Environments.AdoptionObjects(client.ObjectKeyFromObject(stage))
	}
	if op.Spec.Type == delivery.TypePromote {
		in.Managed = managedStage(ctx, r.Environments, stage)
		// The promoter never plans a promote on a stale detection: the
		// workloads may have changed hands since the Stage last reconciled.
		st := r.Cluster.detectApplier(ctx, stage, r.now())
		in.Status.Applier = &st
		in.DeclaredGates = r.declaredGates(ctx, stage, in.To)
		// Every promote asks the placement question while it waits for a
		// person, the automatic one included: only its approval confirms it.
		q, err := r.Environments.question(ctx, stage, false)
		if err != nil {
			return delivery.Plan{}, err
		}
		p := delivery.PlanFor(ctx, in)
		holdForPlacement(&p, q)
		return p, nil
	}
	return delivery.PlanFor(ctx, in), nil
}

// holdForPlacement holds a promote of a Stage whose placement waits for a
// person (q, the placement sentence) on every level and whoever raised it,
// and starts its question with q: confirmPlacement counts only an approval
// of a promote that asked it, so a promote that skipped it would wait out
// its deadline. It only ever holds: a refused or waiting plan stays as it
// is, and the gates in pkg/delivery never read a placement.
func holdForPlacement(p *delivery.Plan, q string) {
	if q == "" || strings.HasPrefix(p.Question, q) || p.Predicted == delivery.PredictRejected || p.Predicted == delivery.PredictWaits {
		return
	}
	if p.Floor.Human {
		p.Question = q + " " + p.Question
	} else {
		p.Question = q + " Approve " + ocidigest.Short(p.To) + "? Asked of: " + cmp.Or(strings.Join(p.Floor.Owners, ", "), "any person")
	}
	p.Floor.Human, p.Floor.Decision, p.Predicted = true, delivery.Approve, delivery.PredictHeld
}

// managedStage says Pacto created stage, as wireConnections requires before
// it writes the connection patch: the managed label and the private state's
// record of its UID. An unreadable private state reads managed:
// PlanInput.Managed only ever refuses, and wireConnections fails on it too.
func managedStage(ctx context.Context, envs *EnvironmentReconciler, stage *dv1.Stage) bool {
	if stage.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		return false
	}
	owns, err := ownedBy(ctx, envs)
	return err != nil || owns(stage.UID)
}

func stageObject(s *dv1.Stage) delivery.StageObject {
	return delivery.StageObject{Metadata: delivery.ObjectMeta{Name: s.Name, Namespace: s.Namespace, UID: string(s.UID), Annotations: s.Annotations}, Spec: s.Spec, Status: s.Status}
}

// planSources is delivery.PlanSources over the promoter's own clients, for
// the operation reconciler and the stage reconciler's shadow plans.
type planSources struct{ c Cluster }

func (p planSources) Revisions(ctx context.Context, stage delivery.StageObject, from, to string) (delivery.Revision, delivery.Revision) {
	a, err := p.c.applier(ctx, stage.Metadata.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		why := "the applier: " + err.Error()
		return delivery.Revision{Digest: from, Err: why}, delivery.Revision{Digest: to, Err: why}
	}
	s := a.src()
	reg := p.c.registryFor(s)
	return delivery.ResolveRevision(ctx, reg, s.repo, from), delivery.ResolveRevision(ctx, reg, s.repo, to)
}

// Manifests inspects the deploy artifact digest from the Stage's apply
// repository, into the target the applier object and the Kustomizations
// give, judging scope with the built-in kinds first and the manager's
// RESTMapper behind them.
func (p planSources) Manifests(ctx context.Context, stage delivery.StageObject, digest string) delivery.ManifestInspection {
	a, err := p.c.applier(ctx, stage.Metadata.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		return delivery.ManifestInspection{Namespace: stage.Metadata.Namespace, Unread: []string{"the applier: " + refusal.Cause(ctx, err)}}
	}
	return p.c.inspect(ctx, stage, a, digest)
}

// inspect is Manifests through the applier a already read.
func (c Cluster) inspect(ctx context.Context, stage delivery.StageObject, a applier, digest string) delivery.ManifestInspection {
	ks, ksErr := c.kustomizations(ctx)
	s := a.src()
	target := delivery.ManifestTargetOf(stage, a.object().Object, ks, refusal.CauseErr(ctx, ksErr))
	target.Infra = c.Infra
	return delivery.InspectRevision(ctx, c.registryFor(s), s.repo, digest, target, scopeFrom(c.Client.RESTMapper()))
}

// Contract reads a consumer contract reference with the registry client of
// the Stage's apply repository, as Revisions reads the contracts it names.
func (p planSources) Contract(ctx context.Context, stage delivery.StageObject, ref string) delivery.Revision {
	a, err := p.c.applier(ctx, stage.Metadata.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		return delivery.Revision{ContractRef: ref, Err: "the applier: " + refusal.Cause(ctx, err)}
	}
	return delivery.ResolveContract(ctx, p.c.registryFor(a.src()), ref)
}

// LastProvisioned is what the Stage's last succeeded provision handed off.
func (p planSources) LastProvisioned(ctx context.Context, stage delivery.StageObject) (string, error) {
	ops, err := stageOps(ctx, p.c.Client, stage.Metadata.Namespace, stage.Metadata.Name)
	if err != nil {
		return "", err
	}
	return lastProvisioned(ops), nil
}

// noProvisioningReports is why the promoter reads no provisioning reports.
const noProvisioningReports = "the promoter reads no provisioning reports, so the Evidence Server is off or not wired to it"

// AdapterProofs reads the adapters' conformance proofs with the
// configured reader; with none every adapter's conformance is unknown.
func (p planSources) AdapterProofs(ctx context.Context, _ delivery.StageObject, refs []string) []delivery.AdapterProofs {
	if p.c.AdapterProofs == nil {
		return delivery.UnreadProofs(refs, "the promoter reads no conformance proofs")
	}
	return p.c.AdapterProofs(ctx, refs)
}

// Interfaces reads with Cluster.Interfaces; with none every interface
// reference is unknown.
func (p planSources) Interfaces(ctx context.Context, _ delivery.StageObject) delivery.InterfaceReader {
	if p.c.Interfaces == nil {
		return delivery.InterfaceReader{Why: "the promoter reads no platform map"}
	}
	return p.c.Interfaces(ctx)
}

// Offerings checks the offerings' signatures with Cluster.Offerings; with
// none configured it checks nothing, which reads acceptance unknown.
func (p planSources) Offerings(ctx context.Context, _ delivery.StageObject, refs []string) []delivery.OfferingRevision {
	if p.c.Offerings == nil || len(refs) == 0 {
		return nil
	}
	return p.c.Offerings(ctx, refs)
}

// noEvidenceReader is why the promoter read no vulnerability evidence.
const noEvidenceReader = "the promoter reads no vulnerability evidence"

// Vulnerabilities reads to's evidence with Cluster.Vulnerabilities; with
// none configured it is unread, never clean.
func (p planSources) Vulnerabilities(ctx context.Context, stage delivery.StageObject, to delivery.Revision) (vuln.Evidence, []vuln.Exception) {
	if p.c.Vulnerabilities == nil {
		return vuln.Evidence{Err: noEvidenceReader}, nil
	}
	return p.c.Vulnerabilities(ctx, stage, to)
}

// ErrorBudget reads the Stage's error budget live from Cluster.Budgets.
func (p planSources) ErrorBudget(ctx context.Context, stage delivery.StageObject, source string) delivery.ErrorBudget {
	return p.c.Budgets.Read(ctx, stage.Spec.Service.Name, stage.Spec.Environment, source, time.Now())
}

// PeerStages reads the Stages other member clusters record for the Stage's
// service and environment with Cluster.PeerStages; none without it.
func (p planSources) PeerStages(ctx context.Context, stage delivery.StageObject) ([]delivery.StageObject, error) {
	if p.c.PeerStages == nil {
		return nil, nil
	}
	return p.c.PeerStages(ctx, stage.Spec.Service, stage.Spec.Environment)
}

// Provisioned reads the provisioning reports with Cluster.Provisioned;
// with none configured they are unread, never an empty complete answer.
func (p planSources) Provisioned(ctx context.Context) ([]fleet.RawProvisioning, string) {
	if p.c.Provisioned == nil {
		return nil, noProvisioningReports
	}
	return p.c.Provisioned(ctx)
}

// AdapterSilence is Cluster.AdapterSilence.
func (p planSources) AdapterSilence() time.Duration { return p.c.AdapterSilence }

func (p planSources) Pactos(ctx context.Context) ([]delivery.PactoView, error) {
	return p.c.pactos(ctx)
}

func (p planSources) Kustomizations(ctx context.Context) ([]delivery.KustomizationView, error) {
	return p.c.kustomizations(ctx)
}

// Members reads the clusters that joined this one, or none.
func (p planSources) Members(ctx context.Context, environment string, known map[string]bool) delivery.Members {
	if p.c.Members == nil {
		return delivery.Members{}
	}
	return p.c.Members(ctx, environment, known)
}

// Place is where this cluster's Stages render (Cluster.Place); with none
// configured nothing can be told, so every producer check reads Unknown.
func (p planSources) Place(ctx context.Context) delivery.RenderPlace {
	if p.c.Place == nil {
		return delivery.RenderPlace{}
	}
	return p.c.Place(ctx)
}

// WithIngestRules is place with the rules of the placement policy policy
// verifies (Publishers.VerifiedPlacement), which an ingest's trust reads; a
// policy that is not read leaves none, which trusts nothing.
func WithIngestRules(place func(context.Context) delivery.RenderPlace, policy func(context.Context) (*delivery.PlacementPolicy, string)) func(context.Context) delivery.RenderPlace {
	return func(ctx context.Context) delivery.RenderPlace {
		p := place(ctx)
		if pol, why := policy(ctx); pol != nil && why == "" {
			p.Ingest.Rules = pol.Rules
		}
		return p
	}
}

// OwnPlace is Cluster.Place for the cluster clusterID: its Stages render
// on it, and it is its own hub unless it is a member, whose hub's uid it
// does not know. Its producer inventory is read live through c on every
// plan (InstalledProducers, a hosted producer's artifact read through
// files, as is the package a producer artifact declares); one that cannot
// be read leaves every producer's presence Unknown.
// A nil c reads none.
func OwnPlace(clusterID string, member bool, c client.Reader, files HostedFiles) func(context.Context) delivery.RenderPlace {
	return func(ctx context.Context) delivery.RenderPlace {
		p := delivery.RenderPlace{Cluster: clusterID, Hub: clusterID}
		if member {
			p.Hub = ""
		}
		if c == nil {
			return p
		}
		if held, err := InstalledProducers(ctx, c, files); err == nil {
			p.Producers = map[string][]block.InstalledProducer{clusterID: held}
		}
		if files != nil {
			p.Package = func(ref string) (string, error) { return block.DeclaredPackage(ctx, files, ref) }
		}
		return p
	}
}

// Namespace reads a restore's target namespace live, with the promoter's
// own permissions: a read it may not make is unknown, so a person decides.
// ponytail: the chart grants the promoter no list on these kinds, so its
// own plan asks a person for every restore into an existing namespace; the
// client plan the person reviewed names the objects.
func (p planSources) Namespace(ctx context.Context, name string) delivery.NamespaceView {
	ns := &unstructured.Unstructured{}
	ns.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "Namespace"})
	if err := p.c.Client.Get(ctx, client.ObjectKey{Name: name}, ns); err != nil {
		if apierrors.IsNotFound(err) {
			return delivery.NamespaceView{}
		}
		return delivery.NamespaceView{Why: err.Error()}
	}
	v := delivery.NamespaceView{Exists: true}
	for _, k := range delivery.RestoreKinds {
		l := &unstructured.UnstructuredList{}
		l.SetGroupVersionKind(schema.GroupVersionKind{Group: k.Group, Version: k.Version, Kind: k.Kind + "List"})
		if err := p.c.Client.List(ctx, l, client.InNamespace(name)); err != nil {
			return delivery.NamespaceView{Exists: true, Why: "listing " + k.Resource + ": " + err.Error()}
		}
		for _, o := range l.Items {
			v.Objects = append(v.Objects, k.Kind+"/"+o.GetName())
		}
	}
	return v
}

// list lists a backup inventory kind with the promoter's client, nil when
// the cluster does not serve it (delivery.ObjectLister).
func (p planSources) list(ctx context.Context, k delivery.ListedKind, ns string) ([]map[string]any, error) {
	l := &unstructured.UnstructuredList{}
	l.SetGroupVersionKind(schema.GroupVersionKind{Group: k.Group, Version: k.Version, Kind: k.Kind + "List"})
	var opts []client.ListOption
	if ns != "" {
		opts = append(opts, client.InNamespace(ns))
	}
	if err := p.c.Client.List(ctx, l, opts...); err != nil {
		if meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]map[string]any, len(l.Items))
	for i := range l.Items {
		out[i] = l.Items[i].Object
	}
	return out, nil
}

// Backups lists the backups in ns, so the restore gate judges the
// inventory the restore dialog lists (delivery.BackupSource, cold test 11
// B3).
func (p planSources) Backups(ctx context.Context, ns string) ([]delivery.Backup, error) {
	return delivery.ListBackups(ctx, p.list, ns)
}

// ContinuousLogs lists the continuous logs in ns, so the restore gate
// judges a point in time by the recovery record the dialog reads.
func (p planSources) ContinuousLogs(ctx context.Context, ns string) ([]fleet.ContinuousLog, error) {
	return delivery.ListContinuousLogs(ctx, p.list, ns)
}

func (p planSources) Describe(ctx context.Context, stage delivery.StageObject, digest string) delivery.Revision {
	return p.c.describe(ctx, stage, digest)
}

// Stages lists every Stage, so a blocked plan can place its consumers and a
// service-wide raise can tell, by UID, the Stages Pacto created.
func (p planSources) Stages(ctx context.Context) ([]delivery.StageObject, error) {
	list := &dv1.StageList{}
	if err := p.c.Client.List(ctx, list); err != nil {
		return nil, err
	}
	out := make([]delivery.StageObject, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, stageObject(&list.Items[i]))
	}
	return out, nil
}

// Upstream reads the status of the Stage this one takes its candidates from.
// It is nil when there is none, and nil with why when it does not exist or
// the promoter may not read it: the published gate then refuses, as nothing
// it offers is known. Any other read error is returned, so the operation is
// planned again. A Stage in another cluster is read from its signed records,
// and why says why that gave nothing.
func (p planSources) Upstream(ctx context.Context, stage delivery.StageObject) (*delivery.StageStatus, string, error) {
	if stage.Spec.Candidates.UpstreamRecords != nil {
		s, why := p.c.remote(ctx, &dv1.Stage{Spec: stage.Spec, Status: stage.Status})
		return s, why, nil
	}
	up := stage.Spec.Candidates.UpstreamStage
	if up == nil {
		return nil, "", nil
	}
	ns := cmp.Or(up.Namespace, stage.Metadata.Namespace)
	s := &dv1.Stage{}
	if err := p.c.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: up.Name}, s); err != nil {
		if apierrors.IsNotFound(err) || apierrors.IsForbidden(err) {
			return nil, "the upstream Stage " + ns + "/" + up.Name + " cannot be read: " + err.Error(), nil
		}
		return nil, "", err
	}
	return &s.Status, "", nil
}
