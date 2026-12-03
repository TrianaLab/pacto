package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const gateApp = "Application/argocd/payments"

// gateOfEnv is cluster c-6f1e's snapshot with webapp running, its registry,
// the scoped trust config and the snapshot key.
type gateOfEnv struct{ host, trust, key string }

func newGateOfEnv(t *testing.T) gateOfEnv {
	t.Helper()
	host, trust, key := webappTargetsKeyed(t, "^1.0.0")
	return gateOfEnv{host, trust, key}
}

func (e gateOfEnv) pin() string { return "oci://" + e.host + "/acme/pacto-targets:cluster-c-6f1e" }

// adoptions is a fresh, complete statement of c-6f1e listing objs.
func adoptions(objs ...delivery.DeclaredObject) delivery.TargetAdoptions {
	now := time.Now().UTC().Format(time.RFC3339)
	a := delivery.TargetAdoptions{Cluster: "c-6f1e", AsOf: now, Adoptions: []delivery.Adoption{},
		Sources: []delivery.SnapshotSource{{Kind: delivery.SourceKindKubernetesAdoptions, AsOf: now, Completeness: fleet.CompletenessComplete}}}
	for _, o := range objs {
		a.Adoptions = append(a.Adoptions, delivery.Adoption{Object: o, Step: delivery.AdoptionGate, DeclaredBy: delivery.DeclaredByAnnotation, AsOf: now})
	}
	return a
}

// publish signs a with the snapshot key and pushes it on adoptions-c-6f1e.
func (e gateOfEnv) publish(t *testing.T, a delivery.TargetAdoptions) {
	t.Helper()
	kp, err := loadTargetsKey(e.key)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := delivery.SignTargetAdoptions(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetAdoptionsStatement(a))
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := ocireferrer.Open(e.host+"/acme/pacto-targets", ocireferrer.Options{Insecure: []string{e.host}})
	if _, err := deliveryrecord.PushTargetAdoptions(t.Context(), repo, "c-6f1e", bundle); err != nil {
		t.Fatal(err)
	}
}

// unscopedTrust is a trust config holding the snapshot key for every cluster.
func (e gateOfEnv) unscopedTrust(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(e.trust)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "unscoped.yaml")
	if err := os.WriteFile(p, bytes.ReplaceAll(raw, []byte(`"c-6f1e/*/*"`), []byte(`"*/*/*"`)), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// runGateOf runs pacto impact --running orders 2.0.0 with args.
func runGateOf(t *testing.T, host string, args ...string) (string, error) {
	t.Helper()
	root := newRootCommand(app.NewService(ordersStore(t), nil), VersionInfo{Version: "dev"}, defaultDeps())
	stdout := &bytes.Buffer{}
	root.SetOut(stdout)
	root.SetErr(&bytes.Buffer{})
	err := Execute(context.Background(), root, append([]string{"impact", "--running", "oci://" + host + "/acme/orders:2.0.0", "--local", ""}, args...))
	return stdout.String(), err
}

// requireJudged fails unless the run judged the render: it read the targets and
// printed a release gate, never the skip line.
func requireJudged(t *testing.T, out string, err error) {
	t.Helper()
	if strings.Contains(out, "gate skipped") || !strings.Contains(out, "Release gate:") || err == nil {
		t.Fatalf("want a judged render, got err %v:\n%s", err, out)
	}
}

func TestGateOfSkipsOnlyWhenAdoptionsAvailableAndSilent(t *testing.T) {
	e := newGateOfEnv(t)
	e.publish(t, adoptions(delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "argocd", Name: "orders"}))
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	if err != nil || !strings.HasPrefix(out, "not declared: gate skipped (asOf ") {
		t.Fatalf("err %v:\n%s", err, out)
	}
	// The same object declared on the cluster is judged.
	e.publish(t, adoptions(delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: "argocd", Name: "payments"}))
	out, err = runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	requireJudged(t, out, err)
}

func TestGateOfJudgesWhenAdoptionsUnread(t *testing.T) {
	e := newGateOfEnv(t)
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	requireJudged(t, out, err)
	// A digest pin names no cluster, so no adoptions statement is known.
	repo, _ := ocireferrer.Open(e.host+"/acme/pacto-targets", ocireferrer.Options{Insecure: []string{e.host}})
	desc, rerr := repo.Resolve(t.Context(), "cluster-c-6f1e")
	if rerr != nil {
		t.Fatal(rerr)
	}
	e.publish(t, adoptions())
	out, err = runGateOf(t, e.host, "--target-snapshot", "oci://"+e.host+"/acme/pacto-targets@"+desc.Digest.String(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	requireJudged(t, out, err)
}

func TestGateOfJudgesWhenAdoptionsPartial(t *testing.T) {
	e := newGateOfEnv(t)
	a := adoptions()
	a.Sources[0].Completeness = fleet.CompletenessPartial
	e.publish(t, a)
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	requireJudged(t, out, err)
}

func TestGateOfJudgesWhenSnapshotUnscoped(t *testing.T) {
	e := newGateOfEnv(t)
	e.publish(t, adoptions())
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.unscopedTrust(t), "--gate-of", gateApp)
	requireJudged(t, out, err)
	// A statement of another cluster under this cluster's tag is judged too.
	a := adoptions()
	a.Cluster = "c-other"
	e.publish(t, a)
	out, err = runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.unscopedTrust(t), "--gate-of", gateApp)
	requireJudged(t, out, err)
}

func TestGateOfJudgesWhenSnapshotStale(t *testing.T) {
	e := newGateOfEnv(t)
	e.publish(t, adoptions())
	prev := fleetNow
	t.Cleanup(func() { fleetNow = prev })
	fleetNow = func() time.Time { return time.Now().Add(20 * time.Minute) }
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	requireJudged(t, out, err)
	// A statement from the future is no fresher.
	fleetNow = func() time.Time { return time.Now().Add(-20 * time.Minute) }
	out, err = runGateOf(t, e.host, "--target-snapshot", e.pin(), "--delivery-trust", e.trust, "--gate-of", gateApp)
	if strings.Contains(out, "gate skipped") {
		t.Fatalf("a statement from the future skipped the gate, err %v:\n%s", err, out)
	}
}

func TestGateOfJudgesWithoutTrustConfig(t *testing.T) {
	e := newGateOfEnv(t)
	e.publish(t, adoptions())
	out, err := runGateOf(t, e.host, "--target-snapshot", e.pin(), "--gate-of", gateApp)
	if strings.Contains(out, "gate skipped") || err == nil {
		t.Fatalf("skipped without a trust config, err %v:\n%s", err, out)
	}
}

func TestGateOfRequiresRunningAndSnapshot(t *testing.T) {
	e := newGateOfEnv(t)
	for name, args := range map[string][]string{
		"no running":      {"impact", "oci://" + e.host + "/acme/orders:1.0.0", "oci://" + e.host + "/acme/orders:2.0.0", "--gate-of", gateApp},
		"no snapshot":     {"impact", "--running", ".", "--gate-of", gateApp},
		"auto":            {"impact", "--running", ".", "--target-snapshot", "auto", "--gate-of", gateApp},
		"malformed":       {"impact", "--running", ".", "--target-snapshot", e.pin(), "--gate-of", "Application/payments"},
		"empty part":      {"impact", "--running", ".", "--target-snapshot", e.pin(), "--gate-of", "Application//payments"},
		"undeclared kind": {"impact", "--running", ".", "--target-snapshot", e.pin(), "--gate-of", "Deployment/apps/payments"},
		"bad pin":         {"impact", "--running", ".", "--target-snapshot", "oci://" + e.host + "/acme/pacto-targets:latest", "--gate-of", gateApp},
	} {
		root := newRootCommand(app.NewService(ordersStore(t), nil), VersionInfo{Version: "dev"}, defaultDeps())
		out := &bytes.Buffer{}
		root.SetOut(out)
		root.SetErr(&bytes.Buffer{})
		if err := Execute(context.Background(), root, args); err == nil || strings.Contains(out.String(), "gate skipped") {
			t.Errorf("%s: err %v:\n%s", name, err, out)
		}
	}
}
