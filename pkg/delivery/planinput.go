package delivery

import (
	"context"
	"errors"
	"time"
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
	// Members are the hub's members a promote in environment reads beyond
	// the hub's own Pactos, known the environments the hub's Stages declare
	// (KnownEnvironments); Members{} with none.
	Members(ctx context.Context, environment string, known map[string]bool) Members
}

// AssemblePlanInput gathers everything PlanFor reads for spec on stage, raised
// by an actor of class. Only a promote reads beyond the operation itself,
// apart from the To revision of any other pointer move: its contract version
// is what a version-matching verify gate checks (Plan.ToVersion). With inspect
// (ClassPolicy.ManifestInspector), a promote's deploy artifact is inspected,
// but only when pacto.manifests asks: never here.
func AssemblePlanInput(ctx context.Context, src PlanSources, spec OperationSpec, stage StageObject, class ActorClass, now time.Time, inspect bool) (PlanInput, error) {
	in := PlanInput{Spec: spec, Stage: stage.Spec, Status: stage.Status, Class: class,
		From: Revision{Digest: spec.Params.From}, To: Revision{Digest: spec.Params.To}, InspectManifests: inspect, Now: now}
	if spec.Type == TypeAutonomy {
		assembleAutonomy(ctx, src, stage, &in)
		return in, nil
	}
	if spec.Type == TypeAutonomyRamp {
		assembleRamp(ctx, src, stage, &in)
		return in, nil
	}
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
		if inspect && spec.Params.To != "" {
			in.Manifests = func(ctx context.Context) ManifestInspection { return src.Manifests(ctx, stage, spec.Params.To) }
		}
	}
	in.From, in.To = src.Revisions(ctx, stage, spec.Params.From, spec.Params.To)
	pactos, listErr := src.Pactos(ctx)
	in.Stages, in.StagesErr = src.Stages(ctx)
	ks, ksErr := src.Kustomizations(ctx)
	pactos, in.Misplaced = EnvironmentPactos(pactos, in.Stages, ks, errors.Join(in.StagesErr, ksErr), stage.Spec.Environment)
	in.Candidates = src.Describe
	in.Snapshot, err = Snapshot(ctx, pactos, listErr, []Revision{in.From, in.To}, now, src.Members(ctx, stage.Spec.Environment, KnownEnvironments(in.Stages)))
	return in, err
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
	in.Stages, in.StagesErr = src.Stages(ctx)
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
	in.Stages, in.StagesErr = src.Stages(ctx)
	in.Candidates = src.Describe
	if prod := RampProductionStage(stage.Spec.Service, in.Stages, nil); prod != nil && prod.Status.Pointer != "" {
		in.From = src.Describe(ctx, *prod, prod.Status.Pointer)
	}
}
