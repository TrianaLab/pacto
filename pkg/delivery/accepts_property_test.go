package delivery

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestCountedApprovalNamesExactlyItsUnknowns: over generated promotes (P1's generator) and generated accepts, the
// promoter counts an approve or accept-unknown only when it names exactly the unknowns the floor asks a person to
// accept, and a reject only when it names none. One left out is UnknownsNotAccepted, naming each one left out; one
// the floor does not ask (a Fail, a pass, a gate that never ran here) is NotAnUnknown.
func TestCountedApprovalNamesExactlyItsUnknowns(t *testing.T) {
	at := time.Unix(1_000_000, 0)
	spec := OperationSpec{IntentDigest: "sha256:i", Actor: Actor{User: "bob"}}
	counted, refused := 0, map[refusal.Code]int{}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 11))
		p := randomPromotePlan(t, r)
		p.Floor.Owners = nil // anyone may answer: the property is what the decision names, not who gives it
		st := OperationStatus{Phase: PhaseHeld, Plan: &p}
		// the gates the floor does not ask about: every verdict that is not one of its unknowns, and a made-up one
		var others []UnknownCheck
		for _, v := range p.Verdicts {
			if u := (UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}); !oracleHas(p.Floor.Unknowns, u) {
				others = append(others, u)
			}
		}
		others = append(others, UnknownCheck{Gate: StepGateWindow, Check: "never-here"})
		for _, d := range Decisions {
			want := AcceptsFor(st, d)
			// the oracle: a reject accepts nothing, an approve or accept-unknown exactly the generator's floor unknowns
			if wantOracle := oracleWant(p.Floor.Unknowns, d); !sameSet(want, wantOracle) {
				t.Fatalf("seed %d %s: AcceptsFor = %v, the floor asks %v", seed, d, want, wantOracle)
			}
			a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: d, By: "carol"}
			a.Accepts = oracleWant(p.Floor.Unknowns, d)
			if code, _ := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
				continue // refused for another reason (an accept-unknown where approval is asked)
			}
			counted++
			// the advisory unknown (an unread vulnerability state the dashboard asks about) is accepted beside the floor's
			// unknowns and never required; a reject accepts nothing, so it refuses it
			a.Accepts = append(oracleWant(p.Floor.Unknowns, d), AdvisoryUnknown)
			if code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); (d == Reject) != (code == refusal.NotAnUnknown) || d != Reject && code != "" {
				t.Fatalf("seed %d %s: accepting the advisory unknown beside %v read %q (%s)", seed, d, p.Floor.Unknowns, code, why)
			}
			a.Accepts = randomAccepts(r, p.Floor.Unknowns, others)
			code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed)
			wantSet := oracleWant(p.Floor.Unknowns, d)
			twice, extra, missing := oracleTwice(a.Accepts), oracleOutside(a.Accepts, wantSet), oracleOutside(wantSet, a.Accepts)
			switch {
			case (len(twice) > 0 || len(extra) > 0) && code != refusal.NotAnUnknown,
				len(twice) == 0 && len(extra) == 0 && len(missing) > 0 && code != refusal.UnknownsNotAccepted,
				len(twice) == 0 && len(extra) == 0 && len(missing) == 0 && code != "":
				t.Fatalf("seed %d %s: accepts %v of %v read %q (%s)", seed, d, a.Accepts, wantSet, code, why)
			}
			if code == refusal.UnknownsNotAccepted {
				for _, u := range missing {
					named := u.Check
					if u.Gate != "" {
						named = u.Gate + "/" + u.Check
					}
					if !strings.Contains(why, named) {
						t.Fatalf("seed %d: the refusal does not name %v: %s", seed, u, why)
					}
				}
			}
			if len(twice) > 0 {
				refused["twice"]++
			}
			refused[code]++
		}
	}
	if counted == 0 || refused[refusal.NotAnUnknown] == 0 || refused[refusal.UnknownsNotAccepted] == 0 || refused[""] == 0 || refused["twice"] == 0 {
		t.Fatalf("the generator missed a case: counted %d, outcomes %v", counted, refused)
	}
}

// randomAccepts is a random subset of unknowns, sometimes with one of others added and sometimes with one named twice.
func randomAccepts(r *rand.Rand, unknowns, others []UnknownCheck) []UnknownCheck {
	var out []UnknownCheck
	for _, u := range unknowns {
		if r.IntN(4) != 0 {
			out = append(out, u)
		}
	}
	if r.IntN(4) == 0 {
		out = append(out, others[r.IntN(len(others))])
	}
	if len(out) > 0 && r.IntN(6) == 0 {
		out = append(out, out[r.IntN(len(out))])
	}
	return out
}

// The oracle, written apart from the rule it checks: sets compared field by field.

// oracleWant is what decision d accepts on a floor asking unknowns: none for a reject.
func oracleWant(unknowns []UnknownCheck, d Decision) []UnknownCheck {
	if d == Reject {
		return nil
	}
	return unknowns
}

// oracleHas reports whether set holds u, gate and check alike.
func oracleHas(set []UnknownCheck, u UnknownCheck) bool {
	for _, x := range set {
		if x.Gate == u.Gate && x.Check == u.Check {
			return true
		}
	}
	return false
}

// oracleOutside are the entries of us set does not hold.
func oracleOutside(us, set []UnknownCheck) []UnknownCheck {
	var out []UnknownCheck
	for _, u := range us {
		if !oracleHas(set, u) {
			out = append(out, u)
		}
	}
	return out
}

// oracleTwice are the entries us names more than once.
func oracleTwice(us []UnknownCheck) []UnknownCheck {
	var out []UnknownCheck
	for i, u := range us {
		if oracleHas(us[i+1:], u) {
			out = append(out, u)
		}
	}
	return out
}

// sameSet reports whether a and b hold the same entries.
func sameSet(a, b []UnknownCheck) bool {
	return len(oracleOutside(a, b)) == 0 && len(oracleOutside(b, a)) == 0
}

// TestApprovalViewSaysItsSignedRecord: the promoter counts a keyless Approval view only when it says what its signed
// record says (ApprovalPredicate.Says), so a view that names fewer, more or other unknowns than the person signed is
// refused, as one with another decision is.
func TestApprovalViewSaysItsSignedRecord(t *testing.T) {
	accepts := []UnknownCheck{{Gate: StepGateVuln, Check: GateVulnerabilities}, {Gate: StepGateBudget, Check: GateErrorBudget}}
	op := OperationObject{Metadata: ObjectMeta{Name: "ship", UID: "u1"}}
	a := ApprovalSpec{Operation: "ship", OperationUID: "u1", IntentDigest: "sha256:i", Decision: AcceptUnknown, Note: "n", By: "dana", Accepts: accepts}
	p := NewApprovalRecord(RecordStage{Name: "prod"}, "sha256:a", op, a, ApprovalSigner{Kind: SignerPerson}, "2026-12-30T10:00:00Z").Predicate
	if !p.Says(a) {
		t.Fatal("a view of its own record does not say what it says")
	}
	for name, change := range map[string]func(*ApprovalSpec){
		"fewer": func(v *ApprovalSpec) { v.Accepts = accepts[:1] },
		"none":  func(v *ApprovalSpec) { v.Accepts = nil },
		"more": func(v *ApprovalSpec) {
			v.Accepts = append(append([]UnknownCheck{}, accepts...), UnknownCheck{Gate: StepGateWindow, Check: "freeze"})
		},
		"other": func(v *ApprovalSpec) {
			v.Accepts = []UnknownCheck{accepts[0], {Gate: StepGateVerify, Check: "pacto.runtime"}}
		},
		"decision": func(v *ApprovalSpec) { v.Decision = Approve },
		"note":     func(v *ApprovalSpec) { v.Note = "other" },
	} {
		v := a
		change(&v)
		if p.Says(v) {
			t.Errorf("%s: a view that differs from its signed record says what it says", name)
		}
	}
}
