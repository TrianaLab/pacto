package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoHistoryIsDatedAndSigned: the contract pages' version history draws
// its strip and its signer filter, so payments-service's revisions are dated
// and signed, and a reader who last looked before them is anchored.
func TestDemoHistoryIsDatedAndSigned(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	h, err := q.History(fleet.HistoryQuery{Service: string(fleet.NewServiceKey("payments-service")), Visit: demoNow().AddDate(0, 0, -60)})
	if err != nil {
		t.Fatal(err)
	}
	if h.Undated != 0 || len(h.Bins) == 0 || h.Anchors.SinceVisit == nil || h.Anchors.SinceVisit.Version != "1.0.0" {
		t.Fatalf("undated %d, bins %d, since visit %+v", h.Undated, len(h.Bins), h.Anchors.SinceVisit)
	}
	for _, g := range h.Groups {
		for _, st := range g.Steps {
			if len(st.Signers) != 1 {
				t.Errorf("%s signers = %v", st.Version, st.Signers)
			}
		}
	}
}

// TestDemoRevisionsReadNoAcceptance: the registry read every signed
// revision's referrers and found no acceptance record, so the contract page
// says 0 breaks; a revision the demo registry read no signature on is not
// asserted.
func TestDemoRevisionsReadNoAcceptance(t *testing.T) {
	checked, unchecked := 0, 0
	for _, r := range demoFleet(t).Revisions {
		if r.Contract == nil {
			unchecked++
			continue
		}
		if _, ok := fleetSigner(r.Contract); !ok || r.Provenance == nil || r.Provenance.Signature.Status != fleet.SignatureVerified || r.Provenance.Source == "catalog-registry" {
			unchecked++
			continue
		}
		if a := r.Provenance; a.Acceptances == nil || len(a.Acceptances.Ranges)+len(a.Acceptances.Breaks) != 0 {
			t.Errorf("%s %s provenance = %+v", r.Service, r.Version, a)
		} else {
			checked++
		}
	}
	if checked == 0 || unchecked == 0 {
		t.Fatalf("checked %d, unchecked %d", checked, unchecked)
	}
}

// TestDemoWritesNoStatedSignature: the demo never states that a signature
// verified and who accepted it. Every verified fleet.BundleSignature it
// writes is judgedSignature's, the rule engine's verdict on the signer, so
// no source can name an acceptance the installation's trust would refuse.
func TestDemoWritesNoStatedSignature(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if ok && fn.Name.Name == "judgedSignature" {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok || !isSignatureType(lit.Type) {
					return true
				}
				for _, e := range lit.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok && fmt.Sprint(kv.Key) == "Status" {
						if sel, ok := kv.Value.(*ast.SelectorExpr); ok && sel.Sel.Name == "SignatureVerified" {
							t.Errorf("%s: a verified signature is stated, not judged: build it with judgedSignature", fset.Position(lit.Pos()))
						}
					}
				}
				return true
			})
		}
	}
}

// isSignatureType reports whether x names fleet.BundleSignature.
func isSignatureType(x ast.Expr) bool {
	sel, ok := x.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "BundleSignature"
}

// TestDemoRefusesAnUncoveredOfferingSigner: an offering signed from outside
// the organization the publisher rule derives from verifies but is not
// accepted, so it never reaches the Add list.
func TestDemoRefusesAnUncoveredOfferingSigner(t *testing.T) {
	id := signerOf("redis")
	id.Repository = "https://github.com/someone-else/redis"
	id.Subject = id.Repository + "/.github/workflows/publish.yml@refs/heads/main"
	if s := judgedSignature(trianalabTrust(), "redis", id); s.Source == delivery.PublisherSourceRule || s.Source == delivery.PublisherSourcePin {
		t.Fatalf("an uncovered signer is accepted: %+v", s)
	}
}

// TestDemoHidesNoOfferingForAnUncheckedSignature: the demo's offerings are
// requestable as on a real install, so no offering revision in the demo
// fleet that a registry publishes is left out of the Add list because no
// source could check its signature: every one carries a signature the rule
// engine judged (TestDemoWritesNoStatedSignature), or the declaration it
// is. A signature judged and refused, such as the organization key nothing
// names yet, is a verdict, not a missing check. An inferred
// offering (its pacto.inferred.yaml record) is read through the cluster's
// detection, which checks no signatures on a real install either, so it is
// left as it is.
func TestDemoHidesNoOfferingForAnUncheckedSignature(t *testing.T) {
	n := 0
	for _, r := range demoFleet(t).Revisions {
		if r.Contract == nil || r.Contract.Service.Offering == "" || r.Record != nil && r.Record.Declaration == nil {
			continue
		}
		n++
		if _, _, reason, why, _ := fleet.OfferingAcceptance(r); reason == fleet.ConsumableExcludedAcceptanceUnknown {
			t.Errorf("offering %s %s (%s): %s", r.Service, r.Version, r.RequestedRef, why)
		}
	}
	if n == 0 {
		t.Fatal("no offering revision")
	}
}
