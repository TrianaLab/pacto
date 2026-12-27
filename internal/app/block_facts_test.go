package app

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
	if f := InstallationFacts(&fleet.InstallationDeclared{Trust: &block.Trust{}, FromCluster: true}, ok); !f.Read || !f.TrustFromCluster || f.Trust == nil || len(f.Trust.Publishers) != 0 {
		t.Errorf("empty: %+v", f)
	}
	// sec-c SEC-C3-AGENT-04: a detection read from a file is read, never the cluster's.
	if f := InstallationFacts(&fleet.InstallationDeclared{Trust: listed}, ok); !f.Read || f.TrustFromCluster {
		t.Errorf("file: %+v", f)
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
	// The CNI the detection found reaches the FQDN egress check with or
	// without a trust list, and never from an unread detection.
	if f := InstallationFacts(&fleet.InstallationDeclared{FQDNEgress: true}, ok); !f.FQDNEgress || f.Read {
		t.Errorf("fqdn: %+v", f)
	}
	if f := InstallationFacts(&fleet.InstallationDeclared{FQDNEgress: true}, fleet.SourceState{Status: fleet.SourceUnavailable}); f.FQDNEgress {
		t.Errorf("fqdn unread: %+v", f)
	}
}
