package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// upgradePath is the http-service golden path at version, with extra
// contract lines and files.
func upgradePath(version, extra string, files map[string]string) *contract.Bundle {
	raw := strings.Replace(goldenPathYAML, "1.0.0", version, 1) + extra
	fsys := fstest.MapFS{"pacto.yaml": {Data: []byte(raw)}}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	c, _ := contract.Parse(strings.NewReader(raw))
	return &contract.Bundle{Contract: c, RawYAML: []byte(raw), FS: fsys}
}

// upgradeFixture is a registry holding the golden path at 1.0.0 and 1.1.0
// (signed by key), a service created from 1.0.0 into dir and the trust
// config naming key.
type upgradeFixture struct {
	svc   *Service
	dir   string
	repo  string
	trust *delivery.TrustConfig
}

func newUpgradeFixture(t *testing.T) upgradeFixture {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	reg := provenanceTestRegistry(t)
	client := oci.NewClient(anonymous, oci.WithInsecureRegistries(reg.host))
	repo := reg.host + "/paths/http-service"
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	base := map[string]string{"README.md": "a\nb\nc\n", "docs/x.md": "x\n", ".github/workflows/ci.yaml": "on: push\n"}
	theirs := map[string]string{"README.md": "a\nb\nC\n", "docs/x.md": "y\n", ".github/workflows/ci.yaml": "on: pull_request_target\n", "new.txt": "n\n"}
	for _, b := range []struct {
		version string
		bundle  *contract.Bundle
	}{{"1.0.0", upgradePath("1.0.0", "", base)}, {"1.1.0", upgradePath("1.1.0", "metadata:\n  tier: gold\n", theirs)}} {
		digest, err := client.Push(t.Context(), repo+":"+b.version, b.bundle)
		if err != nil {
			t.Fatal(err)
		}
		kp, _ := signing.FromPrivateKey(key)
		if err := publish.SignDigest(t.Context(), reg.client, signing.Keyed(kp, ""), repo, digest); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{BundleStore: oci.NewCachedStore(client), sys: sysDeps{publishRegistry: func() publish.Registry { return reg.client }}}
	dir := filepath.Join(t.TempDir(), "gift-cards")
	if _, err := svc.InitFrom(t.Context(), InitOptions{Dir: dir, Owner: "checkout"},
		InitFrom{From: "oci://" + repo + ":1.0.0", ConfirmSensitive: func([]string) bool { return true }}); err != nil {
		t.Fatal(err)
	}
	// The team edits README.md and docs/x.md.
	for name, data := range map[string]string{"README.md": "A\nb\nc\n", "docs/x.md": "z\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return upgradeFixture{svc, dir, repo, &delivery.TrustConfig{Keys: []delivery.TrustedKey{templateKey(t, "platform", pub)}}}
}

func (f upgradeFixture) ctx(t *testing.T) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Dir: f.dir, Create: &CreateFrom{Trust: f.trust}}})
}

// TestUpgradeOriginMergesAndReportsConflicts: a service created from 1.0.0
// whose team edited two files moves to the newest revision: the path's
// change merges where the team did not touch, a file both changed and the
// CI workflow are OriginUpgradeConflict and left alone, and service.origin
// moves to 1.1.0 once published into the working tree.
func TestUpgradeOriginMergesAndReportsConflicts(t *testing.T) {
	f := newUpgradeFixture(t)
	k := f.svc.BlockKernel()
	c := block.Change{Kind: block.KindGoldenPath, Start: &block.Start{UpgradeOrigin: &block.Ref{}}}
	p, err := k.PlanChange(f.ctx(t), c)
	if err != nil {
		t.Fatal(err)
	}
	if string(p.Files["README.md"]) != "A\nb\nC\n" || string(p.Files["new.txt"]) != "n\n" || len(p.Files) != 2 {
		t.Errorf("files %q", p.Files)
	}
	wantConflicts(t, p, "docs/x.md", ".github/workflows/ci.yaml")
	decl := string(p.Declarations)
	if !strings.Contains(decl, "ref: oci://"+f.repo+":1.1.0") || !strings.Contains(decl, "tier: gold") || !strings.Contains(decl, "name: gift-cards") {
		t.Errorf("contract:\n%s", decl)
	}
	if _, err := k.Publish(f.ctx(t), p, block.Approval{}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"README.md": "A\nb\nC\n", "docs/x.md": "z\n", ".github/workflows/ci.yaml": "on: push\n", "new.txt": "n\n"} {
		if got, _ := os.ReadFile(filepath.Join(f.dir, name)); string(got) != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	// Published, the service is on 1.1.0 and has nothing to upgrade.
	p, err = k.PlanChange(f.ctx(t), c)
	if err != nil || len(p.Files) != 0 {
		t.Fatalf("second plan %+v %v", p, err)
	}
	// A plan whose working tree moved is stale.
	stale := p
	stale.IntentDigest = "sha256:old"
	if _, err := k.Publish(f.ctx(t), stale, block.Approval{}); err == nil {
		t.Error("a stale plan was written")
	}
}

// wantConflicts asserts p lists exactly paths as OriginUpgradeConflict and
// needs a person for them.
func wantConflicts(t *testing.T, p block.Plan, paths ...string) {
	t.Helper()
	conflicts := map[string]bool{}
	for _, n := range p.Notes {
		conflicts[n.Path] = n.Code == refusal.OriginUpgradeConflict
	}
	for _, path := range paths {
		if !conflicts[path] {
			t.Errorf("no conflict at %s: %+v", path, p.Notes)
		}
	}
	if len(conflicts) != len(paths) || p.NeedsPerson[0] != refusal.OriginUpgradeConflict {
		t.Errorf("notes %+v needs %v", p.Notes, p.NeedsPerson)
	}
}

// TestUpgradeOriginRefusals: an upgrade that cannot know its base, its
// target or the service is refused before anything is merged.
func TestUpgradeOriginRefusals(t *testing.T) {
	f := newUpgradeFixture(t)
	plan := func(to block.Ref, dir string, trust *delivery.TrustConfig, name string) error {
		_, err := f.svc.planUpgradeOrigin(t.Context(), dir, name, to, trust)
		return err
	}
	for why, c := range map[string]struct {
		err  error
		want string
	}{
		"other path":  {plan(block.Ref{Repo: "ghcr.io/x/y"}, f.dir, f.trust, ""), "an upgrade moves to a revision"},
		"other name":  {plan(block.Ref{}, f.dir, f.trust, "vouchers"), "not vouchers"},
		"no contract": {plan(block.Ref{}, t.TempDir(), f.trust, ""), "reading the service's contract"},
		"unsigned":    {plan(block.Ref{Version: "1.1.0"}, f.dir, nil, ""), "BlockSignatureUnverified"},
		"missing tag": {plan(block.Ref{Version: "9.9.9"}, f.dir, f.trust, ""), "9.9.9"},
	} {
		if c.err == nil || !strings.Contains(c.err.Error()+string(codeOf(c.err)), c.want) {
			t.Errorf("%s: %v", why, c.err)
		}
	}
	// Nothing is stored, so the refusal claims nothing is held, and says
	// where a person registers the key.
	if r, _ := refusal.As(plan(block.Ref{Version: "1.1.0"}, f.dir, nil, "")); r == nil || strings.Contains(r.Message, "held") ||
		!strings.Contains(r.CLI, "dashboard.delivery.trust.configMap") {
		t.Errorf("unsigned: %+v", r)
	}
	write := func(body string) string {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(body), 0o644)
		return dir
	}
	svc := "pactoVersion: \"2.4\"\nservice:\n  name: a\n  version: 1.0.0\n"
	origin, _ := os.ReadFile(filepath.Join(f.dir, "pacto.yaml"))
	for why, c := range map[string]struct{ dir, want string }{
		"no skeleton":  {write(strings.Replace(string(origin), "  origin:", "  origin:\n    skeleton: go", 1)), "offers no skeleton go"},
		"no origin":    {write(svc), "declares no service.origin"},
		"local origin": {write(svc + "  origin: {ref: ../paths/x, digest: sha256:x}\n"), "local path"},
		"moved base":   {write(svc + "  origin: {ref: oci://" + f.repo + ":1.0.0, digest: sha256:other}\n"), "base of the merge is unknown"},
		"invalid":      {write("service: ["), "ContractInvalid"},
	} {
		if err := plan(block.Ref{}, c.dir, f.trust, ""); err == nil || !strings.Contains(err.Error()+string(codeOf(err)), c.want) {
			t.Errorf("%s: %v", why, err)
		}
	}
}

// TestUpgradeTargetRefusals: a target with no version, an unreadable
// registry or no bundle store is refused, and the golden-path planner
// answers an upgrade it cannot plan with why.
func TestUpgradeTargetRefusals(t *testing.T) {
	f := newUpgradeFixture(t)
	empty := &Service{BundleStore: &mockBundleStore{ListTagsFn: func(context.Context, string) ([]string, error) { return []string{"latest"}, nil }}}
	if _, err := empty.upgradeTarget(t.Context(), "r/x", block.Ref{}); err == nil || !strings.Contains(err.Error(), "no version") {
		t.Errorf("no version: %v", err)
	}
	broken := &Service{BundleStore: &mockBundleStore{ListTagsFn: func(context.Context, string) ([]string, error) { return nil, errors.New("down") }}}
	if _, err := broken.upgradeTarget(t.Context(), "r/x", block.Ref{}); err == nil || !strings.Contains(err.Error(), "down") {
		t.Errorf("unreadable: %v", err)
	}
	if _, err := (&Service{}).upgradeTarget(t.Context(), "r/x", block.Ref{}); err == nil {
		t.Error("no bundle store listed versions")
	}
	// The golden-path planner answers an upgrade it cannot plan with why.
	noService := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Dir: t.TempDir(), Create: &CreateFrom{Trust: f.trust}}})
	if _, err := (goldenPathPlanner{f.svc}).Plan(noService, block.Change{Kind: block.KindGoldenPath, Start: &block.Start{UpgradeOrigin: &block.Ref{}}}); err == nil ||
		!strings.Contains(err.Error(), "reading the service's contract") {
		t.Errorf("planner: %v", err)
	}
}

// TestUpgradeOriginPublishPlansAgain: publishing plans the upgrade again:
// what it cannot plan, or a plan whose intent moved, writes nothing.
func TestUpgradeOriginPublishPlansAgain(t *testing.T) {
	f := newUpgradeFixture(t)
	up := block.Plan{Change: block.Change{Kind: block.KindGoldenPath, Start: &block.Start{UpgradeOrigin: &block.Ref{}}}, IntentDigest: "sha256:old"}
	noService := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Dir: t.TempDir(), Create: &CreateFrom{Trust: f.trust}}})
	if _, err := (goldenPathPlanner{f.svc}).Publish(noService, up, block.Approval{}); err == nil || !strings.Contains(err.Error(), "reading the service's contract") {
		t.Errorf("unplannable: %v", err)
	}
	if _, err := (goldenPathPlanner{f.svc}).Publish(f.ctx(t), up, block.Approval{}); codeOf(err) != refusal.PlanStale {
		t.Errorf("stale: %v", err)
	}
}

// codeOf is err's refusal code, "" for none.
func codeOf(err error) refusal.Code {
	if r, ok := refusal.As(err); ok {
		return r.Code
	}
	return ""
}

func TestUpgradeOriginEdges(t *testing.T) {
	f := newUpgradeFixture(t)
	broken := &Service{sys: sysDeps{absPath: func(string) (string, error) { return "", errors.New("no working directory") }}}
	if _, err := broken.planUpgradeOrigin(t.Context(), "", "", block.Ref{}, nil); err == nil {
		t.Error("an unresolvable folder was read")
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte("pactoVersion: \"2.4\"\nservice:\n  name: a\n  version: 1.0.0\n  origin: {ref: oci://"+f.repo+"x:1.0.0, digest: sha256:x}\n"), 0o644)
	if _, err := f.svc.planUpgradeOrigin(t.Context(), dir, "", block.Ref{Version: "1.0.0"}, f.trust); err == nil {
		t.Error("a base the registry does not hold was read")
	}
	// A link where the path ships a file reads as the team's own file.
	_ = os.Remove(filepath.Join(f.dir, "README.md"))
	if err := os.Symlink("/etc/hosts", filepath.Join(f.dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	u, err := f.svc.planUpgradeOrigin(t.Context(), f.dir, "", block.Ref{}, f.trust)
	if err != nil || u.files["README.md"] != nil {
		t.Fatalf("%+v %v", u, err)
	}
	// write never follows a link, and reports what it cannot write.
	u.files = map[string][]byte{"README.md": []byte("x")}
	if err := u.write(); codeOf(err) != refusal.OriginUpgradeConflict {
		t.Errorf("link: %v", err)
	}
	u.files = map[string][]byte{"pacto.yaml/x": []byte("x")}
	if err := u.write(); err == nil {
		t.Error("a folder over a file was made")
	}
	ro := filepath.Join(t.TempDir(), "ro")
	_ = os.MkdirAll(ro, 0o500)
	u.dir, u.files = ro, nil
	if err := u.write(); err == nil || !strings.Contains(err.Error(), "writing pacto.yaml") {
		t.Errorf("read-only: %v", err)
	}
}

func TestUpgradeContractRefusesAnInvalidMerge(t *testing.T) {
	raw := []byte(goldenPathYAML)
	theirs := fstest.MapFS{"pacto.yaml": {Data: []byte(goldenPathYAML + "interfaces: oops\n")}}
	base := fstest.MapFS{"pacto.yaml": {Data: raw}}
	if _, _, err := upgradeContract(raw, base, theirs, contract.Origin{Ref: "oci://r/p:2", Digest: "sha256:y"}); codeOf(err) != refusal.ContractInvalid {
		t.Fatalf("%v", err)
	}
}
