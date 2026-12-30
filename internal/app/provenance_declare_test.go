package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestProvenanceListsVerifiedSigners: the check lists who signed, from the
// same read that judged the signature, whatever the verdict.
func TestProvenanceListsVerifiedSigners(t *testing.T) {
	_, s := keylessSigstore(t)
	asGHCR(t)
	reg := provenanceTestRegistry(t)
	p := checkerFor(reg).Check(t.Context(), "oci", pushSigned(t, reg, s), nil)
	if p.Signature.Status != fleet.SignatureUnverified || len(p.Signers) != 1 {
		t.Fatalf("provenance %+v", p)
	}
	if got := p.Signers[0]; got.Subject != provIdentity || got.Issuer != provIssuer || got.Class == "" {
		t.Fatalf("signer %+v", got)
	}
	if c := cloneProvenance(p); &c.Signers[0] == &p.Signers[0] {
		t.Fatal("a clone shares the signer list")
	}
}

// TestProvenanceDeclarationSigners: the installation signer policy comes
// with the installation's trust; none is read without a Trust reader, and a
// trust that cannot be read is an unread policy. Every checker reads the
// owner policy for the repository judged: the signed target snapshots by
// default (here no trust config verifies them, so who belongs to a team is
// unknown and says why), a Service's reader once one is set.
func TestProvenanceDeclarationSigners(t *testing.T) {
	t.Parallel()
	pc := newProvenanceChecker(descRegistry{})
	if pc.DeclarationSigners(t.Context(), "ghcr.io/acme/pg") != nil {
		t.Fatal("no Trust reader read a policy")
	}
	trustingIn(pc, Installation{Signers: []delivery.PersonSigner{{Issuer: provIssuer, Subjects: `.+@acme\.com`, ClientID: "x"}}, SignersUnread: ""}, nil)
	if got := pc.DeclarationSigners(t.Context(), "ghcr.io/acme/pg"); got == nil || !strings.HasPrefix(got.TeamsUnread, "trust missing") {
		t.Fatalf("the default reader reads the target snapshots: %+v", got)
	}
	// The whole signer reaches the policy: one signer policy type end to end.
	pc.withOwnerPolicy(nil)
	want := &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: provIssuer, Subjects: `.+@acme\.com`, ClientID: "x"}}, TeamsUnread: "no owner policy was read"}
	if got := pc.DeclarationSigners(t.Context(), "ghcr.io/acme/pg"); !reflect.DeepEqual(got, want) {
		t.Fatalf("policy %+v", got)
	}
	// The owner policy's team rules, read for the repository judged, make
	// the team members a signer entry naming no repositories covers.
	var asked string
	pc.withOwnerPolicy(func(_ context.Context, repo string) (*delivery.OwnerPolicy, string) {
		asked = repo
		return &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"pay": {{Issuer: provIssuer, Subject: `^ana@acme\.com$`}}}}, ""
	})
	want.Teams, want.TeamsUnread = map[string][]fleet.TeamMember{"pay": {{Issuer: provIssuer, Subject: `^ana@acme\.com$`}}}, ""
	if got := pc.DeclarationSigners(t.Context(), "oci://ghcr.io/acme/pg"); !reflect.DeepEqual(got, want) || asked != "ghcr.io/acme/pg" {
		t.Fatalf("policy with teams %+v, read for %q", got, asked)
	}
	// An owner policy the trust reader carries wins.
	pc.trust = nil
	trustingIn(pc, Installation{Signers: []delivery.PersonSigner{{Issuer: provIssuer, Subjects: `.+@acme\.com`, ClientID: "x"}}, Owners: &delivery.OwnerPolicy{}}, nil)
	if got := pc.DeclarationSigners(t.Context(), "ghcr.io/acme/pg"); got.Teams == nil || len(got.Teams) != 0 {
		t.Fatalf("the trust's owner policy %+v", got)
	}
	pc.trust = nil
	trustingIn(pc, Installation{}, errors.New("forbidden"))
	if got := pc.DeclarationSigners(t.Context(), "ghcr.io/acme/pg"); got == nil || got.Unread != "forbidden" {
		t.Fatalf("unread policy %+v", got)
	}
}

// TestInstallationTrustReadsSigners: the client reads the installation
// signer policy beside the publisher trust config, and says why when it
// cannot.
func TestInstallationTrustReadsSigners(t *testing.T) {
	t.Parallel()
	e := newAtEnv(t, testutil.ReferrersOptions{})
	e.d.Policy = delivery.ClassPolicy{Signers: []delivery.PersonSigner{{Issuer: provIssuer, Subjects: `.+@acme\.com`}}}
	e.publishing(&delivery.PublisherConfig{Registry: "ghcr.io/acme"})
	in, err := e.d.InstallationTrust(context.Background())
	if err != nil || len(in.Signers) != 1 || in.Signers[0].Issuer != provIssuer || in.SignersUnread != "" {
		t.Fatalf("%+v %v", in, err)
	}
	e.publishingRaw(`{"registry":"ghcr.io/acme"}`)
	in, err = e.d.InstallationTrust(context.Background())
	if err != nil || in.Signers != nil || !strings.Contains(in.SignersUnread, "delivery identity policy") {
		t.Fatalf("%+v %v", in, err)
	}
}

// TestExplainPrintsDeclaration: explain carries a declaration's coverage,
// hidden counts and declarer as the record holds them.
func TestExplainPrintsDeclaration(t *testing.T) {
	t.Parallel()
	dir := completionFolder(t, `pactoVersion: "2.5"`+"\n")
	rec, err := contract.ParseInferredRecord([]byte(completed(t, dir, commitA)))
	if err != nil {
		t.Fatal(err)
	}
	const obj = "billing/Deployment/invoices"
	rec.Inputs.Cluster = &contract.InferredClusterInput{AsOf: "2026-11-14T10:00:00Z", Object: obj, CallWindow: "24h"}
	rec.Fields = append(rec.Fields, contract.Inferred{Field: "dependencies[ledger].compatibility", Value: "compatibility unknown", Proposed: "^2.3.0",
		Source: "cluster:fleet reported versions 2.3.1", Confidence: contract.ConfidenceLikely, AsOf: "2026-11-14T09:58:12Z", Completeness: contract.CoveragePartial})
	rec.Coverage = []contract.InferredCoverage{{Source: contract.CoverageSources[0], State: contract.CoverageComplete}}
	rec.Hidden = &contract.InferredHidden{Services: 1}
	rec.Declaration = &contract.InferredDeclaration{State: contract.DeclarationDeclared, InferredFrom: "k8s:" + obj,
		Asker: contract.InferredSigner{Subject: "ana@acme.com", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman}}
	got, err := NewService(registryBundle(t, dir, string(rec.Marshal())), nil).Explain(context.Background(), ExplainOptions{Path: "oci://ghcr.io/acme/app:1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Declaration == nil || got.Declaration.Asker.Subject != "ana@acme.com" || len(got.InferredCoverage) != 1 || got.InferredHidden == nil || got.InferredHidden.Services != 1 {
		t.Fatalf("explain %+v %+v %+v", got.Declaration, got.InferredCoverage, got.InferredHidden)
	}
	// A machine reader gets the caveat a person reads.
	if b, _ := json.Marshal(got); !strings.Contains(string(b), `"declarationNote":"signer not checked: run pacto pull --verify-identity"`) {
		t.Errorf("the JSON names no unchecked signer: %s", b)
	}
}
