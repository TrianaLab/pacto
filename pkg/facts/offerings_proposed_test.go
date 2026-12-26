package facts

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestOfferingsFoundLeavesOutProposed (convergence round 4, item 9): a found offering a pending draft proposes waits for
// review and is no longer counted as still to bring in.
func TestOfferingsFoundLeavesOutProposed(t *testing.T) {
	found := func(*fleet.Query, Scope) ([]string, error) { return []string{"bucket", "queue", "cache"}, nil }
	f := notProposed(found)
	rows, _, known, err := f(Input{}, Scope{})
	if err != nil || !known || len(rows) != 3 {
		t.Fatalf("with no drafts read = %v %v %v", rows, known, err)
	}
	live := &Live{Drafts: func() ([]Draft, error) {
		return []Draft{{Kind: "offering", Name: "queue"}, {Kind: "service", Name: "cache"}}, nil
	}}
	rows, _, known, err = f(Input{Live: live}, Scope{})
	if err != nil || !known || !slices.Equal(rows, []string{"bucket", "cache"}) {
		t.Fatalf("with an offering proposed = %v %v %v", rows, known, err)
	}
}
