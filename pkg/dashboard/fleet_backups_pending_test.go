package dashboard

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestPendingDataOpsReadsTheRecords: the data page lists the restores and
// backups of its box asked for and not done, newest first, from their
// operation records (cold test 7, blocker 1): a submitted restore never
// disappears from it.
func TestPendingDataOpsReadsTheRecords(t *testing.T) {
	op := func(name, typ, cfg, at string, ph delivery.Phase) delivery.OperationObject {
		o := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "subs", Name: name, CreationTimestamp: at}}
		o.Spec.Type, o.Spec.Actor.User, o.Status.Phase, o.Status.Question = typ, "alice@example.com", ph, "Approve? Asked of: billing"
		if cfg != "-" {
			o.Spec.Params.Restore = &delivery.RestoreParams{Configuration: cfg}
		}
		return o
	}
	got := pendingDataOps([]delivery.OperationObject{
		op("r1", delivery.TypeRestore, "database", "2026-12-17T08:52:00Z", delivery.PhaseHeld),
		op("p1", delivery.TypePromote, "-", "2026-12-17T08:53:00Z", delivery.PhaseHeld),
		op("r2", delivery.TypeRestore, "database", "2026-12-17T08:55:00Z", delivery.PhaseHeld),
		op("b1", delivery.TypeBackup, "-", "2026-12-17T08:56:00Z", delivery.PhaseRunning),
		op("r3", delivery.TypeRestore, "cache", "2026-12-17T08:57:00Z", delivery.PhaseHeld),
		op("r0", delivery.TypeRestore, "database", "2026-12-17T08:40:00Z", delivery.PhaseConcluded),
	}, "database")
	var names []string
	for _, p := range got {
		names = append(names, p.Name)
	}
	if want := "b1 r2 r1"; strings.Join(names, " ") != want {
		t.Fatalf("pending %q, want %q", strings.Join(names, " "), want)
	}
	if p := got[1]; p.Type != "restore" || p.Phase != "Held" || p.By != "alice@example.com" || p.Question == "" || p.Namespace != "subs" {
		t.Errorf("record %+v", p)
	}
}

// TestOpsOfBoxReadsTheStageNamespace: a restore proposed on the service's
// Stage in the box's environment (prod/payments-webhooks) is read with the
// records of the namespace the box runs in (payments); another service's
// Stage and another environment are not (cold test 7, blocker 1).
func TestOpsOfBoxReadsTheStageNamespace(t *testing.T) {
	st := func(ns, name, svc, env string) delivery.StageObject {
		s := delivery.StageObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name}}
		s.Spec.Service.Name, s.Spec.Environment = svc, env
		return s
	}
	op := func(ns, name, stage string) delivery.OperationObject {
		o := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: ns, Name: name}}
		o.Spec.Stage = stage
		return o
	}
	got := opsOfBox(
		[]delivery.StageObject{st("prod", "pw", "pw", "prod"), st("test", "pw", "pw", "test"), st("prod", "other", "other", "prod")},
		[]delivery.OperationObject{op("prod", "a", "pw"), op("test", "b", "pw"), op("prod", "c", "other"), op("payments", "d", "x")},
		"pw", "prod", "payments")
	var names []string
	for _, o := range got {
		names = append(names, o.Metadata.Name)
	}
	if want := "a d"; strings.Join(names, " ") != want {
		t.Fatalf("ops %q, want %q", strings.Join(names, " "), want)
	}
}
