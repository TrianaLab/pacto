package auditlog

import (
	"context"
	"fmt"
	"slices"
)

// Recheck is what a Checker read again of one exported event.
type Recheck struct {
	// Present: the manifest is still there.
	Present bool
	// Verdict is its signature verdict now.
	Verdict string
	// Signed says the event is an approval record whose signed statement was read; Accepted is then what that
	// statement accepts (gate/check each, delivery.UnknownNames), the truth the event's Accepted must say.
	Signed   bool
	Accepted []string
	// ApprovedPast is then what that statement approved past (gate/check each), the truth the event's ApprovedPast
	// must say.
	ApprovedPast []string
}

// Checker re-reads one exported event from its registry: whether the
// manifest is still there, its signature verdict now and, for an approval
// record, what its signed statement accepts. err means the registry could
// not answer, which is unknown, never a match.
type Checker func(ctx context.Context, e Event) (Recheck, error)

// Finding is one exported row that no longer holds.
type Finding struct {
	Row    int    `json:"row"`
	Digest string `json:"digest"`
	Why    string `json:"why"`
}

// Verify re-checks every exported event against the registries and returns
// the rows that no longer hold: gone, a verdict that changed, an approval
// whose signed record accepts other unknowns than the export says (unknown
// when the row says it accepts some and no signed approval statement is
// there to check it against), or a
// registry that could not answer (unknown). An empty answer means every row
// held.
func Verify(ctx context.Context, events []Event, check Checker) []Finding {
	var out []Finding
	for i, e := range events {
		r, err := check(ctx, e)
		why := ""
		switch {
		case err != nil:
			why = "unknown: the registry could not answer: " + err.Error()
		case !r.Present:
			why = "the manifest is no longer in " + e.Registry + "/" + e.Repository
		case r.Verdict != e.Verdict:
			why = fmt.Sprintf("the signature verdict is %s now, the export says %s", r.Verdict, e.Verdict)
		case !r.Signed && len(e.Accepted) > 0:
			why = "unknown: the export says it accepts " + acceptedSaid(e.Accepted) + ", and the manifest names no signed approval statement to check it against"
		case r.Signed && !slices.Equal(r.Accepted, e.Accepted):
			why = fmt.Sprintf("the signed record accepts %s, the export says %s", acceptedSaid(r.Accepted), acceptedSaid(e.Accepted))
		case !r.Signed && len(e.ApprovedPast) > 0:
			why = "unknown: the export says it approves past " + pastSaid(e.ApprovedPast) + ", and the manifest names no signed approval statement to check it against"
		case r.Signed && !slices.Equal(r.ApprovedPast, e.ApprovedPast):
			why = fmt.Sprintf("the signed record approves past %s, the export says %s", pastSaid(r.ApprovedPast), pastSaid(e.ApprovedPast))
		}
		if why != "" {
			out = append(out, Finding{Row: i + 1, Digest: e.Digest, Why: why})
		}
	}
	return out
}

// acceptedSaid is accepted as a finding names it: "no unknown" for none.
func acceptedSaid(accepted []string) string {
	if len(accepted) == 0 {
		return "no unknown"
	}
	return acceptedValue(accepted)
}

// pastSaid is approved past as a finding names it: "no failure" for none.
func pastSaid(past []string) string {
	if len(past) == 0 {
		return "no failure"
	}
	return acceptedValue(past)
}
