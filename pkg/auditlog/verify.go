package auditlog

import (
	"context"
	"fmt"
)

// Checker re-reads one exported event from its registry: whether the
// manifest is still there, and its signature verdict now. err means the
// registry could not answer, which is unknown, never a match.
type Checker func(ctx context.Context, e Event) (present bool, verdict string, err error)

// Finding is one exported row that no longer holds.
type Finding struct {
	Row    int    `json:"row"`
	Digest string `json:"digest"`
	Why    string `json:"why"`
}

// Verify re-checks every exported event against the registries and returns
// the rows that no longer hold: gone, a verdict that changed, or a registry
// that could not answer (unknown). An empty answer means every row held.
func Verify(ctx context.Context, events []Event, check Checker) []Finding {
	var out []Finding
	for i, e := range events {
		present, verdict, err := check(ctx, e)
		why := ""
		switch {
		case err != nil:
			why = "unknown: the registry could not answer: " + err.Error()
		case !present:
			why = "the manifest is no longer in " + e.Registry + "/" + e.Repository
		case verdict != e.Verdict:
			why = fmt.Sprintf("the signature verdict is %s now, the export says %s", verdict, e.Verdict)
		}
		if why != "" {
			out = append(out, Finding{Row: i + 1, Digest: e.Digest, Why: why})
		}
	}
	return out
}
