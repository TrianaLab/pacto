package delivery

import (
	"context"
	"time"

	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/workloadmanager"
)

// AnnotationHeld marks a Flux object the operator suspended because its
// declared impact gate holds it. Its value is the verdict word, or the verdict
// and a catalog code ("blocked: GateFailed"). The operator lifts only a hold
// that carries it, never a suspend a person set.
const AnnotationHeld = "pacto.trianalab.io/held"

// GateJudge is the operator's own impact read of declared objects: each
// object's verdict is the worst gate of the Pactos it applies, judged as
// `pacto impact --running` judges a revision that already runs (only the
// consumers' ranges speak), on the snapshot of every Pacto the operator reads.
type GateJudge struct {
	pactos   []PactoView
	tracking map[string]string
	snap     *fleet.FleetSnapshot
}

// ArgoTrackingAnnotation is where Argo CD's annotation tracking names the
// Application that applied an object.
const ArgoTrackingAnnotation = "argocd.argoproj.io/tracking-id"

// NewGateJudge builds the snapshot of pactos once; tracking maps a Pacto's
// "namespace/name" to its ArgoTrackingAnnotation (PactoView carries no
// annotations: a released reader decodes it strictly), and listErr is the
// error listing them. A snapshot that cannot be built judges everything
// unverified.
func NewGateJudge(ctx context.Context, pactos []PactoView, tracking map[string]string, listErr error, now time.Time) *GateJudge {
	snap, err := Snapshot(ctx, pactos, listErr, nil, now, Members{})
	if err != nil || listErr != nil {
		snap = nil
	}
	return &GateJudge{pactos: pactos, tracking: tracking, snap: snap}
}

// Verdict is o's impact verdict: clear only when o applies at least one Pacto
// and every one it applies reads clear, blocked when one reads blocked,
// unverified otherwise (no snapshot, no Pacto, an unreconciled one).
func (j *GateJudge) Verdict(ctx context.Context, o DeclaredObject) GateVerdict {
	if j.snap == nil {
		return GateVerdictUnverified
	}
	worst, seen := GateVerdictClear, false
	for _, p := range j.pactos {
		if !AppliedBy(p, j.tracking[p.Metadata.Namespace+"/"+p.Metadata.Name], o) {
			continue
		}
		seen = true
		switch j.judge(ctx, p) {
		case GateVerdictBlocked:
			return GateVerdictBlocked
		case GateVerdictUnverified:
			worst = GateVerdictUnverified
		}
	}
	if !seen {
		return GateVerdictUnverified
	}
	return worst
}

// judge is p's gate: the contract its status records judged against itself,
// so a consumer whose range excludes the version that runs blocks it.
func (j *GateJudge) judge(ctx context.Context, p PactoView) GateVerdict {
	if c := p.Status.Contract; c == nil || c.ServiceName == "" {
		return GateVerdictUnverified
	}
	rev, _ := revisionFromStatus(p)
	c := rev.Bundle.Contract
	res := impact.Analyze(ctx, c, c, nil, nil, j.snap, impact.Options{Domain: rev.Domain, IncludeObserved: true,
		FirstVersion: true, NewRevisionRuns: true, Running: true})
	switch res.Gate {
	case impact.GateClear:
		return GateVerdictClear
	case impact.GateBlocked:
		return GateVerdictBlocked
	}
	return GateVerdictUnverified
}

// managerOf maps a declared kind to the manager name workloadmanager gives
// the objects it applies.
var managerOf = map[string]string{
	KindApplication:   workloadmanager.ArgoCD,
	KindKustomization: workloadmanager.FluxKustomization,
	KindHelmRelease:   workloadmanager.FluxHelmRelease,
}

// AppliedBy says whether o applies p, from the marks Argo CD and Flux leave on
// what they apply: p's Argo CD tracking id (tracking, "" when none) or the
// Flux owner labels. An Argo
// CD mark without a namespace names the Argo CD namespace, which Pacto does
// not know, so it matches an Application of that name in any namespace.
// ponytail: name-only match for those; read the Argo CD namespace when two
// Applications of one name gate different Pactos.
func AppliedBy(p PactoView, tracking string, o DeclaredObject) bool {
	var annotations map[string]string
	if tracking != "" {
		annotations = map[string]string{ArgoTrackingAnnotation: tracking}
	}
	m := workloadmanager.Detect(workloadmanager.Object{Group: "pacto.trianalab.io", Kind: "Pacto",
		Namespace: p.Metadata.Namespace, Name: p.Metadata.Name, Labels: p.Metadata.Labels, Annotations: annotations})
	return m.Name == managerOf[o.Kind] && m.OwnerName == o.Name &&
		(m.OwnerNamespace == o.Namespace || m.Name == workloadmanager.ArgoCD && m.OwnerNamespace == "")
}
