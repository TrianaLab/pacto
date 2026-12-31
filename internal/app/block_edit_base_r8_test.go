package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestSnapshotHoldingNoMarkIsUnconfirmed (R8-accepted-floor-misses-declared-offerings,
// R8-snapshot-mark-silent-for-unmarked-repos): signed target snapshots
// that are configured and read but hold no accepted mark for the
// repository never confirm the base: the promoter marks only what its
// gates and passes judged accepted, so a person-declared version no
// cluster consumed carries none. The plan names the repository.
func TestSnapshotHoldingNoMarkIsUnconfirmed(t *testing.T) {
	e, ci, carol := ciServiceEnv(t)
	sc, err := e.svc.declareSigner(ci, BlockCallerOf(ci).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.registry + "/orders"
	if _, err := pushSignedBundle(ci, e.reg, repo, "1.0.0", ordersAt("1.0.0", ""), sc.Signer, nil, nil); err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	e.svc.TrustPath = markSnapshot(t, e, key, snapA, time.Now().UTC().Truncate(time.Second), map[string]string{"reg.example/other": "9.0.0"}, snapA)
	base, err := e.svc.editBase(carol, e.reg, repo, false)
	if err != nil || base.tag != "1.0.0" || !slices.ContainsFunc(base.unconfirmed, func(s string) bool {
		return strings.Contains(s, "hold no accepted mark for "+repo)
	}) {
		t.Fatalf("%q %q %v", base.tag, base.unconfirmed, err)
	}
}

// TestUnacceptedBaseBelowAMarkIsRefused: a base none of whose versions is
// accepted never starts below a version this machine judged accepted.
func TestUnacceptedBaseBelowAMarkIsRefused(t *testing.T) {
	e, _, carol := ciServiceEnv(t)
	repo := e.registry + "/orders"
	e.svc.marks().Raise(repo, "2.0.0")
	if err := e.svc.notRolledBack(carol, repo, &editBase{tag: "1.0.0"}); codeOf(err) != refusal.VersionConflict || !strings.Contains(err.Error(), "an earlier read judged version 2.0.0") {
		t.Fatalf("%v", err)
	}
}

// TestServiceBaseNeedsAKnownOwner (R8-scoped-publisher-unknown-accepts,
// R8-scopedPublisher-unread-owner-policy-accepts,
// R8-scopedpublisher-unknown-owner-fails-open): a service version a
// publisher rule verified is an edit's accepted base only on its owner
// team's CI: with the owner policy unread, or a repository no team owns,
// it is accepted by no rule and the plan says so.
func TestServiceBaseNeedsAKnownOwner(t *testing.T) {
	e, ci, carol := ciServiceEnv(t)
	sc, err := e.svc.declareSigner(ci, BlockCallerOf(ci).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.registry + "/orders"
	if _, err := pushSignedBundle(ci, e.reg, repo, "1.0.0", ordersAt("1.0.0", ""), sc.Signer, nil, nil); err != nil {
		t.Fatal(err)
	}
	unowned := policyAt(t, `{"defaultApprovers":[],"teams":{"platform":[]},"teamRepositories":{"platform":["reg.example/elsewhere/*"]}}`)
	for name, policy := range map[string]string{"owner policy unread": "", "no team owns it": unowned} {
		e.svc.OwnerPolicyPath = policy
		base, err := e.svc.editBase(carol, e.reg, repo, false)
		if err != nil || base.how != "" || !strings.Contains(base.unaccepted, "none of its versions is") {
			t.Errorf("%s: %q %q %v", name, base.how, base.unaccepted, err)
		}
	}
}

// TestNewerAcceptedJudgesEachKindByItsRule (R8-newerAccepted-uses-offering-rule-for-service-bases):
// the fleet view's floor judges a service version by the service rule, the
// base's: its team's CI counts, while a person's declaration of a service
// (cluster facts, no acceptance of the version) does not.
func TestNewerAcceptedJudgesEachKindByItsRule(t *testing.T) {
	ci := &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/orders",
		SignerWorkflow: "https://github.com/acme/orders/.github/workflows/release.yml@refs/heads/main", SignerTrigger: "push", SignerRepositoryID: "301", SignerRepositoryOwnerID: "1001", SignerRef: "refs/heads/main"}}
	carol := contract.InferredSigner{Subject: "carol@acme.com", Issuer: personIssuer, Class: contract.SignerClassHuman}
	byCarol := &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureUnsigned}, Signers: []fleet.VerifiedSigner{{Subject: carol.Subject, Issuer: carol.Issuer, Class: contract.SignerClassHuman}}}
	declared := &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "orders", Version: "1.3.0"}},
		FS: mapFS(map[string][]byte{contract.InferredRecordFile: (&contract.InferredRecord{Format: contract.InferredRecordFormat,
			Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: carol}}).Marshal()})}
	revision := func(b *contract.Bundle, prov *fleet.BundleProvenance, digit string) fleet.RawRevision {
		d := "sha256:" + strings.Repeat(digit, 64)
		return fleet.RawRevision{Bundle: b, Domain: "reg.example/x", RequestedRef: "oci://reg.example/x/orders:" + b.Contract.Service.Version,
			ResolvedRef: "oci://reg.example/x/orders@" + d, Digest: d, Provenance: prov}
	}
	var marks fleet.AcceptedMarks
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{AcceptedMarks: &marks, DeclarationSigners: &fleet.DeclarationSignerPolicy{
		Signers: []fleet.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`, Repositories: []string{"reg.example/x/*"}}}, AllowAnyIssuer: true,
		Teams: map[string][]fleet.TeamMember{}, TeamRepositories: map[string][]string{"platform": {"reg.example/x/*"}},
		TeamSourceRepositories: map[string][]fleet.SourceRepository{"platform": {{Repository: "https://github.com/acme/orders", ID: "301", Ref: "refs/heads/main"}}}, SourceOwnerID: "1001"}},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
			revision(&contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "orders", Version: "1.2.0"}}}, ci, "1"),
			revision(declared, byCarol, "2")}}))
	if err != nil {
		t.Fatal(err)
	}
	if newer := newerAccepted(snap, "reg.example/x/orders", "1.1.0"); !slices.Equal(newer, []string{"1.2.0"}) {
		t.Fatalf("newer accepted: %v", newer)
	}
	if marks.Marks()["reg.example/x/orders"] != "1.2.0" {
		t.Fatalf("the view's judgement raised no mark: %v", marks.Marks())
	}
}

// TestPinnedStartIsJudgedByItsKind (R8-pinned-start-launders-unaccepted-service-bundle):
// an edit whose start pins a digest other than the accepted base starts
// from it only when the installation accepts it: a bundle nobody accepted,
// claiming the accepted version under any tag, is refused, never shown as
// the base of a diff a person signs over. The accepted version pinned by
// its digest starts the edit.
func TestPinnedStartIsJudgedByItsKind(t *testing.T) {
	e, ci, carol := ciServiceEnv(t)
	sc, err := e.svc.declareSigner(ci, BlockCallerOf(ci).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	repo := e.registry + "/orders"
	accepted, err := pushSignedBundle(ci, e.reg, repo, "1.0.0", ordersAt("1.0.0", ""), sc.Signer, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	planted := e.pushFiles(t, repo, "draft-77", ordersAt("1.0.0", "  summary: planted\n"), e.vendor)
	keep := func(_ string, old map[string][]byte) (map[string][]byte, any, error) { return old, nil, nil }
	at := func(digest string) block.Change {
		return block.Change{Kind: block.KindService, Registry: e.registry, Name: "orders", Start: &block.Start{Revision: &block.Ref{Digest: digest}},
			Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}
	}
	if _, err := e.svc.revisionDraftWith(carol, at(planted), keep); codeOf(err) != refusal.OfferingNotAccepted || !strings.Contains(err.Error(), "drop start.revision to start from 1.0.0") {
		t.Fatalf("a planted pinned start: %v", err)
	}
	if d, err := e.svc.revisionDraftWith(carol, at(accepted), keep); err != nil || d.from.Contract.Service.Summary != "" {
		t.Fatalf("the accepted version pinned: %v", err)
	}
}

// policyAt writes body as an owner policy file and returns its path.
func policyAt(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "owners.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
