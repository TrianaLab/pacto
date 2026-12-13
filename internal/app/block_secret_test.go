package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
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

// TestCatalogCopySecretExceptionNeedsAPersonSignature: a catalog entry that
// carries a secret and a secret-exceptions.yaml naming it is copied only
// when a person the installation's signer policy trusts to approve signed
// it keyless. Signed by an agent (a CI workflow identity), signed by no one
// but its publisher's key, or carrying an exception past its last day, the
// copy is refused SecretInBlock: an exception anyone who can push could add
// counts for nothing, and so is a person-signed one when no installation
// signer policy was read (coordinator review of #665).
func TestCatalogCopySecretExceptionNeedsAPersonSignature(t *testing.T) {
	ss := testutil.New(t)
	person := func(context.Context) (string, error) { return testutil.Token("ana@acme.io", personIssuer), nil }
	agent := func(context.Context) (string, error) {
		return testutil.CIToken("https://github.com/acme/blocks/.github/workflows/ci.yml@refs/heads/main", "https://token.actions.githubusercontent.com",
			"https://github.com/acme/blocks", "refs/heads/main"), nil
	}
	week, past := time.Now().AddDate(0, 0, 7), time.Now().AddDate(0, 0, -2)
	for name, c := range map[string]struct {
		token  func(context.Context) (string, error)
		until  time.Time
		copied bool
	}{
		"person-signed": {person, week, true},
		"agent-signed":  {agent, week, false},
		"unsigned":      {nil, week, false},
		"expired":       {person, past, false},
		"no policy":     {person, week, false},
	} {
		e := newCatEnv(t, false)
		src := e.host + "/vendor/catalog/"
		raw := "pactoVersion: \"2.5\"\n# fixture key: " + testAWSKey + "\nservice:\n  name: leaky\n  version: 1.0.0\n  offering: leaky\n"
		exceptions := "exceptions:\n- file: pacto.yaml\n  fingerprint: " + block.SecretFingerprint(testAWSKey) + "\n  until: \"" +
			c.until.Format(time.DateOnly) + "\"\n  reason: a fixture key that opens nothing\n"
		leaky := e.pushFiles(t, src+"leaky", "1.0.0", map[string][]byte{DefaultContractPath: []byte(raw), block.SecretExceptionsFile: []byte(exceptions)}, e.vendor)
		if c.token != nil {
			s, err := signing.Keyless(ss.Fulcio, ss.TSA, "", c.token, ss.Root)
			if err != nil {
				t.Fatal(err)
			}
			if err := publish.SignDigest(t.Context(), e.reg, s, src+"leaky", leaky); err != nil {
				t.Fatal(err)
			}
		}
		e.ref = e.pushPack(t, catalogpack.Pack{Name: "starter", Version: "1.3.0", Entries: []catalogpack.Entry{
			{Name: "leaky", Kind: catalogpack.KindOffering, Ref: src + "leaky@" + leaky, Version: "1.0.0"}}}, e.vendor)
		caller := BlockCallerOf(e.ctx(t))
		if name != "no policy" { // with no signer policy read, nobody grants an exception
			caller.Declare.Signing.Policy = &delivery.ClassPolicy{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: ".*@acme\\.io", TrustedRoot: string(ss.RootJSON)}}}
		}
		p, err := e.svc.BlockKernel().PlanChange(WithBlockCaller(t.Context(), caller), e.change())
		refused := codeOf(err) == refusal.SecretInBlock
		if c.copied == refused {
			t.Errorf("%s: %v %+v", name, err, p.Refusals)
		}
		if err != nil && strings.Contains(err.Error(), testAWSKey) {
			t.Errorf("%s: the refusal echoes the key: %v", name, err)
		}
	}
}
