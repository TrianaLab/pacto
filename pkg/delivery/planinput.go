package delivery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// PlanSources is what planning reads beyond the operation and its Stage. The
// promoter and every client implement it over their own clients, so all of
// them gather a plan's input the same way (AssemblePlanInput) and predict
// what the promoter does.
type PlanSources interface {
	// Revisions resolves from and to through the Stage's apply repository,
	// each with Err set when it could not be read.
	Revisions(ctx context.Context, stage StageObject, from, to string) (Revision, Revision)
	// Upstream is the status of the Stage this one takes its candidates
	// from: nil with no upstream, and nil with why when it does not exist,
	// may not be read or its records gave nothing. An error is a read that
	// failed otherwise: planning stops rather than judge without it.
	Upstream(ctx context.Context, stage StageObject) (status *StageStatus, why string, err error)
	Pactos(ctx context.Context) ([]PactoView, error)
	Stages(ctx context.Context) ([]StageObject, error)
	Kustomizations(ctx context.Context) ([]KustomizationView, error)
	// Describe reads what a digest on a consumer's Stage carries, bounded
	// (PlanInput.Candidates).
	Describe(ctx context.Context, stage StageObject, digest string) Revision
	// Manifests inspects the deploy artifact digest through the Stage's
	// apply repository, bounded (PlanInput.Manifests).
	Manifests(ctx context.Context, stage StageObject, digest string) ManifestInspection
	// Contract reads the contract a digest-pinned contract reference names
	// (ResolveContract), with the registry client the Stage's apply
	// repository is read with; Err set when it could not be read.
	Contract(ctx context.Context, stage StageObject, ref string) Revision
	// LastProvisioned is the consumer contract reference the Stage's last
	// succeeded provision handed off, "" for none.
	LastProvisioned(ctx context.Context, stage StageObject) (string, error)
	// Offerings checks, under the installation's publisher rules, the
	// signature of the offering each configuration reference in refs names.
	Offerings(ctx context.Context, stage StageObject, refs []string) []OfferingRevision
	// AdapterProofs reads, under the installation's trust, the
	// conformance proofs attached to each adapter ref in refs, the
	// adapter's publisher and, for a brownfield proof, the target as the
	// cluster holds it now. A reader that reads none says so in Err.
	AdapterProofs(ctx context.Context, stage StageObject, refs []string) []AdapterProofs
	// Interfaces is what resolves the configurations that reference a
	// canonical interface (InterfaceReader), with Why set when it reads
	// none: they stay unknown then.
	Interfaces(ctx context.Context, stage StageObject) InterfaceReader
	// Provisioned reads the provisioning reports providers' adapters sent,
	// and why they are not all read ("" when they are): with no report
	// source Pacto cannot tell who else uses a resource.
	Provisioned(ctx context.Context) ([]fleet.RawProvisioning, string)
	// AdapterSilence is how long an adapter may go without any report before
	// its reports read Unknown (fleet.BuildOptions.AdapterSilence); zero
	// keeps fleet.DefaultAdapterSilence.
	AdapterSilence() time.Duration
	// Members are the hub's members a promote in environment reads beyond
	// the hub's own Pactos, known the environments the hub's Stages declare
	// (KnownEnvironments); Members{} with none.
	Members(ctx context.Context, environment string, known map[string]bool) Members
	// Place is where the claims of a Stage of this cluster render and the
	// producers each cluster reports installed; a zero RenderPlace when
	// none of it can be told.
	Place(ctx context.Context) RenderPlace
	// Namespace reads a restore's target namespace through the reader's
	// own view: whether it exists and the objects of RestoreKinds in it.
	Namespace(ctx context.Context, name string) NamespaceView
	// Vulnerabilities reads the evidence attached to the images of to's
	// bundle and the exceptions that cover it (PlanInput.Vulnerabilities),
	// with the reader's own registry client and publisher trust.
	Vulnerabilities(ctx context.Context, stage StageObject, to Revision) (vuln.Evidence, []vuln.Exception)
	// ErrorBudget reads the error budget of the Stage's service in its
	// environment from the named source ("" for the default order), with
	// the reader's own sources: one that reads none answers it unknown.
	ErrorBudget(ctx context.Context, stage StageObject, source string) ErrorBudget
	// PeerStages are the Stages of the Stage's service in its environment
	// that other member clusters record, read from their signed streams
	// (PlanInput.PeerStages); none, nil error, where no member is read.
	PeerStages(ctx context.Context, stage StageObject) ([]StageObject, error)
}

// AssemblePlanInput gathers everything PlanFor reads for spec on stage, raised
// by an actor of class. Only a promote reads beyond the operation itself,
// apart from the To revision of any other pointer move: its contract version
// is what a version-matching verify gate checks (Plan.ToVersion). With inspect
// (ClassPolicy.ManifestInspector), pacto.manifests judges a promote's deploy
// artifact. The artifacts of a promote or a rollback are read only when
// PlanFor asks, for that gate or the objects diff: never here.
func AssemblePlanInput(ctx context.Context, src PlanSources, spec OperationSpec, stage StageObject, class ActorClass, now time.Time, inspect bool) (PlanInput, error) {
	in := PlanInput{Spec: spec, Stage: stage.Spec, Status: stage.Status, Namespace: stage.Metadata.Namespace, Class: class,
		Name: stage.Metadata.Name, Cluster: stage.Metadata.Cluster,
		From: Revision{Digest: spec.Params.From}, To: Revision{Digest: spec.Params.To}, InspectManifests: inspect, Now: now}
	if b, ok := src.(ReplicaBound); ok && spec.Type == TypeScaleOverride {
		if n, ok := b.ReplicaMax(ctx, stage); ok {
			in.ReplicaMax = &n
		}
	}
	if out, done, err := assembleOwnReads(ctx, src, in, stage, now); done {
		return out, err
	}
	inspectSides(src, stage, &in)
	// A rollback a person or agent raised is projected onto the graph too
	// (rollbackImpact); the promoter's own rollbacks read only both versions,
	// the running one naming the team a question after release is asked of.
	graph := spec.Type == TypePromote || spec.Type == TypeRollback && class != ClassController
	if !graph {
		if spec.Facet == FacetPointer && spec.Params.To != "" {
			in.From, in.To = src.Revisions(ctx, stage, spec.Params.From, spec.Params.To)
		}
		return in, nil
	}
	var err error
	if spec.Type == TypePromote {
		if in.Upstream, in.UpstreamErr, err = src.Upstream(ctx, stage); err != nil {
			return in, err
		}
	}
	in.From, in.To = src.Revisions(ctx, stage, spec.Params.From, spec.Params.To)
	if spec.Type == TypePromote {
		promoteReads(ctx, src, stage, &in)
		in.Place = src.Place(ctx)
		in.PeerStages, in.PeerStagesErr = src.PeerStages(ctx, stage)
		in.PeerStagesErr = refusal.CauseErr(ctx, in.PeerStagesErr)
	}
	pactos, listErr := src.Pactos(ctx)
	in.Stages, in.StagesErr = stagesOf(ctx, src)
	ks, ksErr := src.Kustomizations(ctx)
	ksErr = refusal.CauseErr(ctx, ksErr)
	pactos, in.Misplaced = EnvironmentPactos(pactos, in.Stages, ks, errors.Join(in.StagesErr, ksErr), stage.Spec.Environment)
	in.Candidates = src.Describe
	in.Snapshot, err = Snapshot(ctx, pactos, listErr, []Revision{in.From, in.To}, now, src.Members(ctx, stage.Spec.Environment, KnownEnvironments(in.Stages)))
	return in, err
}

// assembleOwnReads gathers the input of an operation type that reads only
// what it names itself; done is false for every other type.
func assembleOwnReads(ctx context.Context, src PlanSources, in PlanInput, stage StageObject, now time.Time) (PlanInput, bool, error) {
	switch {
	case in.Spec.Type == TypeProvision:
		out, err := assembleProvision(ctx, src, in, stage, now)
		return out, true, err
	case in.Spec.Type == TypeRestore || in.Spec.Type == TypeBackup: // a backup reads what a restore reads
		return assembleRestore(ctx, src, in, stage), true, nil
	case in.Spec.Type == TypeDeleteData:
		return assembleDeleteData(ctx, src, in), true, nil
	case in.Spec.Type == TypeAutonomy:
		assembleAutonomy(ctx, src, stage, &in)
	case in.Spec.Type == TypeRotateSecret && stage.Status.Pointer != "":
		_, in.Rotated = src.Revisions(ctx, stage, "", stage.Status.Pointer)
	case in.Spec.Type == TypeAutonomyRamp:
		assembleRamp(ctx, src, stage, &in)
	default:
		return in, false, nil
	}
	return in, true, nil
}

// inspectSides lets a promote or a rollback read the deploy artifacts of
// both sides, for pacto.manifests and the objects diff: lazily, so only a
// plan that is not rejected reads them (PlanFor).
func inspectSides(src PlanSources, stage StageObject, in *PlanInput) {
	spec := in.Spec
	if spec.Type != TypePromote && spec.Type != TypeRollback || spec.Params.To == "" {
		return
	}
	in.Manifests = func(ctx context.Context) ManifestInspection { return src.Manifests(ctx, stage, spec.Params.To) }
	if spec.Params.From != "" {
		in.FromManifests = func(ctx context.Context) ManifestInspection { return src.Manifests(ctx, stage, spec.Params.From) }
	}
}

// promoteReads sets what only a promote reads once both sides are read: the
// revision its provision plans from, a read of the incoming revision's
// evidence a vulnerability gate (the Stage's own or a gate block on the
// map's step) makes when it asks, and the read of the error budget a budget gate makes
// when it asks.
func promoteReads(ctx context.Context, src PlanSources, stage StageObject, in *PlanInput) {
	in.ProvisionBase, in.ProvisionBaseWhy, in.ProvisionBaseCause = provisionBase(ctx, src, stage, in.From)
	in.ErrorBudget = func(ctx context.Context, source string) ErrorBudget { return src.ErrorBudget(ctx, stage, source) }
	to := in.To
	in.Vulnerabilities = func(ctx context.Context) (vuln.Evidence, []vuln.Exception) {
		return src.Vulnerabilities(ctx, stage, to)
	}
}

// provisionBase is the revision the Stage's last succeeded provision handed
// off, read (from when it is the same one, empty for none), or why it is
// unknown: the provision a promote raises plans from it.
func provisionBase(ctx context.Context, src PlanSources, stage StageObject, from Revision) (_ *Revision, why, cause string) {
	last, err := src.LastProvisioned(ctx, stage)
	switch {
	case err != nil:
		cctx, causes := refusal.CollectCauses(ctx)
		why = "the provisions of Stage " + stage.Metadata.Name + " could not be listed: " + refusal.Cause(cctx, err)
		return nil, why, causes()
	case last == "":
		return &Revision{}, "", ""
	case sameRef(last, from.ContractRef):
		return &from, "", ""
	}
	r := src.Contract(ctx, stage, last)
	return &r, "", ""
}

// assembleAutonomy gathers a level change. A raise asks the team of the
// contract running now: the pointer, or what GitOps' source reports while the
// Stage observes; and lists the Stages, so pacto.readiness can tell whether the
// Stage ends its service's chain. Level names are not digests, so nothing else
// is read.
func assembleAutonomy(ctx context.Context, src PlanSources, stage StageObject, in *PlanInput) {
	in.From, in.To = Revision{}, Revision{}
	if Level(in.Spec.Params.To).rank() <= Level(in.Spec.Params.From).rank() {
		return
	}
	in.Stages, in.StagesErr = stagesOf(ctx, src)
	running := stage.Status.Pointer
	if running == "" && stage.Status.ObservedRevision != nil {
		running = stage.Status.ObservedRevision.Digest
	}
	if running != "" {
		in.From, _ = src.Revisions(ctx, stage, running, running)
	}
}

// assembleRamp gathers a service-wide raise: every Stage, and as From the
// revision running on the service's production Stage, whose readiness the
// raise needs. It finds that Stage by the name and chain rules alone, since
// callers copy the policy afterwards; rampGate reads the Stage the policy
// names through Candidates when they disagree.
func assembleRamp(ctx context.Context, src PlanSources, stage StageObject, in *PlanInput) {
	in.Stages, in.StagesErr = stagesOf(ctx, src)
	in.Candidates = src.Describe
	if prod := RampProductionStage(stage.Spec.Service, in.Stages, nil); prod != nil && prod.Status.Pointer != "" {
		in.From = src.Describe(ctx, *prod, prod.Status.Pointer)
	}
}

// ProvisionedSourceID is the fleet source the provisioning reports a
// provision plan reads are folded in under.
const ProvisionedSourceID = "provisioning"

// assembleProvision gathers a provision's input: both consumer revisions
// through their own repositories, the revision running in the Stage's
// environment, the offerings' signature checks and the provisioning reports
// folded into the snapshot (partial, with why, when they are read in part).
//
// A contract reference is read with the reader's own registry credentials,
// so only the two the Stage provisions are read: To when it is the revision
// running there and From when it is the one the last succeeded provision
// handed off. Any other reference is never read; the plan refuses it
// (refusal, provisionTargetGate).
func assembleProvision(ctx context.Context, src PlanSources, in PlanInput, stage StageObject, now time.Time) (PlanInput, error) {
	in.From, in.To = Revision{}, Revision{}
	pactos, listErr := src.Pactos(ctx)
	if sb := in.Spec.Params.Sandbox; sb != nil {
		// A sandbox has no consumer revision: it renders its own values
		// over the offering, whatever runs in the environment.
		in.To = SandboxRevision(ctx, sb, src.Contract(ctx, stage, sb.Ref()))
	} else if err := assembleRunning(ctx, src, &in, stage, pactos, listErr); err != nil {
		return in, err
	}
	if referencesAnInterface(in.From, in.To) {
		ir, env := src.Interfaces(ctx, stage), stage.Spec.Environment
		in.From, in.To = ResolveInterfaces(ctx, in.From, env, ir), ResolveInterfaces(ctx, in.To, env, ir)
	}
	in.Stages, in.StagesErr = stagesOf(ctx, src)
	in.Offerings = src.Offerings(ctx, stage, offeringRefs(in.From, in.To))
	if refs := adapterRefs(in.To); len(refs) > 0 {
		in.Adapters = src.AdapterProofs(ctx, stage, refs)
	}
	in.Place = src.Place(ctx)
	pctx, causes := refusal.CollectCauses(ctx)
	raws, why := src.Provisioned(pctx)
	col := &fleet.Collection{Provisioning: raws}
	if in.ProvisionedWhy, in.ProvisionedCause = why, causes(); why != "" {
		col.Limitations = []fleet.Limitation{{Code: "PROVISIONING_UNREADABLE", Source: ProvisionedSourceID, Message: "the provisioning reports were read in part: " + why}}
	}
	in.StatusValues, in.Provisioned = StatusValues(pactos), raws
	sides := []Revision{in.From, in.To}
	sides = append(sides, offeringSides(sides...)...)
	if in.Spec.Params.Sandbox != nil {
		sides = nil // a sandbox's revision is no service's
	}
	var err error
	in.Snapshot, err = snapshot(ctx, pactos, listErr, sides, fleet.BuildOptions{Now: func() time.Time { return now }, AdapterSilence: src.AdapterSilence()}, Members{},
		fleet.NewMemorySource(ProvisionedSourceID, fleet.SourceKindEvidenceHTTP, col))
	return in, err
}

// runningRevision is RunningRevision with why the Pactos could not be
// listed, the failed call kept apart as its cause (sec-c p12 fixL).
func runningRevision(ctx context.Context, stage StageObject, pointer Revision, pactos []PactoView, listErr error) (running, why, cause string) {
	running, why = RunningRevision(stage, pointer, pactos)
	if why != "" && listErr != nil {
		cctx, causes := refusal.CollectCauses(ctx)
		why += "; the Pactos could not be listed: " + refusal.Cause(cctx, listErr)
		cause = causes()
	}
	return running, why, cause
}

// assembleRunning reads the revision running in the Stage's environment,
// the one the last provision handed off, and each of them the provision
// names (To and From) when it is that very revision.
func assembleRunning(ctx context.Context, src PlanSources, in *PlanInput, stage StageObject, pactos []PactoView, listErr error) error {
	var pointer Revision
	if stage.Status.Pointer != "" {
		_, pointer = src.Revisions(ctx, stage, stage.Status.Pointer, stage.Status.Pointer)
	}
	in.Running, in.RunningWhy, in.RunningCause = runningRevision(ctx, stage, pointer, pactos, listErr)
	last, err := src.LastProvisioned(ctx, stage)
	if err != nil {
		return fmt.Errorf("the provisions of Stage %s could not be listed: %w", stage.Metadata.Name, err)
	}
	in.LastProvisioned = last
	if to := in.Spec.Params.To; to != "" { // none while the environment retires
		in.To = Revision{ContractRef: to, Err: "not read: only the revision running in " + stage.Spec.Environment + " is"}
		if in.RunningWhy == "" && sameRef(to, in.Running) {
			in.To = src.Contract(ctx, stage, to)
		}
	}
	if from := in.Spec.Params.From; from != "" {
		in.From = Revision{ContractRef: from, Err: "not read: only the revision the last provision handed off is"}
		if sameRef(from, last) {
			in.From = src.Contract(ctx, stage, from)
		}
	}
	return nil
}

// offeringSides are the providers the configuration references of revs
// resolved to, as revisions of the snapshot, sorted and once each: a
// provider's report about a configuration matches only a use whose provider
// the snapshot holds, so without them every such report would be dropped.
func offeringSides(revs ...Revision) []Revision {
	byRef := map[string]Revision{}
	for _, rev := range revs {
		for _, r := range rev.ConfigRefs {
			repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(r.Ref))
			if r.Provider == nil || r.Err != nil || digest == "" {
				continue
			}
			ref := "oci://" + repo + "@" + digest
			byRef[ref] = Revision{ContractRef: ref, Digest: digest, Bundle: &contract.Bundle{Contract: r.Provider, FS: r.ProviderFS}}
		}
	}
	out := make([]Revision, 0, len(byRef))
	for _, ref := range slices.Sorted(maps.Keys(byRef)) {
		out = append(out, byRef[ref])
	}
	return out
}

// offeringRefs is the ref of every bundle that provides an offering a
// configuration reference of revs resolved to (ResolvedConfigRef.OfferingRef,
// the bundle whose signature is checked), sorted and once each.
func offeringRefs(revs ...Revision) []string {
	var out []string
	for _, rev := range revs {
		for _, r := range rev.ConfigRefs {
			if r.Offering != nil && r.Err == nil {
				out = appendNew(out, r.OfferingRef)
				if redirects(r) {
					out = appendNew(out, r.Ref) // judged too: a redirect lends no scope
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// stagesOf lists the Stages, the listing's error as the caller of ctx may
// read it (refusal.CauseErr): every gate and note that names it reads the
// same words (sec-c p12 fixH).
func stagesOf(ctx context.Context, src PlanSources) ([]StageObject, error) {
	s, err := src.Stages(ctx)
	return s, refusal.CauseErr(ctx, err)
}
