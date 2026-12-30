package delivery

import (
	"math/rand/v2"
	"slices"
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
			if u := (UnknownCheck{Gate: GateTypeOf(v), Check: v.Gate}); !slices.Contains(p.Floor.Unknowns, u) {
				others = append(others, u)
			}
		}
		others = append(others, UnknownCheck{Gate: StepGateWindow, Check: "never-here"})
		for _, d := range Decisions {
			want := AcceptsFor(st, d)
			if d == Reject && len(want) != 0 {
				t.Fatalf("seed %d: a reject is asked to accept %v", seed, want)
			}
			a := ApprovalSpec{OperationUID: "u1", IntentDigest: "sha256:i", Decision: d, By: "carol"}
			a.Accepts = want
			if code, _ := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed); code != "" {
				continue // refused for another reason (an accept-unknown where approval is asked)
			}
			counted++
			a.Accepts = randomAccepts(r, p.Floor.Unknowns, others)
			code, why := ApprovalRefusal(spec, st, "u1", a, at, ClassPolicy{}, 0, allowed)
			extra, missing := unknownsOutside(a.Accepts, want), unknownsOutside(want, a.Accepts)
			switch {
			case len(extra) > 0 && code != refusal.NotAnUnknown,
				len(extra) == 0 && len(missing) > 0 && code != refusal.UnknownsNotAccepted,
				len(extra) == 0 && len(missing) == 0 && code != "":
				t.Fatalf("seed %d %s: accepts %v of %v read %q (%s)", seed, d, a.Accepts, want, code, why)
			}
			if code == refusal.UnknownsNotAccepted {
				for _, u := range missing {
					if !strings.Contains(why, u.String()) {
						t.Fatalf("seed %d: the refusal does not name %s: %s", seed, u, why)
					}
				}
			}
			refused[code]++
		}
	}
	if counted == 0 || refused[refusal.NotAnUnknown] == 0 || refused[refusal.UnknownsNotAccepted] == 0 || refused[""] == 0 {
		t.Fatalf("the generator missed a case: counted %d, outcomes %v", counted, refused)
	}
}

// randomAccepts is a random subset of unknowns, sometimes with one of others added.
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
	return out
}
