package app

import (
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestEveryDeclareRefusalNamesAPath: the declare refusals reachable
// without a registry or cluster each name the input they are about and
// carry a next step.
func TestEveryDeclareRefusalNamesAPath(t *testing.T) {
	_, _, planErr := NewService(nil, nil).PlanDeclare(t.Context(), DeclareRequest{Service: "invoices"})
	_, repoErr := createRepo("ghcr.io/acme", "ghcr.io/other/x", "invoices")
	_, revErr := createRevision("has space", "alice", time.Now())
	for name, err := range map[string]error{
		"no registry":      planErr,
		"service name":     checkCreateInputs("Not A Name", CreateFrom{}),
		"no owner":         checkCreateInputs("invoices", CreateFrom{}),
		"no golden path":   checkCreateInputs("invoices", CreateFrom{Owner: "team"}),
		"repository":       repoErr,
		"revision":         revErr,
		"accept conflict":  acceptConflict(AcceptOptions{Draft: "r:d", Proposed: true}),
		"offering version": DeclareRequest{Service: "offering:pg"}.checkOfferingVersion(),
		"person signing":   personSigningUnavailable(signerChoice{Why: "a key"}, "r", "d"),
	} {
		r, ok := refusal.As(err)
		if !ok || r.Path == "" || r.CLI == "" {
			t.Errorf("%s: %#v", name, err)
		}
	}
}
