package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// testAWSKey is assembled at run time, so no file of this repository holds
// one a scanner reads.
var testAWSKey = "AKIA" + "Q3EGRTN5" + "UVWXYZ23"

// TestPushBlockRefusesSecret: pacto push (and pacto publish, the same
// write) of a folder whose bundle carries a credential is refused
// SecretInBlock before anything is pushed, naming the file and detector
// and never the value; .pactoignore leaves a file out of the scan as it
// leaves it out of the bundle (Lane K items 1 and 5, CLI path).
func TestPushBlockRefusesSecret(t *testing.T) {
	dir := writeTestBundle(t)
	if err := os.WriteFile(filepath.Join(dir, "backup.env"), []byte("AWS_ACCESS_KEY_ID="+testAWSKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pushed := 0
	store := &mockBundleStore{ResolveFn: func(context.Context, string) (string, error) {
		return "", &oci.ArtifactNotFoundError{Ref: "ghcr.io/acme/svc:1.0.0"}
	}}
	store.PushFn = func(context.Context, string, *contract.Bundle) (string, error) { pushed++; return "sha256:abc123", nil }
	svc := offlineService(store)
	_, err := svc.PushBlock(t.Context(), PushOptions{Ref: "oci://ghcr.io/acme/svc:1.0.0", Path: dir})
	r, _ := refusal.As(err)
	if r == nil || r.Code != refusal.SecretInBlock || !strings.Contains(r.Message, "backup.env:1") || !strings.Contains(r.Message, "aws-access-key-id") || pushed != 0 {
		t.Fatalf("%v pushed %d", err, pushed)
	}
	if strings.Contains(err.Error(), testAWSKey) {
		t.Errorf("the refusal echoes the key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".pactoignore"), []byte("backup.env\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PushBlock(t.Context(), PushOptions{Ref: "oci://ghcr.io/acme/svc:1.0.0", Path: dir}); err != nil || pushed != 1 {
		t.Fatalf("an ignored file: %v pushed %d", err, pushed)
	}
}

// TestCatalogCopyRefusesSecret: a catalog start whose pack lists a signed,
// trusted block carrying a credential is refused SecretInBlock at plan by
// the import's suite run (check 15), so nothing is copied into the
// registry (Lane K items 2 and 5, catalog copy path).
func TestCatalogCopyRefusesSecret(t *testing.T) {
	e := newCatEnv(t, false)
	src := e.host + "/vendor/catalog/"
	leaky := e.pushBundle(t, src+"leaky", "1.0.0", "pactoVersion: \"2.5\"\n# backup key: "+testAWSKey+"\nservice:\n  name: leaky\n  version: 1.0.0\n  offering: leaky\n", e.vendor)
	e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
		{Name: "leaky", Kind: catalogpack.KindOffering, Ref: src + "leaky@" + leaky, Version: "1.0.0"}}}, e.vendor)
	p, err := e.svc.BlockKernel().PlanChange(e.ctx(t), e.change())
	r, _ := refusal.As(err)
	if r == nil || r.Code != refusal.SecretInBlock || len(p.Refusals) == 0 {
		t.Fatalf("%v %+v", err, p.Refusals)
	}
	if strings.Contains(err.Error(), testAWSKey) || strings.Contains(string(p.Declarations), testAWSKey) {
		t.Errorf("the refusal echoes the key: %v", err)
	}
	if _, err := e.svc.BlockKernel().Publish(e.ctx(t), p, block.Approval{}); err == nil {
		t.Error("a refused catalog plan publishes")
	}
	if tags := e.tags(t, e.registry+"/leaky"); len(tags) != 0 {
		t.Errorf("copied: %v", tags)
	}
}
