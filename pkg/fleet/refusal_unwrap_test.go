package fleet

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestQueryErrorsUnwrapToRefusals: every fleet query error is the refusal
// the CLI, MCP and the dashboard answer for it.
func TestQueryErrorsUnwrapToRefusals(t *testing.T) {
	for err, want := range map[error][2]string{
		&InvalidQueryError{Field: "installation", Value: "nope", Reason: "no child"}: {string(refusal.ArgumentInvalid), "installation"},
		&NotFoundError{Kind: "service", ID: "x"}:                                     {string(refusal.NotFound), "service"},
		&AmbiguousError{Kind: "service", ID: "x", Matches: []string{"a/x", "b/x"}}:   {string(refusal.ArgumentInvalid), "service"},
		&TargetKeyAmbiguousError{Key: "k"}:                                           {string(refusal.ArgumentInvalid), "target"},
	} {
		r, ok := refusal.As(err)
		if !ok || [2]string{string(r.Code), r.Path} != want || r.Message != refusal.Sentence(err.Error()).String() {
			t.Errorf("%T: %+v", err, r)
		}
	}
	if r, _ := refusal.As(&NotFoundError{Kind: "service", ID: "x"}); r.CLI != "pacto fleet search" || r.MCP != "pacto_fleet_search" {
		t.Errorf("NotFound next steps: %+v", r)
	}
}
