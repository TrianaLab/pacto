package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// TestDecisionWarningsAreTheRevisionsOpenFindings (W9, D9): over generated revisions (random open findings of random
// severities, a fresh or a stale scan, no evidence, no revision at all), a decision serves an advisory warning exactly
// when the promoted revision has an open finding or Pacto cannot tell (its evidence is unknown, absent or unread), never
// nothing in that case. A warning on open findings counts them, says the most severe and names the most severe ids.
func TestDecisionWarningsAreTheRevisionsOpenFindings(t *testing.T) {
	sevs := []vuln.Severity{vuln.SeverityCritical, vuln.SeverityHigh, vuln.SeverityMedium, vuln.SeverityLow}
	seen := map[string]int{}
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 9))
		at := fmt.Sprintf("seed %d", seed)
		var rev *fleet.ContractRevision
		if r.IntN(10) > 0 {
			var ev *vuln.Evidence
			if r.IntN(8) > 0 {
				var fs []vuln.Finding
				for i := range r.IntN(5) {
					fs = append(fs, vuln.Finding{ID: fmt.Sprintf("CVE-2026-%04d", i), Package: decisionOpenSSL, Severity: sevs[r.IntN(len(sevs))]})
				}
				scanned := decisionNow.Add(-time.Hour)
				if r.IntN(4) == 0 {
					scanned = decisionNow.Add(-60 * 24 * time.Hour)
				}
				ev = &vuln.Evidence{Images: []vuln.Image{decisionImage(scanned, fs...)}}
			}
			rev = warnedRevision(t, ev)
		}
		gated := r.IntN(2) == 0
		ws := decisionWarnings("1.1.0", rev, gated)
		for _, w := range ws {
			if gated == strings.Contains(w.Text, "No vulnerability gate judges this change") {
				t.Fatalf("%s: gated %v, served %q: a warning says whether a gate judges the change exactly when none does", at, gated, w.Text)
			}
			// W9 cold approver: an unread vulnerability state no gate judges is an Unknown the person decides on, so it is
			// accepted explicitly (the advisory unknown, in the list the record signs); nothing else asks for acceptance
			asks := !gated && w.Severity == string(vuln.SeverityUnknown)
			if (w.Accept != nil) != asks || asks && *w.Accept != delivery.AdvisoryUnknown {
				t.Fatalf("%s: gated %v, severity %s, accept %v: only an unread state no gate judges asks to be accepted", at, gated, w.Severity, w.Accept)
			}
			op := &delivery.OperationObject{}
			if acc := decisionAccepts(op, ws); asks != slices.Contains(acc, delivery.AdvisoryUnknown) {
				t.Fatalf("%s: the decision's accepts %v leave out or add the advisory unknown its warning asks", at, acc)
			}
		}
		open, unknown := 0, rev == nil || rev.Security == nil
		if !unknown {
			o := rev.Security.Open
			open, unknown = o.Critical+o.High+o.Medium+o.Low+o.Unknown, rev.Security.Status != vuln.SecurityScanned
		}
		if want := open > 0 || unknown; want != (len(ws) == 1) || len(ws) > 1 {
			t.Fatalf("%s: open %d unknown %v, served %+v", at, open, unknown, ws)
		}
		if len(ws) == 0 {
			seen["none"]++
			continue
		}
		w := ws[0]
		if w.Kind != WarningAdvisory || w.Text == "" {
			t.Fatalf("%s: %+v", at, w)
		}
		if open == 0 {
			seen["unknown"]++
			if w.Severity != string(vuln.SeverityUnknown) || !strings.HasPrefix(w.Text, "Pacto cannot tell") {
				t.Fatalf("%s: an unknown revision reads unknown: %+v", at, w)
			}
			continue
		}
		seen["open"]++
		f := rev.Security.Findings
		if !strings.HasPrefix(w.Text, words.Count(open, "open vulnerability", "open vulnerabilities")+" on 1.1.0") ||
			w.Severity != string(f[0].Severity) || len(w.IDs) == 0 || len(w.IDs) > vuln.MaxGateIDs || w.IDs[0] != f[0].ID {
			t.Fatalf("%s: %+v, findings %+v", at, w, f)
		}
	}
	for _, k := range []string{"none", "unknown", "open"} {
		if seen[k] == 0 {
			t.Errorf("no generated revision read %s: %v", k, seen)
		}
	}
}

// warnedRevision is payments 1.1.0 as the fleet holds it, with the evidence ev.
func warnedRevision(t *testing.T, ev *vuln.Evidence) *fleet.ContractRevision {
	t.Helper()
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return decisionNow }},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: decisionBundle("1.1.0"), Domain: "reg.example",
			RequestedRef: "oci://reg.example/pactos/payments:1.1.0", Digest: dNext, Evidence: ev}}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range snap.Revisions {
		return r
	}
	t.Fatal("no revision")
	return nil
}

// TestDecisionWarningsChangeNoGate (D9): the advisory warning is served beside the gates and judges none of them: the
// one rule is called once, by operationWarnings, whose answer goes only to operationOutput.Warnings and to the unknowns a
// decision accepts for it (warningAccepts: W9 cold approver, an unread vulnerability state is accepted explicitly), so no
// gate result, step evaluation or decision offer reads it.
func TestDecisionWarningsChangeNoGate(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var calls []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for i, rhs := range n.Rhs {
						if c, ok := rhs.(*ast.CallExpr); ok && isCallOf(c, "operationWarnings") {
							sel, ok := n.Lhs[i].(*ast.SelectorExpr)
							id, isID := n.Lhs[i].(*ast.Ident)
							to := "elsewhere"
							switch {
							case ok && sel.Sel.Name == "Warnings":
								to = "Warnings"
							case isID && id.Name == "ws": // the decide write's accepts check (warningAccepts reads ws)
								to = "accepts"
							}
							calls = append(calls, name+": "+to)
							return false
						}
					}
				case *ast.CallExpr:
					switch {
					case isIdent(n.Fun, "decisionWarnings"):
						calls = append(calls, name+": decisionWarnings in "+fn.Name.Name)
					case isCallOf(n, "operationWarnings"):
						calls = append(calls, name+": an unassigned operationWarnings")
					}
				}
				return true
			})
		}
	}
	slices.Sort(calls)
	if want := []string{"delivery_change.go: Warnings", "delivery_change.go: decisionWarnings in operationWarnings", "delivery_decide.go: accepts"}; !slices.Equal(calls, want) {
		t.Fatalf("decisionWarnings is read only by the operation's Warnings and the decision's accepts: %v", calls)
	}
}

// isCallOf says c calls a method or function named name.
func isCallOf(c *ast.CallExpr, name string) bool {
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
		return sel.Sel.Name == name
	}
	return isIdent(c.Fun, name)
}

func isIdent(e ast.Expr, name string) bool { id, ok := e.(*ast.Ident); return ok && id.Name == name }

// TestOperationServesWarningsAndSignAs (W9): a held change serves the advisory warning of the version it moves to (here
// unknown: the fleet holds no revision of it), and while a decision is offered, who it will be signed as and how. A
// change that offers no decision serves no signer; one whose intent the recorder wrote is signed by the recorder.
func TestOperationServesWarningsAndSignAs(t *testing.T) {
	f := accessCluster()
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	read := func() map[string]any {
		t.Helper()
		_, out := call(t, http.MethodGet, base+"/api/delivery/operations/prod/held", nil)
		return out
	}
	out := read()
	ws, _ := out["warnings"].([]any)
	expect(t, len(ws) == 1, "one warning: %v", out["warnings"])
	w := ws[0].(map[string]any)
	expect(t, w["kind"] == WarningAdvisory && w["severity"] == "unknown" && strings.HasPrefix(w["text"].(string), "Pacto cannot tell"), "unknown advisory: %v", w)
	expect(t, out["signAs"] == "https://idp#carol, recorded as a decision in the cluster", "signer: %v", out["signAs"])
	f.ops[0].Status.IntentRecord = &delivery.ApprovalRecordRef{}
	expect(t, read()["signAs"] == "https://idp#carol, signed by the recorder into the registry", "recorder: %v", read()["signAs"])
	// every unknown the floor asks is served, a check no step gate draws (pacto.published) and a raise's person gate
	// (pacto.autonomy) alike: what the confirm step sends is exactly delivery.AcceptsFor, so no floor is a dead end
	f.ops[0].Status.Plan.Floor.Unknowns = []delivery.UnknownCheck{{Check: delivery.GatePublished}, {Gate: delivery.StepGatePerson, Check: delivery.GateAutonomy}, {Gate: delivery.StepGateVuln, Check: delivery.GateVulnerabilities}}
	var served []string
	for _, u := range read()["accepts"].([]any) {
		m := u.(map[string]any)
		served = append(served, delivery.UnknownCheck{Gate: fmt.Sprint(cmp.Or(m["gate"], "")), Check: m["check"].(string)}.String())
	}
	// then the advisory unknown its warning asks (Pacto cannot tell the open vulnerabilities and no gate judges them)
	expect(t, slices.Equal(served, append(delivery.UnknownNames(delivery.AcceptsFor(f.ops[0].Status, delivery.Approve)), delivery.AdvisoryUnknown.String())), "accepts %v", served)
	f.access = map[string]bool{"prod/payments": false}
	out = read()
	expect(t, out["signAs"] == nil && out["accepts"] == nil && len(out["warnings"].([]any)) == 1, "no decision offered, no signer and nothing to accept; the warning stays: %v", out)
}

// TestSignedAsNeverCallsADecisionAnApproval (W9 cold approver): who a decision is signed as is said the same for an
// approve and a reject, so it never names the record an Approval: a rejection is never called one.
func TestSignedAsNeverCallsADecisionAnApproval(t *testing.T) {
	for _, op := range []*delivery.OperationObject{{}, {Status: delivery.OperationStatus{IntentRecord: &delivery.ApprovalRecordRef{}}}} {
		if said := signedAs("carol", op); strings.Contains(strings.ToLower(said), "approval") {
			t.Fatalf("signedAs reads %q", said)
		}
	}
}
