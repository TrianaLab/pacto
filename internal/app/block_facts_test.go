package app

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestFactsTrustFromAdvertisement: an advertised list is read whole; an
// empty one (no blocks values set) is an empty list, still read; a
// detection not read whole, or an operator that advertises none, leaves
// Read false and Trust nil, never an empty trusted list.
func TestFactsTrustFromAdvertisement(t *testing.T) {
	t.Parallel()
	ok := fleet.SourceState{Status: fleet.SourceAvailable}
	listed := &block.Trust{Publishers: []block.Publisher{{Identity: "ana@acme.com", Issuer: "https://accounts.google.com"}}}
	if f := InstallationFacts(&fleet.InstallationDeclared{Trust: listed}, ok); !f.Read || f.Trust != listed {
		t.Errorf("advertised: %+v", f)
	}
	if f := InstallationFacts(&fleet.InstallationDeclared{Trust: &block.Trust{}}, ok); !f.Read || f.Trust == nil || len(f.Trust.Publishers) != 0 {
		t.Errorf("empty: %+v", f)
	}
	for name, c := range map[string]struct {
		d  *fleet.InstallationDeclared
		st fleet.SourceState
	}{
		"not advertised": {&fleet.InstallationDeclared{}, ok},
		"no detection":   {nil, ok},
		"unreadable":     {&fleet.InstallationDeclared{Trust: listed}, fleet.SourceState{Status: fleet.SourceUnavailable}},
	} {
		if f := InstallationFacts(c.d, c.st); f.Read || f.Trust != nil {
			t.Errorf("%s: %+v", name, f)
		}
	}
}
