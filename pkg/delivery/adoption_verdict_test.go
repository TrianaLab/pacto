package delivery

import (
	"context"
	"errors"
	"testing"
)

// fluxApplied is p marked as applied by Kustomization ns/name.
func fluxApplied(p PactoView, ns, name string) PactoView {
	p.Metadata.Labels = map[string]string{"kustomize.toolkit.fluxcd.io/name": name, "kustomize.toolkit.fluxcd.io/namespace": ns}
	return p
}

// gatedPayments is payments at version, applied by Kustomization prod/payments.
func gatedPayments(version string) PactoView {
	p := consumerPacto("prod", "payments", version, "")
	p.Status.Dependencies = nil
	return fluxApplied(p, "prod", "payments")
}

var gatedPaymentsKs = DeclaredObject{Kind: KindKustomization, Namespace: "prod", Name: "payments"}

func TestGateJudgeBlocksWhenAConsumerRangeExcludesTheRunningVersion(t *testing.T) {
	ctx := context.Background()
	checkout := checkoutPacto("^1.0.0")
	for version, want := range map[string]GateVerdict{"2.0.0": GateVerdictBlocked, "1.4.0": GateVerdictClear} {
		j := NewGateJudge(ctx, []PactoView{gatedPayments(version), checkout}, nil, nil, now)
		if got := j.Verdict(ctx, gatedPaymentsKs); got != want {
			t.Errorf("payments %s: %s, want %s", version, got, want)
		}
	}
}

func TestGateJudgeNeverClearsWhatItCannotRead(t *testing.T) {
	ctx := context.Background()
	unreconciled := gatedPayments("1.0.0")
	unreconciled.Status.Contract = nil
	for name, tc := range map[string]struct {
		pactos  []PactoView
		listErr error
		o       DeclaredObject
	}{
		"list error":   {[]PactoView{gatedPayments("1.0.0")}, errors.New("forbidden"), gatedPaymentsKs},
		"no Pacto":     {[]PactoView{checkoutPacto("^1.0.0")}, nil, gatedPaymentsKs},
		"unreconciled": {[]PactoView{gatedPayments("1.0.0"), unreconciled}, nil, gatedPaymentsKs},
		"other kind":   {[]PactoView{gatedPayments("1.0.0")}, nil, DeclaredObject{Kind: KindHelmRelease, Namespace: "prod", Name: "payments"}},
		"other name":   {[]PactoView{gatedPayments("1.0.0")}, nil, DeclaredObject{Kind: KindKustomization, Namespace: "prod", Name: "orders"}},
	} {
		j := NewGateJudge(ctx, tc.pactos, nil, tc.listErr, now)
		if got := j.Verdict(ctx, tc.o); got != GateVerdictUnverified {
			t.Errorf("%s: %s, want unverified", name, got)
		}
	}
}

func TestAppliedByReadsArgoAndFluxMarks(t *testing.T) {
	var p PactoView
	p.Metadata.Namespace, p.Metadata.Name = "prod", "payments"
	app := DeclaredObject{Kind: KindApplication, Namespace: "prod", Name: "payments"}
	inArgo := DeclaredObject{Kind: KindApplication, Namespace: "argocd", Name: "payments"}
	if id := "prod_payments:pacto.trianalab.io/Pacto:prod/payments"; !AppliedBy(p, id, app) || AppliedBy(p, id, inArgo) {
		t.Fatal("a namespaced tracking id names its Application")
	}
	if !AppliedBy(p, "payments:pacto.trianalab.io/Pacto:prod/payments", inArgo) {
		t.Fatal("a tracking id without a namespace names an Application in the Argo CD namespace")
	}
	p.Metadata.Labels = map[string]string{"helm.toolkit.fluxcd.io/name": "payments", "helm.toolkit.fluxcd.io/namespace": "prod"}
	if !AppliedBy(p, "", DeclaredObject{Kind: KindHelmRelease, Namespace: "prod", Name: "payments"}) || AppliedBy(p, "", gatedPaymentsKs) {
		t.Fatal("helm-controller labels name a HelmRelease only")
	}
	// The judge reads the tracking id it was given for the Pacto.
	argo := gatedPayments("1.0.0")
	argo.Metadata.Labels = nil
	j := NewGateJudge(context.Background(), []PactoView{argo}, map[string]string{"prod/payments": "prod_payments:pacto.trianalab.io/Pacto:prod/payments"}, nil, now)
	if v := j.Verdict(context.Background(), app); v != GateVerdictClear {
		t.Fatalf("an Application judges the Pacto its tracking id names: %s", v)
	}
}
