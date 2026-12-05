package architecture

import (
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// TestEveryKindAuditsWithAWrittenPredicate: a filled kind's audit predicate
// is the predicate of a record a Pacto writer attaches to what it publishes
// (a person's signature, an acceptance record, the signed provision intent
// an environment publishes, the signed settings declaration of the
// installation's own kinds, a person's signed decision on a member), so each publish leaves one audit record a
// reader can find. A kind that publishes nothing says so in its NA row.
func TestEveryKindAuditsWithAWrittenPredicate(t *testing.T) {
	written := []string{publish.SignPredicate, delivery.PredicateAcceptance, delivery.PredicateProvisionIntent, delivery.PredicateSettings, delivery.PredicateClusterJoin}
	for _, s := range block.Kinds() {
		if _, na := s.NA["AuditPredicate"]; s.Pending == "" && !na && !slices.Contains(written, s.AuditPredicate) {
			t.Errorf("%s: audit predicate %q is written by no publisher (want one of %v)", s.Kind, s.AuditPredicate, written)
		}
	}
}
