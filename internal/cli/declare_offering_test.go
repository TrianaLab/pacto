package cli

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

const (
	offeringFrom     = "oci://ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0"
	offeringDigest   = "sha256:4c1e000000000000000000000000000000000000000000000000000000000000"
	offeringRecorded = "offering:crossplane-6f1c/xbucket@" + offeringDigest
)

// offeringPlanFixture is the first acceptance of xbucket, planned for a
// person's login.
func offeringPlanFixture() *app.DeclarePlan {
	return &app.DeclarePlan{Service: "xbucket", Version: "1.0.0", BundleRepo: "ghcr.io/acme/offerings/xbucket", State: contract.DeclarationDeclared,
		InferredFrom: offeringRecorded, Deploy: "none", Signer: app.SignerView{Issuer: "https://oauth2.sigstore.dev/auth", Class: "human", Source: "login"},
		IntentDigest: declareIntent}
}

func TestDeclareOfferingPrintsOfferingSource(t *testing.T) {
	var w strings.Builder
	p := *offeringPlanFixture()
	printDeclarePlan(&w, &p)
	if !strings.Contains(w.String(), "inferredFrom offering crossplane-6f1c/xbucket ("+offeringDigest+")\n") || strings.Contains(w.String(), "k8s:") {
		t.Fatal(w.String())
	}
	// A draft names the command a person accepts it with.
	w.Reset()
	p.State, p.AcceptCLI = contract.DeclarationDraft, "pacto block plan offering/xbucket --start inferred:r/x --from-draft draft-1"
	printDeclareResult(&w, &app.DeclareResult{Plan: p, Executed: true, Draft: true, Tag: "draft-1", Published: "ghcr.io/acme/offerings/xbucket@sha256:9a"})
	if w.String() != "wrote draft-1 of offering:xbucket (ghcr.io/acme/offerings/xbucket@sha256:9a): a person accepts it with "+p.AcceptCLI+"\n" {
		t.Fatal(w.String())
	}
	w.Reset()
	p = *offeringPlanFixture()
	p.Signer.Subject = "alice@acme.io"
	printDeclareResult(&w, &app.DeclareResult{Plan: p, Executed: true, Signed: true, Tag: "1.0.0", Published: "ghcr.io/acme/offerings/xbucket@sha256:7c1d"})
	if !strings.Contains(w.String(), "declared offering:xbucket -> oci://ghcr.io/acme/offerings/xbucket:1.0.0\n") ||
		!strings.Contains(w.String(), "  signed by alice@acme.io (person), inferredFrom: offering crossplane-6f1c/xbucket ("+offeringDigest+"), producer signature checked, no Git write\n") {
		t.Fatal(w.String())
	}
	if got := declarationFrom(offeringRecorded); got != "offering crossplane-6f1c/xbucket ("+offeringDigest+")" {
		t.Fatal(got)
	}
	if got := inferredFromText("k8s:billing/Deployment/invoices"); got != "k8s:billing/Deployment/invoices" {
		t.Fatal(got)
	}
	// A workload published with the offering line printer keeps its own form.
	w.Reset()
	p.InferredFrom = "k8s:billing/Deployment/invoices"
	printDeclareResult(&w, &app.DeclareResult{Plan: p, Executed: true, Published: "x"})
	if !strings.Contains(w.String(), "published x (inferredFrom k8s:billing/Deployment/invoices)") {
		t.Fatal(w.String())
	}
}

// Explain names an offering draft's source and the acceptance command.
func TestExplainOfferingDraft(t *testing.T) {
	cmd, buf := testCmd()
	result := &app.ExplainResult{Name: "xbucket", Declaration: &contract.InferredDeclaration{State: contract.DeclarationDraft, OnBehalfOf: "ana",
		InferredFrom: offeringRecorded, Asker: contract.InferredSigner{Issuer: contract.SignerUnsigned, Class: contract.SignerClassAgent}}}
	if err := printExplainResult(cmd, result, "text"); err != nil ||
		!strings.Contains(buf.String(), "from offering crossplane-6f1c/xbucket ("+offeringDigest+"), awaiting a person: accept it with pacto block plan offering/xbucket --start inferred:<ref> --from-draft <tag>") {
		t.Fatalf("%v\n%s", err, buf.String())
	}
}
