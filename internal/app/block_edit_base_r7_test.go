package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	sigtest "github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

// ciServiceEnv is a canonEnv whose installation trusts acme's CI on main
// (the derived publisher rule), with the contexts of that CI and of carol.
func ciServiceEnv(t *testing.T) (*canonEnv, context.Context, context.Context) {
	t.Helper()
	noAmbient(t)
	e := newCanonEnv(t)
	o := sigstoreRoot(t)
	root, err := os.ReadFile(o.TrustedRoot)
	if err != nil {
		t.Fatal(err)
	}
	const source = "https://github.com/acme/orders"
	as := func(tok string) context.Context {
		return e.bindingCtx(t, func(bc *BlockCaller) {
			bc.Declare.Signing = o
			bc.Declare.Signing.Login = func(context.Context) (string, error) { return tok, nil }
			bc.Accept.Trust = func(context.Context) (Installation, error) {
				return Installation{Config: delivery.PublisherConfig{Registry: "ghcr.io/acme", DefaultBranch: "main"},
					Signers:            []delivery.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{e.registry + "/*"}, TrustedRoot: string(root)}},
					InteractiveIssuers: []string{personIssuer}}, nil
			}
		})
	}
	return e, as(sigtest.CIToken(source+"/.github/workflows/ci.yml@refs/heads/main", ghIssuer, source, "refs/heads/main")), as(personToken("carol@acme.com"))
}

func ordersAt(version, extra string) map[string][]byte {
	return map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice:\n  name: orders\n  version: " + version + "\n" + extra + "  owner: {team: platform}\n")}
}

// TestPlantedOfferingNeverFlipsAServiceBase (R7-editbase-kind-flip-to-planted):
// an unaccepted offering tag pushed into a service's repository never
// makes the repository an offering's, so a planted newer tag never becomes
// the base of a service edit: the base stays the newest accepted version.
func TestPlantedOfferingNeverFlipsAServiceBase(t *testing.T) {
	e, ci, carol := ciServiceEnv(t)
	sc, err := e.svc.declareSigner(ci, BlockCallerOf(ci).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.registry + "/orders"
	if _, err := pushSignedBundle(ci, e.reg, repo, "1.0.0", ordersAt("1.0.0", ""), sc.Signer, nil, nil); err != nil {
		t.Fatal(err)
	}
	e.pushFiles(t, repo, "0.0.1", ordersAt("0.0.1", "  offering: orders\n"), e.vendor)
	e.pushFiles(t, repo, "9.9.9", ordersAt("9.9.9", "  summary: planted\n"), e.vendor)
	base, err := e.svc.editBase(carol, e.reg, repo, false)
	if err != nil || base.tag != "1.0.0" || base.how == "" {
		t.Fatalf("the base: %q %q %v", base.tag, base.how, err)
	}
	keep := func(_ string, old map[string][]byte) (map[string][]byte, any, error) { return old, nil, nil }
	d, err := e.svc.revisionDraftWith(carol, block.Change{Kind: block.KindService, Registry: e.registry, Name: "orders", Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}, keep)
	if err != nil || d.from.Contract.Service.Version != "1.0.0" || d.unaccepted != "" {
		t.Fatalf("the service edit started from %v: %v", d.from, err)
	}
}

// TestEditRefusesARollbackTheRegistryHides (R7-2,
// R7-binding-base-rollback-residual): once an edit's base read a version
// accepted, a writer who overwrites or deletes its tag never lowers the
// base: the next edit is refused, naming the version, whatever the fleet
// view reads; the mark survives a fresh process beside the cache.
func TestEditRefusesARollbackTheRegistryHides(t *testing.T) {
	e, ci, carol := ciServiceEnv(t)
	sc, err := e.svc.declareSigner(ci, BlockCallerOf(ci).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.registry + "/orders"
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if _, err := pushSignedBundle(ci, e.reg, repo, v, ordersAt(v, ""), sc.Signer, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if base, err := e.svc.editBase(carol, e.reg, repo, false); err != nil || base.tag != "1.1.0" {
		t.Fatalf("the base: %q %v", base.tag, err)
	}
	e.pushFiles(t, repo, "1.1.0", ordersAt("1.1.0", "  summary: overwritten\n"), e.vendor)
	if _, err := e.svc.editBase(carol, e.reg, repo, false); codeOf(err) != refusal.VersionConflict || !strings.Contains(err.Error(), "an earlier edit read version 1.1.0") {
		t.Fatalf("an overwritten newest accepted tag: %v", err)
	}
	// The mark is kept in a file a fresh process reads.
	file := filepath.Join(t.TempDir(), "accepted-marks.json")
	var a, b versionMarks
	if got := a.raise(file, "Reg.Example:0443/x/orders", "1.1.0"); got != "" {
		t.Fatalf("a first mark: %q", got)
	}
	if got := b.raise(file, "reg.example/x/orders", "1.0.0"); got != "1.1.0" {
		t.Fatalf("a fresh process: %q", got)
	}
	if got := b.raise(file, "reg.example/x/orders", "1.1.0"); got != "" {
		t.Fatalf("the mark itself: %q", got)
	}
	if got := b.raise(file, "reg.example/x/orders", "1.2.0"); got != "" || b.m["reg.example/x/orders"] != "1.2.0" {
		t.Fatalf("a newer version: %q %v", got, b.m)
	}
	s := &Service{}
	if s.acceptedMarksFile() != "" {
		t.Fatal("a service with no cache keeps its marks in memory")
	}
}

// TestEditRefusesWhenTheViewIsUnreadable (R7-2, F2): a fleet view that
// cannot be read is a refusal, never "no mark"; a view spelling the
// repository another way still names the newer accepted version.
func TestEditRefusesWhenTheViewIsUnreadable(t *testing.T) {
	e, _, carol := ciServiceEnv(t)
	ctx, cancel := context.WithCancel(WithBlockCaller(carol, func() BlockCaller { bc := BlockCallerOf(carol); bc.Declare.Fleet = nil; return bc }()))
	cancel()
	if err := e.svc.notRolledBack(ctx, e.registry+"/orders", editBase{tag: "1.0.0"}); codeOf(err) != refusal.RegistryUnreadable || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("an unreadable view: %v", err)
	}
	ci := &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/pg", SignerRepositoryID: "301", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pg", Version: "1.2.0", Offering: "postgresql"}}
	d := "sha256:" + strings.Repeat("0", 64)
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{DeclarationSigners: &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{}, TeamRepositories: map[string][]string{"platform": {"reg.example/offerings/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: "https://github.com/acme/pg", ID: "301", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c}, Domain: "reg.example/offerings",
			RequestedRef: "oci://reg.example/offerings/pg:1.2.0", ResolvedRef: "oci://reg.example/offerings/pg@" + d, Digest: d, Provenance: ci}}}))
	if err != nil {
		t.Fatal(err)
	}
	if newer := newerAccepted(snap, "REG.example:443/offerings/pg", "1.1.0"); !slices.Equal(newer, []string{"1.2.0"}) {
		t.Fatalf("another spelling: %v", newer)
	}
}

// TestScopedPublisher (R7-editbase-kind-flip-to-planted,
// R7-binding-base-rollback-residual): a base that is no offering is
// accepted only on a publisher rule, policy or release signer, never a
// Stage's pin, and, where the owner policy gives its repository to a team,
// only on that team's own CI.
func TestScopedPublisher(t *testing.T) {
	sig := fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", SignerRepository: "https://github.com/acme/other", SignerRepositoryID: "9", SignerRepositoryOwnerID: "1001"}
	owned := &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{}, TeamRepositories: map[string][]string{"platform": {"reg.example/x/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: "https://github.com/acme/orders", ID: "301"}}}, SourceOwnerID: "1001"}
	pin := sig
	pin.Source = delivery.PublisherSourcePin
	for name, tc := range map[string]struct {
		bp     *fleet.BundleProvenance
		policy *fleet.DeclarationSignerPolicy
		want   string
	}{
		"unchecked":              {nil, nil, "no publisher rule"},
		"unverified":             {&fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}}, nil, "no publisher rule"},
		"a pin":                  {&fleet.BundleProvenance{Signature: pin}, nil, "pin"},
		"another team's CI":      {&fleet.BundleProvenance{Signature: sig}, owned, "none of team platform's source repositories"},
		"a rule, no owner team":  {&fleet.BundleProvenance{Signature: sig}, nil, ""},
		"a rule, unclaimed repo": {&fleet.BundleProvenance{Signature: sig}, &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{}}, ""},
	} {
		how, why := scopedPublisher(tc.bp, tc.policy, "reg.example/x/orders")
		if tc.want == "" && (how != fleet.AcceptancePublisher || why != "") || tc.want != "" && (how != "" || !strings.Contains(why, tc.want)) {
			t.Errorf("%s: %q %q", name, how, why)
		}
	}
	if owned.Owner("reg.example/x/orders") != "platform" || (*fleet.DeclarationSignerPolicy)(nil).Owner("x") != "" {
		t.Error("Owner")
	}
}

// TestUnacceptedBaseIsNamed (R7-editbase-kind-flip-to-planted): an edit of
// a repository none of whose versions is accepted starts from the newest
// published, and the plan says that base is accepted by no rule.
func TestUnacceptedBaseIsNamed(t *testing.T) {
	if unacceptedBase("1.0.0", "") != nil {
		t.Fatal("an accepted base is named")
	}
	n := unacceptedBase("1.0.0", "none is")
	if len(n) != 1 || n[0].Code != refusal.OfferingNotAccepted || !strings.Contains(n[0].Message, "starts from 1.0.0, which no rule accepts") {
		t.Fatalf("%+v", n)
	}
}
