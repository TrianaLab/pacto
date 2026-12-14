package app

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// TestNewBlockCallerGoldenPath: a golden-path start with a trust key that
// cannot be read is refused on --trust-key; with a detection it creates
// with the allowed lists that detection reads, said unchecked when it is not
// read whole.
func TestNewBlockCallerGoldenPath(t *testing.T) {
	svc := NewService(nil, nil)
	gp := block.Change{Kind: block.KindService, Name: "x", Start: &block.Start{GoldenPath: &block.Ref{}}}
	var warn bytes.Buffer
	if _, err := NewBlockCaller(t.Context(), svc, DeclareRequest{}, gp, RunTrust{Key: filepath.Join(t.TempDir(), "none.pub")}, &warn, nil); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("an unreadable trust key: %v", err)
	}
	t.Setenv("PACTO_DELIVERY_TRUST", "")
	detected := filepath.Join(t.TempDir(), "missing.yaml")
	bc, err := NewBlockCaller(t.Context(), svc, DeclareRequest{Detected: detected}, gp, RunTrust{}, &warn, nil)
	if err != nil || bc.Declare.Create == nil || bc.Declare.Create.AllowedFor("dev") != nil || !strings.Contains(warn.String(), "was not read whole") {
		t.Fatalf("%+v %v %q", bc.Declare.Create, err, warn.String())
	}
}

// TestDetectedAllowed: a detection read whole gives its allowed lists; one
// read partly says why and leaves them unchecked.
func TestDetectedAllowed(t *testing.T) {
	lists := &validation.AllowedLists{}
	var w bytes.Buffer
	whole := func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return &fleet.InstallationDeclared{Allowed: lists}, fleet.SourceState{Status: fleet.SourceAvailable}
	}
	if got := detectedAllowed(t.Context(), &w, "k8s:a/b", whole)("dev"); got != lists || w.Len() != 0 {
		t.Fatalf("%v %q", got, w.String())
	}
	failed := func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState) {
		return nil, fleet.SourceState{Status: fleet.SourceUnavailable, Error: &fleet.SourceError{Message: "forbidden"}}
	}
	if got := detectedAllowed(t.Context(), &w, "k8s:a/b", failed)("dev"); got != nil || !strings.Contains(w.String(), "(unavailable: forbidden)") {
		t.Fatalf("%v %q", got, w.String())
	}
}

// TestNewBlockCallerWorkloadAndSettings: a workload start with a catalog
// URL reads the catalog's proposals (an unusable URL is refused); a
// settings plan reads what Pacto manages and, under a k8s detection, the
// release that applies Pacto, the error when it cannot be read.
func TestNewBlockCallerWorkloadAndSettings(t *testing.T) {
	svc := NewService(nil, nil)
	wl := "deployment/prod/billing"
	work := block.Change{Kind: block.KindService, Name: "billing", Start: &block.Start{Workload: &wl}}
	if _, err := NewBlockCaller(t.Context(), svc, DeclareRequest{BackstageURL: "::not a url"}, work, RunTrust{}, &bytes.Buffer{}, nil); err == nil {
		t.Fatal("an unusable catalog URL proposes")
	}
	inferred := block.Change{Kind: block.KindGoldenPath, Name: "web", Start: &block.Start{Inferred: &block.Ref{Repo: "github.com/acme/web"}}}
	if _, err := NewBlockCaller(t.Context(), svc, DeclareRequest{Registry: "zot/acme", BackstageURL: "::not a url"}, inferred, RunTrust{}, &bytes.Buffer{}, nil); err == nil {
		t.Fatal("an unusable catalog URL reads a template")
	}
	settings := block.Change{Kind: block.KindSettings, Name: "pacto"}
	bc, err := NewBlockCaller(t.Context(), svc, DeclareRequest{}, settings, RunTrust{}, &bytes.Buffer{}, nil)
	if err != nil || bc.Managed == nil {
		t.Fatalf("%+v %v", bc, err)
	}
	_, _ = bc.Managed(t.Context())
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	if _, err := NewBlockCaller(t.Context(), svc, DeclareRequest{Detected: "k8s:pacto/pacto"}, settings, RunTrust{}, &bytes.Buffer{}, dyn); err == nil {
		t.Fatal("an unreadable release reads as none")
	}
	dep := obj("apps/v1", "Deployment", "pacto", "pacto", map[string]any{})
	dep.SetLabels(map[string]string{"app.kubernetes.io/instance": "pacto"})
	dyn = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{{Version: "v1", Resource: "secrets"}: "SecretList"}, dep)
	if bc, err = NewBlockCaller(t.Context(), svc, DeclareRequest{Detected: "k8s:pacto/pacto"}, settings, RunTrust{}, &bytes.Buffer{}, dyn); err != nil || bc.Release == nil {
		t.Fatalf("%+v %v", bc.Release, err)
	}
	// the release's instance label names the Helm release whose Secrets hold the live values
	if !slices.ContainsFunc(dyn.Actions(), func(a k8stesting.Action) bool { return a.GetVerb() == "list" && a.GetResource().Resource == "secrets" }) {
		t.Fatalf("the live values were never read: %v", dyn.Actions())
	}
}

// TestNewBlockCallerInstalledPlatform: a gate plan with nothing published
// reads an empty map; a placement and an environment offering read what
// they need; a producer change resolves the hub's members on demand.
func TestNewBlockCallerInstalledPlatform(t *testing.T) {
	e := newSettingsEnv(t)
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	bc, err := NewBlockCaller(t.Context(), e.svc, DeclareRequest{}, block.Change{Kind: block.KindPolicy, Name: "release", Registry: e.registry}, RunTrust{}, &bytes.Buffer{}, nil)
	if err != nil || bc.Map == nil || len(bc.Map.Ladders) != 0 {
		t.Fatalf("%+v %v", bc.Map, err)
	}
	if _, err := NewBlockCaller(t.Context(), e.svc, DeclareRequest{}, block.Change{Kind: block.KindPlacement, Name: "p"}, RunTrust{}, &bytes.Buffer{}, nil); err != nil {
		t.Fatal(err)
	}
	if bc, err = NewBlockCaller(t.Context(), e.svc, DeclareRequest{}, block.Change{Kind: block.KindEnvironmentOffering, Name: "o"}, RunTrust{}, &bytes.Buffer{}, dyn); err != nil || bc.Delivery == nil {
		t.Fatalf("%+v %v", bc.Delivery, err)
	}
	bc, err = NewBlockCaller(t.Context(), e.svc, DeclareRequest{Registry: e.registry}, block.Change{Kind: block.KindProducer, Name: "p"}, RunTrust{}, &bytes.Buffer{}, dyn)
	if err != nil || bc.Joins == nil {
		t.Fatalf("%+v %v", bc.Joins, err)
	}
	if _, err := bc.Joins.Resolve(t.Context()); err == nil {
		t.Fatal("a hub with no cluster id resolves its members")
	}
}

// TestClusterNeedOfAStart: a workload start with no directory, and an
// inferred start under a k8s detection, read the cluster.
func TestClusterNeedOfAStart(t *testing.T) {
	wl := "deployment/prod/billing"
	if got := ClusterNeed(block.Change{Kind: block.KindService, Start: &block.Start{Workload: &wl}}, DeclareRequest{}); got != "planning a workload" {
		t.Fatal(got)
	}
	if got := ClusterNeed(block.Change{Kind: block.KindGoldenPath, Start: &block.Start{Inferred: &block.Ref{}}}, DeclareRequest{Detected: "k8s:pacto/pacto"}); got != "reading the detection k8s:pacto/pacto" {
		t.Fatal(got)
	}
}

// TestJoinsOn: a hub with no cluster id is the error, as is a detection
// that advertises no targets repository; a registry names the repository
// and a detection adds its candidates.
func TestJoinsOn(t *testing.T) {
	if _, err := JoinsOn(t.Context(), dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), "zot/acme", "", delivery.PolicyNamespace); err == nil {
		t.Fatal("no cluster id")
	}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), obj("v1", "Namespace", "", "kube-system", map[string]any{}))
	if _, err := JoinsOn(t.Context(), dyn, "", "k8s:pacto/pacto", delivery.PolicyNamespace); err == nil {
		t.Fatal("a detection that cannot be read names a repository")
	}
	opts, err := JoinsOn(t.Context(), dyn, "zot/acme", "k8s:pacto/pacto", delivery.PolicyNamespace)
	if err != nil || opts.Repository != "zot/acme/"+delivery.TargetSnapshotRepository || opts.Candidates == nil {
		t.Fatalf("%+v %v", opts, err)
	}
}

// TestNewBlockCallerStageReadsTheCluster: a Stage's caller keeps the cluster
// client, which says whether a Stage of that name was written by hand.
func TestNewBlockCallerStageReadsTheCluster(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	bc, err := NewBlockCaller(t.Context(), NewService(nil, nil), DeclareRequest{}, block.Change{Kind: block.KindStage, Name: "web-prod"}, RunTrust{}, &bytes.Buffer{}, dyn)
	if err != nil || bc.Objects != dyn {
		t.Fatalf("stage caller: objects %v, %v", bc.Objects, err)
	}
}
