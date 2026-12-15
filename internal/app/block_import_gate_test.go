package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// TestImportEnvironmentOffering (KB-S14-1): an environment offering another
// installation published, an offering that produces a cluster, imports as
// an offering does: judged, copied by digest with its acceptance. An
// offering that produces no cluster is refused as one.
func TestImportEnvironmentOffering(t *testing.T) {
	e := newImportEnv(t)
	dir := t.TempDir()
	for _, f := range []string{"pacto.yaml", "schema.json"} {
		data, err := os.ReadFile(filepath.Join(conformanceDir, "conformance", "pg", f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "pacto.yaml" {
			data = append(data, []byte("capabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\n")...)
		}
		if err := os.WriteFile(filepath.Join(dir, f), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo := e.host + "/platform-a/offerings/vcluster"
	src := block.Ref{Repo: repo, Version: "16.1.0", Digest: e.pushDir(t, repo, "16.1.0", dir, e.vendor)}
	ctx := e.ctx(t)
	k := e.svc.BlockKernel()
	c := block.Change{Kind: block.KindEnvironmentOffering, Name: "postgresql", Registry: e.registry, Start: &block.Start{Import: &src}}
	for range 2 { // importing again over its own copy adds an acceptance
		r, err := k.Publish(ctx, e.plan(t, ctx, c), block.Approval{})
		if err != nil || r.Repo != e.registry+"/postgresql" || r.Digest != src.Digest {
			t.Fatalf("%+v %v", r, err)
		}
	}
	if got := e.acceptances(t, e.registry+"/postgresql", src.Digest); len(got) != 2 || got[0].State != importAccepted {
		t.Fatalf("%+v", got)
	}
	c.Name, c.Start = "pg-env", &block.Start{Import: &e.src}
	if _, err := k.PlanChange(ctx, c); codeOf(err) != refusal.ArgumentInvalid || !strings.Contains(err.Error(), "produces no cluster") {
		t.Fatal(err)
	}
}

// TestImportGate (KB-S14-1): a gate another installation published imports
// as a template: its declaration, signed by a publisher trusted for policy,
// is planned as this installation's own gate and published as the next
// <gate>-<n>. An untrusted signer, values beside the import and an
// unknown tag are refused.
func TestImportGate(t *testing.T) {
	e := newImportEnv(t)
	from := e.host + "/platform-a"
	if _, _, err := e.svc.writeDeclaration(t.Context(), signing.Keyed(e.vendor, ""), gateStore(from, "freeze"), "",
		delivery.SettingsDeclaration{Values: "type: readiness\nminScore: 80\n"}); err != nil {
		t.Fatal(err)
	}
	src := block.Ref{Repo: from + "/" + oci.GatesRepository, Version: "freeze-1"}
	c := block.Change{Kind: block.KindPolicy, Name: "freeze", Registry: e.registry, Start: &block.Start{Import: &src}}
	ctx := e.ctx(t)
	k := e.svc.BlockKernel()
	p := e.plan(t, ctx, c)
	if !slices.ContainsFunc(p.Notes, func(n block.Note) bool { return strings.Contains(n.Message, "imported from "+src.Repo+"@sha256:") }) ||
		!strings.Contains(string(p.Declarations), "minScore: 80") {
		t.Fatalf("%+v\n%s", p.Notes, p.Declarations)
	}
	r, err := k.Publish(ctx, p, block.Approval{})
	if err != nil || r.Version != "freeze-1" || r.Repo != e.registry+"/"+oci.GatesRepository {
		t.Fatalf("%+v %v", r, err)
	}
	if got, _, err := e.svc.readDeclaration(t.Context(), gateStore(e.registry, "freeze"), ""); err != nil || got["minScore"] != 80 {
		t.Fatalf("%v %v", got, err)
	}
	other := newKeypair(t)
	pem, _ := delivery.PublicKeyPEM(other.GetPublicKey())
	if _, err := k.PlanChange(e.trusting(t, block.Publisher{Key: pem}), c); codeOf(err) != refusal.BlockPublisherNotTrusted {
		t.Fatalf("untrusted: %v", err)
	}
	if _, err := k.PlanChange(e.trusting(t, block.Publisher{Key: e.vendorPEM, Kinds: []block.Kind{block.KindOffering}}), c); codeOf(err) != refusal.BlockPublisherNotTrusted {
		t.Fatalf("trusted for offerings only: %v", err)
	}
	withValues := c
	withValues.Edit = &block.Edit{Values: map[string]any{"type": "readiness", "minScore": 10}}
	if _, err := k.PlanChange(ctx, withValues); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("values beside the import: %v", err)
	}
	missing := src
	missing.Version = "freeze-9"
	c.Start = &block.Start{Import: &missing}
	if _, err := k.PlanChange(ctx, c); codeOf(err) != refusal.NotFound {
		t.Fatalf("unknown tag: %v", err)
	}
}

// TestSecretApproverWithNoClusterPolicy: a caller whose signing names no
// policy reads the cluster's; a cluster that serves none leaves nobody to
// grant a secret exception.
func TestSecretApproverWithNoClusterPolicy(t *testing.T) {
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())}})
	if who := NewService(nil, nil).secretApprover(ctx, block.Ref{Repo: "reg.io/acme/pg", Digest: "sha256:aa"})(); who != "" {
		t.Errorf("approver with no policy read = %q", who)
	}
}
